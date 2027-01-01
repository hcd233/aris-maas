package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/samber/lo"
	"github.com/samber/mo"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/filter"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/model"
	"github.com/hcd233/aris-maas/internal/domain/session"
	"github.com/hcd233/aris-maas/internal/infrastructure/cache"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/dao"
	dbmodel "github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"github.com/hcd233/aris-maas/internal/logger"
	"github.com/hcd233/aris-maas/internal/util"
)

// ==================== CQRS 读模型实现 ====================

// sessionReadRepository SessionReadRepository 的 GORM 实现
type sessionReadRepository struct {
	db         *gorm.DB
	sessionDAO *dao.SessionDAO
	messageDAO *dao.MessageDAO
	toolDAO    *dao.ToolDAO
	cache      *cache.ReadCache
}

// NewSessionReadRepository 构造只读仓储
//
//   - rc：keyword 命中集读缓存；nil 时退化为无缓存直查
func NewSessionReadRepository(db *gorm.DB, rc *cache.ReadCache) session.SessionReadRepository {
	return &sessionReadRepository{
		db:         db,
		sessionDAO: dao.GetSessionDAO(),
		messageDAO: dao.GetMessageDAO(),
		toolDAO:    dao.GetToolDAO(),
		cache:      rc,
	}
}

// sessionSummaryRow session 列表查询的扁平行模型。
//
// MessageCount / ToolCount 从 message_ids / tool_ids 实时计算（不物化冗余列）。
// total 由独立 COUNT(*) 查询产出，行模型不再携带窗口函数别名
// （perf/session-list-split-count-2026-10-23）。
type sessionSummaryRow struct {
	ID           uint      `gorm:"column:id"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
	Score        *int      `gorm:"column:score"`
	MessageCount int       `gorm:"column:message_count"`
	ToolCount    int       `gorm:"column:tool_count"`
	Questions    []uint    `gorm:"column:questions;serializer:json"`
	ModelIDs     []string  `gorm:"column:model_ids;serializer:json"`
	ClientUA     string    `gorm:"column:client_ua"`
}

// FormatBigIntArray 把 id 集合序列化为 PG bigint[] 字面量（"{1,2,3}"）
//
// 纯数字拼接，无 SQL 注入面；供 SessionKeywordFilterSQL 的 = ANY(?::bigint[]) 使用。
//
// ponytail: 无命中上限保护，user 消息超数十万行时再考虑分页/降级/FTS，
// upgrade path: 分区表 + tsvector 或命中集分页传递。
func FormatBigIntArray(ids []uint) string {
	return "{" + strings.Join(lo.Map(ids, func(id uint, _ int) string {
		return strconv.FormatUint(uint64(id), 10)
	}), ",") + "}"
}

// keywordMessageIDs 两段式第一段：keyword → 用户消息 id 集合（带读缓存）
//
// 命中为空时返回 nil（GetOrLoad 的 mo.None 空值标记防穿透，短 TTL 自愈）。
func (r *sessionReadRepository) keywordMessageIDs(ctx context.Context, keyword string) ([]uint, error) {
	key := fmt.Sprintf(constant.ReadCacheKeywordIDsKeyTemplate, util.KeywordCacheKeyFragment(keyword))
	opt, err := cache.GetOrLoadWithTTL(ctx, r.cache, key,
		constant.ReadCacheKeywordIDsTTL, constant.ReadCacheKeywordIDsTTLJitter,
		func(loadCtx context.Context) (mo.Option[[]uint], error) {
			var ids []uint
			pattern := util.KeywordLikePattern(keyword)
			// 三个占位符：粗筛（content JSON 文本，走 trigram 索引）+ 精筛（parts 的 text 字段）+ 命中数上限
			if err := r.db.WithContext(loadCtx).Raw(constant.SessionKeywordMatchIDsSQL, pattern, pattern, constant.SessionKeywordMatchIDsLimit).Scan(&ids).Error; err != nil {
				return mo.None[[]uint](), ierr.Wrap(ierr.ErrDBQuery, err, "match keyword message ids")
			}
			if len(ids) >= constant.SessionKeywordMatchIDsLimit {
				// 命中集被上限截断意味着结果不完整，必须报错而不是静默返回部分会话。
				return mo.None[[]uint](), ierr.New(ierr.ErrValidation, "keyword matches too many messages, narrow the search")
			}
			if len(ids) == 0 {
				return mo.None[[]uint](), nil
			}
			return mo.Some(ids), nil
		})
	if err != nil {
		return nil, err
	}
	ids, _ := opt.Get()
	return ids, nil
}

// applyKeywordFilter 注入 keyword 过滤条件
//
// ok=false 表示关键词命中为空，调用方直接返回空页（短路，不执行第二段查询）。
//
// 安全前提：第一段命中集（keywordMessageIDs）跨租户共享——缓存 key 无 scope 维度，
// 且 SQL 不带 owner 条件扫全表 messages。数据隔离完全由第二段所在查询自身的
// owner/权限条件收敛（如 ListSessionsByOwnerIDs 的 api_key_id IN ?）。
// 新增调用方必须自带 owner 过滤，否则会把他人 session 泄漏进结果集。
func (r *sessionReadRepository) applyKeywordFilter(ctx context.Context, sql *gorm.DB, keyword string) (*gorm.DB, bool, error) {
	ids, err := r.keywordMessageIDs(ctx, keyword)
	if err != nil {
		return nil, false, err
	}
	if len(ids) == 0 {
		return nil, false, nil
	}
	return sql.Where(constant.SessionKeywordFilterSQL, FormatBigIntArray(ids)), true, nil
}

func (r *sessionReadRepository) ListAllSessions(ctx context.Context, param model.CommonParam, startTime, endTime time.Time, keyword string, criteria *filter.FilterCriteria) ([]*session.SessionSummaryProjection, *model.PageInfo, error) {
	db := r.db.WithContext(ctx)
	if param.Page < 1 {
		param.Page = 1
	}
	if param.PageSize < 1 {
		param.PageSize = 20
	}

	base := db.Model(&dbmodel.Session{}).Where(constant.DBConditionDeletedAtZero)

	if !startTime.IsZero() {
		base = base.Where(constant.FieldCreatedAt+" >= ?", startTime)
	}
	if !endTime.IsZero() {
		base = base.Where(constant.FieldCreatedAt+" <= ?", endTime)
	}
	if param.Sort != "" && param.SortField != "" {
		param.SortField = util.SafeSortField(param.SortField)
	}
	if keyword != "" {
		filtered, ok, err := r.applyKeywordFilter(ctx, base, keyword)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return []*session.SessionSummaryProjection{}, &model.PageInfo{Page: param.Page, PageSize: param.PageSize}, nil
		}
		base = filtered
	}

	// 注入 filter 条件
	if criteria != nil && len(criteria.Filters) > 0 {
		filterSQL, filterArgs, err := filter.ToSQL(criteria.Filters, criteria.FieldConfigs)
		if err != nil {
			return nil, nil, ierr.Wrap(ierr.ErrDBQuery, err, "build filter SQL")
		}
		if filterSQL != "" {
			base = base.Where(filterSQL, filterArgs...)
		}
	}

	return r.paginateSessions(base, param)
}

func (r *sessionReadRepository) ListSessionsByOwnerIDs(ctx context.Context, ownerIDs []uint, param model.CommonParam, startTime, endTime time.Time, keyword string, criteria *filter.FilterCriteria) ([]*session.SessionSummaryProjection, *model.PageInfo, error) {
	db := r.db.WithContext(ctx)
	if param.Page < 1 {
		param.Page = 1
	}
	if param.PageSize < 1 {
		param.PageSize = 20
	}

	base := db.Model(&dbmodel.Session{}).Where(constant.DBConditionDeletedAtZero)
	base = base.Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldAPIKeyID), ownerIDs)

	if param.Sort != "" && param.SortField != "" {
		param.SortField = util.SafeSortField(param.SortField)
	}

	base, ok, err := r.applySessionListFilters(ctx, base, startTime, endTime, keyword, criteria)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return []*session.SessionSummaryProjection{}, &model.PageInfo{Page: param.Page, PageSize: param.PageSize}, nil
	}

	return r.paginateSessions(base, param)
}

// applySessionListFilters 叠加列表筛选（时间范围 / keyword / filter DSL）。
//
// 作用域条件（owner IDs 或 demo 抽样 IDs）由调用方先行注入；ok=false 表示
// keyword 命中为空集，调用方应直接返回空页，避免退化成全量查询。
func (r *sessionReadRepository) applySessionListFilters(ctx context.Context, base *gorm.DB, startTime, endTime time.Time, keyword string, criteria *filter.FilterCriteria) (*gorm.DB, bool, error) {
	if !startTime.IsZero() {
		base = base.Where(constant.FieldCreatedAt+" >= ?", startTime)
	}
	if !endTime.IsZero() {
		base = base.Where(constant.FieldCreatedAt+" <= ?", endTime)
	}
	if keyword != "" {
		filtered, ok, err := r.applyKeywordFilter(ctx, base, keyword)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return nil, false, nil
		}
		base = filtered
	}

	if criteria != nil && len(criteria.Filters) > 0 {
		filterSQL, filterArgs, err := filter.ToSQL(criteria.Filters, criteria.FieldConfigs)
		if err != nil {
			// 用户输入导致的筛选错误（如 harness 传了多值）必须保留 400 语义，
			// 包装成 ErrDBQuery 会让前端看到 10000 Internal Error。
			if errors.Is(err, ierr.ErrValidation) {
				return nil, false, err
			}
			return nil, false, ierr.Wrap(ierr.ErrDBQuery, err, "build filter SQL")
		}
		if filterSQL != "" {
			base = base.Where(filterSQL, filterArgs...)
		}
	}
	return base, true, nil
}

func (r *sessionReadRepository) ListSessionsByIDs(ctx context.Context, ids []uint, param model.CommonParam, startTime, endTime time.Time, keyword string, criteria *filter.FilterCriteria) ([]*session.SessionSummaryProjection, *model.PageInfo, error) {
	if len(ids) == 0 {
		return []*session.SessionSummaryProjection{}, &model.PageInfo{Page: param.Page, PageSize: param.PageSize, Total: 0}, nil
	}
	db := r.db.WithContext(ctx)
	if param.Page < 1 {
		param.Page = 1
	}
	if param.PageSize < 1 {
		param.PageSize = 20
	}

	base := db.Model(&dbmodel.Session{}).Where(constant.DBConditionDeletedAtZero)
	base = base.Where(constant.FieldID+" IN ?", ids)

	if param.Sort != "" && param.SortField != "" {
		param.SortField = util.SafeSortField(param.SortField)
	}

	base, ok, err := r.applySessionListFilters(ctx, base, startTime, endTime, keyword, criteria)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return []*session.SessionSummaryProjection{}, &model.PageInfo{Page: param.Page, PageSize: param.PageSize}, nil
	}

	return r.paginateSessions(base, param)
}

// paginateSessions 独立 COUNT(*) + 分页 SELECT。
//
// 必须拆成两条 SQL：COUNT(*) OVER () 会让 PG 在 LIMIT 之前对全部命中行求值
// jsonb_array_length（每行一次 TOAST 解压）再 top-N 排序——11K 会话表上实测
// 119.6ms；拆分后 COUNT 1.0ms（部分索引 index-only scan）+ 分页 4.1ms。
// 见 BENCHMARK §3.6 的 EXPLAIN 与 test/unit/session_list_split。
//
// base 必须已带全部 WHERE（含租户 scope / keyword / filter），且不得带
// Select / Order / Limit——排序与分页只作用于分页查询。
func (r *sessionReadRepository) paginateSessions(base *gorm.DB, param model.CommonParam) ([]*session.SessionSummaryProjection, *model.PageInfo, error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, nil, ierr.Wrap(ierr.ErrDBQuery, err, "count sessions")
	}

	pageQuery := base.Session(&gorm.Session{}).Select(constant.SessionSummarySelect)
	if param.Sort != "" && param.SortField != "" {
		pageQuery = pageQuery.Order(clause.OrderByColumn{Column: clause.Column{Name: param.SortField}, Desc: param.Sort == enum.SortDesc})
	}

	limit, offset := param.PageSize, (param.Page-1)*param.PageSize
	var rows []sessionSummaryRow
	if err := pageQuery.Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, nil, ierr.Wrap(ierr.ErrDBQuery, err, "paginate sessions")
	}

	// 只对已分页、已校验归属的首问批量取摘要。查询失败时仍可展示列表。
	ids := lo.FilterMap(rows, func(row sessionSummaryRow, _ int) (uint, bool) {
		if len(row.Questions) == 0 {
			return 0, false
		}
		return row.Questions[0], true
	})
	ctx := base.Statement.Context
	previews, err := r.findQuestionPreviews(
		ctx,
		lo.Uniq(ids),
		constant.SessionSummaryMaxLength,
		"",
	)
	if err != nil {
		logger.WithCtx(ctx).Warn("[SessionReadRepository] Failed to load session summaries", zap.Error(err))
	}
	summaries := lo.SliceToMap(previews, func(row session.QuestionPreviewProjection) (uint, string) {
		return row.ID, row.Preview
	})
	out := lo.Map(rows, func(row sessionSummaryRow, _ int) *session.SessionSummaryProjection {
		var summary string
		if len(row.Questions) > 0 {
			summary = summaries[row.Questions[0]]
		}
		return &session.SessionSummaryProjection{
			ID:           row.ID,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
			Summary:      summary,
			ModelIDs:     row.ModelIDs,
			Score:        row.Score,
			MessageCount: row.MessageCount,
			ToolCount:    row.ToolCount,
			ClientUA:     row.ClientUA,
		}
	})
	return out, &model.PageInfo{Page: param.Page, PageSize: param.PageSize, Total: total}, nil
}

// GetSessionDetail 查询 Session 详情（含 Message/Tool 投影）
func (r *sessionReadRepository) GetSessionDetail(ctx context.Context, id uint) (*session.SessionDetailProjection, error) {
	db := r.db.WithContext(ctx)

	sessionRecord, err := r.sessionDAO.Get(db, &dbmodel.Session{ID: id}, constant.SessionRepoFieldsReadDetail)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "get session detail")
	}

	uniqMsgIDs := lo.Uniq(sessionRecord.MessageIDs)
	uniqToolIDs := lo.Uniq(sessionRecord.ToolIDs)

	messages, err := r.messageDAO.BatchGetByField(db, constant.WhereFieldID, uniqMsgIDs, constant.MessageRepoFieldsDetail)
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "batch get messages")
	}

	tools, err := r.toolDAO.BatchGetByField(db, constant.WhereFieldID, uniqToolIDs, constant.ToolRepoFieldsDetail)
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "batch get tools")
	}

	detail := &session.SessionDetailProjection{
		ID:         sessionRecord.ID,
		APIKeyName: sessionRecord.APIKeyName,
		APIKeyID:   sessionRecord.APIKeyID,
		CreatedAt:  sessionRecord.CreatedAt,
		UpdatedAt:  sessionRecord.UpdatedAt,
		Metadata:   sessionRecord.Metadata,
		Score:      sessionRecord.Score,
		ScoredAt:   sessionRecord.ScoredAt,
		MessageIDs: sessionRecord.MessageIDs,
		ToolIDs:    sessionRecord.ToolIDs,
		ClientUA:   sessionRecord.ClientUA,
		Messages:   BuildOrderedMessageProjections(sessionRecord.MessageIDs, messages),
		Tools:      BuildOrderedToolProjections(sessionRecord.ToolIDs, tools),
	}
	return detail, nil
}

// FindMessagesByIDs 批量查询消息投影
func (r *sessionReadRepository) FindMessagesByIDs(ctx context.Context, ids []uint) ([]*session.MessageDetailProjection, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db := r.db.WithContext(ctx)
	records, err := r.messageDAO.BatchGetByField(db, constant.WhereFieldID, ids, constant.MessageRepoFieldsDetail)
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "batch get messages by ids")
	}
	out := lo.Map(records, func(m *dbmodel.Message, _ int) *session.MessageDetailProjection {
		return &session.MessageDetailProjection{
			ID:        m.ID,
			ModelID:   m.ModelID,
			Message:   m.Message,
			CreatedAt: m.CreatedAt,
		}
	})
	return out, nil
}

func (r *sessionReadRepository) FindQuestionPreviews(ctx context.Context, ids []uint) ([]session.QuestionPreviewProjection, error) {
	return r.findQuestionPreviews(
		ctx,
		ids,
		constant.SessionQuestionPreviewMaxLength,
		constant.SessionQuestionPreviewTrim,
	)
}

func (r *sessionReadRepository) findQuestionPreviews(
	ctx context.Context,
	ids []uint,
	limit int,
	trim string,
) ([]session.QuestionPreviewProjection, error) {
	out := []session.QuestionPreviewProjection{}
	if len(ids) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).
		Raw(
			constant.SessionQuestionPreviewSQL,
			trim,
			trim,
			limit,
			FormatBigIntArray(ids),
		).
		Scan(&out).Error
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "find question previews")
	}
	return out, nil
}

func (r *sessionReadRepository) FindToolsByIDs(ctx context.Context, ids []uint) ([]*session.ToolDetailProjection, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db := r.db.WithContext(ctx)
	records, err := r.toolDAO.BatchGetByField(db, constant.WhereFieldID, ids, constant.ToolRepoFieldsDetail)
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "batch get tools by ids")
	}
	out := lo.Map(records, func(t *dbmodel.Tool, _ int) *session.ToolDetailProjection {
		return &session.ToolDetailProjection{
			ID:        t.ID,
			Tool:      t.Tool,
			CreatedAt: t.CreatedAt,
		}
	})
	return out, nil
}

// SearchToolsByName 在会话工具范围内按名称搜索并分页（COUNT 与分页分离，同 paginateSessions）
func (r *sessionReadRepository) SearchToolsByName(ctx context.Context, ids []uint, keyword string, page, pageSize int) ([]*session.ToolDetailProjection, int64, error) {
	if len(ids) == 0 {
		return []*session.ToolDetailProjection{}, 0, nil
	}
	scope := FormatBigIntArray(ids)
	base := r.db.WithContext(ctx).Model(&dbmodel.Tool{}).
		Where(constant.DBConditionDeletedAtZero).
		Where(constant.ToolIDsAnyCondition, scope).
		Where(constant.ToolNameILikeCondition, "%"+util.EscapeLikePattern(keyword)+"%")

	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, ierr.Wrap(ierr.ErrDBQuery, err, "count tools by name")
	}

	// 偏移溢出时 GORM 可能省略 OFFSET，导致极大页码意外返回第一页。
	if page < 1 || pageSize < 1 || page-1 > math.MaxInt/pageSize {
		return []*session.ToolDetailProjection{}, total, nil
	}

	// Order(clause.Expr) 会被 GORM 静默丢弃，带参数的排序表达式必须走 clause.OrderBy
	var records []*dbmodel.Tool
	err := base.Session(&gorm.Session{}).
		Select(constant.ToolRepoFieldsDetail).
		Clauses(clause.OrderBy{Expression: clause.Expr{SQL: constant.ToolOrderBySessionPosition, Vars: []any{scope}, WithoutParentheses: true}}).
		Limit(pageSize).Offset((page - 1) * pageSize).
		Find(&records).Error
	if err != nil {
		return nil, 0, ierr.Wrap(ierr.ErrDBQuery, err, "search tools by name")
	}
	out := lo.Map(records, func(t *dbmodel.Tool, _ int) *session.ToolDetailProjection {
		return &session.ToolDetailProjection{ID: t.ID, Tool: t.Tool, CreatedAt: t.CreatedAt}
	})
	return out, total, nil
}

func (r *sessionReadRepository) GetSessionMeta(ctx context.Context, id uint) (*session.SessionMetaProjection, error) {
	db := r.db.WithContext(ctx)
	sessionRecord, err := r.sessionDAO.Get(db, &dbmodel.Session{ID: id}, constant.SessionRepoFieldsReadMeta)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "get session meta")
	}
	return &session.SessionMetaProjection{
		ID:          sessionRecord.ID,
		APIKeyName:  sessionRecord.APIKeyName,
		APIKeyID:    sessionRecord.APIKeyID,
		CreatedAt:   sessionRecord.CreatedAt,
		UpdatedAt:   sessionRecord.UpdatedAt,
		Metadata:    sessionRecord.Metadata,
		Score:       sessionRecord.Score,
		ScoredAt:    sessionRecord.ScoredAt,
		MessageIDs:  sessionRecord.MessageIDs,
		QuestionIDs: sessionRecord.Questions,
		ToolIDs:     sessionRecord.ToolIDs,
		ClientUA:    sessionRecord.ClientUA,
	}, nil
}

// BuildOrderedMessageProjections 按 ids 顺序投影消息列表，跳过缺失 ID。
//
// 导出供测试断言内部排序逻辑（通过 GetSessionDetail 间接覆盖）。
func BuildOrderedMessageProjections(ids []uint, records []*dbmodel.Message) []*session.MessageDetailProjection {
	msgMap := lo.SliceToMap(records, func(m *dbmodel.Message) (uint, *dbmodel.Message) { return m.ID, m })
	items := lo.FilterMap(ids, func(id uint, _ int) (*session.MessageDetailProjection, bool) {
		m, ok := msgMap[id]
		if !ok {
			return nil, false
		}
		return &session.MessageDetailProjection{
			ID:        m.ID,
			ModelID:   m.ModelID,
			Message:   m.Message,
			CreatedAt: m.CreatedAt,
		}, true
	})
	return items
}

// BuildOrderedToolProjections 按 ids 顺序投影工具列表，跳过缺失 ID。
//
// 导出供测试断言内部排序逻辑（通过 GetSessionDetail 间接覆盖）。
func BuildOrderedToolProjections(ids []uint, records []*dbmodel.Tool) []*session.ToolDetailProjection {
	toolMap := lo.SliceToMap(records, func(t *dbmodel.Tool) (uint, *dbmodel.Tool) { return t.ID, t })
	items := lo.FilterMap(ids, func(id uint, _ int) (*session.ToolDetailProjection, bool) {
		t, ok := toolMap[id]
		if !ok {
			return nil, false
		}
		return &session.ToolDetailProjection{
			ID:        t.ID,
			Tool:      t.Tool,
			CreatedAt: t.CreatedAt,
		}, true
	})
	return items
}
