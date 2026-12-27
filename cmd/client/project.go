package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newProjectCommand() *cobra.Command {
	c := &cobra.Command{Use: projectGroup, Short: i18n.Text(projectShortEN, projectShortZH)}
	c.AddCommand(memoryWrite(projectGroup, createAction), memoryWrite(projectGroup, updateAction), memoryWrite(projectGroup, deleteAction))
	c.AddCommand(memoryRead(projectGroup, listAction, false), memoryRead(projectGroup, getAction, true))
	return c
}
