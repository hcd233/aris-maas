package metrics

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/bytedance/sonic"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/application/metrics/query"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/inflight"
	"github.com/hcd233/aris-maas/internal/config"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/handler"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/model"
	"github.com/hcd233/aris-maas/internal/infrastructure/jwt"
	"github.com/hcd233/aris-maas/internal/middleware"
	"github.com/hcd233/aris-maas/internal/router"
)

const e2eRouteProbeSuffix = "/e2e-activity-route"

type e2eRouteProbeRsp struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func runtimeAPI(t *testing.T, tracker *inflight.Tracker) (url string, tokens []string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	requireOK(t, err)
	sqlDB, err := db.DB()
	requireOK(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	requireOK(t, db.AutoMigrate(&model.User{}))
	cache := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = cache.Close() })
	secret, ttl := config.JwtAccessTokenSecret, config.JwtAccessTokenExpired
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = "runtime-test-only", time.Hour
	signer := jwt.NewAccessTokenSigner()
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = secret, ttl
	tokens = []string{""}
	for i, p := range []enum.Permission{enum.PermissionDemo, enum.PermissionUser, enum.PermissionAdmin} {
		id := uint(i + 1)
		requireOK(t, db.Create(&model.User{ID: id, Permission: p, Name: string(p), GoogleBindID: string(p), GithubBindID: string(p)}).Error)
		token, err := signer.EncodeToken(id)
		requireOK(t, err)
		tokens = append(tokens, token)
	}
	app := api.NewFiberApp()
	app.Use(middleware.TraceMiddleware(), middleware.CompressMiddleware(), middleware.InflightMiddleware(tracker))
	h := api.NewHumaAPI(app)
	router.RegisterWebAPIRoutes(huma.NewGroup(h, constant.WebAPIPrefix), router.APIRouterDependencies{
		DB: db, Cache: cache, AccessSigner: signer,
		MetricsHandler: handler.NewMetricsHandler(handler.MetricsDependencies{RuntimeMetrics: query.NewRuntimeMetricsHandler(nil)}),
		TokenHandler:   struct{ handler.TokenHandler }{}, Oauth2Handler: struct{ handler.Oauth2Handler }{},
		UserHandler: struct{ handler.UserHandler }{}, DemoHandler: struct{ handler.DemoHandler }{},
		APIKeyHandler: struct{ handler.APIKeyHandler }{}, SessionHandler: struct{ handler.SessionHandler }{},
		EndpointHandler: struct{ handler.EndpointHandler }{}, ModelHandler: struct{ handler.ModelHandler }{},
		UpstreamHandler: struct{ handler.UpstreamHandler }{}, AuditHandler: struct{ handler.AuditHandler }{},
		CronHandler: struct{ handler.CronHandler }{}, TriggerHandler: struct{ handler.TriggerHandler }{},
		PlaygroundHandler: struct{ handler.PlaygroundHandler }{}, DatasetHandler: struct{ handler.DatasetHandler }{},
	})
	huma.Register(h, huma.Operation{
		OperationID: "e2eRouteProbe",
		Method:      http.MethodGet,
		Path:        constant.WebAPIPrefix + e2eRouteProbeSuffix,
	}, func(_ context.Context, _ *dto.EmptyReq) (*e2eRouteProbeRsp, error) {
		return new(e2eRouteProbeRsp), nil
	})
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	requireOK(t, err)
	done := make(chan error, 1)
	go func() { done <- app.Listener(l, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() {
		tracker.BeginDrain()
		if err := app.ShutdownWithTimeout(5 * time.Second); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return "http://" + l.Addr().String() + "/api/web/v1/metrics/runtime", tokens
}

func TestRuntimeActivityHTTP(t *testing.T) {
	t.Parallel()
	tracker := inflight.NewTracker()
	base, tokens := runtimeAPI(t, tracker)
	client := &http.Client{Timeout: 8 * time.Second}
	defer client.CloseIdleConnections()
	request := func(token, body string) *http.Response {
		t.Helper()
		method, path := http.MethodGet, "/activity/stream"
		if body != "" {
			method, path = http.MethodPost, "/trace/capture"
		}
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, strings.NewReader(body))
		requireOK(t, err)
		if body == "" {
			req.Header.Set("Accept", "text/event-stream")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		requireOK(t, err)
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("missing no-store on %s", path)
		}
		return resp
	}
	read := func(token, body string) dto.RuntimeTraceCaptureRsp {
		t.Helper()
		resp := request(token, body)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		requireOK(t, err)
		var rsp dto.RuntimeTraceCaptureRsp
		requireOK(t, sonic.Unmarshal(b, &rsp))
		return rsp
	}
	fixture, err := os.ReadFile("fixtures/requests/capture.json")
	requireOK(t, err)
	body := strings.ReplaceAll(string(fixture), "REQUEST_ID", uuid.NewString())
	wrong := strings.ReplaceAll(body, "BOOT_ID", uuid.NewString())
	for i, code := range []int{10001, 10002, 10002} {
		for _, input := range []string{"", wrong} {
			rsp := read(tokens[i], input)
			if rsp.Error == nil || rsp.Error.Code != code {
				t.Fatalf("identity %d must be denied: %+v", i, rsp.Error)
			}
		}
	}
	admin := tokens[3]
	rsp := read(admin, wrong)
	if rsp.Error == nil || rsp.Error.Code != 10003 {
		t.Fatalf("wrong process accepted: %+v", rsp.Error)
	}
	stream := request(admin, "")
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK || stream.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("unexpected stream response: %s %v", stream.Status, stream.Header)
	}
	if stream.Header.Get("X-Accel-Buffering") != "no" || stream.Header.Get("Content-Encoding") != "" {
		t.Fatalf("unexpected stream headers: %v", stream.Header)
	}
	reader := bufio.NewReader(stream.Body)
	next := func() activity.Frame {
		t.Helper()
		line, err := reader.ReadBytes('\n')
		requireOK(t, err)
		data, ok := bytes.CutPrefix(line, []byte("data: "))
		if !ok {
			t.Fatalf("expected SSE data, got %q", line)
		}
		end, err := reader.ReadByte()
		requireOK(t, err)
		if end != '\n' {
			t.Fatalf("expected blank line after SSE data, got %q", end)
		}
		var frame activity.Frame
		requireOK(t, sonic.Unmarshal(data, &frame))
		return frame
	}
	first := next()
	if first.Type != "snapshot" || first.Seq != 0 || first.Tasks == nil || len(first.Tasks) != 0 || first.BootID == "" {
		t.Fatalf("invalid snapshot %+v", first)
	}
	activity.End(activity.Start(t.Context(), "responses", "processing"), "ok")
	batch := next()
	if batch.Type != "batch" || batch.Seq != 1 || len(batch.Events) != 2 || batch.Events[1].Outcome != "ok" {
		t.Fatalf("unexpected events %+v", batch)
	}
	if heartbeat := next(); heartbeat.Type != "heartbeat" || heartbeat.Seq != 2 || heartbeat.AtMs <= batch.AtMs {
		t.Fatalf("missing playback boundary after last event: %+v", heartbeat)
	}
	valid := strings.ReplaceAll(body, "BOOT_ID", first.BootID)
	for _, ms := range []string{"0", "999", "5001"} {
		invalid := strings.Replace(valid, "1000", ms, 1)
		if bad := read(admin, invalid); bad.Error == nil || bad.Error.Code != 10006 {
			t.Fatalf("invalid duration %s: %+v", ms, bad.Error)
		}
	}
	rsp = read(admin, valid)
	if rsp.Error != nil || rsp.BootID != first.BootID || rsp.Pod != first.Pod || len(rsp.Segments) == 0 {
		t.Fatalf("capture failed: %v, %d segments", rsp.Error, len(rsp.Segments))
	}
	rsp = read(admin, valid)
	if rsp.Error == nil || rsp.Error.Code != 10004 {
		t.Fatalf("duplicate accepted: %+v", rsp.Error)
	}
	const metricsSuffix = "/metrics/runtime"
	probeURL := strings.TrimSuffix(base, metricsSuffix) + e2eRouteProbeSuffix + "?token=secret-e2e"
	probeReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, probeURL, http.NoBody)
	requireOK(t, err)
	probeResp, err := client.Do(probeReq)
	requireOK(t, err)
	_, err = io.Copy(io.Discard, probeResp.Body)
	requireOK(t, err)
	_ = probeResp.Body.Close()

	var collected []activity.Event
	foundRoute := false
	wantRoute := http.MethodGet + " " + constant.WebAPIPrefix + e2eRouteProbeSuffix
	for range 20 {
		frame := next()
		collected = append(collected, frame.Events...)
		for _, ev := range frame.Events {
			if ev.Type == "route" && ev.Route == wantRoute {
				foundRoute = true
			}
		}
		if foundRoute {
			break
		}
	}
	if !foundRoute {
		t.Fatalf("route label missing on live HTTP stream: %+v", collected)
	}
	collectedJSON, err := sonic.Marshal(collected)
	requireOK(t, err)
	if bytes.Contains(collectedJSON, []byte("secret-e2e")) {
		t.Fatalf("query secret leaked to activity stream: %s", collectedJSON)
	}

	tracker.BeginDrain()
	_, err = io.Copy(io.Discard, reader)
	requireOK(t, err)
	if activity.Enabled() {
		t.Fatal("observer retained after drain")
	}
}
