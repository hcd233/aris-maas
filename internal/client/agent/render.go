package agent

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// Renderer 的零值适合管道：不着色，也不折断路径或日志行。
type Renderer struct {
	Markdown bool
	Width    int
	Color    bool
}

func NewRenderer(out io.Writer) Renderer {
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return Renderer{}
	}
	width, _, err := term.GetSize(int(file.Fd()))
	if err != nil {
		width = noWidth
	}
	return Renderer{Width: width, Color: true}
}

func (r Renderer) tone(value string, style func(string) string) string {
	if !r.Color {
		return value
	}
	return style(value)
}

func (r Renderer) lines(lines ...string) string {
	if r.Markdown && len(lines) > emptyList {
		lines[firstIndex] = markdownHeading + lines[firstIndex]
	}
	if r.Width > noWidth {
		for i, line := range lines {
			if lipgloss.Width(line) > r.Width {
				lines[i] = ansi.Wrap(line, r.Width, emptyField)
			}
		}
	}
	return strings.Join(lines, lineBreak)
}

// 状态来自本机文件；路径、主机名和版本只清理展示副本。
func plain(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return dropControl
		}
		return r
	}, ansi.Strip(value))
}

// Notice 在后台启动前显示已经过校验的连接地址和本机授权范围。
func (r Renderer) Notice(origin string) string {
	return r.lines(
		r.tone(panelName, ui.Prompt)+separator+i18n.T(msgStarting),
		emptyField,
		r.tone(i18n.T(msgConfigStage), ui.Prompt),
		r.columns(noNumericColumns, [][]string{
			{i18n.T(msgNoticeTarget), plain(origin)},
			{i18n.T(msgMode), i18n.T(msgBackground)},
			{i18n.T(msgStopAction), stopHint},
		}),
		emptyField,
		r.tone(i18n.T(msgAccess), ui.Prompt),
		r.columns(noNumericColumns, [][]string{
			{i18n.T(msgAccount), i18n.T(msgNoticeAccess)},
			{i18n.T(msgOperations), i18n.T(msgNoticeActions)},
			{i18n.T(msgOnline), i18n.T(msgNoticeContent)},
			{i18n.T(msgRetention), i18n.T(msgNoticeReplay)},
			{i18n.T(msgPermissions), r.tone(i18n.T(msgNoticePermissions), ui.Warning)},
		}),
		emptyField,
		r.tone(i18n.T(msgConnectStage), ui.Prompt),
		emptyField,
	)
}

// StartFailure 只展示 CLI 已脱敏的错误摘要。
func (r Renderer) StartFailure(message string) string {
	// 系统服务和后台子进程复用 start，退出错误可能发生在注册成功之后。
	if os.Getenv(foregroundEnv) == foregroundEnabled || os.Getenv(daemonEnv) == childEnabled {
		return message
	}
	return r.lines(
		r.tone(panelName, ui.Prompt)+separator+r.tone(i18n.T(msgStartFailed), ui.Warning),
		gap+plain(message),
		emptyField,
		r.action(i18n.T(msgStatusAction), statusHint),
		r.logsHint(true),
	)
}

func (r Renderer) Start(s Status) string {
	if s.StartPending {
		return r.lines(i18n.T(msgServicePending))
	}
	if s.RestartPending {
		return r.lines(i18n.T(msgRestartPending), r.action(i18n.T(msgStatusAction), statusHint))
	}
	if s.BootID == emptyField || s.PID == pendingPID {
		return r.Status(s)
	}
	if s.Restarted {
		return r.lines(r.tone(i18n.T(msgRestarted), ui.Success), r.Status(s))
	}
	if s.Host == emptyField {
		return r.lines(i18n.T(msgExisting), r.Status(s))
	}
	if !s.Connected {
		return r.Status(s)
	}
	tools := []string{}
	if s.Codex.Status != enum.AgentStatusMissing {
		tools = append(tools, codexName)
	}
	if s.Pi.Status != enum.AgentStatusMissing {
		tools = append(tools, piName)
	}
	summary := i18n.T(msgNoTools)
	if len(tools) != emptyList {
		names := strings.Join(tools, i18n.T(msgListSeparator))
		summary = fmt.Sprintf(i18n.T(msgSyncingTools), names)
	}
	connected := r.tone(i18n.T(msgConnected), ui.Success)
	lines := []string{
		r.tone(panelName, ui.Prompt) + separator + connected,
		r.columns(noNumericColumns, [][]string{
			{i18n.T(msgDevice), plain(s.Name)},
			{pidLabel, fmt.Sprintf(pidFormat, s.PID, plain(s.Version))},
			{i18n.T(msgTools), summary},
		}),
	}
	if s.LogFailed {
		lines = append(lines, r.tone(i18n.T(msgLogNotice), ui.Warning))
	}
	return r.lines(append(lines, emptyField, r.action(i18n.T(msgStatusAction), statusHint))...)
}

