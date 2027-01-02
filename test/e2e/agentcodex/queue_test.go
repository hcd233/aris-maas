package agentcodex_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hcd233/aris-maas/internal/client/agent/codex"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

const threadID = "01a2d51d-1234-7123-a321-123456789012"

func session(t *testing.T, action, fixture string) (native.Target, wire.TaskInput) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	script, err := os.ReadFile(filepath.Join("fixtures", fixture))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(home, "codex")
	if err := os.WriteFile(binary, script, 0o700); err != nil { //nolint:gosec // 临时模拟 app-server 需要执行权限。
		t.Fatal(err)
	}
	target := native.Target{
		Binary: binary, CWD: home, MachineID: strings.Repeat("a", 64),
		Harness: "codex", Capabilities: []string{action},
	}
	target.BinaryInfo, err = os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	target.DirInfo, err = os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	task := wire.TaskInput{
		TaskID: "90f505a8-2a28-47ef-82d0-0bdf1442d41d", MachineID: target.MachineID, Harness: target.Harness,
		Action: action, WorkspaceID: native.WorkspaceID(target.Harness, home), Text: "提交原文", FollowNative: true,
	}
	if action == "send" {
		target.NativeID = threadID
		task.SessionID = native.SessionID(target.Harness, task.WorkspaceID, threadID)
	} else {
		task.Title = "测试队列"
	}
	if err := target.Check(task); err != nil {
		t.Fatal(err)
	}
	return target, task
}

func TestCodexWriterConflict(t *testing.T) {
	t.Setenv("ARIS_CODEX_DESKTOP", "0")
	target, task := session(t, "send", "queue.py")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := codex.New(target.Binary).Run(ctx, target, task, func(wire.Event) error { return nil })
	if !errors.Is(err, native.ErrBusy) {
		t.Fatalf("桌面端持有写锁应提示忙，实际 %v", err)
	}
}

func TestCodexExplicitModelDoesNotQueue(t *testing.T) {
	t.Setenv("ARIS_CODEX_DESKTOP", "1")
	target, task := session(t, "send", "queue.py")
	task.ModelKey = native.ModelKey("codex", "local", "requested")
	task.FollowNative = false
	target.Model = &native.Model{
		ID: "requested", Provider: "local",
		Option: wire.ModelOption{Key: task.ModelKey, Name: "Requested", Efforts: []string{}},
	}
	adapter := codex.NewWithDesktop(target.Binary, func(context.Context, string) error {
		t.Fatal("队列会沿用桌面端模型，显式选模时禁止静默切换")
		return nil
	})
	err := adapter.Run(
		t.Context(),
		target,
		task,
		func(wire.Event) error { return nil },
	)
	if !errors.Is(err, native.ErrBusy) {
		t.Fatalf("应尝试独立执行并返回写锁冲突，实际 %v", err)
	}
}

