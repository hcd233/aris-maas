package agentconnection_test

import (
	"strings"
	"testing"
	"time"

	"github.com/hcd233/aris-maas/internal/application/agentconnection/command"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/query"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func TestAgentHarnessPermissions(t *testing.T) {
	t.Parallel()
	id := strings.Repeat("a", 64)
	actor := port.Actor{MachineID: id, UserID: 1, APIKeyID: 1}
	for _, harness := range []string{"codex", "pi", "dsh", "unknown"} {
		known := harness != "unknown"
		full := harness == "codex" || harness == "pi"
		task := wire.TaskInput{TaskID: v2TaskID, MachineID: id, Harness: harness, WorkspaceID: id, SessionID: id}
		check := func(valid bool) {
			t.Helper()
			if task.Valid() != valid {
				t.Errorf("task %+v: want valid=%t", task, valid)
			}
		}
		task.Action = "history"
		check(known)
		task.Action, task.Title = "rename", "new"
		check(full)
		task.Action, task.Title = "archive", ""
		check(full)
		for _, action := range []string{"send", "create"} {
			if action == "create" {
				task.SessionID = ""
			}
			task.Action, task.Text = action, "hello"
			check(known)
			task.ModelKey = "B"
			check(full)
			task.ModelKey, task.FollowNative = "", true
			check(full)
			task.FollowNative = false
			if action == "create" {
				task.Title = "title"
				check(full)
			}
		}

		catalog := wire.CatalogQuery{MachineID: id, Harness: harness, CatalogID: v2TaskID}
		if err := query.ValidateCatalog(actor, catalog); (err == nil) != known {
			t.Errorf("%s catalog: %v", harness, err)
		}
		window := wire.LiveInput{BootID: v2TaskID, LiveUpdate: wire.LiveUpdate{
			Target: wire.Target{MachineID: id, Harness: harness, WorkspaceID: id, SessionID: id},
			Seq:    1, WatchID: v2TaskID,
			LiveWindow: wire.LiveWindow{State: "idle", Messages: []wire.Message{}, ActiveMessageIDs: []string{}},
		}}
		if err := command.ValidateLive(actor, window); (err == nil) != known {
			t.Errorf("%s live: %v", harness, err)
		}
	}
}

func TestAgentDSHReport(t *testing.T) {
	t.Parallel()
	id := strings.Repeat("a", 64)
	actor := port.Actor{MachineID: id, UserID: 1, APIKeyID: 1}
	report := wire.ReportInput{
		BootID: v2TaskID, Status: "ready", Generation: 1, Parts: 1,
		Capabilities: []string{"history", "send", "create"},
		Workspaces:   []wire.Workspace{{WorkspaceID: id, Path: "/demo", Available: true}},
		Sessions: []wire.Session{{
			WorkspaceID: id, SessionID: id, Title: "session", UpdatedAt: time.Now(),
			Capabilities: []string{"history", "send"},
		}},
	}
	for _, harness := range []string{"codex", "pi", "unknown", "dsh"} {
		report.Harness = harness
		if err := command.ValidateReport(actor, report); (err == nil) != (harness != "unknown") {
			t.Errorf("%s report: %v", harness, err)
		}
	}
	for _, mutate := range []func(*wire.ReportInput){
		func(r *wire.ReportInput) { r.Capabilities = []string{"archive"} },
		func(r *wire.ReportInput) { r.Capabilities = []string{"rename"} },
		func(r *wire.ReportInput) { r.Sessions[0].Capabilities = []string{"archive"} },
		func(r *wire.ReportInput) { r.Sessions[0].Capabilities = []string{"rename"} },
		func(r *wire.ReportInput) { r.Sessions[0].Capabilities = []string{"create"} },
		func(r *wire.ReportInput) { r.ModelSelection = true },
		func(r *wire.ReportInput) { r.Sessions[0].ModelKey = "B" },
		func(r *wire.ReportInput) { r.Sessions[0].FollowNative = true },
	} {
		in := report
		in.Sessions = []wire.Session{report.Sessions[0]}
		mutate(&in)
		if command.ValidateReport(actor, in) == nil {
			t.Errorf("accepted unsupported dsh report %+v", in)
		}
	}
}
