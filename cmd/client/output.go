package main

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func jsonMode(cmd *cobra.Command) bool {
	enabled, err := cmd.Root().PersistentFlags().GetBool(constant.CLIJSONFlag)
	return err == nil && enabled
}

func interactiveMode(cmd *cobra.Command) bool {
	enabled, err := cmd.Root().PersistentFlags().GetBool(constant.CLIInteractiveFlag)
	return err == nil && enabled
}

func writeView[T any](cmd *cobra.Command, v T, render func() string) error {
	out := cmd.OutOrStdout()
	if jsonMode(cmd) {
		return ui.JSONEncoder(out).Encode(v)
	}
	_, err := fmt.Fprintln(out, render())
	return err
}

func validateModes(cmd *cobra.Command) error {
	if !jsonMode(cmd) || !interactiveMode(cmd) {
		return nil
	}
	if memoryCommand(cmd) {
		return memory.Failure(constant.MemoryConflictingInput)
	}
	return ierr.New(ierr.ErrValidation, i18n.T(constant.CLIMsgModeConflict))
}

type commandHelp struct {
	Command     string           `json:"command"`
	Description string           `json:"description"`
	Usage       string           `json:"usage"`
	Examples    []string         `json:"examples"`
	Commands    []subcommandHelp `json:"commands,omitempty"`
	Flags       []flagHelp       `json:"flags"`
}

type flagHelp struct {
	Name        string `json:"name"`
	Shorthand   string `json:"shorthand,omitempty"`
	Type        string `json:"type"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

type subcommandHelp struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func printHelp(cmd *cobra.Command) error {
	if err := validateModes(cmd); err != nil {
		return err
	}
	// help <子命令> 不会解析目标命令的选项，先合并继承的全局开关。
	cmd.InheritedFlags()
	info := commandHelp{
		Command:     cmd.CommandPath(),
		Description: cmp.Or(cmd.Long, cmd.Short),
		Usage:       cmd.UseLine(),
		Examples:    strings.Split(cmd.Example, constant.CLIExampleSeparator),
	}
	if cmd.HasAvailableSubCommands() {
		info.Usage += i18n.T(constant.CLIMsgCommandSuffix)
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() || sub.Name() == constant.CLIHelpCommand {
				info.Commands = append(info.Commands, subcommandHelp{Name: sub.Name(), Description: sub.Short})
			}
		}
	} else {
		info.Usage += i18n.T(constant.CLIMsgFlagsSuffix)
	}
	out := cmd.OutOrStdout()
	if jsonMode(cmd) {
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden {
				info.Flags = append(info.Flags, flagHelp{
					Name: f.Name, Shorthand: f.Shorthand, Type: f.Value.Type(), Default: f.DefValue, Description: f.Usage,
				})
			}
		})
		return ui.JSONEncoder(out).Encode(info)
	}
	var doc strings.Builder
	fmt.Fprintf(&doc, constant.CLIHelpTitle, info.Command, info.Description)
	fmt.Fprintf(&doc, constant.CLIHelpSection, i18n.T(constant.CLIMsgUsageLabel), info.Usage)
	fmt.Fprintf(&doc, constant.CLIHelpSection, i18n.T(constant.CLIMsgExamplesLabel), strings.Join(info.Examples, constant.NewlineLF))
	if len(info.Commands) > constant.CLINoArguments {
		fmt.Fprintf(&doc, constant.CLIHelpHeading, i18n.T(constant.CLIMsgCommandsLabel))
		for _, sub := range info.Commands {
			fmt.Fprintf(&doc, constant.CLIHelpItem, sub.Name, sub.Description)
		}
	}
	fmt.Fprintf(&doc, constant.CLIHelpSection, i18n.T(constant.CLIMsgFlagsLabel), strings.TrimRight(cmd.Flags().FlagUsages(), constant.CLIHelpWhitespace))
	_, err := fmt.Fprint(out, doc.String())
	return err
}

type shellScript struct {
	Shell  string `json:"shell"`
	Script string `json:"script"`
}

// 补全脚本默认直接供 source 和管道执行。
func completionScript(cmd *cobra.Command, _ []string) error {
	out := cmd.OutOrStdout()
	var script strings.Builder
	if jsonMode(cmd) {
		out = &script
	}
	noDesc, err := cmd.Flags().GetBool(constant.CLINoDescriptionsFlag)
	if err != nil {
		return err
	}
	root := cmd.Root()
	switch cmd.Name() {
	case constant.CLIBashShell:
		err = root.GenBashCompletionV2(out, !noDesc)
	case constant.CLIZshShell:
		if noDesc {
			err = root.GenZshCompletionNoDesc(out)
		} else {
			err = root.GenZshCompletion(out)
		}
	case constant.CLIFishShell:
		err = root.GenFishCompletion(out, !noDesc)
	case constant.CLIPowerShell:
		if noDesc {
			err = root.GenPowerShellCompletion(out)
		} else {
			err = root.GenPowerShellCompletionWithDesc(out)
		}
	}
	if err != nil || !jsonMode(cmd) {
		return err
	}
	return ui.JSONEncoder(cmd.OutOrStdout()).Encode(shellScript{Shell: cmd.Name(), Script: script.String()})
}
