package codex

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// 桌面端独占写锁。Aris 只投递一次，再按任务 ID 从公开历史核对这一轮。
type desktopTask struct {
	target native.Target
	before string
	input  wire.TaskInput
	emit   func(wire.Event) error
}

func (q desktopTask) run(ctx context.Context, r *rpc, launch func(context.Context, string) error) error {
	in := q.input
	target := q.target
	sessionID := in.SessionID
	if in.Action == enum.AgentActionCreate {
		var err error
		target.NativeID, err = q.create(ctx, r)
		if err != nil {
			return err
		}
		sessionID = native.SessionID(in.Harness, in.WorkspaceID, target.NativeID)
		r, err = connect(
			ctx,
			target.Binary,
			target.CWD,
			true,
		)
		if err != nil {
			return err
		}
		defer r.close()
	} else if err := q.baseline(ctx, r); err != nil {
		return err
	}
	if err := q.submit(ctx, r, target, launch); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return q.emit(wire.Event{Type: enum.AgentEventDone, SessionID: sessionID, Title: in.Title})
}

// 非法 ID 只探测方法是否存在，必须在建会话和打开桌面端之前确定执行方式。
func (r *rpc) probeQueue(ctx context.Context) error {
	_, err := r.call(ctx, constant.CodexQueueList, parameters{ThreadID: constant.CodexProbeThreadID})
	switch {
	case errors.Is(err, native.ErrTargetChanged):
		r.queueSupported = true
	case !errors.Is(err, native.ErrUnsupported):
		return cmp.Or(err, native.ErrNative)
	}
	return nil
}

// 网页续聊会带回原有模型和档位。原生队列只适用于无需改动会话设置的请求。
func (t thread) matchesModel(target native.Target) bool {
	return target.Model == nil || t.Provider == target.Model.Provider && t.Model == target.Model.ID &&
		(target.Effort == constant.EmptyString || target.Effort == t.Effort)
}

func (r *rpc) canQueue(ctx context.Context, target native.Target) (bool, error) {
	if target.Model == nil {
		return true, nil
	}
	current, err := r.call(ctx, constant.CodexThreadRead, parameters{ThreadID: target.NativeID})
	if err != nil || !current.Thread.matchesModel(target) {
		return false, err
	}
	_, err = r.checkedModels(ctx, target)
	return err == nil, err
}

func (q desktopTask) baseline(ctx context.Context, r *rpc) error {
	// 前一轮可继续运行，历史仍按原来的权限与可见性规则读取。
	if err := r.active(ctx, q.target, enum.AgentActionHistory); err != nil {
		return err
	}
	history := q.input
	history.Action = enum.AgentActionHistory
	return r.baseline(ctx, q.target, history, q.emit)
}

// 尚无回合的线程需先命名才能落盘，交接前必须回收持锁进程。
func (q desktopTask) create(ctx context.Context, r *rpc) (string, error) {
	target := q.target
	id, err := r.create(ctx, target)
	if err != nil {
		return constant.EmptyString, err
	}
	target.NativeID = id
	sessionID := native.SessionID(q.input.Harness, q.input.WorkspaceID, id)
	if err := q.emit(wire.Event{Type: enum.AgentEventBound, SessionID: sessionID}); err != nil {
		return constant.EmptyString, err
	}
	if err := r.rename(ctx, target, cmp.Or(q.input.Title, constant.CodexDesktopTitle)); err != nil {
		return constant.EmptyString, err
	}
	r.close()
	return id, q.target.Check(q.input)
}

func (q desktopTask) check(ctx context.Context, r *rpc, target native.Target) (thread, error) {
	current, err := r.call(ctx, constant.CodexThreadRead, parameters{ThreadID: target.NativeID})
	if err != nil {
		return thread{}, err
	}
	if err := r.verify(current.Thread, target, q.input.Action); err != nil {
		return thread{}, err
	}
	if !current.Thread.matchesModel(target) {
		return thread{}, native.ErrTargetChanged
	}
	return current.Thread, q.target.Check(q.input)
}

