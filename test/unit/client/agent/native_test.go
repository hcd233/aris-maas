package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

func TestNativeStatus(t *testing.T) {
	t.Parallel()
	var state agent.Status
	if err := sonic.UnmarshalString(`{"bootId":"demo","pid":12,"connected":true,"codex":{"status":"ready"},"pi":{"status":"ready"}}`, &state); err != nil {
		t.Fatal(err)
	}
	data, err := sonic.MarshalString(state)
	if err != nil || strings.Contains(data, "dsh") || strings.Contains(data, "minimax-code") || strings.Contains(data, "qoder-cn") {
		t.Fatal("旧设备不应显示未授权工具", data, err)
	}
	err = sonic.UnmarshalString(`{"dsh":{"status":"ready"},"minimax-code":{"status":"degraded","skipped":2},"qoder-cn":{"status":"missing"},"unknown-private":{"status":"ready"}}`, &state)
	if err != nil {
		t.Fatal(err)
	}
	state.Host = "https://example.invalid"
	for _, width := range []int{42, 100} {
		r := agent.Renderer{Width: width}
		text := r.Status(state)
		for _, name := range []string{"Codex", "Pi", "DSH Web", "MiniMax Code", "Qoder CN", "aris agent logs --level warn"} {
			if !strings.Contains(text, name) {
				t.Errorf("未展示 %s", name)
			}
		}
		if strings.Contains(text, "unknown-private") || strings.Contains(r.Start(state), "Qoder CN") {
			t.Error("暴露了未知工具或把未安装工具当作正在扫描")
		}
	}
}

func TestNativeLogAllowlist(t *testing.T) {
	t.Parallel()
	root, path := logPath(t)
	var lines strings.Builder
	for _, name := range []string{"dsh", "minimax-code", "qoder-cn", "/private/path", "mcode"} {
		lines.WriteString(strings.Replace(logReady, "codex", name, 1))
	}
	writeLog(t, path, lines.String())
	entries, invalid := readLog(t, root, agent.LogOptions{Tail: 10})
	got := []string{}
	for _, e := range entries {
		got = append(got, e.Tool)
	}
	if invalid != 2 || !slices.Equal(got, []string{"dsh", "minimax-code", "qoder-cn"}) {
		t.Fatal(got, invalid)
	}
}

type grantedAdapter struct {
	*catalogAdapter
	scope   string
	revoked chan struct{}
}

func (a *grantedAdapter) Revoked() <-chan struct{} { return a.revoked }

func (a *grantedAdapter) GrantID() string { return a.scope }

