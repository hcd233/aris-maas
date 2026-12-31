package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/skills"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newSkillCommand() *cobra.Command {
	group := &cobra.Command{Use: skillGroup, Aliases: []string{skillsAlias}, Short: i18n.T(msgSkillShort), Example: skillListExample}
	var requested string
	list := &cobra.Command{
		Use: listAction, Example: skillListExample, Short: i18n.T(msgSkillList), Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return skills.List(cmd.Context(), cmd.OutOrStdout(), requested, version, jsonMode(cmd))
		},
	}
	var opts skills.Options
	install := &cobra.Command{
		Use: skillInstall, Aliases: []string{skillAdd}, Short: i18n.T(msgSkillInstall),
		Long:    i18n.T(msgSkillHelp),
		Example: skillInstallExample,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed(projectGroup) && opts.Project == emptyOption || cmd.Flags().Changed(skillDirFlag) && opts.Dir == emptyOption {
				return ierr.Newf(ierr.ErrValidation, i18n.T(msgInvalidFlag), cmd.CommandPath())
			}
			opts.Interactive, opts.JSON = interactiveMode(cmd), jsonMode(cmd)
			opts.Names = append(opts.Names, args...)
			return skills.Install(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), requested, version, opts)
		},
	}
	f := install.Flags()
	f.StringSliceVarP(&opts.Names, skillGroup, skillNameShort, nil, i18n.T(msgSkillName))
	f.StringSliceVarP(&opts.Agents, skillAgentFlag, skillAgentShort, nil, i18n.T(msgSkillAgent))
	f.BoolVar(&opts.All, skillAllFlag, false, i18n.T(msgSkillAll))
	f.BoolVarP(&opts.Global, skillGlobalFlag, skillGlobalShort, false, i18n.T(msgSkillGlobal))
	f.StringVar(&opts.Project, projectGroup, emptyOption, i18n.T(msgSkillProject))
	f.StringVar(&opts.Dir, skillDirFlag, emptyOption, i18n.T(msgSkillDir))
	f.BoolVarP(&opts.Yes, skillYesFlag, skillYesShort, false, i18n.T(msgSkillYes))
	f.BoolVar(&opts.Force, skillForceFlag, false, i18n.T(msgSkillForce))
	f.BoolVar(&opts.DryRun, dryRunFlag, false, i18n.T(msgSkillPreview))
	for _, cmd := range []*cobra.Command{list, install} {
		cmd.Flags().StringVar(&requested, constant.ArisClientCommandVersion, skillBundled, i18n.T(msgSkillVersion))
	}
	group.AddCommand(list, install)
	return group
}
