package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

var errRestart = ierr.New(ierr.ErrInternal, constant.AgentRestartCause)

func restartError() error {
	return ierr.New(ierr.ErrInternal, i18n.T(constant.AgentMsgRestartFailed))
}

func (s startup) marker(prefix, boot string) string {
	return filepath.Join(s.paths.Root, constant.AgentDirName, prefix+boot)
}

// RestartWithNotice 针对当前启动批次排队；已停止时走完整的启动授权流程。
func RestartWithNotice(ctx context.Context, cwd, version string, notice, warn func(string)) (Status, error) {
	status, err := ReadStatus(ctx)
	if err != nil {
		return Status{}, err
	}
	worker := os.Getenv(constant.AgentRestartWorkerEnv)
	if worker != constant.EmptyString {
		if worker != status.BootID || os.Unsetenv(constant.AgentRestartWorkerEnv) != nil {
			return Status{}, restartError()
		}
	}
	if status.BootID == constant.EmptyString {
		return StartWithNotice(ctx, cwd, version, notice, warn)
	}
	s, err := newStartup(ctx, cwd, version)
	if err != nil {
		return Status{}, err
	}
	if status.PID == constant.CLIPendingPID {
		return s.waitForService(ctx, constant.EmptyString, status.BootID)
	}
	if status.ConfigID != s.configID(status.BootID) {
		return Status{}, ierr.New(ierr.ErrValidation, i18n.T(constant.AgentMsgActiveConfigChanged))
	}
	authorized := s.currentGrant(status)
	if status.GrantID == constant.EmptyString {
		authorized = s.autostartEnabled()
	}
	if !authorized && worker == constant.EmptyString && status.GrantID == constant.EmptyString {
		authorized = s.enableAutostart(ctx, status.BootID) == nil
	}
	if !authorized || stopRequested(s.marker(constant.AgentStopPrefix, status.BootID)) {
		return Status{}, ierr.New(ierr.ErrValidation, i18n.T(constant.AgentMsgStopping))
	}
	if !status.CanRestart {
		return s.restartLegacy(ctx, status, worker != constant.EmptyString, warn)
	}
	if !status.RestartPending {
		if err := atomicfile.Write(s.marker(constant.AgentRestartPrefix, status.BootID), nil, constant.ClientPrivateFileMode); err != nil {
			return Status{}, restartError()
		}
	}
	return s.waitForService(ctx, status.BootID, status.BootID)
}

// 即使进程很快退出，锁文件仍保留最后持锁批次，用于区分未调度和注册失败。
func (s startup) lastBoot() string {
	f, err := privateFile(filepath.Join(s.paths.Root, constant.AgentDirName, constant.AgentDaemonLockName), os.O_RDONLY)
	if err != nil {
		return constant.EmptyString
	}
	defer closeFile(f)
	return lockBoot(f)
}

// launchd 接受请求和进程持锁之间存在调度间隙。旧批次、陈旧状态均不能确认成功。
func (s startup) waitForService(ctx context.Context, previous, before string) (Status, error) {
	wait, cancel := context.WithTimeout(ctx, constant.AgentStartTimeout)
	defer cancel()
	tick := time.Tick(constant.AgentStatusInterval)
	for {
		if !s.autostartEnabled() {
			return Status{}, ierr.New(ierr.ErrValidation, i18n.T(constant.AgentMsgStopping))
		}
		status, err := ReadStatus(ctx)
		if err != nil {
			return Status{}, err
		}
		if status.BootID == previous && status.RestartPending && status.Active > constant.ClientEmptyList {
			return status, nil
		}
		if status.BootID != previous && status.PID != constant.CLIPendingPID {
			ready, err := s.waitRegistered(wait)
			if err != nil {
				return Status{}, err
			}
			if ready.BootID != previous && ready.Connected {
				ready.Name, ready.Host = s.name, s.origin
				ready.Restarted = previous != constant.EmptyString
				return ready, nil
			}
		}
		select {
		case <-wait.Done():
			if status.BootID == constant.EmptyString && (previous != constant.EmptyString || s.lastBoot() != before) {
				return Status{}, restartError()
			}
			return Status{StartPending: true}, ctx.Err()
		case <-tick:
		}
	}
}

// 只监测启动时解析过的绝对路径。更新器以同目录 rename 发布，不执行 PATH 搜索结果或标记文件内容。
func (s startup) restartRequested(lock *daemonLock) bool {
	info, err := os.Lstat(s.binary)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&constant.ClientExecutableBits == constant.ClientNoPermissions {
		return false
	}
	if os.SameFile(s.image, info) {
		return stopRequested(s.marker(constant.AgentRestartPrefix, lock.boot))
	}
	return ownerMatches(info) && info.Mode()&constant.AgentGroupOrOtherWrite == constant.ClientNoPermissions
}

