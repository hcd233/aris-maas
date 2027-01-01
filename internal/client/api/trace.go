package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// ValidTraceID 只接受服务端生成的小写规范 UUID v4，拒绝其他可解析形式。
func ValidTraceID(id string) bool {
	if len(id) != constant.ClientAPITraceIDLength {
		return false
	}
	value, err := uuid.Parse(id)
	if err != nil || value.Version() != constant.ClientAPITraceIDVersion {
		return false
	}
	return value.Variant() == uuid.RFC4122 && value.String() == id
}

func responseTraceID(header http.Header) string {
	values := header.Values(constant.HTTPHeaderTraceID)
	if len(values) != constant.ClientAPISingleTraceHeader || !ValidTraceID(values[constant.ClientAPIFirstByteIndex]) {
		return constant.EmptyString
	}
	return values[constant.ClientAPIFirstByteIndex]
}

// TraceID 只读取本次响应的元数据，不解析错误字符串。
func TraceID(err error) string {
	var request *RequestError
	if errors.As(err, &request) {
		return request.traceID
	}
	return constant.EmptyString
}

func withAgentTrace(err error, id string) error {
	if err == nil || id == constant.EmptyString {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return &RequestError{diagnostic: err, message: i18n.T(constant.APIMsgAgentFailure), traceID: id}
}
