package codex

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type capabilities struct {
	ExperimentalAPI bool `json:"experimentalApi"`
}

type parameters struct {
	Capabilities        *capabilities `json:"capabilities,omitempty"`
	ClientUserMessageID string        `json:"clientUserMessageId,omitempty"`
	QueuedSubmissionID  string        `json:"queuedSubmissionId,omitempty"`
	ClientInfo          *clientInfo   `json:"clientInfo,omitempty"`
	CWD                 string        `json:"cwd,omitempty"`
	ModelProviders      *[]string     `json:"modelProviders,omitempty"`
	Archived            *bool         `json:"archived,omitempty"`
	IncludeHidden       *bool         `json:"includeHidden,omitempty"`
	Model               string        `json:"model,omitempty"`
	Effort              string        `json:"effort,omitempty"`
	SourceKinds         []string      `json:"sourceKinds,omitempty"`
	IncludedIDs         []string      `json:"includedThreadIds,omitempty"`
	Cursor              string        `json:"cursor,omitempty"`
	Limit               int           `json:"limit,omitempty"`
	ThreadID            string        `json:"threadId,omitempty"`
	TurnID              string        `json:"turnId,omitempty"`
	ExcludeTurns        bool          `json:"excludeTurns,omitempty"`
	ItemsView           string        `json:"itemsView,omitempty"`
	SortDirection       string        `json:"sortDirection,omitempty"`
	Name                string        `json:"name,omitempty"`
	Input               []textInput   `json:"input,omitempty"`
}

type textInput struct {
	Type         string   `json:"type"`
	Text         string   `json:"text"`
	TextElements []string `json:"text_elements"`
}

type rpcInput struct {
	ID     int        `json:"id,omitempty"`
	Method string     `json:"method"`
	Params parameters `json:"params"`
}

