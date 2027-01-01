package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/update"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newRootCommand() *cobra.Command {
	short := i18n.T(constant.CLIMsgRootShort)
	root := &cobra.Command{
		Use:           constant.ArisClientBinaryFileName,
		Short:         short,
		Example:       constant.CLIRootExample,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().Bool(constant.CLIJSONFlag, false, i18n.T(constant.CLIMsgJSONUsage))
	root.PersistentFlags().Bool(constant.CLIInteractiveFlag, false, i18n.T(constant.CLIMsgInteractiveUsage))
	root.Flags().BoolP(constant.ArisClientCommandVersion, constant.CLIVersionShortFlag, false, i18n.T(constant.CLIMsgVersionUsage))
	root.SetFlagErrorFunc(func(cmd *cobra.Command, _ error) error {
		return ierr.Newf(ierr.ErrValidation, i18n.T(constant.CLIMsgInvalidFlag), cmd.CommandPath())
	})
	root.AddCommand(newInitCommand())
	root.AddCommand(newStatusCommand(), newProjectCommand(), newMemoryCommand(), newPreferenceCommand())
	root.AddCommand(newAgentCommand())
	root.AddCommand(newModelCommand(), newSkillCommand())
	root.AddCommand(newVersionCommand())
	root.AddCommand(newUpdateCommand())

	// 提前建立 Cobra 自动命令和选项，让 help、-h 和裸命令走同一套展示与校验。
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	configureCommand(root)
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		if showVersion, err := cmd.Flags().GetBool(constant.ArisClientCommandVersion); err == nil && showVersion {
			return printVersion(cmd)
		}
		return cmd.Help()
	}
	return root
}

func configureCommand(cmd *cobra.Command) {
	cmd.DisableFlagsInUseLine = true
	if cmd.Example == constant.CLIEmptyOption {
		cmd.Example = cmd.CommandPath()
	}
	cmd.InitDefaultHelpFlag()
	cmd.Flags().Lookup(constant.CLIHelpCommand).Usage = fmt.Sprintf(i18n.T(constant.CLIMsgHelpUsage), cmd.Name())
	switch cmd.Name() {
	case constant.CLIHelpCommand:
		cmd.Example = constant.CLIHelpExample
		cmd.Short = i18n.T(constant.CLIMsgHelpShort)
		cmd.Long = cmd.Short
		cmd.Run = nil
		cmd.RunE = showHelp
	case constant.CLICompletionCommand:
		cmd.Example = constant.CLICompletionExample
		cmd.Short = i18n.T(constant.CLIMsgCompletionShort)
		cmd.Long = i18n.T(constant.CLIMsgCompletionGuide)
		for _, shell := range cmd.Commands() {
			shell.RunE = completionScript
			shell.Short = fmt.Sprintf(i18n.T(constant.CLIMsgShellCompletion), shell.Name())
			switch shell.Name() {
			case constant.CLIBashShell:
				shell.Long = i18n.T(constant.CLIMsgBashGuide)
			case constant.CLIZshShell:
				shell.Long = i18n.T(constant.CLIMsgZshGuide)
			case constant.CLIFishShell:
				shell.Long = i18n.T(constant.CLIMsgFishGuide)
			case constant.CLIPowerShell:
				shell.Long = i18n.T(constant.CLIMsgPowerShellGuide)
			}
			if flag := shell.Flags().Lookup(constant.CLINoDescriptionsFlag); flag != nil {
				flag.Usage = i18n.T(constant.CLIMsgNoDescriptions)
			}
		}
	}
	// Cobra 的默认校验会回显参数；分组命令还会把未知子命令当作成功的帮助请求。
	if !cmd.Runnable() {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if len(args) != constant.CLINoArguments {
				return unknownCommand(cmd)
			}
			return nil
		}
		cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	} else if validate := cmd.Args; validate != nil {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if err := validate(cmd, args); err != nil {
				return ierr.Newf(ierr.ErrValidation, i18n.T(constant.CLIMsgInvalidArgs), cmd.CommandPath())
			}
			return nil
		}
	}
	for _, child := range cmd.Commands() {
		configureCommand(child)
	}
}

