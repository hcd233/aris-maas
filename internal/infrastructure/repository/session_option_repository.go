package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/samber/lo"
	"github.com/samber/mo"
	"gorm.io/gorm"

	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/infrastructure/cache"
	dbmodel "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
	"github.com/hcd233/aris-mass/internal/util"
)

// ListDistinctScores 查询去重的评分列表。
//
// ownerIDs 为 nil 表示不过滤（admin/demo 白名单路径）；非 nil 且为空（用户名下
// 无 Key）短路返回空结果，防止越权查全量。sessionIDs 非 nil 时按白名单过滤。
func (r *sessionReadRepository) ListDistinctScores(ctx context.Context, ownerIDs []uint, startTime, endTime time.Time, sessionIDs []uint) ([]int, error) {
	key := readCacheKey(constant.ReadCachePurposeSessionOptionScore, cacheScopeIDs(ownerIDs), cacheTimeBucket(startTime), cacheTimeBucket(endTime), cacheScopeIDs(sessionIDs))
	return cachedSlice(ctx, r.cache, key, func(loadCtx context.Context) ([]int, error) {
		return r.loadDistinctScores(loadCtx, ownerIDs, startTime, endTime, sessionIDs)
	})
}

func (r *sessionReadRepository) loadDistinctScores(ctx context.Context, ownerIDs []uint, startTime, endTime time.Time, sessionIDs []uint) ([]int, error) {
	if ownerIDs != nil && len(ownerIDs) == 0 {
		return []int{}, nil
	}
	db := r.db.WithContext(ctx)

	var scores []int
	query := db.Model(&dbmodel.Session{}).
		Select(constant.SessionDistinctScoreSelect).
		Where(constant.SessionDistinctScoreWhere).
		Where(constant.DBConditionDeletedAtZero)
	if ownerIDs != nil {
		query = query.Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldAPIKeyID), ownerIDs)
	}
	if len(sessionIDs) > 0 {
		query = query.Where(constant.FieldID+" IN ?", sessionIDs)
	}
	if !startTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtLTE, endTime)
	}

	if err := query.Order(constant.SessionDistinctScoreOrder).Scan(&scores).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "list distinct scores")
	}

	return scores, nil
}

// ListDistinctModels 查询去重的模型列表。
//
// ownerIDs 为 nil 表示不过滤（admin/demo 白名单路径）；非 nil 且为空（用户名下
// 无 Key）短路返回空结果，防止越权查全量。sessionIDs 非 nil 时按白名单过滤。
func (r *sessionReadRepository) ListDistinctModels(ctx context.Context, ownerIDs []uint, keyword string, startTime, endTime time.Time, sessionIDs []uint) ([]string, error) {
	key := readCacheKey(constant.ReadCachePurposeSessionOptionModel, cacheScopeIDs(ownerIDs), keyword, cacheTimeBucket(startTime), cacheTimeBucket(endTime), cacheScopeIDs(sessionIDs))
	return cachedSliceByKeyword(ctx, r.cache, key, keyword, func(loadCtx context.Context) ([]string, error) {
		return r.loadDistinctModels(loadCtx, ownerIDs, keyword, startTime, endTime, sessionIDs)
	})
}

func (r *sessionReadRepository) loadDistinctModels(ctx context.Context, ownerIDs []uint, keyword string, startTime, endTime time.Time, sessionIDs []uint) ([]string, error) {
	if ownerIDs != nil && len(ownerIDs) == 0 {
		return []string{}, nil
	}
	db := r.db.WithContext(ctx)

	var models []string
	query := db.Model(&dbmodel.Session{}).
		Select(constant.SessionDistinctModelSelect).
		Where(constant.DBConditionDeletedAtZero).
		Where(constant.SessionDistinctModelWhere)
	if ownerIDs != nil {
		query = query.Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldAPIKeyID), ownerIDs)
	}
	if len(sessionIDs) > 0 {
		query = query.Where(constant.FieldID+" IN ?", sessionIDs)
	}
	if !startTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		query = query.Where(constant.WhereCreatedAtLTE, endTime)
	}
	if keyword != "" {
		query = query.Where(constant.SessionDistinctModelLike, util.KeywordLikePattern(keyword))
	}

	if err := query.Order(constant.SessionDistinctModelOrder).Limit(constant.SessionDistinctModelLimit).Scan(&models).Error; err != nil {
		return nil, ierr.Wrap(ierr.ErrDBQuery, err, "list distinct models")
	}

	return models, nil
}

// sessionMessageCountStats 消息数统计的缓存载荷（多返回值打包成可序列化结构）
type sessionMessageCountStats struct {
	MaxCount     int           `json:"maxCount"`
	BucketCounts map[int]int64 `json:"bucketCounts"`
}

