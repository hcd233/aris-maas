package agent

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/client/agent/pi"
	"github.com/hcd233/aris-maas/internal/client/api"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/samber/lo"
)

// CatalogInput 固定本批次身份。Discover 每次从启动时捕获的可信 PATH 探测，未安装时返回 nil。
type CatalogInput struct {
	Client       *api.AgentClient
	BootID       string
	Events       *EventLog
	CWD          string
	Registration wire.RegisterResult
	Discover     func(harness string) native.Adapter
	Granted      map[string]native.GrantedAdapter // 仅接受本机装配的适配器，不能来自远端或自动发现。
	Report       func(context.Context, wire.ReportInput) (wire.ReportResult, error)
}

type Catalog struct {
	input CatalogInput
	start os.FileInfo
	mu    sync.Mutex
	tools map[string]*toolCatalog
	poll  uint64
}

type catalogTask struct {
	id     string
	action string
	file   string
}

type toolCatalog struct {
	pinnedDirs     map[string]os.FileInfo // 只由当前工具的串行扫描访问，撤下会话不重置目录身份。
	granted        native.GrantedAdapter
	isRevoked      bool
	grantID        string
	changes        chan struct{}
	observers      map[string]chan struct{}
	previous       native.Snapshot
	binary         os.FileInfo
	files          pi.Index
	summary        wire.Harness
	skipped        int
	targets        map[string]native.Target
	models         map[string]native.Model // nil 表示不支持枚举，空表明确禁止生成。
	active         map[string]catalogTask
	pending        bool
	hasSyncFailure bool
	revision       int64
	generation     int64
	published      int64
	confirmed      string
	waitPoll       uint64
	cancel         context.CancelFunc
	wake           chan struct{}
}

func NewCatalog(in CatalogInput) *Catalog {
	c := &Catalog{input: in, tools: map[string]*toolCatalog{}}
	if path, err := filepath.EvalSymlinks(in.CWD); err == nil && filepath.IsAbs(path) {
		c.input.CWD = path
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			c.start = info
		}
	}
	for _, name := range wire.Harnesses() {
		revision, ok := in.Registration.CatalogRevisions[name]
		var granted native.GrantedAdapter
		var grantID string
		if wire.ResumeOnly(name) {
			granted = in.Granted[name]
			if granted == nil || !ok || revision < constant.AgentMinRevision || granted.Revoked() == nil {
				continue
			}
			grantID = granted.GrantID()
			if grantID == constant.EmptyString {
				continue
			}
		}
		tool := &toolCatalog{
			granted: granted, grantID: grantID,
			summary: wire.Harness{Harness: name},
			changes: make(chan struct{}, constant.AgentWakeBuffer), observers: map[string]chan struct{}{},
			revision: revision,
			active:   map[string]catalogTask{},
			wake:     make(chan struct{}, constant.AgentWakeBuffer),
		}
		if granted != nil {
			tool.pinnedDirs = map[string]os.FileInfo{}
		}
		if !ok || revision < constant.AgentMinRevision {
			tool.waitPoll = constant.AgentPollStep
		}
		c.tools[name] = tool
	}
	return c
}

// 启动目录只在启动时授权一次。原路径被替换后，重扫也不能授权新的目录。
func (c *Catalog) startDir() (cwd string, identity os.FileInfo) {
	path := c.input.CWD
	info, err := os.Lstat(path)
	if err != nil || c.start == nil || !info.IsDir() || !os.SameFile(info, c.start) {
		return constant.EmptyString, nil
	}
	return path, info
}

// Status 返回本地摘要，不含会话标题、原生 ID 或程序路径。
func (c *Catalog) Status(name string) wire.Harness {
	c.mu.Lock()
	defer c.mu.Unlock()
	tool := c.tools[name]
	if tool == nil {
		return wire.Harness{}
	}
	summary := tool.summary
	summary.Capabilities = slices.Clone(summary.Capabilities)
	return summary
}

// Skipped 返回本轮扫描跳过的损坏记录数，仅供本机状态查看。
func (c *Catalog) Skipped(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tool := c.tools[name]; tool != nil {
		return tool.skipped
	}
	return constant.AgentNoSkipped
}

