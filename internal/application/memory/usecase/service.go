// Package usecase 将带事务鉴权的记忆操作按调用场景提供给 API。
package usecase

import (
	"context"

	"github.com/hcd233/aris-maas/internal/application/memory/port"
	"github.com/hcd233/aris-maas/internal/common/enum"
	view "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/domain/memory"
)

type reader struct {
	memory.EntryReader
	creations memory.CreationLookup
}

func NewService(store memory.Store) port.Service {
	return port.Service{
		Reader:      reader{EntryReader: store, creations: store},
		Writer:      store,
		Projects:    store,
		Preferences: store,
		CLI:         store,
	}
}

// Creation 只向仍指向原项目的请求返回首次回执，避免泄露新名称或后续版本。
func (r reader) Creation(ctx context.Context, actor view.Actor, op, project, id string) (view.Receipt, error) {
	name, err := memory.RequiredProject(project)
	if err != nil {
		return view.Receipt{}, err
	}
	record, err := r.creations.LookupCreation(ctx, actor, op, id)
	if err != nil {
		return view.Receipt{}, err
	}
	switch {
	case record == nil:
		return view.Receipt{State: enum.MemoryCreationAbsent}, nil
	case record.Deleted:
		return view.Receipt{State: enum.MemoryCreationDeleted}, nil
	case record.Project != name:
		return view.Receipt{State: enum.MemoryCreationRenamed}, nil
	default:
		return view.Receipt{State: enum.MemoryCreationCreated, ID: record.ID, Version: record.Version}, nil
	}
}
