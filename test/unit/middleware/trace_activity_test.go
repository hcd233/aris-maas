package middleware_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"

	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/middleware"
)

type routeTestReq struct{}

type routeTestRsp struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestTraceActivityRouteLabels(t *testing.T) {
	sub := activity.Subscribe()
	if sub == nil {
		t.Fatal("activity subscription unavailable")
	}
	t.Cleanup(sub.Close)
	sub.Snapshot()

	app := fiber.New()
	app.Use(middleware.TraceMiddleware())
	h := api.NewHumaAPI(app)
	handler := func(context.Context, *routeTestReq) (*routeTestRsp, error) { return &routeTestRsp{}, nil }

	web := huma.NewGroup(h, constant.WebAPIPrefix)
	huma.Register(web, huma.Operation{
		OperationID: "testActivityRouteSession",
		Method:      http.MethodGet,
		Path:        "/session/{id}",
	}, handler)
	cli := huma.NewGroup(h, constant.CLIAPIPrefix)
	huma.Register(cli, huma.Operation{
		OperationID: "testActivityRoutePoll",
		Method:      http.MethodPost,
		Path:        "/agent/poll",
	}, handler)
	metrics := huma.NewGroup(h, constant.WebAPIPrefix+constant.RoutePathMetrics)
	huma.Register(metrics, huma.Operation{
		OperationID: "testActivityRouteMetrics",
		Method:      http.MethodGet,
		Path:        "/runtime",
	}, handler)

	for _, tc := range [][2]string{
		{http.MethodGet, "/api/web/v1/session/12345?token=supersecret"},
		{http.MethodPost, "/api/cli/v1/agent/poll"},
		{http.MethodGet, "/api/web/v1/metrics/runtime"},
	} {
		req := httptest.NewRequestWithContext(t.Context(), tc[0], tc[1], http.NoBody)
		res, err := app.Test(req, fiber.TestConfig{Timeout: 0})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, res.Body); err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}

	frame := sub.Next()
	data, err := sonic.Marshal(frame)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("GET /api/web/v1/session/:id")) ||
		!bytes.Contains(data, []byte("POST /api/cli/v1/agent/poll")) {
		t.Fatalf("missing concrete route labels: %s", data)
	}
	for _, secret := range []string{"supersecret", "12345", "/api/web/v1/metrics/runtime"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatalf("unsafe or unexpected data %q in activity frame: %s", secret, data)
		}
	}

	starts := map[string]string{}
	for _, ev := range frame.Events {
		if ev.Type == "start" {
			starts[ev.TaskID] = ev.Op
		}
	}
	for _, ev := range frame.Events {
		if ev.Type != "route" {
			continue
		}
		op, ok := starts[ev.TaskID]
		if !ok || (op != constant.ActivityOpWebAPI && op != constant.ActivityOpCLIAPI) {
			t.Fatalf("route event without matching start: %+v", ev)
		}
		if ev.Phase != "" {
			t.Fatalf("route event must not change phase: %+v", ev)
		}
	}
}
