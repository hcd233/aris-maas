package model

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// Wizard 只产生获准提交的计划；取消、退回、移动光标都不会触碰配置。
type Wizard struct {
	home, host       string
	models           []api.ClientModel
	targets          []Target
	page             int
	width, height    int
	filter           string
	searching        bool
	visible          []int
	checked          map[string]bool
	focus, target    int
	groups           [][]Connection
	group, choice    int
	options          []string
	protocol, scroll int
	plan             ExportPlan
	notice           string
	approved         bool
}

func NewWizard(home, host string, models []api.ClientModel) *Wizard {
	w := &Wizard{
		home:    home,
		host:    host,
		models:  models,
		targets: Targets(),
		checked: map[string]bool{},
		width:   constant.ClientModelDefaultWidth,
		height:  constant.ClientModelDefaultHeight,
		page:    enum.ClientModelModelsStage,
	}
	w.filterModels()
	return w
}

func (w *Wizard) Init() tea.Cmd { return nil }

func (w *Wizard) Result() (ExportPlan, bool) {
	if !w.approved {
		return ExportPlan{}, false
	}
	return w.plan, true
}

func (w *Wizard) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if w.page == enum.ClientModelFinishedStage {
		return w, nil
	}
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		if msg.Width >= constant.ClientModelMinDimension && msg.Height >= constant.ClientModelMinDimension {
			w.width, w.height = msg.Width, msg.Height
		}
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			w.page = enum.ClientModelFinishedStage
			return w, tea.Quit
		}
		if msg.Alt || msg.Paste && !w.searching {
			return w, nil
		}
		w.notice = constant.EmptyString
		if w.searching {
			w.search(msg)
			return w, nil
		}
		switch msg.Type {
		case tea.KeyUp:
			w.move(constant.ClientModelMoveUp)
		case tea.KeyDown:
			w.move(constant.ClientModelMoveDown)
		case tea.KeyEsc:
			w.back()
		case tea.KeyEnter:
			w.next()
		case tea.KeySpace:
			if w.page == enum.ClientModelModelsStage {
				w.toggle()
			}
		case tea.KeyRunes:
			w.shortcut(string(msg.Runes))
		}
	}
	if w.page == enum.ClientModelFinishedStage {
		return w, tea.Quit
	}
	return w, nil
}

func (w *Wizard) shortcut(key string) {
	switch w.page {
	case enum.ClientModelModelsStage:
		// Bubble Tea 可能把斜线和后续快速输入合成同一个 KeyRunes 消息。
		if suffix, ok := strings.CutPrefix(key, constant.ClientModelKeyFilter); ok {
			w.searching = true
			if suffix != constant.EmptyString {
				w.filter += plain(suffix)
				w.filterModels()
			}
		} else if key == constant.ClientModelKeySpace {
			w.toggle()
		}
	case enum.ClientModelReviewStage:
		switch key {
		case constant.ClientModelKeyYes, constant.ClientModelKeyYesUpper:
			w.approve()
		case constant.ClientModelKeyNo, constant.ClientModelKeyNoUpper:
			w.back()
		}
	}
}

func (w *Wizard) toggle() {
	if len(w.visible) == constant.ClientEmptyLength {
		return
	}
	name := w.models[w.visible[w.focus]].Alias
	if w.checked[name] {
		delete(w.checked, name)
	} else {
		w.checked[name] = true
	}
}

func (w *Wizard) search(key tea.KeyMsg) {
	switch key.Type {
	case tea.KeyEnter, tea.KeyEsc:
		w.searching = false
		return
	case tea.KeyRunes:
		w.filter += plain(string(key.Runes))
	case tea.KeySpace:
		w.filter += constant.ClientModelKeySpace
	case tea.KeyBackspace:
		if s := []rune(w.filter); len(s) > constant.ClientEmptyLength {
			w.filter = string(s[:len(s)-constant.ClientModelBackspaceRunes])
		}
	case tea.KeyDown, tea.KeyUp:
		w.searching = false
		return
	default:
		return
	}
	w.filterModels()
}

func (w *Wizard) filterModels() {
	term := strings.ToLower(w.filter)
	w.focus = constant.ClientFirstIndex
	w.visible = w.visible[:constant.ClientEmptyLength]
	for i, m := range w.models {
		if strings.Contains(strings.ToLower(m.Alias), term) || strings.Contains(strings.ToLower(m.UpstreamModel), term) {
			w.visible = append(w.visible, i)
		}
	}
}

func shift(i, delta, count int) int {
	if count == constant.ClientEmptyLength {
		return constant.ClientFirstIndex
	}
	return (i + delta + count) % count
}