// 目标和选择必须来自同一代本机快照，调用者持有目录锁。
func (t *toolCatalog) lookup(in wire.TaskInput) (native.Target, bool) {
	target, ok := t.targets[cmp.Or(in.SessionID, in.WorkspaceID)]
	generates := in.Action == enum.AgentActionSend || in.Action == enum.AgentActionCreate
	if !ok || generates && t.models != nil && len(t.models) == constant.ClientEmptyList {
		return native.Target{}, false
	}
	if in.ModelKey != constant.EmptyString {
		model, exists := t.models[in.ModelKey]
		if !exists {
			return native.Target{}, false
		}
		model.Option.Efforts = slices.Clone(model.Option.Efforts)
		target.Model, target.Effort = &model, in.Effort
	}
	return target, true
}

// Resolve 只在目标仍可执行时占用它。成功后调用方须在终态确认或失去租约时调用 Finish。
func (c *Catalog) Resolve(in wire.TaskInput) (native.Target, error) {
	c.mu.Lock()
	tool := c.tools[in.Harness]
	if tool == nil || tool.summary.Status != enum.AgentStatusReady {
		c.mu.Unlock()
		return native.Target{}, lo.Ternary(in.ModelKey != constant.EmptyString, native.ErrTargetChanged, native.ErrUnsupported)
	}
	lock := cmp.Or(in.SessionID, in.TaskID)
	if tool.active[lock].id != constant.EmptyString {
		c.mu.Unlock()
		return native.Target{}, native.ErrBusy
	}
	published := tool.published
	target, ok := tool.lookup(in)
	c.mu.Unlock()
	if !ok {
		return native.Target{}, native.ErrTargetChanged
	}
	if err := target.Check(in); err != nil {
		return native.Target{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	// 文件系统检查不持锁，期间若有发布，旧句柄已不再可信。
	if tool.summary.Status != enum.AgentStatusReady || tool.published != published {
		return native.Target{}, native.ErrTargetChanged
	}
	if tool.active[lock].id != constant.EmptyString {
		return native.Target{}, native.ErrBusy
	}
	tool.active[lock] = catalogTask{id: in.TaskID, action: in.Action}
	if in.Action != enum.AgentActionHistory {
		tool.invalidate()
	}
	if in.Harness == enum.AgentHarnessPi && in.Action == enum.AgentActionCreate {
		target.RecordCreate = func(path string) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if task := tool.active[lock]; task.id == in.TaskID {
				task.file = path
				tool.active[lock] = task
			}
		}
	}
	if target.FileInfo != nil && (in.Action == enum.AgentActionSend || in.Action == enum.AgentActionRename) {
		// 下一任务可能随触发重扫的同一轮 poll 到达。只接纳当前任务确认的同一文件。
		target.RecordWrite = func(saved os.FileInfo) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if tool.active[lock].id != in.TaskID {
				return
			}
			current := tool.targets[lock]
			if saved != nil && os.SameFile(current.FileInfo, saved) {
				current.FileInfo = saved
				tool.targets[lock] = current
			}
		}
	}
	target.Capabilities = slices.Clone(target.Capabilities)
	return target, nil
}

// 新建获得会话 ID 前不能判断哪些目标正在写入。绑定后只保护对应会话。
func (c *Catalog) bind(in wire.TaskInput, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	tool := c.tools[in.Harness]
	task := tool.active[in.TaskID]
	if task.id != in.TaskID || task.action != enum.AgentActionCreate || tool.active[id].id != constant.EmptyString {
		return native.ErrBusy
	}
	delete(tool.active, in.TaskID)
	tool.active[id] = task
	if tool.pending {
		tool.requestScan()
	}
	return nil
}

func (c *Catalog) Finish(in wire.TaskInput) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tool := c.tools[in.Harness]
	if tool == nil || in.TaskID == constant.EmptyString {
		return
	}
	key := in.SessionID
	if in.Action == enum.AgentActionCreate {
		key, _ = lo.FindKeyBy(tool.active, func(_ string, task catalogTask) bool { return task.id == in.TaskID })
	}
	if task := tool.active[key]; task.id != in.TaskID || task.action != in.Action {
		return
	}
	delete(tool.active, key)
	if tool.isRevoked {
		return
	}
	if in.Action != enum.AgentActionHistory {
		tool.invalidate()
		tool.waitPoll = c.poll + constant.AgentPollStep
		return
	}
	tool.requestScan()
}

