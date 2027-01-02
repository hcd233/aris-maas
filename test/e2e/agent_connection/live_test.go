package agentconnection_test

import (
	"bufio"
	"github.com/bytedance/sonic"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func (m *agentMachine) external(t *testing.T, harness, stage, session string) {
	t.Helper()
	path, err := filepath.Abs("fixtures/native.py")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "-ISB", path, "external", harness, stage, session) //nolint:gosec // 路径为仓库内固定夹具，参数由测试给出。
	cmd.Dir, cmd.Env = m.work, m.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

func (s *agentStack) externalSession(t *testing.T, harness, id string) wire.Target {
	t.Helper()
	deadline := time.After(5 * time.Second)
	tick := time.Tick(100 * time.Millisecond)
	for {
		machines := agentSuccess[wire.MachineList](t, s.b.web(t, "/machine/list", nil))
		for _, machine := range machines.Machines {
			for _, tool := range machine.Harnesses {
				if tool.Harness != harness || tool.SessionCount < 2 {
					continue
				}
				path := "/catalog?part=0&machineId=" + machine.MachineID + "&harness=" + harness + "&catalogId=" + tool.CatalogID
				page := agentSuccess[wire.CatalogPage](t, s.b.web(t, path, nil))
				for _, item := range page.Sessions {
					if item.Title == "外部会话 "+id {
						return wire.Target{MachineID: machine.MachineID, Harness: harness, WorkspaceID: item.WorkspaceID, SessionID: item.SessionID}
					}
				}
			}
		}
		select {
		case <-deadline:
			t.Fatalf("%s 未在周期扫描前发现外部会话", harness)
		case <-tick:
		}
	}
}

//nolint:paralleltest // 使用真实路由和独立的 CLI。
func TestAgentObserveNative(t *testing.T) {
	s := startAgentStack(t, "codex")
	s.b.http.Timeout = 7 * time.Second
	for _, h := range []string{"pi", "codex"} {
		t.Run(h, func(t *testing.T) {
			s.external(t, h, "create", "watch")
			target := s.externalSession(t, h, "watch")
			path := "/live/stream?machineId=" + target.MachineID + "&harness=" + h + "&workspaceId=" + target.WorkspaceID + "&sessionId=" + target.SessionID
			res := s.b.web(t, path, nil)
			stream := bufio.NewReader(res.Body)
			var last int64
			next := func(state, text string) wire.LiveFrame {
				t.Helper()
				for {
					data, err := readAgentData(t, stream)
					if err != nil {
						t.Fatalf("waiting %s: %v", text, err)
					}
					var frame wire.LiveFrame
					if sonic.Unmarshal(data, &frame) != nil || frame.Type == "unavailable" || strings.Contains(string(data), "PRIVATE") || strings.Contains(string(data), "FORBIDDEN") {
						t.Fatalf("bad frame %s", data)
					}
					if frame.Type != "window" {
						continue
					}
					if frame.LiveUpdate == nil || frame.Target != target || frame.Seq <= last {
						t.Fatal("invalid target or sequence")
					}
					last = frame.Seq
					if frame.State == state && strings.Contains(string(data), text) {
						return frame
					}
				}
			}
			next("running", "外部问题")
			s.external(t, h, "started", "watch")
			started := next("running", "读取文件")
			if len(started.ActiveMessageIDs) != 1 {
				t.Fatal("missing active tool row")
			}
			s.external(t, h, "finished", "watch")
			completed := next("running", "第二份结果")
			if completed.Messages[1].MessageID != started.Messages[1].MessageID {
				t.Fatal("lost original message")
			}
			s.external(t, h, "settled", "watch")
			if frame := next("idle", "读取完毕"); len(frame.ActiveMessageIDs) != 0 {
				t.Fatal("stale running state")
			}
			if h == "pi" {
				s.delayPiReport.Store(true)
				s.external(t, h, "replace", "watch")
				next("idle", "替换文件后的结果")
				if s.delayPiReport.Load() {
					t.Fatal("缺少迟到的清单")
				}
			}
			if len(s.prompts(t)) != 0 {
				t.Fatal("observation generated a task")
			}
		})
	}
}

//nolint:paralleltest // 使用真实路由和独立的 CLI。
func TestAgentExternalCatalog(t *testing.T) {
	s := startAgentStack(t, "codex")
	for _, harness := range []string{"codex", "pi"} {
		t.Run(harness, func(t *testing.T) {
			s.external(t, harness, "create", "outside")
			s.externalSession(t, harness, "outside")
		})
	}
	if len(s.prompts(t)) != 0 {
		t.Fatal("发现会话不应触发生成")
	}
}
