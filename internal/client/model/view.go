package model

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// 仅处理展示文本；写入配置的模型 ID 不做截断或改写。
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return constant.ClientDropRune
		}
		return r
	}, s)
}

func protocolName(p string) string {
	switch p {
	case constant.ClientModelAPIOpenAI:
		return constant.ClientModelLabelChat
	case constant.ClientModelApiResponses:
		return constant.ClientModelLabelResponses
	case constant.ClientModelApiMessages:
		return constant.ClientModelLabelMessages
	default:
		return i18n.T(constant.ModelMsgLabelKeepEach)
	}
}

func endpoint(p string) string {
	switch p {
	case constant.ClientModelAPIOpenAI:
		return constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIChatCompletions
	case constant.ClientModelApiResponses:
		return constant.OpenAIProxyPrefix + constant.UpstreamPathOpenAIResponses
	case constant.ClientModelApiMessages:
		return constant.AnthropicProxyPrefix + constant.UpstreamPathAnthropicMessages
	default:
		return constant.EmptyString
	}
}

func compactTokens(n int) string {
	switch {
	case n <= constant.ClientModelMissingLimit:
		return constant.ClientModelUnknownSize
	case n%constant.ClientModelOneMContext == constant.ClientModelExactMultiple:
		return strconv.Itoa(n/constant.ClientModelOneMContext) + constant.ClientModelMillionSuffix
	case n%constant.ClientModelTokenThousands == constant.ClientModelExactMultiple:
		return strconv.Itoa(n/constant.ClientModelTokenThousands) + constant.ClientModelThousandSuffix
	default:
		return strconv.Itoa(n)
	}
}

func (w *Wizard) window() int {
	return max(constant.ClientModelMinDimension, min(constant.ClientModelMaxListRows, w.height-constant.ClientModelFrameRows))
}

func (w *Wizard) list(count, focus int, row func(int) string) []string {
	lines := []string{}
	size := w.window()
	start := max(constant.ClientFirstIndex, min(focus-size/constant.ClientModelCenterDivisor, count-size))
	for i := start; i < min(count, start+size); i++ {
		text := row(i)
		if i == focus {
			text = ui.Prompt(constant.ClientModelCursorPrefix + text)
		} else {
			text = constant.ClientRowIndent + text
		}
		lines = append(lines, text)
	}
	return lines
}

func (w *Wizard) stepLine() string {
	harness := i18n.T(constant.ModelMsgStepHarness)
	protocol := i18n.T(constant.ModelMsgStepProtocol)
	steps := []string{ui.Prompt(i18n.T(constant.ModelMsgStepModels)), ui.Hint(harness), ui.Hint(protocol)}
	if w.page >= enum.ClientModelHarnessStage {
		steps[enum.ClientModelModelsStepIndex] = ui.Success(fmt.Sprintf(i18n.T(constant.ModelMsgModelsDoneFormat), len(w.checked)))
		steps[enum.ClientModelHarnessStepIndex] = ui.Prompt(harness)
	}
	if w.page >= enum.ClientModelConnectionStage {
		steps[enum.ClientModelHarnessStepIndex] = ui.Success(constant.ClientModelSuccessPrefix + w.targets[w.target].Label())
		steps[enum.ClientModelProtocolStepIndex] = ui.Prompt(protocol)
	}
	switch w.page {
	case enum.ClientModelConnectionStage:
		steps[enum.ClientModelProtocolStepIndex] = ui.Prompt(i18n.T(constant.ModelMsgStepProvider))
	case enum.ClientModelReviewStage:
		steps[enum.ClientModelProtocolStepIndex] = ui.Warning(i18n.T(constant.ModelMsgStepReview))
	}
	joined := strings.Join(steps, ui.Hint(constant.ClientModelStepSeparator))
	if lipgloss.Width(joined) > w.width {
		return steps[min(w.page-enum.ClientModelModelsStage, enum.ClientModelProtocolStepIndex)]
	}
	return joined
}

