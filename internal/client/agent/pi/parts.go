package pi

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type block struct {
	Type      string                 `json:"type"`
	Text      string                 `json:"text"`
	Thinking  string                 `json:"thinking"`
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Arguments sonic.NoCopyRawMessage `json:"arguments"`
	Hidden    bool                   `json:"hidden"`
	Redacted  bool                   `json:"redacted"`
}

func (m message) blocks() ([]block, error) {
	if m.Hidden || m.Redacted {
		return nil, nil
	}
	if len(m.Content) > constant.ClientNoBytes && m.Content[constant.ClientFirstByte] == '"' {
		var text string
		if sonic.Unmarshal(m.Content, &text) != nil {
			return nil, native.ErrTargetChanged
		}
		return []block{{Type: constant.PiTextKind, Text: text}}, nil
	}
	var blocks []block
	if sonic.Unmarshal(m.Content, &blocks) != nil || blocks == nil {
		return nil, native.ErrTargetChanged
	}
	return blocks, nil
}

func (m message) text() (string, error) {
	blocks, err := m.blocks()
	if err != nil {
		return constant.EmptyString, err
	}
	var body strings.Builder
	for _, b := range blocks {
		if b.Type == constant.PiTextKind && !b.Hidden && !b.Redacted {
			body.WriteString(b.Text)
		}
	}
	return body.String(), nil
}

// 消息内用内容索引和调用标识核对持久快照，对外再用各自的消息作用域隔离。
type contents struct {
	parts     []wire.Part
	calls     map[string]int
	toolCount int
	explicit  map[int]bool // 有明确内容或省略裁决即禁止回填；不代表调用完成。
}

func (b block) part(index int) (wire.Part, bool) {
	p := wire.Part{ID: strconv.Itoa(index)}
	switch b.Type {
	case constant.PiTextKind:
		p.Type, p.Text = enum.AgentPartText, b.Text
	case constant.PiThinkingKind:
		if b.Thinking == constant.EmptyString || privateText(b.Thinking, constant.AgentArgumentRoot) {
			return p, false
		}
		p.Type, p.Text = enum.AgentPartReasoning, b.Thinking
	case constant.PiCallKind:
		if strings.TrimSpace(b.ID) == constant.EmptyString {
			return p, false
		}
		p.Type, p.Phase, p.Name = enum.AgentPartTool, enum.AgentToolStarted, b.Name
		p.CallID = native.VisibleID(b.ID)
		p.Input, p.Redacted = arguments(b.Arguments)
	default:
		return p, false
	}
	safe, err := native.SafePart(p)
	if p.Type == enum.AgentPartReasoning && safe.Text != p.Text && privateText(safe.Text, constant.AgentArgumentRoot) {
		return p, false
	}
	return safe, err == nil
}

// 跨块才可识别的凭据不能通过多个单独的安全投影拼回来。
func (c *contents) checkThoughts(thoughts []string) {
	if _, hidden, _ := native.SafeDetailBlocks(thoughts); !hidden && !slices.ContainsFunc(thoughts, fragment) &&
		!argumentEcho.MatchString(strings.Join(thoughts, constant.EmptyString)) {
		return
	}
	for i, p := range c.parts {
		if p.Type == enum.AgentPartReasoning {
			c.parts[i].Text = constant.AgentRedactedText
		}
	}
}

func (c *contents) add(part wire.Part, call string) {
	if part.Type == enum.AgentPartTool {
		if c.calls == nil {
			c.calls = map[string]int{}
			c.explicit = map[int]bool{}
		}
		if _, duplicate := c.calls[call]; duplicate {
			c.calls[call] = constant.PiMissingPart
			return
		}
		c.calls[call] = len(c.parts)
	}
	c.parts = append(c.parts, part)
}

func (m message) project() (*contents, error) {
	blocks, err := m.blocks()
	if err != nil {
		return nil, err
	}
	body := &contents{}
	thoughts := []string{}
	var hiddenThought bool
	for i, b := range blocks {
		if b.Type == constant.PiCallKind {
			body.toolCount++
		}
		if b.Type == constant.PiThinkingKind && (b.Hidden || b.Redacted) {
			hiddenThought = true
		}
		if b.Hidden || b.Redacted || b.Type == constant.PiThinkingKind && hiddenThought {
			continue
		}
		if b.Type == constant.PiThinkingKind && b.Thinking != constant.EmptyString {
			thoughts = append(thoughts, b.Thinking)
		}
		safe, ok := b.part(i)
		if !ok {
			continue
		}
		body.add(safe, b.ID)
	}
	if len(thoughts) > constant.AgentSinglePart {
		body.checkThoughts(thoughts)
	}
	if len(body.parts) > constant.AgentSinglePart && body.plain() {
		var text strings.Builder
		for _, p := range body.parts {
			text.WriteString(p.Text)
		}
		body.parts = body.parts[:constant.AgentSinglePart]
		body.parts[constant.AgentFirstPart].Text = text.String()
	}
	return body, nil
}

