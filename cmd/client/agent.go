package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hcd233/aris-mass/internal/client/agent"
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/ui"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/spf13/cobra"
)

func newAgentCommand() *cobra.Command {
	cmd := &cobra.Command{Use: agentCommand, Short: i18n.T(msgAgentShort), Example: agentExample}
	status := &cobra.Command{
		Use: statusCommand, Short: i18n.T(msgAgentStatus), Example: agentExample,
		Args: cobra.NoArgs, RunE: showAgentStatus,
	}
	cmd.AddCommand(
		&cobra.Command{Use: startCommand, Short: i18n.T(msgAgentStart), Args: cobra.NoArgs, RunE: startAgent},
		&cobra.Command{Use: restartCommand, Short: i18n.T(msgAgentRestart), Args: cobra.NoArgs, RunE: startAgent},
		status,
		&cobra.Command{Use: stopCommand, Short: i18n.T(msgAgentStop), Args: cobra.NoArgs, RunE: stopAgent},
		newAgentLogsCommand(),
	)
	return cmd
}

func startAgent(cmd *cobra.Command, _ []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return ierr.New(ierr.ErrInternal, i18n.T(msgAgentDirectory))
	}
	out := cmd.OutOrStdout()
	view := agentRenderer(cmd, out)
	notice := out
	if jsonMode(cmd) {
		notice = cmd.ErrOrStderr()
	}
	start := agent.StartWithNotice
	if cmd.Name() == restartCommand {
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
	if jsonMode(cmd) {
		return ui.JSONEncoder(out).Encode(newAgentReport(status))
	}
	_, err = fmt.Fprintln(out, view.Start(status))
	return err
}

// 仅公开诊断所需的状态，不序列化守护进程保存的身份、授权标识和工作目录。
type agentReport struct {
	StartPending   bool             `json:"startPending,omitzero"`
	Restarted      bool             `json:"restarted,omitzero"`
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
	if jsonMode(cmd) {
		return ui.JSONEncoder(out).Encode(newAgentReport(status))
	}
	_, err = fmt.Fprintln(out, agentRenderer(cmd, out).Status(status))
	return err
}

func agentRenderer(cmd *cobra.Command, out io.Writer) agent.Renderer {
	if interactiveMode(cmd) {
		return agent.NewRenderer(out)
	}
	return agent.Renderer{Markdown: true}
}

func newAgentReport(status agent.Status) agentReport {
	state := agentRunning
	switch {
	case status.StartPending:
		state = agentRegistering
	case status.BootID == emptyOption:
		state = agentStopped
	case status.PID == pendingPID:
		state = agentRegistering
	}
	return agentReport{StartPending: status.StartPending, Restarted: status.Restarted,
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
	out := cmd.OutOrStdout()
	if jsonMode(cmd) {
		return ui.JSONEncoder(out).Encode(stopReport{Stopped: stopped})
	}
	_, err = fmt.Fprintln(out, agentRenderer(cmd, out).Stop(stopped))
	return err
}
