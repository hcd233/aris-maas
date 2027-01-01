package clientcmd_e2e

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/hcd233/aris-maas/internal/client/config"
)

const (
	testAgentCommand  = "agent"
	testStartCommand  = "start"
	foregroundEnvFlag = "ARIS_AGENT_FOREGROUND=1"
)

func TestAgentTemporaryHome(t *testing.T) {
	t.Parallel()
	c := newAgentCLI(t, buildClient(t, projectRoot(t), "-X main.version=v1.2.3"))
	const script = `#!/bin/sh
: > "$HOME/invoked"
exit 1
`
	for _, name := range []string{"launchctl", "systemctl"} {
		if err := os.WriteFile(filepath.Join(c.home, "bin", name), []byte(script), 0o700); err != nil { //nolint:gosec // 临时 HOME 内的调度器。
			t.Fatal(err)
		}
	}
	c.start(t)
	c.run(t, "stop", true)
	if _, err := os.Stat(filepath.Join(c.home, "invoked")); !os.IsNotExist(err) {
		t.Fatal("temporary HOME must bypass the user service manager")
	}
}

// 只接收调度请求；由测试决定何时模拟监督者拉起进程，绝不调用真实服务管理器。
func requestAgentService(t *testing.T, c *agentCLI) *exec.Cmd {
	t.Helper()
	name := "systemctl"
	if runtime.GOOS == "darwin" {
		name = "launchctl"
	}
	shim := filepath.Join(c.home, "bin", name)
	const script = `#!/bin/sh
if [ "$1" = print ] || [ "$2" = daemon-reload ]; then exit 0; fi
echo "$@" > "$HOME/scheduled"
`
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil { //nolint:gosec // 临时 HOME 内的调度器。
		t.Fatal(err)
	}
	cmd := c.command(t.Context(), testAgentCommand, testStartCommand)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitAgent(t, func() bool { _, err := os.Stat(filepath.Join(c.home, "scheduled")); return err == nil })
	if err := os.Remove(shim); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func enableTestAutostart(t *testing.T, c *agentCLI) {
	t.Helper()
	cmd := requestAgentService(t, c)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

func loginAndExit(t *testing.T, c *agentCLI) {
	t.Helper()
	enableTestAutostart(t, c)
	c.registerGate <- struct{}{}
	cmd := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitAgent(t, func() bool { return c.registered.Load() > 0 && c.read().PID != 0 })
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("SIGTERM should exit 0: %v", err)
	}
	if c.offline.Load() == 0 {
		t.Fatal("expected offline report on graceful stop")
	}
}

func (c *agentCLI) foregroundCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := c.command(ctx, args...)
	cmd.Env = append(cmd.Env, foregroundEnvFlag)
	return cmd
}

func autostartServiceFile(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", "top.lvlvko.aris.agent.plist")
	}
	return filepath.Join(home, ".config", "systemd", "user", "aris-agent.service")
}

func testSystemdLinks(t *testing.T, binary string) {
	t.Helper()
	for _, name := range []string{"relative", "absolute", "dangling", "file"} {
		t.Run("systemd-"+name, func(t *testing.T) {
			t.Parallel()
			checkSystemdLink(t, newAgentCLI(t, binary), name)
		})
	}
}

