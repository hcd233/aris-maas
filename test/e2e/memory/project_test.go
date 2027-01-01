package memory_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/application/memory/usecase"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	repo "github.com/hcd233/aris-maas/internal/infrastructure/repository"
)

func TestMemoryProject(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	s := repo.NewMemoryStore(db)
	a, b := actor(t, db), actor(t, db)
	c := t.Context()
	req := uuid.NewString()
	input := m.Project{Name: " demo ", Description: "help"}
	p, e := s.CreateProject(c, a, req, input)
	must(t, e)
	p2, e := s.CreateProject(c, a, req, input)
	must(t, e)
	if p2.Version != p.Version || p.Name != "demo" {
		t.Fatal(p2)
	}
	if _, e = s.CreateProject(c, a, uuid.NewString(), input); e == nil {
		t.Fatal("duplicate")
	}
	_, e = s.CreateProject(c, b, uuid.NewString(), input)
	must(t, e)
	d := "new"
	p2, e = s.UpdateProject(c, a, "demo", p.Version, m.ProjectPatch{Description: &d})
	must(t, e)
	if p.Version == p2.Version || p2.Description != d || !p2.UpdatedAt.After(p.UpdatedAt) {
		t.Fatal(p2)
	}
	receipt, e := usecase.NewService(s).Reader.Creation(c, a, "project", input.Name, req)
	must(t, e)
	replay, e := s.CreateProject(c, a, req, input)
	must(t, e)
	if receipt.State != "created" || receipt.Version != p.Version || replay.Version != p.Version ||
		replay.Description != p.Description || !replay.UpdatedAt.Equal(p.UpdatedAt) {
		t.Error("lost original project receipt", receipt, replay)
	}
	list, e := s.ListProjects(c, a, m.Page{})
	must(t, e)
	if len(list.Items) != 1 || list.Items[0].Description != d {
		t.Fatal(list)
	}
	must(t, s.DeleteProject(c, a, "demo", p2.Version))
	_, e = s.CreateProject(c, a, uuid.NewString(), input)
	must(t, e)
	if s.DeleteProject(c, a, "demo", p2.Version) == nil {
		t.Fatal("stale delete")
	}
	r, e := usecase.NewService(s).Reader.Creation(c, a, "project", "demo", req)
	must(t, e)
	if r.State != "deleted" {
		t.Fatal(r)
	}
}

func TestMemoryPreference(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	s := repo.NewMemoryStore(db)
	a := actor(t, db)
	c := t.Context()
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 2 {
		wg.Go(func() {
			if _, e := s.PutPreference(c, a, "中文", 0); e == nil {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	p, e := s.GetPreference(c, a)
	must(t, e)
	if p.Body != "中文" || p.Version != 1 {
		t.Fatal(p)
	}
	p, e = s.ClearPreference(c, a, p.Version)
	must(t, e)
	if p.Body != "" || p.Version != 2 {
		t.Fatal(p)
	}
	if _, e = s.PutPreference(c, a, "overwrite", 1); e == nil {
		t.Fatal("stale")
	}
}
