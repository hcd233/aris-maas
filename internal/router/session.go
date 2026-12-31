package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/redis/go-redis/v9"

	demoport "github.com/hcd233/aris-maas/internal/application/demo/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/middleware"
)

func initSessionJWTRouter(sessionGroup huma.API, sessionHandler handler.SessionHandler, demoAccessor demoport.DemoModuleAccessor, auditSubmitter demoport.DemoSubmitter) {
	demoDeps := demoMWDeps{demoAccessor: demoAccessor, auditSubmitter: auditSubmitter}
	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listSessions", method: http.MethodGet, path: constant.RoutePathList,
		summary: "ListSessions", desc: "Paginate session list for current user (JWT auth)",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleListSessionsByUser)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "getSession", method: http.MethodGet, path: "",
		summary: "GetSession", desc: "Get session detail by session ID (JWT auth)",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleGetSessionByUser)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "getSessionMetadata", method: http.MethodGet, path: "/metadata",
		summary: "GetSessionMetadata", desc: "Get session metadata (without messages/tools content)",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleGetSessionMetadata)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listSessionMessages", method: http.MethodGet, path: "/message/list",
		summary: "ListSessionMessages", desc: "Paginate session messages by offset+limit",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleListSessionMessages)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listSessionQuestions", method: http.MethodGet, path: "/question/list",
		summary: "ListSessionQuestions", desc: "List user question previews and their positions in the session",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleListSessionQuestions)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "getSessionImage", method: http.MethodGet, path: "/image",
		summary: "GetSessionImage", desc: "Get a short-lived URL or data URL for an image referenced by the session",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleGetSessionImage)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listSessionTools", method: http.MethodGet, path: "/tool/list",
		summary: "ListSessionTools", desc: "Paginate session tools by offset+limit",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleListSessionTools)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "deleteSession", method: http.MethodDelete, path: "",
		summary: "DeleteSession", desc: "Delete a session by ID (owner or admin)",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoDeps, sessionHandler.HandleDeleteSession)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "scoreSession", method: http.MethodPost, path: "/score",
		summary: "ScoreSession", desc: "Submit manual rating (1-5) for a session",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoDeps, sessionHandler.HandleScoreSession)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "deleteScoreSession", method: http.MethodDelete, path: "/score",
		summary: "DeleteScoreSession", desc: "Remove manual rating for a session",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoDeps, sessionHandler.HandleDeleteScoreSession)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listSessionOptions", method: http.MethodGet, path: "/option/list",
		summary: "ListSessionOptions", desc: "Get available options for session filter fields (score, model)",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleSessions, withDemo: true,
	}, demoDeps, sessionHandler.HandleListSessionOption)

	initSessionShareRouter(sessionGroup, sessionHandler)
}

func initSessionShareRouter(sessionGroup huma.API, sessionHandler handler.SessionHandler) {
	// shares 不在 demo 模块白名单，demo 一律拒绝
	registerJWT(sessionGroup, jwtRouteSpec{
		id: "createShare", method: http.MethodPost, path: "/share",
		summary: "CreateShare", desc: "Create a share link for a session",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, sessionHandler.HandleCreateShare)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "listShares", method: http.MethodGet, path: "/share/list",
		summary: "ListShares", desc: "List all share links for current user",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, sessionHandler.HandleListShares)

	registerJWT(sessionGroup, jwtRouteSpec{
		id: "deleteShare", method: http.MethodDelete, path: "/share",
		summary: "DeleteShare", desc: "Delete a share link",
		tags: []string{constant.TagSession}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, sessionHandler.HandleDeleteShare)
}

func initSessionPublicRouter(sessionGroup huma.API, sessionHandler handler.SessionHandler, cache *redis.Client) {
	huma.Register(sessionGroup, huma.Operation{
		OperationID: "getShareMetadata",
		Method:      http.MethodGet,
		Path:        "/share/metadata",
		Summary:     "GetShareMetadata",
		Description: "Get shared session metadata (public, rate limited)",
		Tags:        []string{constant.TagSession},
		Middlewares: huma.Middlewares{
			middleware.TokenBucketRateLimiterMiddleware(cache, "getShareMetadata", "", constant.PeriodGetShareMetadata, constant.LimitGetShareMetadata),
		},
	}, sessionHandler.HandleGetShareMetadata)

	huma.Register(sessionGroup, huma.Operation{
		OperationID: "listShareMessages",
		Method:      http.MethodGet,
		Path:        "/share/message/list",
		Summary:     "ListShareMessages",
		Description: "Paginate shared session messages (public, rate limited)",
		Tags:        []string{constant.TagSession},
		Middlewares: huma.Middlewares{
			middleware.TokenBucketRateLimiterMiddleware(cache, "listShareMessages", "", constant.PeriodListShareMessages, constant.LimitListShareMessages),
		},
	}, sessionHandler.HandleListShareMessages)

	huma.Register(sessionGroup, huma.Operation{
		OperationID: "listShareTools",
		Method:      http.MethodGet,
		Path:        "/share/tool/list",
		Summary:     "ListShareTools",
		Description: "Paginate shared session tools (public, rate limited)",
		Tags:        []string{constant.TagSession},
		Middlewares: huma.Middlewares{
			middleware.TokenBucketRateLimiterMiddleware(cache, "listShareTools", "", constant.PeriodListShareTools, constant.LimitListShareTools),
		},
	}, sessionHandler.HandleListShareTools)

	huma.Register(sessionGroup, huma.Operation{
		OperationID: "getShareImage",
		Method:      http.MethodGet,
		Path:        "/share/image",
		Summary:     "GetShareImage",
		Description: "Get a short-lived URL or data URL for an image referenced by a shared session (public, rate limited)",
		Tags:        []string{constant.TagSession},
		Middlewares: huma.Middlewares{
			middleware.TokenBucketRateLimiterMiddleware(cache, "getShareImage", "", constant.PeriodGetShareImage, constant.LimitGetShareImage),
		},
	}, sessionHandler.HandleGetShareImage)
}
