package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newPreferenceCommand() *cobra.Command {
	c := &cobra.Command{Use: preferenceGroup, Short: i18n.Text(preferenceShortEN, preferenceShortZH)}
	c.AddCommand(memoryWrite(preferenceGroup, setAction), memoryWrite(preferenceGroup, clearAction))
	c.AddCommand(memoryRead(preferenceGroup, getAction, false))
	return c
}
