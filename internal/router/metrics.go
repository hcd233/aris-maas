package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"

	demoport "github.com/hcd233/aris-maas/internal/application/demo/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/inflight"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/middleware"
)

func initMetricsRouter(metricsGroup huma.API, metricsHandler handler.MetricsHandler, demoAccessor demoport.DemoModuleAccessor, auditSubmitter demoport.DemoSubmitter) {
	huma.Register(metricsGroup, huma.Operation{
		OperationID: "getRuntimeMetrics",
		Method:      http.MethodGet,
		Path:        "/runtime",
		Summary:     "GetRuntimeMetrics",
		Description: "Get cross-pod aggregated runtime metrics time series for the monitor dashboard. Admin only.",
		Tags:        []string{constant.TagMonitor},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{middleware.LimitUserPermissionWithDemoMiddleware("getRuntimeMetrics", enum.PermissionAdmin, enum.DemoModuleMonitor, demoAccessor, auditSubmitter)},
	}, metricsHandler.HandleGetRuntimeMetrics)
	huma.Register(metricsGroup, huma.Operation{
		OperationID:                  "streamRuntimeActivity",
		Method:                       http.MethodGet,
		Path:                         "/runtime/activity/stream",
		Summary:                      "StreamRuntimeActivity",
		Description:                  "Subscribe to task activity on this process via SSE. Admin only.",
		Tags:                         []string{constant.TagMonitor},
		Security:                     []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares:                  huma.Middlewares{middleware.LimitUserPermissionMiddleware("streamRuntimeActivity", enum.PermissionAdmin)},
		RejectUnknownQueryParameters: true,
		Responses:                    sseResponses("SSE stream of JSON snapshot, batch and heartbeat messages."),
	}, metricsHandler.HandleStreamRuntimeActivity)
	huma.Register(metricsGroup, huma.Operation{
		OperationID: "captureRuntimeTrace",
		Method:      http.MethodPost,
		Path:        "/runtime/trace/capture",
		Summary:     "CaptureRuntimeTrace",
		Description: "Capture a short scheduler trace on the observed process and return sanitized intervals. Admin only.",
		Tags:        []string{constant.TagMonitor},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{
			middleware.LimitUserPermissionMiddleware("captureRuntimeTrace", enum.PermissionAdmin),
			withCaptureTracker,
		},
		RejectUnknownQueryParameters: true,
	}, metricsHandler.HandleCaptureRuntimeTrace)
}

// 显式传递排空信号，采集器不持有 Fiber 请求对象。
func withCaptureTracker(ctx huma.Context, next func(huma.Context)) {
	tracker := fiber.Locals[*inflight.Tracker](humafiber.Unwrap(ctx), constant.CtxKeyInflightTracker)
	next(huma.WithValue(ctx, constant.CtxKeyInflightTracker, tracker))
}
