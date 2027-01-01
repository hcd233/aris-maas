package constant

import "time"

// 实况与调度录制共用的业务词表。仅在真实的业务边界发出这些值。
const (
	RuntimeTraceActivity           = "aris.activity"
	RuntimeTraceEnd                = "aris.end"
	RuntimeTraceRoute              = "aris.route"
	ActivityOpResponses            = "responses"
	ActivityOpChatCompletions      = "chat_completions"
	ActivityOpMessages             = "messages"
	ActivityOpDecisions            = "decisions"
	ActivityOpInteractions         = "interactions"
	ActivityOpCountTokens          = "count_tokens"
	ActivityOpPlayground           = "playground"
	ActivityOpWebAPI               = "web_api"
	ActivityOpCLIAPI               = "cli_api"
	ActivityOpAPI                  = "api"
	ActivityOpSSE                  = "sse"
	ActivityOpMessageStore         = "message_store"
	ActivityOpAudit                = "audit"
	ActivityOpDemoAudit            = "demo_audit"
	ActivityOpCron                 = "cron"
	ActivityPhaseProcessing        = "processing"
	ActivityPhaseAttempt           = "attempt"
	ActivityPhaseWaitingHeaders    = "waiting_headers"
	ActivityPhaseHeadersReceived   = "headers_received"
	ActivityPhaseRetrying          = "retrying"
	ActivityPhaseFallback          = "fallback"
	ActivityPhaseQueued            = "queued"
	ActivityPhaseWaitingFirstChunk = "waiting_first_chunk"
	ActivityPhaseStreaming         = "streaming"
	ActivityOutcomeOK              = "ok"
	ActivityOutcomeError           = "error"
	ActivityOutcomeCanceled        = "canceled"
	ActivityOutcomeRejected        = "rejected"
	ActivityOutcomeHandedOff       = "handed_off"
)

const (
	ActivityBatchInterval     = 100 * time.Millisecond
	ActivityHistoryWindow     = 60 * time.Second
	ActivityHeartbeatInterval = 5 * time.Second
	ActivityMaxSubscribers    = 8
	ActivityMaxEvents         = 2048
	ActivityMaxTasks          = 1024
	ActivityEventStart        = "start"
	ActivityEventPhase        = "phase"
	ActivityEventPulse        = "pulse"
	ActivityEventEnd          = "end"
	ActivityEventRoute        = "route"
	ActivityMaxRouteLen       = 160
	ActivityFrameSnapshot     = "snapshot"
	ActivityFrameBatch        = "batch"
	ActivityFrameHeartbeat    = "heartbeat"
)
