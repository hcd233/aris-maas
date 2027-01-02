package agentconnection_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func startDSHHost(t *testing.T, s *agentStack) io.Writer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 90*time.Second)
	t.Cleanup(cancel)
	host := exec.CommandContext(ctx, "node", "fixtures/dsh-host.mjs")
	host.Env, host.Stderr = s.env, os.Stderr
	in, err := host.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		if err := host.Wait(); err != nil {
			t.Error("DSH 宿主退出异常", err)
		}
	})
	if ready, err := bufio.NewReader(out).ReadString('\n'); err != nil || ready != "ready\n" {
		t.Fatal("DSH 插件未就绪", ready, err)
	}
	return in
}

func dshCatalog(t *testing.T, s *agentStack, task wire.TaskInput, count int) wire.CatalogPage {
	t.Helper()
	deadline := time.After(12 * time.Second)
	tick := time.Tick(100 * time.Millisecond)
	for {
		page := agentCatalog(t, s.b, task)
		if len(page.Sessions) == count && !slices.ContainsFunc(page.Sessions, func(row wire.Session) bool {
			return row.Busy || !slices.Contains(row.Capabilities, "history")
		}) {
			return page
		}
		select {
		case <-deadline:
			t.Fatal("DSH 清单未同步", page, s.run(t, "status"))
		case <-tick:
		}
	}
}

