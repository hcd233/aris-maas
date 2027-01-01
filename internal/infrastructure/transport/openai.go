package transport

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/samber/lo"

	proxyutil "github.com/hcd233/aris-maas/internal/application/llmproxy/util"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/inflight"
	"github.com/hcd233/aris-maas/internal/common/model"
	"github.com/hcd233/aris-maas/internal/domain/llmproxy/vo"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/logger"

	usecase "github.com/hcd233/aris-maas/internal/application/llmproxy/usecase"
)

type openAIProxy struct {
	tracker *inflight.Tracker
	guard   *EndpointGuard
}

var _ usecase.OpenAIProxyPort = (*openAIProxy)(nil)

func NewOpenAIProxy(tracker *inflight.Tracker, guard *EndpointGuard) usecase.OpenAIProxyPort {
	return &openAIProxy{tracker: tracker, guard: guard}
}

func (p *openAIProxy) ForwardChatCompletion(ctx context.Context, ep vo.UpstreamEndpoint, body []byte) (*dto.OpenAIChatCompletion, error) {
	log := logger.WithCtx(ctx)

	resp, err := p.doUpstreamRequest(ctx, ep, body, constant.UpstreamPathOpenAIChatCompletions)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // ensure body closed on return

	respBody, err := readLimitedUpstreamBody(resp.Body)
	if err != nil {
		log.Error("[OpenAIProxy] Read upstream response error", logger.ErrorFields(err)...)
		return nil, &model.UpstreamConnectionError{Cause: err}
	}

	completion := &dto.OpenAIChatCompletion{}
	if err := sonic.Unmarshal(respBody, completion); err != nil {
		log.Warn("[OpenAIProxy] Unmarshal upstream response error", logger.ErrorFields(err)...)
		return nil, &model.UpstreamConnectionError{Cause: err}
	}

	return completion, nil
}

