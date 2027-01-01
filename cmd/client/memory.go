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
	case constant.CLIMemoryGroup, constant.CLIProjectGroup, constant.CLIPreferenceGroup:
		return true
	}
	return false
}

func newMemoryCommand() *cobra.Command {
	c := &cobra.Command{Use: constant.CLIMemoryGroup, Short: i18n.T(constant.CLIMsgMemoryShort), Example: constant.CLIMemoryListExample}
	c.AddCommand(
		memoryWrite(constant.CLIMemoryGroup, constant.CLIPublishAction, constant.CLIMsgMemoryPublish, constant.CLIMemoryPublishExample),
		memoryWrite(constant.CLIMemoryGroup, constant.CLIUpdateAction, constant.CLIMsgMemoryUpdate, constant.CLIMemoryUpdateExample),
		memoryWrite(constant.CLIMemoryGroup, constant.CLIDeleteAction, constant.CLIMsgMemoryDelete, constant.CLIMemoryDeleteExample),
		memoryRead(constant.CLIMemoryGroup, constant.CLIListAction, constant.CLIMsgMemoryList, constant.CLIMemoryListExample),
		memoryRead(constant.CLIMemoryGroup, constant.CLIGetAction, constant.CLIMsgMemoryGet, constant.CLIMemoryGetExample),
		memoryRead(constant.CLIMemoryGroup, constant.CLIQuotaAction, constant.CLIMsgMemoryQuota, constant.CLIMemoryQuotaExample),
	)
	return c
}

func memoryRead(group, action, short, example string) *cobra.Command {
	o := memory.Options{Group: group, Action: action}
	c := &cobra.Command{
		Use: action, Example: example, Args: cobra.NoArgs,
		Short: i18n.T(short),
	}
	argument := action == constant.CLIGetAction && group != constant.CLIPreferenceGroup
	if argument {
		c.Args = cobra.ExactArgs(constant.CLIOneArgument)
		c.Use += constant.CLINameArgument
		if group == constant.CLIMemoryGroup {
			c.Use = action + constant.CLIIdArgument
		}
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if argument {
			o.Argument = args[constant.CLICommandIndex]
		}
		o.HasVersion = cmd.Flags().Changed(constant.CLIVersionFlag)
		o.JSON = jsonMode(cmd)
		return memory.Read(cmd.Context(), o, cmd.OutOrStdout())
	}
	f := c.Flags()
	if group == constant.CLIMemoryGroup {
		f.StringVar(&o.Project, constant.CLIProjectGroup, constant.CLIEmptyOption, i18n.T(constant.CLIMsgProjectUsage))
		if action == constant.CLIListAction {
			f.StringVar(&o.Kind, constant.CLIKindFlag, constant.CLIEmptyOption, constant.CLIKindChoices)
			f.StringVar(&o.Status, constant.CLIStatusFlag, constant.CLIEmptyOption, constant.CLITaskChoices)
		}
		if action == constant.CLIGetAction {
			f.Int64Var(&o.Version, constant.CLIVersionFlag, constant.MemoryUnsetVersion, i18n.T(constant.CLIMsgExpectedVersionUsage))
		}
	}
	if action == constant.CLIListAction {
		f.IntVar(&o.Limit, constant.CLILimitFlag, constant.MemoryPageDefault, i18n.T(constant.CLIMsgLimitUsage))
		f.StringVar(&o.Cursor, constant.CLICursorFlag, constant.CLIEmptyOption, i18n.T(constant.CLIMsgCursorUsage))
	}
	return c
}