func (t *toolCatalog) invalidate() {
	if t.cancel != nil {
		t.cancel()
	}
}

func (t *toolCatalog) requestScan() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// BeginPoll 只在首发新 pollId 前调用。同一 pollId 的重试必须复用返回值。
func (c *Catalog) BeginPoll() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.poll++
	return c.poll
}

// ApplyPoll 只接受最近一次完整轮询，阻止冲突或写入前发出的迟到回执触发重扫。
func (c *Catalog) ApplyPoll(token uint64, revisions map[string]int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if token == constant.AgentNoPendingPoll || token != c.poll {
		return
	}
	for name, tool := range c.tools {
		if tool.granted != nil {
			continue
		}
		if rev, ok := revisions[name]; !ok || rev < constant.AgentMinRevision || rev < tool.revision {
			// 版本表整批拒收，只标记本次回执本应解除等待的工具。
			for _, waiting := range c.tools {
				if waiting.waitPoll != constant.AgentNoPendingPoll && token >= waiting.waitPoll {
					c.updateSync(waiting, ierr.ErrProxyResponse)
				}
			}
			return
		}
	}
	for name, tool := range c.tools {
		rev, ok := revisions[name]
		// 混部旧副本缺少扩展工具的版本时，仅暂停该工具，不影响 Codex 和 Pi。
		if tool.granted != nil && (!ok || rev < tool.revision) {
			tool.invalidate()
			tool.waitPoll = token + constant.AgentPollStep
			c.revokeUnavailable(tool, nil, enum.AgentStatusDegraded)
			continue
		}
		if token < tool.waitPoll || tool.waitPoll == constant.AgentNoPendingPoll && tool.revision == rev {
			continue
		}
		tool.revision = rev
		tool.waitPoll = constant.AgentNoPendingPoll
		tool.invalidate()
		tool.requestScan()
	}
}

type localIndex struct {
	pinnedDirs map[string]os.FileInfo
	digest     string
	report     wire.ReportInput
	targets    map[string]native.Target
	models     map[string]native.Model
	writing    map[string]native.Target
	dirs       map[string]string
	base       native.Target
}

func (idx *localIndex) workspace(path string) string {
	if id, ok := idx.dirs[path]; ok {
		return id
	}
	if !filepath.IsAbs(path) || !utf8.ValidString(path) || strings.IndexByte(path, constant.AgentForbiddenPathByte) >= constant.ClientFirstIndex {
		return constant.EmptyString
	}
	target := idx.base
	if path != target.CWD {
		canonical, err := filepath.EvalSymlinks(path)
		target.CWD, target.DirInfo = filepath.Clean(path), nil
		if err == nil {
			target.CWD = canonical
			if info, err := os.Lstat(canonical); err == nil && info.IsDir() {
				target.DirInfo = info
			}
		}
	}
	if idx.pinnedDirs != nil {
		previous := idx.pinnedDirs[path]
		if target.DirInfo == nil || previous != nil && !os.SameFile(previous, target.DirInfo) {
			return constant.EmptyString
		}
		idx.pinnedDirs[path] = target.DirInfo
	}
	id := target.WorkspaceKey()
	idx.dirs[path] = id
	if _, ok := idx.targets[id]; ok {
		return id
	}
	idx.targets[id] = target
	idx.report.Workspaces = append(idx.report.Workspaces, wire.Workspace{
		WorkspaceID: id, Path: target.CWD, Available: target.DirInfo != nil,
	})
	return id
}

