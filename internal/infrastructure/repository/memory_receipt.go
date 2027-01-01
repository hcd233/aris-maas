package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
	dbm "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

func entryID(id uint) string { return "m" + strconv.FormatUint(uint64(id), 10) }

func memoryDigest[T m.Project | m.PublishInput](v T) (string, error) {
	b, err := sonic.Marshal(v)
	if err != nil {
		return "", ierr.ErrDTOMarshal
	}
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:]), nil
}

func lockCreation(tx *gorm.DB, id string) error {
	if parsed, err := uuid.Parse(id); err != nil || parsed.String() != id {
		return ierr.ErrBadRequest
	}
	return tx.Exec(constant.MemoryLockCreationRequest, id).Error
}

func (s *memoryStore) LookupCreation(
	ctx context.Context, actor m.Actor, op, id string,
) (*rules.CreationRecord, error) {
	var record *rules.CreationRecord
	err := s.withAccess(ctx, actor, func(tx *gorm.DB) error {
		if err := lockCreation(tx, id); err != nil {
			return err
		}
		var project dbm.MemoryProject
		query := tx.Where(constant.MemoryByCreationRequest, actor.UserID, id)
		switch op {
		case constant.MemoryOperationProject:
			err := query.Take(&project).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			record = &rules.CreationRecord{ID: project.Name, Version: project.CreatedVersion}
		case constant.MemoryOperationEntry:
			var entry dbm.ProjectMemory
			err := query.Select(constant.MemoryReceiptColumns).Take(&entry).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if entry.DeletedAt != 0 {
				record = &rules.CreationRecord{Deleted: true}
				return nil
			}
			if err := tx.Where(constant.MemoryProjectByOwnerAndID, entry.ProjectID, actor.UserID).Take(&project).Error; err != nil {
				return err
			}
			record = &rules.CreationRecord{ID: entryID(entry.ID), Version: constant.MemoryInitialEntryVersion}
		default:
			return ierr.ErrBadRequest
		}
		record.Project = project.Name
		record.Deleted = project.DeletedAt != 0
		return nil
	})
	return record, err
}
