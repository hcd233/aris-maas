package constant

import "time"

const (
	RuntimeTraceMinDurationMs = 1000
	RuntimeTraceMaxDurationMs = 5000
	RuntimeTraceCooldown      = 30 * time.Second
	RuntimeTraceRequestTTL    = 5 * time.Minute
	RuntimeTraceMaxBytes      = 8 << 20

	// 字段均为枚举或整数，最长片段 JSON 不足 240 字节。按 256 计入逗号及响应头部余量。
	RuntimeTraceResponseBytes = 2 << 20
	RuntimeTraceMaxSegments   = RuntimeTraceResponseBytes / 256

	RuntimeTraceRunning  = "running"
	RuntimeTraceRunnable = "runnable"
	RuntimeTraceSyscall  = "syscall"
	RuntimeTraceWaiting  = "waiting"
	RuntimeTraceUnknown  = "unknown"
	RuntimeWaitNetwork   = "network"
	RuntimeWaitSleep     = "sleep"
	RuntimeWaitSelect    = "select"
	RuntimeWaitSync      = "sync"
	RuntimeWaitChannel   = "channel"
	RuntimeWaitGC        = "gc"
	RuntimeTraceCond     = "sync.(*Cond).Wait"
	RuntimeTraceSend     = "chan send"
	RuntimeTraceReceive  = "chan receive"
	RuntimeTraceGCMark   = "GC mark assist wait for work"
	RuntimeTraceGCSweep  = "GC background sweeper wait"
	RuntimeTraceGCEnd    = "wait until GC ends"
	RuntimeTraceGCWeak   = "GC weak to strong wait"
)
