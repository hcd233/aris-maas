package agent_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func TestAgentObserveNativeWriteGuard(t *testing.T) {
	f := newCodexCase(t, "archive", "thread/list#external thread/turns/list#external")
	t.Setenv("CODEX_HOME", f.root)
	root := filepath.Join(f.root, "sessions")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"type":"event_msg","payload":{"turn_id":"current","type":"task_started"}}` + "\n")
	if err := os.WriteFile(filepath.Join(root, "rollout-thread.jsonl"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, false); !errors.Is(err, native.ErrBusy) {
		t.Errorf("expected active external turn to block archive: %v", err)
	}
	f.calls(t)
}

func TestAgentObserveNativeTurnWins(t *testing.T) {
	t.Parallel()
	f := newCodexCase(t, "history", "thread/list#active thread/read#active thread/turns/list#saved")
	obs, err := f.target.Adapter.(native.Observable).Observe(t.Context(), f.target, f.task)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.Close()
	win, err := obs.Read(t.Context())
	if err != nil || win.State != "idle" || len(win.ActiveMessageIDs) > 0 {
		t.Fatal("completed turn overridden", win.State, err)
	}
}

func TestAgentObserveNativeFile(t *testing.T) {
	t.Parallel()
	f := newPiCase(t, "history", "")
	observer, err := f.target.Adapter.(native.Observable).Observe(t.Context(), f.target, f.task)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	saved := strings.Join(f.lines["session"][:2], "\n") + "\n"
	f.replace(t, saved+f.lines["session"][1][:5])
	page, err := observer.Read(t.Context())
	if err != nil || len(page.Messages) != 1 || page.State != "running" {
		t.Fatal("partial record", page, err)
	}
	if err := os.Rename(f.path, f.path+".old"); err != nil {
		t.Fatal(err)
	}
	f.replace(t, saved)
	if _, err := observer.Read(t.Context()); !errors.Is(err, native.ErrTargetChanged) {
		t.Fatal("read replaced file", err)
	}
}

func TestAgentObserveNativeCompatibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code int
		want error
	}{{400, ierr.ErrBadRequest}, {422, ierr.ErrBadRequest}, {404, errors.ErrUnsupported}, {405, errors.ErrUnsupported}, {403, ierr.ErrNoPermission}, {401, ierr.ErrUnauthorized}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.code) }))
		_, err := transportClient(t, server.URL).Watch(t.Context(), wire.WatchInput{})
		server.Close()
		if tc.code != 404 && tc.code != 405 && errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%d misclassified as unsupported", tc.code)
		}
		if !errors.Is(err, tc.want) {
			t.Fatalf("status %d: %v", tc.code, err)
		}
	}
}
