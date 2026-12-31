package query

import (
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func ValidateCatalog(actor port.Actor, in wire.CatalogQuery) error {
	if err := validateMachine(actor, in.MachineID, in.Harness); err != nil {
		return err
	}
	if in.CatalogID == "" || in.Part < 0 || in.Part >= constant.AgentMaxParts {
		return ierr.ErrBadRequest
	}
	return nil
}
