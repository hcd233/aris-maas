package enum

type MemoryKind string
type TaskStatus string

const (
	MemoryKnowledge  MemoryKind = "knowledge"
	MemoryTask       MemoryKind = "task"
	MemoryExperience MemoryKind = "experience"
	TaskActive       TaskStatus = "active"
	TaskDone         TaskStatus = "done"
)
