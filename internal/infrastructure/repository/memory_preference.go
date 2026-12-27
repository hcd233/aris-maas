package repository

import (
	"context"
	"errors"
	"time"

	"github.com/hcd233/aris-mass/internal/common/enum"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *memoryStore) GetPreference(ctx context.Context, a m.Actor) (m.Preference, error) {
	return s.preference(ctx, a, nil, 0)
}

func (s *memoryStore) PutPreference(ctx context.Context, a m.Actor, body string, v int64) (m.Preference, error) {
	body, e := rules.NormalizePreference(body)
	if e != nil {
		return m.Preference{}, e
	}
	return s.preference(ctx, a, &body, v)
}

func (s *memoryStore) ClearPreference(ctx context.Context, a m.Actor, v int64) (m.Preference, error) {
	empty := ""
	return s.preference(ctx, a, &empty, v)
}

func (s *memoryStore) preference(ctx context.Context, a m.Actor, body *string, v int64) (out m.Preference, err error) {
	access := enum.MemoryRead
	if body != nil {
		access = enum.MemoryWrite
	}
	err = s.withAccess(ctx, a, access, func(tx *gorm.DB) error {
		var r dbm.UserPreference
		q := tx.Where(byMemoryOwner, a.UserID)
		if body != nil {
			q = q.Clauses(clause.Locking{Strength: updateLock})
		}
		e := q.Take(&r).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if body != nil {
			if e := savePreference(tx, &r, a.UserID, *body, v); e != nil {
				return e
			}
		}
		out = m.Preference{Body: r.Body, Version: r.Version, UpdatedAt: r.UpdatedAt.UTC()}
		return nil
	})
	return
}

func savePreference(tx *gorm.DB, r *dbm.UserPreference, owner uint, body string, version int64) error {
	if r.Version != version {
		return staleMemory()
	}
	if r.Body == body {
		return nil
	}
	r.UserID = owner
	r.Body = body
	r.Version++
	r.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if version != 0 {
		return tx.Model(r).Select(bodyField, versionField, updatedAtField).UpdateColumns(r).Error
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(r)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return staleMemory()
	}
	return nil
}
