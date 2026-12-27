package repository

import (
	"context"

	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type memoryStore struct{ db *gorm.DB }

func NewMemoryStore(db *gorm.DB) rules.Store { return &memoryStore{db} }
func (s *memoryStore) authorized(ctx context.Context, a m.Actor, required enum.MemoryAccess, work func(*gorm.DB, enum.MemoryAccess) error) error {
	if a.UserID == 0 || a.KeyID == 0 {
		return ierr.ErrNoPermission
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u dbm.User
		lock := clause.Locking{Strength: shareLock}
		if e := tx.Clauses(lock).Select(permissionField).Where(activeByID, a.UserID).Take(&u).Error; e != nil || (u.Permission != enum.PermissionUser && u.Permission != enum.PermissionAdmin) {
			return ierr.ErrNoPermission
		}
		var k dbm.ProxyAPIKey
		if e := tx.Clauses(lock).Select(memoryAccessField).Where(activeUserKey, a.KeyID, a.UserID).Take(&k).Error; e != nil {
			return ierr.ErrNoPermission
		}
		if !k.MemoryAccess.Valid() || required != enum.MemoryOff && k.MemoryAccess != enum.MemoryWrite && k.MemoryAccess != required {
			return ierr.ErrNoPermission
		}
		return work(tx, k.MemoryAccess)
	})
}

func (s *memoryStore) withAccess(ctx context.Context, a m.Actor, required enum.MemoryAccess, work func(*gorm.DB) error) error {
	return s.authorized(ctx, a, required, func(tx *gorm.DB, _ enum.MemoryAccess) error { return work(tx) })
}

func (s *memoryStore) Identity(ctx context.Context, a m.Actor) (out m.Identity, err error) {
	err = s.authorized(ctx, a, enum.MemoryOff, func(_ *gorm.DB, access enum.MemoryAccess) error {
		out = m.Identity{UserID: a.UserID, MemoryAccess: access}
		return nil
	})
	return
}
