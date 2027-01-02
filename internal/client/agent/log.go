package agent

import (
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hcd233/aris-maas/internal/client/api"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

var (
	ErrLogAccess  = ierr.New(ierr.ErrInternal, constant.AgentLogAccessMessage)
	ErrLogOptions = ierr.New(ierr.ErrValidation, constant.AgentLogOptionsMessage)
)

// LogEntry 是本地事件的全部可见字段，不携带正文、任务或会话 ID、底层错误。
type LogEntry struct {
	Time       time.Time     `json:"time"`
	Level      string        `json:"level"`
	Event      string        `json:"event"`
	Reason     string        `json:"reason,omitempty"`
	TraceID    string        `json:"traceID,omitempty"`
	Tool       string        `json:"tool,omitempty"`
	Workspaces int           `json:"workspaces,omitzero"`
	Sessions   int           `json:"sessions,omitzero"`
	Skipped    int           `json:"skipped,omitzero"`
	Action     string        `json:"action,omitempty"`
	Duration   time.Duration `json:"durationNs,omitzero"`
	PID        int           `json:"pid,omitzero"`
}

func logLevel(level string) int {
	switch level {
	case enum.AgentLogInfo:
		return enum.AgentLogLevelInfo
	case enum.AgentLogWarn:
		return enum.AgentLogLevelWarn
	case enum.AgentLogError:
		return enum.AgentLogLevelError
	default:
		return enum.AgentLogLevelInvalid
	}
}

func (e LogEntry) valid() bool {
	if e.Time.IsZero() || e.Time.Location() != time.UTC || logLevel(e.Level) == enum.AgentLogLevelInvalid {
		return false
	}
	if !e.validDetails() {
		return false
	}
	isTool := wire.ValidHarness(e.Tool)
	if e.Tool != constant.AgentLogEmpty && !isTool {
		return false
	}
	if e.Event == enum.AgentLogToolReady || e.Event == enum.AgentLogToolDegraded {
		countsOK := min(e.Workspaces, e.Sessions, e.Skipped) >= constant.AgentLogNoCount &&
			max(e.Workspaces, e.Sessions, e.Skipped) <= math.MaxInt32
		return isTool && countsOK && e.Reason == constant.AgentLogEmpty
	}
	if e.Workspaces != constant.AgentLogNoCount || e.Sessions != constant.AgentLogNoCount || e.Skipped != constant.AgentLogNoCount {
		return false
	}
	switch e.Event {
	case enum.AgentLogStarted, enum.AgentLogRegistered, enum.AgentLogReconnected, enum.AgentLogConfigChanged:
		return e.Tool == constant.AgentLogEmpty && e.Reason == constant.AgentLogEmpty
	case enum.AgentLogRegistrationFailed, enum.AgentLogDisconnected, enum.AgentLogStopped:
		return e.Tool == constant.AgentLogEmpty && logSystemReason(e.Reason)
	case enum.AgentLogSyncFailed:
		return logSystemReason(e.Reason)
	case enum.AgentLogSyncRecovered:
		return e.Reason == constant.AgentLogEmpty
	case enum.AgentLogToolMissing, enum.AgentLogTaskStarted, enum.AgentLogTaskSucceeded:
		return isTool && e.Reason == constant.AgentLogEmpty
	case enum.AgentLogTaskFailed:
		return isTool && logTaskReason(e.Reason)
	default:
		return false
	}
}

// 兼容未记录操作、耗时和 PID 的旧日志；非零字段只能出现在对应事件上。
func (e LogEntry) validDetails() bool {
	if e.TraceID != constant.AgentLogEmpty && !e.validRequestFailure() {
		return false
	}
	if e.PID != constant.CLIPendingPID && (e.Event != enum.AgentLogStarted || e.PID < constant.CLIPendingPID || e.PID > math.MaxInt32) {
		return false
	}
	if e.Action != constant.AgentLogEmpty && !validLogAction(e.Action) {
		return false
	}
	switch e.Event {
	case enum.AgentLogTaskStarted:
		return e.Duration == constant.AgentLogNoCount
	case enum.AgentLogTaskSucceeded, enum.AgentLogTaskFailed:
		return e.Duration >= constant.AgentLogNoCount
	case enum.AgentLogRegistered, enum.AgentLogRegistrationFailed, enum.AgentLogStopped:
		return e.Action == constant.AgentLogEmpty && e.Duration >= constant.AgentLogNoCount
	default:
		return e.Action == constant.AgentLogEmpty && e.Duration == constant.AgentLogNoCount
	}
}

// validRequestFailure 只允许可由控制面请求导致的失败携带服务端编号。
func (e LogEntry) validRequestFailure() bool {
	if !api.ValidTraceID(e.TraceID) || e.Level == enum.AgentLogInfo {
		return false
	}
	switch e.Event {
	case enum.AgentLogRegistrationFailed, enum.AgentLogDisconnected, enum.AgentLogSyncFailed, enum.AgentLogStopped:
		switch e.Reason {
		case enum.AgentLogReasonAuth, enum.AgentLogReasonNetwork, enum.AgentLogReasonRejected:
			return true
		}
	case enum.AgentLogTaskFailed:
		return e.Reason == enum.AgentReasonInterrupted
	}
	return false
}

func validLogAction(action string) bool {
	switch action {
	case enum.AgentActionHistory, enum.AgentActionCreate, enum.AgentActionSend, enum.AgentActionRename, enum.AgentActionArchive:
		return true
	default:
		return false
	}
}

func logSystemReason(reason string) bool {
	switch reason {
	case constant.AgentLogEmpty, enum.AgentLogReasonAuth, enum.AgentLogReasonNetwork, enum.AgentLogReasonRejected,
		enum.AgentLogReasonLocal, enum.AgentReasonInterrupted:
		return true
	default:
		return false
	}
}

func logTaskReason(reason string) bool {
	switch reason {
	case constant.AgentLogEmpty, enum.AgentReasonQueueTimeout, enum.AgentReasonInterrupted, enum.AgentReasonTargetChanged,
		enum.AgentReasonBusy, enum.AgentReasonUnsupported, enum.AgentReasonApprovalRequired,
		enum.AgentReasonNativeError, enum.AgentReasonOutputLimit, enum.AgentReasonHistoryChanged:
		return true
	default:
		return false
	}
}

// EventLog 每个守护批次一个。所有文件操作由单一消费者执行，绝不持队列锁做 I/O。
type EventLog struct {
	mu         sync.Mutex
	isClosed   bool
	queue      chan LogEntry
	done       chan struct{}
	hasFailed  atomic.Bool
	hasExpired atomic.Bool
}

// NewEventLog 复制已持锁的 daemon.lock。调用方须先 Close 日志，再关闭原句柄，不能显式解锁。
func NewEventLog(lock *os.File, boot string) *EventLog {
	l := &EventLog{queue: make(chan LogEntry, constant.AgentLogQueueSize), done: make(chan struct{})}
	held := duplicateLogLock(lock)
	if held == nil {
		l.hasFailed.Store(true)
		l.isClosed = true
		close(l.done)
		return l
	}
	go func() {
		defer close(l.done)
		defer closeFile(held)
		for entry := range l.queue {
			if l.hasExpired.Load() {
				return
			}
			if err := appendLogEntry(held, boot, entry); err != nil {
				l.hasFailed.Store(true)
			}
		}
	}()
	return l
}

// Record 由本机填入 UTC 时间。队列满或非法事件直接丢弃并报告故障，不等待磁盘。
func (l *EventLog) Record(entry LogEntry) {
	if l == nil {
		return
	}
	entry.Time = time.Now().UTC()
	if !entry.valid() {
		l.hasFailed.Store(true)
		return
	}
	// 只让白名单短码进入队列，避免子串引用整段外部数据。
	entry.Level = strings.Clone(entry.Level)
	entry.Event = strings.Clone(entry.Event)
	entry.Tool = strings.Clone(entry.Tool)
	entry.Reason = strings.Clone(entry.Reason)
	entry.TraceID = strings.Clone(entry.TraceID)
	entry.Action = strings.Clone(entry.Action)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.isClosed {
		select {
		case l.queue <- entry:
			return
		default:
		}
	}
	l.hasFailed.Store(true)
}

// Failed 标记本批次曾丢失或未能持久化的事件，后续成功不会掩盖故障。
func (l *EventLog) Failed() bool { return l != nil && l.hasFailed.Load() }

// Close 在正常退出时排空队列，遇到卡住的文件系统则限制等待时间。
func (l *EventLog) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	if !l.isClosed {
		l.isClosed = true
		close(l.queue)
	}
	l.mu.Unlock()
	select {
	case <-l.done:
	case <-time.After(constant.AgentLogCloseTimeout):
		l.hasFailed.Store(true)
		l.hasExpired.Store(true)
	}
}
