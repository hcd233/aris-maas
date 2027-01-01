package codex

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// 另一个终端的线程通常显示 notLoaded，不能据此授权覆盖活动回合。
func (r *rpc) checkExternalTurn(ctx context.Context, current thread) error {
	result, err := r.call(ctx, constant.CodexTurnsList, parameters{
		ThreadID: current.ID, ItemsView: constant.CodexThreadUnloaded, Limit: constant.CodexLatestTurnLimit, SortDirection: constant.CodexDescending,
	})
	if err != nil {
		return err
	}
	var turns []turn
	if sonic.Unmarshal(result.Data, &turns) != nil || turns == nil || len(turns) > constant.CodexLatestTurnLimit {
		return native.ErrUnsupported
	}
	if len(turns) == constant.ClientEmptyList {
		return nil
	}
	switch turnState(sessionRoot(), current, turns[constant.CodexFirstTurn]) {
	case enum.AgentStateRunning:
		return native.ErrBusy
	case enum.AgentLiveUnknown:
		return native.ErrUnsupported
	}
	return nil
}

type phaseEvent struct {
	Type    string      `json:"type"`
	Payload phaseMarker `json:"payload"`
}

type phaseMarker struct {
	Type   string `json:"type"`
	TurnID string `json:"turn_id"`
}

type observation struct {
	*rpc
	target native.Target
	input  wire.TaskInput
	root   string
}

func (a *adapter) Observe(ctx context.Context, target native.Target, in wire.TaskInput) (native.Observer, error) {
	if in.Action != enum.AgentActionHistory || target.Harness != enum.AgentHarnessCodex {
		return nil, native.ErrUnsupported
	}
	if err := target.Check(in); err != nil {
		return nil, err
	}
	cwd := target.CWD
	if target.DirInfo == nil {
		cwd = constant.CodexFallbackCWD
	}
	r, err := open(ctx, target.Binary, cwd)
	if err != nil {
		return nil, err
	}
	return &observation{rpc: r, target: target, input: in, root: a.SessionRoot()}, nil
}
func (o *observation) Close() { o.close() }
func (o *observation) Read(ctx context.Context) (wire.LiveWindow, error) {
	var empty wire.LiveWindow
	if err := o.target.Check(o.input); err != nil {
		return empty, err
	}
	if err := o.active(ctx, o.target, enum.AgentActionHistory); err != nil {
		return empty, err
	}
	result, err := o.call(ctx, constant.CodexThreadRead, parameters{ThreadID: o.target.NativeID})
	if err != nil {
		return empty, err
	}
	if err := o.verify(result.Thread, o.target, enum.AgentActionHistory); err != nil {
		return empty, err
	}
	var latest turn
	page, err := o.historyPage(ctx, o.input, o.target, &latest)
	if err != nil {
		return empty, err
	}
	state := turnState(o.root, result.Thread, latest)
	active := map[string]bool{}
	if state == enum.AgentStateRunning {
		messages, _ := latest.visibleMessages(o.target)
		for _, m := range messages {
			active[native.VisibleID(o.input.SessionID, m.MessageID)] = true
		}
	}
	return native.Window(page, state, active), nil
}

func turnState(root string, current thread, latest turn) string {
	switch latest.Status {
	case constant.CodexInProgress:
		return enum.AgentStateRunning
	case constant.CodexCompleted:
		return enum.AgentLiveIdle
	case enum.AgentStateFailed:
		return enum.AgentStateFailed
	case constant.CodexInterrupted:
		return phase(root, current, latest.ID)
	}
	if latest.ID == constant.EmptyString && current.Status.Type == constant.CodexThreadActive {
		return enum.AgentStateRunning
	}
	return enum.AgentLiveUnknown
}

// 独立 app-server 会把别的进程尚未结束的回合读成 interrupted。
// 只识别本回合的边界标记，正文和工具始终取自公开 RPC。
func phase(base string, current thread, turnID string) string {
	if turnID == constant.EmptyString || !filepath.IsAbs(base) || base == constant.AgentWatchRoot {
		return enum.AgentLiveUnknown
	}
	if physical, err := filepath.EvalSymlinks(base); err != nil || physical != base {
		return enum.AgentLiveUnknown
	}
	rel, err := filepath.Rel(base, current.Path)
	if err != nil || !filepath.IsLocal(rel) || !strings.HasSuffix(rel, current.ID+constant.AgentWatchJSONL) {
		return enum.AgentLiveUnknown
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return enum.AgentLiveUnknown
	}
	defer root.Close() //nolint:errcheck // 只读目录，无待刷写数据。
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, constant.ClientNoPermissions)
	if err != nil {
		return enum.AgentLiveUnknown
	}
	defer f.Close() //nolint:errcheck // 只读记录，不改变原生文件。
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return enum.AgentLiveUnknown
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() || stat.Nlink != constant.ClientSingleLink {
		return enum.AgentLiveUnknown
	}
	start := max(int64(constant.ClientNoBytes), info.Size()-constant.AgentMaxLine)
	lines := bufio.NewScanner(io.NewSectionReader(f, start, info.Size()-start))
	lines.Buffer(nil, constant.AgentMaxLine)
	state := enum.AgentLiveUnknown
	for lines.Scan() {
		var event phaseEvent
		if sonic.Unmarshal(lines.Bytes(), &event) != nil || event.Type != constant.AgentCodexEvent || event.Payload.TurnID != turnID {
			continue
		}
		switch event.Payload.Type {
		case constant.AgentCodexBegan:
			state = enum.AgentStateRunning
		case constant.AgentCodexAborted:
			state = enum.AgentStateInterrupted
		case constant.AgentCodexEnded:
			state = enum.AgentLiveUnknown
		}
	}
	return state
}
