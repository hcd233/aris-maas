package codex

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type progress struct {
	ThreadID     string `json:"threadId"`
	TurnID       string `json:"turnId"`
	ItemID       string `json:"itemId"`
	Delta        string `json:"delta"`
	SummaryIndex int    `json:"summaryIndex"`
	ToModel      string `json:"toModel"`
	visibility
	Turn turn `json:"turn"`
	Item item `json:"item"`
}

type output struct {
	kind            string
	text            strings.Builder
	summaries       map[int]*strings.Builder
	tool            *wire.Part
	hasCommandDelta bool
	closed          bool
	hidden          bool
	emitted         bool
}

type stream struct {
	threadID     string
	turnID       string
	messageID    string
	legacyItemID string
	cwd          string
	structured   bool
	models       []native.Model
	record       func(string)
	messages     map[string]*output
	bytes        int
	emit         func(wire.Event) error
}

func (s *stream) startTurn(ctx context.Context, r *rpc, target native.Target, in wire.TaskInput) error {
	id, text := s.threadID, in.Text
	params := parameters{
		ThreadID: id,
		Input:    []textInput{{Type: constant.CodexTextType, Text: text, TextElements: []string{}}},
	}
	if target.Model != nil {
		params.Model, params.Effort = target.Model.ID, target.Effort
	}
	result, err := r.call(ctx, constant.CodexTurnStart, params)
	if err != nil {
		return err
	}
	if result.Turn.ID == constant.EmptyString || result.Turn.Status != constant.CodexInProgress {
		return native.ErrNative
	}
	s.turnID = result.Turn.ID
	s.messageID = native.VisibleID(in.TaskID, id, s.turnID)
	s.structured = target.Model != nil || in.FollowNative
	s.messages = map[string]*output{}
	if err := s.checkDisplay(result.Turn); err != nil {
		return err
	}
	if err := s.follow(ctx, r); err != nil {
		return err
	}
	// 完成通知可能只有摘要，必须再从原生持久历史读到同一轮。
	turns, _, err := r.turns(ctx, parameters{ThreadID: id, Limit: constant.CodexLatestTurnLimit})
	if err != nil {
		return err
	}
	if len(turns) == constant.ClientEmptyList || turns[constant.CodexFirstTurn].ID != s.turnID || turns[constant.CodexFirstTurn].Status != constant.CodexCompleted {
		return native.ErrNative
	}
	for _, saved := range turns[constant.CodexFirstTurn].Items {
		if role, body := saved.visible(); role == enum.RoleUser && body == text {
			return s.finish(turns[constant.CodexFirstTurn])
		}
	}
	return native.ErrNative
}

