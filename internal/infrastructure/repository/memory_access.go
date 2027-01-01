package repository

import (
	"context"
	"errors"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	dbm "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type memoryStore struct{ db *gorm.DB }

func NewMemoryStore(db *gorm.DB) rules.Store { return &memoryStore{db} }

// withAccess 在事务内复查账号状态，CLI 还须复查 Key 归属和吊销状态。
func (s *memoryStore) withAccess(ctx context.Context, a m.Actor, work func(*gorm.DB) error) error {
	// JWT 登录态与 API Key 必须且只能有一种，不能因缺少 Key 放宽授权。
	hasKey := a.KeyID != 0
	if a.UserID == 0 || a.WebSession == hasKey {
		return ierr.ErrNoPermission
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u dbm.User
		lock := clause.Locking{Strength: constant.MemoryShareLock}
		if err := tx.Clauses(lock).Select(constant.FieldPermission).Where(constant.MemoryActiveByID, a.UserID).Take(&u).Error; err != nil {
			// Web 失权会清空草稿，查询故障不能视为撤权。CLI 保留原有拒绝语义。
			if a.WebSession && !errors.Is(err, gorm.ErrRecordNotFound) {
				return ierr.ErrInternal
			}
			return ierr.ErrNoPermission
		}
		if u.Permission != enum.PermissionUser && u.Permission != enum.PermissionAdmin {
			return ierr.ErrNoPermission
		}
		if a.WebSession {
			return work(tx)
		}
		var k dbm.ProxyAPIKey
		key := tx.Clauses(lock).Select(constant.FieldID).Where(constant.MemoryActiveUserKey, a.KeyID, a.UserID)
		if err := key.Take(&k).Error; err != nil {
			return ierr.ErrNoPermission
		}
		return work(tx)
	})
}

func (s *memoryStore) Identity(ctx context.Context, a m.Actor) (out m.Identity, err error) {
	if a.WebSession {
		return m.Identity{}, ierr.ErrNoPermission
	}
	err = s.withAccess(ctx, a, func(_ *gorm.DB) error {
		out = m.Identity{UserID: a.UserID}
		return nil
	})
	return
}
