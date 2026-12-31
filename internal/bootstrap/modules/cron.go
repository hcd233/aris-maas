package modules

import (
	"context"

	cronauditport "github.com/hcd233/aris-maas/internal/application/cronaudit/port"
	cronmgmtport "github.com/hcd233/aris-maas/internal/application/cronmgmt/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/cron"
	"github.com/hcd233/aris-maas/internal/domain/conversation"
	"github.com/hcd233/aris-maas/internal/infrastructure/pool"
	"github.com/hcd233/aris-maas/internal/infrastructure/repository"
	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

var CronModule = fx.Module(constant.DigNameCronModule,
	fx.Provide(
		repository.NewThinkExtractRepository,
		NewCronManager,
		NewCronEntries,
	),
)

func NewCronManager(db *gorm.DB, poolManager *pool.PoolManager, cache *redis.Client, thinkRepo conversation.ThinkExtractRepository) *cron.CronManager {
	m := cron.NewCronManager(cron.CronDeps{
		DB:          db,
		PoolManager: poolManager,
		Cache:       cache,
		ThinkRepo:   thinkRepo,
	})
	m.StartListener(context.Background())
	return m
}

func NewCronEntries(db *gorm.DB, poolManager *pool.PoolManager, cache *redis.Client, thinkRepo conversation.ThinkExtractRepository, cronJobRepo cronmgmtport.CronJobRepository, cronCallAuditRepo cronauditport.CronCallAuditRepository, manager *cron.CronManager) []cron.Cron {
	return cron.InitCronJobs(context.Background(), db, poolManager, cache, thinkRepo, cronJobRepo, cronCallAuditRepo, manager)
}
