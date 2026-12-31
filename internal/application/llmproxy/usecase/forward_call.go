package usecase

import (
	"context"
	"net/http"

	"github.com/hcd233/aris-mass/internal/application/llmproxy/port"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
)

// forwardCall 收敛单次上游转发的失败审计、上游错误映射与成功/转换失败响应构造。
type forwardCall struct {
	sub  TaskSubmitter
	met  TokenUsageRecorder
	base callOutcome
	kind enum.ProtocolKind
	fb   []byte
}

func newForwardCall(sub TaskSubmitter, met TokenUsageRecorder, base callOutcome, kind enum.ProtocolKind, fb []byte) forwardCall {
	return forwardCall{sub: sub, met: met, base: base, kind: kind, fb: fb}
}

// fail 记录上游失败审计并映射为上游代理错误（上游状态码或默认 502）。
func (f forwardCall) fail(ctx context.Context, firstTokenLatencyMs int64, err error) (port.Result, error) {
	out := f.base
	out.firstTokenLatencyMs = firstTokenLatencyMs
	out.err = err
	recordModelCall(ctx, f.sub, f.met, out)
	return nil, ProxyErrorFromUpstream(err, f.kind, f.fb)
}

// jsonOK 构造带透传响应头与 JSON Content-Type 的 HTTP 200 结果。
func (f forwardCall) jsonOK(ctx context.Context, body []byte) (port.Result, error) {
	headers := buildPassthroughHeaders(ctx)
	headers[constant.HTTPHeaderContentType] = constant.HTTPContentTypeJSON
	return &port.JSONResult{
		StatusCode: http.StatusOK,
		Headers:    headers,
		Body:       body,
		Protocol:   f.kind,
	}, nil
}

// convFail 构造上游响应转换失败的固定 HTTP 500 错误（不重复记录上游失败审计）。
func (f forwardCall) convFail(err error) (port.Result, error) {
	return nil, &port.ProxyError{
		StatusCode: http.StatusInternalServerError,
		Headers:    map[string]string{constant.HTTPHeaderContentType: constant.HTTPContentTypeJSON},
		Body:       f.fb,
		Cause:      err,
		Protocol:   f.kind,
	}
}
