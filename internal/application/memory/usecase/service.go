// Package usecase 将带事务鉴权的记忆操作按调用场景提供给 API。
package usecase

import (
	"github.com/hcd233/aris-maas/internal/application/memory/port"
	"github.com/hcd233/aris-maas/internal/domain/memory"
)

func NewService(store memory.Store) port.Service {
	return port.Service{
		Reader: store, Writer: store, Projects: store, Preferences: store, CLI: store,
	}
}
