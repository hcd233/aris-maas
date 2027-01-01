package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/status"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func newStatusCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     constant.CLIStatusCommand,
		Example: constant.CLIStatusExample,
		Short:   i18n.T(constant.CLIMsgStatusShort),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return status.RunStatus(cmd.Context(), status.StatusOptions{
				In:   cmd.InOrStdin(),
				Out:  cmd.OutOrStdout(),
				JSON: jsonMode(cmd), Interactive: interactiveMode(cmd),
			})
		},
	}
	return cmd
}
