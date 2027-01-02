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
	"github.com/hcd233/aris-maas/internal/common/constant"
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
		width = constant.AgentNoWidth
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
	if r.Markdown && len(lines) > constant.ClientEmptyList {
		lines[constant.ClientFirstIndex] = constant.AgentMarkdownHeading + lines[constant.ClientFirstIndex]
	}
	if r.Width > constant.AgentNoWidth {
		for i, line := range lines {
			if lipgloss.Width(line) > r.Width {
				lines[i] = ansi.Wrap(line, r.Width, constant.EmptyString)
			}
		}
	}
	return strings.Join(lines, constant.NewlineLF)
}

// 状态来自本机文件；路径、主机名和版本只清理展示副本。
func plain(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return constant.AgentDropControl
		}
		return r
	}, ansi.Strip(value))
}

// Notice 在后台启动前显示已经过校验的连接地址和本机授权范围。
func (r Renderer) Notice(origin string) string {
	return r.lines(
		r.tone(constant.AgentPanelName, ui.Prompt)+constant.AgentSeparator+i18n.T(constant.AgentMsgStarting),
		constant.EmptyString,
		r.tone(i18n.T(constant.AgentMsgConfigStage), ui.Prompt),
		r.columns(constant.AgentNoNumericColumns, [][]string{
			{i18n.T(constant.AgentMsgNoticeTarget), plain(origin)},
			{i18n.T(constant.AgentMsgMode), i18n.T(constant.AgentMsgBackground)},
			{i18n.T(constant.AgentMsgStopAction), constant.AgentStopHint},
		}),
		constant.EmptyString,
		r.tone(i18n.T(constant.AgentMsgAccess), ui.Prompt),
		r.columns(constant.AgentNoNumericColumns, [][]string{
			{i18n.T(constant.AgentMsgAccount), i18n.T(constant.AgentMsgNoticeAccess)},
			{i18n.T(constant.AgentMsgOperations), i18n.T(constant.AgentMsgNoticeActions)},
			{i18n.T(constant.AgentMsgOnline), i18n.T(constant.AgentMsgNoticeContent)},
			{i18n.T(constant.AgentMsgRetention), i18n.T(constant.AgentMsgNoticeReplay)},
			{i18n.T(constant.AgentMsgPermissions), r.tone(i18n.T(constant.AgentMsgNoticePermissions), ui.Warning)},
		}),
		constant.EmptyString,
		r.tone(i18n.T(constant.AgentMsgConnectStage), ui.Prompt),
		constant.EmptyString,
	)
}

// StartFailure 只展示 CLI 已脱敏的错误摘要。
func (r Renderer) StartFailure(message string) string {
	// 系统服务和后台子进程复用 start，退出错误可能发生在注册成功之后。
	if os.Getenv(constant.AgentForegroundEnv) == constant.AgentForegroundEnabled || os.Getenv(constant.AgentDaemonEnv) == constant.AgentChildEnabled {
		return message
	}
	return r.lines(
		r.tone(constant.AgentPanelName, ui.Prompt)+constant.AgentSeparator+r.tone(i18n.T(constant.AgentMsgStartFailed), ui.Warning),
		constant.ClientGap+plain(message),
		constant.EmptyString,
		r.action(i18n.T(constant.AgentMsgStatusAction), constant.AgentStatusHint),
		r.logsHint(true),
	)
}

func (r Renderer) Start(s Status) string {
	if s.StartPending {
		return r.lines(i18n.T(constant.AgentMsgServicePending))
	}
	if s.RestartPending {
		return r.lines(i18n.T(constant.AgentMsgRestartPending), r.action(i18n.T(constant.AgentMsgStatusAction), constant.AgentStatusHint))
	}
	if s.BootID == constant.EmptyString || s.PID == constant.CLIPendingPID {
		return r.Status(s)
	}
	if s.Restarted {
		return r.lines(r.tone(i18n.T(constant.AgentMsgRestarted), ui.Success), r.Status(s))
	}
	if s.Host == constant.EmptyString {
		return r.lines(i18n.T(constant.AgentMsgExisting), r.Status(s))
	}
	if !s.Connected {
		return r.Status(s)
	}
	tools := []string{}
	if s.Codex.Status != enum.AgentStatusMissing {
		tools = append(tools, constant.AgentCodexName)
	}
	if s.Pi.Status != enum.AgentStatusMissing {
		tools = append(tools, constant.AgentPiName)
	}
	if s.DSH.Status != enum.AgentStatusMissing {
		tools = append(tools, constant.AgentDSHName)
	}
	summary := i18n.T(constant.AgentMsgNoTools)
	if len(tools) != constant.ClientEmptyList {
		names := strings.Join(tools, i18n.T(constant.AgentMsgListSeparator))
		summary = fmt.Sprintf(i18n.T(constant.AgentMsgSyncingTools), names)
	}
	connected := r.tone(i18n.T(constant.AgentMsgConnected), ui.Success)
	lines := []string{
		r.tone(constant.AgentPanelName, ui.Prompt) + constant.AgentSeparator + connected,
		r.columns(constant.AgentNoNumericColumns, [][]string{
			{i18n.T(constant.AgentMsgDevice), plain(s.Name)},
			{constant.AgentPIDLabel, fmt.Sprintf(constant.AgentPIDFormat, s.PID, plain(s.Version))},
			{i18n.T(constant.AgentMsgTools), summary},
		}),
	}
	if s.LogFailed {
		lines = append(lines, r.tone(i18n.T(constant.AgentMsgLogNotice), ui.Warning))
	}
	return r.lines(append(lines, constant.EmptyString, r.action(i18n.T(constant.AgentMsgStatusAction), constant.AgentStatusHint))...)
}

