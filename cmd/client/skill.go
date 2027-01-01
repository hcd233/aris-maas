package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/skills"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newSkillCommand() *cobra.Command {
	group := &cobra.Command{Use: constant.CLISkillGroup, Aliases: []string{constant.CLISkillsAlias}, Short: i18n.T(constant.CLIMsgSkillShort), Example: constant.CLISkillListExample}
	var requested string
	list := &cobra.Command{
		Use: constant.CLIListAction, Example: constant.CLISkillListExample, Short: i18n.T(constant.CLIMsgSkillList), Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return skills.List(cmd.Context(), cmd.OutOrStdout(), requested, version, jsonMode(cmd))
		},
	}
	var opts skills.Options
	install := &cobra.Command{
		Use: constant.CLISkillInstall, Aliases: []string{constant.CLISkillAdd}, Short: i18n.T(constant.CLIMsgSkillInstall),
		Long:    i18n.T(constant.CLIMsgSkillHelp),
		Example: constant.CLISkillInstallExample,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed(constant.CLIProjectGroup) && opts.Project == constant.CLIEmptyOption || cmd.Flags().Changed(constant.CLISkillDirFlag) && opts.Dir == constant.CLIEmptyOption {
				return ierr.Newf(ierr.ErrValidation, i18n.T(constant.CLIMsgInvalidFlag), cmd.CommandPath())
			}
			opts.Interactive, opts.JSON = interactiveMode(cmd), jsonMode(cmd)
			opts.Names = append(opts.Names, args...)
			return skills.Install(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), requested, version, opts)
		},
	}
	f := install.Flags()
	f.StringSliceVarP(&opts.Names, constant.CLISkillGroup, constant.CLISkillNameShort, nil, i18n.T(constant.CLIMsgSkillName))
	f.StringSliceVarP(&opts.Agents, constant.CLISkillAgentFlag, constant.CLISkillAgentShort, nil, i18n.T(constant.CLIMsgSkillAgent))
	f.BoolVar(&opts.All, constant.CLISkillAllFlag, false, i18n.T(constant.CLIMsgSkillAll))
	f.BoolVarP(&opts.Global, constant.CLISkillGlobalFlag, constant.CLISkillGlobalShort, false, i18n.T(constant.CLIMsgSkillGlobal))
	f.StringVar(&opts.Project, constant.CLIProjectGroup, constant.CLIEmptyOption, i18n.T(constant.CLIMsgSkillProject))
	f.StringVar(&opts.Dir, constant.CLISkillDirFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgSkillDir))
	f.BoolVarP(&opts.Yes, constant.CLISkillYesFlag, constant.CLISkillYesShort, false, i18n.T(constant.CLIMsgSkillYes))
	f.BoolVar(&opts.Force, constant.CLISkillForceFlag, false, i18n.T(constant.CLIMsgSkillForce))
	f.BoolVar(&opts.DryRun, constant.CLIDryRunFlag, false, i18n.T(constant.CLIMsgSkillPreview))
	for _, cmd := range []*cobra.Command{list, install} {
		cmd.Flags().StringVar(&requested, constant.ArisClientCommandVersion, constant.CLISkillBundled, i18n.T(constant.CLIMsgSkillVersion))
	}
	group.AddCommand(list, install)
	return group
}
