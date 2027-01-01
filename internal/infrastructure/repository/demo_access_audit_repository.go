package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	demoauditport "github.com/hcd233/aris-maas/internal/application/demoaccessaudit/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/filter"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/model"
	dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"github.com/hcd233/aris-maas/internal/util"
)

type demoAccessAuditRepository struct {
	db *gorm.DB
}

// NewDemoAccessAuditRepository 构造 DemoAccessAudit 仓储
func NewDemoAccessAuditRepository(db *gorm.DB) demoauditport.DemoAccessAuditRepository {
	return &demoAccessAuditRepository{db: db}
}

// Save 保存 Demo 访问审计记录
func (r *demoAccessAuditRepository) Save(ctx context.Context, view *demoauditport.DemoAccessAuditView) error {
	record := &dbmodel.DemoAccessAudit{
		Action:    view.Action,
		Module:    view.Module,
		Path:      view.Path,
		IP:        view.IP,
		UserAgent: view.UserAgent,
		Reason:    view.Reason,
	}
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		return ierr.Wrap(ierr.ErrDBCreate, err, "create demo access audit")
	}
	view.ID = record.ID
	return nil
}

var demoAuditPageSpec = auditPageSpec{
	baseWhere:   constant.DBConditionDeletedAtZero,
	timeGTECond: constant.WhereCreatedAtGTE,
	timeLTECond: constant.WhereCreatedAtLTE,
	filterFields: map[string]filter.FieldConfig{
		constant.DemoAccessAuditFilterFieldAction: {SQLColumn: constant.FieldAction},
		constant.DemoAccessAuditFilterFieldModule: {SQLColumn: constant.FieldModule},
	},
	filterErrMsg: constant.DemoAuditFilterErrMsg,
	countErrMsg:  constant.DemoAuditCountErrMsg,
	findErrMsg:   constant.DemoAuditFindErrMsg,
}

// List 分页列出 Demo 访问审计记录
func (r *demoAccessAuditRepository) List(ctx context.Context, param model.CommonParam, startTime, endTime time.Time, filterExp string) ([]*demoauditport.DemoAccessAuditView, *model.PageInfo, error) {
	return paginateAuditRows[dbmodel.DemoAccessAudit, demoauditport.DemoAccessAuditView](
		ctx, r.db, param, startTime, endTime, filterExp, demoAuditPageSpec,
		func(rec *dbmodel.DemoAccessAudit) *demoauditport.DemoAccessAuditView {
			return &demoauditport.DemoAccessAuditView{
				ID:        rec.ID,
				Action:    rec.Action,
				Module:    rec.Module,
				Path:      rec.Path,
				IP:        rec.IP,
				UserAgent: rec.UserAgent,
				Reason:    rec.Reason,
				CreatedAt: rec.CreatedAt,
			}
		},
	)
}

// ListDistinctActions 列出 distinct action
func (r *demoAccessAuditRepository) ListDistinctActions(ctx context.Context, keyword string, startTime, endTime time.Time) ([]string, error) {
	query := r.db.WithContext(ctx).Model(&dbmodel.DemoAccessAudit{}).
		Distinct(constant.FieldAction).
		Where(constant.DBConditionDeletedAtZero)
	if !startTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtLTE, endTime)
	}
	if keyword != "" {
		query = query.Where(constant.DemoAuditDistinctWhereAction, "%"+util.EscapeLikePattern(keyword)+"%")
	}
	var values []string
	if err := query.Order(constant.FieldAction + " ASC").Limit(constant.CronAuditDistinctLimit).Scan(&values).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "list distinct demo access audit actions")
	}
	return values, nil
}

// ListDistinctModules 列出 distinct module
func (r *demoAccessAuditRepository) ListDistinctModules(ctx context.Context, keyword string, startTime, endTime time.Time) ([]string, error) {
	query := r.db.WithContext(ctx).Model(&dbmodel.DemoAccessAudit{}).
		Distinct(constant.FieldModule).
		Where(constant.DBConditionDeletedAtZero)
	if !startTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtLTE, endTime)
	}
	if keyword != "" {
		query = query.Where(constant.DemoAuditDistinctWhereModule, "%"+util.EscapeLikePattern(keyword)+"%")
	}
	var values []string
	if err := query.Order(constant.FieldModule + " ASC").Limit(constant.CronAuditDistinctLimit).Scan(&values).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "list distinct demo access audit modules")
	}
	return values, nil
}
