package memory_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hcd233/aris-mass/internal/client/config"
	m "github.com/hcd233/aris-mass/internal/client/memory"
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
			writes.Add(1)
			if !strings.Contains(string(b), "SECRET") {
				t.Error("missing body")
			}
			w.WriteHeader(502)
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
}