func (c *contents) visible(scope string, i int) wire.Part {
	p := c.parts[i]
	if i == constant.AgentFirstPart && p.Type == enum.AgentPartText {
		p.ID = scope // 旧 delta 在消费端等价于 messageId 同名的首块。
	} else {
		p.ID = native.VisibleID(scope, p.ID, p.Type)
	}
	if p.Type == enum.AgentPartTool {
		p.CallID = native.VisibleID(scope, p.CallID)
	}
	return p
}

func (c *contents) plain() bool {
	return !slices.ContainsFunc(c.parts, func(p wire.Part) bool { return p.Type != enum.AgentPartText })
}

func (c *contents) history(m *wire.Message, scope string) {
	if len(c.parts) == constant.AgentSinglePart && c.parts[constant.AgentFirstPart].Type == enum.AgentPartText {
		m.Text = c.parts[constant.AgentFirstPart].Text
		return
	}
	m.Parts = make([]wire.Part, len(c.parts))
	for i := range c.parts {
		m.Parts[i] = c.visible(scope, i)
	}
}

type resultBlock struct {
	Data     sonic.NoCopyRawMessage `json:"data"`
	Type     string                 `json:"type"`
	Text     *string                `json:"text"`
	Hidden   bool                   `json:"hidden"`
	Redacted bool                   `json:"redacted"`
}

func (b resultBlock) valid() bool {
	if b.Type == constant.PiImageKind {
		// 只验证 data 是非空字符串，不解码或传递图片。
		return len(b.Data) > constant.PiEmptyJSONStringBytes && b.Data[constant.ClientFirstByte] == '"'
	}
	return b.Type == constant.PiTextKind && b.Text != nil
}

type outcome struct {
	call, name, phase string
	output            *string
	redacted, cut     bool
	hasContent        bool
	malformed         bool
}

func (m message) outcome() *outcome {
	if m.CallID == constant.EmptyString {
		return nil
	}
	out := &outcome{call: m.CallID, name: m.ToolName, phase: enum.AgentToolFinished}
	if m.IsError == nil {
		out.malformed = true
		return out
	}
	if *m.IsError {
		out.phase = enum.AgentToolFailed
	}
	out.redacted = m.Hidden || m.Redacted
	if len(m.Content) == constant.ClientNoBytes {
		out.hasContent = out.redacted
		return out
	}
	// Pi 的工具结果必须是内容数组。损坏的对象不是已确认的空结果或遮蔽结果。
	var blocks []resultBlock
	if sonic.Unmarshal(m.Content, &blocks) != nil || blocks == nil {
		out.malformed = true
		return out
	}
	texts := []string{}
	for _, b := range blocks {
		if !b.valid() {
			out.malformed = true
			return out
		}
		// 不跨越不可见块拼接，也不能把后面的无标记尾片作为独立结果重新发布。
		if b.Type == constant.PiImageKind || b.Hidden || b.Redacted {
			out.redacted = true
		}
		if !out.redacted {
			texts = append(texts, *b.Text)
		}
	}
	out.hasContent = true
	if len(blocks) == constant.ClientEmptyList && !out.redacted {
		out.output = new(string)
	} else if len(texts) != constant.ClientEmptyList {
		out.setOutput(texts)
	}
	return out
}

// Pi 校验失败会在错误正文中重新序列化原始参数，不能只清洗 toolCall.arguments。
var argumentEcho = regexp.MustCompile(constant.PiArgumentEchoExpression)

func (out *outcome) setOutput(texts []string) {
	flat := strings.Join(texts, constant.EmptyString)
	if argumentEcho.MatchString(flat) || slices.ContainsFunc(texts, fragment) {
		out.redacted = true
		return
	}
	// URI 标记可能跨块，后续块也可能全是没有标记的载荷。只保留已知安全前缀。
	if native.HasBinaryDetail(flat) {
		out.redacted = true
		i := slices.IndexFunc(texts, native.HasBinaryDetail)
		if i <= constant.AgentFirstPart {
			return
		}
		texts = texts[:i]
	}
	if slices.ContainsFunc(texts, func(text string) bool { return privateText(text, constant.AgentArgumentRoot) }) {
		out.redacted = true
		return
	}
	text, hidden, cut := native.SafeDetailBlocks(texts)
	out.redacted, out.cut = out.redacted || hidden, cut
	// 规范化可能去掉插在回显标记或 JSON 之前的 ANSI 和控制符，按实际发布值再判一次。
	if hidden && cut || privateText(text, constant.AgentArgumentRoot) {
		out.redacted = true
		return
	}
	out.output = &text
}

// 隐藏、重号或无法安全关联的调用不构成完整工具批次。
func (c *contents) completeTools() bool {
	if c == nil || c.toolCount == constant.ClientEmptyList || c.toolCount != len(c.calls) {
		return false
	}
	for _, i := range c.calls {
		if i < constant.AgentFirstPart || !c.explicit[i] {
			return false
		}
	}
	return true
}

