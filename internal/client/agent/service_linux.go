//go:build linux

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func renderUnit(home, exe string, pathDirs []string) []byte {
	command := fmt.Sprintf(constant.AgentUnitQuoteFormat, exe) + constant.AgentUnitArgSep + constant.AgentDirName + constant.AgentUnitArgSep + constant.CLIStartCommand
	env := fmt.Sprintf(constant.AgentUnitQuoteFormat, fmt.Sprintf(constant.AgentEnvPathFormat, strings.Join(pathDirs, constant.AgentPlistPathSep)))
	return fmt.Appendf(
		nil,
		constant.AgentUnitTemplate,
		home,
		command,
		env,
		constant.AgentServiceThrottleSeconds,
	)
}

func installPlatformService(home, exe string, pathDirs []string) error {
	dir := filepath.Join(home, constant.AgentSystemdUserDir)
	if err := os.MkdirAll(dir, constant.ClientPrivateDirMode); err != nil {
		return err
	}
	if err := writeServiceFile(filepath.Join(dir, constant.AgentServiceUnitName), renderUnit(home, exe, pathDirs)); err != nil {
		return err
	}
	wants := filepath.Join(dir, constant.AgentSystemdWantsDir)
	if err := os.MkdirAll(wants, constant.ClientPrivateDirMode); err != nil {
		return err
	}
	link := filepath.Join(wants, constant.AgentServiceUnitName)
	if target, err := os.Readlink(link); err == nil && target == constant.AgentUnitWantsTarget {
		return nil
	}
	if info, err := os.Lstat(link); err == nil {
		if info.Mode()&os.ModeSymlink == constant.AgentNoSymlinkBits {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.AgentMsgServiceUnitConflict))
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Symlink(constant.AgentUnitWantsTarget, link)
}

func activatePlatformService(ctx context.Context, _ string) (bool, error) {
	if err := exec.CommandContext(ctx, constant.AgentSystemctlCommand, constant.AgentSystemctlUserFlag, constant.AgentSystemctlReload).Run(); err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, constant.AgentSystemctlCommand, constant.AgentSystemctlUserFlag, constant.AgentSystemctlStart, constant.AgentServiceUnitName)
	return requestServiceStart(ctx, cmd)
}
