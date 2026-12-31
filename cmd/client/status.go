package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/status"
	"github.com/spf13/cobra"
)

func newStatusCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     statusCommand,
		Example: statusExample,
		Short:   i18n.T(msgStatusShort),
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