func (w *Wizard) View() string {
	if w.page == enum.ClientModelFinishedStage {
		return constant.EmptyString
	}
	title := ui.Prompt(constant.ClientModelBrandTitle) + i18n.T(constant.ModelMsgExportTitle)
	lines := []string{title, w.stepLine(), constant.EmptyString}
	var body []string
	var detail, keys string
	switch w.page {
	case enum.ClientModelModelsStage:
		body, detail, keys = w.modelView()
	case enum.ClientModelHarnessStage:
		body, detail, keys = w.harnessView()
	case enum.ClientModelConnectionStage:
		body, detail, keys = w.connectionView()
	case enum.ClientModelProtocolStage:
		body, detail, keys = w.protocolView()
	case enum.ClientModelReviewStage:
		rows := w.reviewLines()
		start := max(constant.ClientFirstIndex, min(w.scroll, len(rows)-w.window()))
		end := min(len(rows), start+w.window())
		body = rows[start:end]
		detail = ui.Warning(i18n.T(constant.ModelMsgReviewPrompt))
		keys = i18n.T(constant.ModelMsgReviewKeys)
		if len(rows) > w.window() {
			keys += fmt.Sprintf(constant.ClientModelScrollFormat, end, len(rows))
		}
	}
	if w.notice != constant.EmptyString {
		detail = ui.Warning(constant.ClientModelWarningPrefix + w.notice)
	}
	lines = w.frame(lines, body, detail, keys)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w.width, constant.ClientModelEllipsis)
	}
	return strings.Join(lines, constant.NewlineLF)
}

// 先省去装饰与标题，避免在短终端里裁掉正在操作的行。
func (w *Wizard) frame(header, body []string, detail, keys string) []string {
	if w.height <= constant.ClientModelFrameRows {
		if w.page == enum.ClientModelModelsStage && len(body) > constant.ClientModelCompactHeaderRows {
			body = append(body[:constant.ClientModelCompactPromptRows], body[constant.ClientModelCompactHeaderRows:]...)
		}
		if w.page == enum.ClientModelProtocolStage && len(body) > constant.ClientModelCompactHeaderRows {
			body = body[:constant.ClientModelCompactHeaderRows]
		}
		if len(body)+constant.ClientModelCompactFooterRows > w.height {
			body = body[len(body)-constant.ClientModelIndexStep:]
		}
		body = append(body, detail, ui.Hint(keys))
		return body[:min(w.height, len(body))]
	}
	footer := []string{detail, ui.Hint(strings.Repeat(constant.ClientModelRuleGlyph, min(w.width, constant.ClientModelDefaultWidth))), ui.Hint(keys)}
	free := max(constant.ClientModelNoPadding, w.height-len(body)-len(footer))
	if free < len(header) {
		header = header[:free]
	}
	header = append(header, body...)
	return append(header, footer...)
}

