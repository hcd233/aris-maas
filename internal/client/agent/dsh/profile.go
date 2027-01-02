package dsh

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"gopkg.in/yaml.v3"
)

//go:embed bridge.mjs
var desktopModule []byte

func localOwner(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode()&constant.AgentGroupOrOtherWrite == constant.ClientNoPermissions &&
		(info.IsDir() || info.Mode().IsRegular() && stat.Nlink == constant.ClientSingleLink)
}

// 配置与模块只允许当前用户管理。拒绝软链接、硬链接及会阻塞读取的设备文件。
func readLocal(path string) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, constant.ClientIgnoredMode) //nolint:gosec // 仅访问受信目录下的固定文件，打开后校验属主和类型。
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // 仅读取本机配置。
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !localOwner(info) || info.Size() > constant.DSHProfileBytes {
		return nil, native.ErrTargetChanged
	}
	return io.ReadAll(io.LimitReader(file, constant.DSHProfileBytes))
}

func profilePath(root string) string {
	return filepath.Join(filepath.Dir(root), constant.DSHProfileDir)
}

func trustedTree(home, dir string) bool {
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil || !filepath.IsAbs(home) || physical != dir {
		return false
	}
	for current := dir; current != home; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() || !localOwner(info) || current == filepath.Dir(current) {
			return false
		}
	}
	return true
}

// HasDesktop 只识别 App 已初始化的桌面配置。未安装或未打开过 App 时不创建任何目录。
func HasDesktop(root string) bool {
	dir := profilePath(root)
	if !trustedTree(filepath.Dir(root), dir) {
		return false
	}
	data, err := readLocal(filepath.Join(dir, constant.DSHManifest))
	if err != nil {
		return false
	}
	node, err := sonic.Get(data, constant.DSHManifestKey, constant.DSHProfileKey, constant.DSHBundlesKey)
	if err != nil {
		return false
	}
	raw, err := node.Raw()
	var bundles []string
	if err != nil || sonic.UnmarshalString(raw, &bundles) != nil {
		return false
	}
	return slices.Contains(bundles, constant.DSHDesktopBundle) && !slices.Contains(bundles, constant.DSHExternalBundle)
}

// Cleanup 仅在上次写入的模块仍存在时尝试回收，不触及无关的桌面配置。
func Cleanup(root string) error {
	module := filepath.Join(root, constant.AgentDirName, enum.AgentHarnessDSH, constant.DSHModule)
	if _, err := os.Lstat(module); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// 卸载桌面应用后已没有配置可恢复。只删除仍与内置模块完全相同的文件。
	if _, err := os.Lstat(profilePath(root)); errors.Is(err, os.ErrNotExist) {
		owned, err := prepareModule(root, module, false)
		if err != nil || !owned {
			return err
		}
		return os.Remove(module)
	}
	return Configure(root, false)
}

// Configure 由 Agent 在本机锁内调用，先准备完整模块再发布引用，卸载时反序操作。
func Configure(root string, enable bool) error {
	if !HasDesktop(root) {
		return native.ErrTargetChanged
	}
	patch := filepath.Join(profilePath(root), constant.DSHProfilePatch)
	dir := filepath.Join(root, constant.AgentDirName, enum.AgentHarnessDSH)
	module := filepath.Join(dir, constant.DSHModule)
	original, err := readLocal(patch)
	if err != nil {
		return err
	}
	updated, err := editPatch(original, module, enable)
	if err != nil {
		return err
	}
	owned, err := prepareModule(root, module, enable)
	if err != nil {
		return err
	}
	if !bytes.Equal(updated, original) {
		if latest, err := readLocal(patch); err != nil || !bytes.Equal(latest, original) {
			return native.ErrTargetChanged
		}
		if err := atomicfile.Write(patch, updated, constant.ClientPrivateFileMode); err != nil {
			return err
		}
	}
	// 用户可能已手动移除了引用。仅回收内容未变且不再被配置引用的模块。
	if !enable && owned && !bytes.Contains(updated, []byte(constant.DSHModule)) {
		return os.Remove(module)
	}
	return nil
}

