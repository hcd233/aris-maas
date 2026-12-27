package memory_test

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hcd233/aris-mass/internal/common/enum"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	"github.com/hcd233/aris-mass/internal/infrastructure/database"
	"github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	repo "github.com/hcd233/aris-mass/internal/infrastructure/repository"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func openDB(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(t, e)
	pool, e := db.DB()
	must(t, e)
	t.Cleanup(func() { pool.Close() })
	return db
}

func databaseFor(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("ARIS_MEMORY_TEST_DSN")
	if dsn == "" {
		t.Skip("set ARIS_MEMORY_TEST_DSN to a local test database")
	}
	schema := "mem_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	root := openDB(t, dsn)
	// pg_trgm 是数据库级扩展，不能被某个并行测试的 DROP SCHEMA CASCADE 删除。
	must(t, root.Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('aris_memory_test_extensions'))").Error; e != nil {
			return e
		}
		return tx.Exec("CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public").Error
	}))
	must(t, root.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { root.Exec("DROP SCHEMA " + schema + " CASCADE") })
	db := openDB(t, dsn+" search_path="+schema+",public")
	must(t, database.AutoMigrate(t.Context(), db))
	return db
}

func actor(t *testing.T, db *gorm.DB, access enum.MemoryAccess) m.Actor {
	t.Helper()
	k := uuid.NewString()
	u := model.User{Name: k, GithubBindID: k, GoogleBindID: k, Permission: enum.PermissionUser}
	must(t, db.Create(&u).Error)
	key := model.ProxyAPIKey{UserID: u.ID, Key: k, Name: "test", MemoryAccess: access}
	must(t, db.Create(&key).Error)
	return m.Actor{UserID: u.ID, KeyID: key.ID}
}

func TestMemoryMigration(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	a := actor(t, db, "")
	must(t, database.AutoMigrate(t.Context(), db))
	s := repo.NewMemoryStore(db)
	id, e := s.Identity(t.Context(), a)
	must(t, e)
	if id.MemoryAccess != "off" {
		t.Fatal(id)
	}
}

func TestMemoryAccess(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	s := repo.NewMemoryStore(db)
	a := actor(t, db, "write")
	b := actor(t, db, "read")
	for _, bad := range []m.Actor{{}, {UserID: b.UserID, KeyID: a.KeyID}} {
		if _, e := s.Identity(t.Context(), bad); e == nil {
			t.Fatal(bad)
		}
	}
	for _, role := range []string{"pending", "demo"} {
		must(t, db.Model(&model.User{}).Where("id=?", a.UserID).Update("permission", role).Error)
		if _, e := s.Identity(t.Context(), a); e == nil {
			t.Fatal(role)
		}
	}
	must(t, db.Model(&model.ProxyAPIKey{}).Where("id=?", b.KeyID).Update("deleted_at", 1).Error)
	if _, e := s.Identity(t.Context(), b); e == nil {
		t.Fatal("revoked")
	}
}