func (w *Wizard) modelView() (content []string, hint, shortcuts string) {
	query := w.filter
	if w.searching {
		query += constant.ClientModelCaret
	} else if query == constant.EmptyString {
		query = i18n.T(constant.ModelMsgFilterPlaceholder)
	}
	count := fmt.Sprintf(i18n.T(constant.ModelMsgSelectedFormat), len(w.checked))
	countWidth := lipgloss.Width(count)
	query = ansi.Truncate(query, max(constant.ClientModelMinDimension, w.width-countWidth-constant.ClientModelFilterReserve), constant.ClientModelEllipsis)
	gap := max(constant.ClientModelMinGap, w.width-countWidth-lipgloss.Width(query)-lipgloss.Width(constant.ClientModelFilterPrefix))
	lines := []string{ui.Prompt(constant.ClientModelFilterPrefix) + query + strings.Repeat(constant.ClientSpace, gap) + ui.Success(count)}
	help := i18n.T(constant.ModelMsgModelsHelp)
	if w.width < constant.ClientModelFullHelpWidth {
		help = i18n.T(constant.ModelMsgCompactHelp)
	}
	if w.searching {
		help = i18n.T(constant.ModelMsgFilterHelp)
	}
	if len(w.visible) == constant.ClientEmptyLength {
		return append(lines, i18n.T(constant.ModelMsgEmptyMatches)), ui.Hint(i18n.T(constant.ModelMsgEmptyHelp)), help
	}
	columns := min(constant.ClientModelOutputColumn, max(constant.ClientEmptyLength, (w.width-constant.ClientModelMinModelWidth)/constant.ClientModelColumnWidth))
	nameWidth := max(constant.ClientModelMinDimension, w.width-len(constant.ClientModelColumnIndent)-columns*constant.ClientModelColumnWidth)
	padColumn := func(text string) string {
		return strings.Repeat(constant.ClientSpace, max(constant.ClientModelNoPadding, constant.ClientModelColumnWidth-lipgloss.Width(text))) + text
	}
	format := func(alias, ctx, out string) string {
		name := ansi.Truncate(plain(alias), nameWidth, constant.ClientModelEllipsis)
		name += strings.Repeat(constant.ClientSpace, max(constant.ClientModelNoPadding, nameWidth-lipgloss.Width(name)))
		if columns >= constant.ClientModelContextColumn {
			name += padColumn(ctx)
		}
		if columns >= constant.ClientModelOutputColumn {
			name += padColumn(out)
		}
		return name
	}
	header := format(
		i18n.T(constant.ModelMsgColumnModel),
		i18n.T(constant.ModelMsgColumnContext),
		i18n.T(constant.ModelMsgColumnOutput),
	)
	lines = append(lines, ui.Hint(constant.ClientModelColumnIndent+header))
	rows := w.list(len(w.visible), w.focus, func(i int) string {
		m := w.models[w.visible[i]]
		check := constant.ClientModelUncheckedBox
		if w.checked[m.Alias] {
			check = ui.Success(constant.ClientModelCheckedBox)
		}
		return check + format(m.Alias, compactTokens(m.ContextLength), compactTokens(m.MaxOutputTokens))
	})
	m := w.models[w.visible[w.focus]]
	detail := constant.ClientModelDetailPrefix + m.UpstreamModel
	if len(m.Capabilities) > constant.ClientEmptyLength {
		detail += constant.ClientModelDetailSeparator + strings.Join(m.Capabilities, constant.CommaSpaceSeparator)
	}
	if columns < constant.ClientModelOutputColumn {
		detail += i18n.T(constant.ModelMsgOutputHint) + compactTokens(m.MaxOutputTokens)
	}
	return append(lines, rows...), ui.Hint(plain(detail)), help
}

func (w *Wizard) harnessView() (content []string, hint, shortcuts string) {
	list := w.list(len(w.targets), w.target, func(i int) string {
		target := w.targets[i]
		options := Connection{key: target.Key()}.protocols()
		if len(options) == constant.ClientModelSingleChoice {
			return target.Label() + ui.Hint(i18n.T(constant.ModelMsgFixedProtocol)+protocolName(options[constant.ClientFirstIndex]))
		}
		return target.Label()
	})
	options := Connection{key: w.targets[w.target].Key()}.protocols()
	action := i18n.T(constant.ModelMsgActionNext)
	if len(options) == constant.ClientModelSingleChoice {
		action = i18n.T(constant.ModelMsgActionExport)
	}
	content = append([]string{i18n.T(constant.ModelMsgHarnessPrompt)}, list...)
	return content, constant.EmptyString, i18n.T(constant.ModelMsgSelectKeys) + action
}

func (w *Wizard) path(path string) string {
	if rel, ok := strings.CutPrefix(path, w.home+string(filepath.Separator)); ok {
		return constant.ClientModelHomePrefix + plain(rel)
	}
	return plain(path)
}

