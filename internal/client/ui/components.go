package ui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

// StepHeader 渲染向导步骤标题，如 "[1/4] Connect to server"
func StepHeader(step, total int, title string) string {
	index := lipgloss.NewStyle().Foreground(colorMuted).Render(fmt.Sprintf(constant.ClientUIStepFormat, step, total))
	name := lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render(title)
	return index + constant.ClientUIRowGap + name
}

// SectionTitle 渲染面板节标题，如 "◆ Server"
func SectionTitle(name string) string {
	return lipgloss.NewStyle().Foreground(colorPrimary).Render(constant.ClientUIIconSection + constant.ClientUIRowGap + name)
}

// checkRow 渲染一行检查结果：状态图标 + 标签 + 可选 muted 详情
func checkRow(icon string, color lipgloss.TerminalColor, label, detail string) string {
	row := lipgloss.NewStyle().Foreground(color).Render(icon) + constant.ClientUIRowGap + label
	if detail != constant.EmptyString {
		row += lipgloss.NewStyle().Foreground(colorMuted).Render(constant.ClientUIRowDetailPrefix + detail)
	}
	return row
}

// CheckRowOK 渲染成功检查行
func CheckRowOK(label, detail string) string {
	return checkRow(constant.ClientUIIconOK, colorSuccess, label, detail)
}

// CheckRowFail 渲染失败检查行
func CheckRowFail(label, detail string) string {
	return checkRow(constant.ClientUIIconFail, colorError, label, detail)
}

// CheckRowWarn 渲染警告检查行
func CheckRowWarn(label, detail string) string {
	return checkRow(constant.ClientUIIconWarn, colorWarning, label, detail)
}

// SummaryPanel 渲染带圆角边框的总结面板
func SummaryPanel(lines ...string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorSuccess).
		Padding(constant.ClientUIPanelVerticalPadding, constant.ClientUIPanelHorizontalPadding).
		Render(strings.Join(lines, constant.NewlineLF))
}

// Reachable 统一向导和状态面板中的延迟展示。
func Reachable(latency time.Duration) string {
	return fmt.Sprintf(i18n.T(constant.UIMsgReachable), latency.Round(time.Millisecond))
}

// ServerOrigin 仅供终端显示，避免把 URL 中的凭据、路径或查询参数写进诊断。
func ServerOrigin(host string) string {
	parsed, err := url.Parse(host)
	if err != nil || parsed.Host == constant.ClientUINoHost {
		return i18n.T(constant.UIMsgServer)
	}
	origin := url.URL{Scheme: parsed.Scheme, Host: parsed.Host}
	return origin.String()
}
