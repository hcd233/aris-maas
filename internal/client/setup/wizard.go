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
	"time"

	"github.com/charmbracelet/huh"
	"github.com/hcd233/aris-mass/internal/client/api"
	clientconfig "github.com/hcd233/aris-mass/internal/client/config"
	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/client/memory"
	"github.com/hcd233/aris-mass/internal/client/ui"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
)

// InitOptions aris init 运行参数
type InitOptions struct {
	NonInteractive                     bool
	ConfigureMemoryKey, ClearMemoryKey bool
	Host                               string
	Paths                              clientconfig.Paths
	In                                 io.Reader
	Out                                io.Writer
	HTTPClient                         *http.Client
}

// RunInit 执行三步配置向导：连接检查 → API Key → 保存配置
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

	if opts.NonInteractive {
		return opts.initNonInteractive(ctx, paths, out)
	}

	message := i18n.Text(constant.ArisClientInitNonInteractiveMessage, terminalRequiredZH)
	if !opts.ConfigureMemoryKey {
		message += i18n.Text(initHintEN, initHintZH)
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
	printStep(out, connectStep, i18n.Text(connectTitleEN, connectTitleZH))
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

	printStep(out, apiKeyStep, i18n.Text(keyTitleEN, keyTitleZH))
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
	printStep(out, saveStep, i18n.Text(saveTitleEN, saveTitleZH))
	if err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, i18n.Text(savingEN, savingZH), func(ctx context.Context) error {
		return store.Save(ctx, cfg)
	}); err != nil {
		return err
	}

	ui.PrintLines(out, blankLine, ui.SummaryPanel(
		i18n.Text(doneEN, doneZH),
		fmt.Sprintf(i18n.Text(configFileEN, configFileZH), paths.ConfigFile()),
		i18n.Text(nextStepEN, nextStepZH),
	))
	return nil
}

func (opts InitOptions) initNonInteractive(ctx context.Context, paths clientconfig.Paths, out io.Writer) error {
	key := strings.TrimSpace(os.Getenv(apiKeyEnv))
	if strings.TrimSpace(opts.Host) == emptyInput || key == emptyInput {
		return ierr.New(ierr.ErrValidation, i18n.Text(initRequiredEN, initRequiredZH))
	}
	if opts.ConfigureMemoryKey {
		return ierr.New(ierr.ErrValidation, i18n.Text(interactiveKeyEN, interactiveKeyZH))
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
		return ierr.Wrap(ierr.ErrValidation, err, i18n.Text(memoryCheckEN, memoryCheckZH))
	}
	if err := store.Save(ctx, cfg); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, paths.ConfigFile())
	return err
}

func configureMemoryKey(ctx context.Context, opts InitOptions, cfg *clientconfig.Config, ttyIn io.Reader, ttyOut io.Writer) error {
	if opts.ClearMemoryKey {
		cfg.MemoryAPIKey = emptyInput
	}
	if opts.ConfigureMemoryKey {
		var key string
		field := huh.NewInput().Title(i18n.Text(memoryKeyTitleEN, memoryKeyTitleZH)).EchoMode(huh.EchoModePassword).Value(&key)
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
		Title(i18n.Text(hostPromptEN, hostPromptZH)).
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
		Title(i18n.Text(keyPromptEN, keyPromptZH)).
		EchoMode(huh.EchoModePassword).
		Value(&key).
		Validate(func(s string) error {
			if s == emptyInput && existing == emptyInput {
				return inputError{ierr.New(ierr.ErrValidation, i18n.Text(keyRequiredEN, keyRequiredZH))}
			}
			return nil
		})
	if existing != emptyInput {
		input.Description(i18n.Text(keepKeyEN, keepKeyZH))
	}
	if err := ui.NewForm(in, out, input).Run(); err != nil {
		return emptyInput, formError(err)
	}
	return key, nil
}

func checkHealthWithRetry(
	ctx context.Context,
	client *api.Client,
	ttyIn io.Reader,
	ttyOut, out io.Writer,
	host string,
) error {
	title := fmt.Sprintf(i18n.Text(connectingEN, connectingZH), host)
	// 有上限：client/host 在循环外定型，无上限时输错地址会永远重试同一个值
	for attempt := range maxAttempts {
		var latency time.Duration
		err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, title, func(ctx context.Context) error {
			var checkErr error
			latency, checkErr = client.CheckHealth(ctx)
			return checkErr
		})
		if err == nil {
			ui.PrintLines(out, ui.CheckRowOK(host, ui.Reachable(latency)))
			return nil
		}
		ui.PrintLines(out, ui.CheckRowFail(host, ui.ErrorMessage(err)))
		if attempt == lastAttempt {
			ui.PrintLines(out, i18n.Text(checkAddressEN, checkAddressZH))
			return err
		}
		retry, confirmErr := confirm(ttyIn, ttyOut, i18n.Text(retryConnectionEN, retryConnectionZH))
		if confirmErr != nil {
			return confirmErr
		}
		if !retry {
			return err
		}
	}
	return nil
}

func checkAPIKeyWithRetry(ctx context.Context, client *api.Client, ttyIn io.Reader, ttyOut, out io.Writer) error {
	title := i18n.Text(validatingKeyEN, validatingKeyZH)
	// 与健康检查同理：key 在循环外定型，必须有重试上限并提示改用 env/重新 init
	for attempt := range maxAttempts {
		err := ui.RunWithSpinner(ctx, ttyIn, ttyOut, title, func(ctx context.Context) error {
			return client.CheckAPIKey(ctx)
		})
		if err == nil {
			ui.PrintLines(out, ui.CheckRowOK(i18n.Text(keyPromptEN, keyPromptZH), noDetail))
			return nil
		}
		ui.PrintLines(out, ui.CheckRowFail(i18n.Text(keyFailureEN, keyFailureZH), ui.ErrorMessage(err)))
		if attempt == lastAttempt {
			ui.PrintLines(out, i18n.Text(checkKeyEN, checkKeyZH))
			return err
		}
		retry, confirmErr := confirm(ttyIn, ttyOut, i18n.Text(retryKeyEN, retryKeyZH))
		if confirmErr != nil {
			return confirmErr
		}
		if !retry {
			return err
		}
	}
	return nil
}

// NormalizeHost 归一化服务器地址：去空白与尾部斜杠，要求 http(s):// 前缀
func NormalizeHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == emptyInput {
		return emptyInput, ierr.New(ierr.ErrValidation, i18n.Text(hostRequiredEN, hostRequiredZH))
	}
	if !strings.HasPrefix(host, httpPrefix) && !strings.HasPrefix(host, httpsPrefix) {
		return emptyInput, ierr.New(ierr.ErrValidation, i18n.Text(hostSchemeEN, hostSchemeZH))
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
		Affirmative(i18n.Text(continueEN, continueZH)).
		Negative(i18n.Text(cancelEN, cancelZH)).
		Value(&value)
	if err := ui.NewForm(in, out, field).Run(); err != nil {
		return false, formError(err)
	}
	return value, nil
}

func formError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ierr.New(ierr.ErrValidation, i18n.Text(canceledEN, canceledZH))
	}
	return ierr.New(ierr.ErrInternal, i18n.Text(formFailedEN, formFailedZH))
}
