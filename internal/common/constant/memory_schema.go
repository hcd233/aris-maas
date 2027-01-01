package constant

const (
	MemoryCreateProjectVersion         = "CREATE SEQUENCE IF NOT EXISTS memory_project_version"
	MemoryCreateActiveProjectNameIndex = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_name ON memory_projects(user_id,name) WHERE deleted_at=0"
	MemoryCreateProjectOwnerIndex      = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_owner ON memory_projects(user_id,id)"
	MemoryCreateProjectRequestIndex    = "CREATE UNIQUE INDEX IF NOT EXISTS memory_project_request ON memory_projects(user_id,request_id)"
	MemoryCreateEntryRequestIndex      = "CREATE UNIQUE INDEX IF NOT EXISTS memory_entry_request ON project_memories(user_id,request_id)"
	MemoryCreateDirectoryIndex         = "CREATE INDEX IF NOT EXISTS memory_directory ON project_memories(user_id,project_id,kind,updated_at DESC,id) WHERE deleted_at=0"
)
