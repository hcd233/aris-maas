package enum

type MemoryKind string
type MemoryAccess string
type TaskStatus string

const (
	MemoryKnowledge  MemoryKind   = "knowledge"
	MemoryTask       MemoryKind   = "task"
	MemoryExperience MemoryKind   = "experience"
	MemoryOff        MemoryAccess = "off"
	MemoryRead       MemoryAccess = "read"
	MemoryWrite      MemoryAccess = "write"
	TaskActive       TaskStatus   = "active"
	TaskDone         TaskStatus   = "done"
)

func (a MemoryAccess) Valid() bool { return a == MemoryOff || a == MemoryRead || a == MemoryWrite }
