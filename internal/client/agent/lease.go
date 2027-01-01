package agent

import (
	"context"
	"time"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// lease 与活动表由 Runner 同一把锁保护。计时器独立于轮询和上行确认。
type lease struct {
	session      string
	deadline     time.Time
	idleDeadline time.Time
	stop         context.CancelCauseFunc
	timer        *time.Timer
	released     chan struct{}
	prior        <-chan struct{}
}

func leaseDeadline(sent time.Time, leases []wire.Lease, id string) time.Time {
	var deadline time.Time
	for _, v := range leases {
		if v.TaskID != id {
			continue
		}
		maxLease := (constant.AgentOfflineSeconds * time.Second).Milliseconds()
		if !deadline.IsZero() || v.RemainingMs <= constant.AgentExpiredLease || v.RemainingMs > maxLease {
			return time.Time{}
		}
		deadline = sent.Add(time.Duration(v.RemainingMs)*time.Millisecond - constant.AgentLeaseMargin)
	}
	return deadline
}

func (r *Runner) newLease(stop context.CancelCauseFunc, deadline time.Time) *lease {
	l := &lease{stop: stop, deadline: deadline, released: make(chan struct{})}
	if r.draining {
		l.idleDeadline = time.Now().Add(constant.AgentDrainIdleTimeout)
	}
	l.timer = time.AfterFunc(time.Until(l.expiresAt()), func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		// Reset 可能与上一轮已经排队的回调重叠。
		if time.Until(l.expiresAt()) <= constant.AgentExpiredLease {
			l.expire()
		}
	})
	return l
}

// 本机撤权立即取消原生执行和未确认事件，不等待服务端续租。release 总会取消 ctx。
func (l *lease) watchGrant(ctx context.Context, revoked <-chan struct{}) {
	select {
	case <-ctx.Done():
	case <-revoked:
		l.stop(native.ErrTargetChanged)
	}
}

// 排空时服务端续租和本机任务进展分别计时，任一截止都必须停止任务。
func (l *lease) expiresAt() time.Time {
	if !l.idleDeadline.IsZero() && l.idleDeadline.Before(l.deadline) {
		return l.idleDeadline
	}
	return l.deadline
}

func (l *lease) progress() {
	now := time.Now()
	if !now.Before(l.expiresAt()) {
		l.expire()
		return
	}
	l.idleDeadline = now.Add(constant.AgentDrainIdleTimeout)
	l.timer.Reset(time.Until(l.expiresAt()))
}

func (l *lease) renew(deadline time.Time) {
	now := time.Now()
	if !now.Before(l.expiresAt()) || !now.Before(deadline) {
		l.expire()
		return
	}
	l.deadline = deadline
	l.timer.Reset(time.Until(l.expiresAt()))
}

func (l *lease) expire() {
	l.deadline = time.Time{}
	l.timer.Stop()
	l.stop(context.DeadlineExceeded)
}

func (l *lease) ready(ctx context.Context) error {
	if l.prior != nil {
		select {
		case <-l.prior:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}