func showHelp(cmd *cobra.Command, args []string) error {
	target, rest, err := cmd.Root().Find(args)
	if err != nil || len(rest) != constant.CLINoArguments {
		return unknownCommand(cmd.Root())
	}
	return target.Help()
}

func unknownCommand(cmd *cobra.Command) error {
	return ierr.Newf(ierr.ErrValidation, i18n.T(constant.CLIMsgUnknownCommand), cmd.CommandPath())
}

// Cobra 在校验 Args 前处理帮助和版本。先校验分组命令的剩余参数，
// 但动态补全由 Execute 注册，后续参数是待补全的输入而不是实际命令。
func validateCommandPath(root *cobra.Command, args []string) error {
	if len(args) == constant.CLINoArguments {
		return nil
	}
	switch args[constant.CLICommandIndex] {
	case cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return nil
	}
	cmd, rest, err := root.Find(args)
	if err != nil {
		return unknownCommand(root)
	}
	if !cmd.HasSubCommands() {
		return nil
	}
	if err := cmd.ParseFlags(rest); err != nil {
		return cmd.FlagErrorFunc()(cmd, err)
	}
	return cmd.ValidateArgs(cmd.Flags().Args())
}

// execute 解析完选项后才启动检查，避免在帮助、参数错误和机器输出中发起更新探测。
func execute(ctx context.Context, args []string) (*cobra.Command, error) {
	root := newRootCommand()
	if err := validateCommandPath(root, args); err != nil {
		return root, err
	}
	root.SetArgs(args)
	var helpErr error
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		helpErr = printHelp(cmd)
	})
	var finishCheck func()
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Name() == cobra.ShellCompRequestCmd {
			// Cobra 在 Execute 时才注册隐藏命令；两个补全入口共用同一个 Run。
			cmd.RunE = runCompletion
			return nil
		}
		if err := validateModes(cmd); err != nil {
			return err
		}
		if isUpdateCheckCommand(cmd) && update.ShouldCheck(version, term.IsTerminal(int(os.Stderr.Fd()))) {
			finishCheck = update.StartCheck(ctx, update.CheckOptions{Current: version, Out: os.Stderr})
		}
		return nil
	}
	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		err = helpErr
	}
	if finishCheck != nil {
		finishCheck()
	}
	return cmd, err
}

// Cobra 的 CompErrorln 绕过 SetErr，把完整命令行写到 os.Stderr 和调试文件。
// 仅在单次、同步的补全调用中隔离这两个出口，保留原 Run 的 stdout 协议。
func runCompletion(cmd *cobra.Command, args []string) error {
	sink, err := os.OpenFile(os.DevNull, os.O_WRONLY, constant.ClientExistingFileMode)
	if err != nil {
		return ierr.ErrInternal
	}
	stderr := os.Stderr
	os.Stderr = sink
	defer func() {
		os.Stderr = stderr
		_ = sink.Close() //nolint:errcheck // best-effort close
	}()
	if debug, ok := os.LookupEnv(constant.CLICompletionDebugEnv); ok {
		if err := os.Unsetenv(constant.CLICompletionDebugEnv); err != nil {
			return ierr.ErrInternal
		}
		defer func() { _ = os.Setenv(constant.CLICompletionDebugEnv, debug) }() //nolint:errcheck // process exits after completion
	}
	cmd.Run(cmd, args)
	return nil
}

func isUpdateCheckCommand(cmd *cobra.Command) bool {
	if !interactiveMode(cmd) || memoryCommand(cmd) || cmd.Hidden || cmd.HasSubCommands() {
		return false
	}
	if cmd.Name() == constant.CLIHelpCommand {
		return false
	}
	if parent := cmd.Parent(); parent != nil && (parent.Name() == constant.CLICompletionCommand || parent.Name() == constant.CLISkillGroup) {
		return false
	}
	_, path, _ := strings.Cut(cmd.CommandPath(), constant.CLICommandSeparator)
	return update.ShouldCheckCommand(strings.Fields(path))
}
