package command

import (
	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/query"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func ValidateLive(actor port.Actor, in wire.LiveInput) error {
	if err := ValidateDevice(actor, in.BootID); err != nil {
		return err
	}
	if err := query.ValidateLatest(actor, in.Target); err != nil {
		return err
	}
	if in.Target.MachineID != actor.MachineID || !wire.ValidTaskID(in.WatchID) {
		return ierr.ErrBadRequest
	}
	if in.Seq <= 0 || in.Seq > constant.AgentLiveMaxSeq || in.ActiveMessageIDs == nil {
		return ierr.ErrBadRequest
	}
	switch in.State {
	case enum.AgentStateRunning:
	case enum.AgentLiveIdle, enum.AgentStateFailed, enum.AgentStateInterrupted, enum.AgentLiveUnknown:
		if len(in.ActiveMessageIDs) > 0 {
			return ierr.ErrBadRequest
		}
	default:
		return ierr.ErrBadRequest
	}
	if in.HistoryRequired && (len(in.Messages) != 0 || in.Before != nil || len(in.ActiveMessageIDs) != 0) {
		return ierr.ErrBadRequest
	}
	if data, err := sonic.Marshal(in.LiveWindow); err != nil || len(data) > constant.AgentMaxHistoryBytes {
		return ierr.ErrBadRequest
	}
	if !validHistory(wire.Event{Type: enum.AgentEventHistory, Messages: in.Messages, Before: in.Before}) {
		return ierr.ErrBadRequest
	}
	active := map[string]bool{}
	for _, m := range in.Messages {
		if m.Role == enum.RoleAssistant {
			active[m.MessageID] = true
		}
	}
	for _, id := range in.ActiveMessageIDs {
		if !active[id] {
			return ierr.ErrBadRequest
		}
		delete(active, id)
	}
	return nil
}
