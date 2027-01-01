package model

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hcd233/aris-maas/internal/client/api"
	clientconfig "github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// ExportOptions aris model export 运行参数
type ExportOptions struct {
	In                             io.Reader
	Out                            io.Writer
	HTTPClient                     *http.Client
	Target, Protocol               string
	Models, Providers              []string
	Interactive, JSON, DryRun, Yes bool
}

// RunExport 只在显式进入向导时打开终端。脚本和向导共用同一套配置检查与写入流程。
func RunExport(ctx context.Context, opts ExportOptions) error {
	target, err := opts.resolveTarget()
	if err != nil {
		return err
	}
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	paths, pathErr := clientconfig.DefaultPaths()
	if pathErr != nil {
		return pathErr
	}
	store := clientconfig.NewStore(paths)
	// 读不到或缺字段都按未初始化处理
	cfg, loadErr := store.Load(ctx)
	if loadErr != nil || cfg.Host == constant.EmptyString || cfg.APIKey == constant.EmptyString {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgNeedInit))
	}
	host := cfg.Host

	var models []api.ClientModel
	fetch := func(ctx context.Context) error {
		var fetchErr error
		models, fetchErr = api.New(host, cfg.APIKey, opts.HTTPClient).ListModels(ctx)
		return fetchErr
	}
	var ttyIn io.Reader
	var ttyOut io.Writer
	if opts.Interactive {
		var cleanup func()
		ttyIn, ttyOut, cleanup, err = ui.TerminalIO(in, i18n.T(constant.ModelMsgNonInteractive))
		if err != nil {
			return err
		}
		defer cleanup()
		err = ui.RunWithSpinner(ctx, ttyIn, ttyOut, i18n.T(constant.ModelMsgFetching), fetch)
	} else {
		err = fetch(ctx)
	}
	if err != nil {
		return err
	}
	if len(models) == constant.ClientEmptyLength {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgEmptyModels))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ierr.Wrap(ierr.ErrInternal, err, i18n.T(constant.ModelMsgResolveHome))
	}
	var plan ExportPlan
	if opts.Interactive {
		wizard := NewWizard(home, host, models)
		program := tea.NewProgram(
			wizard,
			tea.WithContext(ctx),
			tea.WithInput(ttyIn),
			tea.WithOutput(ttyOut),
		)
		if _, err := program.Run(); err != nil {
			return ierr.New(ierr.ErrInternal, i18n.T(constant.ModelMsgRunWizard))
		}
		var approved bool
		plan, approved = wizard.Result()
		if !approved {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgExportCanceled))
		}
		target = wizard.targets[wizard.target]
		ui.PrintLines(out, fmt.Sprintf(i18n.T(constant.ModelMsgWritingFormat), target.Label()))
	} else {
		plan, err = opts.plan(target, home, host, models)
		if err != nil {
			return err
		}
	}
	var backups []string
	if err := ui.RunCommit(ctx, func() error {
		var writeErr error
		backups, writeErr = plan.apply(cfg.APIKey, opts.DryRun)
		return writeErr
	}); err != nil {
		return err
	}
	if !opts.Interactive {
		return opts.writeResult(out, plan, backups)
	}
	plan.showSummary(out, target, backups)
	return nil
}

func (plan ExportPlan) showSummary(out io.Writer, target Target, backups []string) {
	lines := []string{fmt.Sprintf(i18n.T(constant.ModelMsgDoneFormat), target.Label(), len(plan.Models))}
	for _, c := range plan.Connections {
		protocol := c.Changes(plan.Models, plan.Protocol).Protocol
		if c.ID != constant.EmptyString && c.key != constant.ClientModelTargetClaudeCode {
			lines = append(lines, i18n.T(constant.ModelMsgProviderPrefix)+plain(c.ID))
		}
		lines = append(lines, i18n.T(constant.ModelMsgProtocolPrefix)+protocolName(protocol))
		if u, err := url.Parse(c.baseURL(protocol)); err == nil && u.Host != constant.EmptyString {
			base := u.Scheme + constant.URLSchemeSeparator + u.Host + u.EscapedPath()
			lines = append(lines, i18n.T(constant.ModelMsgBaseURLPrefix)+plain(base))
		}
		lines = append(lines, i18n.T(constant.ModelMsgConfigPrefix)+plain(c.Path))
	}
	for _, path := range backups {
		lines = append(lines, i18n.T(constant.ModelMsgBackupPrefix)+plain(path))
	}
	ui.PrintLines(out, ui.SummaryPanel(lines...))
}