func prepareModule(root, module string, enable bool) (bool, error) {
	dir := filepath.Dir(module)
	if !trustedTree(filepath.Dir(root), filepath.Dir(dir)) {
		return false, native.ErrTargetChanged
	}
	if enable {
		if err := os.Mkdir(dir, constant.ClientPrivateDirMode); err != nil && !errors.Is(err, os.ErrExist) {
			return false, err
		}
	}
	info, err := os.Lstat(dir)
	if !enable && errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.IsDir() || !localOwner(info) || info.Mode().Perm() != constant.ClientPrivateDirMode {
		return false, native.ErrTargetChanged
	}
	current, err := readLocal(module)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !bytes.HasPrefix(current, []byte(constant.DSHBridgeHeader))) {
		return false, native.ErrTargetChanged
	}
	if enable && !bytes.Equal(current, desktopModule) {
		return false, atomicfile.Write(module, desktopModule, constant.ClientPrivateFileMode)
	}
	return bytes.Equal(current, desktopModule), nil
}

// 只接受单文档的顶层数组，按真实行号修改，保留混合换行、注释和自定义标签。
func patchList(data []byte) (*yaml.Node, error) {
	if len(data) > constant.DSHProfileBytes || bytes.Contains(bytes.ReplaceAll(data, []byte(constant.NewlineCRLF), nil), []byte(constant.DSHCarriageReturn)) {
		return nil, native.ErrTargetChanged
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if decoder.Decode(&doc) != nil || len(doc.Content) != constant.DSHSingleItem || !errors.Is(decoder.Decode(new(yaml.Node)), io.EOF) {
		return nil, native.ErrTargetChanged
	}
	root := doc.Content[constant.ClientFirstIndex]
	if root.Kind != yaml.SequenceNode || root.Column != constant.DSHFirstColumn {
		return nil, native.ErrTargetChanged
	}
	return root, nil
}

// 只卸载 Aris 创建的独立条目。用户可在它前后增加设置，修改了条目自身时保留现场。
func removeRow(lines []string, root *yaml.Node, row string) ([]string, error) {
	for _, item := range root.Content {
		i := item.Line - constant.DSHFirstLine
		if i < constant.ClientFirstIndex || i >= len(lines) || !strings.HasPrefix(lines[i], row) {
			continue
		}
		suffix := strings.TrimPrefix(lines[i], row)
		if item.Kind != yaml.MappingNode || len(item.Content) != constant.DSHMappingPair ||
			(strings.TrimSpace(suffix) != constant.EmptyString && !strings.HasPrefix(strings.TrimSpace(suffix), constant.DSHComment)) {
			return nil, native.ErrTargetChanged
		}
		if len(root.Content) == constant.DSHSingleItem {
			lines[i] = constant.DSHEmptyPatch + suffix
			return lines, nil
		}
		return slices.Delete(lines, i, i+constant.DSHSingleItem), nil
	}
	return nil, native.ErrTargetChanged
}

func insertRow(lines []string, root *yaml.Node, row string) ([]string, error) {
	i := root.Line - constant.DSHFirstLine
	if i < constant.ClientFirstIndex || i >= len(lines) {
		return nil, native.ErrTargetChanged
	}
	if len(root.Content) == constant.ClientEmptyList && strings.HasPrefix(lines[i], constant.DSHEmptyPatch) {
		lines[i] = row + strings.TrimPrefix(lines[i], constant.DSHEmptyPatch)
		return lines, nil
	}
	if root.Style&yaml.FlowStyle != constant.ClientEmptyList {
		return nil, native.ErrTargetChanged
	}
	if strings.HasSuffix(lines[i], constant.DSHCarriageReturn) {
		row += constant.DSHCarriageReturn
	}
	return slices.Insert(lines, i, row), nil
}

func editPatch(data []byte, module string, enable bool) ([]byte, error) {
	root, err := patchList(data)
	if err != nil {
		return nil, err
	}
	path, err := sonic.MarshalString(module)
	if err != nil {
		return nil, err
	}
	row := fmt.Sprintf(constant.DSHInsertTemplate, path)
	lines := strings.Split(string(data), constant.NewlineLF)
	expected := len(root.Content)
	switch bytes.Count(data, []byte(constant.DSHEntryID)) {
	case constant.ClientEmptyList:
		if !enable {
			return data, nil
		}
		lines, err = insertRow(lines, root, row)
		expected++
	case constant.DSHSingleItem:
		lines, err = removeRow(lines, root, row)
		if enable {
			return data, err
		}
		expected--
	default:
		return nil, native.ErrTargetChanged
	}
	if err != nil {
		return nil, err
	}
	out := []byte(strings.Join(lines, constant.NewlineLF))
	if after, err := patchList(out); err != nil || len(after.Content) != expected {
		return nil, native.ErrTargetChanged
	}
	return out, nil
}
