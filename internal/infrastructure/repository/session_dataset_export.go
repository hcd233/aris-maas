package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/domain/session"
	dbmodel "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
)

// GetSessionExportBounds 从同一数据库快照取得总数及 ID 上界，不读取会话内容。
func (r *sessionReadRepository) GetSessionExportBounds(ctx context.Context, f session.ExportFilter) (session.ExportBounds, error) {
	var bounds session.ExportBounds
	if f.OwnerIDs != nil && len(f.OwnerIDs) == 0 {
		return bounds, nil
	}
	query := r.db.WithContext(ctx).Model(&dbmodel.Session{}).Select(constant.SessionExportBoundsSelect)
	if err := applyExportFilter(query, f).Scan(&bounds).Error; err != nil {
		return bounds, ierr.Wrap(ierr.ErrDBQuery, err, "get session export bounds")
	}
	return bounds, nil
}

// ListSessionsForExport 在固定上界内按主键取下一页，超大引用数组只返回标记。
func (r *sessionReadRepository) ListSessionsForExport(ctx context.Context, f session.ExportFilter, afterID, throughID uint) ([]*session.ExportSessionRow, error) {
	if f.OwnerIDs != nil && len(f.OwnerIDs) == 0 {
		return nil, nil
	}
	budget := constant.DatasetExportReferenceMaxBytes
	format := exportByteLengthFormat(r.db)
	size := fmt.Sprintf(constant.SessionExportReferenceSizeFormat,
		fmt.Sprintf(format, constant.FieldMessageIDs),
		fmt.Sprintf(format, constant.FieldToolIDs))
	query := r.db.WithContext(ctx).Model(&dbmodel.Session{}).
		Select(fmt.Sprintf(constant.SessionExportPageSelectFormat, size), budget, budget, budget)

	var rows []exportSessionRow
	err := applyExportFilter(query, f).
		Where(clause.Gt{Column: constant.FieldID, Value: afterID}).
		Where(clause.Lte{Column: constant.FieldID, Value: throughID}).
		Order(clause.OrderByColumn{Column: clause.Column{Name: constant.FieldID}}).
		Limit(constant.DatasetExportPageSessions).
		Find(&rows).Error
	if err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "page sessions for export")
	}
	return lo.Map(rows, toExportSessionRow), nil
}

// LoadSessionExportPayload 在同一事务快照中计量并加载一个会话的消息与工具。
func (r *sessionReadRepository) LoadSessionExportPayload(ctx context.Context, row *session.ExportSessionRow) (
	messages map[uint]*session.MessageDetailProjection, tools map[uint]*session.ToolDetailProjection, overBudget bool, err error,
) {
	if row.OverBudget || len(row.MessageIDs)+len(row.ToolIDs) > constant.DatasetExportMaxReferences {
		return nil, nil, true, nil
	}
	if len(row.MessageIDs) == 0 && len(row.ToolIDs) == 0 {
		return nil, nil, false, nil
	}

	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		messageIDs := lo.Uniq(row.MessageIDs)
		toolIDs := lo.Uniq(row.ToolIDs)
		messageBytes, sizeErr := exportPayloadBytes(tx.Model(&dbmodel.Message{}), constant.FieldMessage, messageIDs, row.MessageIDs)
		if sizeErr != nil {
			return sizeErr
		}
		toolBytes, sizeErr := exportPayloadBytes(tx.Model(&dbmodel.Tool{}), constant.FieldTool, toolIDs, row.ToolIDs)
		if sizeErr != nil {
			return sizeErr
		}
		if messageBytes+toolBytes > constant.DatasetExportPayloadMaxBytes {
			overBudget = true
			return nil
		}

		scoped := *r
		scoped.db = tx
		messageRows, loadErr := scoped.FindMessagesByIDs(ctx, messageIDs)
		if loadErr != nil {
			return loadErr
		}
		toolRows, loadErr := scoped.FindToolsByIDs(ctx, toolIDs)
		if loadErr != nil {
			return loadErr
		}
		messages = lo.SliceToMap(messageRows, func(m *session.MessageDetailProjection) (uint, *session.MessageDetailProjection) {
			return m.ID, m
		})
		tools = lo.SliceToMap(toolRows, func(t *session.ToolDetailProjection) (uint, *session.ToolDetailProjection) {
			return t.ID, t
		})
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, false, ierr.Wrap(ierr.ErrDBQuery, err, "load session export payload")
	}
	return messages, tools, overBudget, nil
}

