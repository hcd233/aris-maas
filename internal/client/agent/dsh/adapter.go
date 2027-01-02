package dsh

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

func (a *adapter) Scan(ctx context.Context, _ string) (native.Snapshot, error) {
	// 桌面升级可能重建配置。每次扫描都核对受管条目，内容未变时 Configure 不写盘。
	if a.root != constant.EmptyString {
		if err := ctx.Err(); err != nil {
			return native.Snapshot{}, err
		}
		if err := Configure(a.root, true); err != nil {
			return native.Snapshot{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, constant.DSHReadTimeout)
	defer cancel()
	if _, err := os.Lstat(a.socket); errors.Is(err, os.ErrNotExist) {
		return native.Snapshot{Status: enum.AgentStatusMissing}, nil
	}
	info, err := native.PrivateSocket(a.socket)
	if err != nil {
		return native.Snapshot{}, err
	}
	b, err := a.connect(ctx, info, command{Action: constant.DSHList})
	if err != nil {
		return native.Snapshot{}, err
	}
	defer b.close()
	frame, err := b.read(ctx)
	if err != nil {
		return native.Snapshot{}, err
	}
	if frame.Type != constant.DSHList || frame.Workspaces == nil || frame.Sessions == nil {
		return native.Snapshot{}, native.ErrNative
	}
	out := native.Snapshot{
		Status: enum.AgentStatusReady, Version: frame.Version, Binary: a.socket, SocketInfo: info, Workspaces: frame.Workspaces,
		Capabilities: []string{enum.AgentActionCreate, enum.AgentActionHistory, enum.AgentActionSend},
	}
	for _, s := range frame.Sessions {
		if s.UpdatedAt <= constant.AgentUnsetTimestamp {
			return native.Snapshot{}, native.ErrNative
		}
		out.Sessions = append(out.Sessions, native.Session{
			ID: s.ID, CWD: s.CWD, Title: s.Title, UpdatedAt: time.UnixMilli(s.UpdatedAt), Busy: s.Busy,
			Capabilities: []string{enum.AgentActionHistory, enum.AgentActionSend},
		})
	}
	return out, nil
}

func (a *adapter) begin(ctx context.Context, t native.Target, in wire.TaskInput, action string) (*bridge, error) {
	if t.Harness != enum.AgentHarnessDSH || t.Binary != a.socket {
		return nil, native.ErrTargetChanged
	}
	if err := t.Check(in); err != nil {
		return nil, err
	}
	var before string
	if in.Before != constant.EmptyString {
		anchor, signature, ok := strings.Cut(in.Before, constant.DSHCursorSeparator)
		if !ok || signature != native.VisibleID(in.SessionID, anchor) {
			return nil, native.ErrHistoryChanged
		}
		before = anchor
	}
	return a.connect(ctx, t.BinaryInfo, command{
		Before: before,
		Action: action, CWD: t.CWD, SessionID: t.NativeID, TaskID: in.TaskID, Text: in.Text,
	})
}

func (f frame) prepare(branch string, in wire.TaskInput, emit func(wire.Event) error) (string, error) {
	if in.Action == enum.AgentActionCreate {
		if f.Type != enum.AgentEventBound || strings.TrimSpace(f.SessionID) == constant.EmptyString {
			return constant.EmptyString, native.ErrNative
		}
		id := native.SessionID(in.Harness, in.WorkspaceID, f.SessionID)
		return id, emit(wire.Event{Type: enum.AgentEventBound, SessionID: id})
	}
	page, err := f.history(in, branch)
	if err != nil {
		return constant.EmptyString, err
	}
	return in.SessionID, emit(page)
}

func (a *adapter) Run(ctx context.Context, t native.Target, in wire.TaskInput, emit func(wire.Event) error) error {
	b, err := a.begin(ctx, t, in, in.Action)
	if err != nil {
		return err
	}
	defer b.close()
	first, err := b.read(ctx)
	if err != nil {
		return err
	}
	id, err := first.prepare(t.NativeID, in, emit)
	if err != nil {
		return err
	}
	done := wire.Event{Type: enum.AgentEventDone, SessionID: id}
	if in.Action == enum.AgentActionHistory {
		return emit(done)
	}
	// 队列可能产生背压。绑定或读取失败时，不允许 Host 提交提示词。
	if err := t.Check(in); err != nil {
		return err
	}
	if err := native.WriteLine(ctx, b.conn, []byte(constant.DSHProceed), b.disconnect); err != nil {
		return err
	}
	receipt, err := b.read(ctx)
	if err != nil {
		return err
	}
	if receipt.Type != constant.DSHAccepted {
		return native.ErrNative
	}
	now := time.Now().UTC()
	if err := emit(wire.Event{Type: enum.AgentEventUser, MessageID: in.TaskID, Text: in.Text, CreatedAt: &now}); err != nil {
		return err
	}
	for {
		frame, err := b.read(ctx)
		if err != nil {
			return err
		}
		if frame.Type == enum.AgentEventDone {
			return emit(done)
		}
		if frame.Type != constant.DSHMessage || frame.Message.Role != enum.RoleAssistant {
			return native.ErrNative
		}
		if err := emitMessage(done.SessionID, frame.Message, emit); err != nil {
			return err
		}
	}
}

// 同一消息的快照更新相同块，历史、旁观和实时消息使用相同标识。
func project(session string, m *wire.Message) error {
	if m.MessageID == constant.EmptyString {
		return native.ErrNative
	}
	for i := range m.Parts {
		p := &m.Parts[i]
		if p.ID == constant.EmptyString || (p.Type != enum.AgentPartTool && p.Type != enum.AgentPartText) {
			return native.ErrNative
		}
		p.ID = native.VisibleID(session, m.MessageID, p.ID)
		if p.CallID != constant.EmptyString {
			p.CallID = native.VisibleID(session, p.CallID)
		}
	}
	return nil
}

func emitMessage(session string, m wire.Message, emit func(wire.Event) error) error {
	if err := project(session, &m); err != nil {
		return err
	}
	id := native.VisibleID(session, m.MessageID)
	if m.Text != constant.EmptyString {
		m.Parts = []wire.Part{{Type: enum.AgentPartText, ID: id, Text: m.Text}}
	}
	if len(m.Parts) == constant.ClientEmptyList {
		return native.ErrNative
	}
	for _, p := range m.Parts {
		if err := native.EmitPart(id, enum.AgentOpPut, p, emit); err != nil {
			return err
		}
	}
	return nil
}

func (f frame) history(in wire.TaskInput, branch string) (wire.Event, error) {
	if f.Type != enum.AgentEventHistory || f.Messages == nil {
		return wire.Event{}, native.ErrNative
	}
	for i := range f.Messages {
		if err := project(in.SessionID, &f.Messages[i]); err != nil {
			return wire.Event{}, err
		}
	}
	// Host 已按事件序号排除锚点。本机分页还可能因消息大小提前截断。
	in.Before = constant.EmptyString
	page, err := native.History(in, branch, f.Messages)
	if err != nil {
		return wire.Event{}, err
	}
	if (page.Before != nil || f.More) && len(page.Messages) > constant.ClientEmptyList {
		anchor := f.Messages[len(f.Messages)-len(page.Messages)].MessageID
		page.Before = new(anchor + constant.DSHCursorSeparator + native.VisibleID(in.SessionID, anchor))
	}
	return page, nil
}

type observer struct {
	adapter *adapter
	target  native.Target
	input   wire.TaskInput
}

func (a *adapter) Observe(_ context.Context, t native.Target, in wire.TaskInput) (native.Observer, error) {
	if in.Action != enum.AgentActionHistory {
		return nil, native.ErrUnsupported
	}
	return &observer{adapter: a, target: t, input: in}, nil
}

func (o *observer) Close() {}

func (o *observer) Read(ctx context.Context) (wire.LiveWindow, error) {
	ctx, cancel := context.WithTimeout(ctx, constant.DSHReadTimeout)
	defer cancel()
	b, err := o.adapter.begin(ctx, o.target, o.input, constant.DSHWatch)
	if err != nil {
		return wire.LiveWindow{}, err
	}
	defer b.close()
	frame, err := b.read(ctx)
	if err != nil {
		return wire.LiveWindow{}, err
	}
	page, err := frame.history(o.input, o.target.NativeID)
	if err != nil {
		return wire.LiveWindow{}, err
	}
	state := enum.AgentLiveIdle
	active := map[string]bool{}
	if frame.Busy {
		state = enum.AgentStateRunning
		for _, m := range page.Messages {
			active[m.MessageID] = true
		}
	}
	return native.Window(page, state, active), nil
}
