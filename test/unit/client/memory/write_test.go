package memory_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/config"
	m "github.com/hcd233/aris-maas/internal/client/memory"
)

type tty struct {
	*strings.Reader
	bytes.Buffer
}

func (t *tty) Read(p []byte) (int, error) {
	if t.Reader.Len() == 0 {
		code := regexp.MustCompile(`\[([0-9a-f]{6})\]`).FindStringSubmatch(t.String())
		if len(code) == 2 {
			t.Reader = strings.NewReader(code[1] + "\n")
		}
	}
	return t.Reader.Read(p)
}
func (t *tty) Write(p []byte) (int, error) { return t.Buffer.Write(p) }
func TestMemoryStdin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	o := m.WriteOptions{
		Options: m.Options{Group: "memory", Action: "publish", Project: "demo", Kind: "task"},
	}
	missingTitle := strings.NewReader("unread")
	o.TextInput = missingTitle
	if err := m.Write(t.Context(), o, io.Discard); err == nil || missingTitle.Len() != len("unread") {
		t.Fatal("missing title must fail before consuming stdin")
	}
	o.Title, o.Description = "test", "pipe"
	for _, tc := range []struct {
		size   int
		reason string
	}{{64 << 10, "not_configured"}, {64<<10 + 1, "invalid_text"}} {
		o.TextInput = strings.NewReader(strings.Repeat("x", tc.size))
		err := m.Write(t.Context(), o, io.Discard)
		if err == nil || !strings.Contains(m.Message(err, false, ""), tc.reason) {
			t.Errorf("stdin %d bytes: %v", tc.size, err)
		}
	}
}

func TestClearNeedsExplicitConfirmation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var clears atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := `{"userId":1}`
		if r.URL.Path == "/api/cli/v1/preference" {
			body = `{"body":"prior value","version":4}`
			if r.Method == http.MethodDelete {
				clears.Add(1)
				body = `{"version":5,"updatedAt":"2026-12-27T01:02:03Z"}`
			}
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	paths, err := config.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.NewStore(paths).Save(t.Context(), config.Config{Host: srv.URL, APIKey: "key"}); err != nil {
		t.Fatal(err)
	}
	o := m.WriteOptions{Options: m.Options{Group: "preference", Action: "clear", HasVersion: true, Version: 4}}
	term := &tty{Reader: strings.NewReader("")}
	var out bytes.Buffer
	err = m.ExecuteWrite(t.Context(), o, term, &out)
	if err == nil || err.Error() != "confirmation_required" || term.String() != "" || out.Len() != 0 || clears.Load() != 0 {
		t.Fatalf("default clear: err=%v terminal=%q, output=%q", err, term.String(), out.String())
	}
	o.Interactive = true
	if err = m.ExecuteWrite(t.Context(), o, term, &out); err != nil {
		t.Fatal(err)
	}
	if clears.Load() != 1 || !strings.Contains(term.String(), "prior value") || !strings.HasPrefix(term.String(), "#") ||
		!strings.Contains(out.String(), "5") || strings.Contains(out.String(), "prior value") {
		t.Fatalf("interactive clear: terminal=%q output=%q", term.String(), out.String())
	}
}