func (w *Wizard) move(delta int) {
	switch w.page {
	case enum.ClientModelModelsStage:
		w.focus = shift(w.focus, delta, len(w.visible))
	case enum.ClientModelHarnessStage:
		w.target = shift(w.target, delta, len(w.targets))
	case enum.ClientModelConnectionStage:
		w.choice = shift(w.choice, delta, len(w.groups[w.group]))
	case enum.ClientModelProtocolStage:
		w.protocol = shift(w.protocol, delta, len(w.options))
	case enum.ClientModelReviewStage:
		w.scroll = max(constant.ClientFirstIndex, min(w.scroll+delta, len(w.reviewLines())-w.window()))
	}
}

func (w *Wizard) back() {
	switch w.page {
	case enum.ClientModelModelsStage:
		if w.filter != constant.EmptyString {
			w.filter = constant.EmptyString
			w.filterModels()
			return
		}
		w.page = enum.ClientModelFinishedStage
	case enum.ClientModelHarnessStage:
		w.page = enum.ClientModelModelsStage
	case enum.ClientModelReviewStage:
		w.page = enum.ClientModelProtocolStage
	case enum.ClientModelConnectionStage, enum.ClientModelProtocolStage:
		for j := w.group - constant.ClientModelIndexStep; j >= constant.ClientFirstIndex; j-- {
			if w.needsChoice(j) {
				w.group = j
				w.restoreChoice()
				w.page = enum.ClientModelConnectionStage
				return
			}
		}
		w.page = enum.ClientModelHarnessStage
	}
}

func (w *Wizard) next() {
	switch w.page {
	case enum.ClientModelModelsStage:
		if len(w.checked) == constant.ClientEmptyLength {
			w.notice = i18n.T(constant.ModelMsgModelsRequired)
			return
		}
		w.plan = ExportPlan{Models: lo.Filter(w.models, func(m api.ClientModel, _ int) bool { return w.checked[m.Alias] })}
		w.page = enum.ClientModelHarnessStage
	case enum.ClientModelHarnessStage:
		w.inspect()
	case enum.ClientModelConnectionStage:
		w.plan.Connections[w.group] = w.groups[w.group][w.choice]
		w.group++
		w.advanceConnection()
	case enum.ClientModelProtocolStage:
		w.plan.Protocol = w.options[w.protocol]
		for _, c := range w.plan.Connections {
			if c.Changes(w.plan.Models, w.plan.Protocol).NeedsReview() {
				w.page = enum.ClientModelReviewStage
				w.scroll = constant.ClientFirstIndex
				return
			}
		}
		w.approve()
	case enum.ClientModelReviewStage:
		w.back()
	}
}

func (w *Wizard) approve() { w.approved = true; w.page = enum.ClientModelFinishedStage }

func (w *Wizard) inspect() {
	choices, err := InspectTarget(w.targets[w.target], w.home, w.host)
	if err != nil {
		w.notice = plain(ui.ErrorMessage(err))
		return
	}
	w.groups = connectionGroups(choices)
	if len(w.groups) == constant.ClientEmptyLength {
		w.notice = i18n.T(constant.ModelMsgMissingConnection)
		return
	}
	w.plan.Connections = make([]Connection, len(w.groups))
	w.plan.Protocol = constant.ClientModelUnsetProtocol
	w.group = constant.ClientFirstIndex
	w.advanceConnection()
}

func (w *Wizard) needsChoice(i int) bool {
	return len(w.groups[i]) > constant.ClientModelSingleChoice || w.groups[i][constant.ClientFirstIndex].requiresChoice
}

func (w *Wizard) restoreChoice() {
	previous := w.plan.Connections[w.group].ID
	index := slices.IndexFunc(w.groups[w.group], func(c Connection) bool { return c.ID == previous })
	w.choice = max(constant.ClientFirstIndex, index)
}

func (w *Wizard) advanceConnection() {
	for w.group < len(w.groups) {
		if w.needsChoice(w.group) {
			w.restoreChoice()
			w.page = enum.ClientModelConnectionStage
			return
		}
		w.plan.Connections[w.group] = w.groups[w.group][constant.ClientFirstIndex]
		w.group++
	}
	first := w.plan.Connections[constant.ClientFirstIndex]
	w.options = first.protocols()
	if len(w.options) == constant.ClientModelSingleChoice {
		w.plan.Protocol = w.options[constant.ClientFirstIndex]
		w.approve()
		return
	}
	w.protocol = max(constant.ClientFirstIndex, slices.Index(w.options, first.Current))
	for _, c := range w.plan.Connections[constant.ClientFirstIndex+constant.ClientModelIndexStep:] {
		if c.Current != first.Current {
			w.options = append([]string{constant.ClientModelUnsetProtocol}, w.options...)
			w.protocol = constant.ClientFirstIndex
			break
		}
	}
	w.page = enum.ClientModelProtocolStage
}