func (r Renderer) Stop(stopped bool) string {
	result := i18n.T(constant.AgentMsgNotRunning)
	if stopped {
		result = constant.AgentPanelName + constant.AgentSeparator + r.tone(i18n.T(constant.AgentMsgStopped), ui.Success)
	}
	return r.lines(result, r.action(i18n.T(constant.AgentMsgStartAction), constant.AgentStartHint))
}

func (r Renderer) Status(s Status) string {
	title := r.tone(constant.AgentPanelName, ui.Prompt)
	switch {
	case s.BootID == constant.EmptyString:
		return r.lines(
			title+constant.AgentSeparator+i18n.T(constant.AgentMsgStopped),
			r.action(i18n.T(constant.AgentMsgStartAction), constant.AgentStartHint),
			r.logsHint(false),
		)
	case s.PID == constant.CLIPendingPID:
		return r.lines(title+constant.AgentSeparator+i18n.T(constant.AgentMsgRegistering), r.logsHint(false))
	}
	link := r.tone(i18n.T(constant.AgentMsgReconnecting), ui.Warning)
	if s.Connected {
		link = r.tone(i18n.T(constant.AgentMsgConnected), ui.Success)
	}
	header := title + constant.AgentSeparator + i18n.T(constant.AgentMsgRunning)
	if r.narrow() {
		header += constant.NewlineLF + link
	} else {
		header += constant.AgentSeparator + link
	}
	lines := []string{
		header, constant.EmptyString,
		r.tone(i18n.T(constant.AgentMsgConnection), ui.Prompt), r.connection(s),
		constant.EmptyString, r.tone(i18n.T(constant.AgentMsgTools), ui.Prompt), r.tools(s),
	}
	if s.RestartPending {
		lines = append(lines, constant.EmptyString, r.tone(i18n.T(constant.AgentMsgRestartPending), ui.Hint))
	}
	warnings := statusWarnings(s)
	if len(warnings) > constant.ClientEmptyList {
		lines = append(lines, constant.EmptyString)
		for _, warning := range warnings {
			lines = append(lines, r.tone(warning, ui.Warning))
		}
	}
	issue := !s.Connected || len(warnings) > constant.ClientEmptyList || toolWarning(s.Codex) || toolWarning(s.Pi) || toolWarning(s.DSH)
	return r.lines(append(lines, constant.EmptyString, r.logsHint(issue))...)
}

func (r Renderer) narrow() bool {
	return r.Width > constant.AgentNoWidth && r.Width < constant.AgentWideStatus
}

func (r Renderer) logsHint(issue bool) string {
	cmd := constant.AgentLogsHint
	if issue && (r.Width == constant.AgentNoWidth || r.Width >= lipgloss.Width(constant.AgentWarningsHint)) {
		cmd = constant.AgentWarningsHint
	}
	return r.action(i18n.T(constant.AgentMsgViewLogs), cmd)
}

func (r Renderer) action(label, cmd string) string {
	if r.Markdown {
		return constant.ClientMarkdownItem + label + constant.ClientGap + ui.Code(cmd)
	}
	join := constant.ClientGap
	if r.Width > constant.AgentNoWidth && lipgloss.Width(label+constant.ClientGap+cmd) > r.Width {
		join = constant.NewlineLF
	}
	return r.tone(label, ui.Hint) + join + cmd
}

