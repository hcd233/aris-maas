package clientcmd_e2e

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/config"
)

func TestModelExportFlags(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	home := t.TempDir()
	const key = "private-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/cli/v1/model/list" || r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("unexpected model request")
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, "fixtures/export_models.json")
	}))
	defer server.Close()
	store := config.NewStore(config.Paths{Root: filepath.Join(home, ".aris")})
	if err := store.Save(t.Context(), config.Config{Host: server.URL, APIKey: key}); err != nil {
		t.Fatal(err)
	}

	run := func(fail bool, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, append([]string{"model", "export"}, args...)...)
		cmd.Env = modelExportEnv(home, "ja")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if strings.Contains(stdout.String()+stderr.String(), key) || bytes.Contains(stdout.Bytes(), []byte("\x1b")) {
			t.Fatal("unsafe output")
		}
		if (err != nil) != fail || ctx.Err() != nil || (fail && stdout.Len() != 0) || (!fail && stderr.Len() != 0) {
			t.Fatalf("%v: err=%v, stdout=%q stderr=%q", args, err, stdout.String(), stderr.String())
		}
		return stdout.String() + stderr.String()
	}

	if out := run(true); !strings.Contains(out, "--target") || !strings.Contains(out, "--model") {
		t.Fatalf("missing headless example: %s", out)
	}
	run(true, "--target", "pi", "--model", "missing")
	run(true, "--target", "codex", "--model", "demo", "--protocol", "anthropic-messages", "--dry-run")
	run(true, "--target", "pi", "--model", "demo", "--interactive")
	if out := run(true, "--target", "codex", "--model", "demo,unrelated", "--dry-run"); !strings.Contains(out, "--model") {
		t.Fatal("accepted a Codex model that cannot be written")
	}
	out := run(false, "--target", "codex", "--model", "demo,demo", "--dry-run")
	if !strings.Contains(out, "openai-responses") {
		t.Fatalf("missing fixed protocol: %s", out)
	}
	path := filepath.Join(home, ".pi", "agent", "models.json")
	out = run(false, "--target", "pi", "--model", "demo", "--dry-run")
	if !strings.HasPrefix(out, "#") || !strings.Contains(out, "demo") || !strings.Contains(out, path) || !strings.Contains(out, "プレビュー") {
		t.Fatalf("missing markdown preview: %q", out)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("preview created configuration directory")
	}
	out = run(false, "--target", "pi", "--model", "demo", "--model", "unrelated", "--json")
	var result struct {
		Target      string
		DryRun      bool
		Models      []string
		Connections []struct {
			Path, Protocol string
			Affected       []string
		}
	}
	if err := sonic.UnmarshalString(out, &result); err != nil || result.Target != "pi" || result.DryRun || len(result.Models) != 2 ||
		len(result.Connections) != 1 || result.Connections[0].Path != path || result.Connections[0].Protocol != "openai-completions" ||
		!strings.Contains(out, "\n  \"") {
		t.Fatalf("invalid export result: %v %q", err, out)
	}
	original, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(original, []byte("demo")) || !bytes.Contains(original, []byte("unrelated")) {
		t.Fatal("selected models not saved")
	}
	change := []string{"--target", "pi", "--model", "demo", "--protocol", "openai-responses"}
	if out := run(true, change...); !strings.Contains(out, "--yes") {
		t.Fatalf("missing confirmation hint: %q", out)
	}
	out = run(false, append(change, "--yes", "--dry-run", "--json")...)
	if err := sonic.UnmarshalString(out, &result); err != nil || !result.DryRun || len(result.Connections) != 1 ||
		len(result.Connections[0].Affected) != 1 || result.Connections[0].Affected[0] != "unrelated" {
		t.Fatalf("missing impact: %v %q", err, out)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("preview changed backup")
	}
	if out := run(false, append(change, "--yes")...); !strings.Contains(out, path+".bak") {
		t.Fatalf("missing backup: %q", out)
	}
	if backup, err := os.ReadFile(path + ".bak"); err != nil || !bytes.Equal(backup, original) {
		t.Fatal("incorrect backup or preview wrote the configuration")
	}

	profile := filepath.Join(home, ".dsh", "profiles", "desktop")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	out = run(false, "--target", "dsh", "--model", "demo,unrelated", "--dry-run")
	if !strings.Contains(out, filepath.Join(home, ".dsh", ".credentials.yaml")) {
		t.Fatal("missing DSH credential path in the preview")
	}
	run(false, "--target", "dsh", "--model", "demo,unrelated")
	run(true, "--target", "dsh", "--model", "demo")
	out = run(false, "--target", "dsh", "--model", "demo", "--dry-run", "--json")
	if removed, err := sonic.GetFromString(out, "connections", 0, "removed", 0); err != nil {
		t.Fatalf("missing DSH removal: %v %q", err, out)
	} else if id, err := removed.String(); err != nil || id != "unrelated" {
		t.Fatal("wrong DSH model chosen for removal")
	}
	if data, err := os.ReadFile(filepath.Join(profile, "cordis.patch.yml")); err != nil || !bytes.Contains(data, []byte("unrelated")) {
		t.Fatal("unconfirmed DSH removal changed the patch")
	}

	qoder := filepath.Join(home, ".qoder", "settings.json")
	if err := os.MkdirAll(filepath.Dir(qoder), 0o700); err != nil {
		t.Fatal(err)
	}
	provider := `{"baseUrl":"` + server.URL + `/api/openai/v1"}`
	settings := `{"providers":{"qoder-custom-a":` + provider + `,"qoder-custom-b":` + provider + `}}`
	if err := os.WriteFile(qoder, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	target := []string{"--target", "qoder", "--model", "demo", "--yes"}
	if out := run(true, target...); !strings.Contains(out, "--provider") || !strings.Contains(out, "qoder-custom-a") {
		t.Fatalf("missing provider choices: %q", out)
	}
	run(true, append(target, "--provider", qoder+"=wrong")...)
	run(true, append(target, "--provider", qoder+"=qoder-custom-a", "--provider", qoder+"=qoder-custom-b")...)
	run(false, append(target, "--provider", qoder+"=qoder-custom-b")...)
	settingsData, err := os.ReadFile(qoder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sonic.Get(settingsData, "providers", "qoder-custom-b", "apiKey"); err != nil {
		t.Fatal("chosen provider was not updated")
	}
	if _, err := sonic.Get(settingsData, "providers", "qoder-custom-a", "apiKey"); err == nil {
		t.Fatal("updated the wrong provider")
	}
}
