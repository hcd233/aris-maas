package codex

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type turn struct {
	ID        string `json:"id"`
	ItemsView string `json:"itemsView"`
	Status    string `json:"status"`
	StartedAt int64  `json:"startedAt"`
	Items     []item `json:"items"`
}

func (i item) visible() (role, text string) {
	if i.hidden() {
		return constant.EmptyString, constant.EmptyString
	}
	switch i.Type {
	case constant.CodexAgentMessage:
		return enum.RoleAssistant, i.Text
	case constant.CodexUserMessage:
		var parts []part
		if sonic.Unmarshal(i.Content, &parts) != nil {
			return constant.EmptyString, constant.EmptyString
		}
		var body strings.Builder
		for _, part := range parts {
			if part.Type == constant.CodexTextType && !part.hidden() {
				body.WriteString(part.Text)
			}
		}
		return enum.RoleUser, body.String()
	}
	return constant.EmptyString, constant.EmptyString
}

func (r *rpc) baseline(ctx context.Context, target native.Target, in wire.TaskInput, emit func(wire.Event) error) error {
	method := constant.CodexThreadRead
	p := parameters{ThreadID: target.NativeID}
	if in.Action == enum.AgentActionSend {
		method = constant.CodexThreadResume
		p.ExcludeTurns = true
	}
	result, err := r.call(ctx, method, p)
	if err != nil {
		return err
	}
	if err := r.verify(result.Thread, target, in.Action); err != nil {
		return err
	}
	if method == constant.CodexThreadResume && result.Provider != r.provider {
		if target.Model != nil {
			return native.ErrTargetChanged
		}
		return native.ErrUnsupported
	}
	page, err := r.history(ctx, in, target)
	if err != nil {
		return err
	}
	return emit(page)
}

func (r *rpc) turns(ctx context.Context, p parameters) (turns []turn, next string, err error) {
	p.ItemsView, p.SortDirection = constant.CodexFull, constant.CodexDescending
	result, err := r.call(ctx, constant.CodexTurnsList, p)
	if err != nil {
		return nil, constant.EmptyString, err
	}
	if sonic.Unmarshal(result.Data, &turns) != nil || turns == nil {
		return nil, constant.EmptyString, native.ErrUnsupported
	}
	for _, t := range turns {
		if t.ItemsView != constant.CodexFull {
			return nil, constant.EmptyString, native.ErrUnsupported
		}
	}
	return turns, result.Next, nil
}

// Codex 的轮次倒序，轮内条目正序。跳过锚点之后的整页，取够一页可见消息即停止。
func (r *rpc) history(ctx context.Context, in wire.TaskInput, target native.Target) (wire.Event, error) {
	return r.historyPage(ctx, in, target, nil)
}

func (r *rpc) historyPage(ctx context.Context, in wire.TaskInput, target native.Target, latest *turn) (wire.Event, error) {
	id := target.NativeID
	p := parameters{ThreadID: id, Limit: constant.CodexTurnPageSize}
	seen := map[string]bool{}
	branch := id
	newer := []wire.Message{}
	for range constant.CodexMaxCursorPages {
		turns, next, err := r.turns(ctx, p)
		if err != nil {
			return wire.Event{}, err
		}
		if in.Action == enum.AgentActionSend && slices.ContainsFunc(turns, func(t turn) bool { return t.Status == constant.CodexInProgress }) {
			return wire.Event{}, native.ErrBusy
		}
		if latest != nil && p.Cursor == constant.EmptyString && len(turns) > constant.ClientEmptyList {
			*latest = turns[constant.CodexFirstTurn]
		}
		older, stable := visible(turns, target)
		if !stable {
			branch = constant.EmptyString
		}
		messages := slices.Concat(older, newer)
		page, err := native.History(in, branch, messages)
		if next == constant.EmptyString || page.Before != nil || (branch == constant.EmptyString && len(page.Messages) < len(messages)) {
			return page, err
		}
		if seen[next] {
			return wire.Event{}, native.ErrHistoryChanged
		}
		seen[next] = true
		p.Cursor = next
		if errors.Is(err, native.ErrHistoryChanged) && in.Before != constant.EmptyString {
			newer = nil
			continue
		}
		if err != nil {
			return wire.Event{}, err
		}
		newer = messages
	}
	return wire.Event{}, native.ErrOutputLimit
}

func visible(turns []turn, target native.Target) (messages []wire.Message, stable bool) {
	stable = true
	for _, t := range slices.Backward(turns) {
		group, ok := t.visibleMessages(target)
		stable = stable && ok
		messages = append(messages, group...)
	}
	return messages, stable
}

func (t turn) visibleMessages(target native.Target) (messages []wire.Message, stable bool) {
	stable = true
	scope := native.VisibleID(target.NativeID, t.ID)
	seen := map[string]bool{}
	for _, i := range t.Items {
		if i.hidden() && i.ID != constant.EmptyString {
			seen[i.ID] = true
		}
	}
	var assistant *wire.Message
	for _, i := range t.Items {
		if seen[i.ID] || i.hidden() {
			continue
		}
		if i.ID != constant.EmptyString {
			seen[i.ID] = true
		}
		m, ok := t.message(i)
		if i.Type == constant.CodexUserMessage || !ok {
			if m.Text != constant.EmptyString {
				stable = stable && ok
				messages = append(messages, m)
				assistant = nil
			}
			continue
		}
		parts := i.parts(scope, target.CWD, false)
		if len(parts) == constant.ClientEmptyList {
			continue
		}
		if assistant == nil {
			m.Role, m.Text = enum.RoleAssistant, constant.EmptyString
			messages = append(messages, m)
			assistant = &messages[len(messages)-constant.CodexLastMessageOffset]
		}
		assistant.Parts = append(assistant.Parts, parts...)
	}
	// 仅有一段正文的旧记录继续使用 v1 文本形式。
	for idx := range messages {
		m := &messages[idx]
		if len(m.Parts) == constant.AgentSinglePart && m.Parts[constant.AgentFirstPart].Type == enum.AgentPartText {
			m.Text, m.Parts = m.Parts[constant.AgentFirstPart].Text, nil
		}
	}
	return messages, stable
}

func (t turn) message(i item) (wire.Message, bool) {
	role, text := i.visible()
	at := time.Unix(t.StartedAt, constant.CodexNoNanoseconds).UTC()
	if i.StartedAtMS > constant.AgentUnsetTimestamp {
		at = time.UnixMilli(i.StartedAtMS).UTC()
	}
	stable := t.ID != constant.EmptyString && i.ID != constant.EmptyString && !strings.ContainsRune(t.ID, constant.CodexInvalidIDRune)
	// 旧记录缺少原生标识时仅供当前窗口显示，同一时刻的歧义由 History 拒绝。
	id := t.ID + constant.CodexIdSeparator + i.ID
	if !stable {
		id = role + constant.CodexIdSeparator + strconv.FormatInt(at.UnixMilli(), constant.DecimalBase)
	}
	return wire.Message{MessageID: id, Role: role, Text: text, CreatedAt: at}, stable
}
