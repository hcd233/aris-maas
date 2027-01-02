package constant

import "time"

const (
	CodexFallbackCWD       = "/"
	CodexVersionExpression = `^[^ /]+/(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)(?: |$)`
	CodexVersionCapture    = 1
	CodexVersionComponents = 3
	CodexMajorIndex        = 0
	CodexMinorIndex        = 1
	CodexKnownMajor        = "0"
	CodexEpochSeconds      = 0
	CodexNoNanoseconds     = 0
	CodexLatestTurnLimit   = 1
	CodexFirstTurn         = 0
	CodexUniqueThread      = 1
	CodexFirstFrame        = 0
	CodexConsumedFrame     = 1
	CodexInvalidIDRune     = 0
	CodexIdSeparator       = "\x00"

	CodexKillTimeout = 2 * CodexInterruptTimeout
)

const (
	CodexMaxEarlyBytes      = 1 << 20
	CodexMaxOutputBytes     = 8 << 20
	CodexMetadataTimeout    = 20 * time.Second
	CodexInterruptTimeout   = 500 * time.Millisecond
	CodexMaxCursorPages     = 4096
	CodexTurnPageSize       = 16
	CodexModelPageSize      = 100
	CodexRequestUnsupported = -32601
	CodexInvalidRequest     = -32600
	CodexKnownMinor         = 180

	CodexInitialize      = "initialize"
	CodexInitialized     = "initialized"
	CodexConfigRead      = "config/read"
	CodexModelList       = "model/list"
	CodexModelRerouted   = "model/rerouted"
	CodexSummaryDelta    = "item/reasoning/summaryTextDelta"
	CodexCommandDelta    = "item/commandExecution/outputDelta"
	CodexThreadList      = "thread/list"
	CodexThreadStart     = "thread/start"
	CodexThreadRead      = "thread/read"
	CodexThreadResume    = "thread/resume"
	CodexQueueAdd        = "thread/queue/add"
	CodexQueueList       = "thread/queue/list"
	CodexQueueDelete     = "thread/queue/delete"
	CodexDesktopTitle    = "Aris"
	CodexWriterPrefix    = "thread "
	CodexWriterSuffix    = " already has an active writer"
	CodexThreadName      = "thread/name/set"
	CodexThreadArchive   = "thread/archive"
	CodexTurnsList       = "thread/turns/list"
	CodexTurnStart       = "turn/start"
	CodexTurnInterrupt   = "turn/interrupt"
	CodexTurnCompleted   = "turn/completed"
	CodexItemStarted     = "item/started"
	CodexItemCompleted   = "item/completed"
	CodexAgentDelta      = "item/agentMessage/delta"
	CodexAgentMessage    = "agentMessage"
	CodexUserMessage     = "userMessage"
	CodexFull            = "full"
	CodexCompleted       = "completed"
	CodexInProgress      = "inProgress"
	CodexTextType        = "text"
	CodexPaginated       = "paginated"
	CodexShow            = "show"
	CodexProbeThreadID   = "!"
	CodexInvalidIDPrefix = "invalid thread id:"
)

const (
	CodexSourceCLI       = "cli"
	CodexSourceVSCode    = "vscode"
	CodexSourceAppServer = "appServer"
	CodexThreadActive    = "active"
	CodexThreadIdle      = "idle"
	CodexThreadUnloaded  = "notLoaded"

	CodexDescending          = "desc"
	CodexAppServer           = "app-server"
	CodexClientName          = "aris"
	CodexClientVersion       = "1.0.0"
	CodexDefaultProvider     = "openai"
	CodexCommandApproval     = "item/commandExecution/requestApproval"
	CodexFileApproval        = "item/fileChange/requestApproval"
	CodexPermissionApproval  = "item/permissions/requestApproval"
	CodexLegacyExecApproval  = "execCommandApproval"
	CodexLegacyPatchApproval = "applyPatchApproval"
	CodexDeclineCancel       = "cancel"
	CodexDeclineAbort        = "abort"
	CodexUnsupported         = "unsupported"
	CodexInterrupted         = "interrupted"
)

const (
	CodexReasoning        = "reasoning"
	CodexCommandExecution = "commandExecution"
	CodexMcpToolCall      = "mcpToolCall"
	CodexFileChange       = "fileChange"
	CodexDynamicToolCall  = "dynamicToolCall"
	CodexWebSearch        = "webSearch"
	CodexCollabToolCall   = "collabToolCall"
	CodexImageView        = "imageView"
	CodexToolCallSuffix   = "ToolCall"

	CodexInputText   = "inputText"
	CodexEffortOrder = "none minimal low medium high xhigh max"

	CodexSucceeded    = "succeeded"
	CodexDeclined     = "declined"
	CodexCanceled     = "canceled"
	CodexChangeAdd    = "add"
	CodexChangeDelete = "delete"
	CodexChangeUpdate = "update"
	CodexSearch       = "search"
	CodexOpenPage     = "openPage"
	CodexFindInPage   = "findInPage"
)

const (
	CodexLastMessageOffset = 1
	CodexExitSuccess       = 0
	CodexCurrentDirectory  = "."
	CodexChangeSeparator   = " "
	CodexDetailSeparator   = "\n"
)
