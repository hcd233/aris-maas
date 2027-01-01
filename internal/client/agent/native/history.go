package native

import (
	"math"
	"slices"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

var (
	ErrHistoryChanged = ierr.New(ierr.ErrValidation, enum.AgentReasonHistoryChanged)
	ErrOutputLimit    = ierr.New(ierr.ErrQuotaExceeded, enum.AgentReasonOutputLimit)
)

// History 从正序的原生可见消息取一页。branch 取稳定分支根，无法稳定标识时传空禁用翻页。
func History(in wire.TaskInput, branch string, messages []wire.Message) (wire.Event, error) {
	scope := tupleID(in.MachineID, in.Harness, in.WorkspaceID, in.SessionID, branch)
	if in.Before != constant.EmptyString {
		anchor := slices.IndexFunc(messages, func(m wire.Message) bool { return tupleID(scope, m.MessageID) == in.Before })
		if branch == constant.EmptyString || anchor < constant.NativeFirstMessage {
			return wire.Event{}, ErrHistoryChanged
		}
		messages = messages[:anchor]
	}
	page := wire.Event{Type: enum.AgentEventHistory, Messages: []wire.Message{}}
	// 在实发前 seq 未确定，按最大整数和非空游标预留页头。
	header, err := sonic.Marshal(wire.Event{Seq: math.MaxInt64, Type: page.Type, Before: &scope, Messages: page.Messages})
	if err != nil {
		return wire.Event{}, ErrNative
	}
	space := constant.AgentMaxHistoryBytes - len(header)
	seen := map[string]bool{}
	for idx, m := range slices.Backward(messages) {
		if len(page.Messages) == constant.AgentMaxHistoryCount || space <= constant.ClientNoBytes {
			break
		}
		if m.MessageID == constant.EmptyString || seen[m.MessageID] || m.CreatedAt.IsZero() || !projectMessage(&m) {
			return wire.Event{}, ErrNative
		}
		seen[m.MessageID] = true
		m.MessageID = tupleID(in.SessionID, m.MessageID)
		data, err := sonic.Marshal(m)
		if err != nil {
			return wire.Event{}, ErrNative
		}
		if len(data) > space && len(page.Messages) > constant.NativeEmptyPage {
			break
		}
		// 首条消息超出常规分页目标时独占一页，按任务回放额度完整交付。
		if len(data)+len(header)+constant.AgentEventReserve+constant.AgentTerminalReserve > constant.AgentMaxTaskBytes {
			return wire.Event{}, ErrOutputLimit
		}
		page.Messages = append(page.Messages, m)
		space -= len(data) + constant.NativeMessageSeparatorBytes
		if branch != constant.EmptyString && idx > constant.NativeFirstMessage {
			cursor := tupleID(scope, messages[idx].MessageID)
			page.Before = &cursor
		} else {
			page.Before = nil
		}
	}
	slices.Reverse(page.Messages)
	// 上报异步进行，不能等服务端拒收历史后才阻止本机发送 prompt。
	if !slices.IsSortedFunc(page.Messages, func(a, b wire.Message) int { return a.CreatedAt.Compare(b.CreatedAt) }) {
		return wire.Event{}, ErrNative
	}
	return page, nil
}

func projectMessage(m *wire.Message) bool {
	if m.Role != enum.RoleUser && m.Role != enum.RoleAssistant {
		return false
	}
	if m.Parts == nil {
		return m.Text != constant.EmptyString && utf8.ValidString(m.Text)
	}
	if m.Text != constant.EmptyString || len(m.Parts) == constant.ClientEmptyList {
		return false
	}
	seen := make(map[string]bool, len(m.Parts))
	m.Parts = slices.Clone(m.Parts)
	for i, p := range m.Parts {
		if seen[p.ID] || m.Role == enum.RoleUser && p.Type != enum.AgentPartText {
			return false
		}
		seen[p.ID] = true
		part, err := SafePart(p)
		if err != nil {
			return false
		}
		m.Parts[i] = part
	}
	return true
}

func prefix(text string, n int) string {
	if n <= constant.ClientNoBytes {
		return constant.EmptyString
	}
	if len(text) <= n {
		return text
	}
	for n > constant.ClientNoBytes && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

// EmitDelta 按 UTF-8 边界拆分，并为控制字符在批次内的 JSON 转义预留空间。
func EmitDelta(id, text string, emit func(wire.Event) error) error {
	if !utf8.ValidString(text) {
		return ErrNative
	}
	for text != constant.EmptyString {
		part := prefix(text, constant.NativeMaxDeltaBytes)
		if err := emit(wire.Event{Type: enum.AgentEventDelta, MessageID: id, Text: part}); err != nil {
			return err
		}
		text = text[len(part):]
	}
	return nil
}