func TestCodexQueueSelection(t *testing.T) {
	for _, test := range []struct {
		scenario, model, effort string
		wantErr                 error
	}{
		{"same-selection", "native-a", "high", nil},
		{"other-model", "native-b", "high", native.ErrBusy},
		{"other-effort", "native-a", "medium", native.ErrBusy},
		{"removed-effort", "native-a", "high", native.ErrTargetChanged},
		{"removed-model", "native-a", "high", native.ErrTargetChanged},
	} {
		t.Run(test.scenario, func(t *testing.T) {
			t.Setenv("TEST_SCENARIO", test.scenario)
			target, task := session(t, "send", "queue.py")
			task.ModelKey = native.ModelKey("codex", "local", test.model)
			task.FollowNative, task.Effort = false, test.effort
			target.Effort = task.Effort
			target.Model = &native.Model{
				ID: test.model, Provider: "local",
				Option: wire.ModelOption{Key: task.ModelKey, Name: test.model, Efforts: []string{"medium", "high"}},
			}
			adapter := codex.NewWithDesktop(target.Binary, func(context.Context, string) error {
				if test.wantErr != nil {
					t.Fatal("模型或档位不再匹配，不能交接")
				}
				return os.WriteFile(filepath.Join(target.CWD, "opened"), nil, 0o600)
			})
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			var done bool
			err := adapter.Run(ctx, target, task, func(e wire.Event) error {
				done = e.Type == "done"
				return nil
			})
			raw, readErr := os.ReadFile(filepath.Join(target.CWD, "calls"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			calls := string(raw)
			queue := test.wantErr == nil
			if !errors.Is(err, test.wantErr) || done != queue || strings.Contains(calls, "thread/queue/add") != queue ||
				strings.Contains(calls, "thread/resume") != errors.Is(test.wantErr, native.ErrBusy) {
				t.Fatalf("模型与档位必须和原生配置保持一致，实际 %v，调用 %s", err, calls)
			}
			if !errors.Is(test.wantErr, native.ErrBusy) && !strings.Contains(calls, "model/list") {
				t.Fatal("交接前未确认模型与档位仍然可用")
			}
		})
	}
}

func TestCodexDesktopQueue(t *testing.T) {
	for _, test := range []struct {
		action, scenario string
	}{
		{"create", "normal"},
		{"send", "normal"},
		{"send", "snapshot"},
		{"send", "lost-reply"},
		{"send", "mismatch"},
		{"send", "multipart"},
		{"send", "provider-changed"},
		{"send", "invalid-ack"},
		{"send", "already-queued"},
		{"send", "no-queue"},
	} {
		t.Run(test.action+"/"+test.scenario, func(t *testing.T) {
			target, task := session(t, test.action, "queue.py")
			t.Setenv("TEST_SCENARIO", test.scenario)
			launch := func(_ context.Context, id string) error {
				if test.scenario == "no-queue" || test.scenario == "provider-changed" {
					t.Fatal("未确认支持队列和会话模型提供方时不允许拉起桌面")
				}
				if id != threadID {
					t.Fatalf("打开了错误的会话 %q", id)
				}
				if test.action == "create" {
					assertHandoff(t, target.CWD, task.Title)
				}
				return os.WriteFile(filepath.Join(target.CWD, "opened"), nil, 0o600)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			var types []string
			var chunks []string
			adapter := codex.NewWithDesktop(target.Binary, launch)
			err := adapter.Run(ctx, target, task, func(e wire.Event) error {
				types = append(types, e.Type)
				if e.Part != nil && e.Part.Type == "text" {
					chunks = append(chunks, e.Part.Text)
				}
				if e.Type == "delta" {
					chunks = append(chunks, e.Text)
				}
				if e.Type == "done" && e.SessionID != native.SessionID(task.Harness, task.WorkspaceID, threadID) {
					t.Fatal("会话绑定错误")
				}
				return nil
			})
			raw, readErr := os.ReadFile(filepath.Join(target.CWD, "calls"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			calls := string(raw)
			if test.scenario == "no-queue" {
				if !errors.Is(err, native.ErrBusy) || !strings.Contains(calls, "thread/resume") || strings.Contains(calls, "thread/queue/add") {
					t.Fatalf("应用独立执行路径报告写锁冲突 %s %v", calls, err)
				}
				return
			}
			if test.scenario == "provider-changed" {
				if !errors.Is(err, native.ErrUnsupported) || strings.Contains(calls, "thread/queue/add") {
					t.Fatalf("模型提供方变化时不应投递 %s %v", calls, err)
				}
				return
			}
			if test.scenario == "already-queued" {
				if !errors.Is(err, native.ErrBusy) || strings.Contains(calls, "thread/queue/add") {
					t.Fatalf("第二页中已有本次任务，不应重复发送 %s %v", calls, err)
				}
				return
			}
			if strings.Count(calls, "thread/queue/add") != 1 || strings.Contains(calls, "thread/resume") || strings.Contains(calls, "turn/start") {
				t.Fatalf("应仅向桌面投递一次，实际请求 %s，错误 %v", calls, err)
			}
			answer := strings.Join(chunks, "")
			if test.scenario == "snapshot" && !slices.Equal(chunks, []string{"桌面", "回复"}) {
				t.Fatal("未分别交付外部执行中的正文与完成时的增量")
			}
			if test.scenario != "normal" && test.scenario != "snapshot" {
				if err == nil || slices.Contains(types, "done") || answer != "" {
					t.Fatalf("入队结果或回合归属不明，不能完成 %v %v %q", err, types, answer)
				}
				return
			}
			if err != nil || answer != "桌面回复" || len(types) == 0 || types[len(types)-1] != "done" {
				t.Fatalf("应仅回传匹配本次输入的回复，实际 %v %v %q，调用 %s", err, types, answer, calls)
			}
		})
	}
}

func TestCodexCancelQueued(t *testing.T) {
	for _, scenario := range []string{"waiting", "edited"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("TEST_SCENARIO", scenario)
			dir := cancelPending(t)
			raw, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil || strings.Contains(string(raw), "turn/interrupt") {
				t.Fatalf("不能中断桌面端执行 %s %v", raw, err)
			}
			deletes := strings.Count(string(raw), "thread/queue/delete")
			if scenario == "edited" {
				if deletes != 0 {
					t.Fatal("取消时误删了用户已改写的排队项")
				}
				return
			}
			deleted, err := os.ReadFile(filepath.Join(dir, "deleted"))
			if deletes != 1 || err != nil || string(deleted) != "01a2d51d-a33a-7db3-b263-38064fc8e22f" {
				t.Fatalf("应只撤回一次本次提交，实际 %d 次，对象 %s %v", deletes, deleted, err)
			}
		})
	}
}

func cancelPending(t *testing.T) string {
	t.Helper()
	target, task := session(t, "send", "queue.py")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	// 等到确认入队后的第一次轮询，避免把取消请求发到交接阶段。
	go func() {
		tick := time.Tick(5 * time.Millisecond)
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick:
				if _, err := os.Stat(filepath.Join(target.CWD, "waiting")); err == nil {
					cancel()
					return
				}
			}
		}
	}()
	adapter := codex.NewWithDesktop(target.Binary, func(context.Context, string) error {
		return os.WriteFile(filepath.Join(target.CWD, "opened"), nil, 0o600)
	})
	err := adapter.Run(ctx, target, task, func(e wire.Event) error {
		if e.Type == "user" || e.Type == "done" {
			t.Fatalf("待接收的提交不应标为已执行 %v", e)
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	return target.CWD
}

func assertHandoff(t *testing.T, dir, title string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, "title"))
	if err != nil || string(got) != title {
		t.Fatalf("未先持久化空会话 %q %v", got, err)
	}
	f, err := os.OpenInRoot(dir, "writer")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("唤起桌面端时仍未释放写锁 %v", err)
	}
}
