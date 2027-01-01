// Package memoryview defines the public fields shared by the API and CLI.
package memoryview

import (
	"time"
	"unicode/utf8"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type Identity struct {
	UserID uint `json:"userId"`
}

type ProjectPage struct {
	Items      []Project `json:"items"`
	NextCursor *string   `json:"nextCursor"`
}

type Receipt struct {
	State   enum.MemoryCreationState `json:"state"`
	ID      string                   `json:"id,omitempty"`
	Version int64                    `json:"version,omitzero"`
}

type Preference struct {
	Body      string    `json:"body"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Partition struct {
	Limit     Limit `json:"limit"`
	Used      Usage `json:"used"`
	Remaining Usage `json:"remaining"`
}

type QuotaReport struct {
	ProjectVersion int64       `json:"projectVersion"`
	Partitions     []Partition `json:"partitions"`
}

type EntryPage struct {
	Project    string      `json:"project"`
	Items      []EntryMeta `json:"items"`
	NextCursor *string     `json:"nextCursor"`
}

type QuotaViolation struct {
	Kind      enum.MemoryKind `json:"kind"`
	Dimension string          `json:"dimension"`
	Used      int             `json:"used"`
	Delta     int             `json:"delta"`
	Limit     int             `json:"limit"`
	Remaining int             `json:"remaining"`
	OverBy    int             `json:"overBy"`
}

type Limit struct {
	Kind enum.MemoryKind `json:"kind"`
	Usage
	PerItem int `json:"perItem"`
}

type Usage struct {
	Count int `json:"count"`
}

func (*QuotaViolation) Error() string { return constant.MemoryQuotaExceeded }

type Project struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Version     int64     `json:"version"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Text struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Body        string `json:"body"`
}

type Entry struct {
	EntryMeta
	Body string `json:"body"`
}

type EntryMeta struct {
	ID          string          `json:"id"`
	Kind        enum.MemoryKind `json:"kind"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Status      enum.TaskStatus `json:"status,omitempty"`
	Version     int64           `json:"version"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

func (e Entry) Text() Text { return Text{e.Title, e.Description, e.Body} }
func (x Text) Chars() int {
	return utf8.RuneCountInString(x.Title) + utf8.RuneCountInString(x.Description) + utf8.RuneCountInString(x.Body)
}
