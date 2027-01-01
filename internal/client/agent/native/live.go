package native

import (
	"context"
	"slices"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type Observer interface {
	Read(context.Context) (wire.LiveWindow, error)
	Close()
}

type Observable interface {
	Observe(context.Context, Target, wire.TaskInput) (Observer, error)
}

// Window 仅保留最新输入之后、本次确认为活动的消息。旧回合遗留的调用不能复活。
func Window(page wire.Event, state string, active map[string]bool) wire.LiveWindow {
	result := wire.LiveWindow{Messages: page.Messages, Before: page.Before, State: state, ActiveMessageIDs: []string{}}
	if state == enum.AgentStateRunning {
		for _, m := range slices.Backward(page.Messages) {
			if m.Role == enum.RoleUser {
				break
			}
			if active[m.MessageID] {
				result.ActiveMessageIDs = append(result.ActiveMessageIDs, m.MessageID)
			}
		}
	}
	return result
}
