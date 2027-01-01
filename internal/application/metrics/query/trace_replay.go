package query

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/exp/trace"

	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
)

type traceReplay struct {
	rsp      *dto.RuntimeTraceCaptureRsp
	open     map[trace.GoID]dto.RuntimeTraceSegment
	unmarked []dto.RuntimeTraceSegment
}

func parseRuntimeTrace(ctx context.Context, src io.Reader, truncated bool) (*dto.RuntimeTraceCaptureRsp, error) {
	r, err := trace.NewReader(src)
	if err != nil {
		return nil, ierr.New(ierr.ErrInternal, "invalid trace header")
	}
	rsp := &dto.RuntimeTraceCaptureRsp{
		CaptureID: uuid.NewString(),
		Truncated: truncated,
		Segments:  []dto.RuntimeTraceSegment{},
	}
	replay := traceReplay{
		rsp:      rsp,
		open:     map[trace.GoID]dto.RuntimeTraceSegment{},
		unmarked: []dto.RuntimeTraceSegment{},
	}
	var origin trace.Time
	for {
		if err := ctx.Err(); err != nil {
			return nil, ierr.Wrap(ierr.ErrInternal, err, "trace canceled")
		}
		event, err := r.ReadEvent()
		if err != nil {
			// 原始字节触顶时尾代可能不完整，仅保留解析器已确认的前缀。
			if truncated || errors.Is(err, io.EOF) {
				break
			}
			return nil, ierr.New(ierr.ErrInternal, "invalid trace event")
		}
		origin = cmp.Or(origin, event.Time())
		rsp.DurationUs = event.Time().Sub(origin).Microseconds()
		switch event.Kind() {
		case trace.EventStateTransition:
			replay.transition(event.StateTransition())
		case trace.EventLog:
			replay.annotate(event.Goroutine(), event.Log())
		}
	}
	for _, s := range replay.open {
		replay.emit(s)
	}
	rsp.Segments = append(rsp.Segments, replay.unmarked...)
	slices.SortFunc(rsp.Segments, func(a, b dto.RuntimeTraceSegment) int {
		return cmp.Or(
			cmp.Compare(len(a.GoID), len(b.GoID)),
			strings.Compare(a.GoID, b.GoID),
			cmp.Compare(a.StartUs, b.StartUs),
		)
	})
	return rsp, nil
}

// 优先保留带业务标注的区间，避免高频的后台调度耗尽回放预算。
func (p *traceReplay) emit(s dto.RuntimeTraceSegment) {
	s.EndUs = p.rsp.DurationUs
	if s.GoID == "" || s.StartUs >= s.EndUs {
		return
	}
	if len(p.rsp.Segments)+len(p.unmarked) >= constant.RuntimeTraceMaxSegments {
		p.rsp.Truncated = true
		if s.TaskID == "" || len(p.unmarked) == 0 {
			return
		}
		p.unmarked = p.unmarked[:len(p.unmarked)-1]
	}
	if s.TaskID == "" {
		p.unmarked = append(p.unmarked, s)
		return
	}
	p.rsp.Segments = append(p.rsp.Segments, s)
}

func (p *traceReplay) transition(t trace.StateTransition) {
	if t.Resource.Kind != trace.ResourceGoroutine {
		return
	}
	// 唤醒其他 G 时，事件执行者和状态变化的目标并不相同。
	id := t.Resource.Goroutine()
	s := p.open[id]
	_, next := t.Goroutine()
	if next == trace.GoNotExist {
		p.emit(s)
		delete(p.open, id)
		return
	}
	if s.GoID == "" {
		if len(p.open) >= constant.RuntimeTraceMaxSegments {
			p.rsp.Truncated = true
			return
		}
		s.GoID = strconv.FormatInt(int64(id), constant.DecimalBase)
		s.StartUs = p.rsp.DurationUs
	}
	state, reason := traceState(next, t.Reason)
	// 分代时会重复报告已有状态，无新原因时保留原来的等待类别。
	if s.State == state && (reason == "" || reason == s.Reason) {
		return
	}
	p.emit(s)
	s.State, s.Reason, s.StartUs = state, reason, p.rsp.DurationUs
	p.open[id] = s
}

func traceState(state trace.GoState, reason string) (stateName, waitingFor string) {
	switch state {
	case trace.GoRunning:
		return constant.RuntimeTraceRunning, ""
	case trace.GoRunnable:
		return constant.RuntimeTraceRunnable, ""
	case trace.GoSyscall:
		return constant.RuntimeTraceSyscall, ""
	case trace.GoWaiting:
		return constant.RuntimeTraceWaiting, waitReason(reason)
	default:
		return constant.RuntimeTraceUnknown, ""
	}
}

func waitReason(reason string) string {
	switch reason {
	case constant.RuntimeWaitNetwork, constant.RuntimeWaitSleep, constant.RuntimeWaitSelect:
		return reason
	case constant.RuntimeWaitSync, constant.RuntimeTraceCond:
		return constant.RuntimeWaitSync
	case constant.RuntimeTraceSend, constant.RuntimeTraceReceive:
		return constant.RuntimeWaitChannel
	case constant.RuntimeTraceGCMark, constant.RuntimeTraceGCSweep, constant.RuntimeTraceGCEnd, constant.RuntimeTraceGCWeak:
		return constant.RuntimeWaitGC
	default:
		return ""
	}
}

func (p *traceReplay) annotate(id trace.GoID, log trace.Log) {
	s, ok := p.open[id]
	if !ok {
		return
	}
	var task, parent, op string
	switch log.Category {
	case constant.RuntimeTraceRoute:
		taskID, route, ok := strings.Cut(log.Message, "|")
		if !ok || s.TaskID == "" || s.TaskID != taskID || !activity.ValidRoute(route) {
			return
		}
		s.Route = route
		p.open[id] = s
		return
	case constant.RuntimeTraceActivity:
		var rest string
		task, rest, _ = strings.Cut(log.Message, "|")
		parent, op, _ = strings.Cut(rest, "|")
		invalidParent := parent != "" && !validTaskID(parent)
		if invalidParent || !validTaskID(task) || !activity.ValidOp(op) {
			return
		}
	case constant.RuntimeTraceEnd:
		if s.TaskID == "" || s.TaskID != log.Message {
			return
		}
	default:
		return
	}
	p.emit(s)
	s.StartUs = p.rsp.DurationUs
	s.TaskID, s.ParentTaskID, s.Op, s.Route = task, parent, op, ""
	p.open[id] = s
}

func validTaskID(id string) bool {
	digits, ok := strings.CutPrefix(id, "T")
	if !ok || strings.HasPrefix(digits, "0") {
		return false
	}
	_, err := strconv.ParseUint(digits, constant.DecimalBase, constant.ParseIntBitSize)
	return err == nil
}
