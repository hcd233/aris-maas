package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hcd233/aris-maas/internal/client/agent/codex"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
)

func TestCodexDesktopLauncherStandalone(t *testing.T) {
	t.Setenv("ARIS_CODEX_DESKTOP", "")
	t.Setenv("CODEX_HOME", "")
	fake := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(fake, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if codex.DesktopLauncher(t.Context(), fake) != nil {
		t.Fatal("未打包的 CLI 不应向运行中的应用交接会话")
	}
	for _, app := range []string{"ChatGPT", "Codex"} {
		binary := "/Applications/" + app + ".app/Contents/Resources/codex-cli/bin/codex"
		t.Setenv("ARIS_CODEX_DESKTOP", "0")
		t.Setenv("CODEX_HOME", "")
		if codex.DesktopLauncher(t.Context(), binary) != nil {
			t.Fatal("显式关闭桌面协同时仍然启用")
		}
		t.Setenv("ARIS_CODEX_DESKTOP", "")
		t.Setenv("CODEX_HOME", t.TempDir())
		if codex.DesktopLauncher(t.Context(), binary) != nil {
			t.Fatal("自定义 CODEX_HOME 不得与桌面端共享")
		}
	}
}

func TestCodexDesktopLauncherRejectsUnsafeLinks(t *testing.T) {
	t.Parallel()
	for _, app := range []string{"ChatGPT", "Codex"} {
		binary := "/Applications/" + app + ".app/Contents/Resources/codex-cli/bin/codex"
		launch := codex.DesktopLauncher(t.Context(), binary)
		if launch == nil {
			continue
		}
		// 即使链接校验回归，也不能让测试唤起真实桌面端。
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		for _, id := range []string{"", "new?prompt=x", "../settings", "00000000-0000-0000-0000-000000000000"} {
			if err := launch(ctx, id); !errors.Is(err, native.ErrTargetChanged) {
				t.Fatalf("非法会话 %q 得到 %v", id, err)
			}
		}
		if err := launch(ctx, "90f505a8-2a28-47ef-82d0-0bdf1442d41d"); !errors.Is(err, context.Canceled) {
			t.Fatalf("已取消的交接得到 %v", err)
		}
		return
	}
	t.Skip("当前设备没有与本机 Codex CLI 匹配的运行中桌面实例")
}
