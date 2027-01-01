package constant

import "time"

const (
	PiFilesystemRoot         = "/"
	PiVersionExpression      = `^\d+\.\d+\.\d+$`
	PiKnownVersionExpression = `^1\.6\.[1-9]\d*$`
	PiKillTimeout            = 2 * PiAbortTimeout
	PiNoPending              = 0

	PiCommandPrefix = "/"
)

const (
	PiArchiveRootIndex = 0
	PiArchiveDirMode   = 0o700

	PiNoPrefix = 0

	PiLastReplyOffset  = 1
	PiUserMessageIndex = 0
	PiUserMessageCount = 1
	PiTitleEntryCount  = 1
)

const (
	PiSessionRootVar = "PI_CODING_AGENT_SESSION_DIR"
	PiAgentDirVar    = "PI_CODING_AGENT_DIR"
	PiSessionsDir    = "sessions"
	PiDefaultAgent   = ".pi/agent"
	PiArchiveSuffix  = ".aris-archive"
	PiJsonl          = ".jsonl"
	PiVersionArg     = "--version"
	PiModeArg        = "--mode"
	PiRpcMode        = "rpc"
	PiSessionArg     = "--session"
	PiMaxVersion     = 64

	PiMaxEntries      = 1 << 18
	PiMaxText         = 32 << 20
	PiMaxOutput       = 8 << 20
	PiResponseTimeout = 20 * time.Second
	PiAbortTimeout    = 500 * time.Millisecond
	PiSessionVersion  = 3

	PiRoleSystem = "system"

	PiRoleToolResult = "toolResult"
	PiRoleBash       = "bashExecution"
	PiRoleBranch     = "branchSummary"
	PiRoleCompaction = "compactionSummary"
	PiTextKind       = "text"
	PiImageKind      = "image"
	PiThinkingKind   = "thinking"
	PiCallKind       = "toolCall"
	PiToolStart      = "tool_execution_start"
	PiToolEnd        = "tool_execution_end"

	PiMaxArgDepth = 32

	PiHiddenField    = "hidden"
	PiRedactedField  = "redacted"
	PiSessionHeader  = "session"
	PiSessionInfo    = "session_info"
	PiSessionMessage = "message"
	PiGetState       = "get_state"
	PiGetCommands    = "get_commands"
	PiGetModels      = "get_available_models"
	PiGetLevels      = "get_available_thinking_levels"
	PiSetModel       = "set_model"
	PiSetLevel       = "set_thinking_level"
	PiUnknownModels  = "Unknown command: " + PiGetModels
	PiLevelOrder     = "off minimal low medium high xhigh max"
	PiOff            = "off"
	PiXhigh          = "xhigh"
	PiMaxLevel       = "max"
	PiSetName        = "set_session_name"
	PiPrompt         = "prompt"

	PiAbort         = "abort"
	PiResponse      = "response"
	PiMessageStart  = "message_start"
	PiMessageUpdate = "message_update"
	PiMessageEnd    = "message_end"
	PiTextDelta     = "text_delta"
	PiAgentEnd      = "agent_end"
	PiAgentSettled  = "agent_settled"
	PiRetryEnd      = "auto_retry_end"
	PiInteraction   = "extension_ui_request"
	PiDismissUI     = "extension_ui_response"
	PiNotify        = "notify"
	PiSetStatus     = "setStatus"
	PiSetWidget     = "setWidget"
	PiSetTitle      = "setTitle"
	PiSetEditor     = "set_editor_text"
	PiStop          = "stop"
	PiLength        = "length"
	PiToolUse       = "toolUse"
	PiPending       = "pending"
	PiDeferred      = "deferred"
	PiStopError     = "error"
	PiStopAborted   = "aborted"

	PiModelChange    = "model_change"
	PiThinkingChange = "thinking_level_change"
	PiUsage          = "usage"
	PiCompaction     = "compaction"
	PiContextEdit    = "context_edit"
	PiBranchSummary  = "branch_summary"
	PiCustom         = "custom"
	PiCustomMessage  = "custom_message"
	PiLabel          = "label"
)

const (
	PiMissingPart = -1

	PiEmptyJSONStringBytes = 2

	PiChangeStep     = 1
	PiSingleArgument = 1

	PiObjectsPrefix = `[{`
	PiStringsPrefix = `["`
)

const (
	PiArgumentEchoExpression  = `(?i)received\s*arguments\s*:|(?:validation failed|invalid arguments) for tool\b`
	PiInternalFieldExpression = `(?i)^(?:_?meta(?:data)?|internal|details|env(?:ironment)?|config(?:uration)?|` +
		`headers?|image(?:[_-]?url)?|data|blob|binary|base64|.*signature|encrypted[_-]?content|raw[_-]?reasoning|` +
		`moderation|hidden|redacted)$`
)
