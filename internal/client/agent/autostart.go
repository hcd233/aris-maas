package agent

import (
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/client/config"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// 授权和撤销使用独立短锁，不能等待持有设备目录锁的注册进程退出。
func lockAutostart(ctx context.Context, paths config.Paths) (*os.File, error) {
	dir, err := openAgentDir(paths.Root)
	if err != nil {
		return nil, err
	}
	defer closeFile(dir)
	guard, err := privateFile(filepath.Join(dir.Name(), constant.AgentAutostartLockName), os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, constant.AgentStartTimeout)
	defer cancel()
	if err := lockAgentDir(ctx, guard); err != nil {
		closeFile(guard)
		return nil, err
	}
	return guard, nil
}

// 同一配置的重复 start 不打断已有实例；撤销后再启动则生成新世代，旧批次不能继续接单。
func (s startup) enableAutostart(ctx context.Context, previous string) error {
	guard, err := lockAutostart(ctx, s.paths)
	if err != nil {
		return err
	}
	defer closeFile(guard)
	if !s.sameConfig(ctx) || previous != constant.EmptyString && !s.canMigrateGrant(previous) {
		return startError()
	}
	grant := readAutostart(filepath.Join(s.paths.Root, constant.AgentDirName))
	if !s.matchesGrant(grant) {
		grant, err = s.writeGrant()
		if err != nil {
			return err
		}
	}
	if !s.enableDSH {
		return nil
	}
	// 旧授权还没有世代。由新守护进程持锁迁移后，父进程再按回执授权。
	if id := grantID(grant); id != constant.EmptyString {
		return s.writeDesktopGrant(id)
	}
	return nil
}

func (s startup) writeDesktopGrant(id string) error {
	return atomicfile.Write(s.marker(constant.AgentDSHGrant, constant.EmptyString), []byte(id), constant.ClientPrivateFileMode)
}

// 对已核实的原批次排队，不得在并发 stop 完成后重新创建授权。
func (s startup) queueDesktopRestart(ctx context.Context, status Status) error {
	guard, err := lockAutostart(ctx, s.paths)
	if err != nil {
		return err
	}
	defer closeFile(guard)
	boot, err := activeBoot(s.paths.Root)
	if err != nil || boot == constant.EmptyString || boot != status.BootID || !status.CanRestart ||
		status.GrantID == constant.EmptyString || !s.sameConfig(ctx) || !s.currentGrant(status) ||
		stopRequested(s.marker(constant.AgentStopPrefix, boot)) {
		return startError()
	}
	if err := s.writeDesktopGrant(status.GrantID); err != nil {
		return err
	}
	return atomicfile.Write(s.marker(constant.AgentRestartPrefix, boot), nil, constant.ClientPrivateFileMode)
}

// 调用方持有授权短锁；状态只保存随机世代，不复制校验值。
func (s startup) writeGrant() (string, error) {
	generation := uuid.NewString()
	grant := constant.AgentAutostartVersion2 + generation + constant.ClientDigestSeparator + s.grantDigest(generation)
	return grant, atomicfile.Write(s.marker(constant.AgentAutostartFileName, constant.EmptyString), []byte(grant), constant.ClientPrivateFileMode)
}

func grantID(grant string) string {
	value, ok := strings.CutPrefix(grant, constant.AgentAutostartVersion2)
	if !ok {
		return constant.EmptyString
	}
	generation, _, ok := strings.Cut(value, constant.ClientDigestSeparator)
	if !ok {
		return constant.EmptyString
	}
	return generation
}

func (s startup) currentGrant(status Status) bool {
	grant := readAutostart(filepath.Join(s.paths.Root, constant.AgentDirName))
	return s.matchesGrant(grant) && status.GrantID == grantID(grant)
}

// 调用方已核实旧身份；在授权短锁内确认守护批次仍持锁且空标记未被撤销。
func (s startup) canMigrateGrant(boot string) bool {
	current, err := activeBoot(s.paths.Root)
	if err != nil || current != boot || stopRequested(s.marker(constant.AgentStopPrefix, boot)) {
		return false
	}
	file, err := privateFile(s.marker(constant.AgentAutostartFileName, constant.EmptyString), os.O_RDONLY)
	if err != nil {
		return false
	}
	defer closeFile(file)
	info, err := file.Stat()
	return err == nil && info.Size() == constant.AgentFileStart
}

// disableAutostart 清除常驻授权，显式停止在重启后仍然生效。
func disableAutostart(paths config.Paths) error {
	err := os.Remove(filepath.Join(paths.Root, constant.AgentDirName, constant.AgentAutostartFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func readAutostart(dir string) string {
	return readGrantFile(filepath.Join(dir, constant.AgentAutostartFileName))
}

func readGrantFile(path string) string {
	file, err := privateFile(path, os.O_RDONLY)
	if err != nil {
		return constant.EmptyString
	}
	defer closeFile(file)
	data, err := io.ReadAll(io.LimitReader(file, int64(constant.AgentAutostartMaxBytes)+constant.AgentAutostartProbeByte))
	if err != nil {
		return constant.EmptyString
	}
	return string(data)
}

// 旧 v2 仅绑定源站，根路径的摘要保持兼容，非根路径须重新授权。
func (s startup) grantDigest(generation string) string {
	return s.configDigest(constant.AgentAutostartVersion2+generation, strings.ToLower(s.origin)+s.basePath)
}

// 普通监督启动不接受旧空标记。服务的工作目录和版本可以改变。
func (s startup) matchesGrant(grant string) bool {
	if digest, ok := strings.CutPrefix(grant, constant.AgentAutostartVersion); ok {
		want := s.configDigest(constant.AgentAutostartVersion, strings.ToLower(s.origin))
		return s.basePath == constant.EmptyString && hmac.Equal([]byte(digest), []byte(want))
	}
	value, ok := strings.CutPrefix(grant, constant.AgentAutostartVersion2)
	if !ok {
		return false
	}
	generation, digest, ok := strings.Cut(value, constant.ClientDigestSeparator)
	return ok && wire.ValidTaskID(generation) && hmac.Equal([]byte(digest), []byte(s.grantDigest(generation)))
}

// 只在新守护进程持锁后迁移 v1；等待授权锁期间发生 stop、重新授权或切换配置时不得重授。
func (s startup) bindGrant(ctx context.Context, lock *daemonLock) bool {
	if !s.matchesGrant(lock.grant) {
		return false
	}
	if !strings.HasPrefix(lock.grant, constant.AgentAutostartVersion) {
		return true
	}
	guard, err := lockAutostart(ctx, s.paths)
	if err != nil {
		return false
	}
	defer closeFile(guard)
	if !s.sameConfig(ctx) || !lock.valid() {
		return false
	}
	lock.grant, err = s.writeGrant()
	return err == nil
}

func (s startup) autostartEnabled() bool {
	return s.matchesGrant(readAutostart(filepath.Join(s.paths.Root, constant.AgentDirName)))
}
