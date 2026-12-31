// Command webschema 离线导出管理端 OpenAPI，不启动服务或连接外部依赖。
package main

import (
	"log"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/router"
)

// 注册仅需方法签名。非 nil 的接口可防止可选路由被跳过；这里从不分发请求。
// AgentHandler 和 MemoryHandler 是值类型，无需占位。
type signatures struct {
	handler.TokenHandler
	handler.Oauth2Handler
	handler.UserHandler
	handler.APIKeyHandler
	handler.SessionHandler
	handler.EndpointHandler
	handler.ModelHandler
	handler.UpstreamHandler
	handler.PlaygroundHandler
	handler.AuditHandler
	handler.CronHandler
	handler.HarnessHandler
	handler.TriggerHandler
	handler.MetricsHandler
	handler.DatasetHandler
}

// Demo 与 OAuth2 都定义了 HandleLogin，不能提升到同一个方法集。
type demoSignatures struct{ handler.DemoHandler }

func main() {
	web := api.NewHumaAPI(fiber.New())
	var h signatures
	router.RegisterWebAPIRoutes(huma.NewGroup(web, constant.WebAPIPrefix), router.APIRouterDependencies{
		TokenHandler: h, Oauth2Handler: h, UserHandler: h, DemoHandler: demoSignatures{},
		APIKeyHandler: h, SessionHandler: h, EndpointHandler: h, ModelHandler: h,
		UpstreamHandler: h, PlaygroundHandler: h, AuditHandler: h, CronHandler: h,
		HarnessHandler: h, TriggerHandler: h, MetricsHandler: h, DatasetHandler: h,
	})

	spec, err := web.OpenAPI().MarshalJSON()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stdout.Write(spec); err != nil {
		log.Fatal(err)
	}
}
