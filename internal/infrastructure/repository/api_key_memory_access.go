package repository

import (
	"context"

	"github.com/hcd233/aris-mass/internal/application/apikey/port"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	dbm "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

type accessWriter struct{ db *gorm.DB }

func NewMemoryAccessWriter(db *gorm.DB) port.MemoryAccessWriter { return &accessWriter{db} }
func (w *accessWriter) SetMemoryAccess(ctx context.Context, owner, id uint, access enum.MemoryAccess) error {
	if owner == 0 || id == 0 || !access.Valid() {
		return ierr.ErrBadRequest
	}
	r := w.db.WithContext(ctx).Model(&dbm.ProxyAPIKey{}).Where(activeUserKey, id, owner).Update(memoryAccessField, access)
	if r.Error != nil {
		return ierr.Wrap(ierr.ErrDBUpdate, r.Error, "set memory access")
	}
	if r.RowsAffected != 1 {
		return ierr.ErrDataNotExists
	}
	return nil
}
