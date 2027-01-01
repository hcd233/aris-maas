package constant

const (
	MemoryProjectNameLimit        = 64
	MemoryProjectDescriptionLimit = 200
	MemoryTitleLimit              = 80
	MemoryDescriptionLimit        = 120
	MemoryPreferenceLimit         = 10000
	MemoryPageDefault             = 10
	MemoryPageMax                 = 20
)

const (
	MemoryUnsetVersion     = 0
	MemoryConflictingInput = "conflicting_input"
)

const (
	MemoryHTTPError        = "http_error"
	MemoryInvalidResponse  = "invalid_response"
	MemoryUnauthorizedCode = 10001
	MemoryUnauthorized     = "unauthorized"
	MemoryDeniedCode       = 10002
	MemoryDenied           = "permission_denied"
	MemoryRequestFailed    = "request_failed"
)

const (
	MemoryInvalidInput   = "invalid_input"
	MemoryProjectChanged = "project_changed"

	MemoryProjectRequired = "project_required"
	MemoryVersionConflict = "version_conflict"
	MemoryQuotaExceeded   = "quota_exceeded"
)

const (
	MemoryKnowledgeCount      = 20
	MemoryKnowledgeItemChars  = 5000
	MemoryTaskCount           = 10
	MemoryTaskItemChars       = 5000
	MemoryExperienceCount     = 50
	MemoryExperienceItemChars = 5000
	MemoryItemDimension       = "itemChars"
	MemoryCountDimension      = "count"
)

const LegacyMemoryWrite = "write"
