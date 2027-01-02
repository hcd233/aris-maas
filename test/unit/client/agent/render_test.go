package agent_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hcd233/aris-maas/internal/client/agent"
)

func TestAgentRender(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "1")
	check := func(out string, values ...string) {
		t.Helper()
		if strings.ContainsAny(out, "\x1b\r\t\u2028\u202e\u0085") || strings.Contains(out, "private-") || strings.Contains(out, "%!") {
			t.Fatalf("unsafe text: %q", out)
		}
		for _, value := range values {
			if !strings.Contains(out, value) {
				t.Errorf("missing %q in %q", value, out)
			}
		}
	}
	r := agent.Renderer{Width: 90, Color: true}
	state := agent.Status{BootID: "private-boot"}
	check(r.Status(agent.Status{}), "Stopped", "aris agent logs", "aris agent start")
	check(r.Status(state), "Registering", "aris agent logs")
	check(r.Stop(true), "Stopped", "aris agent start")
	check(r.Stop(false), "not running", "aris agent start")
	notice := r.Notice("https://example.invalid")
	before, after, ok := strings.Cut(notice, "[2/2]")
	if !ok || !strings.Contains(before, "[1/2]") || !strings.Contains(after, "connect") {
		t.Fatalf("missing startup stages: %s", notice)
	}
	check(before, "Aris Agent", "https://example.invalid", "Codex", "Pi", "aris agent stop",
		"permissions", "terminal", "titles", "archive",
		"models", "visible reasoning", "tool inputs and outputs",
		"online", "replay")

	state.PID, state.Active = 5821, 1
	state.Version, state.CWD = "v1.2.0\u202e", "/code/测试\x1b[31m\t\r\u0085\u2028"
	state.Codex = agent.ToolStatus{Status: "ready", Workspaces: 3, Sessions: 12}
	state.Pi = agent.ToolStatus{Status: "degraded", Workspaces: 1, Sessions: 4, Skipped: 2}
	state.DSH = agent.ToolStatus{Status: "missing"}
	out := r.Status(state)
	check(out, "Running", "Reconnecting", "PID", "5821", "v1.2.0", "/code/测试",
		"Active tasks", "Scan error", "aris agent logs --level warn --tail 20")
	if strings.Contains(out, "Stopped") || strings.Count(out, "Not reported") != 2 {
		t.Fatalf("lost live process or unknown times: %s", out)
	}
	check(out, "\n\n"+"Connection"+"\n  PID", "\n\n"+"Tools"+"\n  "+"Name")
	check(out, "DSH Desktop", "Not found")
	checkToolColumns(t, out, "Ready", "Scan error")
	if strings.Contains(out, "[31m") {
		t.Error("partial escape sequence in directory")
	}
	check(r.Start(state), "existing", "Reconnecting")
	state.Host, state.Name = "https://example.invalid", "test-host\x1b[2J\r"
	state.Connected = true
	state.LastHeartbeat = time.Date(2026, 12, 25, 14, 32, 6, 0, time.Local)
	state.LastSync = state.LastHeartbeat.Add(-time.Minute)
	state.Pi.Status, state.Pi.Skipped = "ready", 0
	state.DSH = agent.ToolStatus{Status: "ready"}
	check(r.Start(state), "Aris Agent", "Connected", "test-host", "PID", "5821", "Codex", "Pi", "DSH Desktop")
	out = r.Status(state)
	check(out, "Connected", "14:32:06", "14:31:06")
	if strings.Contains(out, "Reconnecting") || strings.Contains(out, "error") {
		t.Fatalf("healthy status: %s", out)
	}
	state.Pi = agent.ToolStatus{Status: "missing"}
	state.LastIssue, state.SyncFailed, state.LogFailed = "approval_required", true, true
	check(r.Status(state), "Not found", "approval", "Sync error",
		"Log write failed", "14:31:06", "aris agent logs")
	state.LastIssue = "private-unknown\x1b[2J"
	state.CWD = strings.Repeat("/目录", 22)
	for _, width := range []int{24, 40, 56} {
		r.Width = width
		out = r.Status(state)
		check(out, "Running", "Codex", "Pi", "DSH Desktop", "aris agent logs", "Skipped",
			"5821 (v1.2.0)", "Not found")
		if strings.Contains(out, "Start directory"+"\n\n") {
			t.Errorf("blank line between field and path at width %d", width)
		}
		check(r.Notice(state.Host), "aris agent stop")
		for line := range strings.SplitSeq(r.Notice(state.Host), "\n") {
			if line != "" && !strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "Aris Agent") &&
				!strings.HasPrefix(line, "[") && line != "Access and permissions" {
				t.Errorf("notice continuation lost indentation at %d: %q", width, line)
			}
		}
		check(r.Start(state), "aris agent status")
		check(r.Stop(false), "aris agent start")
		for _, rendered := range []string{out, r.Notice(state.Host), r.Start(state), r.Stop(false)} {
			for line := range strings.SplitSeq(rendered, "\n") {
				if lipgloss.Width(line) > width {
					t.Errorf("line wider than %d: %q", width, line)
				}
			}
		}
	}
}

