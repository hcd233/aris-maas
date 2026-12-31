package converter

import (
	"fmt"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/vo"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/dto/schema"
)

func responseToolsToChat(tools []*dto.ResponseTool) []dto.OpenAIChatCompletionTool {
	var result []dto.OpenAIChatCompletionTool
	for _, tool := range tools {
		if tool == nil {
			continue
		}
		if tool.Namespace != nil {
			result = append(result, convertNamespaceToolsToChat(tool.Namespace)...)
			continue
		}
		if t, ok := convertResponseToolToChat(tool); ok {
			result = append(result, t)
		}
	}
	return result
}

// convertNamespaceToolsToChat 将 namespace 工具内的子工具铺平为独立的 ChatCompletion function/custom 工具。
// 子工具名称使用 `{namespace}__{subToolName}` 格式，保证在 ChatCompletion 协议中唯一可调用。
func convertNamespaceToolsToChat(ns *dto.ResponseToolNamespace) []dto.OpenAIChatCompletionTool {
	if ns == nil || ns.Name == "" {
		return nil
	}
	return lo.FilterMap(ns.Tools, func(sub *dto.ResponseNamespaceTool, _ int) (dto.OpenAIChatCompletionTool, bool) {
		if sub == nil || sub.Name == "" {
			return dto.OpenAIChatCompletionTool{}, false
		}
		flatName := ns.Name + constant.NamespaceToolSeparator + sub.Name
		switch sub.Type {
		case enum.ResponseToolTypeCustom:
			return dto.OpenAIChatCompletionTool{
				Type: enum.ToolTypeFunction,
				Function: &dto.OpenAIFunctionDefinition{
					Name:        flatName,
					Description: sub.Description,
					Parameters:  sub.Parameters,
					Strict:      sub.Strict,
				},
			}, true
		default:
			return dto.OpenAIChatCompletionTool{
				Type: enum.ToolTypeFunction,
				Function: &dto.OpenAIFunctionDefinition{
					Name:        flatName,
					Description: sub.Description,
					Parameters:  sub.Parameters,
					Strict:      sub.Strict,
				},
			}, true
		}
	})
}

func convertResponseToolToChat(tool *dto.ResponseTool) (dto.OpenAIChatCompletionTool, bool) {
	switch {
	case tool.Function != nil:
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.Function.Name,
				Description: tool.Function.Description,
				Parameters:  tool.Function.Parameters,
				Strict:      tool.Function.Strict,
			},
		}, true
	case tool.Custom != nil:
		desc := lo.FromPtr(tool.Custom.Description)
		if tool.Custom.Format != nil && tool.Custom.Format.Definition != nil {
			formatLabel := lo.FromPtr(tool.Custom.Format.Syntax)
			if formatLabel == "" {
				formatLabel = constant.CustomToolFormatDefault
			}
			desc += fmt.Sprintf(constant.CustomToolFormatLabelFmt, formatLabel) + *tool.Custom.Format.Definition
		}
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.Custom.Name,
				Description: new(desc),
				Parameters: &schema.JSONSchemaProperty{
					JSONSchemaProperty: vo.JSONSchemaProperty{
						Type: new(vo.JSONSchemaTypeValue{Single: enum.JSONSchemaTypeObject}),
						Properties: &map[string]*vo.JSONSchemaProperty{
							constant.CustomToolParamContent: {
								Type: new(vo.JSONSchemaTypeValue{Single: enum.JSONSchemaTypeString}),
							},
						},
						Required: []string{constant.CustomToolParamContent},
					},
				},
			},
		}, true
	case tool.FileSearch != nil:
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.FileSearch.Type,
				Description: lo.ToPtr(constant.ChatCompletionConvertToolDescFileSearch),
			},
		}, true
	case tool.WebSearch != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.WebSearchPreview != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.Computer != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.ComputerUsePreview != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.Mcp != nil:
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.Mcp.Type,
				Description: new(fmt.Sprintf(constant.ChatCompletionConvertToolDescMCPTemplate, tool.Mcp.ServerLabel)),
			},
		}, true
	case tool.CodeInterpreter != nil:
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.CodeInterpreter.Type,
				Description: lo.ToPtr(constant.ChatCompletionConvertToolDescCodeInterpreter),
			},
		}, true
	case tool.ImageGeneration != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.LocalShell != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.Shell != nil:
		return dto.OpenAIChatCompletionTool{}, false
	case tool.ToolSearch != nil:
		return dto.OpenAIChatCompletionTool{
			Type: enum.ToolTypeFunction,
			Function: &dto.OpenAIFunctionDefinition{
				Name:        tool.ToolSearch.Type,
				Description: tool.ToolSearch.Description,
			},
		}, true
	case tool.ApplyPatch != nil:
		return dto.OpenAIChatCompletionTool{}, false
	}
	return dto.OpenAIChatCompletionTool{}, false
}

