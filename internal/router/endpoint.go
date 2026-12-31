package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/middleware"
	"github.com/redis/go-redis/v9"
)

func initEndpointRouter(endpointGroup huma.API, endpointHandler handler.EndpointHandler, cache *redis.Client) {
	endpointGroup.UseMiddleware(middleware.TokenBucketRateLimiterMiddleware(
		cache, "endpointManage", constant.CtxKeyUserID, constant.PeriodManageAPIKey, constant.LimitManageAPIKey,
	))

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "createEndpoint", method: http.MethodPost, path: "",
		summary: "CreateEndpoint", desc: "Create a new endpoint configuration",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleCreateEndpoint)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "updateEndpoint", method: http.MethodPatch, path: "",
		summary: "UpdateEndpoint", desc: "Update an endpoint configuration",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleUpdateEndpoint)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "authorizeOAuthEndpoint", method: http.MethodPost, path: "/oauth/authorize",
		summary: "AuthorizeOAuthEndpoint", desc: "Start subscription-account OAuth authorization and return the authorize URL",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleAuthorizeOAuth)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "exchangeOAuthEndpoint", method: http.MethodPost, path: "/oauth/exchange",
		summary: "ExchangeOAuthEndpoint", desc: "Bind a subscription account as an endpoint using the authorization code",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleExchangeOAuth)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "reauthOAuthEndpoint", method: http.MethodPost, path: "/oauth/reauth",
		summary: "ReauthOAuthEndpoint", desc: "Reauthorize an existing subscription endpoint with a fresh authorization code",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleReauthOAuth)

	// 本组唯一漏挂权限中间件的路由：补上与同类读接口一致的权限校验，
	// 不依赖 scope 隔离作为唯一防线。
	registerJWT(endpointGroup, jwtRouteSpec{
		id: "getOAuthQuota", method: http.MethodGet, path: "/oauth/quota",
		summary: "GetOAuthQuota", desc: "Get subscription endpoint credential status and quota snapshot",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleGetOAuthQuota)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "probeOAuthQuota", method: http.MethodPost, path: "/oauth/probe",
		summary: "ProbeOAuthQuota", desc: "Probe subscription endpoint quota synchronously and return the fresh snapshot",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleProbeOAuthQuota)

	registerJWT(endpointGroup, jwtRouteSpec{
		id: "deleteEndpoint", method: http.MethodDelete, path: "",
		summary: "DeleteEndpoint", desc: "Delete an endpoint configuration",
		tags: []string{constant.TagEndpoint}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, endpointHandler.HandleDeleteEndpoint)
}
