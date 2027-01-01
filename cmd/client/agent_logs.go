package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent"
	"github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newAgentLogsCommand() *cobra.Command {
	var opts agent.LogOptions
	var tail string
	cmd := &cobra.Command{
		Use:     constant.CLILogsCommand,
		Example: constant.CLILogsExample,
		Short:   i18n.T(constant.CLIMsgAgentLogs),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			json := jsonMode(cmd)
			opts.Tail = constant.CLIDefaultLogTail
			if cmd.Flags().Changed(constant.CLITailFlag) {
				// pflag 的 IntVarP 使用基数 0，会把前导零当成八进制。
				count, err := strconv.Atoi(tail)
				if err != nil {
					return invalidLogOptions(json)
				}
				opts.Tail = count
			}
			if cmd.Flags().Changed(constant.CLILevelFlag) && opts.Level == constant.CLIUnsetLogOption {
				return invalidLogOptions(json)
			}
			return showAgentLogs(cmd, opts, json)
		},
	}
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		if jsonMode(cmd) {
			return invalidLogOptions(true)
		}
		return cmd.Parent().FlagErrorFunc()(cmd, err)
	})
	flags := cmd.Flags()
	flags.StringVarP(&tail, constant.CLITailFlag, constant.CLITailShort, constant.CLIUnsetLogOption, i18n.T(constant.CLIMsgTailUsage))
	flags.StringVar(&opts.Level, constant.CLILevelFlag, constant.CLIUnsetLogOption, i18n.T(constant.CLIMsgLevelUsage))
	flags.BoolVarP(&opts.Follow, constant.CLIFollowFlag, constant.CLIFollowShort, false, i18n.T(constant.CLIMsgFollowUsage))
	cmd.Long = cmd.Short + constant.NewlineLF + constant.NewlineLF + i18n.T(constant.CLIMsgLogJSONUsage)
	return cmd
}

// JSONL 的诊断固定为英文，仅写 stderr，不混入事件流。
func logDiagnostic(json bool, key string) string {
	if json {
		return i18n.English(key)
	}
	return i18n.T(key)
}

func invalidLogOptions(json bool) error {
	return ierr.New(ierr.ErrValidation, logDiagnostic(json, constant.CLIMsgLogOptions))
}

func showAgentLogs(cmd *cobra.Command, opts agent.LogOptions, json bool) error {
	if !opts.Follow {
		return printAgentLogs(cmd.Context(), cmd, opts, json)
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
	defer stop()
	// 继承的管道可能永远阻塞在 Write。整个跟随过程共用一个串行读写协程，
	// Ctrl+C 直接结束查看进程，不修改共享文件描述符，也不排队缓存日志。
	done := make(chan error, constant.CLILogResultSize)
	go func() { done <- printAgentLogs(ctx, cmd, opts, json) }()
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		return err
	}
}

func printAgentLogs(ctx context.Context, cmd *cobra.Command, opts agent.LogOptions, json bool) error {
	paths, err := config.DefaultPaths()
	if err != nil {
		return ierr.New(ierr.ErrInternal, logDiagnostic(json, constant.CLIMsgLogAccess))
	}
	out := cmd.OutOrStdout()
	view := agentRenderer(cmd, out)
	entries := []agent.LogEntry{}
	var printed, warned bool
	emit := func(entry agent.LogEntry) error {
		var line string
		if json && !opts.Follow {
			entries = append(entries, entry)
			return nil
		}
		if json {
			encoded, err := sonic.MarshalString(entry)
			if err != nil {
				return err
			}
			line = encoded
		} else {
			line = view.Log(entry)
		}
		printed = true
		_, err := fmt.Fprintln(out, line)
		return err
	}
	invalid := func() {
		if !warned {
			ui.PrintLines(cmd.ErrOrStderr(), logDiagnostic(json, constant.CLIMsgLogInvalid))
			warned = true
		}
	}
	err = agent.ReadLogs(ctx, paths.Root, opts, emit, invalid)
	switch {
	case opts.Follow && errors.Is(err, context.Canceled):
		return nil
	case errors.Is(err, agent.ErrLogOptions):
		return invalidLogOptions(json)
	case errors.Is(err, agent.ErrLogAccess):
		return ierr.New(ierr.ErrInternal, logDiagnostic(json, constant.CLIMsgLogAccess))
	case err == nil && json && !opts.Follow:
		err = ui.JSONEncoder(out).Encode(entries)
	case err == nil && !printed && !opts.Follow:
		_, err = fmt.Fprintln(out, constant.CLILogItem+i18n.T(constant.CLIMsgLogEmpty))
	}
	if err != nil {
		return ierr.New(ierr.ErrInternal, logDiagnostic(json, constant.CLIMsgLogOutput))
	}
	return nil
}
