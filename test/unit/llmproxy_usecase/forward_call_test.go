package llmproxy_usecase

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/hcd233/aris-mass/internal/application/llmproxy/port"
	"github.com/hcd233/aris-mass/internal/application/llmproxy/usecase"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/model"
	"github.com/hcd233/aris-mass/internal/domain/llmproxy/vo"
	"github.com/hcd233/aris-mass/internal/dto"
)

type stubForwardChatProxy struct {
	usecase.OpenAIProxyPort
	chatErr error
}

func (p *stubForwardChatProxy) ForwardChatCompletion(context.Context, vo.UpstreamEndpoint, []byte) (*dto.OpenAIChatCompletion, error) {
	return nil, p.chatErr
}

type stubOpenMessageStreamProxy struct {
	usecase.AnthropicProxyPort
	openErr error
}

func (p *stubOpenMessageStreamProxy) OpenCreateMessageStream(context.Context, vo.UpstreamEndpoint, []byte) (io.ReadCloser, error) {
	return nil, p.openErr
}

func assertForwardUpstreamFail(t *testing.T, result port.Result, err error, submitter *decisionTaskSubmitter, wantUpstream, wantAPI enum.ProtocolType, wantStatus int) {
	t.Helper()
	if result != nil {
		t.Fatalf("result = %T, want nil on upstream failure", result)
	}
	var proxyErr *port.ProxyError
	if !errors.As(err, &proxyErr) {
		t.Fatalf("error = %T (%v), want *port.ProxyError", err, err)
	}
	if proxyErr.StatusCode != wantStatus {
		t.Fatalf("proxy status = %d, want upstream status %d", proxyErr.StatusCode, wantStatus)
	}
	if len(submitter.auditTasks) != 1 {
		t.Fatalf("audit tasks = %d, want 1", len(submitter.auditTasks))
	}
	audit := submitter.auditTasks[0]
	if audit.UpstreamProtocol != wantUpstream || audit.APIProtocol != wantAPI {
		t.Fatalf("audit protocols = %s/%s, want %s/%s", audit.UpstreamProtocol, audit.APIProtocol, wantUpstream, wantAPI)
	}
	if audit.UpstreamStatusCode != wantStatus {
		t.Fatalf("audit status = %d, want %d", audit.UpstreamStatusCode, wantStatus)
	}
}

func TestForwardCall_UpstreamFailAuditAndStatus(t *testing.T) {
	t.Parallel()

	t.Run("response via chat unary fail keeps response audit upstream protocol", func(t *testing.T) {
		t.Parallel()
		upstreamErr := &model.UpstreamError{
			StatusCode: http.StatusTooManyRequests,
			Headers:    map[string]string{"content-type": "application/json"},
			Body:       `{"error":{"message":"upstream rejected"}}`,
		}
		ep := buildCompatEndpoint("chat-only", true, false, false)
		resolver := &mockResolver{resolveEndpoint: ep, resolveModel: buildTestModel()}
		submitter := &decisionTaskSubmitter{}
		uc := usecase.NewOpenAIUseCase(resolver, &mockListModels{}, &stubForwardChatProxy{chatErr: upstreamErr}, &mockAnthropicProxyForOpenAI{}, submitter, nil, nil, nil, nil)

		result, err := uc.CreateResponse(t.Context(), &dto.OpenAICreateResponseRequest{Body: &dto.OpenAICreateResponseReq{
			Model: new("test-alias"),
			Input: &dto.ResponseInput{Text: "hi"},
		}})
		assertForwardUpstreamFail(t, result, err, submitter, enum.ProtocolOpenAIResponse, enum.ProtocolOpenAIResponse, http.StatusTooManyRequests)
	})

	t.Run("chat native stream open fail records chat protocols", func(t *testing.T) {
		t.Parallel()
		upstreamErr := &model.UpstreamError{
			StatusCode: http.StatusBadRequest,
			Headers:    map[string]string{"content-type": "application/json"},
			Body:       `{"error":{"message":"bad request"}}`,
		}
		ep := buildCompatEndpoint("chat-native", true, false, false)
		resolver := &mockResolver{resolveEndpoint: ep, resolveModel: buildTestModel()}
		submitter := &decisionTaskSubmitter{}
		uc := usecase.NewOpenAIUseCase(resolver, &mockListModels{}, &mockOpenAIProxy{openChatStreamErr: upstreamErr}, &mockAnthropicProxyForOpenAI{}, submitter, nil, nil, nil, nil)

		result, err := uc.CreateChatCompletion(t.Context(), &dto.OpenAIChatCompletionRequest{Body: &dto.OpenAIChatCompletionReq{
			Model:    "test-alias",
			Messages: []*dto.OpenAIChatCompletionMessageParam{{Role: enum.RoleUser, Content: &dto.OpenAIMessageContent{Text: "hi"}}},
			Stream:   new(true),
		}})
		assertForwardUpstreamFail(t, result, err, submitter, enum.ProtocolOpenAIChatCompletion, enum.ProtocolOpenAIChatCompletion, http.StatusBadRequest)
	})

	t.Run("chat via anthropic stream open fail records anthropic upstream protocol", func(t *testing.T) {
		t.Parallel()
		upstreamErr := &model.UpstreamError{
			StatusCode: http.StatusServiceUnavailable,
			Headers:    map[string]string{"content-type": "application/json"},
			Body:       `{"error":{"message":"unavailable"}}`,
		}
		ep := buildCompatEndpoint("anthropic-only", false, false, true)
		resolver := &mockResolver{resolveEndpoint: ep, resolveModel: buildTestModel()}
		submitter := &decisionTaskSubmitter{}
		uc := usecase.NewOpenAIUseCase(resolver, &mockListModels{}, &mockOpenAIProxy{}, &stubOpenMessageStreamProxy{openErr: upstreamErr}, submitter, nil, nil, nil, nil)

		result, err := uc.CreateChatCompletion(t.Context(), &dto.OpenAIChatCompletionRequest{Body: &dto.OpenAIChatCompletionReq{
			Model:    "test-alias",
			Messages: []*dto.OpenAIChatCompletionMessageParam{{Role: enum.RoleUser, Content: &dto.OpenAIMessageContent{Text: "hi"}}},
			Stream:   new(true),
		}})
		assertForwardUpstreamFail(t, result, err, submitter, enum.ProtocolAnthropicMessage, enum.ProtocolOpenAIChatCompletion, http.StatusServiceUnavailable)
	})
}