func (r Renderer) Stop(stopped bool) string {
	result := i18n.T(msgNotRunning)
	if stopped {
		result = panelName + separator + r.tone(i18n.T(msgStopped), ui.Success)
	}
	return r.lines(result, r.action(i18n.T(msgStartAction), startHint))
}

func (r Renderer) Status(s Status) string {
	title := r.tone(panelName, ui.Prompt)
	switch {
	case s.BootID == emptyField:
		return r.lines(
			title+separator+i18n.T(msgStopped),
			r.action(i18n.T(msgStartAction), startHint),
			r.logsHint(false),
		)
	case s.PID == pendingPID:
		return r.lines(title+separator+i18n.T(msgRegistering), r.logsHint(false))
	}
	link := r.tone(i18n.T(msgReconnecting), ui.Warning)
	if s.Connected {
		link = r.tone(i18n.T(msgConnected), ui.Success)
	}
	header := title + separator + i18n.T(msgRunning)
	if r.narrow() {
		header += lineBreak + link
	} else {
		header += separator + link
	}
	lines := []string{
		header, emptyField,
		r.tone(i18n.T(msgConnection), ui.Prompt), r.connection(s),
		emptyField, r.tone(i18n.T(msgTools), ui.Prompt), r.tools(s),
	}
	if s.RestartPending {
		lines = append(lines, emptyField, r.tone(i18n.T(msgRestartPending), ui.Hint))
	}
	warnings := statusWarnings(s)
	if len(warnings) > emptyList {
		lines = append(lines, emptyField)
		for _, warning := range warnings {
			lines = append(lines, r.tone(warning, ui.Warning))
		}
	}
	issue := !s.Connected || len(warnings) > emptyList || toolWarning(s.Codex) || toolWarning(s.Pi)
	return r.lines(append(lines, emptyField, r.logsHint(issue))...)
}

func (r Renderer) narrow() bool { return r.Width > noWidth && r.Width < wideStatus }

func (r Renderer) logsHint(issue bool) string {
	cmd := logsHint
	if issue && (r.Width == noWidth || r.Width >= lipgloss.Width(warningsHint)) {
		cmd = warningsHint
	}
	return r.action(i18n.T(msgViewLogs), cmd)
}

func (r Renderer) action(label, cmd string) string {
	if r.Markdown {
		return markdownItem + label + gap + ui.Code(cmd)
	}
	join := gap
	if r.Width > noWidth && lipgloss.Width(label+gap+cmd) > r.Width {
		join = lineBreak
	}
	return r.tone(label, ui.Hint) + join + cmd
}

func reportTime(value time.Time) string {
	if value.IsZero() {
		return i18n.T(msgNotReported)
	}
	return value.Local().Format(time.TimeOnly)
}

func (r Renderer) connection(s Status) string {
	pid := fmt.Sprintf(pidFormat, s.PID, plain(s.Version))
	active, heartbeat := i18n.T(msgActive), i18n.T(msgHeartbeat)
	synced, cwd := i18n.T(msgSync), i18n.T(msgDirectory)
	if r.narrow() {
		return r.columns(noNumericColumns, [][]string{
			{pidLabel, pid}, {heartbeat, reportTime(s.LastHeartbeat)}, {active, strconv.Itoa(s.Active)},
			{synced, reportTime(s.LastSync)}, {cwd, plain(s.CWD)},
		})
	}
	return r.columns(noNumericColumns, [][]string{
		{pidLabel, pid, active, strconv.Itoa(s.Active)},
		{heartbeat, reportTime(s.LastHeartbeat), synced, reportTime(s.LastSync)},
		{cwd, plain(s.CWD)},
	})
}

func (r Renderer) toolState(tool ToolStatus) string {
	switch tool.Status {
	case enum.AgentStatusReady:
		return r.tone(i18n.T(msgReady), ui.Success)
	case enum.AgentStatusMissing:
		return r.tone(i18n.T(msgMissing), ui.Warning)
	case enum.AgentStatusDegraded:
		return r.tone(i18n.T(msgDegraded), ui.Warning)
	default:
		return i18n.T(msgSyncing)
	}
}

func (r Renderer) tools(s Status) string {
	status := i18n.T(msgState)
	dirs := i18n.T(msgWorkspaces)
	sessions := i18n.T(msgSessions)
	skipped := i18n.T(msgSkipped)
	if r.narrow() {
		block := func(name string, tool ToolStatus) string {
			return r.tone(name, ui.Prompt) + lineBreak + r.columns(noNumericColumns, [][]string{
				{status, r.toolState(tool)}, {dirs, strconv.Itoa(tool.Workspaces)},
				{sessions, strconv.Itoa(tool.Sessions)}, {skipped, strconv.Itoa(tool.Skipped)},
			})
		}
		return r.lines(block(codexName, s.Codex), emptyField, block(piName, s.Pi))
	}
	row := func(name string, tool ToolStatus) []string {
		return []string{
			name, r.toolState(tool),
			strconv.Itoa(tool.Workspaces), strconv.Itoa(tool.Sessions), strconv.Itoa(tool.Skipped),
		}
	}
	return r.columns(firstToolCount, [][]string{
		{i18n.T(msgName), status, dirs, sessions, skipped},
		row(codexName, s.Codex), row(piName, s.Pi),
	})
}

