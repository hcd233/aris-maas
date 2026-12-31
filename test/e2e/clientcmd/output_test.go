package clientcmd_e2e

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
)

func TestOutputModes(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	home := t.TempDir()
	run := func(args string, fail bool) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, strings.Fields(args)...)
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=ja", "CLICOLOR_FORCE=1", "ARIS_NO_UPDATE_CHECK=1"}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if (err != nil) != fail || (fail && len(out) != 0) || (!fail && stderr.Len() != 0) {
			t.Fatalf("%s: %v stdout=%q stderr=%q", args, err, out, stderr.String())
		}
		if fail {
			return stderr.String()
		}
		if bytes.Contains(out, []byte("\x1b")) {
			t.Fatalf("unexpected terminal output for %s: %q", args, out)
		}
		return string(out)
	}
	for _, args := range []string{"--help", "help agent", "agent status", "agent stop", "status", "version", "--version", "skill list", "skill install --all --dir " + home + " --dry-run"} {
		if got := run(args, false); !strings.HasPrefix(got, "# ") {
			t.Errorf("%s: missing Markdown heading: %q", args, got)
		}
		got := run("--json "+args, false)
		if !sonic.Valid([]byte(got)) || !strings.Contains(got, "\n  \"") {
			t.Errorf("%s: expected indented JSON: %q", args, got)
		}
	}
	var help struct {
		Flags []struct{ Name, Type string }
	}
	if err := sonic.UnmarshalString(run("help init --json", false), &help); err != nil {
		t.Fatal(err)
	}
	options := make(map[string]string)
	for _, flag := range help.Flags {
		options[flag.Name] = flag.Type
	}
	if options["host"] != "string" || options["json"] != "bool" || options["interactive"] != "bool" {
		t.Fatalf("missing help options: %v", options)
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		args := "completion " + shell
		script := run(args, false)
		var wrapped struct{ Shell, Script string }
		if err := sonic.UnmarshalString(run(args+" --json", false), &wrapped); err != nil || wrapped.Shell != shell || script == "" || script != wrapped.Script {
			t.Errorf("completion %s: invalid JSON wrapper: %v", shell, err)
		}
	}
	for _, args := range []string{"init", "model export", "skill install"} {
		got := run(args, true)
		if !strings.Contains(got, "aris ") {
			t.Errorf("%s: missing example: %q", args, got)
		}
	}
	for _, args := range []string{"init --json", "agent start --json", "skill install --json", "--json model export", "status --bad-secret --json", "--json private-arg"} {
		got := run(args, true)
		if !sonic.Valid([]byte(got)) || !strings.Contains(got, "\n  \"") || strings.Contains(got, "bad-secret") || strings.Contains(got, "private-arg") {
			t.Errorf("%s: expected safe indented error: %s", args, got)
		}
	}
	if got := run("agent logs -n --json", true); sonic.Valid([]byte(got)) {
		t.Errorf("option value was interpreted as an output flag: %s", got)
	}
	if got := run("version --interactive --json", true); !strings.Contains(got, "--interactive") || !strings.Contains(got, "--json") {
		t.Fatal(got)
	}
	if got := run("--help", false); !strings.Contains(got, "日本語") && !strings.Contains(got, "コマンド") {
		t.Fatal(got)
	}
}
