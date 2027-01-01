package transport_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/inflight"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/infrastructure/transport"
)

func TestChatDoneReleasesOpenStream(t *testing.T) { //nolint:paralleltest // modifies global config
	setSubscriptionGuardConfig(t, 1, time.Second)
	guard := transport.NewEndpointGuard(nil)
	lease, err := guard.Allow(t.Context(), subscriptionEndpoint("https://example.invalid", 7))
	if err != nil {
		t.Fatal(err)
	}
	reader, writer := io.Pipe()
	defer writer.Close()
	proxy := transport.NewOpenAIProxy(inflight.NewTracker(), guard)
	result := make(chan error, 1)
	go func() {
		_, err := proxy.ReadChatCompletionStream(t.Context(), guard.BindLease(reader, lease, true), func(*dto.OpenAIChatCompletionChunk) error { return nil })
		result <- err
	}()
	if _, err := io.WriteString(writer, `data: {"choices":[{"index":0,"delta":{"content":"ok"}}]}`+"\n\ndata: [DONE]\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil || guard.InFlight(7) != 0 {
			t.Fatalf("stream err=%v active=%d", err, guard.InFlight(7))
		}
	case <-time.After(time.Second):
		t.Fatal("reader waited for upstream to close after done")
	}
}

func TestChatCompatibilityRequiresAllFinishes(t *testing.T) {
	t.Parallel()
	const partial = `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"},{"index":1,"delta":{"content":"x"}}]}` + "\n\n"
	const end = `data:{"choices":[{"index":1,"finish_reason":"length"}]}`
	proxy := transport.NewOpenAIProxy(inflight.NewTracker(), transport.NewEndpointGuard(nil))
	for _, suffix := range []string{"", end} {
		_, err := proxy.ReadChatCompletionStream(t.Context(), io.NopCloser(strings.NewReader(partial+suffix)), func(*dto.OpenAIChatCompletionChunk) error { return nil })
		if suffix == "" && !errors.Is(err, io.ErrUnexpectedEOF) || suffix != "" && err != nil {
			t.Errorf("suffix=%q err=%v", suffix, err)
		}
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestChatOversizedLineStopsBeforeEOF(t *testing.T) {
	t.Parallel()
	// 无换行的注释行不能依赖 data 解码限额，也不能读到上游主动关闭。
	reader, writer := io.Pipe()
	defer writer.Close()
	stream := io.NopCloser(io.MultiReader(
		strings.NewReader(":"),
		io.LimitReader(zeroReader{}, constant.MaxUpstreamResponseBytes),
		reader,
	))
	proxy := transport.NewOpenAIProxy(inflight.NewTracker(), transport.NewEndpointGuard(nil))
	result := make(chan error, 1)
	go func() {
		_, err := proxy.ReadChatCompletionStream(t.Context(), stream, func(*dto.OpenAIChatCompletionChunk) error {
			return nil
		})
		result <- err
	}()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("accepted oversized comment")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked on an open connection after exceeding the event limit by one byte")
	}
}

func TestChatLongLinesKeepDataAcrossBuffers(t *testing.T) {
	t.Parallel()
	content := strings.Repeat("x", 8<<10)
	body := ":" + content + "\r\n" +
		`data: {"choices":[{"index":0,"delta":{"content":"` + content + `"},"finish_reason":"stop"}]}`
	proxy := transport.NewOpenAIProxy(inflight.NewTracker(), transport.NewEndpointGuard(nil))
	c, err := proxy.ReadChatCompletionStream(t.Context(), io.NopCloser(strings.NewReader(body)), func(*dto.OpenAIChatCompletionChunk) error { return nil })
	if err != nil || len(c.Choices) != 1 || c.Choices[0].Message.Content.Text != content {
		t.Fatalf("long data line was not preserved: %v", err)
	}
}

func TestChatMultilineDataIsOneChunk(t *testing.T) {
	t.Parallel()
	const body = "event: message\r\ndata: {\"choices\":[\r\n:heartbeat\r\n" +
		`data:{"index":0,"delta":{"content":"ok"}}]}` + "\r\n\r\ndata: [DONE]"
	proxy := transport.NewOpenAIProxy(inflight.NewTracker(), transport.NewEndpointGuard(nil))
	var calls int
	c, err := proxy.ReadChatCompletionStream(t.Context(), io.NopCloser(strings.NewReader(body)), func(*dto.OpenAIChatCompletionChunk) error {
		calls++
		return nil
	})
	if err != nil || calls != 1 || len(c.Choices) != 1 || c.Choices[0].Message.Content.Text != "ok" {
		t.Fatalf("calls=%d completion=%+v err=%v", calls, c, err)
	}
}

func TestChatErrorEventOnlyMergesSameEventUsage(t *testing.T) {
	t.Parallel()
	const payload = `data: {"choices":[{"index":0,"delta":{"content":"secret"}}],"usage":{"prompt_tokens":7}}`
	const multiline = "event:error\r\n" + `data: {"error":{"message":"secret"},` + "\r\n" +
		`data:"usage":{"prompt_tokens":7}}` + "\r\n\r\n"
	for _, tc := range []struct {
		name, body string
		hasUsage   bool
	}{
		{name: "empty event", body: "event: error\n\n" + payload},
		{name: "empty at eof", body: "event:error"},
		{name: "usage at eof", body: "event:error\n:comment\n" + payload, hasUsage: true},
		{name: "multiline data", body: multiline + payload, hasUsage: true},
		{name: "event after data", body: payload + "\r\nevent: error\r\n\r\n", hasUsage: true},
		{name: "event after data at eof", body: payload + "\nevent:error", hasUsage: true},
		{name: "event between data", body: `data: {"error":"secret",` + "\nevent:error\n" + `data:"usage":{"prompt_tokens":7}}`, hasUsage: true},
		{name: "malformed error", body: "event: error\ndata: secret\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			proxy := transport.NewOpenAIProxy(inflight.NewTracker(), transport.NewEndpointGuard(nil))
			stream := io.NopCloser(strings.NewReader(tc.body))
			c, err := proxy.ReadChatCompletionStream(t.Context(), stream, func(*dto.OpenAIChatCompletionChunk) error {
				t.Error("forwarded error payload")
				return nil
			})
			if err == nil || strings.Contains(err.Error(), "secret") || len(c.Choices) != 0 {
				t.Fatalf("error event returned choices=%v err=%v", c.Choices, err)
			}
			if (c.Usage != nil) != tc.hasUsage || c.Usage != nil && c.Usage.PromptTokens != 7 {
				t.Fatalf("unexpected usage: %+v", c.Usage)
			}
		})
	}
}
