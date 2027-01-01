package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"math/rand/v2"
	"os"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/client/agent/pi"
	"github.com/hcd233/aris-maas/internal/client/api"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"golang.org/x/sync/errgroup"
)

// Run 为每个工具分别串行扫描和发布。鉴权失败时通知调度器停止本批次。
func (c *Catalog) Run(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)
	if c.input.Client != nil && c.input.Client.SupportsLive() {
		group.Go(func() error { return c.observe(ctx) })
	}
	for name, tool := range c.tools {
		if tool.granted != nil {
			group.Go(func() error {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-tool.granted.Revoked():
					c.mu.Lock()
					defer c.mu.Unlock()
					tool.invalidate()
					tool.isRevoked = true
					// 可能恰好处于写后等待；先按最后确认的修订撤下，冲突才等下次轮询。
					tool.waitPoll = constant.AgentNoPendingPoll
					c.revokeUnavailable(tool, nil, enum.AgentStatusMissing)
					tool.requestScan()
					return nil
				}
			})
		} else if c.input.Client != nil {
			ready := make(chan struct{})
			group.Go(func() error { return c.watchTool(ctx, name, tool, ready) })
			select {
			case <-ctx.Done():
				return group.Wait()
			case <-ready:
			}
		}
		group.Go(func() error { return c.runTool(ctx, tool) })
	}
	return group.Wait()
}

func (c *Catalog) runTool(ctx context.Context, tool *toolCatalog) error {
	tick := time.Tick(time.Minute)
	var periodic, changed bool
	var retry <-chan time.Time
	for {
		err := c.refresh(ctx, tool, tick, periodic, changed)
		periodic, changed = false, false
		if errors.Is(err, ierr.ErrUnauthorized) || errors.Is(err, ierr.ErrNoPermission) {
			return err
		}
		// 重试期间已收到重扫信号，立即开始新代次。
		if api.IsAgentRetryable(err) {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick:
			periodic = true
		case <-tool.wake:
		case <-tool.changes:
			// 内容观察独立唤醒；目录只在短时突发后合并更新，并补查落后于文件的原生索引。
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(constant.AgentWatchRescan):
			}
			select {
			case <-tool.changes:
			default:
			}
			changed = true
			retry = time.After(constant.AgentWatchRetry)
		case <-retry:
			retry = nil
			changed = true
		}
	}
}

