package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/setup"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var host string
	var memoryKey, clearMemoryKey, nonInteractive bool
	cmd := &cobra.Command{
		Use:     constant.CLIInitCommand,
		Example: constant.CLIInitExample,
		Short:   i18n.T(constant.CLIMsgInitShort),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if nonInteractive && interactiveMode(cmd) {
				return ierr.New(ierr.ErrValidation, i18n.T(constant.CLIMsgInitConflict))
			}
			if memoryKey && clearMemoryKey {
				return ierr.New(ierr.ErrValidation, i18n.T(constant.CLIMsgMemoryKeyConflict))
			}
			return setup.RunInit(cmd.Context(), setup.InitOptions{
				Host: host, ConfigureMemoryKey: memoryKey, ClearMemoryKey: clearMemoryKey,
				Interactive: interactiveMode(cmd), JSON: jsonMode(cmd),
				In:  cmd.InOrStdin(),
				Out: cmd.OutOrStdout(),
			})
		},
	}
	cmd.Flags().StringVar(
		&host,
		constant.CLIHostFlag,
		constant.CLIDefaultHost,
		i18n.T(constant.CLIMsgHostUsage),
	)
	cmd.Flags().BoolVar(
		&nonInteractive,
		constant.CLINonInteractiveFlag,
		false,
		i18n.T(constant.CLIMsgNonInteractiveUsage),
	)
	cmd.Flags().BoolVar(&memoryKey, constant.CLIMemoryKeyFlag, false, i18n.T(constant.CLIMsgMemoryKeyUsage))
	cmd.Flags().BoolVar(&clearMemoryKey, constant.CLIClearMemoryKeyFlag, false, i18n.T(constant.CLIMsgClearMemoryKeyUsage))
	return cmd
}
