package codex

import (
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type moderation struct {
	Display struct {
		Mode string `json:"mode"`
	} `json:"display"`
}

type visibility struct {
	Moderation *moderation `json:"moderation"`
	Hidden     bool        `json:"hidden"`
	Redacted   bool        `json:"redacted"`
}

type part struct {
	visibility
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	visibility
	Content []part `json:"content"`
	IsError bool   `json:"isError"`
}

type changeKind struct {
	Type string `json:"type"`
}

// content 只在 userMessage 上解码；不要将 reasoning.content 或其他原生对象当成可见文字。
type item struct {
	Type        string                 `json:"type"`
	ID          string                 `json:"id"`
	Text        string                 `json:"text"`
	StartedAtMS int64                  `json:"startedAtMs"`
	Content     sonic.NoCopyRawMessage `json:"content"`
	visibility
	Summary      []string               `json:"summary"`
	Status       string                 `json:"status"`
	Command      string                 `json:"command"`
	Output       *string                `json:"aggregatedOutput"`
	ExitCode     *int                   `json:"exitCode"`
	Tool         string                 `json:"tool"`
	Arguments    sonic.NoCopyRawMessage `json:"arguments"`
	Result       sonic.NoCopyRawMessage `json:"result"`
	Error        sonic.NoCopyRawMessage `json:"error"`
	Success      *bool                  `json:"success"`
	ContentItems []part                 `json:"contentItems"`
	Path         string                 `json:"path"`
	Query        string                 `json:"query"`
	Action       struct {
		Type    string   `json:"type"`
		Query   string   `json:"query"`
		Queries []string `json:"queries"`
		Pattern string   `json:"pattern"`
		URL     string   `json:"url"`
	} `json:"action"`
	Changes []struct {
		visibility
		Path string                 `json:"path"`
		Kind sonic.NoCopyRawMessage `json:"kind"`
		Diff string                 `json:"diff"`
	} `json:"changes"`
}

func (i visibility) hidden() bool {
	return i.Hidden || i.Redacted || i.Moderation != nil && i.Moderation.Display.Mode != constant.CodexShow
}

func (i item) parts(scope, cwd string, starting bool) []wire.Part {
	if i.hidden() || strings.TrimSpace(i.ID) == constant.EmptyString {
		return nil
	}
	id := native.VisibleID(scope, i.ID)
	switch i.Type {
	case constant.CodexAgentMessage:
		if strings.TrimSpace(i.Text) == constant.EmptyString {
			return nil
		}
		return []wire.Part{{Type: enum.AgentPartText, ID: id, Text: i.Text}}
	case constant.CodexReasoning:
		return summaryParts(id, i.Summary)
	}
	p := wire.Part{Type: enum.AgentPartTool, ID: id, CallID: native.VisibleID(id, enum.AgentPartTool), Name: i.Type}
	p.Phase = i.phase(starting)
	switch i.Type {
	case constant.CodexCommandExecution:
		if i.Command == constant.EmptyString && i.Status == constant.EmptyString && i.Output == nil {
			return nil
		}
		p.Input, p.Output = nonEmpty(i.Command), i.Output
	case constant.CodexMcpToolCall, constant.CodexDynamicToolCall:
		p.Name = i.Tool
		p.Input, p.Redacted = arguments(i.Arguments)
		if p.Phase != enum.AgentToolStarted {
			i.setToolOutput(&p)
		}
	case constant.CodexFileChange:
		p.Input, p.Output = i.fileDetails(cwd)
	case constant.CodexWebSearch:
		p.Input = i.searchInput()
		var text string
		if len(i.Result) != constant.ClientNoBytes && i.Result[constant.ClientFirstByte] == '"' && sonic.Unmarshal(i.Result, &text) == nil {
			p.Output = &text
		}
	case constant.CodexCollabToolCall:
		p.Name = i.Tool
	case constant.CodexImageView:
		name := filepath.Base(strings.ReplaceAll(i.Path, constant.CodexWindowsSeparator, constant.ClientPathSeparator))
		if filepath.IsLocal(name) && name != constant.CodexCurrentDirectory && !native.HasBinaryDetail(i.Path) {
			p.Input = &name
		}
	default:
		// 未知工具只接受明确的调用标记和状态，不能从任意系统记录猜测工具或投影参数。
		if !strings.HasSuffix(i.Type, constant.CodexToolCallSuffix) || !knownToolStatus(i.Status) {
			return nil
		}
		p.Name = i.Tool
	}
	// 原生聚合结果和本机缓冲后补齐的结果遵守同一限制。
	if p.Output != nil && native.HasBinaryDetail(*p.Output) {
		p.Output, p.Redacted = nil, true
	}
	// 不让不合法的原生名称使整页历史不可读。
	safe, err := native.SafePart(p)
	if err != nil {
		return nil
	}
	return []wire.Part{safe}
}

func summaryParts(id string, sections []string) []wire.Part {
	// 分段边界可能位于凭据中间。仅在合并后识别到敏感内容时，使用整体清洗后的摘要。
	if len(sections) > constant.AgentSinglePart {
		if text, hidden, cut := native.SafeDetailBlocks(sections); hidden {
			return []wire.Part{{ID: id, Type: enum.AgentPartReasoning, Text: text, Summary: true, Truncated: cut}}
		}
	}
	parts := []wire.Part{}
	for n, summary := range sections {
		if strings.TrimSpace(summary) != constant.EmptyString {
			parts = append(parts, wire.Part{
				Type: enum.AgentPartReasoning, ID: native.VisibleID(id, strconv.Itoa(n)), Text: summary, Summary: true,
			})
		}
	}
	return parts
}

func knownToolStatus(status string) bool {
	switch status {
	case constant.CodexInProgress, constant.CodexCompleted,
		constant.CodexSucceeded, enum.AgentToolFailed,
		constant.CodexInterrupted, constant.CodexDeclined,
		constant.CodexCanceled:
		return true
	}
	return false
}

func (i item) phase(starting bool) string {
	if starting || i.Status == constant.CodexInProgress {
		return enum.AgentToolStarted
	}
	failure := i.Success != nil && !*i.Success || i.ExitCode != nil && *i.ExitCode != constant.CodexExitSuccess
	if failure || len(i.Error) > constant.ClientNoBytes && string(i.Error) != constant.NullJSONLiteral {
		return enum.AgentToolFailed
	}
	switch i.Status {
	case constant.CodexCompleted, constant.CodexSucceeded, constant.EmptyString:
		return enum.AgentToolFinished
	case enum.AgentToolFailed, constant.CodexInterrupted, constant.CodexDeclined, constant.CodexCanceled:
		return enum.AgentToolFailed
	default:
		return enum.AgentToolStarted
	}
}

func nonEmpty(value string) *string {
	if value == constant.EmptyString {
		return nil
	}
	return &value
}

func (i item) setToolOutput(p *wire.Part) {
	content := i.ContentItems
	if i.Type == constant.CodexMcpToolCall {
		var result toolResult
		if sonic.Unmarshal(i.Result, &result) != nil || result.hidden() {
			return
		}
		if result.IsError {
			p.Phase = enum.AgentToolFailed
		}
		content = result.Content
	}
	texts := []string{}
	for _, block := range content {
		isText := block.Type == constant.CodexTextType || i.Type == constant.CodexDynamicToolCall && block.Type == constant.CodexInputText
		// 不可见块可能包含凭据前缀，后续无标记的尾片也不能单独公开。
		if !isText || block.hidden() || native.HasBinaryDetail(block.Text) {
			p.Redacted = true
			break
		}
		texts = append(texts, block.Text)
	}
	if len(texts) == constant.ClientEmptyList {
		return
	}
	value, hidden, cut := native.SafeDetailBlocks(texts)
	p.Output = &value
	p.Redacted = p.Redacted || hidden
	p.Truncated = p.Truncated || cut
}

func (i item) fileDetails(cwd string) (input, output *string) {
	paths, diffs := []string{}, []string{}
	for _, change := range i.Changes {
		if change.hidden() {
			continue
		}
		path := change.Path
		if filepath.IsAbs(path) {
			rel, err := filepath.Rel(cwd, path)
			if err != nil {
				continue
			}
			path = rel
		}
		if !filepath.IsLocal(path) || filepath.Clean(path) == constant.CodexCurrentDirectory {
			continue
		}
		var kind changeKind
		if sonic.Unmarshal(change.Kind, &kind) != nil && sonic.Unmarshal(change.Kind, &kind.Type) != nil {
			continue
		}
		switch kind.Type {
		case constant.CodexChangeAdd, constant.CodexChangeDelete, constant.CodexChangeUpdate:
			paths = append(paths, kind.Type+constant.CodexChangeSeparator+filepath.Clean(path))
			if change.Diff != constant.EmptyString && !native.HasBinaryDetail(change.Diff) {
				diffs = append(diffs, strings.ReplaceAll(change.Diff, cwd+constant.ClientPathSeparator, constant.EmptyString))
			}
		}
	}
	return nonEmpty(strings.Join(paths, constant.CodexDetailSeparator)), nonEmpty(strings.Join(diffs, constant.CodexDetailSeparator))
}

func (i item) searchInput() *string {
	parts := []string{}
	switch i.Action.Type {
	case constant.CodexSearch, constant.CodexOpenPage, constant.CodexFindInPage:
		parts = append(parts, i.Action.Type)
	}
	if i.Query != constant.EmptyString {
		parts = append(parts, i.Query)
	} else if i.Action.Query != constant.EmptyString {
		parts = append(parts, i.Action.Query)
	} else {
		parts = append(parts, i.Action.Queries...)
	}
	if i.Action.Type == constant.CodexOpenPage || i.Action.Type == constant.CodexFindInPage {
		if u, err := url.Parse(i.Action.URL); err == nil && u.Host != constant.EmptyString && (u.Scheme == constant.CodexSchemeHTTP || u.Scheme == constant.CodexSchemeHTTPS) {
			parts = append(parts, u.Host+u.EscapedPath())
		}
	}
	if i.Action.Pattern != constant.EmptyString {
		parts = append(parts, i.Action.Pattern)
	}
	return nonEmpty(strings.Join(parts, constant.CodexDetailSeparator))
}