// 旧批次完全下线并关闭事件日志之后才 exec。保留原 PID、工作目录和系统监督关系，重新注册新的 BootID。
func (s startup) serve(ctx context.Context, lock *daemonLock, ready readySink, accepted <-chan struct{}) serveOutcome {
	outcome := s.serveOnce(ctx, lock, ready, accepted)
	marker := s.marker(constant.AgentRestartPrefix, lock.boot)
	defer func() { _ = os.Remove(marker) }() //nolint:errcheck // 标记只对原批次有效。
	if !outcome.reload {
		return outcome
	}
	if ctx.Err() != nil || !s.canRegister(lock) {
		return serveOutcome{}
	}
	if !s.restartRequested(lock) {
		return serveOutcome{err: restartError()}
	}
	_ = os.Remove(marker) //nolint:errcheck // exec 成功不会执行 defer，旧标记不会命中新批次。
	env := append(os.Environ(), constant.AgentRestartWorkerEnv+constant.AgentEnvSeparator+lock.boot)
	if os.Getenv(constant.AgentForegroundEnv) != constant.AgentForegroundEnabled {
		env = append(env, constant.AgentForegroundEnvEntry)
	}
	argv := []string{s.binary, constant.AgentDirName, constant.CLIStartCommand}
	if err := syscall.Exec(s.binary, argv, env); err != nil { //nolint:gosec // 只重载本进程的原安装位置。
		return serveOutcome{restartable: true, err: restartError()}
	}
	return serveOutcome{}
}

// exec 只传旧批次号。新进程拿锁后用私有状态校验身份，不能将原授权用于刚刚改写的账号。
func (s startup) acceptHandover(ctx context.Context, lock *daemonLock) bool {
	boot := os.Getenv(constant.AgentRestartWorkerEnv)
	if boot == constant.EmptyString {
		return true
	}
	if os.Unsetenv(constant.AgentRestartWorkerEnv) != nil || boot != lock.previous {
		return false
	}
	old, err := readBootStatus(s.paths.Root, boot)
	if err != nil || old.PID != os.Getpid() || old.ConfigID != s.configID(boot) {
		return false
	}
	if !old.CanRestart || !old.RestartPending || stopRequested(s.marker(constant.AgentStopPrefix, boot)) {
		return false
	}
	if s.matchesGrant(lock.grant) {
		return old.GrantID == constant.EmptyString || old.GrantID == grantID(lock.grant)
	}
	// v0.3.4 原地 exec 只留下旧批次状态和空标记；普通监督启动不能走这条迁移路径。
	if old.GrantID != constant.EmptyString || lock.grant != constant.EmptyString {
		return false
	}
	guard, err := lockAutostart(ctx, s.paths)
	if err != nil {
		return false
	}
	defer closeFile(guard)
	if !s.sameConfig(ctx) || stopRequested(s.marker(constant.AgentStopPrefix, boot)) || !s.canMigrateGrant(lock.boot) {
		return false
	}
	lock.grant, err = s.writeGrant()
	return err == nil
}

// 首次升级时旧 Agent 不识别重启标记。用原批次的停止协议过渡，不撤销或重新授予自启权限。
func (s startup) restartLegacy(ctx context.Context, old Status, worker bool, warn func(string)) (Status, error) {
	if old.Active > constant.ClientEmptyList && !worker {
		return s.scheduleLegacy(ctx, old.BootID)
	}
	file, err := privateFile(s.marker(constant.AgentRestartPrefix, old.BootID), os.O_CREATE|os.O_RDWR)
	if err != nil {
		return Status{}, restartError()
	}
	defer closeFile(file)
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return Status{RestartPending: true}, nil
		}
		return Status{}, restartError()
	}
	defer func() { _ = os.Remove(file.Name()) }() //nolint:errcheck // 仅用于合并旧批次的并发请求。
	return s.waitLegacy(ctx, old, warn)
}

func (s startup) scheduleLegacy(ctx context.Context, boot string) (Status, error) {
	cmd := exec.CommandContext(context.WithoutCancel(ctx), s.binary, constant.AgentDirName, constant.CLIRestartCommand) //nolint:gosec // 本机 CLI 固定参数。
	cmd.Env = append(os.Environ(), constant.AgentRestartWorkerEnv+constant.AgentEnvSeparator+boot)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return Status{}, restartError()
	}
	go func() { _ = cmd.Wait() }() //nolint:errcheck // 终端退出后由独立进程接管。
	return Status{RestartPending: true}, nil
}

func (s startup) waitLegacy(ctx context.Context, old Status, warn func(string)) (Status, error) {
	tick := time.Tick(constant.AgentStatusInterval)
	var deadline <-chan time.Time
	var idleSince time.Time
	for {
		if !s.autostartEnabled() || !s.sameConfig(ctx) {
			return Status{}, restartError()
		}
		current, err := ReadStatus(ctx)
		if err != nil {
			return Status{}, err
		}
		if deadline != nil && current.BootID == constant.EmptyString {
			status, err := s.startAuthorized(ctx, warn)
			status.Restarted = status.Connected && status.BootID != old.BootID
			return status, err
		}
		if current.BootID != old.BootID || current.ConfigID != old.ConfigID {
			return Status{}, restartError()
		}
		// 旧版本仅发布周期快照；至少跨过一个完整的状态写入周期再判断空闲。
		if current.Active != constant.ClientEmptyList {
			idleSince = time.Time{}
		} else if idleSince.IsZero() {
			idleSince = time.Now()
		}
		if deadline == nil && !idleSince.IsZero() && time.Since(idleSince) > constant.AgentStatusInterval {
			if err := atomicfile.Write(s.marker(constant.AgentStopPrefix, old.BootID), nil, constant.ClientPrivateFileMode); err != nil {
				return Status{}, restartError()
			}
			deadline = time.After(constant.AgentStartTimeout)
		}
		select {
		case <-deadline:
			return Status{}, restartError()
		case <-ctx.Done():
			return Status{}, ctx.Err()
		case <-tick:
		}
	}
}
