package memory_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
)

func TestMemoryDirectory(t *testing.T) {
	t.Parallel()
	s, a, p := setup(t)
	c := t.Context()
	empty, e := s.List(c, a, p.Name, m.Filter{})
	must(t, e)
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Fatal(empty)
	}
	x, e := s.Publish(c, a, p.Name, input(p.Version))
	must(t, e)
	p, e = s.GetProject(c, a, p.Name)
	must(t, e)
	i := input(p.Version)
	i.Text.Description = "另一条"
	y, e := s.Publish(c, a, p.Name, i)
	must(t, e)
	page, e := s.List(c, a, p.Name, m.Filter{Page: m.Page{Limit: 1}})
	must(t, e)
	b, e := sonic.MarshalString(page)
	must(t, e)
	if strings.Contains(b, "正文") || strings.Contains(b, "body") || page.NextCursor == nil || page.Items[0].ID != y.ID {
		t.Fatal(b)
	}
	f := m.Filter{Page: m.Page{Cursor: *page.NextCursor}}
	page, e = s.List(c, a, p.Name, f)
	must(t, e)
	if page.Items[0].ID != x.ID || page.NextCursor != nil {
		t.Fatal(page)
	}
	other, e := s.CreateProject(c, a, uuid.NewString(), m.Project{Name: "another", Description: "else"})
	must(t, e)
	if _, e = s.List(c, a, other.Name, f); e == nil {
		t.Fatal("cursor")
	}
	if _, e = s.Get(c, a, other.Name, x.ID, nil); e == nil {
		t.Fatal("leaked")
	}
	d := "更新描述"
	_, e = s.Update(c, a, p.Name, x.ID, x.Version, m.EntryPatch{Description: &d})
	must(t, e)
	if _, e = s.Get(c, a, p.Name, x.ID, &x.Version); e == nil {
		t.Fatal("stale")
	}
}

func TestDescriptionAtQuota(t *testing.T) {
	t.Parallel()
	s, a, p := setup(t)
	c := t.Context()
	var x m.Entry
	for range 8 {
		i := input(p.Version)
		i.Text.Body = strings.Repeat("甲", 1500-i.Text.Chars()+2)
		var e error
		x, e = s.Publish(c, a, p.Name, i)
		must(t, e)
		p, e = s.GetProject(c, a, p.Name)
		must(t, e)
	}
	d := x.Description + "\u0301"
	var quota *m.QuotaViolation
	if _, e := s.Update(c, a, p.Name, x.ID, x.Version, m.EntryPatch{Description: &d}); !errors.As(e, &quota) || quota.Dimension != "totalChars" || quota.Delta != 1 || quota.OverBy != 1 {
		t.Fatal("quota", e, quota)
	}
	after, e := s.Get(c, a, p.Name, x.ID, &x.Version)
	must(t, e)
	if after.Version != x.Version || !x.UpdatedAt.Equal(after.UpdatedAt) || x.Description != after.Description {
		t.Fatal(after)
	}
}