func (c *Catalog) refresh(parent context.Context, tool *toolCatalog, tick <-chan time.Time, periodic, changed bool) error {
	c.mu.Lock()
	if parent.Err() != nil || tool.waitPoll != constant.AgentNoPendingPoll {
		// 首次扫描前的等待只可能来自注册版本表缺项或非法，写后等新版本本身不是故障。
		if parent.Err() == nil && tool.generation == constant.AgentInitialGeneration {
			c.updateSync(tool, ierr.ErrProxyResponse)
		}
		c.mu.Unlock()
		return parent.Err()
	}
	writing := make(map[string]native.Target, len(tool.active))
	for id, task := range tool.active {
		if task.action == enum.AgentActionCreate {
			if id == task.id {
				tool.pending = true
				c.mu.Unlock()
				return nil
			}
			writing[id] = native.Target{File: task.file}
		} else if task.action != enum.AgentActionHistory {
			writing[id] = tool.targets[id]
		}
	}
	tool.pending = false
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	tool.cancel = cancel
	tool.generation++
	// 先作废确认。发布失败、回执不确定或写入撤销本轮后，下次必须重传。
	previous := tool.confirmed
	tool.confirmed = constant.EmptyString
	name := tool.summary.Harness
	header := wire.ReportInput{
		BootID: c.input.BootID, Harness: name, Generation: tool.generation, BaseRevision: tool.revision,
		Parts: constant.AgentSinglePart, Capabilities: []string{}, Workspaces: []wire.Workspace{}, Sessions: []wire.Session{},
	}
	c.mu.Unlock()

	idx, pages, skipped := c.scan(ctx, header, writing, changed)
	c.mu.Lock()
	if ctx.Err() == nil {
		tool.skipped = skipped
		c.revokeUnavailable(tool, idx, pages[constant.AgentFirstPart].Status)
	}
	c.mu.Unlock()
	var err error
	if !periodic && !changed || idx == nil || idx.digest != previous {
		err = c.publish(
			ctx,
			pages,
			tick,
			tool,
		)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	tool.cancel = nil
	if ctx.Err() != nil {
		// 写入取消的是本轮清单，不能吞掉同时返回的认证失败。
		return err
	}
	c.updateSync(tool, err)
	if errors.Is(err, ierr.ErrResourceLocked) {
		tool.waitPoll = c.poll + constant.AgentPollStep
		return err
	}
	if err != nil || idx == nil {
		return err
	}
	// 写入开始和结束均会取消在途扫描。仍在写入时只保留原句柄及适配器核验过的回写。
	for id := range writing {
		if target, ok := tool.targets[id]; ok {
			idx.targets[id] = target
		} else {
			delete(idx.targets, id)
		}
	}
	tool.confirmed = idx.digest
	tool.published = header.Generation
	tool.installTargets(idx.targets)
	tool.models = idx.models
	c.updateSummary(tool, wire.Harness{
		Harness: name, Status: enum.AgentStatusReady, Version: idx.report.Version,
		Capabilities: idx.report.Capabilities, Parts: len(pages),
		WorkspaceCount: len(idx.report.Workspaces), SessionCount: len(idx.report.Sessions),
	})
	return nil
}

// 替换文件可能早于清单提交，早期事件使用的旧句柄已经失效。
func (tool *toolCatalog) installTargets(next map[string]native.Target) {
	for id, wake := range tool.observers {
		current, ok := next[id]
		previous := tool.targets[id]
		if !ok || current.FileInfo == nil || os.SameFile(current.FileInfo, previous.FileInfo) {
			continue
		}
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	tool.targets = next
}

// 以下状态转换均在 c.mu 内发生。就绪要等完整清单发布，停用则立即生效。
func (c *Catalog) revokeUnavailable(tool *toolCatalog, idx *localIndex, status string) {
	if idx == nil {
		// 工具不可用立即撤销本机执行能力，无需等待网络确认。
		summary := tool.summary
		if tool.granted != nil {
			summary = wire.Harness{Harness: summary.Harness}
			tool.targets = nil
			tool.confirmed = constant.EmptyString
		}
		summary.Status = status
		summary.Capabilities = []string{}
		c.updateSummary(tool, summary)
		tool.models = nil
	} else if len(idx.models) == constant.ClientEmptyList && (tool.models != nil || idx.models != nil) {
		// 枚举被撤销或已无可用模型时，网络确认前也不能继续使用旧表。
		tool.models = map[string]native.Model{}
		tool.published = constant.AgentInitialGeneration
	}
}

func (c *Catalog) updateSummary(tool *toolCatalog, summary wire.Harness) {
	previous := tool.summary.Status
	tool.summary = summary
	if previous == summary.Status {
		return
	}
	entry := LogEntry{Level: enum.AgentLogWarn, Tool: summary.Harness}
	switch summary.Status {
	case enum.AgentStatusMissing:
		entry.Event = enum.AgentLogToolMissing
	case enum.AgentStatusDegraded:
		entry.Event, entry.Skipped = enum.AgentLogToolDegraded, tool.skipped
	case enum.AgentStatusReady:
		entry.Level, entry.Event = enum.AgentLogInfo, enum.AgentLogToolReady
		entry.Workspaces, entry.Sessions, entry.Skipped = summary.WorkspaceCount, summary.SessionCount, tool.skipped
	}
	c.input.Events.Record(entry)
}

func (c *Catalog) updateSync(tool *toolCatalog, err error) {
	failed := err != nil
	if tool.hasSyncFailure == failed {
		return
	}
	tool.hasSyncFailure = failed
	entry := LogEntry{Level: enum.AgentLogInfo, Event: enum.AgentLogSyncRecovered, Tool: tool.summary.Harness}
	if failed {
		entry.Level, entry.Event, entry.Reason = enum.AgentLogWarn, enum.AgentLogSyncFailed, systemReason(err)
		entry.TraceID = api.TraceID(err)
	}
	c.input.Events.Record(entry)
}

type fileScanner interface {
	ScanFiles(context.Context, string, *pi.Index, map[string]native.Target) (native.Snapshot, error)
}

func (c *Catalog) scan(
	ctx context.Context,
	header wire.ReportInput,
	writing map[string]native.Target,
	changed bool,
) (*localIndex, []wire.ReportInput, int) {
	tool := c.tools[header.Harness]
	var adapter native.Adapter
	if tool.granted == nil {
		adapter = c.input.Discover(header.Harness)
	} else if tool.granted.GrantID() == tool.grantID {
		adapter = tool.granted
	}
	if adapter == nil {
		header.Status = enum.AgentStatusMissing
		return nil, []wire.ReportInput{header}, constant.AgentNoSkipped
	}
	cwd, start := c.startDir()
	var snapshot native.Snapshot
	var err error
	cached := tool.previous
	var same bool
	if changed && tool.binary != nil {
		info, statErr := os.Lstat(cached.Binary)
		same = statErr == nil && os.SameFile(info, tool.binary) && info.ModTime().Equal(tool.binary.ModTime()) && info.Size() == tool.binary.Size()
	}
	piScanner, piOK := adapter.(interface {
		RefreshFiles(context.Context, native.Snapshot, *pi.Index, map[string]native.Target) (native.Snapshot, error)
	})
	cxScanner, cxOK := adapter.(interface {
		ScanKnown(context.Context, string, native.Snapshot) (native.Snapshot, error)
	})
	if tool.granted != nil {
		snapshot, err = adapter.Scan(ctx, constant.EmptyString)
	} else if same && piOK {
		snapshot, err = piScanner.RefreshFiles(ctx, cached, &tool.files, writing)
	} else if same && cxOK {
		snapshot, err = cxScanner.ScanKnown(ctx, cwd, cached)
	} else if scanner, ok := adapter.(fileScanner); ok {
		// 每轮都重新发现适配器，文件缓存只随当前工具和启动批次生存。
		snapshot, err = scanner.ScanFiles(
			ctx,
			cwd,
			&c.tools[header.Harness].files,
			writing,
		)
	} else {
		snapshot, err = adapter.Scan(ctx, cwd)
	}
	lostGrant := tool.granted != nil && tool.granted.GrantID() != tool.grantID
	if lostGrant || err == nil && snapshot.Status == enum.AgentStatusMissing {
		header.Status = enum.AgentStatusMissing
		return nil, []wire.ReportInput{header}, constant.AgentNoSkipped
	}
	header.Status = enum.AgentStatusReady
	idx := &localIndex{
		pinnedDirs: tool.pinnedDirs,
		report:     header,
		writing:    writing,
		base: native.Target{
			Harness: header.Harness, MachineID: c.input.Registration.MachineID, Adapter: adapter, GrantID: tool.grantID,
			CWD: c.input.CWD, DirInfo: start,
		},
	}
	if err == nil && snapshot.Status == enum.AgentStatusReady && idx.build(ctx, snapshot) {
		if pages := idx.splitCatalog(); len(pages) > constant.ClientEmptyList {
			snapshot.Sessions = nil
			tool.previous, tool.binary = snapshot, idx.base.BinaryInfo
			return idx, pages, snapshot.Skipped
		}
	}
	header.Status = enum.AgentStatusDegraded
	return nil, []wire.ReportInput{header}, snapshot.Skipped
}

func (c *Catalog) publish(
	ctx context.Context,
	pages []wire.ReportInput,
	tick <-chan time.Time,
	tool *toolCatalog,
) error {
	delay := time.Second
	for i := constant.AgentFirstPart; i < len(pages); {
		if err := ctx.Err(); err != nil {
			return err
		}
		if tool.granted != nil && pages[i].Status == enum.AgentStatusReady && tool.granted.GrantID() != tool.grantID {
			return native.ErrTargetChanged
		}
		result, err := c.input.Report(ctx, pages[i])
		if api.IsAgentRetryable(err) {
			// 本页会原地重试，不能等 publish 返回才记录首次失败。
			c.mu.Lock()
			if ctx.Err() == nil {
				c.updateSync(tool, err)
			}
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick:
				return err
			case <-tool.wake:
				return err
			case <-time.After(delay - rand.N(delay/constant.AgentRetryJitterFactor)): //nolint:gosec // 仅用于网络退避抖动
				delay = min(delay*constant.AgentRetryMultiplier, constant.AgentRetryCeiling)
				continue
			}
		}
		if err != nil {
			return err
		}
		delay = time.Second
		if result.Generation != pages[i].Generation || result.NextPart <= i || result.NextPart > len(pages) {
			return ierr.ErrProxyResponse
		}
		if result.Committed != (result.NextPart == len(pages)) {
			return ierr.ErrProxyResponse
		}
		i = result.NextPart
	}
	return nil
}

// 按目录、会话、模型顺序逐条计实际 JSON 长度，避免反复编码持续增长的整页。
func (idx *localIndex) splitCatalog() []wire.ReportInput {
	in := idx.report
	dirs := len(in.Workspaces)
	sessions := dirs + len(in.Sessions)
	count := sessions + len(in.Models)
	sessionIndex := func(i int) int { return min(max(constant.AgentFirstItem, i-dirs), len(in.Sessions)) }
	page := func(start, end int) wire.ReportInput {
		p := in
		p.Workspaces = in.Workspaces[min(start, dirs):min(end, dirs)]
		p.Sessions = in.Sessions[sessionIndex(start):sessionIndex(end)]
		p.Models = in.Models[max(constant.AgentFirstItem, start-sessions):max(constant.AgentFirstItem, end-sessions)]
		return p
	}
	header := page(constant.AgentFirstItem, constant.AgentFirstItem)
	header.Part, header.Parts = constant.AgentMaxParts-constant.AgentPartIndexOffset, constant.AgentMaxParts
	raw, err := sonic.Marshal(header)
	if err != nil || len(raw) > constant.AgentMaxPageBytes {
		return nil
	}
	overhead := len(raw)
	if len(in.Models) != constant.ClientEmptyList {
		// models 在空页头中因 omitempty 缺席。
		overhead += constant.AgentModelsFieldBytes
	}
	// 复用逐项编码，摘要覆盖 boot、工具、版本、能力和目录、会话、模型各行，排除递增代次及分页边界。
	header.Generation = constant.AgentInitialGeneration
	raw, err = sonic.Marshal(header)
	if err != nil {
		return nil
	}
	digest := sha256.New()
	digest.Write(raw)
	pages := []wire.ReportInput{}
	start, size := constant.AgentFirstItem, overhead
	for i := range count {
		switch {
		case i < dirs:
			raw, err = sonic.Marshal(in.Workspaces[i])
		case i < sessions:
			raw, err = sonic.Marshal(in.Sessions[i-dirs])
		default:
			raw, err = sonic.Marshal(in.Models[i-sessions])
		}
		if err != nil || overhead+len(raw) > constant.AgentMaxPageBytes {
			return nil
		}
		digest.Write(raw)
		if i > start && i != dirs && i != sessions {
			size++
		}
		if size+len(raw) > constant.AgentMaxPageBytes {
			pages = append(pages, page(start, i))
			if len(pages) == constant.AgentMaxParts {
				return nil
			}
			start, size = i, overhead
		}
		size += len(raw)
	}
	pages = append(pages, page(start, count))
	var total int
	for i := range pages {
		pages[i].Part, pages[i].Parts = i, len(pages)
		encoded, err := sonic.Marshal(pages[i])
		total += len(encoded)
		if err != nil || len(encoded) > constant.AgentMaxPageBytes || total > constant.AgentMaxCatalogBytes {
			return nil
		}
	}
	idx.digest = string(digest.Sum(nil))
	return pages
}
