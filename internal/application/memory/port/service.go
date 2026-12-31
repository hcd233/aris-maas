// Package port defines the memory operations and inputs exposed to handlers.
package port

import m "github.com/hcd233/aris-maas/internal/domain/memory"

// Service 按使用场景提供接口。给 Store 增加存储方法不会自动扩展 Handler 的能力。
type Service struct {
	Reader      m.EntryReader
	Writer      m.EntryWriter
	Projects    m.Projects
	Preferences m.Preferences
	CLI         m.IdentityReader
}