// ListMessageCountStats 查询消息数统计：
//   - maxCount：当前时间范围内最大的 session 消息数（无会话时为 0）
//   - bucketCounts：各固定边界桶（0-10 / 11-50 / 51-100 / 101-200 / 201-500 / 501+）的会话数
//
// ownerIDs 为 nil 表示不过滤（admin/demo 白名单路径）；非 nil 且为空（用户名下
// 无 Key）短路返回空结果，防止越权查全量。sessionIDs 非 nil 时按白名单过滤。
func (r *sessionReadRepository) ListMessageCountStats(ctx context.Context, ownerIDs []uint, startTime, endTime time.Time, sessionIDs []uint) (maxCount int, bucketCounts map[int]int64, err error) {
	key := readCacheKey(constant.ReadCachePurposeSessionOptionMsgCnt,
		cacheScopeIDs(ownerIDs),
		cacheTimeBucket(startTime),
		cacheTimeBucket(endTime),
		cacheScopeIDs(sessionIDs),
	)
	cached, cacheErr := cache.GetOrLoadWithTTL(ctx, r.cache, key,
		constant.ReadCacheWindowTTL, constant.ReadCacheWindowTTLJitter,
		func(loadCtx context.Context) (mo.Option[sessionMessageCountStats], error) {
			loadMax, loadBuckets, loadErr := r.loadMessageCountStats(loadCtx, ownerIDs, startTime, endTime, sessionIDs)
			if loadErr != nil {
				return mo.None[sessionMessageCountStats](), loadErr
			}
			return mo.Some(sessionMessageCountStats{MaxCount: loadMax, BucketCounts: loadBuckets}), nil
		})
	if cacheErr != nil {
		return 0, nil, cacheErr
	}
	// 命中空值标记（mo.None）时返回空 map 而非 nil map：调用方把它直接塞进响应体，
	// nil map 会序列化成 "null"，与「空结果统一返回空集合」的约定冲突。
	stats, ok := cached.Get()
	if !ok {
		return 0, map[int]int64{}, nil
	}
	return stats.MaxCount, stats.BucketCounts, nil
}

func (r *sessionReadRepository) loadMessageCountStats(ctx context.Context, ownerIDs []uint, startTime, endTime time.Time, sessionIDs []uint) (maxCount int, bucketCounts map[int]int64, err error) {
	if ownerIDs != nil && len(ownerIDs) == 0 {
		return 0, map[int]int64{}, nil
	}
	db := r.db.WithContext(ctx)

	ownerFilter := func(q *gorm.DB) *gorm.DB {
		if ownerIDs != nil {
			q = q.Where(fmt.Sprintf(constant.DBConditionInTemplate, constant.FieldAPIKeyID), ownerIDs)
		}
		if len(sessionIDs) > 0 {
			q = q.Where(constant.FieldID+" IN ?", sessionIDs)
		}
		return q
	}

	maxQuery := db.Model(&dbmodel.Session{}).
		Select(constant.SessionMessageCountMaxSelect).
		Where(constant.DBConditionDeletedAtZero)
	maxQuery = ownerFilter(maxQuery)
	if !startTime.IsZero() {
		maxQuery = maxQuery.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		maxQuery = maxQuery.Where(constant.WhereCreatedAtLTE, endTime)
	}

	if err := maxQuery.Scan(&maxCount).Error; err != nil {
		return 0, nil, ierr.Wrap(ierr.ErrDBQuery, err, "query max message count")
	}

	subQuery := db.Model(&dbmodel.Session{}).
		Select(constant.SessionMessageCountSQLExpr + " AS cnt").
		Where(constant.DBConditionDeletedAtZero)
	subQuery = ownerFilter(subQuery)
	if !startTime.IsZero() {
		subQuery = subQuery.Where(constant.WhereCreatedAtGTE, startTime)
	}
	if !endTime.IsZero() {
		subQuery = subQuery.Where(constant.WhereCreatedAtLTE, endTime)
	}

	type bucketRow struct {
		BucketIdx int
		Cnt       int64
	}
	var rows []bucketRow
	if err := db.Table(constant.SessionMessageCountSubqueryTable, subQuery).
		Select(constant.SessionMessageCountBucketCase + " AS bucket_idx, COUNT(*) AS cnt").
		Group(constant.SessionMessageCountBucketIdx).
		Scan(&rows).Error; err != nil {
		return 0, nil, ierr.Wrap(ierr.ErrDBQuery, err, "count message count buckets")
	}

	bucketCounts = lo.SliceToMap(rows, func(row bucketRow) (int, int64) {
		return row.BucketIdx, row.Cnt
	})
	return maxCount, bucketCounts, nil
}
