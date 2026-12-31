package skills

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/charmbracelet/huh"
	"golang.org/x/term"

	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/ui"
	"github.com/hcd233/aris-mass/internal/common/ierr"
)

type wizard struct {
	requested string
	in        io.Reader
	out       io.Writer
}

func (w wizard) interactive() bool {
	in, inFile := w.in.(*os.File)
	out, outFile := w.out.(*os.File)
	return inFile && outFile && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}

func (w wizard) ask(ctx context.Context, field huh.Field) error {
	form := ui.NewForm(w.in, w.out, field)
	if err := form.RunWithContext(ctx); err != nil {
		return ierr.Wrap(ierr.ErrValidation, err, i18n.T(msgCanceled))
	}
	// SIGTERM 也会让 Bubble Tea 正常退出。无障碍模式不走状态机。
	if form.State != huh.StateCompleted && os.Getenv(termEnv) != dumbTerminal {
		return ierr.New(ierr.ErrValidation, i18n.T(msgCanceled))
	}
	return nil
}

func requireChoice(values []string) error {
	if len(values) == none {
		return ierr.New(ierr.ErrValidation, i18n.T(msgNeedChoice))
	}
	return nil
}

func (w wizard) choose(ctx context.Context, c catalog, o *Options) error {
	if len(o.Names) == none && !o.All {
		var choices []huh.Option[string]
		for _, s := range c.Skills {
			choices = append(choices, huh.NewOption(s.Name+gap+s.description(w.requested), s.Name))
		}
		selectSkills := huh.NewMultiSelect[string]().Filterable(false).Title(i18n.T(msgSkillsPrompt)).
			Options(choices...).Value(&o.Names).Validate(requireChoice)
		if err := w.ask(ctx, selectSkills); err != nil {
			return err
		}
	}
	if !o.Global && o.Dir == empty && o.Project == empty {
		if err := w.scope(ctx, o); err != nil {
			return err
		}
	}
	if o.Dir != empty || len(o.Agents) != none {
		return nil
	}
	var choices []huh.Option[string]
	for _, a := range agents {
		label := a.label
		if _, err := exec.LookPath(a.command); err == nil {
			label += i18n.T(msgFound)
		}
		choices = append(choices, huh.NewOption(label, a.id))
	}
	return w.ask(ctx, huh.NewMultiSelect[string]().Filterable(false).Title(i18n.T(msgAgentsPrompt)).
		Options(choices...).Value(&o.Agents).Validate(requireChoice))
}

func (w wizard) scope(ctx context.Context, o *Options) error {
	here := i18n.T(msgHere)
	global := i18n.T(msgGlobal)
	project := i18n.T(msgProject)
	direct := i18n.T(msgDirect)
	choices := []string{here, global, project}
	if len(o.Agents) == none {
		choices = append(choices, direct)
	}
	var scope string
	if err := w.ask(ctx, huh.NewSelect[string]().Title(i18n.T(msgScope)).
		Options(huh.NewOptions(choices...)...).Value(&scope)); err != nil {
		return err
	}
	switch scope {
	case global:
		o.Global = true
	case project, direct:
		var path string
		if err := w.ask(ctx, huh.NewInput().Title(scope).Value(&path)); err != nil {
			return err
		}
		if path == empty {
			return invalidSelection()
		}
		if scope == direct {
			o.Dir = path
		} else {
			o.Project = path
		}
	}
	return nil
}

func (w wizard) confirm(ctx context.Context) error {
	var ok bool
	field := huh.NewConfirm().Title(i18n.T(msgConfirm)).
		Affirmative(i18n.T(msgYes)).Negative(i18n.T(msgNo)).Value(&ok)
	if err := w.ask(ctx, field); err != nil {
		return err
	}
	if !ok {
		return ierr.New(ierr.ErrValidation, i18n.T(msgCanceled))
	}
	return nil
}
