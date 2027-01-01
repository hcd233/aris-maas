// Package setup 实现 aris init 的终端向导和非交互配置。
package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/hcd233/aris-maas/internal/client/api"
	clientconfig "github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/memory"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// InitOptions aris init 运行参数
type InitOptions struct {
	Interactive, JSON                  bool
	ConfigureMemoryKey, ClearMemoryKey bool
	Host                               string
	Paths                              clientconfig.Paths
	In                                 io.Reader
	Out                                io.Writer
	HTTPClient                         *http.Client
}

// RunInit 默认校验传入的配置，显式交互时才打开终端向导。
func RunInit(ctx context.Context, opts InitOptions) error {
	paths := opts.Paths
	if paths.Root == constant.ClientSetupDefaultRoot {
		resolved, err := clientconfig.DefaultPaths()
		if err != nil {
			return err
		}
		paths = resolved
	}
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	if !opts.Interactive {
		return opts.initNonInteractive(ctx, paths, out)
	}

	message := i18n.T(constant.SetupMsgTerminalRequired)
	if !opts.ConfigureMemoryKey {
		message += i18n.T(constant.SetupMsgInitHint)
	}
	ttyIn, ttyOut, cleanup, err := ui.TerminalIO(in, message)
	if err != nil {
		return err
	}
	defer cleanup()

	store := clientconfig.NewStore(paths)
	existing, _ := store.Load(ctx) //nolint:errcheck // best-effort：读不到按未初始化处理

	host := cmp.Or(opts.Host, existing.Host)
	if host == constant.ClientSetupEmptyInput {
		if host, err = promptHost(ttyIn, ttyOut); err != nil {
			return err
		}
	}
	if host, err = NormalizeHost(host); err != nil {
		return err
	}

	if host != existing.Host {
		existing = clientconfig.Config{}
	}
	printStep(out, enum.ClientSetupConnectStep, i18n.T(constant.SetupMsgConnectTitle))
	if err := checkHealthWithRetry(
		ctx,
		api.New(host, constant.ClientSetupNoAPIKey, opts.HTTPClient),
		ttyIn,
		ttyOut,
		out,
		ui.ServerOrigin(host),
	); err != nil {
		return err
	}

	printStep(out, enum.ClientSetupAPIKeyStep, i18n.T(constant.SetupMsgKeyTitle))
	apiKey := os.Getenv(constant.ClientSetupAPIKeyEnv)
	if apiKey == constant.ClientSetupEmptyInput {
		if apiKey, err = promptAPIKey(ttyIn, ttyOut, existing.APIKey); err != nil {
			return err
		}
		apiKey = ResolveAPIKey(apiKey, existing.APIKey)
	}
	if err := checkAPIKeyWithRetry(
		ctx,
		api.New(host, apiKey, opts.HTTPClient),
		ttyIn,
		ttyOut,
		out,
	); err != nil {
		return err
	}

	cfg := clientconfig.Config{Host: host, APIKey: apiKey, MemoryAPIKey: existing.MemoryAPIKey}
	if err := configureMemoryKey(ctx, opts, &cfg, ttyIn, ttyOut); err != nil {
		return err
	}
	printStep(out, enum.ClientSetupSaveStep, i18n.T(constant.SetupMsgSaveTitle))
	if err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, i18n.T(constant.SetupMsgSaving), func(ctx context.Context) error {
		return store.Save(ctx, cfg)
	}); err != nil {
		return err
	}

	ui.PrintLines(out, constant.EmptyString, ui.SummaryPanel(
		i18n.T(constant.SetupMsgDone),
		fmt.Sprintf(i18n.T(constant.SetupMsgConfigFile), paths.ConfigFile()),
		i18n.T(constant.SetupMsgNextStep),
	))
	return nil
}

