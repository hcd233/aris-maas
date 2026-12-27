package command

import (
	"context"

	"github.com/hcd233/aris-mass/internal/application/apikey/port"
	"github.com/hcd233/aris-mass/internal/common/ierr"
)

type updateMemoryAccessHandler struct{ writer port.MemoryAccessWriter }

func NewUpdateMemoryAccessHandler(w port.MemoryAccessWriter) port.UpdateMemoryAccessHandler {
	return &updateMemoryAccessHandler{w}
}

func (h *updateMemoryAccessHandler) Handle(ctx context.Context, c port.UpdateMemoryAccessCommand) error {
	if c.RequesterID == 0 || c.KeyID == 0 || !c.Access.Valid() {
		return ierr.ErrBadRequest
	}
	return h.writer.SetMemoryAccess(ctx, c.RequesterID, c.KeyID, c.Access)
}
