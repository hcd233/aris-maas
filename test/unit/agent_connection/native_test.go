package agentconnection_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/command"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/query"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func TestNativeProtocol(t *testing.T) {
	t.Parallel()
	actor := port.Actor{UserID: 1, APIKeyID: 2, MachineID: strings.Repeat("a", 64)}
	for _, name := range []string{"dsh", "minimax-code", "qoder-cn", "mcode", "qoder", "DSH", "other"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			known := name == "dsh" || name == "minimax-code" || name == "qoder-cn"
			send := wire.TaskInput{
				TaskID: uuid.NewString(), MachineID: actor.MachineID, Harness: name,
				WorkspaceID: strings.Repeat("b", 64), SessionID: strings.Repeat("c", 64), Action: "send", Text: "继续",
			}
			history := send
			history.Action, history.Text, history.Before = "history", "", "page2"
			target := wire.Target{Harness: name, MachineID: actor.MachineID, WorkspaceID: send.WorkspaceID, SessionID: send.SessionID}
			if send.Valid() != known || history.Valid() != known || (query.ValidateLatest(actor, target) == nil) != known {
				t.Fatal("续聊、分页和目标查询必须使用同一白名单")
			}
			for _, change := range []func(*wire.TaskInput){
				func(v *wire.TaskInput) { v.SessionID = "" },
				func(v *wire.TaskInput) { v.Action, v.SessionID = "create", "" },
				func(v *wire.TaskInput) { v.Action, v.Text, v.Title = "rename", "", "新标题" },
				func(v *wire.TaskInput) { v.Action, v.Text = "archive", "" },
				func(v *wire.TaskInput) { v.ModelKey = "A" },
				func(v *wire.TaskInput) { v.FollowNative = true },
				func(v *wire.TaskInput) { v.Text = " \n/reset" },
			} {
				in := send
				change(&in)
				if in.Valid() {
					t.Errorf("不应允许 %s 操作或覆盖本机设置", in.Action)
				}
			}
			report := wire.ReportInput{
				BootID: uuid.NewString(), Harness: name, Status: "ready", Version: "1", Generation: 1, Parts: 1,
				Capabilities: []string{"history", "send"}, Workspaces: []wire.Workspace{},
				Sessions: []wire.Session{{WorkspaceID: send.WorkspaceID, SessionID: send.SessionID, Title: "同名",
					UpdatedAt: time.Now(), Capabilities: []string{"history"}}},
			}
			if (command.ValidateReport(actor, report) == nil) != known {
				t.Fatal("上报白名单与派单不一致")
			}
			for _, change := range []func(*wire.ReportInput){
				func(v *wire.ReportInput) { v.Capabilities = []string{"history", "create"} },
				func(v *wire.ReportInput) { v.Capabilities = []string{"send"} },
				func(v *wire.ReportInput) { v.Sessions[0].Capabilities = []string{"history", "archive"} },
				func(v *wire.ReportInput) { v.Sessions[0].Capabilities = []string{"send"} },
				func(v *wire.ReportInput) { v.ModelSelection = true },
				func(v *wire.ReportInput) { v.Sessions[0].ModelKey = "A" },
			} {
				in := report
				in.Sessions = []wire.Session{report.Sessions[0]}
				change(&in)
				if command.ValidateReport(actor, in) == nil {
					t.Error("接受了越权清单")
				}
			}
		})
	}
}
