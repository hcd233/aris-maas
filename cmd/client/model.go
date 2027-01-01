package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/model"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func newModelCommand() *cobra.Command {
	cmd := &cobra.Command{Use: constant.CLIModelCommand, Short: i18n.T(constant.CLIMsgModelShort), Example: constant.CLIModelExample}
	cmd.AddCommand(newModelExportCommand())
	return cmd
}

func newModelExportCommand() *cobra.Command {
	var opts model.ExportOptions
	cmd := &cobra.Command{
		Use:     constant.CLIExportCommand,
		Short:   i18n.T(constant.CLIMsgExportShort),
		Example: constant.CLIExportExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.In, opts.Out = cmd.InOrStdin(), cmd.OutOrStdout()
			opts.Interactive, opts.JSON = interactiveMode(cmd), jsonMode(cmd)
			return model.RunExport(cmd.Context(), opts)
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Target, constant.CLIExportTargetFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgExportTarget))
	f.StringSliceVar(&opts.Models, constant.CLIModelCommand, nil, i18n.T(constant.CLIMsgExportModels))
	f.StringVar(&opts.Protocol, constant.CLIExportProtocolFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgExportProtocol))
	f.StringArrayVar(&opts.Providers, constant.CLIExportProviderFlag, nil, i18n.T(constant.CLIMsgExportProvider))
	f.BoolVar(&opts.DryRun, constant.CLIDryRunFlag, false, i18n.T(constant.CLIMsgExportDryRun))
	f.BoolVar(&opts.Yes, constant.CLIYesFlag, false, i18n.T(constant.CLIMsgExportYes))
	return cmd
}
