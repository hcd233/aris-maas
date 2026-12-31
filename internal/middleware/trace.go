package middleware

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// TraceMiddleware 追踪中间件
func TraceMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		traceID := uuid.New().String()

		c.Locals(constant.CtxKeyTraceID, traceID)

		c.Set(constant.HTTPHeaderTraceID, traceID)

		if !activity.Enabled() {
			return c.Next()
		}
		op := requestOperation(c.Path())
		if op == "" {
			return c.Next()
		}
		ctx := activity.Start(c.Context(), op, constant.ActivityPhaseProcessing)
		c.SetContext(ctx)
		outcome := constant.ActivityOutcomeError
		defer func() { activity.End(ctx, outcome) }()
		err := c.Next()
		switch {
		case ctx.Err() != nil || errors.Is(err, context.Canceled):
			outcome = constant.ActivityOutcomeCanceled
		case err != nil || c.Response().StatusCode() >= fiber.StatusBadRequest:
			outcome = constant.ActivityOutcomeError
		case c.Response().IsBodyStream():
			outcome = constant.ActivityOutcomeHandedOff
		default:
			outcome = constant.ActivityOutcomeOK
		}
		return err
	}
}

// ActivityRouteMiddleware 在业务执行前给已观测的 HTTP 任务补充匹配的路由模板，不读取参数值或查询串。
func ActivityRouteMiddleware() func(ctx huma.Context, next func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		c := humafiber.Unwrap(ctx)
		if r := c.Route(); r != nil && !r.IsMiddleware() && r.Path != "" {
			activity.Route(c.Context(), cmp.Or(r.Method, c.Method())+" "+r.Path)
		}
		next(ctx)
	}
}

// requestOperation 只返回固定标签，未识别的 API 路径不会作为标签下发。
func requestOperation(path string) string {
	const (
		apiPrefix          = "/api/"
		googlePrefix       = apiPrefix + "google/v1beta"
		googleInteractions = googlePrefix + "/interactions"
		googleModels       = googlePrefix + "/models/"
		googleCountSuffix  = ":counttokens"
		playgroundChat     = constant.WebAPIPrefix + "/playground/chat"
	)
	path = strings.TrimRight(strings.ToLower(path), "/")
	switch path {
	case constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIChatCompletions:
		return constant.ActivityOpChatCompletions
	case constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIResponses:
		return constant.ActivityOpResponses
	case constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIDecisions:
		return constant.ActivityOpDecisions
	case constant.AnthropicProxyPrefix + constant.UpstreamPathAnthropicMessages:
		return constant.ActivityOpMessages
	case constant.AnthropicProxyPrefix + constant.UpstreamPathAnthropicCountTokens:
		return constant.ActivityOpCountTokens
	case googleInteractions:
		return constant.ActivityOpInteractions
	case playgroundChat:
		return constant.ActivityOpPlayground
	}
	switch {
	case strings.HasPrefix(path, constant.WebAPIPrefix+constant.RoutePathMetrics+"/"):
		return ""
	case strings.HasPrefix(path, constant.WebAPIPrefix+"/"):
		return constant.ActivityOpWebAPI
	case strings.HasPrefix(path, constant.CLIAPIPrefix+"/"):
		return constant.ActivityOpCLIAPI
	case strings.HasPrefix(path, googleModels) && strings.HasSuffix(path, googleCountSuffix):
		return constant.ActivityOpCountTokens
	case strings.HasPrefix(path, apiPrefix):
		return constant.ActivityOpAPI
	default:
		return ""
	}
}
