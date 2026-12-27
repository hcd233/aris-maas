package memory_test

import (
	"errors"
	"testing"

	"github.com/hcd233/aris-mass/internal/common/ierr"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	"github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	repo "github.com/hcd233/aris-mass/internal/infrastructure/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMemoryKeyOwnership(t *testing.T) {
	t.Parallel()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(t, err)
	pool, err := db.DB()
	must(t, err)
	t.Cleanup(func() { pool.Close() })
	must(t, db.AutoMigrate(&model.User{}, &model.ProxyAPIKey{}, &model.UserPreference{}))

	s := repo.NewMemoryStore(db)
	a, b := actor(t, db), actor(t, db)
	ctx := t.Context()
	_, err = s.PutPreference(ctx, a, "中文", 0)
	must(t, err)
	pref, err := s.GetPreference(ctx, a)
	must(t, err)
	if pref.Body != "中文" {
		t.Fatal(pref)
	}
	must(t, db.Model(&model.User{}).Where("id = ?", b.UserID).Update("permission", "admin").Error)
	other, err := s.GetPreference(ctx, b)
	must(t, err)
	if other.Body != "" {
		t.Fatal("admin read another user's preference")
	}
	denied := func(who m.Actor) {
		t.Helper()
		if _, err := s.GetPreference(ctx, who); !errors.Is(err, ierr.ErrNoPermission) {
			t.Fatalf("unexpected read result: %v", err)
		}
		if _, err := s.ClearPreference(ctx, who, pref.Version); !errors.Is(err, ierr.ErrNoPermission) {
			t.Fatalf("unexpected write result: %v", err)
		}
	}
	denied(m.Actor{UserID: a.UserID, KeyID: b.KeyID})
	must(t, db.Model(&model.ProxyAPIKey{}).Where("id = ?", a.KeyID).Update("deleted_at", 1).Error)
	denied(a)
	for _, role := range []string{"pending", "demo"} {
		must(t, db.Model(&model.User{}).Where("id = ?", b.UserID).Update("permission", role).Error)
		denied(b)
	}
}
