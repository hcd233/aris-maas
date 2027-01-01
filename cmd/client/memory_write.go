package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func memoryWrite(group, action, short, example string) *cobra.Command {
	var o memory.WriteOptions
	var stdin bool
	o.Group, o.Action = group, action
	cmd := &cobra.Command{Use: action, Short: i18n.T(short), Example: example, Args: cobra.NoArgs}
	if group == constant.CLIProjectGroup {
		cmd.Use += constant.CLINameArgument
		cmd.Args = cobra.ExactArgs(constant.CLIOneArgument)
	}
	if group == constant.CLIMemoryGroup && action != constant.CLIPublishAction {
		cmd.Use += constant.CLIIdArgument
		cmd.Args = cobra.ExactArgs(constant.CLIOneArgument)
	}
	f := cmd.Flags()
	if action != constant.CLIPublishAction && action != constant.CLICreateAction {
		f.Int64Var(&o.Version, constant.CLIVersionFlag, constant.MemoryUnsetVersion, i18n.T(constant.CLIMsgExpectedVersionUsage))
	}
	if group == constant.CLIMemoryGroup {
		f.StringVar(&o.Project, constant.CLIProjectGroup, constant.CLIEmptyOption, i18n.T(constant.CLIMsgProjectUsage))
		if action == constant.CLIPublishAction {
			f.StringVar(&o.Kind, constant.CLIKindFlag, constant.CLIEmptyOption, constant.CLIKindChoices)
		}
		if action == constant.CLIUpdateAction {
			f.StringVar(&o.Status, constant.CLIStatusFlag, constant.CLIEmptyOption, constant.CLITaskChoices)
		}
	}
	if group == constant.CLIProjectGroup && action == constant.CLIUpdateAction {
		f.StringVar(&o.NewName, constant.CLINameFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgNameUsage))
	}
	addTextFlags(cmd, &o)
	if f.Lookup(constant.CLITextFlag) != nil {
		f.BoolVar(&stdin, constant.CLIStdinFlag, false, i18n.T(constant.CLIMsgStdinUsage))
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if len(args) > constant.CLINoArguments {
			o.Argument = args[constant.CLICommandIndex]
		}
		o.JSON = jsonMode(c)
		o.Interactive = interactiveMode(c)
		o.HasVersion = f.Changed(constant.CLIVersionFlag)
		o.HasName = f.Changed(constant.CLINameFlag)
		o.HasTitle = f.Changed(constant.CLITitleFlag)
		o.HasDescription = f.Changed(constant.CLIDescriptionFlag)
		o.HasText = f.Changed(constant.CLITextFlag)
		o.HasStatus = f.Changed(constant.CLIStatusFlag)
		if stdin {
			if o.HasText || o.Interactive {
				return memory.Failure(constant.MemoryConflictingInput)
			}
			o.TextInput = c.InOrStdin()
		}
		if o.Interactive && (o.HasTitle || o.HasDescription || o.HasText) {
			return memory.Failure(constant.MemoryConflictingInput)
		}
		return memory.Write(c.Context(), o, c.OutOrStdout())
	}
	return cmd
}

func addTextFlags(cmd *cobra.Command, o *memory.WriteOptions) {
	f := cmd.Flags()
	group, action := o.Group, o.Action
	if action == constant.CLIDeleteAction || action == constant.CLIClearAction {
		cmd.Long = cmd.Short + constant.NewlineLF + constant.NewlineLF + i18n.T(constant.CLIMsgConfirmAction)
		f.BoolVar(&o.Yes, constant.CLIYesFlag, false, i18n.T(constant.CLIMsgYesUsage))
		f.BoolVar(&o.DryRun, constant.CLIDryRunFlag, false, i18n.T(constant.CLIMsgDryRunUsage))
		return
	}
	cmd.Long = cmd.Short + constant.NewlineLF + constant.NewlineLF + i18n.T(constant.CLIMsgDirectAction)
	if group != constant.CLIPreferenceGroup {
		f.StringVar(&o.Description, constant.CLIDescriptionFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgDescriptionUsage))
	}
	if group == constant.CLIMemoryGroup {
		f.StringVar(&o.Title, constant.CLITitleFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgTitleUsage))
	}
	if group != constant.CLIProjectGroup {
		f.StringVar(&o.Text, constant.CLITextFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgTextUsage))
	}
}