func (w *Wizard) connectionView() (content []string, hint, shortcuts string) {
	choices := w.groups[w.group]
	rows := w.list(len(choices), w.choice, func(i int) string {
		c := choices[i]
		return plain(c.ID) + constant.ClientModelDetailSeparator + protocolName(c.Current)
	})
	prompt := i18n.T(constant.ModelMsgProviderPrompt) + w.path(choices[constant.ClientFirstIndex].Path)
	content = append([]string{prompt}, rows...)
	hint = ui.Warning(i18n.T(constant.ModelMsgChoiceHint))
	return content, hint, i18n.T(constant.ModelMsgProviderKeys)
}

func (w *Wizard) protocolView() (content []string, hint, shortcuts string) {
	first := w.plan.Connections[constant.ClientFirstIndex]
	chosen := w.options[w.protocol]
	multiple := w.options[constant.ClientFirstIndex] == constant.ClientModelUnsetProtocol
	rows := w.list(len(w.options), w.protocol, func(i int) string {
		p := w.options[i]
		text := protocolName(p)
		switch {
		case multiple && p == constant.ClientModelUnsetProtocol || !multiple && p == first.Current:
			text += i18n.T(constant.ModelMsgCurrentMark)
		case !multiple && first.Current == constant.ClientModelUnsetProtocol && i == constant.ClientFirstIndex:
			text += i18n.T(constant.ModelMsgDefaultMark)
		}
		return text
	})
	lines := append([]string{i18n.T(constant.ModelMsgProtocolPrompt)}, rows...)
	action := i18n.T(constant.ModelMsgActionExport)
	for _, c := range w.plan.Connections {
		id := plain(c.ID)
		if c.key == constant.ClientModelTargetQoder && c.Current == constant.ClientModelUnsetProtocol {
			id = i18n.T(constant.ModelMsgNewProviderLabel)
		}
		label := id + constant.ClientModelDetailSeparator + w.path(c.Path)
		if multiple {
			label = w.path(c.Path) + constant.ClientModelDetailSeparator + protocolName(c.Changes(w.plan.Models, constant.ClientModelUnsetProtocol).Protocol)
		}
		lines = append(lines, ui.Hint(label))
		if c.Changes(w.plan.Models, chosen).NeedsReview() {
			action = i18n.T(constant.ModelMsgActionReview)
		}
	}
	var detail string
	if chosen != constant.ClientModelUnsetProtocol {
		detail = ui.Prompt(constant.ClientModelPostPrefix + endpoint(chosen))
	}
	return lines, detail, i18n.T(constant.ModelMsgSelectKeys) + action
}

func (w *Wizard) reviewLines() []string {
	rows := []string{fmt.Sprintf(i18n.T(constant.ModelMsgSelectedFormat), len(w.plan.Models))}
	for _, c := range w.plan.Connections {
		change := c.Changes(w.plan.Models, w.plan.Protocol)
		if !change.NeedsReview() {
			continue
		}
		rows = append(rows, plain(c.ID)+constant.ClientModelDetailSeparator+w.path(c.Path))
		if change.switched {
			rows = append(
				rows,
				constant.ClientModelPreviousPrefix+protocolName(c.Current),
				constant.ClientModelNextPrefix+protocolName(change.Protocol),
				fmt.Sprintf(i18n.T(constant.ModelMsgAffectedFormat), len(change.Affected)),
			)
		}
		for _, id := range change.Affected {
			rows = append(rows, constant.ClientModelAffectedPrefix+plain(id))
		}
		if len(change.Removed) > constant.ClientEmptyLength {
			rows = append(rows, ui.Warning(fmt.Sprintf(i18n.T(constant.ModelMsgRemovedFormat), len(change.Removed))))
		}
		for _, id := range change.Removed {
			rows = append(rows, constant.ClientModelRemovedPrefix+plain(id))
		}
	}
	return rows
}
