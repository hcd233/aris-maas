package memory_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/bytedance/sonic"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-maas/internal/application/memory/usecase"
	"github.com/hcd233/aris-maas/internal/common/constant"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	repo "github.com/hcd233/aris-maas/internal/infrastructure/repository"
	"github.com/hcd233/aris-maas/internal/router"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type cliStub struct{ handler.ClientHandler }

func appFor(t *testing.T, db *gorm.DB) *fiber.App {
	t.Helper()
	app := fiber.New()
	cache := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { cache.Close() })
	api := humafiber.New(app, huma.DefaultConfig("memory", "1"))
	router.RegisterCLIAPIRoutes(huma.NewGroup(api, constant.CLIAPIPrefix), router.APIRouterDependencies{
		DB: db, Cache: cache, ClientHandler: &cliStub{}, MemoryHandler: handler.NewMemoryHandler(usecase.NewService(repo.NewMemoryStore(db)))})
	return app
}

func secret(t *testing.T, db *gorm.DB, a m.Actor) string {
	t.Helper()
	var k model.ProxyAPIKey
	must(t, db.First(&k, a.KeyID).Error)
	return k.Key
}

func call(t *testing.T, app *fiber.App, key, method, path, body string) string {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, constant.CLIAPIPrefix+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	rsp, e := app.Test(req)
	must(t, e)
	defer rsp.Body.Close()
	b, e := io.ReadAll(rsp.Body)
	must(t, e)
	if rsp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", rsp.StatusCode, b)
	}
	return string(b)
}

func TestMemoryRoutes(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	a := actor(t, db)
	app := appFor(t, db)
	key := secret(t, db, a)
	var p m.Project
	body := call(t, app, key, "POST", "/project", `{"name":"demo","description":"项目描述","requestId":"216aa087-b597-4fbe-8032-4d9e4ef19614"}`)
	must(t, sonic.UnmarshalString(body, &p))
	if p.Version == 0 || strings.Contains(body, "项目描述") {
		t.Fatal(body)
	}
	lookup := "/memory/creation?type=project&project=%20demo%20&requestId=216aa087-b597-4fbe-8032-4d9e4ef19614"
	if res := call(t, app, key, "GET", lookup, ""); !strings.Contains(res, `"state":"created"`) {
		t.Fatal(res)
	}
	if res := call(t, app, key, "GET", "/project?name=demo", ""); !strings.Contains(res, "项目描述") {
		t.Fatal(res)
	}
	if res := call(t, app, key, "GET", "/memory/list?project=demo", ""); !strings.Contains(res, `"items":[]`) {
		t.Fatal(res)
	}
	// v0.3.6 的 CLI 仍会校验身份响应中的旧字段。
	if res := call(t, app, key, "GET", "/memory/identity", ""); !strings.Contains(res, `"memoryAccess":"write"`) {
		t.Fatal(res)
	}
	if res := call(t, app, key, "PUT", "/preference", `{"body":"私密","expectedVersion":0}`); !strings.Contains(res, `"version":1`) || strings.Contains(res, "私密") {
		t.Fatal(res)
	}
}
