package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/domain/session"
	"github.com/hcd233/aris-maas/internal/domain/session/aggregate"
	"github.com/hcd233/aris-maas/internal/domain/session/vo"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/dao"
	dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
)

// sessionRepository SessionRepository 的 GORM 实现
type sessionRepository struct {
	dao *dao.SessionDAO
	db  *gorm.DB
}

// NewSessionRepository 构造 SessionRepository
func NewSessionRepository(db *gorm.DB) session.SessionRepository {
	return &sessionRepository{dao: dao.GetSessionDAO(), db: db}
}

// Save 持久化 Session 聚合（首次 Save 回填 ID；已有 ID 执行 Update）
func (r *sessionRepository) Save(ctx context.Context, s *aggregate.Session) error {
	db := r.db.WithContext(ctx)

	if s.AggregateID() == 0 {
		record := &dbmodel.Session{
			APIKeyName: s.OwnerName(),
			APIKeyID:   s.OwnerID().Uint(),
			MessageIDs: s.MessageIDs(),
			ToolIDs:    s.ToolIDs(),
			Metadata:   s.Metadata(),
		}
		applyScore(record, s.Score())
		if err := r.dao.Create(db, record); err != nil {
			return ierr.Wrap(ierr.ErrDBCreate, err, "create session")
		}
		s.SetID(record.ID)
		return nil
	}

	updates := map[string]any{
		constant.FieldMessageIDs: s.MessageIDs(),
		constant.FieldToolIDs:    s.ToolIDs(),
		constant.FieldMetadata:   s.Metadata(),
	}
	if score := s.Score(); !score.IsEmpty() {
		updates[constant.FieldScore] = *score.Score()
		if at := score.At(); at != nil {
			updates[constant.FieldScoredAt] = *at
		}
	}
	if err := r.dao.Update(db, &dbmodel.Session{ID: s.AggregateID()}, updates); err != nil {
		return ierr.Wrap(ierr.ErrDBUpdate, err, "update session")
	}

	return nil
}

// applyScore 将评分值对象写入 GORM 模型
func applyScore(record *dbmodel.Session, score vo.SessionScore) {
	record.Score = score.Score()
	record.ScoredAt = score.At()
}

// FindByID 按 ID 查询 Session 聚合
//
//   - 返回 *aggregate.Session：未找到返回 nil
func (r *sessionRepository) FindByID(ctx context.Context, id uint) (*aggregate.Session, error) {
	db := r.db.WithContext(ctx)
	record, err := r.dao.Get(db, &dbmodel.Session{ID: id}, constant.SessionRepoFieldsDetail)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "get session by id")
	}
	return toSessionAggregate(record), nil
}

// Delete 软删除
func (r *sessionRepository) Delete(ctx context.Context, id uint) error {
	db := r.db.WithContext(ctx)
	if err := r.dao.Delete(db, &dbmodel.Session{ID: id}); err != nil {
		return ierr.Wrap(ierr.ErrDBDelete, err, "delete session")
	}
	return nil
}

// UpdateScore 更新会话评分
func (r *sessionRepository) UpdateScore(ctx context.Context, id uint, score vo.SessionScore) error {
	db := r.db.WithContext(ctx)
	updates := map[string]any{
		constant.FieldScore:    nil,
		constant.FieldScoredAt: nil,
	}
	if !score.IsEmpty() {
		updates[constant.FieldScore] = *score.Score()
		if at := score.At(); at != nil {
			updates[constant.FieldScoredAt] = *at
		}
	}
	// 评分使用独立的 scored_at，不推进用于评测和续写的内容时间 updated_at。
	if err := db.Model(&dbmodel.Session{}).
		Where(constant.WhereIDEquals, id).
		Where(constant.DBConditionDeletedAtZero).
		UpdateColumns(updates).Error; err != nil {
		return ierr.Wrap(ierr.ErrDBUpdate, err, "update session score")
	}
	return nil
}

func (r *sessionRepository) DeleteScore(ctx context.Context, id uint) error {
	return r.UpdateScore(ctx, id, vo.SessionScore{})
}

// toSessionAggregate 将 GORM 模型映射为 Session 聚合根
func toSessionAggregate(m *dbmodel.Session) *aggregate.Session {
	score := vo.RestoreSessionScore(m.Score, m.ScoredAt)
	return aggregate.RestoreSession(
		m.ID,
		vo.APIKeyOwnerID(m.APIKeyID),
		m.APIKeyName,
		m.MessageIDs,
		m.ToolIDs,
		m.Metadata,
		score,
		m.CreatedAt,
		m.UpdatedAt,
	)
}
