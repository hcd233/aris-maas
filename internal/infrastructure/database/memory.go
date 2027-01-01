package database

import (
	"context"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"gorm.io/gorm"
)

func migrateMemory(ctx context.Context, db *gorm.DB) error {
	for _, sql := range []string{
		constant.MemoryCreateProjectVersion,
		constant.MemoryCreateActiveProjectNameIndex,
		constant.MemoryCreateProjectOwnerIndex,
		constant.MemoryCreateProjectRequestIndex,
		constant.MemoryCreateEntryRequestIndex,
		constant.MemoryCreateDirectoryIndex,
		`DO $$ BEGIN ALTER TABLE project_memories ADD CONSTRAINT memory_owner_fk FOREIGN KEY (user_id, project_id) REFERENCES memory_projects(user_id,id); EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
	} {
		if e := db.WithContext(ctx).Exec(sql).Error; e != nil {
			return ierr.Wrap(ierr.ErrDBMigrate, e, "migrate memory")
		}
	}
	return nil
}
