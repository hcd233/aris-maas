package converter

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/dto"
)

// ResponseProtocolConverter 以 OpenAI ChatCompletion 作为 OpenAI Response API 的兼容基座。
type ResponseProtocolConverter struct {
	toolTypeMap  map[string]string // Chat function name → original Response tool type
	namespaceMap map[string]string // flattened function name → namespace name
}

func (c *ResponseProtocolConverter) FromResponseRequest(req *dto.OpenAICreateResponseReq) (*dto.OpenAIChatCompletionReq, error) {
	chatReq := &dto.OpenAIChatCompletionReq{
		Model:             lo.FromPtr(req.Model),
		Stream:            req.Stream,
		Temperature:       req.Temperature,
		TopP:              req.TopP,
		TopLogprobs:       req.TopLogprobs,
		Metadata:          req.Metadata,
		ParallelToolCalls: req.ParallelToolCalls,
		PromptCacheKey:    req.PromptCacheKey,
		SafetyIdentifier:  req.SafetyIdentifier,
		Store:             req.Store,
		User:              req.User,
	}
	if req.MaxOutputTokens != nil {
		chatReq.MaxCompletionTokens = new(int(*req.MaxOutputTokens))
	}
	chatReq.PromptCacheRetention = lo.FromPtr(req.PromptCacheRetention)
	chatReq.ServiceTier = lo.FromPtr(req.ServiceTier)
	if req.Reasoning != nil && req.Reasoning.Effort != nil {
		chatReq.ReasoningEffort = *req.Reasoning.Effort
	}
	if req.Text != nil {
		if req.Text.Verbosity != nil {
			chatReq.Verbosity = *req.Text.Verbosity
		}
		if req.Text.Format != nil {
			chatReq.ResponseFormat = responseTextFormatToChat(req.Text.Format)
		}
	}
	if req.StreamOptions != nil {
		chatReq.StreamOptions = &dto.OpenAIChatCompletionStreamOptions{
			IncludeObfuscation: req.StreamOptions.IncludeObfuscation,
			IncludeUsage:       new(true),
		}
	} else if req.Stream != nil && *req.Stream {
		chatReq.StreamOptions = &dto.OpenAIChatCompletionStreamOptions{
			IncludeUsage: new(true),
		}
	}
	if len(req.Tools) > 0 {
		chatReq.Tools = responseToolsToChat(req.Tools)
		c.toolTypeMap = BuildToolTypeMap(req.Tools)
		c.namespaceMap = BuildNamespaceMap(req.Tools)
	}
	if req.ToolChoice != nil {
		chatReq.ToolChoice = responseToolChoiceToChat(req.ToolChoice)
	}

	messages := responseInputToChatMessages(req)
	chatReq.Messages = messages
	return chatReq, nil
}

func (c *ResponseProtocolConverter) ToResponseResponse(completion *dto.OpenAIChatCompletion) (*dto.OpenAICreateResponseRsp, error) {
	if completion == nil {
		return nil, ierr.New(ierr.ErrDTOConvert, "openai chat completion is nil")
	}
	rsp := &dto.OpenAICreateResponseRsp{
		ID:        completion.ID,
		Object:    enum.CompletionObjectResponse,
		CreatedAt: completion.Created,
		Status:    enum.ResponseStatusCompleted,
		Model:     completion.Model,
	}
	if rsp.ID == "" {
		rsp.ID = "resp_" + uuid.New().String()
	}
	if rsp.CreatedAt == 0 {
		rsp.CreatedAt = time.Now().Unix()
	}
	if completion.Usage != nil {
		rsp.Usage = &dto.ResponseUsage{
			InputTokens:  completion.Usage.PromptTokens,
			OutputTokens: completion.Usage.CompletionTokens,
			TotalTokens:  completion.Usage.TotalTokens,
		}
		if rsp.Usage.TotalTokens == 0 {
			rsp.Usage.TotalTokens = rsp.Usage.InputTokens + rsp.Usage.OutputTokens
		}
		if completion.Usage.PromptTokensDetails != nil && completion.Usage.PromptTokensDetails.CachedTokens != nil {
			rsp.Usage.InputTokensDetails = &dto.ResponseInputTokensDetail{
				CachedTokens: *completion.Usage.PromptTokensDetails.CachedTokens,
			}
		}
		if completion.Usage.CompletionTokensDetails != nil && completion.Usage.CompletionTokensDetails.ReasoningTokens != nil {
			rsp.Usage.OutputTokensDetails = &dto.ResponseOutputTokensDetail{
				ReasoningTokens: *completion.Usage.CompletionTokensDetails.ReasoningTokens,
			}
		}
	}
	if len(completion.Choices) == 0 || completion.Choices[0].Message == nil {
		return rsp, nil
	}
	items := chatMessageToResponseOutputs(completion.Choices[0].Message, c.toolTypeMap, c.namespaceMap)
	rsp.Output = items
	return rsp, nil
}

