package memory_test

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/bytedance/sonic"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"

	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/application/memory/usecase"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/config"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"github.com/hcd233/aris-maas/internal/infrastructure/jwt"
	repo "github.com/hcd233/aris-maas/internal/infrastructure/repository"
	"github.com/hcd233/aris-maas/internal/logger"
	"github.com/hcd233/aris-maas/internal/middleware"
	"github.com/hcd233/aris-maas/internal/router"
)

const webRoot = "/api/web/v1/memory"

// 仅在包初始化时快照测试配置，避免并发请求期间修改全局签名配置。
var (
	validWebSigner   = webSigner(time.Hour)
	expiredWebSigner = webSigner(-time.Hour)
)

func webSigner(ttl time.Duration) jwt.TokenSigner {
	key, expiry := config.JwtAccessTokenSecret, config.JwtAccessTokenExpired
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = "memory-test-only", ttl
	signer := jwt.NewAccessTokenSigner()
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = key, expiry
	return signer
}

func webApp(t *testing.T, db *gorm.DB, mixedKeyID uint, handlers ...fiber.Handler) (*fiber.App, huma.API) {
	t.Helper()
	app := fiber.New()
	for _, h := range handlers {
		app.Use(h)
	}
	h := api.NewHumaAPI(app)
	if mixedKeyID != 0 {
		// 模拟上层错误地同时注入 Key 身份，不以客户端参数模拟可信上下文。
		h.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
			next(huma.WithValue(ctx, constant.CtxKeyAPIKeyID, mixedKeyID))
		})
	}
	cache := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = cache.Close() })
	deps := router.APIRouterDependencies{
		DB: db, Cache: cache, AccessSigner: validWebSigner,
		MemoryHandler:     handler.NewMemoryHandler(usecase.NewService(repo.NewMemoryStore(db))),
		ClientHandler:     &cliStub{},
		TokenHandler:      struct{ handler.TokenHandler }{},
		Oauth2Handler:     struct{ handler.Oauth2Handler }{},
		UserHandler:       struct{ handler.UserHandler }{},
		DemoHandler:       struct{ handler.DemoHandler }{},
		APIKeyHandler:     struct{ handler.APIKeyHandler }{},
		SessionHandler:    struct{ handler.SessionHandler }{},
		EndpointHandler:   struct{ handler.EndpointHandler }{},
		ModelHandler:      struct{ handler.ModelHandler }{},
		UpstreamHandler:   struct{ handler.UpstreamHandler }{},
		AuditHandler:      struct{ handler.AuditHandler }{},
		CronHandler:       struct{ handler.CronHandler }{},
		TriggerHandler:    struct{ handler.TriggerHandler }{},
		PlaygroundHandler: struct{ handler.PlaygroundHandler }{},
		MetricsHandler:    struct{ handler.MetricsHandler }{},
		DatasetHandler:    struct{ handler.DatasetHandler }{},
	}
	router.RegisterWebAPIRoutes(huma.NewGroup(h, constant.WebAPIPrefix), deps)
	router.RegisterCLIAPIRoutes(huma.NewGroup(h, constant.CLIAPIPrefix), deps)
	return app, h
}

type webClient struct {
	t     *testing.T
	app   *fiber.App
	token string
}

func webUser(t *testing.T, app *fiber.App, id uint) webClient {
	t.Helper()
	token, err := validWebSigner.EncodeToken(id)
	must(t, err)
	return webClient{t: t, app: app, token: token}
}

