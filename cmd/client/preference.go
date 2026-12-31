package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newPreferenceCommand() *cobra.Command {
	c := &cobra.Command{Use: preferenceGroup, Short: i18n.Text(preferenceShortEN, preferenceShortZH), Example: preferenceGetExample}
	c.AddCommand(
		memoryWrite(preferenceGroup, setAction, preferenceSetExample),
		memoryWrite(preferenceGroup, clearAction, preferenceClearExample),
		memoryRead(preferenceGroup, getAction, false, preferenceGetExample),
	)
	return c
}
