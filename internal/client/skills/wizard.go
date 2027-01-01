package skills

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/charmbracelet/huh"
	"golang.org/x/term"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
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
		return ierr.Wrap(ierr.ErrValidation, err, i18n.T(constant.SkillsMsgCanceled))
	}
	// SIGTERM 也会让 Bubble Tea 正常退出。无障碍模式不走状态机。
	if form.State != huh.StateCompleted && os.Getenv(constant.SkillTermEnv) != constant.SkillDumbTerminal {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgCanceled))
	}
	return nil
}

func requireChoice(values []string) error {
	if len(values) == constant.SkillNone {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgNeedChoice))
	}
	return nil
}

func (w wizard) choose(ctx context.Context, c catalog, o *Options) error {
	if len(o.Names) == constant.SkillNone && !o.All {
		var choices []huh.Option[string]
		for _, s := range c.Skills {
			choices = append(choices, huh.NewOption(s.Name+constant.ClientGap+s.description(w.requested), s.Name))
		}
		selectSkills := huh.NewMultiSelect[string]().Filterable(false).Title(i18n.T(constant.SkillsMsgSkillsPrompt)).
			Options(choices...).Value(&o.Names).Validate(requireChoice)
		if err := w.ask(ctx, selectSkills); err != nil {
			return err
		}
	}
	if !o.Global && o.Dir == constant.EmptyString && o.Project == constant.EmptyString {
		if err := w.scope(ctx, o); err != nil {
			return err
		}
	}
	if o.Dir != constant.EmptyString || len(o.Agents) != constant.SkillNone {
		return nil
	}
	var choices []huh.Option[string]
	for _, a := range agents {
		label := a.label
		if _, err := exec.LookPath(a.command); err == nil {
			label += i18n.T(constant.SkillsMsgFound)
		}
		choices = append(choices, huh.NewOption(label, a.id))
	}
	return w.ask(ctx, huh.NewMultiSelect[string]().Filterable(false).Title(i18n.T(constant.SkillsMsgAgentsPrompt)).
		Options(choices...).Value(&o.Agents).Validate(requireChoice))
}

func (w wizard) scope(ctx context.Context, o *Options) error {
	here := i18n.T(constant.SkillsMsgHere)
	global := i18n.T(constant.SkillsMsgGlobal)
	project := i18n.T(constant.SkillsMsgProject)
	direct := i18n.T(constant.SkillsMsgDirect)
	choices := []string{here, global, project}
	if len(o.Agents) == constant.SkillNone {
		choices = append(choices, direct)
	}
	var scope string
	if err := w.ask(ctx, huh.NewSelect[string]().Title(i18n.T(constant.SkillsMsgScope)).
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
		if path == constant.EmptyString {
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
	field := huh.NewConfirm().Title(i18n.T(constant.SkillsMsgConfirm)).
		Affirmative(i18n.T(constant.SkillsMsgYes)).Negative(i18n.T(constant.SkillsMsgNo)).Value(&ok)
	if err := w.ask(ctx, field); err != nil {
		return err
	}
	if !ok {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgCanceled))
	}
	return nil
}
