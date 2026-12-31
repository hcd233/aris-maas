package query

import "time"

const (
	traceMinDurationMs = 1000
	traceMaxDurationMs = 5000
	traceCooldown      = 30 * time.Second
	traceRequestTTL    = 5 * time.Minute
	traceMaxBytes      = 8 << 20

	// 字段均为枚举或整数，最长片段 JSON 不足 240 字节。按 256 计入逗号及响应头部余量。
	traceResponseBytes = 2 << 20
	traceMaxSegments   = traceResponseBytes / 256

	traceRunning  = "running"
	traceRunnable = "runnable"
	traceSyscall  = "syscall"
	traceWaiting  = "waiting"
	traceUnknown  = "unknown"
	waitNetwork   = "network"
	waitSleep     = "sleep"
	waitSelect    = "select"
	waitSync      = "sync"
	waitChannel   = "channel"
	waitGC        = "gc"
	traceCond     = "sync.(*Cond).Wait"
	traceSend     = "chan send"
	traceReceive  = "chan receive"
	traceGCMark   = "GC mark assist wait for work"
	traceGCSweep  = "GC background sweeper wait"
	traceGCEnd    = "wait until GC ends"
	traceGCWeak   = "GC weak to strong wait"
)
