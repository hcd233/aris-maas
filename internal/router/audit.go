package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	demoport "github.com/hcd233/aris-maas/internal/application/demo/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/middleware"
)

func initAuditRouter(auditGroup huma.API, auditHandler handler.AuditHandler, cronHandler handler.CronHandler, demoAccessor demoport.DemoModuleAccessor, auditSubmitter demoport.DemoSubmitter) {
	demoDeps := demoMWDeps{demoAccessor: demoAccessor, auditSubmitter: auditSubmitter}
	huma.Register(auditGroup, huma.Operation{
		OperationID: "listAuditLogs",
		Method:      http.MethodGet,
		Path:        "/model/log/list",
		Summary:     "ListAuditLogs",
		Description: "Paginate audit logs scoped by current JWT user. Admin sees all records; regular user sees records under their own API keys.",
		Tags:        []string{constant.TagAudit},
		Security:    []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		Middlewares: huma.Middlewares{middleware.LimitUserPermissionWithDemoMiddleware("listAuditLogs", enum.PermissionUser, enum.DemoModuleAudit, demoAccessor, auditSubmitter)},
	}, auditHandler.HandleListAuditLogs)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listAuditOptions", method: http.MethodGet, path: "/model/option/list",
		summary: "ListAuditOptions", desc: "Get available options for audit filter fields (user, model)",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleListAuditOption)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "queryDashboardOverview", method: http.MethodGet, path: "/stats/dashboard/overview",
		summary: "QueryDashboardOverview", desc: "Dashboard KPI summary and bucketed series for current and previous equal-length period. Admin/demo see all; user sees only their own keys.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardOverview)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "queryDashboardModelSeries", method: http.MethodGet, path: "/stats/dashboard/model/series",
		summary: "QueryDashboardModelSeries", desc: "Dashboard per-model usage (requests/tokens/cost) by time bucket.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardModelSeries)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listDashboardErrors", method: http.MethodGet, path: "/stats/dashboard/error/list",
		summary: "ListDashboardErrors", desc: "Dashboard top failed-call errors grouped by status code and message.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardErrors)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listDashboardEndpoints", method: http.MethodGet, path: "/stats/dashboard/endpoint/list",
		summary: "ListDashboardEndpoints", desc: "Dashboard endpoint health (requests, error rate, P95 latency, speed, cost). Endpoint names are masked for demo.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardEndpoints)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listDashboardTop", method: http.MethodGet, path: "/stats/dashboard/top/list",
		summary: "ListDashboardTop", desc: "Dashboard top ranking by model/user/apikey/harness, ranked by cost or request count (sortBy, descending). The user dimension is admin/demo only; demo names are masked.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardTop)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "queryDashboardHeatmap", method: http.MethodGet, path: "/stats/dashboard/heatmap",
		summary: "QueryDashboardHeatmap", desc: "Dashboard weekday x hour request heatmap in the given IANA timezone.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardHeatmap)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "queryDashboardHarness", method: http.MethodGet, path: "/stats/dashboard/harness/list",
		summary: "QueryDashboardHarness", desc: "Session tool activity and trace integrity by source agent. Available to users and admins only.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, withDemo: false,
	}, demoDeps, auditHandler.HandleDashboardHarness)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "queryDashboardCacheSavings", method: http.MethodGet, path: "/stats/dashboard/cache/list",
		summary: "QueryDashboardCacheSavings", desc: "Dashboard cache cost and net savings grouped by model or endpoint name snapshot and currency. Costs only aggregate comparable samples; demo endpoint names are masked.",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionUser, demoModule: enum.DemoModuleAudit, withDemo: true,
	}, demoDeps, auditHandler.HandleDashboardCacheSavings)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listCronCallAudits", method: http.MethodGet, path: "/cron/log" + constant.RoutePathList,
		summary: "ListCronCallAudits", desc: "Paginate cron call audit records",
		tags: []string{constant.TagCronAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, demoModule: enum.DemoModuleCronAudit, withDemo: true,
	}, demoDeps, cronHandler.HandleListCronCallAudits)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listCronCallAuditOptions", method: http.MethodGet, path: "/cron/option/list",
		summary: "ListCronCallAuditOptions", desc: "Get available filter options for cron call audit (cron type)",
		tags: []string{constant.TagCronAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, demoModule: enum.DemoModuleCronAudit, withDemo: true,
	}, demoDeps, cronHandler.HandleListCronCallAuditOptions)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listDemoAccessAudits", method: http.MethodGet, path: "/demo/log" + constant.RoutePathList,
		summary: "ListDemoAccessAudits", desc: "Paginate demo access audit records (admin only; not exposed to the demo account)",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoDeps, cronHandler.HandleListDemoAccessAudits)

	registerJWT(auditGroup, jwtRouteSpec{
		id: "listDemoAccessAuditOptions", method: http.MethodGet, path: "/demo/option/list",
		summary: "ListDemoAccessAuditOptions", desc: "Get available filter options for demo access audit (action, module)",
		tags: []string{constant.TagAudit}, security: []map[string][]string{{constant.SecuritySchemeJWT: {}}},
		perm: enum.PermissionAdmin, withDemo: false,
	}, demoDeps, cronHandler.HandleListDemoAccessAuditOptions)
}
