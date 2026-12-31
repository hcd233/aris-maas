package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/setup"
	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var host string
	var memoryKey, clearMemoryKey, nonInteractive bool
	cmd := &cobra.Command{
		Use:     initCommand,
		Example: initExample,
		Short:   i18n.Text(initShortEN, initShortZH),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return setup.RunInit(cmd.Context(), setup.InitOptions{
				Host: host, ConfigureMemoryKey: memoryKey, ClearMemoryKey: clearMemoryKey,
				NonInteractive: nonInteractive,
				In:             cmd.InOrStdin(),
				Out:            cmd.OutOrStdout(),
			})
		},
	}
	cmd.Flags().StringVar(
		&host,
		hostFlag,
		defaultHost,
		i18n.Text(hostUsageEN, hostUsageZH),
	)
	cmd.Flags().BoolVar(
		&nonInteractive,
		nonInteractiveFlag,
		false,
		i18n.Text(nonInteractiveUsageEN, nonInteractiveUsageZH),
	)
	cmd.Flags().BoolVar(&memoryKey, memoryKeyFlag, false, i18n.Text(memoryKeyUsageEN, memoryKeyUsageZH))
	cmd.Flags().BoolVar(&clearMemoryKey, clearMemoryKeyFlag, false, i18n.Text(clearMemoryKeyUsageEN, clearMemoryKeyUsageZH))
	cmd.MarkFlagsMutuallyExclusive(memoryKeyFlag, clearMemoryKeyFlag)
	return cmd
}