// 文本左对齐，计数右对齐；启动目录这样的行末自由文本不撑开前面的列。
func (r Renderer) columns(numericFrom int, rows [][]string) string {
	if r.Markdown {
		return markdownColumns(numericFrom, rows)
	}
	widths := make([]int, len(rows[firstIndex]))
	for _, row := range rows {
		for col, value := range row {
			if col >= numericFrom || col < len(row)-lastColumnOffset {
				widths[col] = max(widths[col], lipgloss.Width(value))
			}
		}
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		for col, value := range row {
			padding := strings.Repeat(space, max(noWidth, widths[col]-lipgloss.Width(value)))
			if col >= numericFrom {
				row[col] = padding + value
			} else if col < len(row)-lastColumnOffset {
				row[col] = value + padding
			}
		}
		lines[i] = gap + strings.Join(row, gap)
		if len(row) == pairColumns && r.Width > len(gap+gap) && lipgloss.Width(lines[i]) > r.Width {
			// 长值单独成行，保持续行缩进，并优先在单词边界折行。
			indent := gap + gap
			value := ansi.Wrap(row[len(row)-lastColumnOffset], r.Width-len(indent), emptyField)
			lines[i] = gap + strings.TrimRight(row[firstIndex], space) + lineBreak + indent +
				strings.ReplaceAll(value, lineBreak, lineBreak+indent)
		}
	}
	return strings.Join(lines, lineBreak)
}

func markdownColumns(numericFrom int, rows [][]string) string {
	lines := []string{emptyField}
	if numericFrom == noNumericColumns {
		for _, row := range rows {
			for index := firstIndex; index < len(row); index += pairColumns {
				label, value := row[index], row[index+lastColumnOffset]
				lines = append(lines, markdownItem+markdownBold+label+markdownBold+gap+ui.Code(value))
			}
		}
	} else {
		for i, row := range rows {
			lines = append(lines, strings.Join(row, markdownCell))
			if i == firstIndex {
				lines = append(lines, strings.Repeat(markdownDivider+markdownCell, len(row)-lastColumnOffset)+markdownDivider)
			}
		}
	}
	return strings.Join(lines, lineBreak)
}

func toolWarning(tool ToolStatus) bool {
	return tool.Status == enum.AgentStatusMissing || tool.Status == enum.AgentStatusDegraded
}

func statusWarnings(s Status) []string {
	warnings := []string{}
	if s.Codex.Skipped > noSkipped {
		warnings = append(warnings, fmt.Sprintf(i18n.T(msgSkippedNotice), codexName, s.Codex.Skipped))
	}
	if s.Pi.Skipped > noSkipped {
		warnings = append(warnings, fmt.Sprintf(i18n.T(msgSkippedNotice), piName, s.Pi.Skipped))
	}
	if s.SyncFailed {
		warnings = append(warnings, i18n.T(msgSyncNotice))
	}
	if s.LogFailed {
		warnings = append(warnings, i18n.T(msgLogNotice))
	}
	if s.LastIssue != emptyField {
		warnings = append(warnings, fmt.Sprintf(i18n.T(msgTaskNotice), reasonText(s.LastIssue)))
	}
	return warnings
}

func reasonText(reason string) string {
	switch reason {
	case enum.AgentLogReasonAuth:
		return i18n.T(msgReasonAuth)
	case enum.AgentLogReasonNetwork:
		return i18n.T(msgReasonNetwork)
	case enum.AgentLogReasonRejected:
		return i18n.T(msgReasonRejected)
	case enum.AgentLogReasonLocal:
		return i18n.T(msgReasonLocal)
	case enum.AgentReasonQueueTimeout:
		return i18n.T(msgReasonQueue)
	case enum.AgentReasonInterrupted:
		return i18n.T(msgReasonInterrupted)
	case enum.AgentReasonTargetChanged:
		return i18n.T(msgReasonTarget)
	case enum.AgentReasonBusy:
		return i18n.T(msgReasonBusy)
	case enum.AgentReasonUnsupported:
		return i18n.T(msgReasonUnsupported)
	case enum.AgentReasonApprovalRequired:
		return i18n.T(msgReasonApproval)
	case enum.AgentReasonNativeError:
		return i18n.T(msgReasonNative)
	case enum.AgentReasonOutputLimit:
		return i18n.T(msgReasonLimit)
	case enum.AgentReasonHistoryChanged:
		return i18n.T(msgReasonHistory)
	default:
		return i18n.T(msgUnknownReason)
	}
}
