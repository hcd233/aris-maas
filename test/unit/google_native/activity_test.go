package google_native_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/hcd233/aris-maas/internal/application/llmproxy/usecase"
	"github.com/hcd233/aris-maas/internal/common/activity"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/domain/llmproxy/aggregate"
	"github.com/hcd233/aris-maas/internal/domain/llmproxy/service"
)

//nolint:paralleltest // 活动订阅汇集整个进程的事件，断言时需与其他请求隔离。
func TestGoogleStreamActivity(t *testing.T) {
	sub := activity.Subscribe()
	if sub == nil {
		t.Fatal("activity subscription unavailable")
	}
	defer sub.Close()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": heartbeat\n\ndata: {\"event_type\":\"content.delta\"}\n\ndata: {\"event_type\":\"interaction.completed\"}\n\n")
	}))
	defer up.Close()
	ep, err := aggregate.CreateEndpoint(
		1, "g", "", "", "up-key", false, false, false, false, enum.EndpointAuthAPIKey,
		aggregate.GoogleConfig{BaseURL: up.URL, Enabled: true},
	)
	if err != nil {
		t.Fatal(err)
	}
	m, err := aggregate.CreateModel(2, "my-gemini", "real-model", 1, true, 0, 0, []enum.InputModality{"text"})
	if err != nil {
		t.Fatal(err)
	}
	u := usecase.NewGoogleNative(resolver{c: service.Candidate{Endpoint: ep, Model: m}}, newProxy(), nil, new(recorder))
	ctx := context.WithValue(t.Context(), constant.CtxKeyUserID, uint(7))
	ctx = activity.Start(ctx, "interactions", "processing")
	r, err := u.CreateInteraction(ctx, []byte(`{"model":"my-gemini"}`))
	if err != nil {
		t.Fatal(err)
	}
	activity.End(ctx, "handed_off")
	if r.StreamCtx == nil {
		t.Fatal("missing stream context")
	}
	activity.Begin(r.StreamCtx)
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		t.Fatal(err)
	}
	if err := r.Body.Close(); err != nil {
		t.Fatal(err)
	}
	events := sub.Next().Events
	phases := []string{}
	for _, e := range events {
		if e.Phase != "" {
			phases = append(phases, e.Phase)
		}
	}
	want := []string{"processing", "attempt", "waiting_headers", "headers_received", "queued", "waiting_first_chunk", "streaming"}
	if !slices.Equal(phases, want) || events[len(events)-1].Outcome != "ok" {
		t.Fatalf("unexpected relay events: %+v", events)
	}
}
