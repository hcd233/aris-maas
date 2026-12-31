package router

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/i18n"
	"github.com/hcd233/aris-maas/internal/middleware"
)

func memoryOperation(id, method, path string) huma.Operation {
	return huma.Operation{
		OperationID: id, Method: method, Path: path, Summary: id,
		Tags: []string{constant.TagClient}, Security: []map[string][]string{{constant.SecuritySchemeAPIKey: {}}},
		RejectUnknownQueryParameters: true, MaxBodyBytes: 64 << 10,
	}
}

func initMemoryCLIRouter(api huma.API, h handler.MemoryHandler) {
	huma.Register(api, memoryOperation("memoryIdentity", http.MethodGet, constant.MemoryIdentityRoutePath), h.HandleMemoryIdentity)
	registerMemoryOperations(api, h, memoryOperation)
}

// Huma 只在 DTO 绑定正文时读取它，GET 和 DELETE 也要在业务处理前检查实际大小。
func validateMemoryWebBody(ctx huma.Context, next func(huma.Context)) {
	f := humafiber.Unwrap(ctx)
	limit := ctx.Operation().MaxBodyBytes
	if int64(len(f.BodyRaw())) < limit {
		body := f.Body()
		if int64(len(body)) < limit && validMemoryUnicode(body) {
			next(ctx)
			return
		}
	}
	lo.Must0(response.WriteErrorHTTPResponse(
		ctx,
		fiber.StatusOK,
		ierr.ErrBadRequest.BizError().Localize(i18n.FromCtx(ctx.Context())),
	))
}

// JSON 解码会把非法 UTF-8 和孤立代理项替换为合法的 U+FFFD，必须在解码前区分。
func validMemoryUnicode(body []byte) bool {
	if !utf8.Valid(body) {
		return false
	}
	for {
		_, escape, found := bytes.Cut(body, []byte{'\\'})
		if !found {
			return true
		}
		if len(escape) == 0 {
			return false
		}
		body = escape[1:]
		if escape[0] != 'u' { // 包括转义后的反斜杠，不能再将其识别为 Unicode 转义。
			continue
		}
		if len(body) < 4 {
			return false
		}
		first, err := strconv.ParseUint(string(body[:4]), 16, 16)
		if err != nil {
			return false
		}
		body = body[4:]
		if !utf16.IsSurrogate(rune(first)) {
			continue
		}
		if len(body) < 6 || !bytes.HasPrefix(body, []byte(`\u`)) {
			return false
		}
		second, err := strconv.ParseUint(string(body[2:6]), 16, 16)
		if err != nil || utf16.DecodeRune(rune(first), rune(second)) == utf8.RuneError {
			return false
		}
		body = body[6:]
	}
}

func initMemoryWebRouter(api huma.API, h handler.MemoryHandler) {
	group := huma.NewGroup(api, constant.MemoryGetRoutePath)
	group.UseMiddleware(
		middleware.LimitUserPermissionMiddleware("memory", enum.PermissionUser),
		validateMemoryWebBody,
	)
	// 业务错误由 MemoryResult 承载；Huma 请求校验错误可能包含原始输入。
	group.UseTransformer(func(ctx huma.Context, _ string, v any) (any, error) {
		if _, ok := v.(huma.StatusError); ok {
			return response.NewHumaBizErrorFromModel(ctx.Context(), ierr.ErrBadRequest.BizError()), nil
		}
		return v, nil
	})
	webOperation := func(id, method, path string) huma.Operation {
		// CLI 的项目和偏好是同级资源，Web 统一挂在 /memory 下。
		id = "webMemory" + strings.TrimPrefix(id, "memory")
		op := memoryOperation(id, method, strings.TrimPrefix(path, constant.MemoryGetRoutePath))
		// Huma 读满 MaxBodyBytes 即拒绝，多读一字节以允许恰好 64 KiB。
		op.MaxBodyBytes++
		op.Tags = []string{"Memory"}
		op.Security = []map[string][]string{{constant.SecuritySchemeJWT: {}}}
		return op
	}
	registerMemoryOperations(group, h.ForWeb(), webOperation)
}

func registerMemoryOperations(api huma.API, h handler.MemoryHandler, op func(string, string, string) huma.Operation) {
	huma.Register(api, op("memoryCreation", http.MethodGet, constant.MemoryCreationRoutePath), h.HandleMemoryCreation)
	huma.Register(api, op("memoryCreateProject", http.MethodPost, constant.MemoryCreateProjectRoutePath), h.HandleMemoryCreateProject)
	huma.Register(api, op("memoryListProjects", http.MethodGet, constant.MemoryListProjectsRoutePath), h.HandleMemoryListProjects)
	huma.Register(api, op("memoryGetProject", http.MethodGet, constant.MemoryCreateProjectRoutePath), h.HandleMemoryGetProject)
	huma.Register(api, op("memoryUpdateProject", http.MethodPatch, constant.MemoryCreateProjectRoutePath), h.HandleMemoryUpdateProject)
	huma.Register(api, op("memoryDeleteProject", http.MethodDelete, constant.MemoryCreateProjectRoutePath), h.HandleMemoryDeleteProject)
	huma.Register(api, op("memoryGetPreference", http.MethodGet, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryGetPreference)
	huma.Register(api, op("memoryPutPreference", http.MethodPut, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryPutPreference)
	huma.Register(api, op("memoryClearPreference", http.MethodDelete, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryClearPreference)
	huma.Register(api, op("memoryQuota", http.MethodGet, constant.MemoryQuotaRoutePath), h.HandleMemoryQuota)
	huma.Register(api, op("memoryList", http.MethodGet, constant.MemoryListRoutePath), h.HandleMemoryList)
	huma.Register(api, op("memoryGet", http.MethodGet, constant.MemoryGetRoutePath), h.HandleMemoryGet)
	huma.Register(api, op("memoryPublish", http.MethodPost, constant.MemoryGetRoutePath), h.HandleMemoryPublish)
	huma.Register(api, op("memoryUpdate", http.MethodPatch, constant.MemoryGetRoutePath), h.HandleMemoryUpdate)
	huma.Register(api, op("memoryDelete", http.MethodDelete, constant.MemoryGetRoutePath), h.HandleMemoryDelete)
}
