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
	if paths.Root == defaultRoot {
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

	message := i18n.T(msgTerminalRequired)
	if !opts.ConfigureMemoryKey {
		message += i18n.T(msgInitHint)
	}
	ttyIn, ttyOut, cleanup, err := ui.TerminalIO(in, message)
	if err != nil {
		return err
	}
	defer cleanup()

	store := clientconfig.NewStore(paths)
	existing, _ := store.Load(ctx) //nolint:errcheck // best-effort：读不到按未初始化处理

	host := cmp.Or(opts.Host, existing.Host)
	if host == emptyInput {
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
	printStep(out, connectStep, i18n.T(msgConnectTitle))
	if err := checkHealthWithRetry(
		ctx,
		api.New(host, noAPIKey, opts.HTTPClient),
		ttyIn,
		ttyOut,
		out,
		ui.ServerOrigin(host),
	); err != nil {
		return err
	}

	printStep(out, apiKeyStep, i18n.T(msgKeyTitle))
	apiKey := os.Getenv(apiKeyEnv)
	if apiKey == emptyInput {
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
	printStep(out, saveStep, i18n.T(msgSaveTitle))
	if err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, i18n.T(msgSaving), func(ctx context.Context) error {
		return store.Save(ctx, cfg)
	}); err != nil {
		return err
	}

	ui.PrintLines(out, blankLine, ui.SummaryPanel(
		i18n.T(msgDone),
		fmt.Sprintf(i18n.T(msgConfigFile), paths.ConfigFile()),
		i18n.T(msgNextStep),
	))
	return nil
}

func (opts InitOptions) initNonInteractive(ctx context.Context, paths clientconfig.Paths, out io.Writer) error {
	key := strings.TrimSpace(os.Getenv(apiKeyEnv))
	if strings.TrimSpace(opts.Host) == emptyInput || key == emptyInput {
		return ierr.New(ierr.ErrValidation, i18n.T(msgInitRequired))
	}
	var memoryKey string
	if opts.ConfigureMemoryKey {
		memoryKey = strings.TrimSpace(os.Getenv(memoryKeyEnv))
		if memoryKey == emptyInput {
			return ierr.New(ierr.ErrValidation, i18n.T(msgInteractiveKey))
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
		cfg.MemoryAPIKey = emptyInput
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
		return ierr.Wrap(ierr.ErrValidation, err, i18n.T(msgMemoryCheck))
	}
	if err := store.Save(ctx, cfg); err != nil {
		return err
	}
	if opts.JSON {
		return ui.JSONEncoder(out).Encode(initReport{ConfigFile: paths.ConfigFile()})
	}
	_, err = fmt.Fprintf(out, initFormat, i18n.T(msgDone), fmt.Sprintf(i18n.T(msgConfigFile), ui.Code(paths.ConfigFile())))
	return err
}

type initReport struct {
	ConfigFile string `json:"configFile"`
}

func configureMemoryKey(ctx context.Context, opts InitOptions, cfg *clientconfig.Config, ttyIn io.Reader, ttyOut io.Writer) error {
	if opts.ClearMemoryKey {
		cfg.MemoryAPIKey = emptyInput
	}
	if opts.Interactive && opts.ConfigureMemoryKey {
		var key string
		field := huh.NewInput().Title(i18n.T(msgMemoryKeyTitle)).EchoMode(huh.EchoModePassword).Value(&key)
		if err := ui.NewForm(ttyIn, ttyOut, field).Run(); err != nil {
			return formError(err)
		}
		cfg.MemoryAPIKey = strings.TrimSpace(key)
		if cfg.MemoryAPIKey == emptyInput {
			return ierr.ErrValidation
		}
	}
	if cfg.MemoryAPIKey != emptyInput {
		if _, _, err := memory.ResolveClient(ctx, *cfg, opts.HTTPClient); err != nil {
			return err
		}
	}
	return nil
}

func promptHost(in io.Reader, out io.Writer) (string, error) {
	var host string
	field := huh.NewInput().
		Title(i18n.T(msgHostPrompt)).
		Placeholder(hostPlaceholder).
		Value(&host)
	if err := ui.NewForm(in, out, field).Run(); err != nil {
		return emptyInput, formError(err)
	}
	return host, nil
}

// huh 会直接调用校验错误的 Error，不经过命令行的错误展示出口。
type inputError struct{ error }

func (e inputError) Error() string { return ui.ErrorMessage(e.error) }

func promptAPIKey(in io.Reader, out io.Writer, existing string) (string, error) {
	var key string
	input := huh.NewInput().
		Title(i18n.T(msgKeyPrompt)).
		EchoMode(huh.EchoModePassword).
		Value(&key).
		Validate(func(s string) error {
			if s == emptyInput && existing == emptyInput {
				return inputError{ierr.New(ierr.ErrValidation, i18n.T(msgKeyRequired))}
			}
			return nil
		})
	if existing != emptyInput {
		input.Description(i18n.T(msgKeepKey))
	}
	if err := ui.NewForm(in, out, input).Run(); err != nil {
		return emptyInput, formError(err)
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
	for attempt := range maxAttempts {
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
		if attempt == lastAttempt {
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
		title:     fmt.Sprintf(i18n.T(msgConnecting), host),
		okLabel:   host,
		failLabel: host,
		lastKey:   msgCheckAddress,
		retryKey:  msgRetryConnection,
		run: func(ctx context.Context) (string, error) {
			latency, err := client.CheckHealth(ctx)
			return ui.Reachable(latency), err
		},
	})
}

func checkAPIKeyWithRetry(ctx context.Context, client *api.Client, ttyIn io.Reader, ttyOut, out io.Writer) error {
	// 与健康检查同理：key 在循环外定型，必须有重试上限并提示改用 env/重新 init
	return runWithRetry(ctx, ttyIn, ttyOut, out, retrySpec{
		title:     i18n.T(msgValidatingKey),
		okLabel:   i18n.T(msgKeyPrompt),
		failLabel: i18n.T(msgKeyFailure),
		lastKey:   msgCheckKey,
		retryKey:  msgRetryKey,
		run: func(ctx context.Context) (string, error) {
			return noDetail, client.CheckAPIKey(ctx)
		},
	})
}

// NormalizeHost 归一化服务器地址：去空白与尾部斜杠，要求 http(s):// 前缀
func NormalizeHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == emptyInput {
		return emptyInput, ierr.New(ierr.ErrValidation, i18n.T(msgHostRequired))
	}
	if !strings.HasPrefix(host, httpPrefix) && !strings.HasPrefix(host, httpsPrefix) {
		return emptyInput, ierr.New(ierr.ErrValidation, i18n.T(msgHostScheme))
	}
	return strings.TrimRight(host, pathSeparator), nil
}

// ResolveAPIKey 解析最终 API Key：新输入优先，空输入保留存量
func ResolveAPIKey(input, existing string) string {
	return cmp.Or(input, existing)
}

func printStep(out io.Writer, step int, title string) {
	ui.PrintLines(out, blankLine, ui.StepHeader(step, totalSteps, title))
}

func confirm(in io.Reader, out io.Writer, title string) (bool, error) {
	value := true
	field := huh.NewConfirm().
		Title(title).
		Affirmative(i18n.T(msgContinue)).
		Negative(i18n.T(msgCancel)).
		Value(&value)
	if err := ui.NewForm(in, out, field).Run(); err != nil {
		return false, formError(err)
	}
	return value, nil
}

func formError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ierr.New(ierr.ErrValidation, i18n.T(msgCanceled))
	}
	return ierr.New(ierr.ErrInternal, i18n.T(msgFormFailed))
}