func (q desktopTask) submit(
	ctx context.Context,
	r *rpc,
	target native.Target,
	launch func(context.Context, string) error,
) error {
	id := target.NativeID
	if !validDesktopID(id) || !r.writable() {
		return native.ErrTargetChanged
	}
	if !r.queueSupported {
		return native.ErrUnsupported
	}
	pending, err := r.queued(ctx, id, q.input.TaskID)
	if err != nil {
		return err
	}
	if pending != nil {
		return native.ErrBusy
	}
	if _, err := q.check(ctx, r, target); err != nil {
		return err
	}
	recent, _, err := r.turns(ctx, parameters{ThreadID: id, Limit: constant.CodexTurnPageSize})
	if err != nil {
		return err
	}
	match, err := q.match(recent)
	if err != nil {
		return err
	}
	if match != nil {
		return native.ErrBusy
	}
	if len(recent) > constant.ClientEmptyList {
		q.before = recent[constant.CodexFirstTurn].ID
	}
	if err := launch(ctx, id); err != nil {
		return err
	}
	current, err := q.check(ctx, r, target)
	if err != nil {
		return err
	}
	// clientUserMessageId 仅供关联，Codex 不会去重。即使回执丢失也不能自动重试或转独立执行。
	result, err := r.call(ctx, constant.CodexQueueAdd, parameters{
		ThreadID: id, ClientUserMessageID: q.input.TaskID,
		Input: []textInput{{Type: constant.CodexTextType, Text: q.input.Text, TextElements: []string{}}},
	})
	if err != nil {
		return err
	}
	queued := result.QueuedSubmission
	if queued.ID == constant.EmptyString || queued.ClientUserMessageID != q.input.TaskID {
		return native.ErrNative
	}
	return q.follow(ctx, r, current, queued.ID)
}

// clientUserMessageId 不唯一，存在多个匹配项时不得猜测或撤回。
func (r *rpc) queued(ctx context.Context, id, taskID string) (*submission, error) {
	p := parameters{ThreadID: id}
	var pending *submission
	for range constant.CodexMaxCursorPages {
		resp, err := r.call(ctx, constant.CodexQueueList, p)
		if err != nil {
			return nil, err
		}
		var items []submission
		if sonic.Unmarshal(resp.Data, &items) != nil || items == nil {
			return nil, native.ErrUnsupported
		}
		for _, item := range items {
			if item.ClientUserMessageID == taskID {
				if pending != nil {
					return nil, native.ErrBusy
				}
				pending = &item
			}
		}
		if resp.Next == constant.EmptyString {
			return pending, nil
		}
		if resp.Next == p.Cursor {
			return nil, native.ErrNative
		}
		p.Cursor = resp.Next
	}
	return nil, native.ErrOutputLimit
}

func (q desktopTask) original(content []part) bool {
	if len(content) != constant.AgentSinglePart {
		return false
	}
	p := content[constant.AgentFirstPart]
	return !p.hidden() && p.Type == constant.CodexTextType && p.Text == q.input.Text && len(p.TextElements) == constant.ClientEmptyList
}

func (q desktopTask) match(turns []turn) (*turn, error) {
	var matched *turn
	for idx := range turns {
		t := &turns[idx]
		for _, i := range t.Items {
			if i.Type != constant.CodexUserMessage || i.ClientID != q.input.TaskID {
				continue
			}
			var content []part
			if matched != nil || t.ID == constant.EmptyString || i.hidden() || sonic.Unmarshal(i.Content, &content) != nil || !q.original(content) {
				return nil, native.ErrNative
			}
			matched = t
		}
	}
	return matched, nil
}

// 通常只读最新回合。若后来的桌面消息抢先出现在页首，再向前查一页。
func (q desktopTask) poll(ctx context.Context, r *rpc, id string) ([]turn, error) {
	p := parameters{ThreadID: id, Limit: constant.CodexLatestTurnLimit}
	turns, next, err := r.turns(ctx, p)
	if err != nil || next == constant.EmptyString || len(turns) == constant.ClientEmptyList {
		return turns, err
	}
	head := turns[constant.CodexFirstTurn]
	if head.ID == q.before || slices.ContainsFunc(head.Items, func(i item) bool { return i.ClientID == q.input.TaskID }) {
		return turns, nil
	}
	p.Limit, p.Cursor = constant.CodexTurnPageSize, next
	older, _, err := r.turns(ctx, p)
	if err != nil {
		return nil, err
	}
	return append(turns, older...), nil
}

func (q desktopTask) pending(ctx context.Context, r *rpc, id, queuedID string) bool {
	pending, err := r.queued(ctx, id, q.input.TaskID)
	return err == nil && pending != nil && pending.ID == queuedID && q.original(pending.Input)
}