func checkDSHLive(t *testing.T, s *agentStack, host io.Writer, task wire.TaskInput) {
	t.Helper()
	path := "/live/stream?machineId=" + task.MachineID + "&harness=dsh&workspaceId=" + task.WorkspaceID + "&sessionId=" + task.SessionID
	resp := s.b.web(t, path, nil)
	defer resp.Body.(io.Closer).Close()
	reader := bufio.NewReader(resp.Body)
	for _, want := range []string{"回答 second", "桌面更新"} {
		for {
			line, err := readAgentData(t, reader)
			var frame wire.LiveFrame
			if err != nil || sonic.Unmarshal(line, &frame) != nil || frame.Type == "unavailable" || bytes.Contains(line, []byte("PRIVATE")) {
				t.Fatal("DSH 旁观失败", string(line), err)
			}
			if frame.Type == "window" && frame.LiveUpdate != nil && len(frame.Messages) > 0 && frame.Messages[len(frame.Messages)-1].Text == want {
				break
			}
		}
		if want == "回答 second" {
			if _, err := io.WriteString(host, "external\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAgentDSHDesktop(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	s := startAgentStack(t, "codex")
	raw := s.run(t, "status")
	for _, name := range []string{"codex", "pi", "dsh"} {
		node, err := sonic.GetFromString(raw, name, "status")
		if err != nil {
			t.Fatal("缺少工具状态", name, raw, err)
		}
		status, err := node.String()
		if err != nil || name == "dsh" && status != "missing" {
			t.Fatal("未安装时也应返回三项工具状态", raw, err)
		}
	}
	boot := s.boot(t)
	profile := filepath.Join(s.home, ".dsh", "profiles", "desktop")
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("没有桌面配置时不应创建 DSH 目录", err)
	}
	if err := os.MkdirAll(filepath.Dir(profile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(profile, os.DirFS("fixtures/dsh-desktop")); err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(profile, "cordis.patch.yml")
	original, err := os.ReadFile(patch)
	if err != nil {
		t.Fatal(err)
	}
	// 重启沿用初次启动时的设备授权，无需为后来安装的 DSH 另行启用。
	s.run(t, "restart")
	for tick, deadline := time.Tick(100*time.Millisecond), time.After(10*time.Second); ; {
		data, err := os.ReadFile(patch)
		if err == nil && bytes.Count(data, []byte("aris-bridge")) == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("沿用已有设备授权时没有自动加载 DSH 桌面连接", err)
		case <-tick:
		}
	}
	if next := s.boot(t); next == boot {
		t.Fatal("未切换到新启动批次")
	}
	s.run(t, "start")
	host := startDSHHost(t, s)
	task := wire.TaskInput{MachineID: s.task.MachineID, Harness: "dsh"}
	page := dshCatalog(t, s, task, 2)
	if len(page.Workspaces) != 2 || page.Sessions[0].Title != page.Sessions[1].Title ||
		page.Sessions[0].SessionID == page.Sessions[1].SessionID || page.ModelSelection {
		t.Fatal("同名会话或空项目丢失", page)
	}
	run := func(in wire.TaskInput) []wire.StreamEvent {
		t.Helper()
		s.submit(t, in, false)
		events := readEvents(t, s.b.web(t, "/task/stream?id="+in.TaskID, nil), 0)
		if len(events) < 2 || events[len(events)-1].Type != "done" || bytes.Contains(agentJSON(t, events), []byte("PRIVATE")) {
			t.Fatal("DSH 任务未完成或泄露隐藏内容", in.Action, events)
		}
		return events
	}
	history := func(in wire.TaskInput) []wire.Message {
		t.Helper()
		in.TaskID, in.Action, in.Text = uuid.NewString(), "history", ""
		events := run(in)
		if events[0].Type != "history" || events[1].SessionID != in.SessionID {
			t.Fatal("DSH 历史错位", events)
		}
		return events[0].Messages
	}
	for _, row := range page.Sessions {
		in := task
		in.SessionID, in.WorkspaceID = row.SessionID, row.WorkspaceID
		in.TaskID, in.Action = uuid.NewString(), "history"
		window := run(in)[0]
		messages := window.Messages
		if len(messages) == 2 && messages[0].Text == "问题 second" {
			task = in
			continue
		}
		if len(messages) != 50 || messages[48].Text != "问题 first" || window.Before == nil {
			t.Fatal("长历史未提供游标")
		}
		in.TaskID, in.Before = uuid.NewString(), *window.Before
		older := run(in)[0]
		if len(older.Messages) != 7 || older.Messages[6].Text != "旧消息 6" || older.Before != nil {
			t.Fatal("历史翻页重复或遗漏")
		}
	}
	if task.SessionID == "" {
		t.Fatal("缺少第二个原生会话")
	}
	checkDSHLive(t, s, host, task)
	task.TaskID, task.Action, task.Text = uuid.NewString(), "send", "远程续聊"
	events := run(task)
	if len(events) != 4 || events[0].Type != "history" || len(events[0].Messages) != 4 ||
		events[1].Text != task.Text || events[2].Part == nil || events[2].Part.Text != "收到 远程续聊" ||
		events[3].SessionID != task.SessionID {
		t.Fatal("续聊偏离原会话", events)
	}
	create := wire.TaskInput{MachineID: task.MachineID, Harness: "dsh", Action: "create", Text: "空项目新建", TaskID: uuid.NewString()}
	for _, w := range page.Workspaces {
		if w.Path == filepath.Join(s.home, "empty") && w.Available {
			create.WorkspaceID = w.WorkspaceID
		}
	}
	if create.WorkspaceID == "" {
		t.Fatal("未发现空项目", page.Workspaces)
	}
	s.drop("allThree")
	s.submit(t, create, true)
	events = run(create)
	if len(events) != 4 || events[0].Type != "bound" || events[0].SessionID == "" || events[0].SessionID != events[3].SessionID {
		t.Fatal("未绑定新会话", events)
	}
	create.SessionID = events[0].SessionID
	page = dshCatalog(t, s, create, 3)
	if !slices.ContainsFunc(page.Sessions, func(row wire.Session) bool {
		return row.WorkspaceID == create.WorkspaceID && row.SessionID == create.SessionID
	}) {
		t.Fatal("新建结果未出现在所选项目中", page)
	}
	if messages := history(create); len(messages) != 2 || messages[0].Text != create.Text || messages[1].Text != "收到 空项目新建" {
		t.Fatal("新会话回读失败", messages)
	}
	calls := s.prompts(t)
	if len(calls) != 3 || calls[0].ID != "second" || calls[0].Text != task.Text ||
		calls[1].Harness != "create" || calls[1].Text != "empty" || calls[2].ID != calls[1].ID || calls[2].Text != create.Text {
		t.Fatal("断线后重复创建、重复发送或命中错误会话", calls)
	}

	s.run(t, "stop")
	if data, err := os.ReadFile(patch); err != nil || !bytes.Equal(original, data) {
		t.Fatal("停止后没有恢复桌面配置", err)
	}
	if err := os.Rename(profile, profile+".offline"); err != nil {
		t.Fatal(err)
	}
	s.run(t, "start")
	s.ready(t)
	if stale := agentCatalog(t, s.a, task); stale.CatalogID != "" {
		t.Fatal("移除桌面配置后重启仍可读取旧 DSH 清单", stale)
	}
	task.TaskID = uuid.NewString()
	agentRejected(t, s.a.web(t, "/task", agentJSON(t, task)), http.StatusOK, 10009)
}