func (opts InitOptions) initNonInteractive(ctx context.Context, paths clientconfig.Paths, out io.Writer) error {
	key := strings.TrimSpace(os.Getenv(constant.ClientSetupAPIKeyEnv))
	if strings.TrimSpace(opts.Host) == constant.ClientSetupEmptyInput || key == constant.ClientSetupEmptyInput {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgInitRequired))
	}
	var memoryKey string
	if opts.ConfigureMemoryKey {
		memoryKey = strings.TrimSpace(os.Getenv(constant.ClientSetupMemoryKeyEnv))
		if memoryKey == constant.ClientSetupEmptyInput {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgInteractiveKey))
		}
	}
	host, err := NormalizeHost(opts.Host)
	if err != nil {
		return err
	}
	origin, err := api.AgentOrigin(host, key)
	if err != nil {
		return err
	}
	store := clientconfig.NewStore(paths)
	cfg, err := store.Load(ctx)
	if err != nil {
		return err
	}
	if cfg.Host != host {
		cfg.MemoryAPIKey = constant.ClientSetupEmptyInput
	}
	cfg.Host, cfg.APIKey = host, key
	if opts.ConfigureMemoryKey {
		cfg.MemoryAPIKey = memoryKey
	}

	// 校验只访问显式指定的地址，回环 HTTP 不经环境代理。
	var hc http.Client
	if opts.HTTPClient != nil {
		hc = *opts.HTTPClient
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if origin.Scheme == constant.HTTPSchemeHTTP && hc.Transport == nil {
		hc.Transport = &http.Transport{}
	}
	client := api.New(host, key, &hc)
	if _, err := client.CheckHealth(ctx); err != nil {
		return err
	}
	if err := client.CheckAPIKey(ctx); err != nil {
		return err
	}
	opts.HTTPClient = &hc
	if err := configureMemoryKey(ctx, opts, &cfg, nil, nil); err != nil {
		return ierr.Wrap(ierr.ErrValidation, err, i18n.T(constant.SetupMsgMemoryCheck))
	}
	if err := store.Save(ctx, cfg); err != nil {
		return err
	}
	if opts.JSON {
		return ui.JSONEncoder(out).Encode(initReport{ConfigFile: paths.ConfigFile()})
	}
	_, err = fmt.Fprintf(out, constant.ClientSetupInitFormat, i18n.T(constant.SetupMsgDone), fmt.Sprintf(i18n.T(constant.SetupMsgConfigFile), ui.Code(paths.ConfigFile())))
	return err
}

type initReport struct {
	ConfigFile string `json:"configFile"`
}

func configureMemoryKey(ctx context.Context, opts InitOptions, cfg *clientconfig.Config, ttyIn io.Reader, ttyOut io.Writer) error {
	if opts.ClearMemoryKey {
		cfg.MemoryAPIKey = constant.ClientSetupEmptyInput
	}
	if opts.Interactive && opts.ConfigureMemoryKey {
		var key string
		field := huh.NewInput().Title(i18n.T(constant.SetupMsgMemoryKeyTitle)).EchoMode(huh.EchoModePassword).Value(&key)
		if err := ui.NewForm(ttyIn, ttyOut, field).Run(); err != nil {
			return formError(err)
		}
		cfg.MemoryAPIKey = strings.TrimSpace(key)
		if cfg.MemoryAPIKey == constant.ClientSetupEmptyInput {
			return ierr.ErrValidation
		}
	}
	if cfg.MemoryAPIKey != constant.ClientSetupEmptyInput {
		if _, _, err := memory.ResolveClient(ctx, *cfg, opts.HTTPClient); err != nil {
			return err
		}
	}
	return nil
}

func promptHost(in io.Reader, out io.Writer) (string, error) {
	var host string
	field := huh.NewInput().
		Title(i18n.T(constant.SetupMsgHostPrompt)).
		Placeholder(constant.ClientSetupHostPlaceholder).
		Value(&host)
	if err := ui.NewForm(in, out, field).Run(); err != nil {
		return constant.ClientSetupEmptyInput, formError(err)
	}
	return host, nil
}

// huh 会直接调用校验错误的 Error，不经过命令行的错误展示出口。
type inputError struct{ error }

func (e inputError) Error() string { return ui.ErrorMessage(e.error) }

func promptAPIKey(in io.Reader, out io.Writer, existing string) (string, error) {
	var key string
	input := huh.NewInput().
		Title(i18n.T(constant.SetupMsgKeyPrompt)).
		EchoMode(huh.EchoModePassword).
		Value(&key).
		Validate(func(s string) error {
			if s == constant.ClientSetupEmptyInput && existing == constant.ClientSetupEmptyInput {
				return inputError{ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgKeyRequired))}
			}
			return nil
		})
	if existing != constant.ClientSetupEmptyInput {
		input.Description(i18n.T(constant.SetupMsgKeepKey))
	}
	if err := ui.NewForm(in, out, input).Run(); err != nil {
		return constant.ClientSetupEmptyInput, formError(err)
	}
	return key, nil
}

