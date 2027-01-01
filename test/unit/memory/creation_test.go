package memory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hcd233/aris-maas/internal/application/memory/usecase"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/domain/memory"
)

type creationStore struct {
	memory.Store
	record *memory.CreationRecord
}

func (s creationStore) LookupCreation(context.Context, m.Actor, string, string) (*memory.CreationRecord, error) {
	return s.record, nil
}

func TestMemoryCreation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		state  string
		record *memory.CreationRecord
		want   m.Receipt
	}{
		{"absent", nil, m.Receipt{State: "absent"}},
		{"renamed", &memory.CreationRecord{Project: "new", ID: "m1", Version: 1}, m.Receipt{State: "renamed"}},
		{"deleted", &memory.CreationRecord{Deleted: true, ID: "m1", Version: 1}, m.Receipt{State: "deleted"}},
		{"created", &memory.CreationRecord{Project: "demo", ID: "m1", Version: 1},
			m.Receipt{State: "created", ID: "m1", Version: 1}},
	} {
		t.Run(tc.state, func(t *testing.T) {
			t.Parallel()
			reader := usecase.NewService(creationStore{record: tc.record}).Reader
			got, err := reader.Creation(t.Context(), m.Actor{}, "memory", " demo ", "request")
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
	reader := usecase.NewService(creationStore{}).Reader
	_, err := reader.Creation(t.Context(), m.Actor{}, "memory", " ", "request")
	if failure, ok := errors.AsType[*m.Failure](err); !ok || failure.Reason != "project_required" {
		t.Fatalf("blank project: %v", err)
	}
}
