package agent_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hcd233/aris-maas/internal/client/agent/dsh"
)

func desktopProfile(t *testing.T, patch string) (root, file string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(home, ".aris")
	profile := filepath.Join(home, ".dsh", "profiles", "desktop")
	for _, dir := range []string{filepath.Join(root, "agent"), filepath.Dir(profile)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(profile, os.DirFS("../../../e2e/agent_connection/fixtures/dsh-desktop")); err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(profile, "cordis.patch.yml")
	if err := os.WriteFile(file, []byte(patch), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, file
}

func TestDSHAutoConnect(t *testing.T) {
	t.Parallel()
	for name, initial := range map[string]string{
		"初始配置":   "# DSH\n[]\n",
		"保留已有设置": "# project\n- id: existing\n  config:\n    value: !!js secret.value\n",
		"保留行尾":   "# DSH\r\n[] # profile\r\n",
		"无末尾换行":  "- id: keep",
		"混合行尾":   "# top\n# second\r\n- id: existing\r\n  config: myvalue\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, file := desktopProfile(t, initial)
			if !dsh.HasDesktop(root) {
				t.Fatal("未识别桌面配置")
			}
			for range 2 {
				if err := dsh.Configure(root, true); err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(file)
			if err != nil || bytes.Count(got, []byte("aris-bridge")) != 1 {
				t.Fatal("重复插入", err, string(got))
			}
			module := filepath.Join(root, "agent", "dsh", "bridge.mjs")
			if info, err := os.Stat(module); err != nil || info.Mode().Perm() != 0o600 {
				t.Fatal("本机模块权限错误", err)
			}
			for range 2 {
				if err := dsh.Configure(root, false); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != initial {
				t.Fatal("原配置有变化", err, string(got))
			}
			if _, err := os.Stat(module); !os.IsNotExist(err) {
				t.Fatal("停止后仍保留模块", err)
			}
		})
	}
}

func TestDSHProfileRecreated(t *testing.T) {
	t.Parallel()
	root, file := desktopProfile(t, "[]\n")
	desktop := dsh.NewDesktop(root)
	for range 2 {
		if _, err := desktop.Scan(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(file); err != nil || bytes.Count(data, []byte("aris-bridge")) != 1 {
			t.Fatal("下次探测未自动恢复桌面连接", err)
		}
		if err := os.WriteFile(file, []byte("[]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDSHProfileRemoved(t *testing.T) {
	t.Parallel()
	root, file := desktopProfile(t, "[]\n")
	if err := dsh.Configure(root, true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := dsh.Cleanup(root); err != nil {
			t.Fatal("桌面应用已清除配置，仍应能停止 Agent", err)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "agent", "dsh", "bridge.mjs")); !os.IsNotExist(err) {
		t.Fatal("卸载桌面应用后仍保留受管模块", err)
	}
}

func TestDSHPreserveEdits(t *testing.T) {
	t.Parallel()
	root, file := desktopProfile(t, "# DSH\n[]\n")
	if err := dsh.Configure(root, true); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := append([]byte("- id: earlier\n"), before...)
	changed = append(changed, []byte("- id: custom\n  disabled: true\n")...)
	if err := os.WriteFile(file, changed, 0o600); err != nil { //nolint:gosec // 仅修改本测试临时目录里的桌面配置。
		t.Fatal(err)
	}
	if err := dsh.Configure(root, false); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "- id: earlier\n# DSH\n- id: custom\n  disabled: true\n" {
		t.Fatal("丢失启动后的修改", err, string(got))
	}
}

func TestDSHPreserveChangedEntry(t *testing.T) {
	t.Parallel()
	root, file := desktopProfile(t, "[]\n")
	if err := dsh.Configure(root, true); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Join([][]byte{before, []byte("  before: other\n- id: keep\n")}, nil)
	if err := os.WriteFile(file, changed, 0o600); err != nil { //nolint:gosec // 仅修改本测试临时目录里的桌面配置。
		t.Fatal(err)
	}
	if err := dsh.Configure(root, false); err == nil {
		t.Fatal("受管条目已被用户修改，应拒绝卸载")
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, changed) {
		t.Fatal("破坏了用户配置", err)
	}
}

func TestDSHRemovedEntry(t *testing.T) {
	t.Parallel()
	root, patch := desktopProfile(t, "[]\n")
	if err := dsh.Configure(root, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(patch, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dsh.Cleanup(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "agent", "dsh", "bridge.mjs")); !os.IsNotExist(err) {
		t.Fatal("手动移除引用后仍保留受管模块", err)
	}
}

func TestDSHProfileLimit(t *testing.T) {
	t.Parallel()
	initial := "# " + strings.Repeat("x", (4<<20)-5) + "\n[]"
	root, file := desktopProfile(t, initial)
	if err := dsh.Configure(root, true); err == nil {
		t.Fatal("加入受管项后超出读取限制，必须拒绝写入")
	}
	if err := dsh.Cleanup(root); err != nil {
		t.Fatal("未挂载的配置不应妨碍停止", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != initial {
		t.Fatal("超限写入改变了原配置", err)
	}
}

func TestDSHRefuseUnsafePatch(t *testing.T) {
	t.Parallel()
	for name, patch := range map[string]string{
		"冲突":    "- id: aris-bridge\n  disabled: true\n",
		"损坏":    "- config: [\n",
		"多文档":   "[]\n---\n[]\n",
		"配置软链接": "[]\n",
		"脚本软链接": "[]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, file := desktopProfile(t, patch)
			original := file
			switch name {
			case "配置软链接":
				original = file + ".original"
				if err := os.Rename(file, original); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(original, file); err != nil {
					t.Fatal(err)
				}
			case "脚本软链接":
				dir := filepath.Join(root, "agent", "dsh")
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(file, filepath.Join(dir, "bridge.mjs")); err != nil {
					t.Fatal(err)
				}
			}
			if err := dsh.Configure(root, true); err == nil {
				t.Fatal("应拒绝覆盖")
			}
			if got, err := os.ReadFile(original); err != nil || string(got) != patch {
				t.Fatal("修改了原配置", string(got), err)
			}
		})
	}
}
