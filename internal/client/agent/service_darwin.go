//go:build darwin

package agent

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hcd233/aris-maas/internal/common/constant"
)

func xmlEscape(value string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(value)); err != nil {
		return constant.EmptyString
	}
	return buf.String()
}

func renderPlist(home, exe string, pathDirs []string) []byte {
	return fmt.Appendf(
		nil,
		constant.AgentPlistTemplate,
		xmlEscape(constant.AgentServiceLabel),
		xmlEscape(exe),
		xmlEscape(constant.AgentDirName),
		xmlEscape(constant.CLIStartCommand),
		xmlEscape(home),
		constant.AgentServiceThrottleSeconds,
		xmlEscape(strings.Join(pathDirs, constant.AgentPlistPathSep)),
	)
}

func installPlatformService(home, exe string, pathDirs []string) error {
	dir := filepath.Join(home, constant.AgentDarwinAgentsDir)
	if err := os.MkdirAll(dir, constant.ClientPrivateDirMode); err != nil {
		return err
	}
	return writeServiceFile(filepath.Join(dir, constant.AgentPlistFileName), renderPlist(home, exe, pathDirs))
}

func activatePlatformService(ctx context.Context, home string) (bool, error) {
	uid := strconv.Itoa(os.Getuid())
	session := constant.AgentLaunchctlGUI + uid
	job := session + constant.AgentLaunchctlSep + constant.AgentServiceLabel
	plist := filepath.Join(home, constant.AgentDarwinAgentsDir, constant.AgentPlistFileName)
	if exec.CommandContext(ctx, constant.AgentLaunchctlCommand, constant.AgentLaunchctlPrint, job).Run() == nil { //nolint:gosec // 固定命令与本机用户会话标识
		// 普通 start 只唤起作业；-k 会中断运行中的任务，甚至打断已排队的拉起。
		cmd := exec.CommandContext(ctx, constant.AgentLaunchctlCommand, constant.AgentLaunchctlKickstart, job) //nolint:gosec // 固定命令与本机用户会话标识
		return requestServiceStart(ctx, cmd)
	}
	cmd := exec.CommandContext(ctx, constant.AgentLaunchctlCommand, constant.AgentLaunchctlBootstrap, session, plist) //nolint:gosec // 固定命令与私有单元路径
	if requested, err := requestServiceStart(ctx, cmd); requested {
		return true, err
	}
	cmd = exec.CommandContext(ctx, constant.AgentLaunchctlCommand, constant.AgentLaunchctlLoad, constant.AgentLaunchctlForceFlag, plist) //nolint:gosec // 固定命令与私有单元路径
	return requestServiceStart(ctx, cmd)
}
