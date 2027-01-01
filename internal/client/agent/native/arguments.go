package native

import (
	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

type argumentVisibility struct {
	Hidden   sonic.NoCopyRawMessage `json:"hidden"`
	Redacted sonic.NoCopyRawMessage `json:"redacted"`
}

// ToolArguments 保留可见参数的原始 JSON，包括键序、数值精度和字符串转义。
// 只识别对象自身的显式隐藏标记，不按参数名或内容推断可见性。
func ToolArguments(raw sonic.NoCopyRawMessage) (*string, bool) {
	if len(raw) == constant.ClientNoBytes || string(raw) == constant.NullJSONLiteral {
		return nil, false
	}
	var flags argumentVisibility
	if raw[constant.ClientFirstByte] != '{' || sonic.Unmarshal(raw, &flags) != nil {
		return nil, true
	}
	if string(flags.Hidden) == constant.NativeJSONTrue || string(flags.Redacted) == constant.NativeJSONTrue {
		return nil, true
	}
	return new(string(raw)), false
}
