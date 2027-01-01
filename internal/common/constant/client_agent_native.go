package constant

import "time"

const (
	NativeFirstMessage = 0
	NativeEmptyPage    = 0

	NativeMessageSeparatorBytes = 1
	NativePrefixSearchStep      = 1
)

const (
	NativeWriteTimeout = 2 * time.Second

	NativeMaxDeltaBytes = 32 * 1024

	NativeMaxDetailDepth = 32
	NativeJSONPreview    = "JSON: "
	NativeOscPrefix      = "\x1b]"
	NativeLineWhitespace = "\n\t"
	NativeOmittedText    = "[详情过长，已省略]"

	NativeTruncated = "\n[历史消息过长，已截断]"
)

const (
	NativeFirstMatch  = 0
	NativeSingleBlock = 1
	NativeDetailRoot  = 0

	NativeNextIndex        = 1
	NativeDetailSeparator  = "\n"
	NativeJSONQuote        = `"`
	NativeSingleQuote      = `'`
	NativeRedactedJSONText = NativeJSONQuote + AgentRedactedText + NativeJSONQuote
	NativeRedactedProperty = ":" + NativeRedactedJSONText
	NativePercentEscape    = "%"
)

const (
	NativeBinaryDetailExpression = `(?i)data:[^,]*;base64,`
	NativeJoinedSecretExpression = `(?i)bearer|basic|token|password|api[-_.]?key|key["'\\]*[:=]|-u[^:]*:|` +
		`(?:sk[-_]|gh[pousr]_|github_pat_|xox[baprs]-|AKIA|AIza|eyJ[\w-]+\.)[\w.-]+`
	NativeAnsiSequenceExpression = `\x1b\[[\x30-\x3f]*[\x20-\x2f]*[\x40-\x7e]`
	NativeSecretKeyExpression    = `(?i)(?:^key$|api[-_ .]?key|access[-_ .]?key|private[-_ .]?key|` +
		`secret|pass(?:word|wd|phrase)|pwd|token|auth(?:orization)?|cookie|signature|credential)`
	NativeSecretTextExpression = `(?i)(?:` +
		`(?:api[-_ .]?key|access[-_ .]?key|private[-_ .]?key|secret|pass(?:word|wd|phrase)|pwd|` +
		`token|auth(?:orization)?|cookie|signature|credential|\bkey)["'\\]*\s*[:=]|` +
		// -u 用户名可含空格和转义引号。检查 JSON 原文时，不跨字符串寻找口令分隔符。
		`(?:^|[\s"'])-u(?:[\s"']|$|(?:[^":]|\\")*:)|` +
		`--(?:[\w.-]+[-_.])?(?:api[-_]?key|key|password|passwd|passphrase|token|secret|auth|user)\b|` +
		`\b(?:bearer|basic)(?:\s+|["']\s*,)|\b(?:token|password|api[-_ ]?key)\s+|` +
		`\b(?:sk[-_]|gh[pousr]_|github_pat_|xox[baprs]-|AKIA|AIza|eyJ[\w-]+\.)[\w.-]+|` +
		`-----BEGIN [A-Z ]*PRIVATE KEY-----|://[^/\s]*@)`
	NativeAuthSchemeExpression     = `(?i)\b(?:bearer|basic)\s*$`
	NativePartIdentifierExpression = `^[a-zA-Z0-9_.-]{1,128}$`
)