func (idx *localIndex) session(s native.Session) bool {
	if strings.TrimSpace(s.ID) == constant.EmptyString || s.UpdatedAt.IsZero() {
		return false
	}
	workspace := idx.workspace(s.CWD)
	if workspace == constant.EmptyString {
		return false
	}
	target := idx.targets[workspace]
	id := native.SessionID(target.Harness, workspace, s.ID)
	if _, dup := idx.targets[id]; dup {
		return false
	}
	target.NativeID = s.ID
	target.RecordedCWD = s.CWD
	_, writing := idx.writing[id]
	if writing {
		// 写入时禁用写权限；独立授权工具必须保留已经复核的读取权限，否则撤下整份清单。
		s.Busy = true
		if target.GrantID == constant.EmptyString {
			s.Capabilities = nil
		}
		s.ModelKey, s.Effort = constant.EmptyString, constant.EmptyString
	}
	target.Busy = s.Busy
	if target.Harness == enum.AgentHarnessPi {
		target.File, target.FileInfo = s.File, s.FileInfo
		if !writing && !target.CheckFile() {
			return false
		}
	}
	target.Capabilities = lo.Filter(idx.report.Capabilities, func(action string, _ int) bool {
		if action == enum.AgentActionCreate || !slices.Contains(s.Capabilities, action) {
			return false
		}
		return action == enum.AgentActionHistory || !target.Busy && target.DirInfo != nil
	})
	if target.GrantID != constant.EmptyString {
		if target.DirInfo == nil || !slices.Contains(target.Capabilities, enum.AgentActionHistory) {
			return false
		}
		s.ModelKey, s.Effort = constant.EmptyString, constant.EmptyString
	}
	idx.targets[id] = target
	title := strings.TrimSpace(s.Title)
	if !wire.ValidTitle(title) {
		title = constant.AgentUnnamedSessionPrefix + id[:constant.AgentTitleIDLength]
	}
	modelKey, effort := s.Selection()
	idx.report.Sessions = append(idx.report.Sessions, wire.Session{
		WorkspaceID: workspace, SessionID: id, Title: title, UpdatedAt: s.UpdatedAt.UTC(),
		Busy: s.Busy, Capabilities: target.Capabilities, ModelKey: modelKey, Effort: effort,
	})
	return true
}

// 模型表只有完整、无歧义时才可用。坏表与空表均保留读取历史的能力。
func (idx *localIndex) indexModels(snapshot native.Snapshot) {
	if !snapshot.ModelSelection {
		return
	}
	idx.report.ModelSelection = true
	idx.models = make(map[string]native.Model, len(snapshot.Models))
	for _, model := range snapshot.Models {
		if _, dup := idx.models[model.Option.Key]; dup || !model.Valid(idx.base.Harness) {
			clear(idx.models)
			idx.report.Models = nil
			return
		}
		model.Option.Efforts = slices.Clone(model.Option.Efforts)
		idx.models[model.Option.Key] = model
		idx.report.Models = append(idx.report.Models, model.Option)
	}
}

func (idx *localIndex) setBinary(snapshot native.Snapshot) bool {
	if snapshot.Binary == constant.EmptyString && idx.base.GrantID != constant.EmptyString {
		return true
	}
	if !filepath.IsAbs(snapshot.Binary) {
		return false
	}
	binary, err := filepath.EvalSymlinks(snapshot.Binary)
	if err != nil {
		return false
	}
	info, err := os.Lstat(binary)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&constant.ClientExecutableBits == constant.ClientNoPermissions {
		return false
	}
	idx.base.Binary, idx.base.BinaryInfo = binary, info
	return true
}

func (idx *localIndex) build(ctx context.Context, snapshot native.Snapshot) bool {
	if !idx.setBinary(snapshot) {
		return false
	}
	actions := []string{
		enum.AgentActionCreate, enum.AgentActionHistory, enum.AgentActionSend, enum.AgentActionRename, enum.AgentActionArchive,
	}
	if idx.base.GrantID != constant.EmptyString {
		if !slices.Contains(snapshot.Capabilities, enum.AgentActionHistory) {
			return false
		}
		actions = []string{enum.AgentActionHistory, enum.AgentActionSend}
	} else {
		idx.indexModels(snapshot)
	}
	idx.report.Capabilities = lo.Filter(actions, func(action string, _ int) bool {
		if idx.models != nil && len(idx.models) == constant.ClientEmptyList && (action == enum.AgentActionCreate || action == enum.AgentActionSend) {
			return false
		}
		return slices.Contains(snapshot.Capabilities, action)
	})
	idx.base.Capabilities = idx.report.Capabilities
	idx.report.Version = snapshot.Version
	idx.targets = map[string]native.Target{}
	idx.dirs = map[string]string{}
	// 启动目录不是额外授权的目录；仅从已授权会话派生其工作区。
	if idx.base.GrantID == constant.EmptyString && idx.workspace(idx.base.CWD) == constant.EmptyString {
		return false
	}
	for _, s := range snapshot.Sessions {
		if ctx.Err() != nil || !idx.session(s) {
			return false
		}
	}
	return true
}
