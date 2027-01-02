package agentcodex_test

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/codex"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

// ARIS_TEST_REAL_CODEX=1 go test -count=1 -run TestCodexLocalQueue ./test/e2e/agentcodex
// 用第二个官方 app-server 扮演桌面进程，模型请求只发往回环地址。
func TestCodexLocalQueue(t *testing.T) {
	if os.Getenv("ARIS_TEST_REAL_CODEX") != "1" {
		t.Skip("需要显式启用本机 Codex CLI")
	}
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_CODEX_BIN", bin)
	target, task := session(t, "create", "real_codex.sh")
	if err := os.Mkdir(filepath.Join(target.CWD, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("fixtures/response.sse")
	if err != nil {
		t.Fatal(err)
	}
	body = append(body, '\n', '\n')
	followup := strings.NewReplacer("桌面回复", "续聊回复", "msg_1", "msg_2", "resp_1", "resp_2").Replace(string(body))
	var requests atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if requests.Add(1) == 1 {
			_, _ = w.Write(body)
			return
		}
		_, _ = io.WriteString(w, followup)
	}))
	defer model.Close()
	t.Setenv("TEST_ENDPOINT", model.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 55*time.Second)
	defer cancel()
	adapter := codex.NewWithDesktop(target.Binary, func(_ context.Context, id string) error {
		if target.NativeID == "" {
			loadDesktopThread(ctx, t, target, id)
			target.NativeID = id
		} else if id != target.NativeID {
			t.Fatalf("续聊时打开了其他会话 %s", id)
		}
		return nil
	})
	run := func(want string, count int32) {
		t.Helper()
		var answer string
		var events []string
		err := adapter.Run(ctx, target, task, func(e wire.Event) error {
			events = append(events, e.Type)
			if e.Part != nil && e.Part.Type == "text" {
				answer += e.Part.Text
			}
			if e.Type == "delta" {
				answer += e.Text
			}
			return nil
		})
		if err != nil || requests.Load() != count || answer != want || len(events) == 0 || events[len(events)-1] != "done" {
			t.Fatalf("实际投递次数 %d，回复 %q，事件 %v，错误 %v", requests.Load(), answer, events, err)
		}
	}
	run("桌面回复", 1)
	// 模拟桌面端的 app-server 仍持有写锁，续聊必须交给它执行。
	task.Action, task.Text, task.Title = "send", "继续对话", ""
	task.TaskID = "90f505a8-2a28-47ef-82d0-0bdf1442d41e"
	task.SessionID = native.SessionID(task.Harness, task.WorkspaceID, target.NativeID)
	snapshot, err := adapter.Scan(ctx, target.CWD)
	if err != nil || len(snapshot.Sessions) != 1 || snapshot.Sessions[0].ID != target.NativeID {
		t.Fatalf("未找到刚创建的会话 %v", err)
	}
	current := snapshot.Sessions[0]
	task.ModelKey, task.Effort, task.FollowNative = current.ModelKey, current.Effort, false
	target.Capabilities, target.Effort = current.Capabilities, current.Effort
	for _, m := range snapshot.Models {
		if m.Option.Key == current.ModelKey {
			target.Model = &m
			break
		}
	}
	if target.Model == nil || target.Effort != "high" {
		t.Fatalf("未识别原生会话的模型与档位 %s %s", current.ModelKey, current.Effort)
	}
	run("续聊回复", 2)
}

func loadDesktopThread(ctx context.Context, t *testing.T, target native.Target, id string) {
	t.Helper()
	cmd, in, out, err := native.Start(ctx, target.Binary, target.CWD, []string{"app-server"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { native.Close(cmd, in, out) })
	frames := bufio.NewScanner(out)
	for _, call := range []struct {
		ID     int            `json:"id,omitempty"`
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}{
		{1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "test_desktop", "version": "0.1"}}},
		{0, "initialized", map[string]any{}},
		{2, "thread/resume", map[string]any{
			"threadId": id, "excludeTurns": true, "config": map[string]string{"model_reasoning_effort": "high"},
		}},
	} {
		line, err := sonic.Marshal(call)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := in.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
		if call.ID == 0 {
			continue
		}
		var frame struct {
			ID    int                    `json:"id"`
			Error sonic.NoCopyRawMessage `json:"error"`
		}
		for frames.Scan() {
			if err := sonic.Unmarshal(frames.Bytes(), &frame); err != nil {
				t.Fatal(err)
			}
			if frame.ID == call.ID {
				break
			}
		}
		if frame.ID != call.ID || len(frame.Error) > 0 {
			t.Fatalf("桌面 %s 应答异常 %s %v", call.Method, frame.Error, frames.Err())
		}
	}
	go func() { _, _ = io.Copy(io.Discard, out) }()
}