func (q desktopTask) withdraw(ctx context.Context, r *rpc, id, queuedID string) {
	// 桌面端编辑排队消息时保留两个 ID。撤回前必须重读原文，不能只按 ID 删除。
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), constant.CodexInterruptTimeout)
	defer cancel()
	if !q.pending(cleanup, r, id, queuedID) {
		return
	}
	p := parameters{ThreadID: id, QueuedSubmissionID: queuedID}
	_, _ = r.call(cleanup, constant.CodexQueueDelete, p) //nolint:errcheck // 清理失败保留原错误。
}

func (q desktopTask) follow(ctx context.Context, r *rpc, current thread, queuedID string) error {
	var s stream
	defer func() {
		if s.turnID == constant.EmptyString {
			q.withdraw(ctx, r, current.ID, queuedID)
		}
	}()
	lastActive := time.Now()
	lastCheck := lastActive
	ticks := time.Tick(time.Second)
	for {
		if err := q.target.Check(q.input); err != nil {
			return err
		}
		turns, err := q.poll(ctx, r, current.ID)
		if err != nil {
			return err
		}
		state, err := q.update(&s, current, turns)
		if err != nil || state == enum.AgentLiveIdle {
			return err
		}
		if state == enum.AgentStateRunning {
			lastActive = time.Now()
		}
		if s.turnID == constant.EmptyString && time.Since(lastCheck) >= time.Minute {
			if !q.pending(ctx, r, current.ID, queuedID) {
				return native.ErrHistoryChanged
			}
			lastCheck = time.Now()
		}
		// 已匹配回合偶尔缺少可读的进度标记，留出更长时间等待最终结果。
		timeout := time.Minute
		if s.turnID != constant.EmptyString {
			timeout = constant.CodexConfirmationTimeout
		}
		if time.Since(lastActive) >= timeout {
			return context.DeadlineExceeded
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticks:
		}
	}
}

func (q desktopTask) update(s *stream, current thread, turns []turn) (string, error) {
	t, err := q.match(turns)
	if err != nil {
		return constant.EmptyString, err
	}
	if t == nil {
		if s.turnID != constant.EmptyString {
			return constant.EmptyString, native.ErrHistoryChanged
		}
		// 前一轮仍在执行时，原生队列尚未轮到本次消息。
		if len(turns) > constant.ClientEmptyList && turnState(sessionRoot(), current, turns[constant.CodexFirstTurn]) == enum.AgentStateRunning {
			return enum.AgentStateRunning, nil
		}
		return enum.AgentStateQueued, nil
	}
	if s.turnID == constant.EmptyString {
		*s = stream{
			threadID: current.ID, turnID: t.ID, cwd: q.target.CWD, emit: q.emit,
			messageID: native.VisibleID(q.input.TaskID, current.ID, t.ID),
			messages:  map[string]*output{}, structured: q.target.Model != nil || q.input.FollowNative,
		}
		now := time.Now().UTC()
		if err := q.emit(wire.Event{
			Type: enum.AgentEventUser, MessageID: q.input.TaskID, Text: q.input.Text, CreatedAt: &now,
		}); err != nil {
			return constant.EmptyString, err
		}
	}
	if t.ID != s.turnID {
		return constant.EmptyString, native.ErrTargetChanged
	}
	state := turnState(sessionRoot(), current, *t)
	switch state {
	case enum.AgentLiveIdle:
		return state, s.finish(*t)
	case enum.AgentStateInterrupted:
		return state, context.Canceled
	case enum.AgentStateFailed:
		return state, native.ErrNative
	case enum.AgentStateRunning:
		return state, s.snapshot(*t)
	}
	return state, nil
}

// 原生历史提供完整快照。复用流式块的去重与可见性检查，完成时再由 finish 核对最终内容。
func (s *stream) snapshot(t turn) error {
	if err := s.checkDisplay(t); err != nil {
		return err
	}
	for _, i := range t.Items {
		if i.ID == constant.EmptyString || i.Type == constant.CodexUserMessage || i.hidden() {
			continue
		}
		if i.Status == constant.CodexInProgress && i.Type != constant.CodexAgentMessage {
			if err := s.begin(i); err != nil {
				return err
			}
			continue
		}
		if err := s.complete(i, true); err != nil {
			return err
		}
	}
	return nil
}
