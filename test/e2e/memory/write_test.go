package memory_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/application/memory/usecase"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	repo "github.com/hcd233/aris-maas/internal/infrastructure/repository"
)

func setup(t *testing.T) (rules.Store, m.Actor, m.Project) {
	t.Helper()
	db := databaseFor(t)
	s := repo.NewMemoryStore(db)
	a := actor(t, db)
	p, e := s.CreateProject(t.Context(), a, uuid.NewString(), m.Project{Name: "demo", Description: "test"})
	must(t, e)
	return s, a, p
}

func input(v int64) m.PublishInput {
	return m.PublishInput{RequestID: uuid.NewString(), ExpectedProjectVersion: v, Kind: "task", Text: m.Text{Title: "标题", Description: "用于回归", Body: "正文"}}
}

func TestMemoryWrites(t *testing.T) {
	t.Parallel()
	s, a, p := setup(t)
	c := t.Context()
	i := input(p.Version)
	x, e := s.Publish(c, a, p.Name, i)
	must(t, e)
	y, e := s.Publish(c, a, p.Name, i)
	must(t, e)
	if x.ID != y.ID || x.Version != 1 || !x.UpdatedAt.Equal(y.UpdatedAt) {
		t.Fatal(x, y)
	}
	i.Text.Body = "other"
	if _, e = s.Publish(c, a, p.Name, i); e == nil {
		t.Fatal("request reuse")
	}
	d := "新"
	y, e = s.Update(c, a, p.Name, x.ID, x.Version, m.EntryPatch{Description: &d})
	must(t, e)
	if y.Version != 2 || !y.UpdatedAt.After(x.UpdatedAt) || y.Body != x.Body {
		t.Fatal(y)
	}
	z, e := s.Update(c, a, p.Name, x.ID, 2, m.EntryPatch{Description: &d})
	must(t, e)
	if !z.UpdatedAt.Equal(y.UpdatedAt) || z.Version != 2 {
		t.Fatal(z)
	}
	if s.Delete(c, a, p.Name, x.ID, 1) == nil {
		t.Fatal("stale delete")
	}
	must(t, s.Delete(c, a, p.Name, x.ID, 2))
	q, e := s.Quota(c, a, p.Name)
	must(t, e)
	if q.Partitions[1].Used.Count != 0 {
		t.Fatal(q)
	}
	r, e := usecase.NewService(s).Reader.Creation(c, a, "memory", p.Name, i.RequestID)
	must(t, e)
	if r.State != "deleted" {
		t.Fatal(r)
	}
}

func TestMemoryLastSlot(t *testing.T) {
	t.Parallel()
	s, a, p := setup(t)
	c := t.Context()
	for range 9 {
		_, e := s.Publish(c, a, p.Name, input(p.Version))
		must(t, e)
		p, e = s.GetProject(c, a, p.Name)
		must(t, e)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 2 {
		wg.Go(func() {
			<-start
			if _, e := s.Publish(c, a, p.Name, input(p.Version)); e == nil {
				wins.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	q, e := s.Quota(c, a, p.Name)
	must(t, e)
	if wins.Load() != 1 || q.Partitions[1].Used.Count != 10 {
		t.Fatal(q, wins.Load())
	}
	if _, e = s.Publish(c, a, p.Name, input(q.ProjectVersion)); e == nil {
		t.Fatal("overflow")
	}
}

func TestMemoryOriginalReceipt(t *testing.T) {
	t.Parallel()
	s, a, p := setup(t)
	c := t.Context()
	i := input(p.Version)
	x, e := s.Publish(c, a, p.Name, i)
	must(t, e)
	d := "另一设备修改了这条记忆"
	_, e = s.Update(c, a, p.Name, x.ID, x.Version, m.EntryPatch{Description: &d})
	must(t, e)
	receipt, e := usecase.NewService(s).Reader.Creation(c, a, "memory", p.Name, i.RequestID)
	must(t, e)
	replay, e := s.Publish(c, a, p.Name, i)
	must(t, e)
	if receipt.Version != x.Version || receipt.ID != x.ID || replay.Version != x.Version ||
		replay.Description != x.Description || !replay.UpdatedAt.Equal(x.UpdatedAt) {
		t.Fatal("lost original publication receipt", receipt, replay)
	}
}
