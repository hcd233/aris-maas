package agentconnection_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/command"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func TestAgentLiveValidation(t *testing.T) {
	t.Parallel()
	id := strings.Repeat("a", 64)
	actor := port.Actor{MachineID: id, UserID: 1, APIKeyID: 1}
	in := wire.LiveInput{BootID: uuid.NewString(), LiveUpdate: wire.LiveUpdate{
		Target: wire.Target{MachineID: id, Harness: "pi", SessionID: id, WorkspaceID: id}, WatchID: uuid.NewString(), Seq: 1,
		LiveWindow: wire.LiveWindow{State: "running", Messages: []wire.Message{{MessageID: "msg", Role: "assistant", Text: "hello", CreatedAt: time.Now()}}, ActiveMessageIDs: []string{"msg"}},
	}}
	if err := command.ValidateLive(actor, in); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*wire.LiveInput){
		func(v *wire.LiveInput) { v.Seq = 0 }, func(v *wire.LiveInput) { v.Target.MachineID = strings.Repeat("b", 64) },
		func(v *wire.LiveInput) { v.State = "idle" }, func(v *wire.LiveInput) { v.ActiveMessageIDs = []string{"absent"} },
		func(v *wire.LiveInput) { v.Messages = []wire.Message{} }, func(v *wire.LiveInput) { v.Messages[0].Text = strings.Repeat("x", 128*1024) },
	} {
		v := in
		mutate(&v)
		if command.ValidateLive(actor, v) == nil {
			t.Fatal("accepted invalid live window")
		}
	}
}
