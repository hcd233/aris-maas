package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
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
	return tx.Exec(lockCreationRequest, id).Error
}

func (s *memoryStore) Creation(ctx context.Context, a m.Actor, op, name, id string) (r m.Receipt, err error) {
	if name == "" {
		return r, ierr.ErrBadRequest
	}
	err = s.withAccess(ctx, a, enum.MemoryWrite, func(tx *gorm.DB) error {
		if e := lockCreation(tx, id); e != nil {
			return e
		}
		var p dbm.MemoryProject
		q := tx.Where(byCreationRequest, a.UserID, id)
		switch op {
		case projectOperation:
			e := q.Take(&p).Error
			if errors.Is(e, gorm.ErrRecordNotFound) {
				r.State = stateAbsent
				return nil
			}
			if e != nil {
				return e
			}
			r.ID, r.Version = p.Name, p.CreatedVersion
		case memoryOperation:
			var x dbm.ProjectMemory
			e := q.Select(receiptColumns).Take(&x).Error
			if errors.Is(e, gorm.ErrRecordNotFound) {
				r.State = stateAbsent
				return nil
			}
			if e != nil {
				return e
			}
			if x.DeletedAt != 0 {
				r.State = stateDeleted
				return nil
			}
			if e := tx.Where(projectByOwnerAndID, x.ProjectID, a.UserID).Take(&p).Error; e != nil {
				return e
			}
			r.ID, r.Version = entryID(x.ID), initialEntryVersion
		default:
			return ierr.ErrBadRequest
		}
		switch {
		case p.DeletedAt != 0:
			r = m.Receipt{State: stateDeleted}
		case p.Name != name:
			r = m.Receipt{State: stateRenamed}
		default:
			r.State = stateCreated
		}
		return nil
	})
	return
}
