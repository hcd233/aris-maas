package metrics_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/trace"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"

	"github.com/hcd233/aris-maas/internal/application/metrics/query"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

func TestCaptureRuntimeTrace_InvalidRequest(t *testing.T) {
	t.Parallel()
	capture := query.NewRuntimeMetricsHandler(nil).CaptureRuntimeTrace
	for _, ms := range []int{-1, 0, 999, 5001} {
		if _, err := capture(t.Context(), ms, "a"); !errors.Is(err, ierr.ErrBadRequest) {
			t.Errorf("durationMs %d: %v", ms, err)
		}
	}
	if _, err := capture(t.Context(), 1000, ""); !errors.Is(err, ierr.ErrBadRequest) {
		t.Errorf("empty request id: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := capture(ctx, 1000, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled request: %v", err)
	}
}

// runtime/trace、去重和冷却均属进程级，子进程使 -count 和并行用例互不干扰。
func TestCaptureRuntimeTrace(t *testing.T) {
	t.Parallel()
	capture := query.NewRuntimeMetricsHandler(nil).CaptureRuntimeTrace
	switch os.Getenv("ARIS_TRACE_TEST_CASE") {
	case "replay":
		testTraceReplay(t)
	case "cancel":
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			waitForTrace(ctx)
			cancel()
		}()
		if _, err := capture(ctx, 5000, "a"); !errors.Is(err, context.Canceled) || trace.IsEnabled() {
			t.Fatalf("cancel did not stop capture: %v", err)
		}
	case "segments":
		go func() {
			ctx := t.Context()
			waitForTrace(ctx)
			// 让单条 G 连续切换标注，确保每次覆盖至少一个完整微秒。
			for range 10000 {
				trace.Log(ctx, "aris.activity", "T1||responses")
				for start := time.Now(); time.Since(start) < 2*time.Microsecond; {
					runtime.Gosched()
				}
				trace.Log(ctx, "aris.end", "T1")
			}
		}()
		rsp, err := capture(t.Context(), 1000, "a")
		if err != nil {
			t.Fatal(err)
		}
		data, err := sonic.Marshal(rsp)
		if err != nil {
			t.Fatal(err)
		}
		if !rsp.Truncated || len(rsp.Segments) != 8192 || len(data) > 2<<20 {
			t.Fatalf("invalid clipped replay: %d segments, %d bytes", len(rsp.Segments), len(data))
		}
		for _, s := range rsp.Segments {
			if s.TaskID != "T1" {
				t.Fatal("unmarked segment took precedence over task")
			}
		}
	case "overflow":
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			waitForTrace(ctx)
			payload := strings.Repeat("x", 1024)
			for i := range 10000 {
				if !trace.IsEnabled() {
					return
				}
				trace.Log(ctx, "private", payload+strconv.Itoa(i))
			}
		}()
		rsp, err := capture(ctx, 1000, "a")
		if err != nil {
			t.Fatal(err)
		}
		if !rsp.Truncated || trace.IsEnabled() {
			t.Fatalf("over budget capture not stopped or marked truncated")
		}
	default:
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, scenario := range []string{"replay", "cancel", "overflow", "segments"} {
			// #nosec G204 -- 路径由 os.Executable 提供，固定只启动当前测试二进制及同名用例。
			cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestCaptureRuntimeTrace$")
			cmd.Env = append(os.Environ(), "ARIS_TRACE_TEST_CASE="+scenario)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s failed: %v\n%s", scenario, err, output)
			}
		}
	}
}

func waitForTrace(ctx context.Context) {
	for !trace.IsEnabled() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Millisecond):
		}
	}
}

