// Package port defines the memory operations and inputs exposed to handlers.
package port

import (
	"context"

	view "github.com/hcd233/aris-maas/internal/common/memoryview"
	m "github.com/hcd233/aris-maas/internal/domain/memory"
)

type Reader interface {
	m.EntryReader
	Creation(context.Context, view.Actor, string, string, string) (view.Receipt, error)
}

// Service 按使用场景提供接口。给 Store 增加存储方法不会自动扩展 Handler 的能力。
type Service struct {
	Reader      Reader
	Writer      m.EntryWriter
	Projects    m.Projects
	Preferences m.Preferences
	CLI         m.IdentityReader
}