func responseInputToChatMessages(req *dto.OpenAICreateResponseReq) []*dto.OpenAIChatCompletionMessageParam {
	var messages []*dto.OpenAIChatCompletionMessageParam
	if req.Instructions != nil && *req.Instructions != "" {
		messages = append(messages, &dto.OpenAIChatCompletionMessageParam{
			Role:    enum.RoleSystem,
			Content: &dto.OpenAIMessageContent{Text: *req.Instructions},
		})
	}
	if req.Input == nil {
		return messages
	}
	if len(req.Input.Items) == 0 {
		if req.Input.Text != "" {
			messages = append(messages, &dto.OpenAIChatCompletionMessageParam{
				Role:    enum.RoleUser,
				Content: &dto.OpenAIMessageContent{Text: req.Input.Text},
			})
		}
		return messages
	}
	chatMsgs := lo.Flatten(lo.Map(req.Input.Items, func(item *dto.ResponseInputItem, _ int) []*dto.OpenAIChatCompletionMessageParam {
		return responseInputItemToChatMessages(item)
	}))
	messages = append(messages, mergeConsecutiveAssistantMessages(chatMsgs)...)
	return messages
}

func responseInputItemToChatMessages(item *dto.ResponseInputItem) []*dto.OpenAIChatCompletionMessageParam {
	if item == nil {
		return nil
	}
	switch lo.FromPtr(item.Type) {
	case "", enum.ResponseInputItemTypeMessage:
		msg := &dto.OpenAIChatCompletionMessageParam{Role: responseRoleToChat(lo.FromPtr(item.Role))}
		content := responseMessageContentToChat(item.Content)
		msg.Content = content
		if isEmptyAssistantMessage(msg) {
			return nil
		}
		return []*dto.OpenAIChatCompletionMessageParam{msg}
	case enum.ResponseInputItemTypeFunctionCall, enum.ResponseInputItemTypeCustomToolCall:
		return []*dto.OpenAIChatCompletionMessageParam{responseFunctionCallToChat(item)}
	case enum.ResponseInputItemTypeFunctionCallOutput, enum.ResponseInputItemTypeCustomToolCallOutput:
		return []*dto.OpenAIChatCompletionMessageParam{responseFunctionCallOutputToChat(item)}
	case enum.ResponseInputItemTypeReasoning:
		return nil
	}
	return nil
}

func mergeConsecutiveAssistantMessages(msgs []*dto.OpenAIChatCompletionMessageParam) []*dto.OpenAIChatCompletionMessageParam {
	if len(msgs) == 0 {
		return msgs
	}
	merged := make([]*dto.OpenAIChatCompletionMessageParam, 0, len(msgs))
	var pending *dto.OpenAIChatCompletionMessageParam
	flushPending := func() {
		if pending != nil && !isEmptyAssistantMessage(pending) {
			merged = append(merged, pending)
		}
		pending = nil
	}
	for _, msg := range msgs {
		if msg == nil {
			continue
		}
		if msg.Role != enum.RoleAssistant {
			flushPending()
			merged = append(merged, msg)
			continue
		}
		if pending == nil {
			pending = msg
		} else {
			mergeAssistantInto(pending, msg)
		}
	}
	flushPending()
	return merged
}

func mergeAssistantInto(dst, src *dto.OpenAIChatCompletionMessageParam) {
	if dst.Content == nil || (dst.Content.Text == "" && len(dst.Content.Parts) == 0) {
		dst.Content = src.Content
	}
	dst.ToolCalls = append(dst.ToolCalls, src.ToolCalls...)
	if src.ReasoningContent != nil && *src.ReasoningContent != "" {
		dst.ReasoningContent = src.ReasoningContent
	}
	if src.Refusal != nil && *src.Refusal != "" {
		dst.Refusal = src.Refusal
	}
}

func isEmptyAssistantMessage(msg *dto.OpenAIChatCompletionMessageParam) bool {
	if msg == nil || msg.Role != enum.RoleAssistant {
		return false
	}
	if len(msg.ToolCalls) > 0 {
		return false
	}
	if msg.ReasoningContent != nil && *msg.ReasoningContent != "" {
		return false
	}
	if msg.Refusal != nil && *msg.Refusal != "" {
		return false
	}
	return msg.Content == nil || (msg.Content.Text == "" && len(msg.Content.Parts) == 0)
}

