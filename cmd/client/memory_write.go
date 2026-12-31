package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/memory"
	"github.com/spf13/cobra"
)

func memoryWrite(group, action, example string) *cobra.Command {
	var o memory.WriteOptions
	var stdin bool
	o.Group, o.Action = group, action
	cmd := &cobra.Command{Use: action, Example: example, Args: cobra.NoArgs}
	if group == projectGroup {
		cmd.Use += nameArgument
		cmd.Args = cobra.ExactArgs(oneArgument)
	}
	if group == memoryGroup && action != publishAction {
		cmd.Use += idArgument
		cmd.Args = cobra.ExactArgs(oneArgument)
	}
	f := cmd.Flags()
	f.BoolVar(&o.JSON, jsonFlag, false, i18n.Text(jsonUsageEN, jsonUsageZH))
	if action != publishAction && action != createAction {
		f.Int64Var(&o.Version, versionFlag, unsetVersion, i18n.Text(expectedVersionUsageEN, expectedVersionUsageZH))
	}
	if group == memoryGroup {
		f.StringVar(&o.Project, projectGroup, emptyOption, i18n.Text(projectUsageEN, projectUsageZH))
		if action == publishAction {
			f.StringVar(&o.Kind, kindFlag, emptyOption, kindChoices)
		}
		if action == updateAction {
			f.StringVar(&o.Status, statusFlag, emptyOption, taskChoices)
		}
	}
	if group == projectGroup && action == updateAction {
		f.StringVar(&o.NewName, nameFlag, emptyOption, i18n.Text(nameUsageEN, nameUsageZH))
	}
	addTextFlags(cmd, &o)
	if f.Lookup(textFlag) != nil {
		f.BoolVar(&stdin, stdinFlag, false, i18n.Text(stdinUsageEN, stdinUsageZH))
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if len(args) > noArguments {
			o.Argument = args[commandIndex]
		}
		o.HasVersion = f.Changed(versionFlag)
		o.HasName = f.Changed(nameFlag)
		o.HasTitle = f.Changed(titleFlag)
		o.HasDescription = f.Changed(descriptionFlag)
		o.HasText = f.Changed(textFlag)
		o.HasStatus = f.Changed(statusFlag)
		if stdin {
			if o.HasText || o.Interactive {
				return memory.Failure(conflictingInput)
			}
			o.TextInput = c.InOrStdin()
		}
		if o.Interactive && (o.HasTitle || o.HasDescription || o.HasText) {
			return memory.Failure(conflictingInput)
		}
		return memory.Write(c.Context(), o, c.OutOrStdout())
	}
	return cmd
}

func addTextFlags(cmd *cobra.Command, o *memory.WriteOptions) {
	f := cmd.Flags()
	group, action := o.Group, o.Action
	if action == deleteAction || action == clearAction {
		cmd.Short = i18n.Text(confirmActionEN+action, confirmActionZH+action)
		f.BoolVar(&o.Yes, yesFlag, false, i18n.Text(yesUsageEN, yesUsageZH))
		f.BoolVar(&o.DryRun, dryRunFlag, false, i18n.Text(dryRunUsageEN, dryRunUsageZH))
		return
	}
	cmd.Short = i18n.Text(directActionEN, directActionZH)
	f.BoolVar(&o.Interactive, interactiveFlag, false, i18n.Text(interactiveUsageEN, interactiveUsageZH))
	if group != preferenceGroup {
		f.StringVar(&o.Description, descriptionFlag, emptyOption, i18n.Text(descriptionUsageEN, descriptionUsageZH))
	}
	if group == memoryGroup {
		f.StringVar(&o.Title, titleFlag, emptyOption, i18n.Text(titleUsageEN, titleUsageZH))
	}
	if group != projectGroup {
		f.StringVar(&o.Text, textFlag, emptyOption, i18n.Text(textUsageEN, textUsageZH))
	}
}
