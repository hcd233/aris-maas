package activity_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/util"
)

func subscribe(t *testing.T) *activity.Subscription {
	t.Helper()
	s := activity.Subscribe()
	if s == nil {
		t.Fatal("unexpected subscriber limit")
	}
	return s
}

// 订阅生命周期是进程级的，按顺序验证每个场景结束后可重新订阅。
func TestSubscriptions(t *testing.T) {
	t.Parallel()
	checkHandoffSnapshotAndPulse(t)
	checkOverflowAndReconnection(t)
	checkConcurrentSubscribers(t)
	checkOnlySafeLabels(t)
}

func checkHandoffSnapshotAndPulse(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	if activity.Enabled() || activity.Start(ctx, "responses", "processing") != ctx {
		t.Fatal("observer should be off")
	}
	s := subscribe(t)
	defer s.Close()
	first := s.Snapshot()
	if first.Type != "snapshot" || first.BootID == "" || first.Tasks == nil || first.Seq != 0 {
		t.Fatalf("invalid snapshot: %+v", first)
	}
	parent := activity.Start(ctx, "responses", "processing")
	activity.Attempt(parent, 2)
	child := activity.Enqueue(util.CopyContextValues(parent), "sse")
	activity.End(parent, "handed_off")
	other := subscribe(t)
	defer other.Close()
	snap := other.Snapshot()
	if len(snap.Tasks) != 1 || snap.Tasks[0].Phase != "queued" || snap.Tasks[0].ParentTaskID == "" {
		t.Fatalf("bad snapshot: %+v", snap)
	}
	activity.Begin(child)
	activity.Phase(child, "streaming")
	for range 20 {
		activity.Pulse(child)
	}
	job := activity.Enqueue(activity.Bind(ctx, child), "audit")
	activity.End(child, "ok")
	activity.Begin(job)
	activity.End(job, "error")
	activity.End(job, "ok")
	activity.Phase(job, "processing")
	batch := s.Next()
	if batch.Seq != 1 || len(batch.Events) < 11 || batch.Events[1].Attempt != 2 || batch.Events[2].ParentTaskID != batch.Events[0].TaskID {
		t.Fatalf("incomplete chain: %+v", batch)
	}
	delta := other.Next()
	if delta.Events[0].Phase != "waiting_first_chunk" || delta.Events[len(delta.Events)-1].Outcome != "error" || len(delta.Events) != len(batch.Events)-4 {
		t.Fatalf("snapshot cursor: %+v", delta)
	}
	var pulses int
	for _, ev := range delta.Events {
		if ev.Type == "pulse" {
			pulses++
		}
		if ev.Op == "audit" && ev.ParentTaskID != snap.Tasks[0].TaskID {
			t.Fatal("lost stream parent")
		}
	}
	if pulses < 1 || pulses > 2 {
		t.Fatalf("pulse coalescing: %d", pulses)
	}
	final := subscribe(t)
	defer final.Close()
	if len(final.Snapshot().Tasks) != 0 {
		t.Fatal("closed tasks remain")
	}
}

func checkOverflowAndReconnection(t *testing.T) {
	t.Helper()
	s := subscribe(t)
	first := s.Snapshot()
	for range 5000 {
		activity.End(activity.Start(t.Context(), "api", "processing"), "ok")
	}
	if s.Next().Dropped <= first.Dropped {
		t.Fatal("overflow invisible")
	}
	s.Close()
	s.Close()
	if activity.Enabled() {
		t.Fatal("observer left running")
	}
	next := subscribe(t)
	defer next.Close()
	if len(next.Snapshot().Tasks) != 0 || len(next.Next().Events) != 0 {
		t.Fatal("leaked history")
	}
}

func checkConcurrentSubscribers(t *testing.T) {
	t.Helper()
	fast, slow := subscribe(t), subscribe(t)
	defer fast.Close()
	defer slow.Close()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				activity.End(activity.Start(t.Context(), "web_api", "processing"), "ok")
			}
		})
	}
	wg.Wait()
	if got := fast.Next(); got.Dropped > 0 || len(got.Events) != 1600 {
		t.Fatalf("unexpected data loss: %d", got.Dropped)
	}
	for range 400 {
		activity.End(activity.Start(t.Context(), "api", "processing"), "ok")
	}
	if fast.Next().Dropped != 0 || slow.Next().Dropped == 0 {
		t.Fatal("slow reader must not affect fast reader")
	}
}

func checkOnlySafeLabels(t *testing.T) {
	t.Helper()
	s := subscribe(t)
	defer s.Close()
	ctx := activity.Start(t.Context(), "/secret?token=unsafe", "processing")
	activity.End(ctx, "ok")
	ctx = activity.Start(t.Context(), "api", "processing")
	activity.Phase(ctx, "private text")
	activity.End(ctx, "private error")
	b, err := sonic.Marshal(s.Next())
	if err != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "secret") {
		t.Fatalf("unsafe output: %s", b)
	}
}

func TestValidRoute(t *testing.T) {
	t.Parallel()
	for _, route := range []string{
		"GET /api/web/v1/session/list",
		"POST /api/cli/v1/agent/poll",
		"GET /api/web/v1/session/:id",
		"POST /api/google/v1beta/models/:model:generateContent",
		"GET /api/web/v1/files/*",
	} {
		if !activity.ValidRoute(route) {
			t.Errorf("expected valid route: %q", route)
		}
	}
	for _, route := range []string{
		"",
		"get /api/web/v1/session",
		"GET /api/web/v1/session?token=secret",
		"GET /api/web/v1/session#a",
		"GET /api/web/v1/%2e%2e",
		"GET /api/web/v1/has space",
		"GET  /double-space",
		"GET api/no-slash",
		"GET /line\nbreak",
		"POST " + strings.Repeat("x", 160),
		"GE /x",
	} {
		if activity.ValidRoute(route) {
			t.Errorf("expected invalid route: %q", route)
		}
	}
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他用例隔离。
func TestActivityRouteEventsAndSnapshot(t *testing.T) {
	s := subscribe(t)
	defer s.Close()
	ctx := activity.Start(t.Context(), "web_api", "processing")
	activity.Route(ctx, "GET /api/web/v1/session/list")
	activity.Route(ctx, "GET /api/web/v1/session/list")
	activity.Route(ctx, "GET /unsafe?token=secret")
	activity.Phase(ctx, "waiting_headers")

	other := subscribe(t)
	defer other.Close()
	snap := other.Snapshot()
	if len(snap.Tasks) != 1 || snap.Tasks[0].Route != "GET /api/web/v1/session/list" || snap.Tasks[0].Phase != "waiting_headers" {
		t.Fatalf("snapshot lost route: %+v", snap.Tasks)
	}

	batch := s.Next()
	var routeEvents int
	for _, ev := range batch.Events {
		if ev.Type == "route" {
			routeEvents++
			if ev.Route != "GET /api/web/v1/session/list" || ev.Phase != "" {
				t.Fatalf("bad route event: %+v", ev)
			}
		}
	}
	if routeEvents != 1 {
		t.Fatalf("expected one deduplicated route event, got %d: %+v", routeEvents, batch.Events)
	}

	activity.End(ctx, "ok")
	activity.Route(ctx, "GET /api/web/v1/after-end")
	activity.Route(t.Context(), "GET /api/web/v1/no-span")
	for _, ev := range s.Next().Events {
		if ev.Type == "route" {
			t.Fatalf("route emitted after end or on bare context: %+v", ev)
		}
	}
}
