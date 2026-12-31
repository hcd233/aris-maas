package port

import (
	"context"
	"io"
)

// GoogleRelay transfers ownership of the upstream body to the caller.
type GoogleRelay struct {
	Cancel context.CancelFunc
	// StreamCtx 仅在流式转发时交给写回调，保留独立的审计和活动标识。
	StreamCtx   context.Context
	Status      int
	ContentType string
	Body        io.ReadCloser
}
