package constant

import "time"

const (
	AgentCacheLuaLimits = "local leaseMs, maxRunning, stageSeconds, machineLimit = %d, %d, %d, %d\n"
	AgentCacheNoScript  = "NOSCRIPT"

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
	AgentCacheMachineFields = 10
	AgentCachePollTask      = 5
	AgentCachePollDelay     = AgentCachePollTask + 1
	AgentCachePollDepth     = AgentCachePollDelay + 1
	AgentCachePollFields    = AgentCachePollDepth + 1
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
