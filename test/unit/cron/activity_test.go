package cron_test

import (
	"context"
	"testing"
	"time"

	"github.com/hcd233/aris-mass/internal/common/activity"
	"github.com/hcd233/aris-mass/internal/common/model"
	"github.com/hcd233/aris-mass/internal/cron"
)

type observedLocker struct {
	mockLocker
	released chan struct{}
}

func (l *observedLocker) Unlock(context.Context, string, string) error {
	close(l.released)
	return nil
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestCronActivityEndsOnPanic(t *testing.T) {
	sub := activity.Subscribe()
	if sub == nil {
		t.Fatal("activity subscription unavailable")
	}
	defer sub.Close()
	locker := &observedLocker{released: make(chan struct{})}
	started := cron.TriggerWithLock(
		"test-cron",
		locker,
		"test:cron",
		cron.LockOptions{},
		func(context.Context) (*model.CronCallAuditMetadata, error) { panic("fixture") },
	)
	if !started {
		t.Fatal("manual cron did not start")
	}
	select {
	case <-locker.released:
	case <-time.After(5 * time.Second):
		t.Fatal("cron did not release lock")
	}
	events := sub.Next().Events
	if len(events) != 2 || events[0].Op != "cron" || events[1].Outcome != "error" || events[1].TaskID != events[0].TaskID {
		t.Fatalf("unexpected cron activity: %+v", events)
	}
}
