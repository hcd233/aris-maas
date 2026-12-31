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
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/client/config"
)

func memoryHome(t *testing.T, host string) string {
	t.Helper()
	home := t.TempDir()
	err := config.NewStore(config.Paths{Root: filepath.Join(home, ".aris")}).Save(t.Context(), config.Config{Host: host, APIKey: "main", MemoryAPIKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestMemoryMarkdownAndDryRun(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write %s", r.Method)
		}
		var result string
		switch r.URL.Path {
		case "/api/cli/v1/memory/identity":
			result = `{"userId":99}`
		case "/api/cli/v1/preference":
			result = `{"body":"private note","version":3,"usedChars":12,"maxChars":10000}`
		case "/api/cli/v1/memory/list":
			result = `{"project":"demo","items":[{"id":"m1","kind":"task","status":"active","title":"a|b","version":3}],"nextCursor":"page2"}`
		case "/api/cli/v1/project/list":
			result = `{"items":[{"name":"demo","description":"the project","version":2}]}`
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if _, err := io.WriteString(w, result); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	home := memoryHome(t, srv.URL)
	for _, tc := range []struct {
		args string
		want []string
	}{
		{"memory --help", []string{"メモリの概要", "タスクの状態", "メモリを削除"}},
		{"project delete --help", []string{"すべてのメモリ", "--dry-run", "--yes", "--interactive"}},
		{"preference get", []string{"個人設定", "private note", "10000"}},
		{"project list", []string{"プロジェクト一覧", "demo", "the project"}},
		{"memory list --project demo --kind task", []string{"メモリ一覧", "demo", "m1", "active", "page2"}},
		{"preference clear --if-version 3 --dry-run", []string{"preference clear", "3"}},
		{"--json preference clear --if-version 3 --dry-run", []string{"{\n  \"dryRun\": true", "\"version\": 3"}},
	} {
		cmd := exec.CommandContext(t.Context(), binary, strings.Fields(tc.args)...)
		cmd.Env = append(os.Environ(), "HOME="+home, "ARIS_LANG=ja")
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %s %v", tc.args, data, err)
		}
		out := string(data)
		if strings.HasPrefix(tc.args, "--json") {
			if !sonic.Valid(data) {
				t.Errorf("invalid JSON: %s", out)
			}
		} else if !strings.HasPrefix(out, "#") {
			t.Errorf("missing Markdown title: %s", out)
		}
		for _, token := range tc.want {
			if !strings.Contains(out, token) {
				t.Errorf("%s missing %q in %s", tc.args, token, out)
			}
		}
		if strings.Contains(tc.args, "clear") && (strings.Contains(out, "private note") || strings.Contains(out, "99")) {
			t.Errorf("dry-run includes private data: %s", out)
		}
	}
}

func TestMemoryReadCommands(t *testing.T) {
	t.Parallel()
	binary := buildClient(t, projectRoot(t), "")
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/cli/v1/memory/identity" {
			if _, err := io.WriteString(w, `{"userId":1}`); err != nil {
				t.Error(err)
			}
			return
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("wrong Key")
		}
		switch r.URL.Path {
		case "/api/cli/v1/project/list":
			// 连接在响应头之前断开，CLI 应报告请求失败且不得返回原始网络错误。
			panic(http.ErrAbortHandler)
		case "/api/cli/v1/memory/list":
			if r.URL.Query().Get("project") != "中文 项目" || r.URL.Query().Get("status") != "active" {
				t.Error(r.URL)
			}

			if _, err := io.WriteString(w, `{"items":[{"id":"m1","title":"目标","description":"描述","version":1,"kind":"task","status":"active","updatedAt":"2026-12-27T01:02:03Z"}],"nextCursor":null}`); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory":

			if _, err := io.WriteString(w, `{"error":{"code":10009,"message":"DO_NOT_SHOW"},"diagnostic":{"reason":"version_conflict"}}`); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer h.Close()
	home := memoryHome(t, h.URL)
	for _, tc := range []struct {
		args   []string
		want   string
		failed bool
	}{
		{[]string{"memory", "list", "--kind", "task", "--status", "active", "--project", "中文 项目"}, "描述", false},
		{[]string{"memory", "quota"}, "project_required", true},
		{[]string{"project", "list"}, `"reason": "request_failed"`, true},
		{[]string{"memory", "get", "m1", "--project", "demo", "--if-version", "1"}, "version_conflict", true},
	} {
		cmd := exec.CommandContext(t.Context(), binary, append(tc.args, "--json")...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		e := cmd.Run()
		if (e != nil) != tc.failed {
			t.Fatal(e, stderr.String())
		}
		if tc.failed {
			stdout, stderr = stderr, stdout
		}
		if !sonic.Valid(stdout.Bytes()) || !strings.HasPrefix(stdout.String(), "{\n  ") || !strings.Contains(stdout.String(), tc.want) || strings.Contains(stdout.String(), "DO_NOT_SHOW") || stderr.Len() != 0 {
			t.Fatal(stdout.String(), stderr.String())
		}
	}
}
