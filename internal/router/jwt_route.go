package router

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	demoport "github.com/hcd233/aris-maas/internal/application/demo/port"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/middleware"
)

type jwtRouteSpec struct {
	id         string
	method     string
	path       string
	summary    string
	desc       string
	tags       []string
	security   []map[string][]string
	perm       enum.Permission
	demoModule enum.DemoModule
	withDemo   bool
}

type demoMWDeps struct {
	demoAccessor   demoport.DemoModuleAccessor
	auditSubmitter demoport.DemoSubmitter
}

func registerJWT[Req, Rsp any](api huma.API, spec jwtRouteSpec, deps demoMWDeps, h func(context.Context, *Req) (*Rsp, error)) {
	var mw func(ctx huma.Context, next func(huma.Context))
	if spec.withDemo {
		mw = middleware.LimitUserPermissionWithDemoMiddleware(spec.id, spec.perm, spec.demoModule, deps.demoAccessor, deps.auditSubmitter)
	} else {
		mw = middleware.LimitUserPermissionMiddleware(spec.id, spec.perm)
	}
	huma.Register(api, huma.Operation{
		OperationID: spec.id,
		Method:      spec.method,
		Path:        spec.path,
		Summary:     spec.summary,
		Description: spec.desc,
		Tags:        spec.tags,
		Security:    spec.security,
		Middlewares: huma.Middlewares{mw},
	}, h)
}
