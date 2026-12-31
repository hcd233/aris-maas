package ui

import (
	"io"
	"strings"
	"unicode"

	"github.com/bytedance/sonic"
)

// JSONEncoder 统一命令结果的缩进和行尾，日志跟随等逐行协议单独编码。
func JSONEncoder(out io.Writer) sonic.Encoder {
	encoder := sonic.ConfigDefault.NewEncoder(out)
	encoder.SetIndent(noDetail, jsonIndent)
	return encoder
}

// Code 将动态字段限制在单行代码片段内，避免路径、名称打断 Markdown 列表或表格。
func Code(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return spaceRune
		}
		return r
	}, value)
	value = strings.ReplaceAll(value, pipe, escapedPipe)
	if value == noDetail {
		return noDetail
	}
	var run, longest int
	for i := range len(value) {
		if value[i] == backtick[noTicks] {
			run++
			longest = max(longest, run)
		} else {
			run = noTicks
		}
	}
	fence := strings.Repeat(backtick, longest+fencePadding)
	if strings.HasPrefix(value, backtick) || strings.HasSuffix(value, backtick) {
		value = rowGap + value + rowGap
	}
	return fence + value + fence
}
