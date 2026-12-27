package memoryview

import "github.com/hcd233/aris-mass/internal/common/enum"

type Actor struct{ UserID, KeyID uint }
type PublishInput struct {
	RequestID              string
	ExpectedProjectVersion int64
	Kind                   enum.MemoryKind
	Text                   Text
}
type ProjectPatch struct{ NewName, Description *string }
type Page struct {
	Limit  int
	Cursor string
}
type Failure struct {
	Reason string `json:"reason"`
}

func (f *Failure) Error() string { return f.Reason }

type EntryPatch struct {
	Title, Description, Body *string
	Status                   *enum.TaskStatus
}
type Filter struct {
	Page
	Kind   enum.MemoryKind
	Status enum.TaskStatus
}
