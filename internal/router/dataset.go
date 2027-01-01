package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/middleware"
)

// initDatasetRouter 注册数据集导出路由
func initDatasetRouter(datasetGroup huma.API, datasetHandler handler.DatasetHandler) {
	huma.Register(datasetGroup, huma.Operation{
		OperationID: "previewDataset",
		Method:      http.MethodGet,
		Path:        "/preview",
		Summary:     "PreviewDataset",
		Description: "Preview dataset export statistics (session count, score distribution, model distribution) for the given filter. Admin sees all; user sees only their own API key sessions.",
		Tags:        []string{constant.TagDataset},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{middleware.LimitUserPermissionMiddleware("previewDataset", enum.PermissionUser)},
	}, datasetHandler.HandlePreview)

	huma.Register(datasetGroup, huma.Operation{
		OperationID: "exportDataset",
		Method:      http.MethodGet,
		Path:        "/export",
		Summary:     "ExportDataset",
		Description: "Export filtered sessions as SSE, one ShareGPT conversation per event. " +
			"Admin sees all, users see only their own API key sessions.",
		Responses: sseResponses("Expect X-Total-Sessions conversations. A terminal session_too_large error " +
			"includes the sessionId as a string. Discard incomplete exports."),
		Tags:        []string{constant.TagDataset},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{middleware.LimitUserPermissionMiddleware("exportDataset", enum.PermissionUser)},
	}, datasetHandler.HandleExport)

	huma.Register(datasetGroup, huma.Operation{
		OperationID: "previewDatasetFormat",
		Method:      http.MethodGet,
		Path:        "/sample",
		Summary:     "PreviewDatasetFormat",
		Description: "Preview one session's ShareGPT JSON format at the given offset in the filtered result set.",
		Tags:        []string{constant.TagDataset},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{middleware.LimitUserPermissionMiddleware("previewDatasetFormat", enum.PermissionUser)},
	}, datasetHandler.HandlePreviewFormat)
}
