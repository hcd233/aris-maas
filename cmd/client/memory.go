package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/common/constant"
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
	c := &cobra.Command{Use: memoryGroup, Short: i18n.T(msgMemoryShort), Example: memoryListExample}
	c.AddCommand(
		memoryWrite(memoryGroup, publishAction, msgMemoryPublish, memoryPublishExample),
		memoryWrite(memoryGroup, updateAction, msgMemoryUpdate, memoryUpdateExample),
		memoryWrite(memoryGroup, deleteAction, msgMemoryDelete, memoryDeleteExample),
		memoryRead(memoryGroup, listAction, msgMemoryList, memoryListExample),
		memoryRead(memoryGroup, getAction, msgMemoryGet, memoryGetExample),
		memoryRead(memoryGroup, quotaAction, msgMemoryQuota, memoryQuotaExample),
	)
	return c
}

func memoryRead(group, action, short, example string) *cobra.Command {
	o := memory.Options{Group: group, Action: action}
	c := &cobra.Command{
		Use: action, Example: example, Args: cobra.NoArgs,
		Short: i18n.T(short),
	}
	argument := action == getAction && group != preferenceGroup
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
		o.JSON = jsonMode(cmd)
		return memory.Read(cmd.Context(), o, cmd.OutOrStdout())
	}
	f := c.Flags()
	if group == memoryGroup {
		f.StringVar(&o.Project, projectGroup, emptyOption, i18n.T(msgProjectUsage))
		if action == listAction {
			f.StringVar(&o.Kind, kindFlag, emptyOption, kindChoices)
			f.StringVar(&o.Status, statusFlag, emptyOption, taskChoices)
		}
		if action == getAction {
			f.Int64Var(&o.Version, versionFlag, unsetVersion, i18n.T(msgExpectedVersionUsage))
		}
	}
	if action == listAction {
		f.IntVar(&o.Limit, limitFlag, constant.MemoryPageDefault, i18n.T(msgLimitUsage))
		f.StringVar(&o.Cursor, cursorFlag, emptyOption, i18n.T(msgCursorUsage))
	}
	return c
}