func reportTime(value time.Time) string {
	if value.IsZero() {
		return i18n.T(constant.AgentMsgNotReported)
	}
	return value.Local().Format(time.TimeOnly)
}

func (r Renderer) connection(s Status) string {
	pid := fmt.Sprintf(constant.AgentPIDFormat, s.PID, plain(s.Version))
	active, heartbeat := i18n.T(constant.AgentMsgActive), i18n.T(constant.AgentMsgHeartbeat)
	synced, cwd := i18n.T(constant.AgentMsgSync), i18n.T(constant.AgentMsgDirectory)
	if r.narrow() {
		return r.columns(constant.AgentNoNumericColumns, [][]string{
			{constant.AgentPIDLabel, pid}, {heartbeat, reportTime(s.LastHeartbeat)}, {active, strconv.Itoa(s.Active)},
			{synced, reportTime(s.LastSync)}, {cwd, plain(s.CWD)},
		})
	}
	return r.columns(constant.AgentNoNumericColumns, [][]string{
		{constant.AgentPIDLabel, pid, active, strconv.Itoa(s.Active)},
		{heartbeat, reportTime(s.LastHeartbeat), synced, reportTime(s.LastSync)},
		{cwd, plain(s.CWD)},
	})
}

func (r Renderer) toolState(tool ToolStatus) string {
	switch tool.Status {
	case enum.AgentStatusReady:
		return r.tone(i18n.T(constant.AgentMsgReady), ui.Success)
	case enum.AgentStatusMissing:
		return r.tone(i18n.T(constant.AgentMsgMissing), ui.Warning)
	case enum.AgentStatusDegraded:
		return r.tone(i18n.T(constant.AgentMsgDegraded), ui.Warning)
	default:
		return i18n.T(constant.AgentMsgSyncing)
	}
}

func (r Renderer) tools(s Status) string {
	status := i18n.T(constant.AgentMsgState)
	dirs := i18n.T(constant.AgentMsgWorkspaces)
	sessions := i18n.T(constant.AgentMsgSessions)
	skipped := i18n.T(constant.AgentMsgSkipped)
	if r.narrow() {
		block := func(name string, tool ToolStatus) string {
			return r.tone(name, ui.Prompt) + constant.NewlineLF + r.columns(constant.AgentNoNumericColumns, [][]string{
				{status, r.toolState(tool)}, {dirs, strconv.Itoa(tool.Workspaces)},
				{sessions, strconv.Itoa(tool.Sessions)}, {skipped, strconv.Itoa(tool.Skipped)},
			})
		}
		return r.lines(block(constant.AgentCodexName, s.Codex), constant.EmptyString,
			block(constant.AgentPiName, s.Pi), constant.EmptyString, block(constant.AgentDSHName, s.DSH))
	}
	row := func(name string, tool ToolStatus) []string {
		return []string{
			name, r.toolState(tool),
			strconv.Itoa(tool.Workspaces), strconv.Itoa(tool.Sessions), strconv.Itoa(tool.Skipped),
		}
	}
	return r.columns(constant.AgentFirstToolCount, [][]string{
		{i18n.T(constant.AgentMsgName), status, dirs, sessions, skipped},
		row(constant.AgentCodexName, s.Codex), row(constant.AgentPiName, s.Pi), row(constant.AgentDSHName, s.DSH),
	})
}

// 文本左对齐，计数右对齐；启动目录这样的行末自由文本不撑开前面的列。
func (r Renderer) columns(numericFrom int, rows [][]string) string {
	if r.Markdown {
		return markdownColumns(numericFrom, rows)
	}
	widths := make([]int, len(rows[constant.ClientFirstIndex]))
	for _, row := range rows {
		for col, value := range row {
			if col >= numericFrom || col < len(row)-constant.AgentLastColumnOffset {
				widths[col] = max(widths[col], lipgloss.Width(value))
			}
		}
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		for col, value := range row {
			padding := strings.Repeat(constant.ClientSpace, max(constant.AgentNoWidth, widths[col]-lipgloss.Width(value)))
			if col >= numericFrom {
				row[col] = padding + value
			} else if col < len(row)-constant.AgentLastColumnOffset {
				row[col] = value + padding
			}
		}
		lines[i] = constant.ClientGap + strings.Join(row, constant.ClientGap)
		if len(row) == constant.AgentPairColumns && r.Width > len(constant.ClientGap+constant.ClientGap) && lipgloss.Width(lines[i]) > r.Width {
			// 长值单独成行，保持续行缩进，并优先在单词边界折行。
			indent := constant.ClientGap + constant.ClientGap
			value := ansi.Wrap(row[len(row)-constant.AgentLastColumnOffset], r.Width-len(indent), constant.EmptyString)
			lines[i] = constant.ClientGap + strings.TrimRight(row[constant.ClientFirstIndex], constant.ClientSpace) + constant.NewlineLF + indent +
				strings.ReplaceAll(value, constant.NewlineLF, constant.NewlineLF+indent)
		}
	}
	return strings.Join(lines, constant.NewlineLF)
}

