//go:build !darwin && !linux

package agent

import (
	"context"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func installPlatformService(_, _ string, _ []string) error {
	return ierr.New(ierr.ErrValidation, i18n.T(constant.AgentMsgServiceInstallWarning))
}

func activatePlatformService(_ context.Context, _ string) (bool, error) {
	return false, nil
}
