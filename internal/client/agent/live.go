package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/client/api"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

type observation struct {
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
	wake   chan struct{}
	wire.WatchTarget
	reader   native.Observer
	previous string
}

func (o *observation) closeReader() {
	if o.reader != nil {
		o.reader.Close()
		o.reader = nil
	}
}

func (c *Catalog) syncWindow(o *observation, in wire.TaskInput) {
	c.mu.Lock()
	tool := c.tools[in.Harness]
	local, ok := tool.lookup(in)
	busy := tool.active[in.SessionID]
	valid := ok && tool.summary.Status == enum.AgentStatusReady && (busy.id == constant.EmptyString || busy.action == enum.AgentActionHistory)
	c.mu.Unlock()
	if !valid {
		o.closeReader()
		return
	}
	if o.reader == nil {
		adapter, supported := local.Adapter.(native.Observable)
		if !supported {
			return
		}
		reader, err := adapter.Observe(o.ctx, local, in)
		if err != nil {
			return
		}
		o.reader = reader
	}
	window, err := o.reader.Read(o.ctx)
	if err != nil {
		o.closeReader()
		return
	}
	body, err := sonic.Marshal(window)
	digest := sha256.Sum256(body)
	if err != nil || string(digest[:]) == o.previous {
		return
	}
	// 不截断新版历史中独占整页的长工具结果。旁观只发失效信号，由已有历史通道交付全文。
	if len(body) > constant.AgentMaxHistoryBytes {
		window = wire.LiveWindow{State: window.State, HistoryRequired: true, Messages: []wire.Message{}, ActiveMessageIDs: []string{}}
	}
	o.LastSeq++
	upload := wire.LiveInput{BootID: c.input.BootID, LiveUpdate: wire.LiveUpdate{
		Target: o.Target, WatchID: o.WatchID, Seq: o.LastSeq, LiveWindow: window,
	}}
	delay := constant.AgentWatchMerge
	for o.ctx.Err() == nil {
		_, err := c.input.Client.PublishLive(o.ctx, upload)
		if err == nil {
			o.previous = string(digest[:])
			return
		}
		if !api.IsAgentRetryable(err) || waitRetry(o.ctx, &delay) != nil {
			return
		}
	}
}

func (o *observation) stop() { o.timer.Stop(); o.cancel() }

// /watch 的失效或重连不触发重新派单。只在收到仍有读者的目标时启动只读进程。
func (c *Catalog) observe(ctx context.Context) error {
	var workers sync.WaitGroup
	running := map[string]*observation{}
	defer func() {
		for _, o := range running {
			o.stop()
		}
		workers.Wait()
	}()
	input := wire.WatchInput{BootID: c.input.BootID}
	delay := time.Second
	for {
		sent := time.Now()
		out, err := c.input.Client.Watch(ctx, input)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if errors.Is(err, errors.ErrUnsupported) {
				return nil
			}
			if errors.Is(err, ierr.ErrUnauthorized) || errors.Is(err, ierr.ErrNoPermission) {
				return err
			}
			if err := waitRetry(ctx, &delay); err != nil {
				return err
			}
			continue
		}
		delay = time.Second
		input.Version = out.Version
		running = c.reconcile(ctx, &workers, running, out, sent)
	}
}

func (c *Catalog) reconcile(ctx context.Context, workers *sync.WaitGroup, running map[string]*observation, out wire.WatchResult, sent time.Time) map[string]*observation {
	next := map[string]*observation{}
	for _, watch := range out.Targets {
		target := watch.Target
		// 版本表并非本机授权；未启用的宿主不能被远端拉起观察进程。
		if tool := c.tools[target.Harness]; tool == nil || tool.granted != nil {
			continue
		}
		// 长轮询在 Redis 读取前等待的时间不消耗新读者的租期。
		waited := min(max(out.WaitedMs, constant.AgentUnsetTimestamp), time.Since(sent).Milliseconds())
		remaining := time.Until(sent.Add(time.Duration(watch.RemainingMs+waited) * time.Millisecond))
		if target.MachineID != c.input.Registration.MachineID || remaining <= constant.AgentExpiredLease {
			continue
		}
		if prior := running[watch.WatchID]; prior != nil && prior.ctx.Err() == nil && prior.Target == target && prior.timer.Reset(remaining) {
			next[watch.WatchID] = prior
			select {
			case prior.wake <- struct{}{}:
			default:
			}
			continue
		}
		child, cancel := context.WithCancel(ctx)
		o := &observation{ctx: child, cancel: cancel, timer: time.AfterFunc(remaining, cancel), WatchTarget: watch, wake: make(chan struct{}, constant.AgentWakeBuffer)}
		next[o.WatchID] = o
		c.mu.Lock()
		c.tools[target.Harness].observers[target.SessionID] = o.wake
		c.mu.Unlock()
		workers.Go(func() { c.follow(o) })
	}
	for id, old := range running {
		if next[id] != old {
			old.stop()
		}
	}
	return next
}

func (c *Catalog) follow(o *observation) {
	t := o.Target
	tool := c.tools[t.Harness]
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if tool.observers[t.SessionID] == o.wake {
			delete(tool.observers, t.SessionID)
		}
	}()
	in := wire.TaskInput{Action: enum.AgentActionHistory, TaskID: o.WatchID, MachineID: t.MachineID, Harness: t.Harness, WorkspaceID: t.WorkspaceID, SessionID: t.SessionID}
	defer o.closeReader()
	var retry <-chan time.Time
	var backoff bool
	for o.ctx.Err() == nil {
		c.syncWindow(o, in)
		if !backoff {
			retry = time.After(constant.AgentWatchRetry)
		}
		select {
		case <-o.ctx.Done():
			return
		case <-retry:
			retry = nil
			backoff = true
		case <-o.wake:
			backoff = false
			select {
			case <-o.ctx.Done():
				return
			case <-time.After(constant.AgentWatchMerge):
			}
			select {
			case <-o.wake:
			default:
			}
		}
	}
}