func TestAgentRenderLog(t *testing.T) {
	t.Parallel()
	r := agent.Renderer{Width: 24}
	entry := agent.LogEntry{
		Time:  time.Date(2026, 12, 25, 14, 32, 6, 0, time.Local).UTC(),
		Level: "warn", Event: "tool_degraded", Tool: "codex", Workspaces: 3, Sessions: 12, Skipped: 2,
	}
	out := r.Log(entry)
	for _, want := range []string{
		"2026-12-25T14:32:06.000", "\tWARN\tagent\ttool_degraded\t",
		`"tool": "codex"`, `"workspaces": 3`, `"sessions": 12`, `"skipped": 2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	entry.Workspaces, entry.Sessions = 0, 0 // 降级事件只有跳过数，目录和会话未测量。
	out = r.Log(entry)
	if !strings.Contains(out, `"skipped": 2`) || strings.Contains(out, "workspaces") || strings.Contains(out, "sessions") {
		t.Errorf("invented scan counts: %q", out)
	}
	entry = agent.LogEntry{Time: entry.Time, Level: "error", Event: "task_failed", Tool: "pi"}
	for _, reason := range []string{"queue_timeout", "interrupted", "target_changed", "busy", "unsupported", "approval_required", "native_error", "output_limit", "history_changed"} {
		entry.Reason = reason
		out = r.Log(entry)
		if !strings.Contains(out, "\tERROR\tagent\ttask_failed\t") || !strings.Contains(out, `"tool": "pi"`) ||
			!strings.Contains(out, `"reason": "`+reason+`"`) || strings.ContainsAny(out, "\n\r\x1b") {
			t.Errorf("%s: %q", reason, out)
		}
	}
	entry.Event = "private-message"
	if out := r.Log(entry); out != "" {
		t.Fatalf("rendered unsafe event: %q", out)
	}
}

func checkToolColumns(t *testing.T, out, ready, degraded string) {
	t.Helper()
	var statusCol, lastCol, rows int
	for line := range strings.SplitSeq(out, "\n") {
		for _, label := range []string{ready, degraded} {
			if before, _, ok := strings.Cut(line, label); ok {
				if rows == 0 {
					statusCol, lastCol = lipgloss.Width(before), lipgloss.Width(line)
				}
				if statusCol != lipgloss.Width(before) || lastCol != lipgloss.Width(line) {
					t.Errorf("misaligned status or counts: %s", out)
				}
				rows++
			}
		}
	}
	if rows != 2 {
		t.Fatalf("expected both tool rows: %s", out)
	}
}

// 固定精确输出断言使用的语言，真实进程的三语行为由 TestCLILocale 覆盖。
func TestMain(m *testing.M) {
	if err := os.Setenv("ARIS_LANG", "en"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
