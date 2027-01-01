package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hcd233/aris-maas/internal/client/agent"
)

func TestWatchColdParent(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, ".pi", "agent", "sessions")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan string, 10)
	done := make(chan error, 1)
	go func() {
		done <- agent.WatchSessions(ctx, root, func(path string) {
			select {
			case events <- path:
			case <-ctx.Done():
			}
		})
	}()
	for phase := range 2 {
		select {
		case <-events:
		case err := <-done:
			t.Fatal("parent not ready", err)
		case <-time.After(3 * time.Second):
			t.Fatal("missing first session")
		}
		if phase == 0 {
			if err := os.MkdirAll(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "one.jsonl"), []byte("item"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWatchSessions(t *testing.T) {
	t.Parallel()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "sessions")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan string, 64)
	done := make(chan error, 1)
	go func() {
		done <- agent.WatchSessions(ctx, root, func(path string) {
			select {
			case events <- path:
			case <-ctx.Done():
			}
		})
	}()
	wait := func(want string) {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case path := <-events:
				// 根被替换时，整个目录的重挂通知也要能读到最后一次追加。
				if want != "" && path == "" {
					if b, err := os.ReadFile(want); err == nil && string(b) == "b" {
						return
					}
				}
				if path == want {
					return
				}
				if filepath.Base(path) == "secret.jsonl" {
					t.Fatal("followed symlink")
				}
			case err := <-done:
				t.Fatal(err)
			case <-timeout:
				t.Fatal("no watcher event", want)
			}
		}
	}
	wait("")
	for n := range 2 {
		if n > 0 {
			if err := os.Rename(root, root+".old"); err != nil {
				t.Fatal(err)
			}
		}
		nested := filepath.Join(root, "a", "b")
		if err := os.MkdirAll(nested, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(nested, "active.jsonl")
		if err := os.WriteFile(path, []byte("a"), 0o600); err != nil {
			t.Fatal(err)
		}
		wait("")
		if err := os.Symlink(parent, filepath.Join(nested, "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(parent, "secret.jsonl"), []byte("hidden"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("b"), 0o600); err != nil {
			t.Fatal(err)
		}
		wait(path)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher leaked")
	}
}
