//go:build !windows

package clientcmd_e2e

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/config"
)

func TestInitNonInteractive(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/health", "/other/health":
			if auth != "" {
				t.Error("health check included credentials")
			}
		case "/api/cli/v1/aris/client/check", "/other/api/cli/v1/aris/client/check":
			switch auth {
			case "Bearer redirect":
				http.Redirect(w, r, "/unexpected", http.StatusFound)
			case "Bearer invalid":
				http.Error(w, "PRIVATE", http.StatusUnauthorized)
			case "Bearer PRIVATE", "Bearer mismatch":
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Error("unexpected key")
			}
		case "/api/cli/v1/memory/identity", "/other/api/cli/v1/memory/identity":
			id := `{"userId":1}`
			if auth == "Bearer mismatch" {
				id = `{"userId":2}`
			}
			if _, err := io.WriteString(w, id); err != nil {
				t.Error(err)
			}
		default:
			t.Error("unexpected request or redirect")
		}
	}))
	defer server.Close()
	home := memoryHome(t, server.URL)
	paths := config.Paths{Root: filepath.Join(home, ".aris")}
	store := config.NewStore(paths)
	initial := config.Config{Host: server.URL, APIKey: "main", MemoryAPIKey: "secret"}
	want := initial

	run := func(key, wantError string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, append([]string{"init", "--non-interactive"}, args...)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Env = []string{"HOME=" + home, "ARIS_API_KEY=" + key, "ARIS_LANG=en", "ARIS_NO_UPDATE_CHECK=1"}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if wantError != "" {
			if err == nil || stdout.Len() != 0 || !strings.Contains(stderr.String(), wantError) {
				t.Fatalf("%v: expected %q, got %v, %q", args, wantError, err, stderr.String())
			}
		} else if err != nil || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), "# ") || !strings.Contains(stdout.String(), paths.ConfigFile()) {
			t.Fatalf("%v: %v, stdout=%q stderr=%q", args, err, stdout.String(), stderr.String())
		}
		if strings.Contains(stderr.String(), "PRIVATE") || strings.Contains(stderr.String(), "secret") {
			t.Error("diagnostic leaked private data")
		}
		if got, err := store.Load(t.Context()); err != nil || got != want {
			t.Fatalf("%v: unexpected saved configuration, err=%v", args, err)
		}
	}
	bare := exec.CommandContext(t.Context(), binary, "init")
	bare.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	bare.Env = []string{"HOME=" + home, "ARIS_LANG=en", "ARIS_NO_UPDATE_CHECK=1"}
	if out, err := bare.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("--interactive")) {
		t.Fatalf("missing automation hint: %v, %q", err, out)
	}
	run("PRIVATE", "--host")
	run("PRIVATE", "--clear-memory-key", "--memory-key", "--clear-memory-key")
	run("", "ARIS_API_KEY", "--host", server.URL)
	run("PRIVATE", "--memory-key", "--host", server.URL, "--memory-key")
	run("PRIVATE", "https", "--host", server.URL+"?token=PRIVATE")
	run("redirect", "302", "--host", server.URL)
	run("invalid", "401", "--host", server.URL)
	run("mismatch", "memory", "--host", server.URL)

	want.APIKey = "PRIVATE"
	for range 2 {
		run("PRIVATE", "", "--host", server.URL+"/")
	}
	want.MemoryAPIKey = ""
	run("PRIVATE", "", "--host", server.URL, "--clear-memory-key")
	if err := store.Save(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	want.Host = server.URL + "/other"
	run("PRIVATE", "", "--host", want.Host)

	if err := os.Remove(paths.ConfigFile()); err != nil {
		t.Fatal(err)
	}
	run("PRIVATE", "", "--host", want.Host)
	for _, memoryKey := range []string{"mismatch", "dedicated"} {
		cmd := exec.CommandContext(t.Context(), binary, "init", "--host", want.Host, "--memory-key", "--json")
		cmd.Env = []string{"HOME=" + home, "ARIS_LANG=ja", "ARIS_API_KEY=PRIVATE", "ARIS_MEMORY_API_KEY=" + memoryKey}
		data, err := cmd.CombinedOutput()
		if !sonic.Valid(data) || bytes.Contains(data, []byte("PRIVATE")) || bytes.Contains(data, []byte(memoryKey)) {
			t.Fatal("expected safe JSON without credentials")
		}
		if memoryKey == "mismatch" {
			if err == nil {
				t.Fatal("accepted a key belonging to another account")
			}
		} else {
			var result struct{ ConfigFile string }
			if err != nil || sonic.Unmarshal(data, &result) != nil || result.ConfigFile != paths.ConfigFile() {
				t.Fatalf("init --json: %v", err)
			}
			want.MemoryAPIKey = memoryKey
		}
		if cfg, err := store.Load(t.Context()); err != nil || cfg != want {
			t.Fatalf("unexpected configuration after --memory-key: %v", err)
		}
	}
}
