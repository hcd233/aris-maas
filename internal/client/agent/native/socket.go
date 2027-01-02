package native

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// PrivateSocket 只允许当前用户拥有的私有目录和端点，路径中不能经过符号链接。
func PrivateSocket(path string) (os.FileInfo, error) {
	physical, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(path) || physical != path {
		return nil, ErrTargetChanged
	}
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || !ownedMode(dir, constant.ClientPrivateDirMode) {
		return nil, ErrTargetChanged
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == constant.ClientNoPermissions || !ownedMode(info, constant.ClientPrivateFileMode) {
		return nil, ErrTargetChanged
	}
	return info, nil
}

func ownedMode(info os.FileInfo, mode os.FileMode) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode().Perm() == mode
}

func (t Target) sameEndpoint() bool {
	if t.Harness != enum.AgentHarnessDSH {
		return sameFile(t.Binary, t.BinaryInfo, true)
	}
	info, err := PrivateSocket(t.Binary)
	return err == nil && os.SameFile(t.BinaryInfo, info) && info.ModTime().Equal(t.BinaryInfo.ModTime())
}
