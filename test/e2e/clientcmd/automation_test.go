package clientcmd_e2e

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bytedance/sonic"
)

func TestCLIExamples(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	for _, tc := range []struct{ path, usage, example string }{
		{"", "aris [command]", "aris status --json"},
		{"memory", "aris memory [command]", "aris memory list --project demo"},
		{"memory get", "aris memory get <id>", "aris memory get m1 --project demo --if-version 1 --json"},
		{"project delete", "aris project delete <name>", "aris project delete demo --if-version 1 --dry-run"},
		{"preference set", "aris preference set", "--stdin"},
		{"agent logs", "aris agent logs", "--json"},
		{"skill install", "aris skill install", "--dry-run"},
		{"init", "aris init", "aris init --interactive"},
	} {
		cmd := exec.CommandContext(t.Context(), binary, append(strings.Fields(tc.path), "--help")...)
		cmd.Env = []string{"HOME=" + t.TempDir(), "ARIS_LANG=en"}
		out, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(tc.usage)) || !bytes.Contains(out, []byte("Examples:")) ||
			!bytes.Contains(out, []byte(tc.example)) {
			t.Errorf("%s help: %v %s", tc.path, err, out)
		}
	}
	cmd := exec.CommandContext(t.Context(), binary, "help", "memory", "get")
	cmd.Env = []string{"HOME=" + t.TempDir(), "ARIS_LANG=zh"}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "示例") || !strings.Contains(string(out), "aris memory get <id> [选项]") {
		t.Fatalf("localized help: %v %s", err, out)
	}
}

func TestMemoryInputDiagnostics(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	home := t.TempDir()
	for _, tc := range []struct{ args, reason string }{
		{"memory get --project demo", "invalid_input"},
		{"memory list --private=SECRET", "invalid_input"},
		{"memory list --limit SECRET", "invalid_input"},
		{"project create demo", "invalid_project"},
		{"memory publish --project demo", "invalid_kind"},
		{"memory publish --project demo --kind task --title SECRET", "invalid_text"},
		{"memory update m1 --project demo --if-version 1", "empty_patch"},
		{"project update demo --if-version 1", "empty_patch"},
		{"preference set --if-version 1", "invalid_preference"},
		{"project delete demo", "version_required"},
		{"preference set --if-version 0 --text SECRET --stdin", "conflicting_input"},
		{"memory update m1 --project demo --if-version 2 --stdin --interactive", "conflicting_input"},
		{"memory update m1 --project demo --if-version 2 --stdin", "invalid_text"},
	} {
		args := strings.Fields(tc.args)
		cmd := exec.CommandContext(t.Context(), binary, append(args, "--json")...)
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=zh"}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		var diag struct{ Reason, Example string }
		if err == nil || len(out) != 0 || sonic.Unmarshal(stderr.Bytes(), &diag) != nil ||
			diag.Reason != tc.reason || !strings.Contains(diag.Example, "aris "+strings.Join(args[:2], " ")) ||
			strings.Contains(stderr.String(), "SECRET") {
			t.Errorf("%s: stdout=%s stderr=%s err=%v", tc.args, out, stderr.String(), err)
		}
	}
}

func TestMemoryJSONFlagParsing(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	for _, args := range []string{
		"memory get -- --json extra",
		"memory list --private --json=false",
		"memory list --project --json --private",
	} {
		cmd := exec.CommandContext(t.Context(), binary, strings.Fields(args)...)
		cmd.Env = []string{"HOME=" + t.TempDir(), "ARIS_LANG=en"}
		out, err := cmd.CombinedOutput()
		if err == nil || !bytes.HasPrefix(out, []byte("# ")) || !bytes.Contains(out, []byte("invalid_input")) || !bytes.Contains(out, []byte("aris memory ")) {
			t.Errorf("%s: expected Markdown diagnostic, got %v %q", args, err, out)
		}
	}
}

func TestMemoryPipesAndPreviews(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			if r.Method != http.MethodPut || r.URL.Path != "/api/cli/v1/preference" {
				t.Errorf("unexpected write %s %s", r.Method, r.URL)
				return
			}
			var in struct {
				Body            string
				ExpectedVersion int64
			}
			if sonic.ConfigDefault.NewDecoder(r.Body).Decode(&in) != nil || in.Body != "SECRET\n第二行" || in.ExpectedVersion != 1 {
				t.Error("unexpected preference payload")
			}
			writes.Add(1)
		}
		var body string
		switch r.URL.Path {
		case "/api/cli/v1/memory/identity":
			body = `{"userId":1}`
		case "/api/cli/v1/preference":
			body = `{"body":"SECRET","version":1,"updatedAt":"2026-12-27T01:02:03Z"}`
			if r.Method == http.MethodPut {
				body = `{"version":2,"updatedAt":"2026-12-27T01:02:03Z"}`
			}
		case "/api/cli/v1/project":
			body = `{"name":"demo","version":1,"description":"SECRET"}`
		case "/api/cli/v1/memory/quota":
			body = `{"projectVersion":1}`
		case "/api/cli/v1/memory":
			body = `{"project":"demo","id":"m1","body":"SECRET","version":1}`
			if r.URL.Query().Get("id") == "m2" {
				body = `{"project":"demo","id":"m2","version":2}`
			}
		default:
			t.Errorf("unexpected path %s", r.URL)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	home := memoryHome(t, server.URL)
	for _, args := range []string{
		"preference set --stdin",
		"preference clear --dry-run",
		"memory delete m1 --project demo --yes --dry-run",
		"project delete demo --dry-run",
	} {
		cmd := exec.CommandContext(t.Context(), binary, strings.Fields(args+" --if-version 1 --json")...)
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=en"}
		cmd.Stdin = strings.NewReader("SECRET\n第二行\n")
		out, err := cmd.CombinedOutput()
		if err != nil || !sonic.Valid(out) || bytes.Contains(out, []byte("SECRET")) {
			t.Errorf("%s: %v %s", args, err, out)
			continue
		}
		if strings.Contains(args, "--dry-run") {
			var plan struct {
				DryRun  bool
				Action  string
				Version int64
			}
			if sonic.Unmarshal(out, &plan) != nil || !plan.DryRun || plan.Version != 1 || plan.Action != strings.Join(strings.Fields(args)[:2], " ") {
				t.Errorf("%s: invalid preview %s", args, out)
			}
		}
	}
	for _, tc := range []struct{ id, reason string }{{"m2", "version_conflict"}, {"m3", "invalid_response"}} {
		cmd := exec.CommandContext(t.Context(), binary, "memory", "delete", tc.id,
			"--project", "demo", "--dry-run", "--if-version", "1", "--json")
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=en"}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if out, err := cmd.Output(); err == nil || len(out) != 0 || !strings.Contains(stderr.String(), tc.reason) {
			t.Errorf("mismatched target accepted: %v %s %s", err, out, stderr.String())
		}
	}
	if writes.Load() != 1 {
		t.Fatalf("expected exactly one write, got %d", writes.Load())
	}
}
