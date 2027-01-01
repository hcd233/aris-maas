package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/update"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func newUpdateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   constant.ArisClientCommandUpdate,
		Short: i18n.T(constant.CLIMsgUpdateShort),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			interactive := interactiveMode(cmd)
			opts := update.Options{
				Current:    version,
				JSON:       jsonMode(cmd),
				NoProgress: cmd.Flags().Changed(constant.CLIInteractiveFlag) && !interactive,
				Out:        cmd.OutOrStdout(),
			}
			if interactive {
				opts.In = cmd.InOrStdin()
			}
			return update.Run(cmd.Context(), opts)
		},
	}
}
