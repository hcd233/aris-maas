// Package main aris 客户端入口。
package main

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func main() {
	// 根 context 只在入口创建：cobra 之前 Context() 为 nil，下游不得自行 context.Background()
	if cmd, err := execute(context.Background(), os.Args[constant.CLIFirstArgument:]); err != nil {
		writeDiagnostic(cmd, err)
		os.Exit(constant.CLIFailureExitCode)
	}
}

type diagnostic struct {
	Error string `json:"error"`
}

func writeDiagnostic(cmd *cobra.Command, err error) {
	json := jsonMode(cmd)
	if errors.Is(err, ierr.ErrValidation) {
		json = jsonRequested(cmd, os.Args[constant.CLIFirstArgument:])
	}
	out := cmd.ErrOrStderr()
	if memoryCommand(cmd) {
		ui.PrintLines(out, memory.Message(err, json, cmd.Example))
		return
	}
	message := commandMessage(cmd, err, json)
	if json {
		if encodeErr := ui.JSONEncoder(out).Encode(diagnostic{Error: message}); encodeErr == nil {
			return
		}
	}
	ui.PrintLines(out, message)
}

func commandMessage(cmd *cobra.Command, err error, json bool) string {
	if cmd.Name() == constant.CLIStartCommand && cmd.HasParent() && cmd.Parent().Name() == constant.CLIAgentCommand && !json {
		return agentRenderer(cmd, cmd.ErrOrStderr()).StartFailure(ui.ErrorMessage(err))
	}
	if json && cmd.Name() == constant.CLIStatusCommand && !errors.Is(err, ierr.ErrValidation) {
		return statusJSONDiagnostic(err)
	}
	// 更新源及其重定向被拒绝时，安全的本地校验说明在 sourceError 内层。
	if cmd.Name() == constant.ArisClientCommandUpdate && errors.Is(err, ierr.ErrValidation) {
		if validation, ok := errors.AsType[*ierr.InternalError](errors.Unwrap(err)); ok && errors.Is(validation, ierr.ErrValidation) {
			return ui.ErrorMessage(validation)
		}
	}
	return ui.ErrorMessage(err)
}

// pflag 在第一个无效选项处停止。仅在用法错误时补读 JSON 开关，跳过选项值和 -- 后的参数。
func jsonRequested(cmd *cobra.Command, args []string) bool {
	var requested bool
	for len(args) > constant.CLINoArguments {
		arg := args[constant.CLICommandIndex]
		args = args[constant.CLIFirstArgument:]
		if arg == constant.CLIFlagPrefix {
			break
		}
		name, ok := strings.CutPrefix(arg, constant.CLIFlagPrefix)
		if !ok {
			if len(args) > constant.CLINoArguments && takesShortValue(cmd, arg) {
				args = args[constant.CLIFirstArgument:]
			}
			continue
		}
		name, value, explicit := strings.Cut(name, constant.CLIFlagEquals)
		if name == constant.CLIJSONFlag {
			requested = true
			if explicit {
				enabled, err := strconv.ParseBool(value)
				requested = err == nil && enabled
			}
		} else if f := cmd.Flags().Lookup(name); !explicit && f != nil && f.NoOptDefVal == constant.CLIEmptyOption && len(args) > constant.CLINoArguments {
			args = args[constant.CLIFirstArgument:]
		}
	}
	return requested
}

// -fn 取下一个参数，-fn20 的值已在当前参数内。
func takesShortValue(cmd *cobra.Command, arg string) bool {
	short, ok := strings.CutPrefix(arg, constant.CLIShortFlagPrefix)
	if !ok {
		return false
	}
	for i := range len(short) {
		flag := cmd.Flags().ShorthandLookup(short[i : i+constant.CLIOneArgument])
		if flag == nil {
			return false
		}
		if flag.NoOptDefVal == constant.CLIEmptyOption {
			return i+constant.CLIOneArgument == len(short)
		}
	}
	return false
}

// 保留 status --json 的机器诊断，写失败只放行标准输出的系统错误，不透传任意 cause。
func statusJSONDiagnostic(err error) string {
	switch e := err.(type) {
	case *ierr.InternalError:
		if e.Unwrap() == nil {
			return e.Error()
		}
	case *os.PathError:
		_, system := e.Err.(syscall.Errno)
		if system && e.Op == constant.CLIStdoutWriteOp && e.Path == os.Stdout.Name() {
			return e.Error()
		}
	}
	return i18n.English(constant.UIMsgStatusFailure)
}