type retrySpec struct {
	title     string
	okLabel   string
	failLabel string
	lastKey   string
	retryKey  string
	run       func(context.Context) (string, error)
}

func runWithRetry(ctx context.Context, ttyIn io.Reader, ttyOut, out io.Writer, s retrySpec) error {
	// 有上限：检查目标在循环外定型，无上限时输错目标会永远重试同一个值
	for attempt := range constant.ClientSetupMaxAttempts {
		var detail string
		err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, s.title, func(ctx context.Context) error {
			var runErr error
			detail, runErr = s.run(ctx)
			return runErr
		})
		if err == nil {
			ui.PrintLines(out, ui.CheckRowOK(s.okLabel, detail))
			return nil
		}
		ui.PrintLines(out, ui.CheckRowFail(s.failLabel, ui.ErrorMessage(err)))
		if attempt == constant.ClientSetupLastAttempt {
			ui.PrintLines(out, i18n.T(s.lastKey))
			return err
		}
		retry, confirmErr := confirm(ttyIn, ttyOut, i18n.T(s.retryKey))
		if confirmErr != nil {
			return confirmErr
		}
		if !retry {
			return err
		}
	}
	return nil
}

func checkHealthWithRetry(
	ctx context.Context,
	client *api.Client,
	ttyIn io.Reader,
	ttyOut, out io.Writer,
	host string,
) error {
	// 有上限：client/host 在循环外定型，无上限时输错地址会永远重试同一个值
	return runWithRetry(ctx, ttyIn, ttyOut, out, retrySpec{
		title:     fmt.Sprintf(i18n.T(constant.SetupMsgConnecting), host),
		okLabel:   host,
		failLabel: host,
		lastKey:   constant.SetupMsgCheckAddress,
		retryKey:  constant.SetupMsgRetryConnection,
		run: func(ctx context.Context) (string, error) {
			latency, err := client.CheckHealth(ctx)
			return ui.Reachable(latency), err
		},
	})
}

func checkAPIKeyWithRetry(ctx context.Context, client *api.Client, ttyIn io.Reader, ttyOut, out io.Writer) error {
	// 与健康检查同理：key 在循环外定型，必须有重试上限并提示改用 env/重新 init
	return runWithRetry(ctx, ttyIn, ttyOut, out, retrySpec{
		title:     i18n.T(constant.SetupMsgValidatingKey),
		okLabel:   i18n.T(constant.SetupMsgKeyPrompt),
		failLabel: i18n.T(constant.SetupMsgKeyFailure),
		lastKey:   constant.SetupMsgCheckKey,
		retryKey:  constant.SetupMsgRetryKey,
		run: func(ctx context.Context) (string, error) {
			return constant.EmptyString, client.CheckAPIKey(ctx)
		},
	})
}

// NormalizeHost 归一化服务器地址：去空白与尾部斜杠，要求 http(s):// 前缀
func NormalizeHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == constant.ClientSetupEmptyInput {
		return constant.ClientSetupEmptyInput, ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgHostRequired))
	}
	if !strings.HasPrefix(host, constant.ClientSetupHTTPPrefix) && !strings.HasPrefix(host, constant.ClientSetupHTTPSPrefix) {
		return constant.ClientSetupEmptyInput, ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgHostScheme))
	}
	return strings.TrimRight(host, constant.ClientPathSeparator), nil
}

// ResolveAPIKey 解析最终 API Key：新输入优先，空输入保留存量
func ResolveAPIKey(input, existing string) string {
	return cmp.Or(input, existing)
}

func printStep(out io.Writer, step int, title string) {
	ui.PrintLines(out, constant.EmptyString, ui.StepHeader(step, enum.ClientSetupTotalSteps, title))
}

func confirm(in io.Reader, out io.Writer, title string) (bool, error) {
	value := true
	field := huh.NewConfirm().
		Title(title).
		Affirmative(i18n.T(constant.SetupMsgContinue)).
		Negative(i18n.T(constant.SetupMsgCancel)).
		Value(&value)
	if err := ui.NewForm(in, out, field).Run(); err != nil {
		return false, formError(err)
	}
	return value, nil
}

func formError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SetupMsgCanceled))
	}
	return ierr.New(ierr.ErrInternal, i18n.T(constant.SetupMsgFormFailed))
}