func TestNativeGrant(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"legacy", "granted", "changed", "revoked", "unsupported", "directory", "rescan"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newCatalogCase(t)
				a := &grantedAdapter{catalogAdapter: &catalogAdapter{snapshot: f.tools["codex"].snapshot}, scope: "private-identity"}
				a.revoked = make(chan struct{})
				a.snapshot.Binary = ""
				a.snapshot.Sessions = slices.Clone(a.snapshot.Sessions)
				dir := filepath.Join(f.cwd, "authorized")
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				a.snapshot.Sessions[0].CWD = dir
				f.granted = map[string]native.GrantedAdapter{"dsh": a}
				f.tools["dsh"] = a.catalogAdapter
				if mode != "legacy" {
					f.Registration.CatalogRevisions["dsh"] = 0
				}
				if mode == "revoked" {
					a.scope = ""
				}
				c := f.run(t)
				if mode == "legacy" || mode == "revoked" {
					if a.scans != 0 || len(a.pages) != 0 {
						t.Fatal("缺少协商或本机授权时不得探测或上报")
					}
					return
				}
				if a.scans != 1 || len(a.pages) != 1 {
					t.Fatal("本机授权与版本键齐备后未探测", a.scans, len(a.pages))
				}
				page := a.pages[0]
				if len(page.Workspaces) != 1 || page.Workspaces[0].Path != dir || len(page.Sessions) != 1 || !slices.Equal(page.Capabilities, []string{"history", "send"}) {
					t.Fatal("公开了启动目录、额外能力或未提供会话", page)
				}
				if raw, err := sonic.MarshalString(page); err != nil || strings.Contains(raw, "private-identity") || strings.Contains(raw, f.ID) {
					t.Fatal("上报泄露原生身份")
				}
				in := f.task("dsh", "send")
				switch mode {
				case "changed":
					a.scope = "another-profile"
				case "unsupported":
					c.ApplyPoll(c.BeginPoll(), map[string]int64{"pi": 5, "codex": 1})
					synctest.Wait()
					if len(f.tools["pi"].pages) != 2 || len(f.tools["codex"].pages) != 2 {
						t.Fatal("可选版本缺项阻塞了已有工具")
					}
				case "directory", "rescan":
					if err := os.Rename(dir, dir+".old"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(dir, 0o700); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "rescan" {
					c.ApplyPoll(c.BeginPoll(), map[string]int64{"codex": 0, "pi": 4, "dsh": 1})
					synctest.Wait()
					c.ApplyPoll(c.BeginPoll(), map[string]int64{"codex": 0, "pi": 4, "dsh": 2})
					synctest.Wait()
					if a.scans != 3 {
						t.Fatal("未复核两次替换后的目录")
					}
				}
				target, err := c.Resolve(in)
				if mode != "granted" {
					if !errors.Is(err, native.ErrTargetChanged) && !errors.Is(err, native.ErrUnsupported) {
						t.Fatal("失效目标没有拒绝", err)
					}
					return
				}
				if err != nil || target.CWD != dir || target.NativeID != f.ID || target.Adapter != a {
					t.Fatal("未解析到原生会话", err)
				}
				a.scope = ""
				if err := target.Check(in); !errors.Is(err, native.ErrTargetChanged) {
					t.Fatal("撤销后已解析句柄仍可使用", err)
				}
				// 写任务和授权监听并发退出时，写后等待新版本不能阻塞撤权。
				c.Finish(in)
				close(a.revoked)
				synctest.Wait()
				if len(a.pages) != 2 || a.pages[1].Status != "missing" || len(a.pages[1].Sessions) != 0 {
					t.Fatal("本地撤权应立即撤下清单，不能等待周期重扫")
				}
			})
		})
	}
}

type pendingAdapter struct {
	*grantedAdapter
	started chan native.Target
	stopped chan struct{}
}

func (a *pendingAdapter) Run(ctx context.Context, target native.Target, _ wire.TaskInput, _ func(wire.Event) error) error {
	a.started <- target
	<-ctx.Done()
	close(a.stopped)
	return ctx.Err()
}

func TestNativeRunnerRevoked(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newRunnerCase(t)
		a := &pendingAdapter{
			grantedAdapter: &grantedAdapter{catalogAdapter: &catalogAdapter{snapshot: f.tools["codex"].snapshot}, scope: "profile", revoked: make(chan struct{})},
			started:        make(chan native.Target, 1), stopped: make(chan struct{}),
		}
		a.snapshot.Binary = ""
		f.granted = map[string]native.GrantedAdapter{"qoder-cn": a}
		f.tools["qoder-cn"] = a.catalogAdapter
		f.Registration.CatalogRevisions["qoder-cn"] = 0
		f.start(t)
		in := f.catalogCase.task("qoder-cn", "send")
		<-f.polls
		f.respond(&in, in.TaskID)
		if len(a.started) != 1 || (<-a.started).NativeID != f.ID {
			t.Fatal("未按原生目标执行")
		}
		a.scope = ""
		close(a.revoked)
		synctest.Wait()
		select {
		case <-a.stopped:
		default:
			t.Fatal("本机撤权未立即打断执行")
		}
		if f.runner.Active() != 0 || len(a.pages) != 2 || a.pages[1].Status != "missing" {
			t.Fatalf("撤权后租约或目录残留: %d, %d", f.runner.Active(), len(a.pages))
		}
	})
}

func TestNativeNoImplicitGrant(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newCatalogCase(t)
		for _, name := range []string{"dsh", "minimax-code", "qoder-cn", "unknown"} {
			f.Registration.CatalogRevisions[name] = 1
			f.tools[name] = &catalogAdapter{snapshot: f.tools["codex"].snapshot}
		}
		c := f.run(t)
		for _, name := range []string{"dsh", "minimax-code", "qoder-cn", "unknown"} {
			if f.tools[name].scans != 0 || len(f.tools[name].pages) != 0 || c.Status(name).Harness != "" {
				t.Fatal("不能把远端版本表当作发现或读取授权", name)
			}
		}
	})
}
