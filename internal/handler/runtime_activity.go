package handler

import (
	"bufio"
	"context"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/inflight"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/logger"
	"github.com/hcd233/aris-maas/internal/util"
)

// HandleStreamRuntimeActivity 订阅当前进程，令牌到期或实例排空时释放订阅。
func (h *metricsHandler) HandleStreamRuntimeActivity(ctx context.Context, _ *dto.RuntimeActivityStreamReq) (*huma.StreamResponse, error) {
	expires := util.CtxValueTime(ctx, constant.CtxKeyJWTExpiresAt)
	if time.Until(expires) <= 0 {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrUnauthorized.BizError())
	}
	sub := activity.Subscribe()
	if sub == nil {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrTooManyRequests.BizError())
	}
	base := util.CopyContextValues(ctx)
	return &huma.StreamResponse{Body: func(c huma.Context) {
		f := humafiber.Unwrap(c)
		tracker := fiber.Locals[*inflight.Tracker](f, constant.CtxKeyInflightTracker)
		stream, cancel := subscriptionContext(base, expires, tracker)
		f.Request().Header.Del(constant.HTTPHeaderAcceptEncoding)
		f.Set(constant.HTTPHeaderContentType, constant.HTTPContentTypeEventStream)
		f.Set(constant.HTTPHeaderCacheControl, constant.HTTPCacheControlNoStore)
		f.Set(constant.HTTPHeaderXAccelBuffering, constant.HTTPHeaderDisabled)
		f.Response().ImmediateHeaderFlush = true
		if err := response.SendStreamWriter(f, func(w *bufio.Writer) {
			defer cancel()
			if err := sub.Write(stream, w); err != nil && stream.Err() == nil {
				logger.WithCtx(stream).Debug("[MetricsHandler] Activity reader disconnected", logger.ErrorFields(err)...)
			}
		}); err != nil {
			cancel()
			sub.Close()
			f.Response().ResetBody()
			if writeErr := response.WriteErrorHTTPResponse(c, fiber.StatusServiceUnavailable, ierr.ErrInternal.BizError()); writeErr != nil {
				logger.WithCtx(base).Warn("[MetricsHandler] Activity stream unavailable", logger.ErrorFields(writeErr)...)
			}
		}
	}}, nil
}

// HandleCaptureRuntimeTrace 负载均衡转发到另一实例时拒绝录制，不自动重试。
func (h *metricsHandler) HandleCaptureRuntimeTrace(ctx context.Context, req *dto.RuntimeTraceCaptureReq) (*dto.HTTPResponse[*dto.RuntimeTraceCaptureRsp], error) {
	if req.Body == nil {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrBadRequest.BizError())
	}
	id, err := uuid.Parse(req.Body.RequestID)
	if err != nil || id == uuid.Nil {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrBadRequest.BizError())
	}
	pod, boot := activity.Instance()
	if req.Body.ExpectedBootID != boot {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrDataNotExists.BizError())
	}
	uid := util.CtxValueUint(ctx, constant.CtxKeyUserID)
	expires := util.CtxValueTime(ctx, constant.CtxKeyJWTExpiresAt)
	if uid == 0 || time.Until(expires) <= 0 {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrUnauthorized.BizError())
	}
	tracker, _ := ctx.Value(constant.CtxKeyInflightTracker).(*inflight.Tracker)
	captureCtx, cancel := subscriptionContext(ctx, expires, tracker)
	defer cancel()
	key := strconv.FormatUint(uint64(uid), constant.DecimalBase) + "/" + id.String()
	rsp, err := h.runtime.CaptureRuntimeTrace(captureCtx, req.Body.DurationMs, key)
	if err != nil {
		logger.WithCtx(ctx).Info("[MetricsHandler] Runtime capture declined", zap.Int("code", ierr.ToBizError(err, ierr.ErrInternal.BizError()).Code))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrInternal.BizError())
	}
	rsp.Pod, rsp.BootID = pod, boot
	logger.WithCtx(ctx).Info("[MetricsHandler] Runtime trace captured",
		zap.String("captureID", rsp.CaptureID), zap.Int64("durationUs", rsp.DurationUs),
		zap.Int("segments", len(rsp.Segments)), zap.Bool("truncated", rsp.Truncated))
	return response.WrapHTTPResponse(rsp, nil)
}
