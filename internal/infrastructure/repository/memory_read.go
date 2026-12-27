package repository

import (
	"context"

	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

func (s *memoryStore) List(ctx context.Context, a m.Actor, name string, f m.Filter) (out m.EntryPage, err error) {
	if f.Kind != "" && f.Kind != enum.MemoryTask && f.Kind != enum.MemoryExperience && f.Kind != enum.MemoryKnowledge {
		return out, ierr.ErrBadRequest
	}
	if f.Status != "" && (f.Kind != enum.MemoryTask || (f.Status != enum.TaskActive && f.Status != enum.TaskDone)) {
		return out, ierr.ErrBadRequest
	}
	err = s.withAccess(ctx, a, enum.MemoryRead, func(tx *gorm.DB) error {
		p, e := projectRow(tx, a, name, false)
		if e != nil {
			return e
		}
		c := directoryCursor{Owner: a.UserID, Project: p.ID, Kind: f.Kind, Status: f.Status}
		q, n, e := c.query(tx, f.Page)
		if e != nil {
			return e
		}
		q = q.Where(byProjectID, p.ID)
		if f.Kind != "" {
			q = q.Where(byMemoryKind, f.Kind)
		}
		if f.Status != "" {
			q = q.Where(byTaskStatus, f.Status)
		}
		var rows []dbm.ProjectMemory
		if e := q.Select(directoryColumns).Find(&rows).Error; e != nil {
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
	err = s.withAccess(ctx, a, enum.MemoryRead, func(tx *gorm.DB) error {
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
