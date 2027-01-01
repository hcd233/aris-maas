package native

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

var (
	ansiSequence = regexp.MustCompile(constant.NativeAnsiSequenceExpression)
	secretKey    = regexp.MustCompile(constant.NativeSecretKeyExpression)
	secretText   = regexp.MustCompile(constant.NativeSecretTextExpression)
	authScheme   = regexp.MustCompile(constant.NativeAuthSchemeExpression)
	redactedJSON = sonic.NoCopyRawMessage(constant.NativeRedactedJSONText)
)

// SafeDetail 只接受完整的可见参数、文本结果或公开思考。禁止对增量逐片调用再拼接。
func SafeDetail(value string) (text string, redacted, truncated bool) {
	if len(value) > constant.AgentMaxLine || !utf8.ValidString(value) {
		return constant.AgentRedactedText, true, len(value) > constant.AgentMaxLine
	}
	text, redacted = cleanDetail(value, constant.NativeDetailRoot)
	if text != value && HasBinaryDetail(text) {
		return constant.AgentRedactedText, true, false
	}
	if len(text) > constant.AgentMaxDetailBytes {
		// 截断后只是展示预览，队列复核时不应再按待解析的 JSON 对象处理。
		trimmed := strings.TrimSpace(text)
		if strings.HasPrefix(trimmed, constant.AgentJSONObjectStart) || strings.HasPrefix(trimmed, constant.AgentJSONArrayStart) {
			return constant.NativeJSONPreview + prefix(text, constant.AgentMaxDetailBytes-len(constant.NativeJSONPreview)), redacted, true
		}
		return strings.Clone(prefix(text, constant.AgentMaxDetailBytes)), redacted, true
	}
	return text, redacted, false
}

func hideControl(r rune) rune {
	if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
		return constant.ClientDropRune
	}
	return r
}

func cleanDetail(value string, depth int) (string, bool) {
	if depth > constant.NativeMaxDetailDepth || strings.Contains(value, constant.NativeOscPrefix) || strings.ContainsRune(value, '\u009d') {
		return constant.AgentRedactedText, true
	}
	if HasBinaryDetail(value) {
		return constant.AgentRedactedText, true
	}
	text := strings.Map(hideControl, ansiSequence.ReplaceAllString(value, constant.EmptyString))
	trimmed := strings.TrimSpace(text)
	check := text
	var hidden bool
	if strings.HasPrefix(trimmed, constant.AgentJSONObjectStart) ||
		strings.HasPrefix(trimmed, constant.AgentJSONArrayStart) && strings.HasSuffix(trimmed, constant.AgentJSONArrayEnd) {
		clean, changed := cleanJSON(sonic.NoCopyRawMessage(trimmed), depth, false)
		if changed {
			text, hidden = string(clean), true
			// 仍复核整个重编码结果；仅在检测副本中跳过已替换的值，避免敏感键遮掉正常相邻字段。
			check = strings.ReplaceAll(text, constant.NativeRedactedProperty, constant.EmptyString)
		}
	} else {
		// 命令或已解码的单个 argv 中，引号不是 JSON 边界。等长替换只用于检测，保留原文偏移。
		check = strings.ReplaceAll(text, constant.NativeJSONQuote, constant.NativeSingleQuote)
	}
	// 不猜测未闭合引号、换行或 shell 转义的结束位置；保留安全前缀，隐去其余内容。
	if match := secretText.FindStringIndex(check); match != nil {
		if hidden {
			return constant.AgentRedactedText, true
		}
		return text[:match[constant.NativeFirstMatch]] + constant.AgentRedactedText, true
	}
	if strings.ContainsAny(check, constant.NativeLineWhitespace) && secretText.MatchString(strings.Join(strings.Fields(check), constant.EmptyString)) {
		return constant.AgentRedactedText, true
	}
	if strings.Contains(check, constant.NativePercentEscape) {
		if decoded, err := url.QueryUnescape(check); err == nil && secretText.MatchString(decoded) {
			return constant.AgentRedactedText, true
		}
	}
	return text, hidden || text != value
}

func cleanObject(raw sonic.NoCopyRawMessage, depth int) (sonic.NoCopyRawMessage, bool) {
	var fields map[string]sonic.NoCopyRawMessage
	if sonic.Unmarshal(raw, &fields) != nil {
		return redactedJSON, true
	}
	var changed bool
	for key, value := range fields {
		if strings.Map(hideControl, key) != key || secretText.MatchString(key) {
			return redactedJSON, true
		}
		if secretKey.MatchString(key) {
			fields[key], changed = redactedJSON, true
			continue
		}
		clean, hidden := cleanJSON(value, depth+constant.AgentDepthStep, false)
		fields[key], changed = clean, changed || hidden
	}
	if changed {
		data, err := sonic.ConfigStd.Marshal(fields)
		if err != nil {
			return redactedJSON, true
		}
		return data, true
	}
	return raw, false
}

// 单独解析 JSON 字符串和键名，避免转义拼接绕过识别。结构不完整时宁可省略整个值。
func cleanJSON(raw sonic.NoCopyRawMessage, depth int, hasNextArg bool) (sonic.NoCopyRawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if depth > constant.NativeMaxDetailDepth || len(raw) == constant.ClientNoBytes {
		return redactedJSON, true
	}
	switch raw[constant.ClientFirstByte] {
	case '{':
		return cleanObject(raw, depth)
	case '[':
		var values []sonic.NoCopyRawMessage
		if sonic.Unmarshal(raw, &values) != nil {
			return redactedJSON, true
		}
		for i, value := range values {
			// 参数名和值可能分居不同数组元素，不能只遮住参数名。
			if _, hidden := cleanJSON(value, depth+constant.AgentDepthStep, i+constant.NativeNextIndex < len(values)); hidden {
				return redactedJSON, true
			}
		}
	case '"':
		var value string
		if sonic.Unmarshal(raw, &value) != nil {
			return redactedJSON, true
		}
		if hasNextArg && authScheme.MatchString(value) {
			return redactedJSON, true
		}
		if _, hidden := cleanDetail(value, depth+constant.AgentDepthStep); hidden {
			return redactedJSON, true
		}
	}
	return raw, false
}
