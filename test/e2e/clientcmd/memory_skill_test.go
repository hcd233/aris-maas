package clientcmd_e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMemorySkillContract(t *testing.T) {
	t.Parallel()
	doc, e := os.ReadFile(filepath.Join(projectRoot(t), "internal", "client", "skills", "catalog", "aris-memory", "SKILL.md"))
	if e != nil {
		t.Fatal(e)
	}
	list, e := os.ReadFile("fixtures/memory_catalog.json")
	if e != nil {
		t.Fatal(e)
	}
	var gets atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("write")
		}
		switch r.URL.Path {
		case "/api/cli/v1/memory/identity":

			if _, err := io.WriteString(w, `{"userId":1}`); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory/list":

			if _, err := w.Write(list); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory":
			gets.Add(1)
			if r.URL.Query().Get("id") != "m3" || r.URL.Query().Get("expectedVersion") != "2" {
				t.Error(r.URL)
			}

			if _, err := io.WriteString(w, `{"project":"demo","id":"m3","body":"回归测试","version":2}`); err != nil {
				t.Error(err)
			}
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer h.Close()
	binary := buildClient(t, projectRoot(t), "")
	home := memoryHome(t, h.URL)
	for _, line := range []string{
		"aris memory list --project demo --kind experience",
		"aris memory get --project demo m3 --if-version 2",
	} {
		if !strings.Contains(string(doc), "\n"+line+"\n") {
			t.Fatalf("missing skill example: %s", line)
		}
		c := exec.CommandContext(t.Context(), binary, strings.Fields(line)[1:]...)
		c.Env = append(os.Environ(), "HOME="+home)
		b, e := c.CombinedOutput()
		out := string(b)
		if e != nil || !strings.HasPrefix(out, "# ") {
			t.Fatalf("%s: expected Markdown, got %q (error: %v)", line, out, e)
		}
		if strings.Contains(line, " list ") {
			if !strings.Contains(out, "适用于不同账号读取同一条消息的情况。") || strings.Contains(out, "回归测试") {
				t.Fatal(out)
			}
		} else if !strings.Contains(out, "回归测试") {
			t.Fatal(out)
		}
	}
	if gets.Load() != 1 {
		t.Fatal(gets.Load())
	}
}
