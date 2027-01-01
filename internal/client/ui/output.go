package ui

import (
	"io"
	"strings"
	"unicode"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// JSONEncoder 统一命令结果的缩进和行尾，日志跟随等逐行协议单独编码。
func JSONEncoder(out io.Writer) sonic.Encoder {
	encoder := sonic.ConfigDefault.NewEncoder(out)
	encoder.SetIndent(constant.EmptyString, constant.ClientUIJSONIndent)
	return encoder
}

// Code 将动态字段限制在单行代码片段内，避免路径、名称打断 Markdown 列表或表格。
func Code(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return constant.ClientUISpaceRune
		}
		return r
	}, value)
	value = strings.ReplaceAll(value, constant.ClientUIPipe, constant.ClientUIEscapedPipe)
	if value == constant.EmptyString {
		return constant.EmptyString
	}
	var run, longest int
	for i := range len(value) {
		if value[i] == constant.ClientUIBacktick[constant.ClientUINoTicks] {
			run++
			longest = max(longest, run)
		} else {
			run = constant.ClientUINoTicks
		}
	}
	fence := strings.Repeat(constant.ClientUIBacktick, longest+constant.ClientUIFencePadding)
	if strings.HasPrefix(value, constant.ClientUIBacktick) || strings.HasSuffix(value, constant.ClientUIBacktick) {
		value = constant.ClientUIRowGap + value + constant.ClientUIRowGap
	}
	return fence + value + fence
}
