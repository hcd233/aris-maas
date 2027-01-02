package pi

import (
	"context"
	"os"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type observation struct {
	*adapter
	target native.Target
	input  wire.TaskInput
}

func (a *adapter) Observe(_ context.Context, target native.Target, in wire.TaskInput) (native.Observer, error) {
	if in.Action != enum.AgentActionHistory || target.Harness != enum.AgentHarnessPi {
		return nil, native.ErrUnsupported
	}
	return &observation{adapter: a, target: target, input: in}, nil
}
func (o *observation) Close() {}
func (o *observation) Read(ctx context.Context) (wire.LiveWindow, error) {
	var empty wire.LiveWindow
	f, err := o.open(o.target.File)
	if err != nil {
		return empty, err
	}
	defer closeRead(f)
	info, err := f.Stat()
	if err != nil || !os.SameFile(o.target.FileInfo, info) {
		return empty, native.ErrTargetChanged
	}
	// 追加只刷新本次只读副本的大小与时间，不能改变目录里的写凭据。
	target := o.target
	target.FileInfo = info
	if err := target.Check(o.input); err != nil {
		return empty, err
	}
	s, err := readSession(ctx, f, readOptions{readText: true})
	if err != nil {
		return empty, err
	}
	if !s.matches(target) || !target.CheckFile() {
		return empty, native.ErrTargetChanged
	}
	page, err := s.history(o.input)
	if err != nil {
		return empty, err
	}
	state := enum.AgentLiveUnknown
	active := map[string]bool{}
	for id := s.leaf; id != constant.EmptyString; {
		n := s.nodes[id]
		id = n.parent
		if n.visible.Role == enum.RoleUser {
			state = enum.AgentStateRunning
			break
		}
		if n.visible.Role != enum.RoleAssistant {
			continue
		}
		switch n.stop {
		case constant.PiStop, constant.PiLength:
			state = enum.AgentLiveIdle
		case constant.PiStopError:
			state = enum.AgentStateFailed
		case constant.PiStopAborted:
			state = enum.AgentStateInterrupted
		case constant.PiPending, constant.PiToolUse, constant.PiDeferred:
			state = enum.AgentStateRunning
			active[native.VisibleID(o.input.SessionID, n.visible.MessageID)] = true
		}
		break
	}
	return native.Window(page, state, active), nil
}
