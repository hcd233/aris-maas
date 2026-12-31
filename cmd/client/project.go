package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newProjectCommand() *cobra.Command {
	c := &cobra.Command{Use: projectGroup, Short: i18n.Text(projectShortEN, projectShortZH), Example: projectListExample}
	c.AddCommand(
		memoryWrite(projectGroup, createAction, projectCreateExample),
		memoryWrite(projectGroup, updateAction, projectUpdateExample),
		memoryWrite(projectGroup, deleteAction, projectDeleteExample),
		memoryRead(projectGroup, listAction, false, projectListExample),
		memoryRead(projectGroup, getAction, true, projectGetExample),
	)
	return c
}