func markdownColumns(numericFrom int, rows [][]string) string {
	lines := []string{constant.EmptyString}
	if numericFrom == constant.AgentNoNumericColumns {
		for _, row := range rows {
			for index := constant.ClientFirstIndex; index < len(row); index += constant.AgentPairColumns {
				label, value := row[index], row[index+constant.AgentLastColumnOffset]
				lines = append(lines, constant.ClientMarkdownItem+constant.AgentMarkdownBold+label+constant.AgentMarkdownBold+constant.ClientGap+ui.Code(value))
			}
		}
	} else {
		for i, row := range rows {
			lines = append(lines, strings.Join(row, constant.AgentMarkdownCell))
			if i == constant.ClientFirstIndex {
				lines = append(lines, strings.Repeat(constant.AgentMarkdownDivider+constant.AgentMarkdownCell, len(row)-constant.AgentLastColumnOffset)+constant.AgentMarkdownDivider)
			}
		}
	}
	return strings.Join(lines, constant.NewlineLF)
}

func toolWarning(tool ToolStatus) bool {
	return tool.Status == enum.AgentStatusMissing || tool.Status == enum.AgentStatusDegraded
}

func statusWarnings(s Status) []string {
	warnings := []string{}
	if s.Codex.Skipped > constant.AgentNoSkipped {
		warnings = append(warnings, fmt.Sprintf(i18n.T(constant.AgentMsgSkippedNotice), constant.AgentCodexName, s.Codex.Skipped))
	}
	if s.Pi.Skipped > constant.AgentNoSkipped {
		warnings = append(warnings, fmt.Sprintf(i18n.T(constant.AgentMsgSkippedNotice), constant.AgentPiName, s.Pi.Skipped))
	}
	if s.DSH.Skipped > constant.AgentNoSkipped {
		warnings = append(warnings, fmt.Sprintf(i18n.T(constant.AgentMsgSkippedNotice), constant.AgentDSHName, s.DSH.Skipped))
	}
	if s.DSH.Status == enum.AgentStatusDegraded {
		warnings = append(warnings, i18n.T(constant.AgentMsgDSHUnavailable))
	}
	if s.SyncFailed {
		warnings = append(warnings, i18n.T(constant.AgentMsgSyncNotice))
	}
	if s.LogFailed {
		warnings = append(warnings, i18n.T(constant.AgentMsgLogNotice))
	}
	if s.LastIssue != constant.EmptyString {
		warnings = append(warnings, fmt.Sprintf(i18n.T(constant.AgentMsgTaskNotice), reasonText(s.LastIssue)))
	}
	return warnings
}

func reasonText(reason string) string {
	switch reason {
	case enum.AgentLogReasonAuth:
		return i18n.T(constant.AgentMsgReasonAuth)
	case enum.AgentLogReasonNetwork:
		return i18n.T(constant.AgentMsgReasonNetwork)
	case enum.AgentLogReasonRejected:
		return i18n.T(constant.AgentMsgReasonRejected)
	case enum.AgentLogReasonLocal:
		return i18n.T(constant.AgentMsgReasonLocal)
	case enum.AgentReasonQueueTimeout:
		return i18n.T(constant.AgentMsgReasonQueue)
	case enum.AgentReasonInterrupted:
		return i18n.T(constant.AgentMsgReasonInterrupted)
	case enum.AgentReasonTargetChanged:
		return i18n.T(constant.AgentMsgReasonTarget)
	case enum.AgentReasonBusy:
		return i18n.T(constant.AgentMsgReasonBusy)
	case enum.AgentReasonUnsupported:
		return i18n.T(constant.AgentMsgReasonUnsupported)
	case enum.AgentReasonApprovalRequired:
		return i18n.T(constant.AgentMsgReasonApproval)
	case enum.AgentReasonNativeError:
		return i18n.T(constant.AgentMsgReasonNative)
	case enum.AgentReasonOutputLimit:
		return i18n.T(constant.AgentMsgReasonLimit)
	case enum.AgentReasonHistoryChanged:
		return i18n.T(constant.AgentMsgReasonHistory)
	default:
		return i18n.T(constant.AgentMsgUnknownReason)
	}
}