func (p *openAIProxy) OpenChatCompletionStream(ctx context.Context, ep vo.UpstreamEndpoint, body []byte) (io.ReadCloser, error) {
	resp, err := p.doUpstreamRequest(ctx, ep, body, constant.UpstreamPathOpenAIChatCompletions)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (p *openAIProxy) ReadChatCompletionStream(ctx context.Context, stream io.ReadCloser, onChunk func(*dto.OpenAIChatCompletionChunk) error) (*dto.OpenAIChatCompletion, error) {
	log := logger.WithCtx(ctx)
	defer func() { _ = stream.Close() }() //nolint:errcheck // ensure stream closed on return

	agg := proxyutil.NewChatCompletionStreamAggregator()
	source := &io.LimitedReader{R: stream}
	reader := bufio.NewReader(source)
	for {
		chunk, done, err := readChatEvent(reader, source)
		// 错误帧仅聚合其中的用量，不向下游透传错误正文。
		agg.Add(chunk)
		if done || err != nil {
			completion := agg.Completion()
			if done || errors.Is(err, io.EOF) {
				completion, err = finishChatStream(completion, done)
			} else {
				log.Warn("[OpenAIProxy] Read upstream sse error", logger.ErrorFields(err)...)
				err = &model.UpstreamConnectionError{Cause: err}
			}
			// HTTP 读取成功也可能发生协议截断或解码错误。下游写入失败不会进入此分支。
			if body, ok := stream.(*leaseBoundBody); ok && ctx.Err() == nil &&
				!errors.Is(err, context.Canceled) && IsCircuitError(err) {
				body.lease.Fail()
			}
			return completion, err
		}
		if err := onChunk(chunk); err != nil {
			log.Warn("[OpenAIProxy] OnChunk callback error", logger.ErrorFields(err)...)
			return agg.Completion(), err
		}
	}
}

// readChatLine 用固定大小的分片检查剩余额度，避免等待换行时无限扩容。
func readChatLine(reader *bufio.Reader, source *io.LimitedReader) ([]byte, error) {
	var line []byte
	var keep bool
	for {
		part, err := reader.ReadSlice('\n')
		if source.N == 0 && reader.Buffered() == 0 {
			return nil, ierr.New(ierr.ErrProxyRequest, "upstream chat event too large")
		}
		if len(line) == 0 {
			if !errors.Is(err, bufio.ErrBufferFull) {
				return part, err
			}
			// 注释和未知字段只需首段识别，后续分片只计入额度。
			field, _, _ := bytes.Cut(part, []byte(":"))
			keep = string(field) == constant.SSEDataField || string(field) == constant.SSEEventField
			line = bytes.Clone(part)
		} else if keep {
			line = append(line, part...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

// readChatEvent 在事件边界合并 data，避免 event: error 出现在 data 后时提前转发正文。
func readChatEvent(reader *bufio.Reader, source *io.LimitedReader) (chunk *dto.OpenAIChatCompletionChunk, done bool, err error) {
	var payload strings.Builder
	// 只多读一个字节判断超限。扣除上一事件预读的内容，避免 ReadSlice 在超限后继续等换行。
	source.N = constant.MaxUpstreamResponseBytes + 1 - int64(reader.Buffered())
	for {
		raw, err := readChatLine(reader, source)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, false, err
		}
		line := bytes.TrimRight(raw, constant.NewlineCRLF)
		field, data, _ := bytes.Cut(line, []byte(":"))
		switch string(field) {
		case constant.SSEEventField:
			if string(bytes.TrimSpace(data)) == constant.SSEErrorEvent {
				usage := readChatErrorUsage(reader, &payload)
				return &dto.OpenAIChatCompletionChunk{Usage: usage}, false, ierr.New(ierr.ErrProxyRequest, "upstream chat error event")
			}
		case constant.SSEDataField:
			// 标记本身即为终态，不能等空行或上游关闭长连接。
			if payload.Len() == 0 && string(bytes.TrimSpace(data)) == constant.SSEDoneSignal {
				return nil, true, nil
			}
			payload.Write(data)
			payload.WriteByte('\n')
		}
		if len(line) == 0 || err != nil {
			if body := strings.TrimSpace(payload.String()); body != "" {
				chunk, decodeErr := decodeChatChunk(body)
				return chunk, false, decodeErr
			}
			if err != nil {
				return nil, false, err
			}
			payload.Reset()
			source.N = constant.MaxUpstreamResponseBytes + 1 - int64(reader.Buffered())
		}
	}
}

type chatErrorFrame struct {
	Usage *dto.OpenAICompletionUsage `json:"usage"`
}

// readChatErrorUsage 将错误标记前后的 data 合并，读取上限覆盖整个错误正文。
func readChatErrorUsage(reader *bufio.Reader, payload *strings.Builder) *dto.OpenAICompletionUsage {
	remaining := constant.MaxUpstreamErrorBodyBytes - int64(payload.Len())
	if remaining < 0 {
		return nil
	}
	scanner := bufio.NewScanner(io.LimitReader(reader, remaining))
	scanner.Buffer(nil, int(constant.MaxUpstreamErrorBodyBytes))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			break
		}
		if data, ok := strings.CutPrefix(line, constant.SSEDataField+":"); ok {
			payload.WriteString(data)
			payload.WriteByte('\n')
		}
	}
	var frame chatErrorFrame
	if scanner.Err() != nil || sonic.UnmarshalString(payload.String(), &frame) != nil {
		return nil
	}
	return frame.Usage
}

// 部分兼容上游只发 finish_reason。等到 EOF 再核对所有选项，以保留后置 usage。
func finishChatStream(c *dto.OpenAIChatCompletion, done bool) (*dto.OpenAIChatCompletion, error) {
	if len(c.Choices) == 0 {
		return c, &model.UpstreamConnectionError{Cause: io.ErrUnexpectedEOF}
	}
	for _, choice := range c.Choices {
		if choice.Index >= len(c.Choices) || (!done && choice.FinishReason == "") {
			return c, &model.UpstreamConnectionError{Cause: io.ErrUnexpectedEOF}
		}
	}
	return c, nil
}

type chatStreamFrame struct {
	dto.OpenAIChatCompletionChunk
	Error sonic.NoCopyRawMessage `json:"error"`
}

func decodeChatChunk(payload string) (*dto.OpenAIChatCompletionChunk, error) {
	var frame chatStreamFrame
	if err := sonic.UnmarshalString(payload, &frame); err != nil {
		return nil, ierr.New(ierr.ErrDTOUnmarshal, "invalid upstream chat chunk")
	}
	if len(frame.Error) > 0 && string(bytes.TrimSpace(frame.Error)) != constant.NullJSONLiteral {
		return &dto.OpenAIChatCompletionChunk{Usage: frame.Usage}, ierr.New(ierr.ErrProxyRequest, "upstream chat error")
	}
	for _, choice := range frame.Choices {
		if choice == nil || choice.Index < 0 {
			return nil, ierr.New(ierr.ErrDTOUnmarshal, "invalid upstream chat choice")
		}
		if lo.FromPtr(choice.FinishReason) == constant.SSEErrorEvent {
			return &dto.OpenAIChatCompletionChunk{Usage: frame.Usage}, ierr.New(ierr.ErrProxyRequest, "upstream chat finish error")
		}
		if choice.Delta == nil && lo.FromPtr(choice.FinishReason) != "" {
			choice.Delta = &dto.OpenAIChatCompletionChunkDelta{}
		}
		if choice.Delta == nil || slices.Contains(choice.Delta.ToolCalls, nil) {
			return nil, ierr.New(ierr.ErrDTOUnmarshal, "invalid upstream chat delta")
		}
	}
	return &frame.OpenAIChatCompletionChunk, nil
}

// doUpstreamRequest 构建并发送上游 HTTP 请求：先过容错守卫（熔断/信号量），再对可重试错误自动重试。
// ctx 融合 drain 广播：优雅退出 soft deadline 到达时取消上游连接，
// 使阻塞的 SSE 读循环返回 context canceled（礼貌断流的前半段）。
// bulkhead 槽位与熔断上报绑定到返回 body 的 Close（见 BindLease）：
// 流式响应在整个消费阶段占用并发槽；body 读错误（非 EOF）经租约翻转
// 计入熔断失败，上游半死（断流）因此能触发熔断。
// drain 派生 ctx 的 cancel 同样绑定 body 的 Close（见 drainCancelBody）：
// 请求 ctx 不随请求结束而 Done，不绑定则每个请求泄漏一个守护 goroutine。
func (p *openAIProxy) doUpstreamRequest(ctx context.Context, ep vo.UpstreamEndpoint, body []byte, pathSuffix string) (*http.Response, error) {
	ctx, cancelDrain := p.tracker.CancelOnDrain(ctx)
	lease, err := p.guard.Allow(ctx, ep)
	if err != nil {
		cancelDrain()
		return nil, err
	}

	// 以当前端点为作用域准备重试数据：OAuth 改写后的最终 JSON + 压缩结果。
	// 同端点重试复用该结果；切换端点由上层重新调用本方法，重新匹配与准备。
	plan, codexCacheKey, err := p.buildRequestPlan(ctx, ep, body, pathSuffix)
	if err != nil {
		lease.Done(true)
		cancelDrain()
		return nil, err
	}

	sendFn := func(attempt int) (*http.Response, error) {
		return p.sendUpstreamRequestOnce(ctx, ep, plan, codexCacheKey, attempt)
	}
	resp, err := SendUpstreamWithRetryIf(ctx, constant.ModuleOpenAIProxy, retryableFor(ep), sendFn, upstreamFields(ctx, ep, pathSuffix)...)
	if err != nil || resp == nil {
		// 未拿到响应体：立即结束租约并上报结果
		lease.Done(!IsCircuitError(err))
		cancelDrain()
		return resp, err
	}
	// 响应头已到达；成功与否延迟到 body 消费完成时判定上报
	// 租约放在最外层，供 Chat 流解析器在 Close 前上报协议截断。
	resp.Body = newDrainCancelBody(resp.Body, cancelDrain)
	resp.Body = p.guard.BindLease(resp.Body, lease, true)
	return resp, nil
}

// buildRequestPlan 构造端点作用域的重试发送数据，返回 Codex OAuth 派生缓存键。
// OAuth 改写必须先于压缩：压缩对象是实际发往上游的最终字节。
func (p *openAIProxy) buildRequestPlan(ctx context.Context, ep vo.UpstreamEndpoint, body []byte, pathSuffix string) (*upstreamRequestPlan, string, error) {
	log := logger.WithCtx(ctx)

	upstreamURL := strings.TrimRight(ep.BaseURL, "/") + pathSuffix
	finalBody := body
	var codexCacheKey string
	// OAuth 订阅端点：强制 store=false/stream=true 并清理上游不接受的字段（构造请求前改写）
	if ep.AuthType == enum.EndpointAuthOAuthOpenAI {
		transformed, cacheKey, terr := transformCodexOAuthBody(body, ep)
		if terr != nil {
			log.Error("[OpenAIProxy] OAuth body transform error", logger.ErrorFields(terr)...)
			return nil, "", terr
		}
		finalBody, codexCacheKey = transformed, cacheKey
	}

	compressed := prepareRequestCompression(ctx, RequestCompressionCandidate{
		TargetURL:        upstreamURL,
		Operation:        pathSuffix,
		Method:           http.MethodPost,
		ExistingEncoding: passthroughContentEncoding(ctx),
		Body:             finalBody,
	})
	return &upstreamRequestPlan{
		Operation: pathSuffix,
		URL:       upstreamURL,
		JSONBody:  finalBody,
		SendBody:  compressed.Body,
		Compression: upstreamCompressionSummary{
			Encoding:       compressed.Encoding,
			OriginalBytes:  compressed.OriginalBytes,
			SentBytes:      len(compressed.Body),
			EncodeDuration: compressed.EncodeDuration,
			SkipReason:     compressed.SkipReason,
		},
	}, codexCacheKey, nil
}

// sendUpstreamRequestOnce 执行单次上游 HTTP 请求发送（不含重试逻辑）。
// 每次重试都基于 plan 重建独立的 http.Request 与可重放 Body/GetBody，长度与发送字节一致。
func (p *openAIProxy) sendUpstreamRequestOnce(ctx context.Context, ep vo.UpstreamEndpoint, plan *upstreamRequestPlan, codexCacheKey string, attempt int) (*http.Response, error) {
	log := logger.WithCtx(ctx)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, plan.URL, bytes.NewReader(plan.SendBody))
	if err != nil {
		log.Error("[OpenAIProxy] New request error", logger.ErrorFields(err)...)
		return nil, ierr.Wrap(ierr.ErrProxyRequest, err, "create request")
	}

	// 透传客户端请求头
	applyPassthroughRequestHeaders(ctx, req.Header)
	// 压缩后长度与透传头可能冲突，统一由 ContentLength 表达
	req.Header.Del(constant.HTTPHeaderContentLength)

	req.Header.Set(constant.HTTPHeaderContentType, constant.HTTPContentTypeJSON)
	if ep.AuthType == enum.EndpointAuthOAuthOpenAI {
		// OAuth 分支：Authorization 覆盖 + chatgpt-account-id/originator/UA/accept
		applyOpenAIOAuthUpstream(req.Header, ep, codexCacheKey)
	} else {
		req.Header.Set(constant.HTTPHeaderAuthorization, constant.HTTPAuthBearerPrefix+ep.APIKey)
	}
	// 仅在实际采用新编码时覆盖 Content-Encoding；否则保留透传语义
	if plan.Compression.Encoding != "" {
		req.Header.Set(constant.HTTPHeaderContentEncoding, plan.Compression.Encoding)
	}

	return sendUpstreamHTTP(ctx, constant.ModuleOpenAIProxy, plan.Operation, ep, attempt, req, plan.JSONBody, plan.Compression)
}

func (p *openAIProxy) ForwardCreateResponse(ctx context.Context, ep vo.UpstreamEndpoint, body []byte) ([]byte, error) {
	log := logger.WithCtx(ctx)

	resp, err := p.doUpstreamRequest(ctx, ep, body, constant.UpstreamPathOpenAIResponses)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // ensure body closed on return

	respBody, err := readLimitedUpstreamBody(resp.Body)
	if err != nil {
		log.Error("[OpenAIProxy] Read response api upstream response error", logger.ErrorFields(err)...)
		return nil, &model.UpstreamConnectionError{Cause: err}
	}

	return respBody, nil
}

func (p *openAIProxy) OpenCreateResponseStream(ctx context.Context, ep vo.UpstreamEndpoint, body []byte) (io.ReadCloser, error) {
	resp, err := p.doUpstreamRequest(ctx, ep, body, constant.UpstreamPathOpenAIResponses)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// ForwardCreateDecision 转发 OpenAI Decision API 请求（unary，仅 /decisions）。
func (p *openAIProxy) ForwardCreateDecision(ctx context.Context, ep vo.UpstreamEndpoint, body []byte) ([]byte, error) {
	log := logger.WithCtx(ctx)

	resp, err := p.doUpstreamRequest(ctx, ep, body, constant.UpstreamPathOpenAIDecisions)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // ensure body closed on return

	respBody, err := readLimitedUpstreamBody(resp.Body)
	if err != nil {
		log.Error("[OpenAIProxy] Read decision upstream response error", logger.ErrorFields(err)...)
		return nil, &model.UpstreamConnectionError{Cause: err}
	}

	return respBody, nil
}

func (p *openAIProxy) ReadCreateResponseStream(ctx context.Context, stream io.ReadCloser, onEvent func(event string, data []byte) error) error {
	log := logger.WithCtx(ctx)
	defer func() { _ = stream.Close() }() //nolint:errcheck // ensure stream closed on return

	reader := bufio.NewReader(stream)
	var currentEvent string

	for {
		raw, readErr := reader.ReadString('\n')
		line := strings.TrimRight(raw, constant.NewlineCRLF)

		if line != "" {
			if strings.HasPrefix(line, constant.SSEEventPrefix) {
				currentEvent = line[len(constant.SSEEventPrefix):]
			} else if strings.HasPrefix(line, constant.SSEDataPrefix) {
				payload := line[len(constant.SSEDataPrefix):]
				if err := onEvent(currentEvent, []byte(payload)); err != nil {
					log.Warn("[OpenAIProxy] Response API onEvent callback error", logger.ErrorFields(err)...)
					return err
				}
				currentEvent = ""
			}
		}

		if readErr != nil {
			if readErr != io.EOF {
				log.Warn("[OpenAIProxy] Read response api upstream sse error", logger.ErrorFields(readErr)...)
				return &model.UpstreamConnectionError{Cause: readErr}
			}
			break
		}
	}

	return nil
}
