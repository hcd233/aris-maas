package repository

import (
	"context"
	"math"
	"time"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/filter"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/model"
	"github.com/hcd233/aris-maas/internal/util"
)

// applyAuditKeyword 将应用层指定列的匹配条件放在同一组内，避免 OR 绕过权限和时间范围。
func applyAuditKeyword(db *gorm.DB, query string, fields []string) *gorm.DB {
	if query == "" {
		return db
	}
	fields = lo.Without(fields, "")
	if len(fields) == 0 {
		return db
	}
	like := "%" + util.EscapeLikePattern(query) + "%"
	match := db.Session(&gorm.Session{NewDB: true}).Where(fields[0]+constant.SqlLikeEscapeSuffix, like)
	for _, field := range fields[1:] {
		match = match.Or(field+constant.SqlLikeEscapeSuffix, like)
	}
	return db.Where(match)
}

// auditOffset 在乘法之前检查范围。缓存的总数可能滞后，不能用它隐藏刚发生的调用。
func auditOffset(page, size int) (int, bool) {
	if page < 1 || size < 1 || page-1 > math.MaxInt/size {
		return 0, false
	}
	return (page - 1) * size, true
}

// applyAuditSort 用唯一键固定同值记录和未指定排序时的次序。
func applyAuditSort(db *gorm.DB, sort enum.Sort, sortField string) *gorm.DB {
	field := util.SafeSortField(sortField)
	if sort != "" && field != "" {
		db = db.Order(clause.OrderByColumn{Column: clause.Column{Table: clause.CurrentTable, Name: field}, Desc: sort == enum.SortDesc})
		if field == constant.FieldID {
			return db
		}
	}
	return db.Order(clause.OrderByColumn{Column: clause.Column{Table: clause.CurrentTable, Name: constant.FieldID}, Desc: true})
}

const (
	cronAuditFilterErrMsg = "build filter SQL"
	cronAuditCountErrMsg  = "count cron call audits"
	cronAuditFindErrMsg   = "paginate cron call audits"
	demoAuditFilterErrMsg = "build demo access audit filter SQL"
	demoAuditCountErrMsg  = "count demo access audits"
	demoAuditFindErrMsg   = "paginate demo access audits"
)

// auditPageSpec 描述审计分页查询的静态列、条件模板、filter 字段映射与错误文案差异。
type auditPageSpec struct {
	selectFields []string // 为空时不调用 Select
	baseWhere    string
	timeGTECond  string
	timeLTECond  string
	filterFields map[string]filter.FieldConfig
	filterErrMsg string
	countErrMsg  string
	findErrMsg   string
}

func applyAuditFilterExp(db *gorm.DB, filterExp string, fieldConfigs map[string]filter.FieldConfig) (*gorm.DB, error) {
	if filterExp == "" {
		return db, nil
	}
	filters, err := filter.Parse(filterExp)
	if err != nil {
		return nil, err
	}
	if len(filters) == 0 {
		return db, nil
	}
	filterSQL, filterArgs, err := filter.ToSQL(filters, fieldConfigs)
	if err != nil {
		return nil, err
	}
	if filterSQL != "" {
		db = db.Where(filterSQL, filterArgs...)
	}
	return db, nil
}

// paginateAuditRows 分页查询审计行并映射为视图，Count 在 offset 提前返回之前执行。
func paginateAuditRows[T any, V any](
	ctx context.Context,
	db *gorm.DB,
	param model.CommonParam,
	startTime, endTime time.Time,
	filterExp string,
	spec auditPageSpec,
	mapView func(*T) *V,
) ([]*V, *model.PageInfo, error) {
	if param.Page < 1 {
		param.Page = 1
	}
	if param.PageSize < 1 {
		param.PageSize = 20
	}

	var row T
	sql := db.WithContext(ctx).Model(&row)
	if len(spec.selectFields) > 0 {
		sql = sql.Select(spec.selectFields)
	}
	sql = sql.Where(spec.baseWhere)

	if !startTime.IsZero() {
		sql = sql.Where(spec.timeGTECond, startTime)
	}
	if !endTime.IsZero() {
		sql = sql.Where(spec.timeLTECond, endTime)
	}

	sql, filterErr := applyAuditFilterExp(sql, filterExp, spec.filterFields)
	if filterErr != nil {
		return nil, nil, ierr.Wrap(ierr.ErrDBQuery, filterErr, spec.filterErrMsg)
	}
	sql = applyAuditKeyword(sql, param.Query, param.QueryFields)

	pageInfo := &model.PageInfo{Page: param.Page, PageSize: param.PageSize}
	if err := sql.Count(&pageInfo.Total).Error; err != nil {
		return nil, nil, ierr.Wrap(ierr.ErrDBQuery, err, spec.countErrMsg)
	}

	offset, ok := auditOffset(param.Page, param.PageSize)
	if !ok || int64(offset) >= pageInfo.Total {
		return []*V{}, pageInfo, nil
	}
	sql = applyAuditSort(sql, param.Sort, param.SortField)
	var records []*T
	if err := sql.Limit(param.PageSize).Offset(offset).Find(&records).Error; err != nil {
		return nil, nil, ierr.Wrap(ierr.ErrDBQuery, err, spec.findErrMsg)
	}

	views := lo.Map(records, func(rec *T, _ int) *V {
		return mapView(rec)
	})
	return views, pageInfo, nil
}
