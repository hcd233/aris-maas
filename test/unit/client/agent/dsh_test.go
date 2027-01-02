package agent_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/agent"
	"github.com/hcd233/aris-maas/internal/client/agent/dsh"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func desktopSocket(t *testing.T) (listener net.Listener, socket string) {
	t.Helper()
	// macOS 临时路径加上测试名可能超过 Unix socket 的长度上限。
	dir, err := os.MkdirTemp("/tmp", "aris-dsh-") //nolint:usetesting // macOS 的 t.TempDir 路径可能长于 socket 上限。
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "bridge.sock")
	l, err := new(net.ListenConfig).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return l, path
}

func TestDSHIncompleteLine(t *testing.T) {
	t.Parallel()
	l, path := desktopSocket(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		if bufio.NewScanner(conn).Scan() {
			_, _ = conn.Write([]byte(`{"type":"list","workspaces":[],"sessions":[]}`))
		}
	}()
	if _, err := dsh.New(path).Scan(ctx, ""); !errors.Is(err, native.ErrNative) {
		t.Fatalf("未收到完整行不能认为读取成功 %v", err)
	}
}

func TestDSHDesktop(t *testing.T) {
	t.Parallel()
	l, path := desktopSocket(t)
	cwd := filepath.Dir(path)
	adapter := dsh.New(path)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Lstat(cwd)
	if err != nil {
		t.Fatal(err)
	}
	machine := strings.Repeat("a", 64)
	ws := native.WorkspaceID("dsh", cwd)
	id := native.SessionID("dsh", ws, "native-a")
	target := native.Target{Adapter: adapter, MachineID: machine, Harness: "dsh", CWD: cwd, DirInfo: dir, Binary: path, BinaryInfo: info, Capabilities: []string{"create", "history", "send"}}
	for _, action := range []string{"create", "send", "history"} { //nolint:paralleltest // 共享同一端点，逐轮核对请求。
		t.Run(action, func(t *testing.T) {
			task := wire.TaskInput{TaskID: uuid.NewString(), Action: action, MachineID: machine, Harness: "dsh", WorkspaceID: ws, Text: "hello"}
			local := target
			first := `{"type":"bound","sessionId":"native-a"}`
			want := []string{"bound", "user", "part", "done"}
			if action != "create" {
				local.NativeID = "native-a"
				task.SessionID = id
				first = `{"type":"history","messages":[{"role":"user","messageId":"old","createdAt":"2026-12-01T00:00:00Z","text":"past"}]}`
				want[0] = "history"
			}
			if action == "history" {
				task.Text = ""
				want = []string{"history", "done"}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			result := make(chan bool, 1)
			go func() {
				c, e := l.Accept()
				if e != nil {
					result <- false
					return
				}
				defer c.Close()
				r := bufio.NewScanner(c)
				var req struct{ Action, SessionID, CWD, Text string }
				if !r.Scan() || sonic.Unmarshal(r.Bytes(), &req) != nil || req.Action != action || req.SessionID != local.NativeID || req.CWD != cwd || req.Text != task.Text {
					result <- false
					return
				}
				if _, e := c.Write([]byte(first + "\n")); e != nil {
					result <- false
					return
				}
				if action == "history" {
					result <- true
					return
				}
				if !r.Scan() || r.Text() != `{"proceed":true}` {
					result <- false
					return
				}
				_, e = c.Write([]byte(`{"type":"accepted"}
{"type":"message","message":{"role":"assistant","messageId":"m","createdAt":"2026-12-01T00:01:00Z","text":"reply"}}
{"type":"done"}
`))
				result <- e == nil
			}()
			got := []string{}
			err := adapter.Run(ctx, local, task, func(e wire.Event) error {
				got = append(got, e.Type)
				if (e.Type == "bound" || e.Type == "done") && e.SessionID != id {
					t.Errorf("session = %s", e.SessionID)
				}
				if e.Type == "part" && (e.Part.Text != "reply" || e.Op != "put" || e.MessageID == "m") {
					t.Errorf("part = %+v", e)
				}
				if e.Type == "history" && (len(e.Messages) != 1 || e.Messages[0].Text != "past" || e.Messages[0].MessageID == "old") {
					t.Errorf("history = %+v", e)
				}
				return nil
			})
			if err != nil || !slices.Equal(got, want) || !<-result {
				t.Fatalf("events %v, err %v", got, err)
			}
		})
	}
	in := wire.TaskInput{TaskID: uuid.NewString(), Action: "create", MachineID: machine, Harness: "dsh", WorkspaceID: ws, Text: "hi"}
	if err := os.Chmod(cwd, 0o755); err != nil { //nolint:gosec // 仅将空测试目录置为不符合要求的权限。
		t.Fatal(err)
	}
	if _, err := adapter.Scan(t.Context(), cwd); !errors.Is(err, native.ErrTargetChanged) {
		t.Fatalf("公开目录未拒绝 %v", err)
	}
	if err := os.Chmod(cwd, 0o700); err != nil { //nolint:gosec // 恢复测试目录私有权限。
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	replacement, err := new(net.ListenConfig).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := target.Check(in); !errors.Is(err, native.ErrTargetChanged) {
		t.Fatalf("替换 socket %v", err)
	}
}

func TestDSHRequiresConsentAndRevision(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ enabled, advertised bool }{{true, false}, {false, true}, {true, true}} {
		revisions := map[string]int64{"codex": 0, "pi": 0}
		if tc.advertised {
			revisions["dsh"] = 0
		}
		c := agent.NewCatalog(agent.CatalogInput{DSHEnabled: tc.enabled, Registration: wire.RegisterResult{CatalogRevisions: revisions}})
		if (c.Status("dsh").Harness == "dsh") != (tc.enabled && tc.advertised) {
			t.Fatalf("错误授权 %+v", tc)
		}
	}
}