func responseRoleToChat(role string) enum.Role {
	switch role {
	case enum.RoleAssistant:
		return enum.RoleAssistant
	case enum.RoleSystem, enum.RoleDeveloper:
		return enum.RoleSystem
	case enum.RoleUser, "":
		return enum.RoleUser
	default:
		return enum.RoleUser
	}
}

func responseMessageContentToChat(content *dto.ResponseInputMessageContent) *dto.OpenAIMessageContent {
	if content == nil {
		return nil
	}
	if len(content.Parts) == 0 {
		return &dto.OpenAIMessageContent{Text: content.Text}
	}
	parts := lo.FilterMap(content.Parts, func(part *dto.ResponseInputContent, _ int) (*dto.OpenAIChatCompletionContentPart, bool) {
		if part == nil {
			return nil, false
		}
		switch part.Type {
		case enum.ResponseContentTypeInputText, enum.ResponseContentTypeOutputText:
			return &dto.OpenAIChatCompletionContentPart{Type: enum.ContentPartTypeText, Text: part.Text}, true
		case enum.ResponseContentTypeInputImage:
			return &dto.OpenAIChatCompletionContentPart{
				Type: enum.ContentPartTypeImageURL,
				ImageURL: &dto.OpenAIChatCompletionImageURL{
					URL:    lo.FromPtr(part.ImageURL),
					Detail: lo.FromPtr(part.Detail),
				},
			}, true
		case enum.ResponseContentTypeRefusal:
			return &dto.OpenAIChatCompletionContentPart{Type: enum.ContentPartTypeText, Text: part.Refusal}, true
		default:
			return nil, false
		}
	})
	if len(parts) == 0 {
		return &dto.OpenAIMessageContent{Text: content.Text}
	}
	return &dto.OpenAIMessageContent{Parts: parts}
}

func responseFunctionCallToChat(item *dto.ResponseInputItem) *dto.OpenAIChatCompletionMessageParam {
	args := lo.FromPtr(item.Arguments)
	if args == "" {
		args = lo.FromPtr(item.Input)
	}
	callID := lo.FromPtr(item.CallID)
	if callID == "" {
		callID = "call_" + uuid.New().String()
	}
	name := lo.FromPtr(item.Name)
	if ns := lo.FromPtr(item.Namespace); ns != "" && name != "" {
		name = ns + constant.NamespaceToolSeparator + name
	}
	return &dto.OpenAIChatCompletionMessageParam{
		Role: enum.RoleAssistant,
		ToolCalls: []*dto.OpenAIChatCompletionMessageToolCall{{
			ID:   new(callID),
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIChatCompletionMessageFunctionToolCall{
				Name:      name,
				Arguments: args,
			},
		}},
	}
}

func responseFunctionCallOutputToChat(item *dto.ResponseInputItem) *dto.OpenAIChatCompletionMessageParam {
	return &dto.OpenAIChatCompletionMessageParam{
		Role:       enum.RoleTool,
		ToolCallID: item.CallID,
		Content:    &dto.OpenAIMessageContent{Text: responseOutputText(item.Output)},
	}
}

func responseOutputText(output *dto.ResponseInputItemOutput) string {
	if output == nil {
		return ""
	}
	if output.Text != "" {
		return output.Text
	}
	if output.FunctionOutput == nil {
		return ""
	}
	if output.FunctionOutput.Text != "" {
		return output.FunctionOutput.Text
	}
	texts := lo.FilterMap(output.FunctionOutput.Parts, func(part *dto.ResponseInputContent, _ int) (string, bool) {
		if part == nil {
			return "", false
		}
		isTextType := part.Type == enum.ResponseContentTypeInputText || part.Type == enum.ResponseContentTypeOutputText
		return lo.FromPtr(part.Text), isTextType
	})
	return strings.Join(texts, "\n")
}

func responseTextFormatToChat(format *dto.ResponseTextFormat) *dto.OpenAIResponseFormat {
	if format == nil {
		return nil
	}
	rspFormat := &dto.OpenAIResponseFormat{Type: format.Type}
	if format.Schema != nil {
		rspFormat.JSONSchema = &dto.OpenAIJSONSchemaFormat{
			Name:        lo.FromPtr(format.Name),
			Description: format.Description,
			Schema:      format.Schema,
			Strict:      format.Strict,
		}
	}
	return rspFormat
}

func chatMessageToResponseOutputs(msg *dto.OpenAIChatCompletionMessageParam, toolTypeMap, namespaceMap map[string]string) []*dto.ResponseInputItem {
	return chatMessageToResponseItems(msg, toolTypeMap, namespaceMap, true)
}