func TestMemoryConfirmation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var writes, lookups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Method == "GET" && strings.Contains(string(b)+r.URL.String(), "SECRET") {
			t.Error("draft leaked")
		}
		switch r.URL.Path {
		case "/api/cli/v1/memory/identity":
			if _, err := io.WriteString(w, `{"userId":1}`); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory/quota":
			if _, err := io.WriteString(w, `{"projectVersion":42,"partitions":[{"limit":{"kind":"task","perItem":5000,"count":10}}]}`); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory":
			attempt := writes.Add(1)
			if !strings.Contains(string(b), "SECRET") {
				t.Error("missing body")
			}
			if attempt == 1 {
				w.WriteHeader(502)
				return
			}
			if _, err := io.WriteString(w, `{"project":"demo","id":"m9","version":1,"updatedAt":"2026-12-27T01:02:03Z"}`); err != nil {
				t.Error(err)
			}
		case "/api/cli/v1/memory/creation":
			if lookups.Add(1) == 1 {
				if _, err := io.WriteString(w, `{"state":"created"}`); err != nil {
					t.Error(err)
				}
				return
			}

			if _, err := io.WriteString(w, `{"state":"created","id":"m9","version":1}`); err != nil {
				t.Error(err)
			}
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	paths, _ := config.DefaultPaths()
	if e := config.NewStore(paths).Save(t.Context(), config.Config{Host: srv.URL, APIKey: "key"}); e != nil {
		t.Fatal(e)
	}
	o := m.WriteOptions{Options: m.Options{Group: "memory", Action: "publish", Project: "demo", Kind: "task", JSON: true}, Title: "task", Description: "goal", Text: "SECRET"}
	for i, answer := range []string{"task\ngoal\nSECRET\n.\nno\n", "task\ngoal\nSECRET\n.\n", "", ""} {
		o.Interactive = i < 2
		o.JSON = !o.Interactive
		term := &tty{Reader: strings.NewReader(answer)}
		var out bytes.Buffer
		e := m.ExecuteWrite(t.Context(), o, term, &out)
		if i == 0 && writes.Load() != 0 || i < 3 && e == nil || strings.Contains(out.String(), "SECRET") {
			t.Fatal(i, e, out.String())
		}
		if i == 1 {
			files, _ := os.ReadDir(paths.Root)
			for _, f := range files {
				data, _ := os.ReadFile(paths.Root + "/" + f.Name())
				if bytes.Contains(data, []byte("SECRET")) {
					t.Error("saved draft")
				}
			}
		}
		if i == 3 && (e != nil || !strings.Contains(out.String(), "m9")) {
			t.Fatal(i, e, out.String())
		}
	}
	if writes.Load() != 1 || lookups.Load() != 2 {
		t.Fatal("duplicate")
	}

	// 每次都先制造一次已提交但输出失败的发布，然后改动单个字段。
	for _, change := range []func(*m.WriteOptions){
		func(next *m.WriteOptions) { next.Kind = "experience" },
		func(next *m.WriteOptions) { next.Text += "-B" },
		func(next *m.WriteOptions) { next.Title += "-B" },
		func(next *m.WriteOptions) { next.Description += "-B" },
	} {
		reader, broken := io.Pipe()
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		if err := m.ExecuteWrite(t.Context(), o, nil, broken); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
		count := writes.Load()
		next := o
		change(&next)
		var out bytes.Buffer
		err := m.ExecuteWrite(t.Context(), next, nil, &out)
		msg := m.Message(err, true, "")
		if err == nil || !strings.Contains(msg, "pending_request_mismatch") || !strings.Contains(msg, "m9") ||
			strings.Contains(msg, "SECRET") || out.Len() != 0 || writes.Load() != count {
			t.Fatalf("different request: %v, %s, stdout %q", err, msg, out.String())
		}
	}

	t.Run("publish and recovered receipt both fail to reach stdout", func(t *testing.T) {
		priorWrites, priorLookups := writes.Load(), lookups.Load()
		reader, broken := io.Pipe()
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		defer broken.Close()
		for attempt := range 2 {
			retry := o
			retry.Title = strings.Repeat(" ", attempt) + o.Title
			err := m.ExecuteWrite(t.Context(), retry, nil, broken)
			if !errors.Is(err, io.ErrClosedPipe) || m.Message(err, true, "") != "{\n  \"reason\": \"output_failed\"\n}" {
				t.Fatalf("attempt %d: got %v, want closed pipe", attempt, err)
			}
		}
		// 并发遗留了另一个排序更靠前的未决请求，恢复时应优先选择内容匹配的那一笔。
		other := m.Pending{
			Host: srv.URL, UserID: 1, Project: "demo", Operation: "memory",
			RequestID: "00000000-0000-0000-0000-000000000001", ContentDigest: "other",
		}
		data, err := sonic.Marshal(other)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(paths.Root, "memory-"+other.RequestID+".pending")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := m.ExecuteWrite(t.Context(), o, nil, &out); err != nil || !strings.Contains(out.String(), "m9") {
			t.Fatalf("retry: %v, output %q", err, out.String())
		}
		if err := os.Remove(path); err != nil {
			t.Fatalf("other pending request was lost: %v", err)
		}
		posts, gets := writes.Load()-priorWrites, lookups.Load()-priorLookups
		if posts != 1 || gets != 2 {
			t.Errorf("want one publish and two receipt lookups, got %d and %d", posts, gets)
		}
		if pending, err := filepath.Glob(filepath.Join(paths.Root, "memory-*.pending")); err != nil || len(pending) != 0 {
			t.Fatalf("pending after successful output: %v, %v", pending, err)
		}
	})
}