func (c *contents) index(call, name string) int {
	i, ok := c.calls[call]
	if !ok || i < constant.AgentFirstPart || name != constant.EmptyString && c.parts[i].Name != name {
		return constant.PiMissingPart
	}
	return i
}

func sameDetail(a, b *string) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// 只有字段省略才保留已有值；显式空数组、隐藏内容均替换同一调用上的旧快照。
func (c *contents) apply(result *outcome) int {
	if result == nil {
		return constant.PiMissingPart
	}
	i := c.index(result.call, result.name)
	if i < constant.AgentFirstPart {
		return constant.PiMissingPart
	}
	p := &c.parts[i]
	if result.malformed {
		// 损坏并非缺省：关闭调用关联以阻止重放和终止证明，但仍要 put 清除旧展示。
		c.calls[result.call] = constant.PiMissingPart
		c.explicit[i] = true
		p.Phase, p.Output, p.Redacted = enum.AgentToolStarted, nil, true
		return i
	}
	if c.explicit[i] && p.Output == nil && p.Redacted {
		// 遮蔽只锁定正文，仍按最新有效结果更新状态。
		if p.Phase == result.phase {
			return constant.PiMissingPart
		}
		p.Phase = result.phase
		return i
	}
	if result.hasContent {
		c.explicit[i] = true
	}
	unchanged := !result.hasContent || sameDetail(p.Output, result.output)
	if p.Phase == result.phase && unchanged && (!result.redacted || p.Redacted) && (!result.cut || p.Truncated) {
		return constant.PiMissingPart
	}
	p.Phase = result.phase
	if result.hasContent {
		p.Output = result.output
	}
	p.Redacted = p.Redacted || result.redacted
	p.Truncated = p.Truncated || result.cut
	return i
}

var internalField = regexp.MustCompile(constant.PiInternalFieldExpression)

// 仅投影完整参数对象，含内部对象的参数整体省略。认证信息由 SafePart 统一处理。
func arguments(raw sonic.NoCopyRawMessage) (*string, bool) {
	if len(raw) == constant.ClientNoBytes || string(raw) == constant.NullJSONLiteral {
		return nil, false
	}
	var fields map[string]sonic.NoCopyRawMessage
	if sonic.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, true
	}
	var hidden bool
	for key, value := range fields {
		if strings.EqualFold(key, constant.PiHiddenField) || strings.EqualFold(key, constant.PiRedactedField) {
			return nil, true
		}
		if internalField.MatchString(key) || native.HasBinaryDetail(key) || privateValue(value, constant.AgentArgumentRoot) {
			delete(fields, key)
			hidden = true
		}
	}
	data, err := sonic.ConfigStd.Marshal(fields)
	if err != nil {
		return nil, true
	}
	text := string(data)
	return &text, hidden
}

// 不能只删去一个未闭合对象，否则后续块可能只剩敏感值。
func fragment(text string) bool {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, constant.AgentJSONObjectStart) || strings.HasPrefix(text, constant.PiObjectsPrefix) || strings.HasPrefix(text, constant.PiStringsPrefix) {
		return !sonic.Valid([]byte(text))
	}
	return false
}

func privateText(text string, depth int) bool {
	if native.HasBinaryDetail(text) || argumentEcho.MatchString(text) {
		return true
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, constant.AgentJSONObjectStart) || strings.HasPrefix(text, constant.AgentJSONArrayStart) && strings.HasSuffix(text, constant.AgentJSONArrayEnd) {
		return privateValue(sonic.NoCopyRawMessage(text), depth+constant.AgentDepthStep)
	}
	return false
}

func privateValue(raw sonic.NoCopyRawMessage, depth int) bool {
	if len(raw) == constant.ClientNoBytes || depth > constant.PiMaxArgDepth {
		return true
	}
	switch raw[constant.ClientFirstByte] {
	case '{':
		var fields map[string]sonic.NoCopyRawMessage
		if sonic.Unmarshal(raw, &fields) != nil {
			return true
		}
		for key, value := range fields {
			if internalField.MatchString(key) || native.HasBinaryDetail(key) || privateValue(value, depth+constant.AgentDepthStep) {
				return true
			}
		}
	case '[':
		var argv []string
		if sonic.Unmarshal(raw, &argv) == nil && len(argv) > constant.PiSingleArgument {
			if _, hidden, _ := native.SafeDetailBlocks(argv); hidden {
				return true
			}
		}
		var values []sonic.NoCopyRawMessage
		return sonic.Unmarshal(raw, &values) != nil || slices.ContainsFunc(values, func(value sonic.NoCopyRawMessage) bool {
			return privateValue(value, depth+constant.AgentDepthStep)
		})
	case '"':
		var text string
		return sonic.Unmarshal(raw, &text) != nil || privateText(text, depth)
	}
	return false
}
