package pi

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type reply struct {
	id         string
	at         int64
	stream     strings.Builder
	streamed   int
	body       *contents
	reason     string
	hidden     bool
	terminated map[string]bool
}

type turn struct {
	id         string
	text       string
	userTime   int64
	userParent string
	emit       func(wire.Event) error
	current    *reply
	nextID     int
	replies    []*reply
	bytes      int
	results    int
	legacy     bool
	settled    bool
	failed     bool
	ended      bool
}

func (t *turn) receive(f frame) error {
	if t.settled {
		return native.ErrNative
	}
	switch f.Type {
	case constant.PiMessageStart:
		if f.Message.Role == enum.RoleAssistant {
			if t.current != nil || t.userTime == constant.AgentUnsetTimestamp {
				return native.ErrNative
			}
			// 已发出的增量不能撤回。失败的消息也要占用独立标识。
			t.current = &reply{id: native.VisibleID(t.id, strconv.Itoa(t.nextID)), at: f.Message.Timestamp,
				hidden: f.Message.Hidden || f.Message.Redacted}
			t.ended = false
			t.nextID++
		}
	case constant.PiMessageUpdate:
		if f.Update.Type == constant.PiTextDelta {
			return t.delta(f.Update)
		}
	case constant.PiMessageEnd:
		return t.finish(f.Message)
	case constant.PiToolStart:
		return t.startTool(f)
	case constant.PiToolEnd:
		t.recordTermination(f)
	case constant.PiAgentEnd:
		t.ended = !f.Retry
		// 一次低层请求失败后 Pi 仍可能自动重试。
		hasError := slices.ContainsFunc(f.Messages, func(m message) bool {
			return m.Role == enum.RoleAssistant && !successful(m.Stop)
		})
		t.failed = t.ended && (t.failed || hasError)
	case constant.PiRetryEnd:
		if f.Success == nil || !*f.Success {
			t.failed = true
		}
	case constant.PiAgentSettled:
		return t.settle(f.Aborted)
	}
	return nil
}

func (t *turn) settle(aborted *bool) error {
	t.settled = true
	if aborted != nil && *aborted {
		return context.Canceled
	}
	if aborted == nil || !t.ended || t.current != nil || t.failed || len(t.replies) == constant.ClientEmptyList {
		return native.ErrNative
	}
	visible := slices.ContainsFunc(t.replies, func(out *reply) bool { return len(out.body.parts) > constant.ClientEmptyList })
	last := t.replies[len(t.replies)-constant.PiLastReplyOffset]
	if !visible || last.reason == constant.PiToolUse && !last.allTerminated() {
		return native.ErrNative
	}
	return nil
}

// 扩展可在 message_end 替换结果；提前的执行帧只提供终止证据，不发布内容。
func (t *turn) recordTermination(f frame) {
	out := t.active()
	if out == nil || out.reason != constant.PiToolUse || f.IsError == nil || out.body.index(f.CallID, f.ToolName) < constant.AgentFirstPart {
		return
	}
	if out.terminated == nil {
		out.terminated = map[string]bool{}
	}
	out.terminated[f.CallID] = f.Result.Terminate
}

func (out *reply) allTerminated() bool {
	if !out.body.completeTools() {
		return false
	}
	for call := range out.body.calls {
		if !out.terminated[call] {
			return false
		}
	}
	return true
}

func successful(reason string) bool {
	return reason == constant.PiStop || reason == constant.PiLength || reason == constant.PiToolUse
}

// Pi 的 thinking_delta/toolcall_delta 没有最终可见性。首段正文可实时发送，
// 其余块等 message_end 按内容索引一次定位，避免后面的正文抢在思考或工具之前。
func (t *turn) delta(u update) error {
	out := t.current
	if out == nil || u.Index < constant.AgentFirstPart {
		return native.ErrNative
	}
	t.bytes += len(u.Delta)
	if t.bytes > constant.PiMaxOutput {
		return native.ErrOutputLimit
	}
	out.streamed += len(u.Delta)
	if out.hidden || u.Index != constant.AgentFirstPart || u.Delta == constant.EmptyString {
		return nil
	}
	out.stream.WriteString(u.Delta)
	return t.appendText(out.id, u.Delta)
}

func (t *turn) appendText(id, text string) error {
	if t.legacy {
		return native.EmitDelta(id, text, t.emit)
	}
	p := wire.Part{ID: id, Type: enum.AgentPartText, Text: text}
	return native.EmitPart(id, enum.AgentOpAppend, p, t.emit)
}

// RPC 事件一经发送就可被回放。整轮落盘核验前只展示工具状态，避免泄露随后被隐藏的参数或结果。
func (out *reply) livePart(i int) wire.Part {
	p := out.body.visible(out.id, i)
	if p.Type == enum.AgentPartTool {
		p.Input, p.Output = nil, nil
	}
	return p
}

func (t *turn) publish(out *reply) error {
	var size int
	for _, p := range out.body.parts {
		if p.Type == enum.AgentPartText {
			size += len(p.Text)
		}
	}
	t.bytes += max(constant.ClientNoBytes, size-out.streamed)
	if t.bytes > constant.PiMaxOutput {
		return native.ErrOutputLimit
	}
	prefix := out.stream.String()
	if prefix != constant.EmptyString && (len(out.body.parts) == constant.ClientEmptyList || out.body.parts[constant.AgentFirstPart].Type != enum.AgentPartText) {
		return native.ErrNative
	}
	for i := range out.body.parts {
		part := out.livePart(i)
		if i == constant.AgentFirstPart && part.Type == enum.AgentPartText && strings.HasPrefix(part.Text, prefix) {
			if suffix := part.Text[len(prefix):]; suffix != constant.EmptyString {
				if err := t.appendText(out.id, suffix); err != nil {
					return err
				}
			}
			continue
		}
		if err := native.EmitPart(out.id, enum.AgentOpPut, part, t.emit); err != nil {
			return err
		}
	}
	out.stream.Reset()
	return nil
}