type exportPayloadSize struct {
	ID        uint
	BodyBytes int64
}

func exportPayloadBytes(query *gorm.DB, field string, uniqueIDs, references []uint) (int64, error) {
	if len(uniqueIDs) == 0 {
		return 0, nil
	}
	var sizes []exportPayloadSize
	selectSQL := fmt.Sprintf(constant.SessionExportPayloadSizeSelectFormat, fmt.Sprintf(exportByteLengthFormat(query), field))
	err := query.Select(selectSQL).
		Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldID), uniqueIDs).
		Where(constant.DBConditionDeletedAtZero).
		Scan(&sizes).Error
	if err != nil {
		return 0, err
	}
	byID := lo.SliceToMap(sizes, func(row exportPayloadSize) (uint, int64) {
		return row.ID, row.BodyBytes
	})
	var total int64
	for _, id := range references {
		total += byID[id]
	}
	return total, nil
}

func exportByteLengthFormat(db *gorm.DB) string {
	if db.Name() == constant.DBDialectSQLite {
		return constant.SessionExportSQLiteByteLengthFormat
	}
	return constant.SessionExportPostgresByteLengthFormat
}

// exportSessionRow 导出查询的扁平行模型
type exportSessionRow struct {
	ID         uint      `gorm:"column:id"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	Score      *int      `gorm:"column:score"`
	MessageIDs []uint    `gorm:"column:message_ids;serializer:json"`
	ToolIDs    []uint    `gorm:"column:tool_ids;serializer:json"`
	ModelIDs   []string  `gorm:"column:model_ids;serializer:json"`
	OverBudget bool      `gorm:"column:over_budget"`
}

func toExportSessionRow(row exportSessionRow, _ int) *session.ExportSessionRow {
	return &session.ExportSessionRow{
		ID:         row.ID,
		CreatedAt:  row.CreatedAt,
		Score:      row.Score,
		MessageIDs: row.MessageIDs,
		ToolIDs:    row.ToolIDs,
		ModelIDs:   row.ModelIDs,
		OverBudget: row.OverBudget,
	}
}

func applyExportFilter(sql *gorm.DB, f session.ExportFilter) *gorm.DB {
	sql = sql.Where(constant.DBConditionDeletedAtZero)
	if f.MinScore > 0 {
		sql = sql.Where(constant.FieldScore+" >= ?", f.MinScore)
	}
	if len(f.ModelIDs) > 0 {
		sql = sql.Where(constant.SessionExportModelFilterSQL, f.ModelIDs)
	}
	if !f.StartTime.IsZero() {
		sql = sql.Where(constant.FieldCreatedAt+" >= ?", f.StartTime)
	}
	if !f.EndTime.IsZero() {
		sql = sql.Where(constant.FieldCreatedAt+" <= ?", f.EndTime)
	}
	// OwnerIDs 为 nil 表示不过滤（admin 路径）；非 nil 且为空（用户名下无 Key）
	// 由各导出入口短路返回空结果，此处不会收到非 nil 空列表
	if f.OwnerIDs != nil {
		sql = sql.Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldAPIKeyID), f.OwnerIDs)
	}
	return sql
}

// FindSessionForExportAt 按 id 升序取筛选结果的第 offset 条（越界钳到末条）及匹配总数
func (r *sessionReadRepository) FindSessionForExportAt(ctx context.Context, f session.ExportFilter, offset int) (*session.ExportSessionRow, int, error) {
	// 归属守卫同 ListSessionsForExport：名下无 Key 不得退化为全量
	if f.OwnerIDs != nil && len(f.OwnerIDs) == 0 {
		return nil, 0, nil
	}
	db := r.db.WithContext(ctx)

	var total int64
	if err := applyExportFilter(db.Model(&dbmodel.Session{}), f).Count(&total).Error; err != nil {
		return nil, 0, ierr.Wrap(ierr.ErrDBQuery, err, "count sessions for export")
	}
	if total == 0 {
		return nil, 0, nil
	}

	var rows []exportSessionRow
	err := applyExportFilter(db.Model(&dbmodel.Session{}).Select(constant.SessionExportSelect), f).
		Order(clause.OrderByColumn{Column: clause.Column{Name: constant.FieldID}, Desc: false}).
		Offset(min(max(offset, 0), int(total)-1)).
		Limit(1).
		Find(&rows).Error
	if err != nil {
		return nil, 0, ierr.Wrap(ierr.ErrDBQuery, err, "find session for export")
	}
	// 计数与取行之间会话被删除时可能取空，按无匹配处理
	if len(rows) == 0 {
		return nil, 0, nil
	}
	return toExportSessionRow(rows[0], 0), int(total), nil
}

// exportSummaryRow 预览汇总行
type exportSummaryRow struct {
	TotalSessions int `gorm:"column:total_sessions"`
	TotalMessages int `gorm:"column:total_messages"`
	ToolSessions  int `gorm:"column:tool_sessions"`
}

// exportScoreBucketRow 评分直方图行（score 0 表示未评分）
type exportScoreBucketRow struct {
	Score    int `gorm:"column:score"`
	Sessions int `gorm:"column:sessions"`
}

// exportModelFacetRow 模型分面行
type exportModelFacetRow struct {
	Model    string `gorm:"column:model"`
	Sessions int    `gorm:"column:sessions"`
}

// PreviewExport 按筛选条件统计预览
//
//	三条聚合查询：汇总应用全部条件；评分直方图去掉 MinScore、模型分面去掉 ModelIDs（分面语义），
//	前端据此在直方图上标出阈值砍掉的部分、在模型列表上显示勾选后会增加的会话数。
func (r *sessionReadRepository) PreviewExport(ctx context.Context, f session.ExportFilter) (*session.ExportPreview, error) {
	preview := &session.ExportPreview{
		ScoreHistogram: map[int]int{},
		ModelFacets:    map[string]int{},
	}
	// OwnerIDs 为 nil 表示不过滤（admin 路径）；非 nil 且为空（用户名下无 Key）
	// 短路返回空预览，防止空 owner 列表退化为全量统计（与导出主链路守卫一致）
	if f.OwnerIDs != nil && len(f.OwnerIDs) == 0 {
		return preview, nil
	}
	db := r.db.WithContext(ctx)

	var summary exportSummaryRow
	if err := applyExportFilter(db.Model(&dbmodel.Session{}).Select(constant.SessionExportSummarySelect), f).
		Scan(&summary).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "preview export summary")
	}

	withoutScore := f
	withoutScore.MinScore = 0
	var scores []exportScoreBucketRow
	if err := applyExportFilter(db.Model(&dbmodel.Session{}).Select(constant.SessionExportScoreHistogramSelect), withoutScore).
		Group(constant.SessionExportScoreBucket).
		Scan(&scores).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "preview export score histogram")
	}

	withoutModels := f
	withoutModels.ModelIDs = nil
	var models []exportModelFacetRow
	if err := applyExportFilter(db.Model(&dbmodel.Session{}).
		Select(constant.SessionExportModelFacetSelect).
		Joins(constant.SessionExportModelFacetJoin), withoutModels).
		Group(constant.SessionExportModelFacetGroup).
		Scan(&models).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "preview export model facets")
	}

	preview.TotalSessions = summary.TotalSessions
	preview.TotalMessages = summary.TotalMessages
	preview.ToolSessions = summary.ToolSessions
	for _, b := range scores {
		preview.ScoreHistogram[b.Score] = b.Sessions
	}
	for _, m := range models {
		if m.Model != "" {
			preview.ModelFacets[m.Model] = m.Sessions
		}
	}
	return preview, nil
}
