package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/setup"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var host string
	var memoryKey, clearMemoryKey, nonInteractive bool
	cmd := &cobra.Command{
		Use:     initCommand,
		Example: initExample,
		Short:   i18n.T(msgInitShort),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if nonInteractive && interactiveMode(cmd) {
				return ierr.New(ierr.ErrValidation, i18n.T(msgInitConflict))
			}
			if memoryKey && clearMemoryKey {
				return ierr.New(ierr.ErrValidation, i18n.T(msgMemoryKeyConflict))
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
		hostFlag,
		defaultHost,
		i18n.T(msgHostUsage),
	)
	cmd.Flags().BoolVar(
		&nonInteractive,
		nonInteractiveFlag,
		false,
		i18n.T(msgNonInteractiveUsage),
	)
	cmd.Flags().BoolVar(&memoryKey, memoryKeyFlag, false, i18n.T(msgMemoryKeyUsage))
	cmd.Flags().BoolVar(&clearMemoryKey, clearMemoryKeyFlag, false, i18n.T(msgClearMemoryKeyUsage))
	return cmd
}
