package activity

import (
	"bufio"
	"context"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// Task 表示握手时仍在进行的工作。
type Task struct {
	TaskID       string `json:"taskId"`
	ParentTaskID string `json:"parentTaskId,omitempty"`
	Op           string `json:"op"`
	Route        string `json:"route,omitempty"`
	Phase        string `json:"phase"`
	Attempt      int    `json:"attempt,omitempty"`
	StartedMs    int64  `json:"startedMs"`
	PhaseMs      int64  `json:"phaseMs"`
}

// Event 只允许枚举值、进程内短 ID 和相对时间。
type Event struct {
	Type         string `json:"type"`
	TaskID       string `json:"taskId"`
	ParentTaskID string `json:"parentTaskId,omitempty"`
	Op           string `json:"op,omitempty"`
	Route        string `json:"route,omitempty"`
	Phase        string `json:"phase,omitempty"`
	Outcome      string `json:"outcome,omitempty"`
	Attempt      int    `json:"attempt,omitempty"`
	AtMs         int64  `json:"atMs"`
}

// Frame 为一行 NDJSON。序号仅在本次订阅内有意义。
type Frame struct {
	Type       string  `json:"type"`
	Seq        uint64  `json:"seq"`
	AtMs       int64   `json:"atMs"`
	Dropped    uint64  `json:"dropped"`
	Pod        string  `json:"pod,omitempty"`
	BootID     string  `json:"bootId,omitempty"`
	SampleRate int     `json:"sampleRate,omitempty"`
	Tasks      []Task  `json:"tasks,omitzero"`
	Events     []Event `json:"events,omitempty"`
}

type feed struct {
	queue    chan Event
	dropped  atomic.Uint64
	tasks    map[string]Task
	viewers  map[*Subscription]struct{}
	lastDrop uint64
}

// Subscription 由单个读取者消费。写网络及序列化时不持有发布锁。
type Subscription struct {
	first        Frame
	pending      []Event
	seq          uint64
	lost         uint64
	advanceUntil int64
}

var (
	current atomic.Pointer[feed]
	// 只有订阅者会拿锁。业务协程仅尝试向有界队列投递。
	readers sync.Mutex
	bootID  = uuid.NewString()
	pod     = sync.OnceValue(func() string {
		name, err := os.Hostname()
		if err != nil || name == "" {
			return constant.RuntimeMetricsUnknownInstance
		}
		return name
	})
)

// Instance 返回与快照一致的 Pod 及本次启动的不可复用标识。
func Instance() (name, id string) { return pod(), bootID }

func nowMs() int64 { return time.Since(origin).Milliseconds() }

func publish(ev Event) {
	f := current.Load()
	if f == nil {
		return
	}
	ev.AtMs = nowMs()
	select {
	case f.queue <- ev:
	default:
		f.dropped.Add(1)
	}
}

// Subscribe 同一次临界区内确定快照及后续增量的分界，超限返回 nil。
func Subscribe() *Subscription {
	readers.Lock()
	defer readers.Unlock()
	f := current.Load()
	if f == nil {
		f = &feed{
			queue:   make(chan Event, constant.ActivityMaxEvents),
			tasks:   make(map[string]Task),
			viewers: make(map[*Subscription]struct{}),
		}
		current.Store(f)
	}
	if len(f.viewers) >= constant.ActivityMaxSubscribers {
		return nil
	}
	f.drain()
	snapshot := Frame{
		Type: constant.ActivityFrameSnapshot, Pod: pod(), BootID: bootID, AtMs: nowMs(),
		Dropped: f.lastDrop, SampleRate: 1, Tasks: make([]Task, 0, len(f.tasks)),
	}
	for _, t := range f.tasks {
		snapshot.Tasks = append(snapshot.Tasks, t)
	}
	s := &Subscription{first: snapshot}
	f.viewers[s] = struct{}{}
	return s
}

// Close 释放观测资格，最后一人离开后丢弃整个队列和活动表。
func (s *Subscription) Close() {
	readers.Lock()
	defer readers.Unlock()
	f := current.Load()
	if f == nil {
		return
	}
	delete(f.viewers, s)
	if len(f.viewers) == 0 {
		current.Store(nil)
	}
}

// Snapshot 只包含订阅开始时已知的任务。
func (s *Subscription) Snapshot() Frame { return s.first }

func (f *feed) apply(ev Event) bool {
	t, ok := f.tasks[ev.TaskID]
	if ev.Type == constant.ActivityEventStart {
		if len(f.tasks) >= constant.ActivityMaxTasks {
			f.dropped.Add(1)
			return false
		}
		f.tasks[ev.TaskID] = Task{
			TaskID: ev.TaskID, ParentTaskID: ev.ParentTaskID, Op: ev.Op,
			Phase: ev.Phase, StartedMs: ev.AtMs, PhaseMs: ev.AtMs,
		}
		return true
	}
	if !ok {
		return false
	}
	switch ev.Type {
	case constant.ActivityEventRoute:
		t.Route = ev.Route
		f.tasks[ev.TaskID] = t
	case constant.ActivityEventEnd:
		delete(f.tasks, ev.TaskID)
	case constant.ActivityEventPhase:
		t.Phase, t.PhaseMs = ev.Phase, ev.AtMs
		if ev.Attempt > 0 {
			t.Attempt = ev.Attempt
		}
		f.tasks[ev.TaskID] = t
	}
	return true
}

func (f *feed) drain() {
	// 只取调用时已经入队的数量，连续写入也不会饿死读者。
	for range len(f.queue) {
		ev := <-f.queue
		if !f.apply(ev) {
			continue
		}
		for s := range f.viewers {
			if len(s.pending) == constant.ActivityMaxEvents {
				s.lost++
				continue
			}
			s.pending = append(s.pending, ev)
		}
	}
	if dropped := f.dropped.Load(); dropped != f.lastDrop {
		// 可能丢失了终态。重新同步时不能复活无法确认的任务。
		clear(f.tasks)
		f.lastDrop = dropped
	}
}

// Next 供拉取者读取一次增量。空闲心跳由 Write 限频。
func (s *Subscription) Next() Frame {
	frame, _ := s.next(nil)
	return frame
}

func (s *Subscription) next(last *Frame) (Frame, bool) {
	readers.Lock()
	defer readers.Unlock()
	f := current.Load()
	if f == nil {
		return Frame{}, false
	}
	if _, ok := f.viewers[s]; !ok {
		return Frame{}, false
	}
	f.drain()
	at := nowMs()
	// 末条任务自然移出最大时间窗前仍推进播放边界，避免低流量时画面每五秒跳动一次。
	if len(s.pending) > 0 {
		s.advanceUntil = at + constant.ActivityHistoryWindow.Milliseconds()
	}
	idle := len(f.tasks) == 0 && at > s.advanceUntil
	if last != nil && idle && f.lastDrop+s.lost == last.Dropped && at-last.AtMs < constant.ActivityHeartbeatInterval.Milliseconds() {
		return Frame{}, true
	}
	s.seq++
	frame := Frame{Type: constant.ActivityFrameHeartbeat, Seq: s.seq, AtMs: at, Dropped: f.lastDrop + s.lost, Events: s.pending}
	s.pending = nil
	if len(frame.Events) > 0 {
		frame.Type = constant.ActivityFrameBatch
	}
	return frame, true
}

func writeFrame(w *bufio.Writer, frame Frame) error {
	data, err := sonic.Marshal(frame)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.WriteByte('\n'); err != nil {
		return err
	}
	return w.Flush()
}

// Write 先发送一致快照，活动时推进时间边界，空闲时只发保活。
func (s *Subscription) Write(ctx context.Context, w *bufio.Writer) error {
	defer s.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writeFrame(w, s.first); err != nil {
		return err
	}
	ticker := time.NewTicker(constant.ActivityBatchInterval)
	defer ticker.Stop()
	last := s.first
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			frame, open := s.next(&last)
			if !open {
				return nil
			}
			if frame.Type == "" {
				continue
			}
			if err := writeFrame(w, frame); err != nil {
				return err
			}
			if frame.Dropped != last.Dropped {
				return nil
			}
			last = frame
		}
	}
}