func checkSystemdLink(t *testing.T, c *agentCLI, name string) {
	t.Helper()
	unit := filepath.Join(c.home, ".config", "systemd", "user", "aris-agent.service")
	wants := filepath.Join(filepath.Dir(unit), "default.target.wants")
	if err := os.MkdirAll(wants, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(wants, filepath.Base(unit))
	if name == "file" {
		if err := os.WriteFile(link, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	} else {
		target := map[string]string{"relative": "../aris-agent.service", "absolute": unit, "dangling": "missing"}[name]
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		c.start(t)
		c.run(t, "stop", true)
		if name == "file" {
			if raw, err := os.ReadFile(link); err != nil || string(raw) != "keep" {
				t.Fatal("overwrote regular file")
			}
		} else if got, err := filepath.EvalSymlinks(link); err != nil || got != unit {
			t.Fatalf("broken wants link: %s %v", got, err)
		}
	}
}

func TestAgentAutostart(t *testing.T) {
	t.Parallel()
	binary := buildServiceClient(t, projectRoot(t), false)

	t.Run("启动写入标记与服务单元，停止保留单元并清除标记", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		c.registerGate <- struct{}{}
		if out, err := c.command(t.Context(), "agent", "start").CombinedOutput(); err != nil {
			t.Fatalf("start: %v\n%s", err, out)
		}
		marker := filepath.Join(c.dir, "autostart")
		info, err := os.Lstat(marker)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
			t.Fatalf("autostart marker missing or unsafe: info=%v err=%v", info, err)
		}
		grant, err := os.ReadFile(marker)
		if err != nil || !strings.HasPrefix(string(grant), "autostart-v2:") || strings.Contains(string(grant), daemonTestKey) ||
			strings.Contains(string(grant), c.server.URL) || strings.Contains(string(grant), c.home) {
			t.Fatal("授权必须绑定配置且不能包含凭据、地址或本机路径")
		}
		unit := autostartServiceFile(c.home)
		raw, err := os.ReadFile(unit)
		if err != nil {
			t.Fatalf("service unit missing: %v", err)
		}
		content := string(raw)
		pathKey := "PATH="
		foregroundKey := foregroundEnvFlag
		if runtime.GOOS == "darwin" {
			pathKey = "<key>PATH</key>"
			foregroundKey = "ARIS_AGENT_FOREGROUND"
		}
		for _, want := range []string{testAgentCommand, testStartCommand, pathKey, foregroundKey} {
			if !strings.Contains(content, want) {
				t.Fatalf("service unit missing %q: %s", want, content)
			}
		}
		if strings.Contains(content, daemonTestKey) {
			t.Fatal("service unit must not contain API key")
		}
		if runtime.GOOS == "darwin" {
			for _, want := range []string{"RunAtLoad", "SuccessfulExit", "ThrottleInterval"} {
				if !strings.Contains(content, want) {
					t.Fatalf("plist missing %q", want)
				}
			}
		} else {
			for _, want := range []string{"Restart=on-failure", "RestartSec=", "WantedBy=default.target"} {
				if !strings.Contains(content, want) {
					t.Fatalf("unit missing %q", want)
				}
			}
		}
		if out, err := c.command(t.Context(), "agent", "stop").CombinedOutput(); err != nil {
			t.Fatalf("stop: %v\n%s", err, out)
		}
		if _, err := os.Lstat(marker); !os.IsNotExist(err) {
			t.Fatalf("autostart marker should be removed: %v", err)
		}
		if _, err := os.Lstat(unit); err != nil {
			t.Fatalf("service unit should remain: %v", err)
		}
	})

	t.Run("配置与旧授权不匹配时拒绝监督者启动", func(t *testing.T) {
		t.Parallel()
		var requests atomic.Int32
		var observing atomic.Bool
		reject := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		})
		c := newAgentWithTransport(t, binary, func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if observing.Load() {
					reject(w, r)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		other := httptest.NewServer(reject)
		defer other.Close()
		loginAndExit(t, c)
		marker := filepath.Join(c.dir, "autostart")
		observing.Store(true)
		check := func(name string) {
			t.Helper()
			if out, err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).CombinedOutput(); err != nil || requests.Swap(0) != 0 {
				t.Errorf("%s unexpectedly contacted control plane or failed: %v %s", name, err, out)
			}
		}
		c.save(t, other.URL, daemonTestKey)
		check("host")
		c.save(t, c.server.URL+"/tenant", daemonTestKey)
		check("base path")
		c.save(t, c.server.URL, "new-key")
		check("key")
		c.save(t, c.server.URL, daemonTestKey)
		root := filepath.Dir(c.dir)
		legacy := filepath.Join(root, "trace")
		if err := os.MkdirAll(legacy, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(root, "config.json"), filepath.Join(legacy, "config.json")); err != nil {
			t.Fatal(err)
		}
		check("source")
		c.save(t, c.server.URL, daemonTestKey)
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		check("legacy empty marker")
		observing.Store(false)
		c.start(t)
		c.run(t, "stop", true)
		observing.Store(true)
		check("stopped")
	})

	if runtime.GOOS == "linux" {
		testSystemdLinks(t, binary)
	}

	t.Run("自启授权绑定区分大小写的基址路径", func(t *testing.T) {
		t.Parallel()
		const prefix = "/private-Team%2Fa"
		var requests atomic.Int32
		c := newAgentWithTransport(t, binary, func(_ http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.EscapedPath() != prefix+"/api/cli/v1/agent/register" {
					t.Errorf("请求使用未授权的路径 %s", r.URL.EscapedPath())
				}
				w.WriteHeader(http.StatusUnauthorized)
			})
		})
		c.save(t, c.server.URL+prefix+"//", daemonTestKey)
		enableTestAutostart(t, c)
		for _, path := range []string{"", "/private-Other", "/private-team%2Fa", "/private-Team/a", prefix} {
			c.save(t, c.server.URL+path, daemonTestKey)
			if err := c.foregroundCommand(t.Context(), "agent", "start").Run(); err != nil {
				t.Fatal(err)
			}
		}
		if got := requests.Load(); got != 1 {
			t.Fatalf("仅等价基址允许注册，实际请求 %d 次", got)
		}
		assertAgentText(t, c.run(t, "start", false), c.server.URL)
	})

	t.Run("调度期间只更新记忆密钥仍能确认连接", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		start := requestAgentService(t, c)
		store := config.NewStore(config.Paths{Root: filepath.Dir(c.dir)})
		cfg := config.Config{Host: c.server.URL, APIKey: daemonTestKey, MemoryAPIKey: "private-memory-key"}
		if err := store.Save(t.Context(), cfg); err != nil {
			t.Fatal(err)
		}
		c.registerGate <- struct{}{}
		cmd := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cmd.Wait() }()
		defer c.run(t, "stop", true)
		if err := start.Wait(); err != nil {
			t.Fatal("更新记忆密钥后未能确认原启动请求", err)
		}
		waitAgent(t, func() bool { return c.polls.Load() > 0 })
		if c.registered.Load() != 1 || c.offline.Load() != 0 {
			t.Fatal("更新记忆密钥导致重复注册或下线")
		}
	})

	t.Run("主线v1与旧v2授权只允许原配置根路径并拒绝额外字节", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		if err := os.Mkdir(c.dir, 0o700); err != nil {
			t.Fatal(err)
		}
		const v1 = "autostart-v1:"
		const v2 = "autostart-v2:" + daemonTestTask
		digest := func(scope string) string {
			mac := hmac.New(sha256.New, []byte(daemonTestKey))
			mac.Write([]byte(scope + "\x00" + filepath.Join(c.home, ".aris", "config.json") + "\x00" + c.server.URL))
			return hex.EncodeToString(mac.Sum(nil))
		}
		grant := v1 + digest(v1)
		legacyV2 := v2 + "\x00" + digest(v2)
		c.reject.Store(true) // 只记录是否真的发起注册，不让监督进程持续运行。
		for _, tc := range []struct {
			marker, key, path string
			want              int32
		}{
			{grant + "x", daemonTestKey, "/", 0},
			{grant, "private-other-key", "/", 0},
			{grant, daemonTestKey, "/tenant", 0},
			{legacyV2, daemonTestKey, "/tenant", 0},
			{legacyV2, daemonTestKey, "/", 1},
			{grant, daemonTestKey, "/", 1},
		} {
			c.save(t, c.server.URL+tc.path, tc.key)
			if err := os.WriteFile(filepath.Join(c.dir, "autostart"), []byte(tc.marker), 0o600); err != nil {
				t.Fatal(err)
			}
			c.registered.Store(0)
			if err := c.foregroundCommand(t.Context(), "agent", "start").Run(); err != nil || c.registered.Load() != tc.want {
				t.Fatalf("旧授权注册次数=%d，期望=%d，错误=%v", c.registered.Load(), tc.want, err)
			}
			if tc.want == 0 {
				if _, err := os.Lstat(filepath.Join(c.dir, "daemon.lock")); !os.IsNotExist(err) {
					t.Error("不匹配的授权不得抢占守护批次")
				}
			}
		}
		if raw, err := os.ReadFile(filepath.Join(c.dir, "autostart")); err != nil || !strings.HasPrefix(string(raw), "autostart-v2:") {
			t.Fatal("合法 v1 授权应在持锁后迁移到带世代的版本")
		}
		c.save(t, c.server.URL, daemonTestKey)
		if err := c.foregroundCommand(t.Context(), "agent", "start").Run(); err != nil || c.registered.Load() != 2 {
			t.Fatal("等价地址再次登录应保留已确认的授权", err)
		}
	})

	t.Run("等待设备锁时撤权不得注册", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		dir := holdAgentDir(t, c)
		c.reject.Store(true)
		cmd, _ := startWhileBlocked(t, c)
		if err := os.Remove(filepath.Join(c.dir, "autostart")); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_UN); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err == nil || c.registered.Load() != 0 {
			t.Fatalf("撤权后仍注册：%v %d", err, c.registered.Load())
		}
	})

	t.Run("无标记时前台 run 直接退出", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		out, err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).CombinedOutput()
		if err != nil {
			t.Fatalf("run without marker: %v\n%s", err, out)
		}
		if c.registered.Load() != 0 {
			t.Fatal("run without marker must not register")
		}
	})

	t.Run("首次调度间隙不能连接替换的地址", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		var requests atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer other.Close()
		start := requestAgentService(t, c)
		c.save(t, other.URL, daemonTestKey)
		if err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).Run(); err != nil {
			t.Fatal(err)
		}
		c.run(t, "stop", true)
		if err := start.Wait(); err == nil || requests.Load() != 0 || c.registered.Load() != 0 {
			t.Fatalf("start=%v 原地址=%d 新地址=%d", err, c.registered.Load(), requests.Load())
		}
	})

	for _, change := range []string{"空标记", "变更密钥", "回退旧来源", "标记被篡改"} {
		t.Run("再次登录拒绝"+change, func(t *testing.T) {
			t.Parallel()
			var loggedOut atomic.Bool
			var requests atomic.Int32
			c := newAgentWithTransport(t, binary, func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if loggedOut.Load() {
						requests.Add(1)
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					next.ServeHTTP(w, r)
				})
			})
			loginAndExit(t, c)
			loggedOut.Store(true)
			var err error
			switch change {
			case "空标记":
				err = os.WriteFile(filepath.Join(c.dir, "autostart"), nil, 0o600)
			case "变更密钥":
				c.save(t, c.server.URL, "private-replaced")
			case "回退旧来源":
				root := filepath.Dir(c.dir)
				if err := os.Mkdir(filepath.Join(root, "trace"), 0o700); err != nil {
					t.Fatal(err)
				}
				err = os.Rename(filepath.Join(root, "config.json"), filepath.Join(root, "trace", "config.json"))
			case "标记被篡改":
				err = os.WriteFile(filepath.Join(c.dir, "autostart"), []byte("invalid"), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).Run(); err != nil || requests.Load() != 0 {
				t.Fatalf("不应继续注册：err=%v requests=%d", err, requests.Load())
			}
		})
	}

	t.Run("交接后旧批次撤销授权不能接单且不影响后续显式启动", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		c.start(t)
		old := c.read().BootID
		restart := c.command(t.Context(), "agent", "restart")
		if err := restart.Start(); err != nil {
			t.Fatal(err)
		}
		waitAgent(t, func() bool { return c.registered.Load() == 2 })
		polls := c.polls.Load()
		// 等价于旧 CLI 的 stop 读到旧批次后，新进程已取锁但尚未完成注册。
		if err := os.Remove(filepath.Join(c.dir, "autostart")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(c.dir, "stop-"+old), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		c.registerGate <- struct{}{}
		if err := restart.Wait(); err == nil {
			t.Error("已撤销授权却报告重启成功")
		}
		waitAgent(t, func() bool { return c.offline.Load() == 2 || c.polls.Load() != polls })
		if c.polls.Load() != polls {
			t.Fatal("新批次在撤权后仍接单")
		}
		waitAgent(t, func() bool { return strings.Contains(c.run(t, "status", true), "已停止") })
		assertAgentText(t, c.start(t), "已连接")
		waitAgent(t, func() bool { return c.polls.Load() > polls })
	})

	t.Run("前台运行 SIGTERM 优雅退出", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		loginAndExit(t, c)
	})

	t.Run("崩溃后监督者重启并重新注册", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		enableTestAutostart(t, c)
		c.registerGate <- struct{}{}
		cmd := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		waitAgent(t, func() bool { return c.registered.Load() > 0 && c.read().PID != 0 })
		first := c.read().BootID
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		_ = cmd.Wait()
		c.registerGate <- struct{}{}
		restarted := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand)
		if err := restarted.Start(); err != nil {
			t.Fatal(err)
		}
		waitAgent(t, func() bool { return c.registered.Load() >= 2 && c.read().BootID != first })
		if err := restarted.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := restarted.Wait(); err != nil {
			t.Fatalf("restarted daemon should exit 0 on SIGTERM: %v", err)
		}
	})

	t.Run("注册网络失败返回可重启退出码", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		enableTestAutostart(t, c)
		c.server.Close()
		out, err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).CombinedOutput()
		if err == nil {
			t.Fatalf("registration failure should exit non-zero: %s", out)
		}
		if strings.Contains(string(out), "aris agent logs") {
			t.Fatalf("foreground service printed the interactive startup panel: %s", out)
		}
	})

	t.Run("认证失败不触发重启", func(t *testing.T) {
		t.Parallel()
		c := newAgentCLI(t, binary)
		enableTestAutostart(t, c)
		c.reject.Store(true)
		out, err := c.foregroundCommand(t.Context(), testAgentCommand, testStartCommand).CombinedOutput()
		if err != nil {
			t.Fatalf("auth failure should exit 0 to avoid restart loop: %v\n%s", err, out)
		}
	})
}
