package database

const (
	createProjectVersion         = "CREATE SEQUENCE IF NOT EXISTS memory_project_version"
	createActiveProjectNameIndex = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_name ON memory_projects(user_id,name) WHERE deleted_at=0"
	createProjectOwnerIndex      = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_owner ON memory_projects(user_id,id)"
	createProjectRequestIndex    = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_request ON memory_projects(user_id,request_id)"
	createEntryRequestIndex      = "CREATE UNIQUE INDEX IF NOT EXISTS memory_entry_request ON project_memories(user_id,request_id)"
	createDirectoryIndex         = "CREATE INDEX IF NOT EXISTS memory_directory ON project_memories(user_id,project_id,kind,updated_at DESC,id) WHERE deleted_at=0"
)
