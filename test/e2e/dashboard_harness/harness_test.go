// Package dashboard_harness 在指定的本地 PostgreSQL 中用事务临时表验证真实聚合 SQL。
package dashboard_harness

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/hcd233/aris-maas/internal/application/session/port"
	"github.com/hcd233/aris-maas/internal/application/session/query"
	"github.com/hcd233/aris-maas/internal/domain/modelcall"
	"github.com/hcd233/aris-maas/internal/infrastructure/cache"
	"github.com/hcd233/aris-maas/internal/infrastructure/repository"
)

func newTestTx(t *testing.T) *gorm.DB {
	t.Helper()
	port := os.Getenv("ARIS_TEST_POSTGRES_PORT")
	if port == "" {
		t.Skip("set ARIS_TEST_POSTGRES_PORT for a local test database")
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  "host=127.0.0.1 user=postgres dbname=postgres sslmode=disable timezone=UTC port=" + port,
		PreferSimpleProtocol: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	tx := db.WithContext(t.Context()).Begin()
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

func TestSessionSummaryPreviews(t *testing.T) {
	t.Parallel()
	tx := newTestTx(t)
	fixture, err := os.ReadFile("fixtures/session_summaries.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(string(fixture)).Error; err != nil {
		t.Fatal(err)
	}
	repo := repository.NewSessionReadRepository(tx, nil)
	list := query.NewListSessionsByUserHandler(repo, nil, nil)
	rows, _, err := list.Handle(t.Context(), port.ListSessionsByUserQuery{
		IsAdmin: true, SortField: "id", Sort: "asc",
	})
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("问", 255) + "🚀"
	want := []string{prefix, prefix, " 保留空白 ", "", ""}
	if len(rows) != len(want) {
		t.Fatalf("got %d sessions, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		if row.Summary != want[i] {
			t.Errorf("session %d summary mismatch, got %d bytes", row.ID, len(row.Summary))
		}
	}
	previews, err := repo.FindQuestionPreviews(t.Context(), []uint{1})
	if err != nil || len(previews) != 1 || previews[0].Preview != strings.Repeat("问", 100) {
		t.Fatalf("question preview changed, err = %v", err)
	}
}

func TestDashboardHarnessAggregation(t *testing.T) {
	t.Parallel()
	tx := newTestTx(t)
	schema, err := os.ReadFile("fixtures/input.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(string(schema)).Error; err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer rdb.Close()
	repo := repository.NewDashboardRepository(tx, cache.NewReadCache(rdb))
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 3)
	read := func(ids []uint, rules string) []*modelcall.DashboardHarnessRow {
		t.Helper()
		rows, err := repo.QueryHarnessEvaluation(t.Context(), ids, start, end, rules)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	// 输入段的调用数依次为 4、0、1、1；回传 [b,a] 有序无关，[b,b] 不是 [a,b]。
	want := modelcall.DashboardHarnessRow{
		Name: "Pi", Sessions: 2, Segments: 4, ToolSessions: 2, ToolSegments: 3,
		ToolCalls: 6, Batches: 4, MultiCallBatches: 2, P50: 1, P90: 4,
		ConsecutiveRepeats: 1, CountMismatchBatches: 1, IDMismatchBatches: 1,
	}
	if rows := read([]uint{11}, "v1"); len(rows) != 1 || *rows[0] != want {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
	if rows := read(nil, "v1"); len(rows) != 2 || rows[1].Name != "Other" || rows[1].ToolCalls != 0 {
		t.Fatalf("unexpected admin scope: %+v", rows)
	}
	if rows := read([]uint{12}, "v1"); len(rows) != 1 || rows[0].Name != "Other" || rows[0].P90 != 0 {
		t.Fatalf("unexpected second user: %+v", rows)
	}
	// 两个用例复用当前连接的临时表，必须在事务回滚前完成。
	if rows := read([]uint{13}, "v1"); len(rows) != 1 || rows[0].CountMismatchBatches != 0 || rows[0].IDMismatchBatches != 2 {
		t.Errorf("expected two equal-count ID mismatches: %+v", rows)
	}
	if rows := read([]uint{14}, "v1"); len(rows) != 1 || rows[0].Sessions != 1 || rows[0].Segments != 1 || rows[0].P50 != 0 {
		t.Errorf("expected only one answered zero-call segment: %+v", rows)
	}
	if rows := read([]uint{15}, "v1"); len(rows) != 1 || rows[0].Segments != 2 || rows[0].CountMismatchBatches != 0 || rows[0].IDMismatchBatches != 0 {
		t.Errorf("mixed tool results should match the same batch: %+v", rows)
	}
	if rows := read([]uint{16}, "v1"); len(rows) != 1 || rows[0].Segments != 2 || rows[0].CountMismatchBatches != 1 {
		t.Errorf("a new question must end the previous batch: %+v", rows)
	}
	// 旧会话的提问索引可能包含工具回执上下文，预览时仍应排除。
	previews, err := repository.NewSessionReadRepository(tx, nil).FindQuestionPreviews(t.Context(), []uint{1, 4, 10})
	if err != nil || len(previews) != 1 || previews[0].ID != 1 {
		t.Fatalf("question previews = %+v, err = %v", previews, err)
	}
	// 同一条消息跨会话复用，软删或缺失的消息使整条会话失效。连续提问不跨会话。
	if err := tx.Exec("UPDATE pg_temp.messages SET deleted_at = 1 WHERE id = 6").Error; err != nil {
		t.Fatal(err)
	}
	if rows := read([]uint{11}, "deleted"); len(rows) != 1 || rows[0].Sessions != 1 || rows[0].Segments != 2 || rows[0].ToolCalls != 4 {
		t.Fatalf("unexpected incomplete session aggregation: %+v", rows)
	}
	if err := tx.Exec("UPDATE pg_temp.agent_harness_rules SET name = 'new' WHERE pattern = 'pi/'").Error; err != nil {
		t.Fatal(err)
	}
	if rows := read([]uint{11}, "v2"); len(rows) != 1 || rows[0].Name != "new" {
		t.Fatalf("stale rule classification: %+v", rows)
	}
}
