package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newProjectCommand() *cobra.Command {
	c := &cobra.Command{Use: projectGroup, Short: i18n.T(msgProjectShort), Example: projectListExample}
	c.AddCommand(
		memoryWrite(projectGroup, createAction, msgProjectCreate, projectCreateExample),
		memoryWrite(projectGroup, updateAction, msgProjectUpdate, projectUpdateExample),
		memoryWrite(projectGroup, deleteAction, msgProjectDelete, projectDeleteExample),
		memoryRead(projectGroup, listAction, msgProjectList, projectListExample),
		memoryRead(projectGroup, getAction, msgProjectGet, projectGetExample),
	)
	return c
}
