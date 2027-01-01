package enum

type MemoryKind string
type TaskStatus string
type MemoryCreationState string

const (
	MemoryKnowledge  MemoryKind = "knowledge"
	MemoryTask       MemoryKind = "task"
	MemoryExperience MemoryKind = "experience"
	TaskActive       TaskStatus = "active"
	TaskDone         TaskStatus = "done"
)

const (
	MemoryCreationAbsent  MemoryCreationState = "absent"
	MemoryCreationDeleted MemoryCreationState = "deleted"
	MemoryCreationRenamed MemoryCreationState = "renamed"
	MemoryCreationCreated MemoryCreationState = "created"
)
