package middleware

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

func isPrivateAPIPath(path string) bool {
	for _, root := range []string{
		constant.WebAPIPrefix + constant.RoutePathMetrics + "/runtime/activity",
		constant.WebAPIPrefix + constant.RoutePathMetrics + "/runtime/trace",
		constant.WebAPIPrefix + constant.AgentGroupPath,
		constant.WebAPIPrefix + constant.MemoryGetRoutePath,
		constant.CLIAPIPrefix + constant.AgentGroupPath,
	} {
		if len(path) < len(root) || !strings.EqualFold(path[:len(root)], root) {
			continue
		}
		return len(path) == len(root) || path[len(root)] == '/'
	}
	return false
}

// Fiber 3.6 起 c.Path() 已移除点段。路由匹配前的失败响应也要保护原始路径和解码后的路径。
func protectPrivateRequest(c fiber.Ctx) bool {
	uri := c.Request().URI()
	if !isPrivateAPIPath(string(uri.PathOriginal())) && !isPrivateAPIPath(string(uri.Path())) {
		return false
	}
	c.Set(constant.HTTPHeaderCacheControl, constant.HTTPCacheControlNoStore)
	return true
}

// AgentResponseHeaders 在鉴权和限流前保护私有接口的失败响应。
func AgentResponseHeaders(ctx huma.Context, next func(huma.Context)) {
	if isPrivateAPIPath(ctx.Operation().Path) {
		ctx.SetHeader(constant.HTTPHeaderCacheControl, constant.HTTPCacheControlNoStore)
		ctx.SetHeader(constant.HTTPHeaderContentType, constant.HTTPContentTypeJSON)
	}
	next(ctx)
}