func (s *stream) follow(ctx context.Context, r *rpc) error {
	for {
		var f frame
		var err error
		if len(r.early) > constant.ClientEmptyList {
			f, r.early = r.early[constant.CodexFirstFrame], r.early[constant.CodexConsumedFrame:]
		} else {
			f, err = r.next(ctx)
		}
		if err == nil {
			var finished bool
			finished, err = s.receive(f)
			if finished {
				return err
			}
		}
		if err != nil || ctx.Err() != nil {
			stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), constant.CodexInterruptTimeout)
			_, _ = r.call(stop, constant.CodexTurnInterrupt, parameters{ThreadID: s.threadID, TurnID: s.turnID}) //nolint:errcheck // 保留原始失败原因，中断超时由自有进程回收兜底。
			cancel()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

func (s *stream) receive(f frame) (bool, error) {
	if !isTurnEvent(f.Method) {
		return false, nil
	}
	var p progress
	if sonic.Unmarshal(f.Params, &p) != nil {
		return false, native.ErrNative
	}
	if p.ThreadID != s.threadID {
		return false, nil
	}
	if f.Method == constant.CodexTurnCompleted {
		if p.Turn.ID != s.turnID {
			return false, nil
		}
		switch p.Turn.Status {
		case constant.CodexCompleted:
			return true, s.checkDisplay(p.Turn)
		case constant.CodexInterrupted:
			return true, context.Canceled
		default:
			return true, native.ErrNative
		}
	}
	if p.TurnID != s.turnID {
		return false, nil
	}
	if f.Method == constant.CodexModelRerouted {
		if !p.hidden() {
			s.reroute(p.ToModel)
		}
		return false, nil
	}
	if f.Method == constant.CodexItemStarted || f.Method == constant.CodexItemCompleted {
		if p.ItemID != constant.EmptyString && p.Item.ID != p.ItemID || strings.TrimSpace(p.Item.ID) == constant.EmptyString {
			return false, nil
		}
		p.ItemID = p.Item.ID
	}
	if p.Item.hidden() || p.hidden() {
		return false, s.hide(p.ItemID)
	}
	if f.Method == constant.CodexItemStarted {
		return false, s.begin(p.Item)
	}
	out := s.messages[p.ItemID]
	if out == nil || out.hidden || out.closed {
		return false, nil
	}
	if f.Method == constant.CodexItemCompleted {
		return false, s.complete(p.Item, false)
	}
	return false, s.delta(f.Method, p, out)
}

func (s *stream) delta(method string, p progress, out *output) error {
	if p.Delta == constant.EmptyString {
		return nil
	}
	switch {
	case method == constant.CodexAgentDelta && out.kind == constant.CodexAgentMessage:
		return s.append(p.ItemID, out, p.Delta)
	case method == constant.CodexSummaryDelta && out.kind == constant.CodexReasoning && p.SummaryIndex >= constant.ClientFirstIndex:
		if out.summaries == nil {
			out.summaries = map[int]*strings.Builder{}
		}
		if out.summaries[p.SummaryIndex] == nil {
			out.summaries[p.SummaryIndex] = &strings.Builder{}
		}
		return s.buffer(out.summaries[p.SummaryIndex], p.Delta)
	case method == constant.CodexCommandDelta && out.kind == constant.CodexCommandExecution:
		// 增量不保证完整，也可能含跨帧凭据。只记其存在和预算，不用它重建命令结果。
		out.hasCommandDelta = true
		return s.account(len(p.Delta))
	}
	return nil
}

func (s *stream) checkDisplay(t turn) error {
	for _, i := range t.Items {
		if i.hidden() {
			if err := s.hide(i.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// 隐藏决定不可逆，已发出的增量也不能撤回。迟到的隐藏标记必须终止本轮。
func (s *stream) hide(id string) error {
	if id == constant.EmptyString {
		return nil
	}
	if out := s.messages[id]; out != nil && out.emitted {
		return native.ErrNative
	}
	s.messages[id] = &output{hidden: true}
	return nil
}

func (s *stream) begin(i item) error {
	if s.messages[i.ID] != nil {
		return nil
	}
	out := &output{kind: i.Type}
	s.messages[i.ID] = out
	if i.Type == constant.CodexAgentMessage || i.Type == constant.CodexReasoning {
		return nil
	}
	parts := i.parts(s.messageID, s.cwd, true)
	if len(parts) == constant.ClientEmptyList {
		return nil
	}
	// 未完成时只发送名称和状态。保留已确认输入，以便完成帧省略该字段时补回。
	out.tool = &parts[constant.AgentFirstPart]
	start := parts[constant.AgentFirstPart]
	start.Input, start.Redacted, start.Truncated = nil, false, false
	return s.put(out, start)
}

func (s *stream) finish(t turn) error {
	if err := s.checkDisplay(t); err != nil {
		return err
	}
	// 先按原生 ID 复核所有已发正文，避免错误的回读消息被当作新回复追加。
	saved := map[string]*item{}
	for n := range t.Items {
		i := &t.Items[n]
		if i.Type != constant.CodexUserMessage && strings.TrimSpace(i.ID) != constant.EmptyString {
			saved[i.ID] = i
		}
	}
	for id, out := range s.messages {
		if out.kind != constant.CodexAgentMessage || !out.emitted {
			continue
		}
		i := saved[id]
		if i == nil || i.Type != constant.CodexAgentMessage || !strings.HasPrefix(i.Text, out.text.String()) {
			return native.ErrNative
		}
	}
	var visible bool
	for _, i := range t.Items {
		if saved[i.ID] == nil {
			continue
		}
		if err := s.complete(i, true); err != nil {
			return err
		}
		if out := s.messages[i.ID]; out != nil && out.kind == i.Type && out.emitted {
			visible = visible || i.Type != constant.CodexAgentMessage || strings.TrimSpace(i.Text) != constant.EmptyString
		}
	}
	if !visible {
		return native.ErrNative
	}
	return nil
}

// 只有已声明的实时条目或经回读确认的本轮条目才可完成。完成快照优先于缓冲分片。
func (s *stream) complete(i item, persisted bool) error {
	out := s.messages[i.ID]
	if out == nil {
		out = &output{kind: i.Type}
		s.messages[i.ID] = out
	}
	if out.hidden || out.kind != i.Type {
		return nil
	}
	if i.Type == constant.CodexAgentMessage {
		return s.completeText(i, out)
	}
	if out.closed && out.emitted && out.tool == nil {
		return nil
	}
	out.closed = true
	if i.Type == constant.CodexReasoning && len(i.Summary) == constant.ClientEmptyList {
		for _, index := range slices.Sorted(maps.Keys(out.summaries)) {
			i.Summary = append(i.Summary, out.summaries[index].String())
		}
	}
	for _, p := range i.parts(s.messageID, s.cwd, false) {
		if out.tool != nil && !out.matchTool(&p) {
			continue
		}
		if out.hasCommandDelta && !persisted && i.Output == nil {
			continue // 先保存输入和终态；等同一调用的持久快照，不提前发布残缺结果。
		}
		out.hasCommandDelta = false
		if err := s.put(out, p); err != nil {
			return err
		}
	}
	return nil
}

// 只保留仍缺输出的工具快照。回读可补足一次结果，但不能改变已确认的身份、状态和输入。
func (out *output) matchTool(p *wire.Part) bool {
	prior := out.tool
	if p.Name != prior.Name || p.CallID != prior.CallID || p.Phase == enum.AgentToolStarted {
		return false
	}
	completedBefore := prior.Phase != enum.AgentToolStarted
	if completedBefore && (p.Phase != prior.Phase || p.Output == nil && !out.hasCommandDelta) {
		return false
	}
	if p.Input == nil || completedBefore && prior.Input != nil {
		p.Input = prior.Input
		p.Redacted = p.Redacted || prior.Redacted
		p.Truncated = p.Truncated || prior.Truncated
	}
	out.tool = nil
	if p.Output == nil {
		out.tool = p
	}
	return true
}

func (s *stream) completeText(i item, out *output) error {
	extra, ok := strings.CutPrefix(i.Text, out.text.String())
	if !ok {
		return native.ErrNative
	}
	out.closed = true
	if strings.TrimSpace(i.Text) == constant.EmptyString || extra == constant.EmptyString {
		return nil
	}
	return s.append(i.ID, out, extra)
}

func (s *stream) account(size int) error {
	s.bytes += size
	if s.bytes > constant.CodexMaxOutputBytes {
		return native.ErrOutputLimit
	}
	return nil
}

func (s *stream) buffer(dst *strings.Builder, text string) error {
	if err := s.account(len(text)); err != nil {
		return err
	}
	dst.WriteString(text)
	return nil
}

func (s *stream) put(out *output, p wire.Part) error {
	s.structured, out.emitted = true, true
	return native.EmitPart(
		s.messageID,
		enum.AgentOpPut,
		p,
		s.emit,
	)
}

func (s *stream) append(id string, out *output, text string) error {
	if err := s.buffer(&out.text, text); err != nil {
		return err
	}
	out.emitted = true
	// 默认纯文本保留 delta。它对应的首个正文块以 messageId 为块 ID；转入 part 后仍按该 ID 追加。
	if !s.structured {
		if s.legacyItemID == constant.EmptyString {
			s.legacyItemID = id
		}
		if id == s.legacyItemID {
			return native.EmitDelta(s.messageID, text, s.emit)
		}
		s.structured = true
	}
	partID := s.messageID
	if id != s.legacyItemID {
		partID = native.VisibleID(s.messageID, id)
	}
	return native.EmitPart(
		s.messageID,
		enum.AgentOpAppend,
		wire.Part{ID: partID, Type: enum.AgentPartText, Text: text},
		s.emit,
	)
}
