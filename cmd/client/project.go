package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func newProjectCommand() *cobra.Command {
	c := &cobra.Command{Use: constant.CLIProjectGroup, Short: i18n.T(constant.CLIMsgProjectShort), Example: constant.CLIProjectListExample}
	c.AddCommand(
		memoryWrite(constant.CLIProjectGroup, constant.CLICreateAction, constant.CLIMsgProjectCreate, constant.CLIProjectCreateExample),
		memoryWrite(constant.CLIProjectGroup, constant.CLIUpdateAction, constant.CLIMsgProjectUpdate, constant.CLIProjectUpdateExample),
		memoryWrite(constant.CLIProjectGroup, constant.CLIDeleteAction, constant.CLIMsgProjectDelete, constant.CLIProjectDeleteExample),
		memoryRead(constant.CLIProjectGroup, constant.CLIListAction, constant.CLIMsgProjectList, constant.CLIProjectListExample),
		memoryRead(constant.CLIProjectGroup, constant.CLIGetAction, constant.CLIMsgProjectGet, constant.CLIProjectGetExample),
	)
	return c
}
