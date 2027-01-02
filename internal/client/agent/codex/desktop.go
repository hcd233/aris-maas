package codex

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// NewWithDesktop 由宿主提供打开已保存会话的方式。
func NewWithDesktop(binary string, launch func(context.Context, string) error) native.Adapter {
	return &adapter{binary: binary, launch: launch}
}

// DesktopLauncher 仅向同一安装、同一会话目录下已运行的桌面端交接。其余环境沿用独立执行。
func DesktopLauncher(ctx context.Context, binary string) func(context.Context, string) error {
	if runtime.GOOS != constant.ArisClientOSDarwin || os.Getenv(constant.CodexDesktopEnv) == constant.CodexDesktopDisabled {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || sessionRoot() != filepath.Join(home, constant.AgentCodexDir, constant.AgentCodexSessions) {
		return nil
	}
	path, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return nil
	}
	for _, app := range []string{constant.CodexChatGPTApp, constant.CodexDesktopApp} {
		if path == filepath.Join(app, constant.CodexBundledCLI) && desktopRunning(ctx, app) {
			return func(ctx context.Context, id string) error {
				return openDesktop(ctx, app, id)
			}
		}
	}
	return nil
}

// Launch Services 只查询当前登录会话，不为探测启动应用。
func desktopRunning(ctx context.Context, app string) bool {
	ctx, cancel := context.WithTimeout(ctx, constant.CodexDesktopTimeout)
	defer cancel()
	raw, err := exec.CommandContext( //nolint:gosec // 固定系统命令，app 仅来自 DesktopLauncher 的路径白名单。
		ctx,
		constant.CodexAppInfo,
		constant.CodexAppFind,
		constant.CodexAppBundleID,
		constant.CodexAppBundlePath+app,
	).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(raw)), constant.CodexAppInstance)
}

func validDesktopID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

func openDesktop(ctx context.Context, app, id string) error {
	if !validDesktopID(id) {
		return native.ErrTargetChanged
	}
	if !desktopRunning(ctx, app) {
		return cmp.Or(ctx.Err(), native.ErrUnsupported)
	}
	ctx, cancel := context.WithTimeout(ctx, constant.CodexDesktopTimeout)
	defer cancel()
	if err := exec.CommandContext( //nolint:gosec // 固定系统命令及应用路径，链接只接受规范 UUID。
		ctx,
		constant.CodexOpen,
		constant.CodexOpenBackground,
		constant.CodexOpenApp,
		app,
		constant.CodexOpenURL,
		constant.CodexThreadURL+id,
	).Run(); err != nil {
		return cmp.Or(ctx.Err(), native.ErrNative)
	}
	return nil
}
