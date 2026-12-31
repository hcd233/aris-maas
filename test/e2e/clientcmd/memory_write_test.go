//go:build !windows

package clientcmd_e2e

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestMemoryNoTerminal(t *testing.T) {
	t.Parallel()

	binary := buildClient(t, projectRoot(t), "")
	home := t.TempDir()
	for _, tc := range []struct {
		args   []string
		reason string
	}{
		{[]string{"memory", "publish", "--project", "demo", "--kind", "task", "--title", "x",
			"--description", "y", "--text", "SECRET"}, "not_configured"},
		{[]string{"memory", "publish", "--project", "demo", "--kind", "task", "--interactive"}, "terminal_required"},
		{[]string{"project", "create", "demo", "--description", "test"}, "not_configured"},
		{[]string{"project", "delete", "demo", "--if-version", "1"}, "confirmation_required"},
		{[]string{"memory", "delete", "m1", "--project", "demo", "--if-version", "1"}, "confirmation_required"},
		{[]string{"preference", "clear", "--if-version", "1"}, "confirmation_required"},
		{[]string{"project", "delete", "demo", "--if-version", "1", "--interactive"}, "terminal_required"},
		{[]string{"memory", "delete", "m1", "--project", "demo", "--if-version", "1", "--interactive"}, "terminal_required"},
		{[]string{"preference", "clear", "--if-version", "1", "--interactive"}, "terminal_required"},
		{[]string{"preference", "clear", "--if-version", "1", "--interactive", "--yes"}, "conflicting_input"},
		{[]string{"project", "delete", "demo", "--yes"}, "version_required"},
		{[]string{"memory", "delete", "m1", "--project", "demo", "--yes"}, "version_required"},
		{[]string{"preference", "clear", "--yes"}, "version_required"},
	} {
		if !slices.Contains(tc.args, "--interactive") {
			tc.args = append(tc.args, "--json")
		}
		cmd := exec.CommandContext(t.Context(), binary, tc.args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Env = append(os.Environ(), "HOME="+home)
		data, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(data), tc.reason) || strings.Contains(string(data), "SECRET") {
			t.Errorf("%s %s: want %s, got %v %s", tc.args[0], tc.args[1], tc.reason, err, data)
		}
	}
}
