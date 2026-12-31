package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/model"
	"github.com/spf13/cobra"
)

func newModelCommand() *cobra.Command {
	cmd := &cobra.Command{Use: modelCommand, Short: i18n.T(msgModelShort), Example: modelExample}
	cmd.AddCommand(newModelExportCommand())
	return cmd
}

func newModelExportCommand() *cobra.Command {
	var opts model.ExportOptions
	cmd := &cobra.Command{
		Use:     exportCommand,
		Short:   i18n.T(msgExportShort),
		Example: exportExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.In, opts.Out = cmd.InOrStdin(), cmd.OutOrStdout()
			opts.Interactive, opts.JSON = interactiveMode(cmd), jsonMode(cmd)
			return model.RunExport(cmd.Context(), opts)
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Target, exportTargetFlag, emptyOption, i18n.T(msgExportTarget))
	f.StringSliceVar(&opts.Models, modelCommand, nil, i18n.T(msgExportModels))
	f.StringVar(&opts.Protocol, exportProtocolFlag, emptyOption, i18n.T(msgExportProtocol))
	f.StringArrayVar(&opts.Providers, exportProviderFlag, nil, i18n.T(msgExportProvider))
	f.BoolVar(&opts.DryRun, dryRunFlag, false, i18n.T(msgExportDryRun))
	f.BoolVar(&opts.Yes, yesFlag, false, i18n.T(msgExportYes))
	return cmd
}
