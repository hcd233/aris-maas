package api

import (
	"context"
	"time"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

func (c *AgentClient) Watch(ctx context.Context, in wire.WatchInput) (wire.WatchResult, error) {
	return postAgentChecked[wire.WatchResult](ctx, c, constant.ArisClientAgentWatchPath, in, func(out wire.WatchResult) bool {
		if !wire.ValidID(out.Version) || out.Targets == nil || len(out.Targets) > constant.AgentLiveReaders {
			return false
		}
		seen := map[string]bool{}
		for _, row := range out.Targets {
			t := row.Target
			if seen[t.SessionID] || !wire.ValidTaskID(row.WatchID) || !wire.ValidID(t.MachineID) {
				return false
			}
			if !wire.ValidID(t.WorkspaceID) || !wire.ValidID(t.SessionID) {
				return false
			}
			if t.Harness != enum.AgentHarnessCodex && t.Harness != enum.AgentHarnessPi {
				return false
			}
			if row.RemainingMs <= constant.AgentUnsetTimestamp || row.RemainingMs > (constant.AgentOfflineSeconds*time.Second).Milliseconds() || row.LastSeq < constant.AgentUnsetTimestamp || row.LastSeq >= constant.AgentLiveMaxSeq {
				return false
			}
			seen[t.SessionID] = true
		}
		return true
	})
}
func (c *AgentClient) PublishLive(ctx context.Context, in wire.LiveInput) (wire.LiveResult, error) {
	return postAgentChecked[wire.LiveResult](ctx, c, constant.ArisClientAgentLivePath, in, func(out wire.LiveResult) bool { return out.AckSeq == in.Seq })
}