func responseToolChoiceToChat(tc *dto.ResponseToolChoiceParam) *dto.OpenAIChatCompletionToolChoiceParam {
	if tc == nil {
		return nil
	}
	switch tc.Mode {
	case enum.ResponseToolChoiceOptionNone:
		return &dto.OpenAIChatCompletionToolChoiceParam{Mode: enum.ToolChoiceNone}
	case enum.ResponseToolChoiceOptionAuto:
		return &dto.OpenAIChatCompletionToolChoiceParam{Mode: enum.ToolChoiceAuto}
	case enum.ResponseToolChoiceOptionRequired:
		return &dto.OpenAIChatCompletionToolChoiceParam{Mode: enum.ToolChoiceRequired}
	}
	if tc.Object != nil && tc.Object.Type == enum.ResponseToolChoiceTypeFunction {
		return &dto.OpenAIChatCompletionToolChoiceParam{
			Named: &dto.OpenAIChatCompletionToolChoice{
				Type: enum.ToolTypeFunction,
				Function: &dto.OpenAIToolChoiceFunction{
					Name: lo.FromPtr(tc.Object.Name),
				},
			},
		}
	}
	return nil
}

func resolveToolCallOutputType(functionName string, toolTypeMap map[string]string) string {
	if origType, ok := toolTypeMap[functionName]; ok {
		switch origType {
		case enum.ResponseToolTypeLocalShell:
			return enum.ResponseInputItemTypeLocalShellCall
		case enum.ResponseToolTypeCustom, enum.ResponseToolTypeApplyPatch, enum.ResponseToolTypeShell:
			return enum.ResponseInputItemTypeCustomToolCall
		}
	}
	return enum.ResponseInputItemTypeFunctionCall
}

// buildCustomToolCallItem 构建 custom_tool_call 类型的 ResponseInputItem。
// 将 Chat Completions function call 的 arguments（JSON 包装的 {"content": "..."}）
// 拆包为 custom_tool_call 要求的 input 原始字符串。
func buildCustomToolCallItem(callID, name, namespace, arguments string) *dto.ResponseInputItem {
	input := unwrapCustomToolArguments(arguments)
	return &dto.ResponseInputItem{
		Type:      lo.ToPtr(enum.ResponseInputItemTypeCustomToolCall),
		CallID:    new(callID),
		Name:      new(name),
		Namespace: lo.EmptyableToPtr(namespace),
		Input:     new(input),
	}
}

func unwrapCustomToolArguments(arguments string) string {
	var wrapper customToolArgumentsWrapper
	if err := sonic.UnmarshalString(arguments, &wrapper); err == nil {
		return wrapper.Content
	}
	return arguments
}

// customToolArgumentsWrapper 用于拆包 Chat Completions function call 的 arguments JSON。
type customToolArgumentsWrapper struct {
	Content string `json:"content"`
}

func BuildToolTypeMap(tools []*dto.ResponseTool) map[string]string {
	m := make(map[string]string)
	for _, t := range tools {
		if t == nil {
			continue
		}
		if t.Namespace != nil {
			for _, sub := range t.Namespace.Tools {
				if sub == nil || sub.Name == "" {
					continue
				}
				flatName := t.Namespace.Name + constant.NamespaceToolSeparator + sub.Name
				m[flatName] = sub.Type
			}
			continue
		}
		name := responseToolFunctionName(t)
		if name == "" {
			continue
		}
		m[name] = responseToolOrigType(t)
	}
	return m
}

