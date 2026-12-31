package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/skills"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newSkillCommand() *cobra.Command {
	group := &cobra.Command{Use: skillGroup, Aliases: []string{skillsAlias}, Short: i18n.Text(skillShortEN, skillShortZH), Example: skillListExample}
	var json bool
	var requested string
	list := &cobra.Command{
		Use: listAction, Example: skillListExample, Short: i18n.Text(skillListEN, skillListZH), Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return skills.List(cmd.Context(), cmd.OutOrStdout(), requested, version, json)
		},
	}
	list.Flags().BoolVar(&json, jsonFlag, false, i18n.Text(jsonUsageEN, jsonUsageZH))
	var opts skills.Options
	install := &cobra.Command{
		Use: skillInstall, Aliases: []string{skillAdd}, Short: i18n.Text(skillInstallEN, skillInstallZH),
		Long:    i18n.Text(skillHelpEN, skillHelpZH),
		Example: skillInstallExample,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed(projectGroup) && opts.Project == emptyOption || cmd.Flags().Changed(skillDirFlag) && opts.Dir == emptyOption {
				return ierr.Newf(ierr.ErrValidation, i18n.Text(invalidFlagEN, invalidFlagZH), cmd.CommandPath())
			}
			opts.Names = append(opts.Names, args...)
			return skills.Install(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), requested, version, opts)
		},
	}
	f := install.Flags()
	f.StringSliceVarP(&opts.Names, skillGroup, skillNameShort, nil, i18n.Text(skillNameEN, skillNameZH))
	f.StringSliceVarP(&opts.Agents, skillAgentFlag, skillAgentShort, nil, i18n.Text(skillAgentEN, skillAgentZH))
	f.BoolVar(&opts.All, skillAllFlag, false, i18n.Text(skillAllEN, skillAllZH))
	f.BoolVarP(&opts.Global, skillGlobalFlag, skillGlobalShort, false, i18n.Text(skillGlobalEN, skillGlobalZH))
	f.StringVar(&opts.Project, projectGroup, emptyOption, i18n.Text(skillProjectEN, skillProjectZH))
	f.StringVar(&opts.Dir, skillDirFlag, emptyOption, i18n.Text(skillDirEN, skillDirZH))
	f.BoolVarP(&opts.Yes, skillYesFlag, skillYesShort, false, i18n.Text(skillYesEN, skillYesZH))
	f.BoolVar(&opts.Force, skillForceFlag, false, i18n.Text(skillForceEN, skillForceZH))
	f.BoolVar(&opts.DryRun, dryRunFlag, false, i18n.Text(skillPreviewEN, skillPreviewZH))
	for _, cmd := range []*cobra.Command{list, install} {
		cmd.Flags().StringVar(&requested, constant.ArisClientCommandVersion, skillBundled, i18n.Text(skillVersionEN, skillVersionZH))
	}
	group.AddCommand(list, install)
	return group
}
