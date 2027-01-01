// Package agent 管理当前用户的本机 Agent。
package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// LoadDevice 在配置根目录下读取设备身份。只有首次启动时创建，损坏时保留原件。
func LoadDevice(root string) ([constant.AgentDeviceBytes]byte, error) {
	return loadDevice(context.Background(), root)
}

// loadDevice 让后台启动在等待其他进程初始化设备时也能响应父进程退出。
func loadDevice(ctx context.Context, root string) ([constant.AgentDeviceBytes]byte, error) {
	var device [constant.AgentDeviceBytes]byte
	dir, err := openAgentDir(root)
	if err != nil {
		return device, err
	}
	defer func() { _ = dir.Close() }() //nolint:errcheck // 只读目录，关闭时释放短期锁
	if err := lockAgentDir(ctx, dir); err != nil {
		return device, err
	}
	path := filepath.Join(dir.Name(), constant.AgentDeviceFileName)
	// 禁止跟随链接，若文件被换成 FIFO 也不会在检查类型前阻塞。
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	f, err := os.OpenFile(path, flags, constant.ClientIgnoredMode) //nolint:gosec // 私有目录下的固定文件名
	if errors.Is(err, os.ErrNotExist) {
		if _, err := rand.Read(device[:]); err != nil {
			return device, ierr.Wrap(ierr.ErrInternal, err, constant.AgentGenerateDeviceMessage)
		}
		if err := atomicfile.Write(path, device[:], constant.ClientPrivateFileMode); err != nil {
			return [constant.AgentDeviceBytes]byte{}, err
		}
		return device, nil
	}
	if err != nil {
		return device, ierr.Wrap(ierr.ErrInternal, err, constant.AgentOpenDeviceMessage)
	}
	defer func() { _ = f.Close() }() //nolint:errcheck // 只读文件
	info, err := f.Stat()
	if err != nil {
		return device, ierr.Wrap(ierr.ErrInternal, err, constant.AgentInspectDeviceMessage)
	}
	if !ownerMatches(info) || info.Mode() != constant.ClientPrivateFileMode || info.Size() != constant.AgentDeviceBytes {
		return device, ierr.New(ierr.ErrValidation, constant.AgentInvalidDeviceMessage)
	}
	if _, err := io.ReadFull(f, device[:]); err != nil {
		return [constant.AgentDeviceBytes]byte{}, ierr.Wrap(ierr.ErrInternal, err, constant.AgentReadDeviceMessage)
	}
	return device, nil
}

// lockAgentDir 仅在初始化设备或写状态时短暂持有，等待期间可响应停止请求。
func lockAgentDir(ctx context.Context, dir *os.File) error {
	flags := syscall.LOCK_EX
	if ctx.Done() != nil {
		flags |= syscall.LOCK_NB
	}
	for {
		err := syscall.Flock(int(dir.Fd()), flags)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return ierr.Wrap(ierr.ErrInternal, err, constant.AgentLockDirectoryMessage)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(constant.AgentStatusInterval):
		}
	}
}

// openAgentDir 复用现有配置目录，不更改其权限，也不跟随配置根或私有目录的符号链接。
func openAgentDir(root string) (*os.File, error) {
	if !filepath.IsAbs(root) {
		return nil, ierr.New(ierr.ErrValidation, constant.AgentInvalidClientDirMessage)
	}
	root = filepath.Clean(root)
	if err := os.Mkdir(root, constant.ClientPrivateDirMode); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, ierr.Wrap(ierr.ErrInternal, err, constant.AgentCreateClientDirMessage)
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || !ownerMatches(info) || info.Mode()&constant.AgentGroupOrOtherWrite != constant.ClientNoPermissions {
		return nil, ierr.New(ierr.ErrValidation, constant.AgentUnsafeClientDirMessage)
	}
	path := filepath.Join(root, constant.AgentDirName)
	if err := os.Mkdir(path, constant.ClientPrivateDirMode); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, ierr.Wrap(ierr.ErrInternal, err, constant.AgentCreateAgentDirMessage)
	}
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, constant.ClientIgnoredMode)
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrInternal, err, constant.AgentOpenAgentDirMessage)
	}
	info, err = dir.Stat()
	if err != nil || !ownerMatches(info) || info.Mode() != os.ModeDir|constant.ClientPrivateDirMode {
		_ = dir.Close() //nolint:errcheck // 校验失败，丢弃只读句柄
		return nil, ierr.New(ierr.ErrValidation, constant.AgentUnsafeAgentDirMessage)
	}
	return dir, nil
}

func ownerMatches(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return false
	}
	return info.IsDir() || stat.Nlink == constant.ClientSingleLink
}