func testTraceReplay(t *testing.T) {
	t.Helper()
	capture := query.NewRuntimeMetricsHandler(nil).CaptureRuntimeTrace
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := trace.Start(io.Discard); err != nil {
		t.Fatal(err)
	}
	_, err := capture(ctx, 1000, "a")
	if !errors.Is(err, ierr.ErrResourceLocked) || !trace.IsEnabled() {
		t.Fatalf("external tracer interrupted: %v", err)
	}
	trace.Stop()
	started := make(chan error, 1)
	go func() {
		waitForTrace(ctx)
		_, err := capture(ctx, 1000, "b")
		started <- err
		parent := activity.Start(ctx, "responses", "processing")
		activity.Route(parent, "POST /api/openai/v1/responses")
		tasks := []context.Context{
			activity.Enqueue(parent, "message_store"),
			activity.Enqueue(parent, "message_store"),
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for _, task := range tasks {
				activity.Begin(task)
				<-time.After(time.Millisecond)
				activity.End(task, "ok")
				<-time.After(time.Millisecond)
			}
		}()
		<-done
		activity.End(parent, "ok")
		trace.Log(ctx, constant.RuntimeTraceRoute, "T2|GET /leak?token=private-data")
		trace.Log(ctx, constant.RuntimeTraceRoute, "bad-id|POST /x")
		trace.Log(ctx, "url", "private-data")
		for _, msg := range []string{
			"T4||private-data",
			"T5|private-data|responses",
			"T6||responses|private-data",
			"private-data||responses",
		} {
			trace.Log(ctx, "aris.activity", msg)
			<-time.After(time.Millisecond)
		}
	}()
	rsp, err := capture(ctx, 1000, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := <-started; !errors.Is(err, ierr.ErrResourceLocked) {
		t.Errorf("concurrent capture: %v", err)
	}
	if rsp.CaptureID == "" || rsp.DurationUs <= 0 || rsp.Truncated || trace.IsEnabled() {
		t.Fatalf("invalid trace metadata")
	}
	raw, err := sonic.Marshal(rsp)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("private-data")) || len(raw) > 2<<20 {
		t.Fatal("sensitive or oversized response")
	}
	checkTraceSegments(t, rsp)
	if _, err := capture(ctx, 1000, "a"); !errors.Is(err, ierr.ErrDataExists) {
		t.Errorf("duplicate: %v", err)
	}
	if _, err := capture(ctx, 1000, "b"); !errors.Is(err, ierr.ErrTooManyRequests) {
		t.Errorf("cooldown: %v", err)
	}
}

func checkTraceSegments(t *testing.T, rsp *dto.RuntimeTraceCaptureRsp) {
	t.Helper()
	want := map[string]string{
		"":   "|",
		"T1": "|responses",
		"T2": "T1|message_store",
		"T3": "T1|message_store",
	}
	sawRoute := false
	waits := map[string][]string{}
	taskG := map[string]string{}
	var prevID, prevEnd int64
	for _, s := range rsp.Segments {
		goID, err := strconv.ParseInt(s.GoID, 10, 64)
		if err != nil || goID <= 0 || goID < prevID || (goID == prevID && s.StartUs < prevEnd) {
			t.Fatalf("unordered or overlapping segment: %+v", s)
		}
		if s.StartUs < 0 || s.StartUs >= s.EndUs || s.EndUs > rsp.DurationUs {
			t.Fatalf("invalid segment: %+v", s)
		}
		prevID, prevEnd = goID, s.EndUs
		if s.ParentTaskID+"|"+s.Op != want[s.TaskID] {
			t.Fatalf("unexpected annotation: %+v", s)
		}
		if s.Route != "" && (s.TaskID != "T1" || s.Route != "POST /api/openai/v1/responses") {
			t.Fatalf("unexpected route annotation: %+v", s)
		}
		if s.Route != "" {
			sawRoute = true
		}
		if s.State == "waiting" && s.Reason == "channel" {
			taskG[s.TaskID] = s.GoID
			waits[s.GoID] = append(waits[s.GoID], s.TaskID)
		}
	}
	if !sawRoute {
		t.Fatal("missing route annotation on T1 segments")
	}
	if taskG["T1"] == "" || taskG["T2"] == "" || taskG["T1"] == taskG["T2"] || taskG["T2"] != taskG["T3"] {
		t.Errorf("missing or mismatched waits: %v", taskG)
	}
	if got := slices.Compact(waits[taskG["T2"]]); !slices.Equal(got, []string{"T2", "", "T3", ""}) {
		t.Errorf("worker did not release task: %q", got)
	}
}
