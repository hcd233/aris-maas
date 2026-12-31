package clientcmd

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
)

func runAgentView(t *testing.T, binary string, args ...string) (out, errOut string, runErr error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Env = []string{
		"HOME=" + t.TempDir(),
		"ARIS_LANG=en",
		"ARIS_NO_UPDATE_CHECK=1",
		"NO_COLOR=1",
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestAgentStatusAndStopViews(t *testing.T) {
	t.Parallel()
	binary := filepath.Join(t.TempDir(), "aris")
	runGo(t, "build", "-o", binary, "./cmd/client")

	for _, name := range []string{"status", "stop"} {
		t.Run(name+" markdown", func(t *testing.T) {
			t.Parallel()
			out, stderr, err := runAgentView(t, binary, "agent", name)
			if err != nil || stderr != "" {
				t.Fatalf("agent %s failed: %v stderr=%q", name, err, stderr)
			}
			if !strings.HasPrefix(out, "# ") || !strings.HasSuffix(out, "\n") {
				t.Fatalf("expected Markdown output with newline, got %q", out)
			}
		})

		t.Run(name+" json", func(t *testing.T) {
			t.Parallel()
			out, stderr, err := runAgentView(t, binary, "agent", name, "--json")
			if err != nil || stderr != "" {
				t.Fatalf("agent %s --json failed: %v stderr=%q", name, err, stderr)
			}
			if !sonic.Valid([]byte(out)) || !strings.Contains(out, "\n  \"") || !strings.HasSuffix(out, "\n") {
				t.Fatalf("expected indented JSON with trailing newline, got %q", out)
			}
			if name == "status" {
				var report struct {
					State string `json:"state"`
				}
				if err := sonic.UnmarshalString(out, &report); err != nil || report.State == "" {
					t.Fatalf("status JSON missing state: %v %q", err, out)
				}
			} else {
				var report struct {
					Stopped bool `json:"stopped"`
				}
				if err := sonic.UnmarshalString(out, &report); err != nil {
					t.Fatalf("stop JSON invalid shape: %v %q", err, out)
				}
			}
		})
	}

	t.Run("status interactive stays non markdown", func(t *testing.T) {
		t.Parallel()
		out, stderr, err := runAgentView(t, binary, "agent", "status", "--interactive")
		if err != nil || stderr != "" || strings.HasPrefix(out, "# ") || out == "" {
			t.Fatalf("unexpected interactive status output: err=%v stderr=%q out=%q", err, stderr, out)
		}
	})
}
