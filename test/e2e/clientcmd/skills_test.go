package clientcmd_e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
)

func TestSkillInstall(t *testing.T) {
	t.Parallel()
	root := projectRoot(t)
	binary := buildClient(t, root, "")
	home, project := t.TempDir(), t.TempDir()
	run := func(success bool, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, args...)
		cmd.Dir = project
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=en", "ARIS_UPDATE_BASE_URL=http://invalid.example"}
		out, err := cmd.CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	check := func(base, name string) string {
		t.Helper()
		file := filepath.Join(base, name, "SKILL.md")
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(root, "internal", "client", "skills", "catalog", name, "SKILL.md"))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: mismatch with catalog (%v)", file, err)
		}
		return file
	}
	absent := func(file string) {
		t.Helper()
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatalf("unexpected write: %s (%v)", file, err)
		}
	}
	out := run(true, "skill", "list", "--json")
	if !sonic.Valid([]byte(out)) || !strings.Contains(out, "aris-cli") || !strings.Contains(out, "aris-memory") || !strings.Contains(out, "description") || strings.Contains(out, "## ") {
		t.Fatal(out)
	}
	args := []string{"skills", "add", "-s", "aris-memory", "-s", "aris-cli", "-a", "codex,claude-code", "-a", "codex", "-g", "-y"}
	preview := run(true, append(args, "--dry-run")...)
	if strings.Count(preview, ".agents/skills/aris-cli/SKILL.md") != 1 {
		t.Fatal(preview)
	}
	absent(filepath.Join(home, ".agents"))
	run(true, args...)
	for _, prefix := range []string{".agents/skills", ".claude/skills"} {
		for _, name := range []string{"aris-cli", "aris-memory"} {
			check(filepath.Join(home, prefix), name)
		}
	}
	run(true, "skill", "install", "aris-cli", "--agent", "pi")
	check(filepath.Join(project, ".pi", "skills"), "aris-cli")
	absent(filepath.Join(project, ".pi", "skills", "aris-memory"))
	dest := t.TempDir()
	run(true, "skill", "install", "--all", "--agent", "github-copilot,opencode", "--project", dest)
	check(filepath.Join(dest, ".github", "skills"), "aris-memory")
	check(filepath.Join(dest, ".opencode", "skills"), "aris-cli")
	dir := filepath.Join(project, "custom skills")
	run(true, "skill", "install", "aris-memory", "--dir", dir)
	file := check(dir, "aris-memory")
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	run(true, "skill", "install", "aris-memory", "--dir", dir)
	after, err := os.Stat(file)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("identical file rewritten")
	}
	if err := os.WriteFile(file, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if msg := run(false, "skill", "install", "--all", "--dir", dir, "-y"); !strings.Contains(msg, "--force") {
		t.Fatal(msg)
	}
	absent(filepath.Join(dir, "aris-cli"))
	if data, err := os.ReadFile(file); err != nil || string(data) != "mine" {
		t.Fatal("user edit lost")
	}
	run(true, "skill", "install", "--all", "--dir", dir, "--force")
	check(dir, "aris-memory")
	check(dir, "aris-cli")
	for _, bad := range [][]string{
		{"--all", "--dir", dir, "--global"}, {"--all", "--dir", dir, "-a", "pi"}, {"--all", "-a", "unknown"},
		{"--all"}, {"--dir", dir}, {"--all", "--project", "", "-a", "codex"}, {"../bad", "--dir", dir},
		{"aris-cli", "--all", "--dir", dir}, {"--all", "--dir", dir, "--version", "../v0"},
	} {
		run(false, append([]string{"skill", "install"}, bad...)...)
	}
	run(true, "skill", "install", "aris-cli", "--dir", "~/custom-target")
	check(filepath.Join(home, "custom-target"), "aris-cli")
	absent(filepath.Join(project, "~"))
	external := t.TempDir()
	if err := os.Symlink(external, filepath.Join(project, ".agents")); err != nil {
		t.Fatal(err)
	}
	run(false, "skill", "install", "--all", "-a", "codex", "--force")
	run(false, "skill", "install", "--all", "--dir", ".agents/skills", "--force")
	absent(filepath.Join(external, "skills"))
}

func TestSkillAgentDirectories(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	for _, tc := range []struct{ agent, project, global string }{
		{"codex", ".agents/skills", ".agents/skills"},
		{"claude-code", ".claude/skills", ".claude/skills"},
		{"opencode", ".opencode/skills", ".config/opencode/skills"},
		{"pi", ".pi/skills", ".pi/agent/skills"},
		{"cursor", ".cursor/skills", ".cursor/skills"},
		{"gemini-cli", ".gemini/skills", ".gemini/skills"},
		{"github-copilot", ".github/skills", ".copilot/skills"},
		{"qwen-code", ".qwen/skills", ".qwen/skills"},
		{"kimi-cli", ".agents/skills", ".agents/skills"},
		{"qoder", ".agents/skills", ".agents/skills"},
		{"minimax-code", ".minimax/skills", ".minimax/skills"},
		{"antigravity", ".agents/skills", ".gemini/config/skills"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			t.Parallel()
			home, project := t.TempDir(), t.TempDir()
			for _, scope := range []struct {
				base, dir string
				flags     []string
			}{
				{home, tc.global, []string{"--global"}}, {project, tc.project, []string{"--project", project}},
			} {
				args := []string{"skill", "install", "aris-cli", "-a", tc.agent, "-y"}
				cmd := exec.CommandContext(t.Context(), binary, append(args, scope.flags...)...)
				cmd.Dir = project
				cmd.Env = []string{"HOME=" + home}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				if _, err := os.Stat(filepath.Join(scope.base, scope.dir, "aris-cli", "SKILL.md")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestSkillWizard(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	cmd := exec.CommandContext(t.Context(), "python3", "fixtures/skills_pty.py", binary)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "ARIS_LANG=en", "NO_COLOR=1", "TERM=xterm-256color")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("terminal: %v\n%s", err, out)
	}
}
