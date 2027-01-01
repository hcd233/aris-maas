package api

import (
	"context"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func postAgentChecked[O, I any](
	ctx context.Context,
	c *AgentClient,
	path string,
	in I,
	valid func(O) bool,
) (O, error) {
	out, traceID, err := postAgent[O, I](ctx, c, path, in)
	if err == nil && valid != nil && !valid(out) {
		var zero O
		return zero, withAgentTrace(ierr.ErrProxyResponse, traceID)
	}
	return out, withAgentTrace(err, traceID)
}

func (c *AgentClient) Register(ctx context.Context, in wire.RegisterInput) (wire.RegisterResult, error) {
	return postAgentChecked[wire.RegisterResult](
		ctx,
		c,
		constant.ArisClientAgentRegisterPath,
		in,
		func(out wire.RegisterResult) bool {
			hasIdentity := out.MachineID != constant.EmptyString && !out.ServerTime.IsZero()
			hasIntervals := out.HeartbeatSeconds >= constant.ClientAPIMinIntervalSeconds && out.OfflineSeconds >= constant.ClientAPIMinIntervalSeconds
			return hasIdentity && hasIntervals && out.CatalogRevisions != nil
		},
	)
}

func (c *AgentClient) Report(ctx context.Context, in wire.ReportInput) (wire.ReportResult, error) {
	return postAgentChecked[wire.ReportResult](
		ctx,
		c,
		constant.ArisClientAgentReportPath,
		in,
		func(out wire.ReportResult) bool {
			// 重试已暂存的页时进度可能领先，只有齐页才确认发布。
			validProgress := out.NextPart > in.Part && out.NextPart <= in.Parts
			validCommit := out.Committed == (out.NextPart == in.Parts)
			return out.Generation == in.Generation && validProgress && validCommit
		},
	)
}

func (c *AgentClient) Poll(ctx context.Context, in wire.PollInput) (wire.PollResult, error) {
	return postAgentChecked[wire.PollResult](
		ctx,
		c,
		constant.ArisClientAgentPollPath,
		in,
		func(out wire.PollResult) bool {
			if out.ServerTime.IsZero() || out.Leases == nil || out.CatalogRevisions == nil {
				return false
			}
			if task := out.Task; task != nil {
				hasTarget := task.MachineID != constant.EmptyString && task.Harness != constant.EmptyString && task.WorkspaceID != constant.EmptyString
				return hasTarget && task.TaskID != constant.EmptyString && task.Action != constant.EmptyString
			}
			return true
		},
	)
}

// EventReceipt 只在本机保留响应编号，直到 Outbox 用完整批次校验回执。
// 查证时请求只发一个前缀，但服务器可能确认更多已收事件。
type EventReceipt struct {
	wire.EventResult
	traceID string
}

func (r EventReceipt) InvalidResponse() error {
	return withAgentTrace(ierr.ErrProxyResponse, r.traceID)
}

func (c *AgentClient) Event(ctx context.Context, in wire.EventInput) (EventReceipt, error) {
	out, traceID, err := postAgent[wire.EventResult](
		ctx,
		c,
		constant.ArisClientAgentEventPath,
		in,
	)
	if err != nil {
		return EventReceipt{}, withAgentTrace(err, traceID)
	}
	if out.AckSeq < constant.ClientAPIFirstAckSeq || out.State == constant.EmptyString {
		return EventReceipt{}, withAgentTrace(ierr.ErrProxyResponse, traceID)
	}
	return EventReceipt{EventResult: out, traceID: traceID}, nil
}

func (c *AgentClient) Offline(ctx context.Context, in wire.OfflineInput) (wire.OfflineResult, error) {
	return postAgentChecked[wire.OfflineResult](
		ctx,
		c,
		constant.ArisClientAgentOfflinePath,
		in,
		func(out wire.OfflineResult) bool { return out.Offline },
	)
}