// chatMessageToResponseItems 将 Chat assistant 消息展开为 Responses items。
// includeReasoning=false 用于请求历史方向（Chat→Response）：与 Response→Chat
// 丢弃 reasoning item 对称，不回放无法续链的推理摘要。
func chatMessageToResponseItems(msg *dto.OpenAIChatCompletionMessageParam, toolTypeMap, namespaceMap map[string]string, includeReasoning bool) []*dto.ResponseInputItem {
	if msg == nil {
		return nil
	}
	var items []*dto.ResponseInputItem

	if includeReasoning && msg.ReasoningContent != nil && *msg.ReasoningContent != "" {
		items = append(items, &dto.ResponseInputItem{
			Type: lo.ToPtr(enum.ResponseInputItemTypeReasoning),
			Summary: &[]*dto.ResponseReasoningSummary{{
				Text: *msg.ReasoningContent,
				Type: enum.ResponseContentTypeSummaryText,
			}},
		})
	}

	toolCallItems := lo.FilterMap(msg.ToolCalls, func(tc *dto.OpenAIChatCompletionMessageToolCall, _ int) (*dto.ResponseInputItem, bool) {
		if tc == nil {
			return nil, false
		}
		switch {
		case tc.Function != nil:
			itemType := resolveToolCallOutputType(tc.Function.Name, toolTypeMap)
			name, ns := splitNamespacedName(tc.Function.Name, namespaceMap)
			if itemType == enum.ResponseInputItemTypeCustomToolCall {
				return buildCustomToolCallItem(lo.FromPtr(tc.ID), name, ns, tc.Function.Arguments), true
			}
			return &dto.ResponseInputItem{
				Type:      new(itemType),
				CallID:    tc.ID,
				Name:      new(name),
				Namespace: lo.EmptyableToPtr(ns),
				Arguments: new(tc.Function.Arguments),
			}, true
		case tc.Custom != nil:
			itemType := resolveToolCallOutputType(tc.Custom.Name, toolTypeMap)
			name, ns := splitNamespacedName(tc.Custom.Name, namespaceMap)
			return &dto.ResponseInputItem{
				Type:      new(itemType),
				CallID:    tc.ID,
				Name:      new(name),
				Namespace: lo.EmptyableToPtr(ns),
				Input:     new(tc.Custom.Input),
			}, true
		}
		return nil, false
	})
	items = append(items, toolCallItems...)

	if textItem := buildTextOutputItem(msg); textItem != nil {
		items = append(items, textItem)
	}
	return items
}

func buildTextOutputItem(msg *dto.OpenAIChatCompletionMessageParam) *dto.ResponseInputItem {
	content := chatContentToResponseContent(msg.Content, enum.ResponseContentTypeOutputText)
	if msg.Refusal != nil && *msg.Refusal != "" {
		content = append(content, &dto.ResponseInputContent{Type: enum.ResponseContentTypeRefusal, Refusal: msg.Refusal})
	}
	if len(content) == 0 {
		return nil
	}
	return &dto.ResponseInputItem{
		Type:    lo.ToPtr(enum.ResponseInputItemTypeMessage),
		Role:    lo.ToPtr(enum.RoleAssistant),
		Content: &dto.ResponseInputMessageContent{Parts: content},
	}
}

func chatContentToResponseContent(content *dto.OpenAIMessageContent, textType string) []*dto.ResponseInputContent {
	if content == nil {
		return nil
	}
	if len(content.Parts) == 0 {
		return []*dto.ResponseInputContent{{Type: textType, Text: new(content.Text)}}
	}
	return lo.FilterMap(content.Parts, func(part *dto.OpenAIChatCompletionContentPart, _ int) (*dto.ResponseInputContent, bool) {
		if part == nil {
			return nil, false
		}
		switch part.Type {
		case enum.ContentPartTypeText:
			return &dto.ResponseInputContent{Type: textType, Text: part.Text}, true
		case enum.ContentPartTypeFile:
			if part.File == nil || textType != enum.ResponseContentTypeInputText {
				return nil, false
			}
			return &dto.ResponseInputContent{
				Type: enum.ResponseContentTypeInputFile, FileID: part.File.FileID,
				FileData: part.File.FileData, Filename: part.File.Filename,
			}, true
		case enum.ContentPartTypeImageURL:
			if part.ImageURL == nil {
				return nil, false
			}
			c := &dto.ResponseInputContent{Type: enum.ResponseContentTypeInputImage, ImageURL: new(part.ImageURL.URL)}
			if part.ImageURL.Detail != "" {
				detail := part.ImageURL.Detail
				c.Detail = &detail
			}
			return c, true
		default:
			return nil, false
		}
	})
}
