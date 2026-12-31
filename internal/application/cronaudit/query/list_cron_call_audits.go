package query

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/hcd233/aris-maas/internal/application/cronaudit/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/model"
	"github.com/hcd233/aris-maas/internal/logger"
)

var validSortFields = map[string]bool{
	constant.FieldID:         true,
	constant.FieldCronName:   true,
	constant.FieldStartedAt:  true,
	constant.FieldEndedAt:    true,
	constant.FieldDurationMs: true,
	constant.FieldStatus:     true,
	constant.FieldCreatedAt:  true,
}

// listCronCallAuditsHandler 列出 CronCallAudit 处理器
type listCronCallAuditsHandler struct{ repo port.CronCallAuditRepository }

// NewListCronCallAuditsHandler 构造列出 CronCallAudit 处理器
func NewListCronCallAuditsHandler(repo port.CronCallAuditRepository) port.ListCronCallAuditsHandler {
	return &listCronCallAuditsHandler{repo: repo}
}

// Handle 处理列出 CronCallAudit 请求
func (h *listCronCallAuditsHandler) Handle(ctx context.Context, param model.CommonParam, startTime, endTime time.Time, filterStr string) ([]*port.CronCallAuditView, *model.PageInfo, error) {
	if param.SortField != "" && !validSortFields[param.SortField] {
		logger.WithCtx(ctx).Warn("[CronAuditQuery] Invalid sort field", zap.String("sortField", param.SortField))
		return nil, nil, ierr.New(ierr.ErrValidation, "invalid sort field: "+param.SortField)
	}
	param.QueryFields = []string{constant.FieldCronName, constant.FieldTraceID}
	return h.repo.List(ctx, param, startTime, endTime, filterStr)
}
