package main

import (
	"os"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/client/agent"
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/ui"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newAgentCommand() *cobra.Command {
	cmd := &cobra.Command{Use: agentCommand, Short: i18n.Text(agentShortEN, agentShortZH), Example: agentExample}
	status := &cobra.Command{
		Use: statusCommand, Short: i18n.Text(agentStatusEN, agentStatusZH), Example: agentExample,
		Args: cobra.NoArgs, RunE: showAgentStatus,
	}
	status.Flags().Bool(jsonFlag, false, i18n.Text(jsonUsageEN, jsonUsageZH))
	cmd.AddCommand(
		&cobra.Command{Use: startCommand, Short: i18n.Text(agentStartEN, agentStartZH), Args: cobra.NoArgs, RunE: startAgent},
		&cobra.Command{Use: restartCommand, Short: i18n.Text(agentRestartEN, agentRestartZH), Args: cobra.NoArgs, RunE: startAgent},
		status,
		&cobra.Command{Use: stopCommand, Short: i18n.Text(agentStopEN, agentStopZH), Args: cobra.NoArgs, RunE: stopAgent},
		newAgentLogsCommand(),
	)
	return cmd
}

func startAgent(cmd *cobra.Command, _ []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return ierr.New(ierr.ErrInternal, i18n.Text(agentDirectoryEN, agentDirectoryZH))
	}
	out := cmd.OutOrStdout()
	view := agent.NewRenderer(out)
	start := agent.StartWithNotice
	if cmd.Name() == restartCommand {
		start = agent.RestartWithNotice
	}
	status, err := start(
		cmd.Context(),
		cwd,
		version,
		func(origin string) { ui.PrintLines(out, view.Notice(origin)) },
		func(message string) { ui.PrintLines(cmd.ErrOrStderr(), message) },
	)
	if err != nil {
		return err
	}
	ui.PrintLines(out, view.Start(status))
	return nil
}

// 仅公开诊断所需的状态，不序列化守护进程保存的身份、授权标识和工作目录。
type agentReport struct {
	State          string           `json:"state"`
	Connected      bool             `json:"connected"`
	Active         int              `json:"active"`
	RestartPending bool             `json:"restartPending"`
	LastHeartbeat  time.Time        `json:"lastHeartbeat,omitzero"`
	LastSync       time.Time        `json:"lastSync,omitzero"`
	SyncFailed     bool             `json:"syncFailed"`
	LogFailed      bool             `json:"logFailed"`
	Codex          agent.ToolStatus `json:"codex"`
	Pi             agent.ToolStatus `json:"pi"`
}

func showAgentStatus(cmd *cobra.Command, _ []string) error {
	status, err := agent.ReadStatus(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if json, flagErr := cmd.Flags().GetBool(jsonFlag); flagErr == nil && json {
		state := agentRunning
		switch {
		case status.BootID == emptyOption:
			state = agentStopped
		case status.PID == pendingPID:
			state = agentRegistering
		}
		return sonic.ConfigDefault.NewEncoder(out).Encode(agentReport{
			State: state, Connected: status.Connected, Active: status.Active,
			RestartPending: status.RestartPending, LastHeartbeat: status.LastHeartbeat,
			LastSync: status.LastSync, SyncFailed: status.SyncFailed, LogFailed: status.LogFailed,
			Codex: status.Codex, Pi: status.Pi,
		})
	}
	ui.PrintLines(out, agent.NewRenderer(out).Status(status))
	return nil
}

func stopAgent(cmd *cobra.Command, _ []string) error {
	stopped, err := agent.StopWithResult(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	ui.PrintLines(out, agent.NewRenderer(out).Stop(stopped))
	return nil
}