// BuildNamespaceMap 构建铺平后的函数名 → 命名空间名称的映射，用于响应方向拆分 namespaced tool call。
func BuildNamespaceMap(tools []*dto.ResponseTool) map[string]string {
	m := make(map[string]string)
	for _, t := range tools {
		if t == nil || t.Namespace == nil || t.Namespace.Name == "" {
			continue
		}
		for _, sub := range t.Namespace.Tools {
			if sub == nil || sub.Name == "" {
				continue
			}
			flatName := t.Namespace.Name + constant.NamespaceToolSeparator + sub.Name
			m[flatName] = t.Namespace.Name
		}
	}
	return m
}

// splitNamespacedName 根据命名空间映射将铺平的函数名拆分回 (subToolName, namespaceName)。
// 未在映射中找到时返回原始名称和空命名空间。
func splitNamespacedName(flatName string, namespaceMap map[string]string) (name, namespace string) {
	if ns, ok := namespaceMap[flatName]; ok {
		return strings.TrimPrefix(flatName, ns+constant.NamespaceToolSeparator), ns
	}
	return flatName, ""
}

func responseToolFunctionName(t *dto.ResponseTool) string {
	switch {
	case t.Function != nil:
		return t.Function.Name
	case t.Custom != nil:
		return t.Custom.Name
	case t.WebSearch != nil:
		return t.WebSearch.Type
	case t.WebSearchPreview != nil:
		return t.WebSearchPreview.Type
	case t.FileSearch != nil:
		return t.FileSearch.Type
	case t.Computer != nil:
		return t.Computer.Type
	case t.ComputerUsePreview != nil:
		return t.ComputerUsePreview.Type
	case t.CodeInterpreter != nil:
		return t.CodeInterpreter.Type
	case t.ImageGeneration != nil:
		return t.ImageGeneration.Type
	case t.LocalShell != nil:
		return t.LocalShell.Type
	case t.Shell != nil:
		return t.Shell.Type
	case t.Mcp != nil:
		return t.Mcp.Type
	case t.ApplyPatch != nil:
		return t.ApplyPatch.Type
	case t.Namespace != nil:
		return t.Namespace.Name
	case t.ToolSearch != nil:
		return t.ToolSearch.Type
	}
	return ""
}

func (c *ResponseProtocolConverter) SetToolTypeMap(m map[string]string) {
	c.toolTypeMap = m
}

func (c *ResponseProtocolConverter) ToolTypeMap() map[string]string {
	return c.toolTypeMap
}

func (c *ResponseProtocolConverter) SetNamespaceMap(m map[string]string) {
	c.namespaceMap = m
}

func (c *ResponseProtocolConverter) NamespaceMap() map[string]string {
	return c.namespaceMap
}

func responseToolOrigType(t *dto.ResponseTool) string {
	switch {
	case t.Function != nil:
		return enum.ResponseToolTypeFunction
	case t.Custom != nil:
		return enum.ResponseToolTypeCustom
	case t.WebSearch != nil:
		return enum.ResponseToolTypeWebSearch
	case t.WebSearchPreview != nil:
		return enum.ResponseToolTypeWebSearchPreview
	case t.FileSearch != nil:
		return enum.ResponseToolTypeFileSearch
	case t.Computer != nil:
		return enum.ResponseToolTypeComputer
	case t.ComputerUsePreview != nil:
		return enum.ResponseToolTypeComputerUsePreview
	case t.CodeInterpreter != nil:
		return enum.ResponseToolTypeCodeInterpreter
	case t.ImageGeneration != nil:
		return enum.ResponseToolTypeImageGeneration
	case t.LocalShell != nil:
		return enum.ResponseToolTypeLocalShell
	case t.Shell != nil:
		return enum.ResponseToolTypeShell
	case t.Mcp != nil:
		return enum.ResponseToolTypeMcp
	case t.ApplyPatch != nil:
		return enum.ResponseToolTypeApplyPatch
	case t.Namespace != nil:
		return enum.ResponseToolTypeNamespace
	case t.ToolSearch != nil:
		return enum.ResponseToolTypeToolSearch
	}
	return ""
}
