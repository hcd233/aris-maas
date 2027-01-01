package status

import (
	"context"
	"io"
	"net/http"
	"os"

	clientconfig "github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// StatusOptions aris status 运行参数
type StatusOptions struct {
	Paths             clientconfig.Paths
	In                io.Reader
	Out               io.Writer
	JSON, Interactive bool
	HTTPClient        *http.Client
}

// RunStatus 仅在显式交互时启用终端面板和进度指示。
func RunStatus(ctx context.Context, opts StatusOptions) error {
	paths := opts.Paths
	if paths.Root == constant.ClientStatusNoConfig {
		resolved, err := clientconfig.DefaultPaths()
		if err != nil {
			if opts.JSON {
				return ierr.New(ierr.ErrInternal, constant.ClientStatusResolveConfigDiagnostic)
			}
			return err
		}
		paths = resolved
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	in := opts.In
	if in == nil {
		in = os.Stdin
	}

	if opts.JSON {
		return RenderJSON(out, Collect(ctx, paths, opts.HTTPClient))
	}
	if !opts.Interactive {
		return renderStatus(out, Collect(ctx, paths, opts.HTTPClient), true)
	}
	var report *Report
	if err := ui.RunWithSpinner(ctx, in, out, i18n.T(constant.StatusMsgChecking), func(ctx context.Context) error {
		report = Collect(ctx, paths, opts.HTTPClient)
		return nil
	}); err != nil {
		return err
	}
	return Render(out, report)
}
