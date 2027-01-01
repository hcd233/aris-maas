package constant

const (
	MemoryInitialEntryVersion = 1
	MemoryActiveUserKey       = "id = ? AND user_id = ? AND deleted_at = 0"
	MemoryShareLock           = "SHARE"

	MemoryActiveByID    = "id = ? AND deleted_at = 0"
	MemoryByMemoryOwner = "user_id=?"

	MemoryBodyField    = "body"
	MemoryVersionField = "version"

	MemoryProjectNotFound     = "project_not_found"
	MemoryActiveProjectByName = "user_id=? AND name=? AND deleted_at=0"
	MemoryNextProjectVersion  = "SELECT nextval('memory_project_version')"

	MemoryRequestDigestField   = "request_digest"
	MemoryByCreationRequest    = "user_id=? AND request_id=?"
	MemoryProjectNameConflict  = "project_name_conflict"
	MemorySQLUniqueViolation   = "23505"
	MemoryActiveProjectEntries = "user_id=? AND project_id=? AND deleted_at=0"
	MemoryTitleField           = "title"
	MemoryInvalidCursor        = "invalid_cursor"
	MemoryAfterDirectoryCursor = "(updated_at < ? OR (updated_at = ? AND id > ?))"
	MemoryActiveByOwner        = "user_id=? AND deleted_at=0"
	MemoryDirectoryOrder       = "updated_at DESC, id ASC"
	MemoryProjectColumns       = "id,name,description,version,updated_at"
	MemoryByProjectID          = "project_id=?"
	MemoryByMemoryKind         = "kind=?"
	MemoryByTaskStatus         = "task_status=?"
	MemoryDirectoryColumns     = "id,kind,title,description,task_status,version,updated_at"
	MemoryLockCreationRequest  = "SELECT pg_advisory_xact_lock(hashtextextended(?,0))"

	MemoryOperationProject    = "project"
	MemoryOperationEntry      = "memory"
	MemoryReceiptColumns      = "id,project_id,deleted_at"
	MemoryProjectByOwnerAndID = "id=? AND user_id=?"
	MemoryUsageProjection     = "count(*) AS count"
	MemoryByID                = "id=?"
	MemoryNotFound            = "memory_not_found"
	MemoryTaskStatusField     = "task_status"
)
