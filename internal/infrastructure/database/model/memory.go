package model

import (
	"time"

	"github.com/hcd233/aris-mass/internal/common/enum"
)

type MemoryProject struct {
	BaseModel
	CreatedVersion int64  `gorm:"not null"`
	UserID         uint   `gorm:"not null"`
	Name           string `gorm:"not null"`
	Description    string `gorm:"not null"`
	Version        int64  `gorm:"not null"`
	RequestID      string `gorm:"type:uuid;not null"`
	RequestDigest  string
}
type ProjectMemory struct {
	BaseModel
	UserID        uint            `gorm:"not null"`
	ProjectID     uint            `gorm:"not null"`
	Kind          enum.MemoryKind `gorm:"not null"`
	Title         string
	Description   string
	Body          string
	TaskStatus    enum.TaskStatus
	Version       int64  `gorm:"not null"`
	RequestID     string `gorm:"type:uuid;not null"`
	RequestDigest string
}
type UserPreference struct {
	UserID    uint  `gorm:"primaryKey;autoIncrement:false"`
	Version   int64 `gorm:"not null"`
	Body      string
	UpdatedAt time.Time
}
