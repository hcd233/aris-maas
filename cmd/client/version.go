package main

import (
	"fmt"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/spf13/cobra"
)

// version 由 release 构建通过 -ldflags "-X main.version=<tag>" 注入，本地构建默认 dev。
var version = constant.ArisClientDevVersion

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   constant.ArisClientCommandVersion,
		Short: i18n.T(constant.CLIMsgVersionShort),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return printVersion(cmd)
		},
	}
}

type versionReport struct {
	Version string `json:"version"`
}

func printVersion(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()
	if jsonMode(cmd) {
		return ui.JSONEncoder(out).Encode(versionReport{Version: version})
	}
	_, err := fmt.Fprintf(out, constant.CLIVersionFormat, version)
	return err
}
