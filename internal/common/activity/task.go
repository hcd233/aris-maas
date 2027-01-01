// Package activity 观测明确埋点的业务工作，只有执行该工作的协程才写入 trace 标记。
package activity

import (
	"context"
	"regexp"
	"runtime/trace"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/hcd233/aris-maas/internal/common/constant"
)

var (
	origin       = time.Now()
	nextID       atomic.Uint64
	routePattern = regexp.MustCompile(`^[A-Z]{3,8} /[A-Za-z0-9/_.:*{}~-]*$`)
)

type span struct {
	id, parent, op string
	route          atomic.Pointer[string]
	lastPulse      atomic.Int64
	hasBegun       atomic.Bool
	hasEnded       atomic.Bool
}

// Enabled 用于在无观众且未追踪时跳过路由映射和上下文分配。
func Enabled() bool { return current.Load() != nil || trace.IsEnabled() }

// ValidOp 也是回放解析器的白名单，不能把动态路径或外部输入传给观众。
func ValidOp(op string) bool {
	switch op {
	case constant.ActivityOpResponses, constant.ActivityOpChatCompletions, constant.ActivityOpMessages,
		constant.ActivityOpDecisions, constant.ActivityOpInteractions, constant.ActivityOpCountTokens,
		constant.ActivityOpPlayground, constant.ActivityOpWebAPI, constant.ActivityOpCLIAPI,
		constant.ActivityOpAPI, constant.ActivityOpSSE, constant.ActivityOpMessageStore,
		constant.ActivityOpAudit, constant.ActivityOpDemoAudit, constant.ActivityOpCron:
		return true
	}
	return false
}

// ValidRoute 只接受方法与静态路由模板，拒绝查询串、转义符、空白和控制字符。
func ValidRoute(route string) bool {
	return len(route) <= constant.ActivityMaxRouteLen && routePattern.MatchString(route)
}

func validPhase(phase string) bool {
	switch phase {
	case constant.ActivityPhaseProcessing, constant.ActivityPhaseAttempt, constant.ActivityPhaseWaitingHeaders,
		constant.ActivityPhaseHeadersReceived, constant.ActivityPhaseRetrying, constant.ActivityPhaseFallback,
		constant.ActivityPhaseQueued, constant.ActivityPhaseWaitingFirstChunk, constant.ActivityPhaseStreaming:
		return true
	}
	return false
}

func lookup(ctx context.Context) *span {
	t, _ := ctx.Value(constant.CtxKeyActivity).(*span)
	return t
}

// Bind 仅复制任务身份，保留目标上下文的取消信号和业务值。
func Bind(ctx, from context.Context) context.Context {
	if t := lookup(from); t != nil {
		return context.WithValue(ctx, constant.CtxKeyActivity, t)
	}
	return ctx
}

// Start 在当前执行者上开始工作。
func Start(ctx context.Context, op, phase string) context.Context {
	if !Enabled() && lookup(ctx) == nil {
		return ctx
	}
	if !ValidOp(op) || !validPhase(phase) || !Enabled() {
		// 未观测的子任务不能误结束父任务。
		return context.WithValue(ctx, constant.CtxKeyActivity, (*span)(nil))
	}
	t := &span{id: "T" + strconv.FormatUint(nextID.Add(1), constant.DecimalBase), op: op}
	if parent := lookup(ctx); parent != nil {
		t.parent = parent.id
	}
	if phase != constant.ActivityPhaseQueued {
		t.begin(ctx)
	}
	publish(Event{Type: constant.ActivityEventStart, TaskID: t.id, ParentTaskID: t.parent, Op: op, Phase: phase})
	return context.WithValue(ctx, constant.CtxKeyActivity, t)
}

// Enqueue 只记录提交，执行者尚未知。
func Enqueue(ctx context.Context, op string) context.Context {
	return Start(ctx, op, constant.ActivityPhaseQueued)
}

func (t *span) begin(ctx context.Context) bool {
	if !t.hasBegun.CompareAndSwap(false, true) {
		return false
	}
	if trace.IsEnabled() {
		trace.Log(ctx, constant.RuntimeTraceActivity, t.id+"|"+t.parent+"|"+t.op)
	}
	return true
}

// Begin 在真正接手工作的一方调用，包括池内复用的执行者。
func Begin(ctx context.Context) {
	t := lookup(ctx)
	if t == nil || t.hasEnded.Load() || !t.begin(ctx) {
		return
	}
	phase := constant.ActivityPhaseProcessing
	if t.op == constant.ActivityOpSSE {
		phase = constant.ActivityPhaseWaitingFirstChunk
	}
	Phase(ctx, phase)
}

// Phase 记录一个有业务含义的阶段边界。
func Phase(ctx context.Context, phase string) {
	if current.Load() == nil || !validPhase(phase) {
		return
	}
	if t := lookup(ctx); t != nil && !t.hasEnded.Load() {
		publish(Event{Type: constant.ActivityEventPhase, TaskID: t.id, Phase: phase})
	}
}

// Attempt 标出第几次候选端点尝试。
func Attempt(ctx context.Context, n int) {
	if current.Load() == nil || n <= 0 {
		return
	}
	if t := lookup(ctx); t != nil && !t.hasEnded.Load() {
		publish(Event{Type: constant.ActivityEventPhase, TaskID: t.id, Phase: constant.ActivityPhaseAttempt, Attempt: n})
	}
}

// Route 记录当前任务命中的路由模板标签，不开启新阶段。
func Route(ctx context.Context, route string) {
	t := lookup(ctx)
	if t == nil || t.hasEnded.Load() || !ValidRoute(route) {
		return
	}
	prev := t.route.Load()
	if prev != nil && *prev == route {
		return
	}
	t.route.Store(new(route))
	if t.hasBegun.Load() && trace.IsEnabled() {
		trace.Log(ctx, constant.RuntimeTraceRoute, t.id+"|"+route)
	}
	publish(Event{Type: constant.ActivityEventRoute, TaskID: t.id, Route: route})
}

// Pulse 每个任务每个时间桶最多投递一次，不保留流正文。
func Pulse(ctx context.Context) {
	if current.Load() == nil {
		return
	}
	t := lookup(ctx)
	if t == nil || t.hasEnded.Load() {
		return
	}
	bucket := int64(time.Since(origin)/constant.ActivityBatchInterval) + 1
	if t.lastPulse.Swap(bucket) != bucket {
		publish(Event{Type: constant.ActivityEventPulse, TaskID: t.id})
	}
}

// End 只接受第一个终态。队列拒绝时没有执行者，不能写入提交者的 trace。
func End(ctx context.Context, outcome string) {
	t := lookup(ctx)
	if t == nil || !t.hasEnded.CompareAndSwap(false, true) {
		return
	}
	if t.hasBegun.Load() && trace.IsEnabled() {
		trace.Log(ctx, constant.RuntimeTraceEnd, t.id)
	}
	switch outcome {
	case constant.ActivityOutcomeOK, constant.ActivityOutcomeError, constant.ActivityOutcomeCanceled,
		constant.ActivityOutcomeRejected, constant.ActivityOutcomeHandedOff:
	default:
		outcome = constant.ActivityOutcomeError
	}
	publish(Event{Type: constant.ActivityEventEnd, TaskID: t.id, Outcome: outcome})
}
