package middleware

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-mass/internal/common/constant"
)

func isPrivateAPIPath(path string) bool {
	for _, root := range []string{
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

// 排空、限流等中间件可以在匹配路由前拒绝请求。同步检查原始路径和 fasthttp 解码、清理后的路径。
func protectPrivateRequest(c fiber.Ctx) bool {
	if !isPrivateAPIPath(c.Path()) && !isPrivateAPIPath(string(c.Request().URI().Path())) {
		return false
	}
	c.Set(constant.HTTPHeaderCacheControl, constant.HTTPCacheControlNoStore)
	return true
}

// AgentResponseHeaders 在鉴权和限流前保护 Agent 与 Web 记忆的失败响应。
func AgentResponseHeaders(ctx huma.Context, next func(huma.Context)) {
	if isPrivateAPIPath(ctx.Operation().Path) {
		ctx.SetHeader(constant.HTTPHeaderCacheControl, constant.HTTPCacheControlNoStore)
		ctx.SetHeader(constant.HTTPHeaderContentType, constant.HTTPContentTypeJSON)
	}
	next(ctx)
}
