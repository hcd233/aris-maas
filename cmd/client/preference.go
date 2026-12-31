package main

import (
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/spf13/cobra"
)

func newPreferenceCommand() *cobra.Command {
	c := &cobra.Command{Use: preferenceGroup, Short: i18n.T(msgPreferenceShort), Example: preferenceGetExample}
	c.AddCommand(
		memoryWrite(preferenceGroup, setAction, msgPreferenceSet, preferenceSetExample),
		memoryWrite(preferenceGroup, clearAction, msgPreferenceClear, preferenceClearExample),
		memoryRead(preferenceGroup, getAction, msgPreferenceGet, preferenceGetExample),
	)
	return c
}
