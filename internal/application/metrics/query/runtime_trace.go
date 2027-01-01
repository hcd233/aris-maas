package query

import (
	"bytes"
	"context"
	"maps"
	"runtime/trace"
	"sync"
	"time"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

type captureGuard struct {
	sync.Mutex
	requests map[string]time.Time
	next     time.Time
	active   bool
}

var captures = captureGuard{requests: map[string]time.Time{}}

type traceBuffer struct {
	raw       []byte
	full      chan struct{}
	truncated bool
}

// Write 由运行时串行调用。超限时通知录制方停止，回调内调用 trace.Stop 会自锁。
func (b *traceBuffer) Write(p []byte) (int, error) {
	if b.truncated {
		return len(p), nil
	}
	if len(p) > constant.RuntimeTraceMaxBytes-len(b.raw) {
		b.truncated = true
		close(b.full)
		return len(p), nil
	}
	b.raw = append(b.raw, p...)
	return len(p), nil
}

func (b *traceBuffer) start(requestID string) error {
	captures.Lock()
	defer captures.Unlock()
	now := time.Now()
	maps.DeleteFunc(captures.requests, func(_ string, until time.Time) bool { return !now.Before(until) })
	if _, ok := captures.requests[requestID]; ok {
		return ierr.New(ierr.ErrDataExists, "duplicate trace request")
	}
	if captures.active || trace.IsEnabled() {
		return ierr.New(ierr.ErrResourceLocked, "trace already active")
	}
	if now.Before(captures.next) {
		return ierr.New(ierr.ErrTooManyRequests, "trace cooldown")
	}
	b.raw = make([]byte, 0, constant.RuntimeTraceMaxBytes)
	b.full = make(chan struct{})
	if err := trace.Start(b); err != nil {
		return ierr.Wrap(ierr.ErrResourceLocked, err, "start trace")
	}
	captures.active = true
	captures.requests[requestID] = now.Add(constant.RuntimeTraceRequestTTL)
	return nil
}

// CaptureRuntimeTrace 录制并解析本进程的调度事件。requestID 由管理员标识和本次点击的 UUID 构成。
func (h *runtimeMetricsHandler) CaptureRuntimeTrace(
	ctx context.Context,
	durationMs int,
	requestID string,
) (*dto.RuntimeTraceCaptureRsp, error) {
	invalidDuration := durationMs < constant.RuntimeTraceMinDurationMs || durationMs > constant.RuntimeTraceMaxDurationMs
	if invalidDuration || requestID == "" {
		return nil, ierr.New(ierr.ErrBadRequest, "invalid trace request")
	}
	if err := ctx.Err(); err != nil {
		return nil, ierr.Wrap(ierr.ErrInternal, err, "trace canceled")
	}
	var b traceBuffer
	if err := b.start(requestID); err != nil {
		return nil, err
	}
	defer func() {
		captures.Lock()
		captures.next = time.Now().Add(constant.RuntimeTraceCooldown)
		captures.active = false
		captures.Unlock()
	}()
	select {
	case <-ctx.Done():
	case <-time.After(time.Duration(durationMs) * time.Millisecond):
	case <-b.full:
	}
	trace.Stop()
	if err := ctx.Err(); err != nil {
		return nil, ierr.Wrap(ierr.ErrInternal, err, "trace canceled")
	}
	return parseRuntimeTrace(ctx, bytes.NewReader(b.raw), b.truncated)
}
