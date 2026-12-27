package repository

import (
	"context"

	"github.com/hcd233/aris-mass/internal/common/constant"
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

// withAccess 在事务内复查用户和 Key，避免鉴权缓存让已吊销的凭据继续生效。
func (s *memoryStore) withAccess(ctx context.Context, a m.Actor, work func(*gorm.DB) error) error {
	if a.UserID == 0 || a.KeyID == 0 {
		return ierr.ErrNoPermission
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u dbm.User
		lock := clause.Locking{Strength: shareLock}
		if err := tx.Clauses(lock).Select(permissionField).Where(activeByID, a.UserID).Take(&u).Error; err != nil {
			return ierr.ErrNoPermission
		}
		if u.Permission != enum.PermissionUser && u.Permission != enum.PermissionAdmin {
			return ierr.ErrNoPermission
		}
		var k dbm.ProxyAPIKey
		key := tx.Clauses(lock).Select(constant.FieldID).Where(activeUserKey, a.KeyID, a.UserID)
		if err := key.Take(&k).Error; err != nil {
			return ierr.ErrNoPermission
		}
		return work(tx)
	})
}

func (s *memoryStore) Identity(ctx context.Context, a m.Actor) (out m.Identity, err error) {
	err = s.withAccess(ctx, a, func(_ *gorm.DB) error {
		out = m.Identity{UserID: a.UserID}
		return nil
	})
	return
}