func (c webClient) request(method, path, body string, wantCode int) string {
	c.t.Helper()
	req := httptest.NewRequestWithContext(
		c.t.Context(),
		method,
		webRoot+path,
		strings.NewReader(body),
	)
	if c.token != "" {
		req.Header.Set(fiber.HeaderAuthorization, "Bearer "+c.token)
	}
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	resp, err := c.app.Test(req)
	must(c.t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	must(c.t, err)
	if resp.StatusCode != http.StatusOK || resp.Header.Get(fiber.HeaderCacheControl) != "no-store" {
		c.t.Fatalf("%s %s: HTTP %d, cache %q", method, path, resp.StatusCode, resp.Header.Get(fiber.HeaderCacheControl))
	}
	checkMemoryResult(c.t, string(data), wantCode)
	return string(data)
}

func checkMemoryResult(t *testing.T, raw string, wantCode int) {
	t.Helper()
	var result dto.CommonRsp
	must(t, sonic.UnmarshalString(raw, &result))
	var code int
	if result.Error != nil {
		code = result.Error.Code
		if strings.Contains(raw, "private-") {
			t.Errorf("request value leaked in error response (code %d)", code)
		}
	}
	if code != wantCode {
		t.Errorf("got code %d, want %d", code, wantCode)
	}
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("fixtures/requests/" + name + ".json")
	must(t, err)
	return string(b)
}

func TestMemoryWebRoutes(t *testing.T) {
	t.Parallel()
	app, h := webApp(t, nil, 0)
	for path, status := range map[string]int{
		webRoot + "/identity":      http.StatusNotFound,
		"/api/cli/v1/project/list": http.StatusUnauthorized,
	} {
		resp, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		must(t, err)
		must(t, resp.Body.Close())
		if resp.StatusCode != status {
			t.Errorf("anonymous GET %s: got %d, want %d", path, resp.StatusCode, status)
		}
	}
	want := []string{
		"GET", "POST", "PATCH", "DELETE", "GET/list", "GET/quota", "GET/creation",
		"GET/project", "POST/project", "PATCH/project", "DELETE/project", "GET/project/list",
		"GET/preference", "PUT/preference", "DELETE/preference",
	}
	got := []string{}
	ids := map[string]bool{}
	for path, item := range h.OpenAPI().Paths {
		web := strings.HasPrefix(path, webRoot)
		if !web && !strings.HasPrefix(path, constant.CLIAPIPrefix) {
			continue
		}
		for method, op := range map[string]*huma.Operation{
			"GET": item.Get, "POST": item.Post, "PATCH": item.Patch, "PUT": item.Put, "DELETE": item.Delete,
		} {
			if op == nil {
				continue
			}
			if op.OperationID == "" || ids[op.OperationID] {
				t.Errorf("missing or duplicate operation ID %q", op.OperationID)
			}
			ids[op.OperationID] = true
			if !web {
				continue
			}
			got = append(got, method+strings.TrimPrefix(path, webRoot))
			if len(op.Security) != 1 || len(op.Security[0]) != 1 || op.Security[0]["jwtAuth"] == nil {
				t.Errorf("wrong security for %s %s", method, path)
			}
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("expected exactly 15 Web operations without /identity, got %v", got)
	}
}

func TestMemoryWebSession(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	store := repo.NewMemoryStore(db)
	a := actor(t, db)
	web := m.Actor{UserID: a.UserID, WebSession: true}
	if _, err := store.ListProjects(t.Context(), web, m.Page{}); err != nil {
		t.Error("valid session denied", err)
	}
	if _, err := store.Identity(t.Context(), web); !errors.Is(err, ierr.ErrNoPermission) {
		t.Error("Web session used Key identity self-check", err)
	}
	a.WebSession = true
	other := actor(t, db)
	for _, bad := range []m.Actor{
		a, {UserID: web.UserID}, {WebSession: true}, {KeyID: a.KeyID},
		{UserID: a.UserID, KeyID: other.KeyID},
	} {
		if _, err := store.ListProjects(t.Context(), bad, m.Page{}); !errors.Is(err, ierr.ErrNoPermission) {
			t.Error("invalid identity allowed", bad, err)
		}
	}
}

func TestMemoryWebAccessQueryFailure(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	a := actor(t, db)
	// 普通认证查询可读，事务内的 SELECT FOR SHARE 会被 PostgreSQL 拒绝。
	tx := db.Begin(&sql.TxOptions{ReadOnly: true})
	must(t, tx.Error)
	t.Cleanup(func() { must(t, tx.Rollback().Error) })
	app, _ := webApp(t, tx, 0)
	user := webUser(t, app, a.UserID)
	raw := user.request("GET", "/project/list", "", ierr.ErrInternal.BizError().Code)
	var result dto.MemoryListProjectsRsp
	must(t, sonic.UnmarshalString(raw, &result))
	if result.Diagnostic == nil || result.Diagnostic.Reason != "request_failed" || result.Items != nil {
		t.Error("failed user check should return only a request failure")
	}
	for _, text := range []string{"FOR SHARE", "SQLSTATE", "read-only", "SELECT"} {
		if strings.Contains(raw, text) {
			t.Error("database error exposed to web session")
		}
	}
}

func TestMemoryWebAccess(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	app, _ := webApp(t, db, 0)
	u := model.User{Name: "keyless", GithubBindID: "keyless", GoogleBindID: "keyless", Permission: enum.PermissionUser}
	must(t, db.Create(&u).Error)
	user := webUser(t, app, u.ID)
	const list = "/project/list"
	if raw := user.request("GET", list, "", 0); !strings.Contains(raw, `"items":[]`) {
		t.Fatal("missing empty project directory")
	}
	const denied = constant.BizErrorCodeNoPermission
	const unauth = constant.BizErrorCodeUnauthorized
	const invalid = constant.BizErrorCodeBadRequest
	anon := webClient{t: t, app: app}
	anon.request("PUT", "/preference", fixture(t, "web_invalid"), unauth)
	expired, err := expiredWebSigner.EncodeToken(u.ID)
	must(t, err)
	anon.token = expired
	anon.request("GET", list, "", unauth)
	webUser(t, app, 0).request("GET", list, "", unauth)
	keyed := actor(t, db)
	anon.token = secret(t, db, keyed)
	anon.request("GET", list, "", unauth)
	mixed, _ := webApp(t, db, keyed.KeyID)
	webUser(t, mixed, keyed.UserID).request("GET", list, "", denied)
	for _, role := range []enum.Permission{enum.PermissionDemo, enum.PermissionPending} {
		a := actor(t, db)
		must(t, db.Model(&model.User{ID: a.UserID}).Update("permission", role).Error)
		webUser(t, app, a.UserID).request("POST", "/project", fixture(t, "web_project"), denied)
	}
	user.request("GET", list+"?webSession=private-spoof", "", invalid)
	user.request("GET", list+"?limit=private-query", "", invalid)
	user.request("PUT", "/preference", fixture(t, "web_invalid"), invalid)
	project := fixture(t, "web_project")
	user.request("POST", "/project", strings.Repeat(" ", 65537-len(project))+project, invalid)
	user.request("POST", "/project", strings.Repeat(" ", 65536-len(project))+project, 0)
	// 复用先前的 JWT 与用户缓存，数据库内降权或删除必须立即生效。
	must(t, db.Model(&u).Update("permission", enum.PermissionPending).Error)
	user.request("GET", list, "", denied)
	deleted := webUser(t, app, keyed.UserID)
	deleted.request("GET", list, "", 0)
	must(t, db.Model(&model.User{ID: keyed.UserID}).Update("deleted_at", 1).Error)
	deleted.request("GET", list, "", denied)
}

//nolint:paralleltest // 替换全局日志，按实际 HTTP 请求逐项核对早期拒绝是否泄漏输入。
func TestMemoryWebBodyValidation(t *testing.T) {
	db := databaseFor(t)
	core, logs := observer.New(zap.InfoLevel)
	original := *logger.Logger()
	*logger.Logger() = *zap.New(core)
	t.Cleanup(func() { *logger.Logger() = original })
	app, _ := webApp(
		t,
		db,
		0,
		middleware.TraceMiddleware(),
		middleware.LogMiddleware(middleware.LogMiddlewareConfig{}),
	)
	const invalid = constant.BizErrorCodeBadRequest
	preference := fixture(t, "web_preference")
	t.Run("body limit without DTO body", func(t *testing.T) {
		user := webUser(t, app, actor(t, db).UserID)
		user.request("PUT", "/preference", preference, 0)
		user.request("POST", "/project", fixture(t, "web_project"), 0)
		var x m.Entry
		must(t, sonic.UnmarshalString(user.request("POST", "?project=private-project", fixture(t, "web_publish"), 0), &x))
		var p m.Project
		must(t, sonic.UnmarshalString(user.request("GET", "/project?name=private-project", "", 0), &p))
		oversize := strings.Repeat(" ", 65537-len(preference)) + preference
		user.request("GET", "/preference", oversize, invalid)
		user.request("DELETE", "/preference?expectedVersion=1", oversize, invalid)
		entry := "?project=private-project&id=" + x.ID + "&expectedVersion=1"
		user.request("DELETE", entry, oversize, invalid)
		remove := "/project?name=private-project&expectedVersion=" + strconv.FormatInt(p.Version, 10)
		user.request("DELETE", remove, oversize, invalid)
		user.request("GET", entry, "", 0)
		var after m.Project
		must(t, sonic.UnmarshalString(user.request("GET", "/project?name=private-project", "", 0), &after))
		if after.Version != p.Version || !strings.Contains(user.request("GET", "/preference", "", 0), "private-preference") {
			t.Error("oversized DELETE changed data")
		}
	})
	for _, tc := range []struct {
		name, wire, want string
	}{
		{name: "invalid utf8", wire: "\xff"},
		{name: "high alone", wire: `\uD800`},
		{name: "low alone", wire: `\udfff`},
		{name: "high then regular", wire: `\uDBFF\u0061`},
		{name: "pair", wire: `\ud83D\uDE80`, want: "🚀"},
		{name: "literal escape", wire: `\\uD800`, want: `\uD800`},
		{name: "replacement", wire: "\uFFFD", want: "\uFFFD"},
		{name: "escaped replacement", wire: `\uFFFD`, want: "\uFFFD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := webUser(t, app, actor(t, db).UserID)
			body := strings.Replace(preference, "private-preference", "private-"+tc.wire, 1)
			var code int
			var want m.Preference
			if tc.want == "" {
				code = invalid
			} else {
				want = m.Preference{Body: "private-" + tc.want, Version: 1}
			}
			user.request("PUT", "/preference", body, code)
			var got m.Preference
			must(t, sonic.UnmarshalString(user.request("GET", "/preference", "", 0), &got))
			if got.Version != want.Version || got.Body != want.Body {
				t.Errorf("unexpected stored preference, version = %d", got.Version)
			}
		})
	}
	var rejected int
	for _, entry := range logs.All() {
		fields := entry.ContextMap()
		if fields["bizErrorCode"] == int64(invalid) {
			rejected++
		}
		raw, err := sonic.MarshalString(fields)
		must(t, err)
		if strings.Contains(raw, "private-") || fields["queryParams"] != nil || fields["requestBytes"] != nil {
			t.Fatal("request data reached the logs")
		}
	}
	if rejected != 8 {
		t.Errorf("logged %d input rejections, want 8", rejected)
	}
}

func TestMemoryWebIsolation(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	app, _ := webApp(t, db, 0)
	a, b := actor(t, db), actor(t, db)
	must(t, db.Model(&model.User{ID: b.UserID}).Update("permission", enum.PermissionAdmin).Error)
	admin := webUser(t, app, b.UserID)
	store := repo.NewMemoryStore(db)
	p, err := store.CreateProject(t.Context(), a, uuid.NewString(), m.Project{Name: "private-project", Description: "A"})
	must(t, err)
	x, err := store.Publish(t.Context(), a, p.Name, input(p.Version))
	must(t, err)
	var own m.Project
	must(t, sonic.UnmarshalString(admin.request("POST", "/project", fixture(t, "web_project"), 0), &own))
	const get = "?project=private-project&expectedVersion=1&id="
	const missing = constant.BizErrorCodeDataNotExists
	if admin.request("GET", get+x.ID, "", missing) != admin.request("GET", get+"m999999", "", missing) {
		t.Fatal("cross-account entry is distinguishable from a missing entry")
	}
	remove := "/project?name=private-project&expectedVersion=" + strconv.FormatInt(own.Version, 10)
	admin.request("DELETE", remove, "", 0)
	recreated := strings.Replace(fixture(t, "web_project"), "1521e07b-dd4c-449d-ab2b-95bd95614836", uuid.NewString(), 1)
	admin.request("POST", "/project", recreated, 0)
	admin.request("DELETE", remove, "", constant.BizErrorCodeResourceLocked)
	admin.request("GET", "/project?name=private-project", "", 0)
	webUser(t, app, a.UserID).request("GET", get+x.ID, "", 0)
}

func TestMemoryWebRoundTrip(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	app, _ := webApp(t, db, 0)
	a := actor(t, db)
	user := webUser(t, app, a.UserID)
	key := secret(t, db, a)
	user.request("POST", "/project", fixture(t, "web_project"), 0)
	var x m.Entry
	must(t, sonic.UnmarshalString(user.request("POST", "?project=private-project", fixture(t, "web_publish"), 0), &x))
	if x.ID == "" || x.Version != 1 {
		t.Fatal("missing publication receipt")
	}
	path := "?project=private-project&id=" + x.ID
	var me dto.MemoryIdentityRsp
	must(t, sonic.UnmarshalString(call(t, app, key, "GET", "/memory/identity", ""), &me))
	if me.UserID != a.UserID || me.LegacyAccess != "write" {
		t.Fatal("CLI identity lost its compatibility field")
	}
	var read m.Entry
	must(t, sonic.UnmarshalString(call(t, app, key, "GET", "/memory"+path+"&expectedVersion=1", ""), &read))
	if read.Body != "private-body 中文👩‍💻\n第二行" || read.ID != x.ID {
		t.Fatal("CLI did not see Web body")
	}
	patch := fixture(t, "cli_update")
	checkMemoryResult(t, call(t, app, key, "PATCH", "/memory"+path, patch), 0)
	// 吊销该 Key 后，CLI 失去访问权，独立的 Web 会话仍能读取刚才提交的版本。
	must(t, db.Model(&model.ProxyAPIKey{}).Where("id = ?", a.KeyID).Update("deleted_at", 1).Error)
	store := repo.NewMemoryStore(db)
	if _, err := store.Get(t.Context(), a, "private-project", x.ID, nil); !errors.Is(err, ierr.ErrNoPermission) {
		t.Fatal("revoked key was not denied", err)
	}
	var updated m.Entry
	must(t, sonic.UnmarshalString(user.request("GET", path+"&expectedVersion=2", "", 0), &updated))
	if updated.Version != 2 || updated.Body != "private-edited" || updated.Status != "done" {
		t.Fatal("Web did not see CLI update")
	}
}
