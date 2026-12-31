package status

import (
	"cmp"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
)

// Render 将检查结果渲染为三节面板
func Render(w io.Writer, r *Report) error {
	return renderStatus(w, r, false)
}

func renderStatus(w io.Writer, r *Report, markdown bool) error {
	indent, section := rowIndent, ui.SectionTitle
	okRow, warnRow, failRow := ui.CheckRowOK, ui.CheckRowWarn, ui.CheckRowFail
	lines := []string{i18n.T(msgTitle), blankLine}
	if markdown {
		lines = []string{markdownTitle + i18n.T(msgTitle)}
		indent = markdownItem
		section = func(text string) string { return markdownSection + text + lineBreak }
		okRow, warnRow, failRow = markdownRow, markdownRow, markdownRow
	}

	lines = append(lines, section(i18n.T(msgServer)))
	switch {
	case !r.ConfigFound:
		lines = append(lines, indent+warnRow(
			i18n.T(msgNotInitialized),
			i18n.T(msgInitHint),
		))
	case r.ServerOK:
		lines = append(lines, indent+okRow(ui.ServerOrigin(r.Host), ui.Reachable(r.ServerLatency)))
	default:
		lines = append(lines, indent+failRow(ui.ServerOrigin(r.Host), cmp.Or(r.serverDetail, r.ServerErr)))
	}

	lines = append(lines, section(i18n.T(msgAuth)))
	switch {
	case !r.ConfigFound:
		lines = append(lines, indent+warnRow(i18n.T(msgNotConfigured), noDetail))
	case r.AuthOK:
		lines = append(lines, indent+okRow(i18n.T(msgKeyValid), r.AuthMaskedKey))
	default:
		lines = append(lines, indent+failRow(i18n.T(msgKeyInvalid), cmp.Or(r.authDetail, r.AuthErr)))
	}

	lines = append(lines, section(i18n.T(msgProviders)))
	separator := i18n.T(msgListSeparator)
	label := i18n.T(msgProviderLabel)
	if len(r.ProvidersFound) > emptyProviderList {
		detail := strings.Join(r.ProvidersFound, separator)
		if len(r.ProvidersMissing) > emptyProviderList {
			detail += i18n.T(msgMissing) + strings.Join(r.ProvidersMissing, separator)
			lines = append(lines, indent+warnRow(label, detail))
		} else {
			lines = append(lines, indent+okRow(label, detail))
		}
	} else {
		lines = append(lines, indent+warnRow(label, i18n.T(msgNoneFound)))
	}

	_, err := fmt.Fprintln(w, strings.Join(lines, lineBreak))
	return err
}

func markdownRow(label, detail string) string {
	if detail == noDetail {
		return label
	}
	return label + detailSeparator + detail
}

// RenderJSON 将检查结果渲染为机器可读 JSON（--json）
func RenderJSON(w io.Writer, r *Report) error {
	return ui.JSONEncoder(w).Encode(newJSONReport(r))
}

type jsonReport struct {
	ConfigFound      bool     `json:"configFound"`
	Host             string   `json:"host,omitempty"`
	ServerOK         bool     `json:"serverOk"`
	ServerLatencyMs  int64    `json:"serverLatencyMs,omitempty"`
	ServerErr        string   `json:"serverErr,omitempty"`
	AuthOK           bool     `json:"authOk"`
	AuthMaskedKey    string   `json:"authMaskedKey,omitempty"`
	AuthErr          string   `json:"authErr,omitempty"`
	ProvidersFound   []string `json:"providersFound,omitempty"`
	ProvidersMissing []string `json:"providersMissing,omitempty"`
}

// 正常地址原样保留，包括配置的服务路径；只为 JSON 投影去掉凭据、查询和片段。
func jsonHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == absentHost {
		return absentHost
	}
	if parsed.User == nil && !strings.ContainsAny(raw, hostSuffixes) {
		return raw
	}
	safe := url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: parsed.Path, RawPath: parsed.RawPath}
	return safe.String()
}

func newJSONReport(r *Report) *jsonReport {
	return &jsonReport{
		ConfigFound:      r.ConfigFound,
		Host:             jsonHost(r.Host),
		ServerOK:         r.ServerOK,
		ServerLatencyMs:  r.ServerLatency.Milliseconds(),
		ServerErr:        r.ServerErr,
		AuthOK:           r.AuthOK,
		AuthMaskedKey:    r.AuthMaskedKey,
		AuthErr:          r.AuthErr,
		ProvidersFound:   r.ProvidersFound,
		ProvidersMissing: r.ProvidersMissing,
	}
}
