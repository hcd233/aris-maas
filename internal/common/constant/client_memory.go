package constant

const (
	MemoryCanceled             = "canceled"
	MemoryEndOfText            = "."
	MemoryConfirmationRequired = "confirmation_required"
	MemoryConfirmationLength   = 6
	MemoryEntryPattern         = `^m[1-9]\d*$`
	MemoryProjectDelete        = "project delete"
)

const (
	MemoryTitlePrefix   = "# "
	MemorySectionPrefix = "\n## "
	MemoryFieldFormat   = "- **%s** %s"
	MemoryQuotaRule     = "| --- | ---: | ---: | ---: | ---: |"
	MemoryQuotaRow      = "| %s | %d | %d | %d | %d |"
	MemoryRatioFormat   = "%d / %d"
	MemoryIndent        = "    "

	MemoryEmptyCount = 0
	MemorySkipRune   = -1
)

const (
	MemoryNotConfigured   = "not_configured"
	MemoryMissingUserID   = 0
	MemoryAccountMismatch = "memory_account_mismatch"
	MemoryOutputFailed    = "output_failed"

	MemoryStdinLimit   = 64 << 10
	MemoryOverflowByte = 1

	MemoryPendingMismatch = "pending_request_mismatch"
	MemoryPendingPrefix   = "memory-"
	MemoryPendingSuffix   = ".pending"

	MemoryRecoveryFailed = "recovery_failed"
	MemoryPendingPattern = "memory-*.pending"
	MemoryActionList     = "list"
	MemoryMinimumLimit   = 1
	MemoryInvalidLimit   = "invalid_limit"

	MemoryInvalidVersion = "invalid_version"
	MemorySeparator      = " "
	MemoryProjectList    = "project list"
	MemoryProjectGet     = "project get"
	MemoryPreferenceGet  = "preference get"
	MemoryQuota          = "memory quota"
	MemoryList           = "memory list"
	MemoryGet            = "memory get"
	MemoryInvalidCommand = "invalid_command"

	MemoryTerminalRequired  = "terminal_required"
	MemoryActionPublish     = "publish"
	MemoryActionCreate      = "create"
	MemoryActionSet         = "set"
	MemoryVersionRequired   = "version_required"
	MemoryActionDelete      = "delete"
	MemoryActionClear       = "clear"
	MemoryEmptyPatch        = "empty_patch"
	MemoryInvalidProject    = "invalid_project"
	MemoryInvalidPreference = "invalid_preference"
	MemoryInvalidText       = "invalid_text"
	MemoryInvalidKind       = "invalid_kind"
	MemoryInvalidStatus     = "invalid_status"
	MemoryProjectCreate     = "project create"
	MemoryProjectUpdate     = "project update"
	MemoryPreferenceSet     = "preference set"
	MemoryPreferenceClear   = "preference clear"
	MemoryPublish           = "memory publish"
	MemoryUpdate            = "memory update"
	MemoryDelete            = "memory delete"
)
