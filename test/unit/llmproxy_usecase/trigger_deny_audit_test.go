package llmproxy_usecase

import (
	"strings"
	"testing"

	"github.com/hcd233/aris-mass/internal/application/llmproxy/usecase"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/dto"
)

func assertDenyAuditTask(t *testing.T, submitter *decisionTaskSubmitter, wantUpstream, wantAPI enum.ProtocolType) {
	t.Helper()
	if len(submitter.auditTasks) != 1 {
		t.Fatalf("audit tasks = %d, want 1", len(submitter.auditTasks))
	}
	if len(submitter.storeTasks) != 0 {
		t.Fatalf("store tasks = %d, want 0 on deny", len(submitter.storeTasks))
	}
	audit := submitter.auditTasks[0]
	if audit.UpstreamStatusCode != 0 {
		t.Fatalf("deny audit UpstreamStatusCode = %d, want zero value (not 200)", audit.UpstreamStatusCode)
	}
	if audit.UpstreamProtocol != wantUpstream || audit.APIProtocol != wantAPI {
		t.Fatalf("deny audit protocols = %s/%s, want %s/%s", audit.UpstreamProtocol, audit.APIProtocol, wantUpstream, wantAPI)
	}
	if audit.ModelID == "" || audit.Endpoint == "" {
		t.Fatalf("deny audit model/endpoint must be set: %+v", audit)
	}
	if !strings.Contains(audit.ErrorMessage, "触发词") {
		t.Fatalf("deny audit ErrorMessage = %q, want trigger word remark", audit.ErrorMessage)
	}
}

func TestTriggerDenyAudit_UpstreamStatusZeroAcrossEntries(t *testing.T) {
	t.Parallel()

	t.Run("openai chat deny", func(t *testing.T) {
		t.Parallel()
		ep := buildCompatEndpoint("chat-native", true, false, false)
		proxy := &mockOpenAIProxy{}
		submitter := &decisionTaskSubmitter{}
		trigger := &fakeTriggerChecker{triggerIDs: []uint{1}, denyIDs: []uint{1}}
		uc := usecase.NewOpenAIUseCase(&mockResolver{resolveEndpoint: ep, resolveModel: buildTestModel()}, &mockListModels{}, proxy, &mockAnthropicProxyForOpenAI{}, submitter, trigger, nil, nil, nil)

		if _, err := uc.CreateChatCompletion(t.Context(), &dto.OpenAIChatCompletionRequest{Body: &dto.OpenAIChatCompletionReq{
			Model:    "test-alias",
			Messages: []*dto.OpenAIChatCompletionMessageParam{{Role: enum.RoleUser, Content: &dto.OpenAIMessageContent{Text: "触发词"}}},
		}}); err != nil {
			t.Fatalf("CreateChatCompletion() error: %v", err)
		}
		assertDenyAuditTask(t, submitter, enum.ProtocolOpenAIChatCompletion, enum.ProtocolOpenAIChatCompletion)
		if proxy.chatUnaryCalled || proxy.chatStreamCalled {
			t.Fatal("upstream must not be called on chat deny")
		}
	})

	t.Run("openai response deny", func(t *testing.T) {
		t.Parallel()
		ep := buildCompatEndpoint("resp-native", false, true, false)
		proxy := &mockOpenAIProxy{}
		submitter := &decisionTaskSubmitter{}
		trigger := &fakeTriggerChecker{triggerIDs: []uint{1}, denyIDs: []uint{1}}
		uc := usecase.NewOpenAIUseCase(&mockResolver{resolveEndpoint: ep, resolveModel: buildTestModel()}, &mockListModels{}, proxy, &mockAnthropicProxyForOpenAI{}, submitter, trigger, nil, nil, nil)

		if _, err := uc.CreateResponse(t.Context(), &dto.OpenAICreateResponseRequest{Body: &dto.OpenAICreateResponseReq{
			Model: new("test-alias"),
			Input: &dto.ResponseInput{Text: "触发词"},
		}}); err != nil {
			t.Fatalf("CreateResponse() error: %v", err)
		}
		assertDenyAuditTask(t, submitter, enum.ProtocolOpenAIResponse, enum.ProtocolOpenAIResponse)
		if proxy.responseUnaryCalled || proxy.responseStreamCalled {
			t.Fatal("upstream must not be called on response deny")
		}
	})

	t.Run("openai decision deny", func(t *testing.T) {
		t.Parallel()
		proxy := &mockOpenAIProxy{}
		submitter := &decisionTaskSubmitter{}
		trigger := &fakeTriggerChecker{triggerIDs: []uint{1}, denyIDs: []uint{1}}
		uc := usecase.NewOpenAIUseCase(&mockResolver{resolveEndpoint: buildDecisionEndpoint(), resolveModel: buildTestModel()}, &mockListModels{}, proxy, &mockAnthropicProxyForOpenAI{}, submitter, trigger, nil, nil, nil)

		if _, err := uc.CreateDecision(t.Context(), newDecisionRequest()); err != nil {
			t.Fatalf("CreateDecision() error: %v", err)
		}
		assertDenyAuditTask(t, submitter, enum.ProtocolOpenAIDecision, enum.ProtocolOpenAIDecision)
		if proxy.decisionUnaryCalled {
			t.Fatal("upstream must not be called on decision deny")
		}
	})

	t.Run("anthropic message deny", func(t *testing.T) {
		t.Parallel()
		mockProxy := &mockAnthropicProxyForAnthropic{}
		submitter := &decisionTaskSubmitter{}
		trigger := &fakeTriggerChecker{triggerIDs: []uint{1}, denyIDs: []uint{1}}
		uc := usecase.NewAnthropicUseCase(&mockResolver{resolveEndpoint: buildAnthropicTestEndpoint(), resolveModel: buildAnthropicTestModel()}, &mockAnthropicListModels{}, &mockAnthropicCountTokens{}, mockProxy, &mockOpenAIProxy{}, submitter, trigger, nil, nil, nil)

		if _, err := uc.CreateMessage(t.Context(), &dto.AnthropicCreateMessageRequest{Body: &dto.AnthropicCreateMessageReq{
			Model:    "claude-alias",
			Messages: []*dto.AnthropicMessageParam{{Role: enum.RoleUser, Content: &dto.AnthropicMessageContent{Text: "触发词"}}},
		}}); err != nil {
			t.Fatalf("CreateMessage() error: %v", err)
		}
		assertDenyAuditTask(t, submitter, enum.ProtocolAnthropicMessage, enum.ProtocolAnthropicMessage)
		if mockProxy.messageUnaryCalled || mockProxy.messageStreamCalled {
			t.Fatal("upstream must not be called on message deny")
		}
	})
}
