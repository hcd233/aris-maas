package main

import (
	"io"
	"os"
	"time"

	"github.com/hcd233/aris-maas/internal/client/agent"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newAgentCommand() *cobra.Command {
	cmd := &cobra.Command{Use: constant.CLIAgentCommand, Short: i18n.T(constant.CLIMsgAgentShort), Example: constant.CLIAgentExample}
	status := &cobra.Command{
		Use: constant.CLIStatusCommand, Short: i18n.T(constant.CLIMsgAgentStatus), Example: constant.CLIAgentExample,
		Args: cobra.NoArgs, RunE: showAgentStatus,
	}
	cmd.AddCommand(
		&cobra.Command{Use: constant.CLIStartCommand, Short: i18n.T(constant.CLIMsgAgentStart), Args: cobra.NoArgs, RunE: startAgent},
		&cobra.Command{Use: constant.CLIRestartCommand, Short: i18n.T(constant.CLIMsgAgentRestart), Args: cobra.NoArgs, RunE: startAgent},
		status,
		&cobra.Command{Use: constant.CLIStopCommand, Short: i18n.T(constant.CLIMsgAgentStop), Args: cobra.NoArgs, RunE: stopAgent},
		newAgentLogsCommand(),
	)
	return cmd
}

func startAgent(cmd *cobra.Command, _ []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return ierr.New(ierr.ErrInternal, i18n.T(constant.CLIMsgAgentDirectory))
	}
	out := cmd.OutOrStdout()
	view := agentRenderer(cmd, out)
	notice := out
	if jsonMode(cmd) {
		notice = cmd.ErrOrStderr()
	}
	start := agent.StartWithNotice
	if cmd.Name() == constant.CLIRestartCommand {
		start = agent.RestartWithNotice
	}
	status, err := start(
		cmd.Context(),
		cwd,
		version,
		func(origin string) { ui.PrintLines(notice, view.Notice(origin)) },
		func(message string) { ui.PrintLines(cmd.ErrOrStderr(), message) },
	)
	if err != nil {
		return err
	}
	return writeView(cmd, newAgentReport(status), func() string { return view.Start(status) })
}

// 仅公开诊断所需的状态，不序列化守护进程保存的身份、授权标识和工作目录。
type agentReport struct {
	StartPending   bool              `json:"startPending,omitzero"`
	Restarted      bool              `json:"restarted,omitzero"`
	State          string            `json:"state"`
	Connected      bool              `json:"connected"`
	Active         int               `json:"active"`
	RestartPending bool              `json:"restartPending"`
	LastHeartbeat  time.Time         `json:"lastHeartbeat,omitzero"`
	LastSync       time.Time         `json:"lastSync,omitzero"`
	SyncFailed     bool              `json:"syncFailed"`
	LogFailed      bool              `json:"logFailed"`
	Codex          agent.ToolStatus  `json:"codex"`
	Pi             agent.ToolStatus  `json:"pi"`
	DSH            *agent.ToolStatus `json:"dsh,omitempty"`
}

func showAgentStatus(cmd *cobra.Command, _ []string) error {
	status, err := agent.ReadStatus(cmd.Context())
	if err != nil {
		return err
	}
	return writeView(cmd, newAgentReport(status), func() string {
		return agentRenderer(cmd, cmd.OutOrStdout()).Status(status)
	})
}

func agentRenderer(cmd *cobra.Command, out io.Writer) agent.Renderer {
	if interactiveMode(cmd) {
		return agent.NewRenderer(out)
	}
	return agent.Renderer{Markdown: true}
}

func newAgentReport(status agent.Status) agentReport {
	state := constant.CLIAgentRunning
	switch {
	case status.StartPending:
		state = constant.CLIAgentRegistering
	case status.BootID == constant.CLIEmptyOption:
		state = constant.CLIAgentStopped
	case status.PID == constant.CLIPendingPID:
		state = constant.CLIAgentRegistering
	}
	var desktop *agent.ToolStatus
	if status.DSHEnabled {
		desktop = &status.DSH
	}
	return agentReport{DSH: desktop, StartPending: status.StartPending, Restarted: status.Restarted,
		State: state, Connected: status.Connected, Active: status.Active,
		RestartPending: status.RestartPending, LastHeartbeat: status.LastHeartbeat,
		LastSync: status.LastSync, SyncFailed: status.SyncFailed, LogFailed: status.LogFailed,
		Codex: status.Codex, Pi: status.Pi,
	}
}

type stopReport struct {
	Stopped bool `json:"stopped"`
}

func stopAgent(cmd *cobra.Command, _ []string) error {
	stopped, err := agent.StopWithResult(cmd.Context())
	if err != nil {
		return err
	}
	return writeView(cmd, stopReport{Stopped: stopped}, func() string {
		return agentRenderer(cmd, cmd.OutOrStdout()).Stop(stopped)
	})
}
