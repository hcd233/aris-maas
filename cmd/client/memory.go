package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/memory"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/spf13/cobra"
)

func memoryCommand(cmd *cobra.Command) bool {
	if cmd == nil || !cmd.HasParent() {
		return false
	}
	switch cmd.Parent().Name() {
	case memoryGroup, projectGroup, preferenceGroup:
		return true
	}
	return false
}

func newMemoryCommand() *cobra.Command {
	c := &cobra.Command{Use: memoryGroup, Short: i18n.Text(memoryShortEN, memoryShortZH)}
	c.AddCommand(memoryWrite(memoryGroup, publishAction), memoryWrite(memoryGroup, updateAction), memoryWrite(memoryGroup, deleteAction))
	c.AddCommand(memoryRead(memoryGroup, listAction, false), memoryRead(memoryGroup, getAction, true), memoryRead(memoryGroup, quotaAction, false))
	return c
}

func memoryRead(group, action string, argument bool) *cobra.Command {
	o := memory.Options{Group: group, Action: action}
	c := &cobra.Command{Use: action, Short: i18n.Text(readActionEN+group+commandSeparator+action, readActionZH+group+commandSeparator+action), Args: cobra.NoArgs}
	if argument {
		c.Args = cobra.ExactArgs(oneArgument)
		c.Use += nameArgument
		if group == memoryGroup {
			c.Use = action + idArgument
		}
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if argument {
			o.Argument = args[commandIndex]
		}
		o.HasVersion = cmd.Flags().Changed(versionFlag)
		return memory.Read(cmd.Context(), o, cmd.OutOrStdout())
	}
	f := c.Flags()
	f.BoolVar(&o.JSON, jsonFlag, false, i18n.Text(jsonUsageEN, jsonUsageZH))
	if group == memoryGroup {
		f.StringVar(&o.Project, projectGroup, emptyOption, i18n.Text(projectUsageEN, projectUsageZH))
		if action == listAction {
			f.StringVar(&o.Kind, kindFlag, emptyOption, kindChoices)
			f.StringVar(&o.Status, statusFlag, emptyOption, taskChoices)
		}
		if action == getAction {
			f.Int64Var(&o.Version, versionFlag, unsetVersion, i18n.Text(expectedVersionUsageEN, expectedVersionUsageZH))
		}
	}
	if action == listAction {
		f.IntVar(&o.Limit, limitFlag, constant.MemoryPageDefault, i18n.Text(limitUsageEN, limitUsageZH))
		f.StringVar(&o.Cursor, cursorFlag, emptyOption, i18n.Text(cursorUsageEN, cursorUsageZH))
	}
	return c
}
