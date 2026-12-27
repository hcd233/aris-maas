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

			if _, err := io.WriteString(w, `{"userId":1,"memoryAccess":"read"}`); err != nil {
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
	for _, line := range []string{"aris memory list --project demo --kind experience --json", "aris memory get --project demo m3 --if-version 2 --json"} {
		if !strings.Contains(string(doc), line) {
			t.Fatal(line)
		}
		c := exec.CommandContext(t.Context(), binary, strings.Fields(line)[1:]...)
		c.Env = append(os.Environ(), "HOME="+home)
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(string(b))
		}
		if strings.Contains(line, " list ") && (!strings.Contains(string(b), "description") || strings.Contains(string(b), "body")) {
			t.Fatal(string(b))
		}
	}
	if gets.Load() != 1 {
		t.Fatal(gets.Load())
	}
}
