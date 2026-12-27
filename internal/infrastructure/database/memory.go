package database

import (
	"context"

	"github.com/hcd233/aris-mass/internal/common/ierr"
	"gorm.io/gorm"
)

func migrateMemory(ctx context.Context, db *gorm.DB) error {
	for _, sql := range []string{
		createProjectVersion,
		createActiveProjectNameIndex,
		createProjectOwnerIndex,
		createProjectRequestIndex,
		createEntryRequestIndex,
		createDirectoryIndex,
		`DO $$ BEGIN ALTER TABLE project_memories ADD CONSTRAINT memory_owner_fk FOREIGN KEY (user_id, project_id) REFERENCES memory_projects(user_id,id); EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
	} {
		if e := db.WithContext(ctx).Exec(sql).Error; e != nil {
			return ierr.Wrap(ierr.ErrDBMigrate, e, "migrate memory")
		}
	}
	return nil
}
