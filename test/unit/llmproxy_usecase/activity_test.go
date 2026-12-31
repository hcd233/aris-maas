package llmproxy_usecase

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3"
	"github.com/hcd233/aris-maas/internal/api"
	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/application/llmproxy/port"
	"github.com/hcd233/aris-maas/internal/application/llmproxy/usecase"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/model"
	"github.com/hcd233/aris-maas/internal/domain/llmproxy/service"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/infrastructure/pool"
	"github.com/hcd233/aris-maas/internal/middleware"
	"github.com/hcd233/aris-maas/internal/util"
)

func observeProxy(t *testing.T) *activity.Subscription {
	t.Helper()
	sub := activity.Subscribe()
	if sub == nil {
		t.Fatal("activity subscription unavailable")
	}
	t.Cleanup(sub.Close)
	sub.Snapshot()
	return sub
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestProxyStreamActivity(t *testing.T) {
	// 已停止的池会同步拒绝两项写入，验证子任务和父流的终态互不影响。
	pm := pool.NewPoolManager(nil, nil, nil, nil, nil)
	pm.Stop()
	uc := usecase.NewOpenAIUseCase(
		&mockResolver{resolveEndpoint: buildTestEndpoint(), resolveModel: buildTestModel()},
		&mockListModels{},
		&mockOpenAIProxy{},
		&mockAnthropicProxyForOpenAI{},
		pm, nil, nil, nil, nil,
	)
	sub := observeProxy(t)
	app := fiber.New()
	app.Use(middleware.TraceMiddleware())
	const path = constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIChatCompletions
	huma.Post(api.NewHumaAPI(app), path, func(ctx context.Context, _ *dto.EmptyReq) (*huma.StreamResponse, error) {
		if util.CtxValueString(ctx, constant.CtxKeyTraceID) == "" {
			t.Error("Huma lost Fiber trace ID")
		}
		req := &dto.OpenAIChatCompletionRequest{Body: &dto.OpenAIChatCompletionReq{
			Model: "test-alias", Stream: new(true),
			Messages: []*dto.OpenAIChatCompletionMessageParam{{
				Role: enum.RoleUser, Content: &dto.OpenAIMessageContent{Text: "secret"},
			}},
		}}
		result, err := uc.CreateChatCompletion(ctx, req)
		return response.AdaptProxyResult(ctx, result, err, nil)
	})
	res, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, http.NoBody))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Fatal(err)
	}
	events := sub.Next().Events
	ids := map[string]string{}
	outcomes := map[string]string{}
	phases := []string{}
	for _, e := range events {
		switch e.Type {
		case "start":
			ids[e.Op] = e.TaskID
			if e.Op == "sse" && e.ParentTaskID != ids["chat_completions"] {
				t.Fatalf("stream lost parent: %+v", e)
			}
			if (e.Op == "message_store" || e.Op == "audit") && e.ParentTaskID != ids["sse"] {
				t.Fatalf("wrong store parent: %+v", e)
			}
		case "phase":
			if e.TaskID == ids["sse"] {
				phases = append(phases, e.Phase)
			}
		case "pulse":
			if e.TaskID == ids["sse"] && !slices.Contains(phases, "pulse") {
				phases = append(phases, "pulse")
			}
		case "end":
			outcomes[e.TaskID] = e.Outcome
		}
	}
	if !slices.Equal(phases, []string{"waiting_first_chunk", "streaming", "pulse"}) {
		t.Fatalf("stream phases: %+v", events)
	}
	for op, want := range map[string]string{"chat_completions": "handed_off", "sse": "ok", "message_store": "rejected", "audit": "rejected"} {
		if got := outcomes[ids[op]]; got != want {
			t.Errorf("%s ended as %q, want %q: %+v", op, got, want, events)
		}
	}
}

type failedStream struct{ fakeStream }

func (*failedStream) Read(_ context.Context, sink port.EventSink) error {
	return sink.WriteEvent(enum.ResponseStreamEventFailed, []byte("{}"))
}

func writeProxyStream(c fiber.Ctx, result port.Result) error {
	r, err := response.AdaptProxyResult(c.Context(), result, nil, nil)
	if err != nil {
		return err
	}
	r.Body(humafiber.NewContext(&huma.Operation{}, c))
	return nil
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestProxyActivityCancellationAndExclusions(t *testing.T) {
	sub := observeProxy(t)
	app := fiber.New()
	app.Use(middleware.TraceMiddleware())
	app.Use(func(c fiber.Ctx) error {
		var stream port.Stream
		switch c.Path() {
		case constant.AnthropicProxyPrefix + constant.UpstreamPathAnthropicMessages:
			stream = &fakeStream{readErr: context.Canceled}
		case constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIResponses:
			stream = &failedStream{}
		default:
			return c.SendStatus(fiber.StatusOK)
		}
		return writeProxyStream(c, &port.StreamResult{Open: func() (port.Stream, error) {
			return stream, nil
		}})
	})
	for _, path := range []string{
		constant.RoutePathHealth,
		constant.WebAPIPrefix + "/metrics/runtime/activity/stream",
		constant.WebAPIPrefix + "/metrics/runtime/trace/capture",
		constant.AnthropicProxyPrefix + constant.UpstreamPathAnthropicMessages,
		constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIResponses,
	} {
		res, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, http.NoBody))
		if err != nil {
			t.Fatal(err)
		}
		if err := res.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	events := sub.Next().Events
	var starts, canceled, failed int
	for _, e := range events {
		if e.Type == "start" {
			starts++
		}
		switch e.Outcome {
		case "canceled":
			canceled++
		case "error":
			failed++
		}
	}
	if starts != 4 || canceled != 1 || failed != 1 {
		t.Fatalf("unexpected request or stream outcome: %+v", events)
	}
}

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestProxyActivityFallback(t *testing.T) {
	sub := observeProxy(t)
	uc := usecase.NewOpenAIUseCase(
		&multiCandidateResolver{cands: []service.Candidate{decisionCandidate(t, 1, "one"), decisionCandidate(t, 2, "two")}},
		&mockListModels{},
		&sequencedDecisionProxy{errs: []error{&model.UpstreamError{StatusCode: http.StatusBadGateway}}},
		&mockAnthropicProxyForOpenAI{},
		&recordingTaskSubmitter{}, nil, nil, nil, nil,
	)
	ctx := activity.Start(t.Context(), "decisions", "processing")
	defer activity.End(ctx, "ok")
	if _, err := uc.CreateDecision(ctx, newDecisionRequest()); err != nil {
		t.Fatal(err)
	}
	var attempts []int
	var switched bool
	for _, e := range sub.Next().Events {
		switch e.Phase {
		case "attempt":
			attempts = append(attempts, e.Attempt)
		case "fallback":
			switched = true
		}
	}
	if !switched || !slices.Equal(attempts, []int{1, 2}) {
		t.Fatalf("switched=%t, attempts=%v", switched, attempts)
	}
}