func (t *turn) active() *reply {
	if t.current != nil || len(t.replies) == constant.ClientEmptyList || t.failed || t.ended {
		return nil
	}
	return t.replies[len(t.replies)-constant.PiLastReplyOffset]
}

func (t *turn) startTool(f frame) error {
	out := t.active()
	if out == nil {
		return nil
	}
	i := out.body.index(f.CallID, f.ToolName)
	if i < constant.AgentFirstPart || len(f.Args) == constant.ClientNoBytes {
		return nil
	}
	p := out.body.parts[i]
	if p.Input != nil || p.Redacted || p.Phase != enum.AgentToolStarted {
		return nil
	}
	p.Input, p.Redacted = arguments(f.Args)
	safe, err := native.SafePart(p)
	if err != nil {
		return err
	}
	out.body.parts[i] = safe
	return nil
}

func (t *turn) completeTool(m message) error {
	// partialResult 的累加语义由工具定义，不把它当成已确认的输出。
	out := t.active()
	if out == nil {
		return nil
	}
	i := out.body.apply(m.outcome())
	if i < constant.AgentFirstPart {
		return nil
	}
	return native.EmitPart(out.id, enum.AgentOpPut, out.livePart(i), t.emit)
}

func (t *turn) finish(m message) error {
	switch m.Role {
	case enum.RoleUser:
		text, err := m.text()
		if err != nil || text != t.text || t.userTime != constant.AgentUnsetTimestamp || m.Timestamp <= constant.AgentUnsetTimestamp {
			return native.ErrNative
		}
		t.userTime = m.Timestamp
	case constant.PiRoleToolResult:
		return t.completeTool(m)
	case enum.RoleAssistant:
		out := t.current
		t.current = nil
		if out == nil || out.at <= constant.AgentUnsetTimestamp || out.at != m.Timestamp {
			return native.ErrNative
		}
		if !successful(m.Stop) {
			t.failed = true
			return nil
		}
		m.Hidden = m.Hidden || out.hidden
		body, err := m.project()
		if err != nil {
			return native.ErrNative
		}
		out.body, out.reason = body, m.Stop
		t.replies = append(t.replies, out)
		return t.publish(out)
	}
	return nil
}

// 只匹配原叶之后追加的这一轮，防止相同问题、旧回复或旁支冒充已保存的输出。
func (t *turn) verify(before, after *session) ([]node, error) {
	added := []node{}
	for id := after.leaf; id != before.leaf; {
		if _, old := before.nodes[id]; old || id == constant.EmptyString {
			return nil, native.ErrNative
		}
		n := after.nodes[id]
		id = n.parent
		if n.visible.Role == enum.RoleAssistant && !successful(n.stop) && len(added) == constant.ClientEmptyList {
			return nil, native.ErrNative
		}
		if n.visible.Role == enum.RoleUser || n.visible.Role == enum.RoleAssistant && successful(n.stop) {
			added = append(added, n)
		}
	}
	slices.Reverse(added)
	if len(added) != len(t.replies)+constant.PiUserMessageCount {
		return nil, native.ErrNative
	}
	first := added[constant.PiUserMessageIndex]
	if first.visible.Role != enum.RoleUser || first.visible.Text != t.text || first.at != t.userTime {
		return nil, native.ErrNative
	}
	t.userParent = first.parent
	replies := added[constant.PiUserMessageCount:]
	for i, out := range t.replies {
		n := replies[i]
		if n.visible.Role != enum.RoleAssistant || n.body == nil || n.at != out.at || n.stop != out.reason {
			return nil, native.ErrNative
		}
		if err := t.verifyParts(out, n.body); err != nil {
			return nil, err
		}
	}
	return replies, nil
}

func samePartID(a, b wire.Part) bool {
	return a.ID == b.ID && a.Type == b.Type && a.Name == b.Name && a.CallID == b.CallID
}

func (t *turn) verifyParts(out *reply, saved *contents) error {
	if len(saved.parts) != len(out.body.parts) {
		return native.ErrNative
	}
	for i, p := range saved.parts {
		live := out.body.parts[i]
		if !samePartID(p, live) || p.Text != live.Text {
			return native.ErrNative
		}
		if p.Type != enum.AgentPartTool {
			continue
		}
		if p.Input != nil && !sameDetail(p.Input, live.Input) {
			return native.ErrNative
		}
		if p.Phase != live.Phase && (out.body.explicit[i] || live.Phase != enum.AgentToolStarted) {
			return native.ErrNative
		}
		if out.body.explicit[i] && !sameDetail(p.Output, live.Output) {
			return native.ErrNative
		}
		if p.Phase != enum.AgentToolStarted {
			t.results++
		}
	}
	return nil
}

// 只发布落盘确认可见的详情，缺省的字段不从 RPC 补回。
func (t *turn) fillTools(saved []node) error {
	for i, out := range t.replies {
		body := saved[i].body
		for j, p := range body.parts {
			if p.Type != enum.AgentPartTool {
				continue
			}
			live := out.body.parts[j]
			part := body.visible(out.id, j)
			part.Redacted = part.Redacted || live.Redacted
			part.Truncated = part.Truncated || live.Truncated
			if err := native.EmitPart(out.id, enum.AgentOpPut, part, t.emit); err != nil {
				return err
			}
		}
	}
	return nil
}
