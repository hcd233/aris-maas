package constant

import "time"

const (
	AgentCacheLuaLimits = "local leaseMs, maxRunning, stageSeconds, machineLimit = %d, %d, %d, %d\n" +
		"local harnesses = {'%s'}\n"
	AgentCacheNoScript         = "NOSCRIPT"
	AgentCacheHarnessSeparator = "','"

	AgentCacheIntBits   = 64
	AgentCacheStage     = "stage"
	AgentCachePublish   = "publish"
	AgentCacheCommitted = "committed"
	AgentCacheMachine   = "machine"
	AgentCachePage      = "page"
	AgentCacheRegister  = "register"
	AgentCacheMissing   = "missing"
	AgentCacheInvalid   = "invalid"
	AgentCacheDenied    = "denied"
	AgentCacheConflict  = "conflict"
	AgentCacheTrue      = "true"
)

const (
	AgentCacheDuplicate     = "duplicate"
	AgentCacheSubmit        = "submit"
	AgentCachePoll          = "poll"
	AgentCacheOffline       = "offline"
	AgentCacheWait          = "wait"
	AgentCacheReceipt       = "receipt"
	AgentCacheFinal         = "final"
	AgentCachePollCheck     = 500 * time.Millisecond
	AgentCacheMachineBatch  = 16
	AgentCacheMachineHeader = 4 // 状态、设备信息、心跳与在线标记，随后是各工具的摘要和状态。
	AgentCacheClockHeader   = 2 // 状态与时间，随后是各工具的修订号。
	AgentCachePollExtra     = 3 // 任务、派发耗时与排队量。
	AgentCacheEvent         = "event"
	AgentCachePatch         = "patch"
	AgentCachePrune         = "prune"
	AgentCacheLimited       = "limited"
	AgentCacheReplayBytes   = AgentMaxTaskBytes

	AgentCacheBudgetBytes   = 64 * 1024 * 1024
	AgentCacheFallbackTitle = "新会话"
	AgentCachePatchStart    = 8
	AgentCachePatchEnd      = 13
	AgentCachePresent       = "1"
)

const (
	AgentCacheTask        = "task"
	AgentCacheMachineID   = "machineId"
	AgentCacheLatest      = "latest"
	AgentCacheSubscribe   = "subscribe"
	AgentCacheReadBlock   = 250 * time.Millisecond
	AgentCacheReadBatch   = 16
	AgentCacheReaderLimit = 4
)
