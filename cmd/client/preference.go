package main

import (
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

func newPreferenceCommand() *cobra.Command {
	c := &cobra.Command{Use: constant.CLIPreferenceGroup, Short: i18n.T(constant.CLIMsgPreferenceShort), Example: constant.CLIPreferenceGetExample}
	c.AddCommand(
		memoryWrite(constant.CLIPreferenceGroup, constant.CLISetAction, constant.CLIMsgPreferenceSet, constant.CLIPreferenceSetExample),
		memoryWrite(constant.CLIPreferenceGroup, constant.CLIClearAction, constant.CLIMsgPreferenceClear, constant.CLIPreferenceClearExample),
		memoryRead(constant.CLIPreferenceGroup, constant.CLIGetAction, constant.CLIMsgPreferenceGet, constant.CLIPreferenceGetExample),
	)
	return c
}
