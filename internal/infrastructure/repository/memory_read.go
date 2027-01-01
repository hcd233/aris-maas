package repository

import (
	"context"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	dbm "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

func (s *memoryStore) List(ctx context.Context, a m.Actor, name string, f m.Filter) (out m.EntryPage, err error) {
	if f.Kind != "" && f.Kind != enum.MemoryTask && f.Kind != enum.MemoryExperience && f.Kind != enum.MemoryKnowledge {
		return out, ierr.ErrBadRequest
	}
	if f.Status != "" && !rules.ValidTaskStatus(f.Kind, f.Status) {
		return out, ierr.ErrBadRequest
	}
	err = s.withAccess(ctx, a, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, false)
		if e != nil {
			return e
		}
		c := directoryCursor{Owner: a.UserID, Project: p.ID, Kind: f.Kind, Status: f.Status}
		q, n, e := c.query(tx, f.Page)
		if e != nil {
			return e
		}
		q = q.Where(constant.MemoryByProjectID, p.ID)
		if f.Kind != "" {
			q = q.Where(constant.MemoryByMemoryKind, f.Kind)
		}
		if f.Status != "" {
			q = q.Where(constant.MemoryByTaskStatus, f.Status)
		}
		var rows []dbm.ProjectMemory
		if e := q.Select(constant.MemoryDirectoryColumns).Find(&rows).Error; e != nil {
			return e
		}
		out.Project = p.Name
		out.Items = make([]m.EntryMeta, 0, len(rows))
		if len(rows) > n {
			out.NextCursor, e = c.next(rows[n-1].ID, rows[n-1].UpdatedAt)
			if e != nil {
				return e
			}
			rows = rows[:n]
		}
		for _, x := range rows {
			out.Items = append(out.Items, entryView(x).EntryMeta)
		}
		return nil
	})
	return
}

func (s *memoryStore) Get(ctx context.Context, a m.Actor, name, id string, expected *int64) (out m.Entry, err error) {
	err = s.withAccess(ctx, a, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, false)
		if e != nil {
			return e
		}
		x, e := entryRow(tx, p, id)
		if e != nil {
			return e
		}
		if expected != nil && *expected != x.Version {
			return staleMemory()
		}
		out = entryView(x)
		return nil
	})
	return
}
