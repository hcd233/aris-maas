package memory_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-mass/internal/application/memory/port"
	"github.com/hcd233/aris-mass/internal/common/constant"
	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	"github.com/hcd233/aris-mass/internal/dto"
	"github.com/hcd233/aris-mass/internal/handler"
	"github.com/hcd233/aris-mass/internal/logger"
	"github.com/hcd233/aris-mass/internal/middleware"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type cliIdentity struct{}

func (cliIdentity) Identity(context.Context, m.Actor) (m.Identity, error) {
	return m.Identity{UserID: 42}, nil
}

func TestMemoryWebExcludesCLIIdentity(t *testing.T) {
	t.Parallel()
	cli := handler.NewMemoryHandler(port.Service{CLI: cliIdentity{}})
	web := cli.ForWeb()
	req := &dto.MemoryIdentityReq{}
	denied, err := web.HandleMemoryIdentity(t.Context(), req)
	if err != nil || denied.Body.Diagnostic == nil || denied.Body.Diagnostic.Reason != "permission_denied" {
		t.Fatalf("web identity = %+v, err = %v", denied, err)
	}
	got, err := cli.HandleMemoryIdentity(t.Context(), req)
	if err != nil || got.Body.UserID != 42 {
		t.Fatalf("cli identity = %+v, err = %v", got, err)
	}
}

//nolint:paralleltest // 临时替换全局日志以隔离并捕获每个请求的字段。
func TestMemoryWebPrivacy(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	original := *logger.Logger()
	*logger.Logger() = *zap.New(core)
	t.Cleanup(func() { *logger.Logger() = original })

	const root = "/api/web/v1/memory"
	app := fiber.New()
	app.Use(middleware.TraceMiddleware(), middleware.LogMiddleware(middleware.LogMiddlewareConfig{}))
	app.Post(root, func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })
	// 模拟鉴权前被拒绝，尚无业务路由模板可用。
	app.Use(func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusServiceUnavailable) })
	for _, path := range []string{
		root, root + "/project/list", "/API/Web/V1/Memory/preference",
		"/api/web/v1/%6demory/list", root + "/../other", root + "-other",
		"/api/web/v1/other/../memory", "/api/web/v1/agent/../other", "/api/cli/v1/agent/../other",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				path+"?model=private-query&limit=93571",
				strings.NewReader(`{"model":"private-model","body":"private-body"}`),
			)
			req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
			req.Header.Set(fiber.HeaderAuthorization, "Bearer private-token")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			private := path != root+"-other"
			if (resp.Header.Get(fiber.HeaderCacheControl) == "no-store") != private {
				t.Errorf("unexpected cache policy: %s", resp.Header.Get(fiber.HeaderCacheControl))
			}
			entries := logs.TakeAll()
			if len(entries) != 1 {
				t.Fatalf("expected one request log, got %d", len(entries))
			}
			fields := entries[0].ContextMap()
			trace := resp.Header.Get(constant.HTTPHeaderTraceID)
			if trace == "" || fields["traceID"] != trace || fields["event"] != "http.request.finished" ||
				fields["status"] != int64(resp.StatusCode) || fields["durationMs"] == nil {
				t.Error("missing safe HTTP result fields")
			}
			if path == root && fields["path"] != root {
				t.Error("missing matched route template")
			}
			if !private {
				if fields["queryParams"] == nil || fields["requestParams"] == nil {
					t.Error("unrelated route lost normal request logging")
				}
				return
			}
			raw, err := sonic.MarshalString(fields)
			if err != nil {
				t.Fatal(err)
			}
			for _, marker := range []string{"private-", `"93571"`, "queryParams", "requestParams", "requestBytes"} {
				if strings.Contains(raw, marker) {
					t.Errorf("request field %q reached logs", marker)
				}
			}
		})
	}
}
