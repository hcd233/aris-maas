package llmproxy_usecase

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/hcd233/aris-maas/internal/application/llmproxy/port"
	"github.com/hcd233/aris-maas/internal/application/llmproxy/usecase"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/dto"
)

type interruptedChatProxy struct {
	mockOpenAIProxy
	partial *dto.OpenAIChatCompletion
}

func (p *interruptedChatProxy) ReadChatCompletionStream(context.Context, io.ReadCloser, func(*dto.OpenAIChatCompletionChunk) error) (*dto.OpenAIChatCompletion, error) {
	return p.partial, io.ErrUnexpectedEOF
}

type streamTokenReporter struct{ total int64 }

func (r *streamTokenReporter) Report(_ context.Context, tokens int64) {
	r.total += tokens
}

func TestResponseViaChatInterruptedStreamKeepsUsage(t *testing.T) {
	t.Parallel()
	resolver := &mockResolver{resolveEndpoint: buildCompatEndpoint("chat", true, false, false), resolveModel: buildTestModel()}
	proxy := &interruptedChatProxy{partial: &dto.OpenAIChatCompletion{
		Usage: &dto.OpenAICompletionUsage{PromptTokens: 10, PromptCacheHitTokens: new(3), CompletionTokens: 5, TotalTokens: 15},
	}}
	submitter := &recordingTaskSubmitter{}
	uc := usecase.NewOpenAIUseCase(resolver, &mockListModels{}, proxy, &mockAnthropicProxyForOpenAI{}, submitter, nil, nil, nil, nil)
	reporter := &streamTokenReporter{}
	ctx := context.WithValue(t.Context(), constant.CtxKeyTokenUsageReporter, reporter)
	result, err := uc.CreateResponse(ctx, &dto.OpenAICreateResponseRequest{Body: &dto.OpenAICreateResponseReq{
		Model: new("test-alias"), Stream: new(true), Input: &dto.ResponseInput{Text: "test"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	sink := readInterruptedStream(t, result)
	if sink.hasEvent("response.completed") {
		t.Fatalf("interrupted stream events=%v", sink.names)
	}
	if reporter.total != 15 {
		t.Errorf("reported tokens=%d, want 15", reporter.total)
	}
	if len(submitter.audits) != 1 {
		t.Fatalf("audit count=%d, want 1", len(submitter.audits))
	}
	audit := submitter.audits[0]
	if audit.ErrorMessage == "" || audit.InputTokens != 7 || audit.CacheReadInputTokens != 3 || audit.OutputTokens != 5 {
		t.Fatalf("interrupted stream audit=%+v", audit)
	}
}

func TestChatStreamReportsReadFailureAfterWritingErrorFrame(t *testing.T) {
	t.Parallel()

	resolver := &mockResolver{resolveEndpoint: buildTestEndpoint(), resolveModel: buildTestModel()}
	uc := usecase.NewOpenAIUseCase(resolver, &mockListModels{}, &interruptedChatProxy{}, &mockAnthropicProxyForOpenAI{}, &recordingTaskSubmitter{}, nil, nil, nil, nil)
	req := &dto.OpenAIChatCompletionRequest{Body: &dto.OpenAIChatCompletionReq{
		Model: "test-alias", Stream: new(true),
		Messages: []*dto.OpenAIChatCompletionMessageParam{{Role: enum.RoleUser, Content: &dto.OpenAIMessageContent{Text: "test"}}},
	}}
	result, err := uc.CreateChatCompletion(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	readInterruptedStream(t, result)
}

func readInterruptedStream(t *testing.T, result port.Result) *collectSink {
	t.Helper()
	streamResult, ok := result.(*port.StreamResult)
	if !ok {
		t.Fatalf("result = %T, want *port.StreamResult", result)
	}
	stream, err := streamResult.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	sink := &collectSink{}
	if err := stream.Read(t.Context(), sink); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Read returned %v, want io.ErrUnexpectedEOF", err)
	}
	if len(sink.names) == 0 {
		t.Fatal("interrupted stream did not write the protocol error frame")
	}
	return sink
}