type frame struct {
	ID     sonic.NoCopyRawMessage `json:"id"`
	Method string                 `json:"method"`
	Params sonic.NoCopyRawMessage `json:"params"`
	Result *rpcResult             `json:"result"`
	Error  *rpcError              `json:"error"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e rpcError) unsupported(method, cursor string) bool {
	if method == constant.CodexModelList || method == constant.CodexQueueList {
		// 首查明确返回方法不支持才可兼容旧版。分页失败不能触发模型或执行方式回退。
		return cursor == constant.EmptyString && e.Code == constant.CodexRequestUnsupported
	}
	return e.Code == constant.CodexRequestUnsupported || e.Code == constant.CodexInvalidRequest
}

type submission struct {
	Input               []part `json:"input"`
	ID                  string `json:"id"`
	ClientUserMessageID string `json:"clientUserMessageId"`
}

type rpcResult struct {
	QueuedSubmission submission `json:"queuedSubmission"`
	UserAgent        string     `json:"userAgent"`
	Config           *struct {
		Provider string `json:"model_provider"`
	} `json:"config"`
	Provider string                 `json:"modelProvider"`
	Thread   thread                 `json:"thread"`
	Turn     turn                   `json:"turn"`
	Data     sonic.NoCopyRawMessage `json:"data"`
	Next     string                 `json:"nextCursor"`
}

type rpc struct {
	cmd            *exec.Cmd
	stdin          io.WriteCloser
	stdout         io.ReadCloser
	stop           func()
	frames         chan []byte
	early          []frame
	seq            int
	version        string
	provider       string
	queueSupported bool
}

func open(ctx context.Context, binary, cwd string) (*rpc, error) {
	return connect(
		ctx,
		binary,
		cwd,
		false,
	)
}

func connect(ctx context.Context, binary, cwd string, queue bool) (*rpc, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 外层取消后留出发 turn/interrupt 的窗口，子进程卡住写管道也必须回收。
	child, kill := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(constant.CodexKillTimeout, kill) })
	cmd, stdin, stdout, err := native.Start(child, binary, cwd, []string{constant.CodexAppServer})
	if err != nil {
		stop()
		kill()
		return nil, err
	}
	r := &rpc{cmd: cmd, stdin: stdin, stdout: stdout, frames: make(chan []byte), stop: func() { stop(); kill() }}
	go native.ReadLines(child, stdout, r.frames)
	if err := r.initialize(ctx, queue); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *rpc) close() {
	if r.stop == nil {
		return
	}
	r.stop()
	r.stop = nil
	native.Close(r.cmd, r.stdin, r.stdout)
}

func (r *rpc) initialize(ctx context.Context, queue bool) error {
	info := &clientInfo{Name: constant.CodexClientName, Version: constant.CodexClientVersion}
	params := parameters{ClientInfo: info}
	if queue {
		params.Capabilities = &capabilities{ExperimentalAPI: true}
	}
	hello, err := r.call(ctx, constant.CodexInitialize, params)
	if err != nil {
		return err
	}
	r.version = protocolVersion(hello.UserAgent)
	if r.version == constant.EmptyString {
		return native.ErrUnsupported
	}
	if err := r.request(ctx, rpcInput{Method: constant.CodexInitialized}); err != nil {
		return err
	}
	cfg, err := r.call(ctx, constant.CodexConfigRead, parameters{})
	if err != nil && !errors.Is(err, native.ErrUnsupported) {
		return err
	}
	if queue {
		if err := r.probeQueue(ctx); err != nil {
			return err
		}
	}
	if cfg.Config == nil {
		return nil
	}
	// 未覆盖 model_provider 时，Codex 使用内置 openai。启动或恢复后再次核对实际提供方。
	r.provider = cmp.Or(cfg.Config.Provider, constant.CodexDefaultProvider)
	return nil
}

func (r *rpc) request(ctx context.Context, input rpcInput) error {
	raw, err := sonic.Marshal(input)
	if err != nil {
		return native.ErrNative
	}
	return r.write(ctx, raw)
}

// 管道写入可能在子进程停止读取后阻塞。到期终止自有进程组，释放所有读端。
func (r *rpc) write(ctx context.Context, raw []byte) error {
	return native.WriteLine(ctx, r.stdin, raw, r.stop)
}

func (r *rpc) next(ctx context.Context) (frame, error) {
	var f frame
	select {
	case <-ctx.Done():
		return f, ctx.Err()
	case raw, ok := <-r.frames:
		if !ok || sonic.Unmarshal(raw, &f) != nil {
			return f, cmp.Or(ctx.Err(), native.ErrNative)
		}
	}
	if f.Method != constant.EmptyString && len(f.ID) > constant.ClientNoBytes {
		return f, r.decline(ctx, f)
	}
	return f, nil
}

// 每个进程串行调用。只在 turn/start 的应答到达前暂存本轮可能用到的通知。
func (r *rpc) call(ctx context.Context, method string, p parameters) (rpcResult, error) {
	var zero rpcResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, constant.CodexMetadataTimeout)
	defer cancel()
	r.seq++
	if err := r.request(ctx, rpcInput{ID: r.seq, Method: method, Params: p}); err != nil {
		return zero, err
	}
	var size int
	for {
		f, err := r.next(ctx)
		if err != nil {
			return zero, err
		}
		if method == constant.CodexTurnStart && isTurnEvent(f.Method) {
			size += len(f.Params) + len(f.Method)
			if size > constant.CodexMaxEarlyBytes {
				return zero, native.ErrOutputLimit
			}
			r.early = append(r.early, f)
		}
		if string(f.ID) != strconv.Itoa(r.seq) {
			continue
		}
		if f.Error != nil && f.Error.Code == constant.CodexInvalidRequest && strings.HasPrefix(f.Error.Message, constant.CodexInvalidIDPrefix) {
			return zero, native.ErrTargetChanged
		}
		if f.Error != nil && f.Error.Code == constant.CodexInvalidRequest && method == constant.CodexThreadResume &&
			f.Error.Message == constant.CodexWriterPrefix+p.ThreadID+constant.CodexWriterSuffix {
			return zero, native.ErrBusy
		}
		if f.Error != nil && f.Error.unsupported(method, p.Cursor) {
			return zero, native.ErrUnsupported
		}
		if f.Error != nil || f.Result == nil {
			return zero, native.ErrNative
		}
		return *f.Result, nil
	}
}

func isTurnEvent(method string) bool {
	switch method {
	case constant.CodexItemStarted, constant.CodexItemCompleted,
		constant.CodexAgentDelta, constant.CodexSummaryDelta,
		constant.CodexCommandDelta, constant.CodexModelRerouted,
		constant.CodexTurnCompleted:
		return true
	}
	return false
}

// 任何服务端交互请求都终止本次操作。保留原始请求 ID，绝不回显请求中的指令或路径。
func (r *rpc) decline(ctx context.Context, f frame) error {
	type rejection struct {
		Decision    string    `json:"decision,omitempty"`
		Permissions *struct{} `json:"permissions,omitempty"`
	}
	type failure struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	type replyBody struct {
		ID     sonic.NoCopyRawMessage `json:"id"`
		Result *rejection             `json:"result,omitempty"`
		Error  *failure               `json:"error,omitempty"`
	}
	reply := replyBody{ID: f.ID}
	switch f.Method {
	case constant.CodexCommandApproval, constant.CodexFileApproval:
		reply.Result = &rejection{Decision: constant.CodexDeclineCancel}
	case constant.CodexPermissionApproval:
		reply.Result = &rejection{Permissions: &struct{}{}}
	case constant.CodexLegacyExecApproval, constant.CodexLegacyPatchApproval:
		reply.Result = &rejection{Decision: constant.CodexDeclineAbort}
	default:
		reply.Error = &failure{Code: constant.CodexRequestUnsupported, Message: constant.CodexUnsupported}
	}
	data, err := sonic.Marshal(reply)
	if err != nil {
		return native.ErrNative
	}
	if err := r.write(ctx, data); err != nil {
		return err
	}
	return native.ErrApprovalRequired
}
