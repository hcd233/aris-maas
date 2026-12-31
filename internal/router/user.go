package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/handler"
	"github.com/hcd233/aris-mass/internal/middleware"
	"github.com/redis/go-redis/v9"
)

func initUserRouter(userGroup huma.API, userHandler handler.UserHandler, cache *redis.Client) {
	// 限流: 防止快速枚举/审核用户
	userGroup.UseMiddleware(middleware.TokenBucketRateLimiterMiddleware(
		cache,
		"userManage",
		constant.CtxKeyUserID,
		constant.PeriodManageUser,
		constant.LimitManageUser,
	))

	huma.Register(userGroup, huma.Operation{
		OperationID: "getCurrentUser",
		Method:      http.MethodGet,
		Path:        "/current",
		Summary:     "GetCurrentUser",
		Description: "Get the current user's detailed information, including user ID, username, email, avatar, and permission information",
		Tags:        []string{constant.TagUser},
		Security: []map[string][]string{
			{constant.SecuritySchemeJWT: {}},
		},
	}, userHandler.HandleGetCurUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "updateUser", method: http.MethodPatch, path: "",
		summary: "UpdateUser", desc: "Update the current user's information, including the username and other fields",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleUpdateUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "listUsers", method: http.MethodGet, path: constant.RoutePathList,
		summary: "ListUsers", desc: "List all users with pagination, keyword and permission filter (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleListUsers)

	registerJWT(userGroup, jwtRouteSpec{
		id: "approveUser", method: http.MethodPost, path: "/approve",
		summary: "ApproveUser", desc: "Approve a pending user to regular user (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleApproveUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "demoteUser", method: http.MethodPost, path: "/demote",
		summary: "DemoteUser", desc: "Demote a regular user back to pending (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleDemoteUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "deleteUser", method: http.MethodDelete, path: "/delete",
		summary: "DeleteUser", desc: "Soft-delete a user and cascade revoke their API keys (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleDeleteUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "setDemoUser", method: http.MethodPost, path: "/demo",
		summary: "SetDemoUser", desc: "Set a pending/user account as the global demo account, replacing the existing one (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleSetDemoUser)

	registerJWT(userGroup, jwtRouteSpec{
		id: "restoreDemoUser", method: http.MethodPost, path: "/demo/restore",
		summary: "RestoreDemoUser", desc: "Restore the demo account back to a regular user (admin only)",
		tags: []string{constant.TagUser}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoMWDeps{}, userHandler.HandleRestoreDemoUser)
}
