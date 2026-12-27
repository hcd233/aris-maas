//go:build !windows

package clientcmd_e2e

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

func TestMemoryNoTerminal(t *testing.T) {
	t.Parallel()

	binary := buildClient(t, projectRoot(t), "")
	cmd := exec.CommandContext(t.Context(), binary, "memory", "publish", "--project", "demo", "--kind", "task", "--title", "x", "--description", "y", "--text", "SECRET", "--json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	data, e := cmd.CombinedOutput()
	if e == nil || !strings.Contains(string(data), "terminal_required") || strings.Contains(string(data), "SECRET") {
		t.Fatal(e, string(data))
	}
}
