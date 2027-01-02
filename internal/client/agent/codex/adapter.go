// Package codex 通过 app-server 访问原生会话，支持桌面端排队与独立执行。
package codex

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type adapter struct {
	binary string
	launch func(context.Context, string) error
}

func (a *adapter) SessionRoot() string { return sessionRoot() }

func sessionRoot() string {
	root := os.Getenv(constant.AgentCodexHome)
	if root == constant.EmptyString {
		home, err := os.UserHomeDir()
		if err != nil {
			return constant.EmptyString
		}
		root = filepath.Join(home, constant.AgentCodexDir)
	}
	return filepath.Join(root, constant.AgentCodexSessions)
}

func New(binary string) native.Adapter { return &adapter{binary: binary} }

// 0.180 系列已实测 paginated / full、恢复、命名和归档。旧版本无 includeTurns 回退。
var versionPattern = regexp.MustCompile(constant.CodexVersionExpression)

func protocolVersion(agent string) string {
	parts := versionPattern.FindStringSubmatch(agent)
	if parts == nil {
		return constant.EmptyString
	}
	return parts[constant.CodexVersionCapture]
}

func (r *rpc) writable() bool {
	parts := strings.SplitN(r.version, constant.ClientVersionSeparator, constant.CodexVersionComponents)
	minor, err := strconv.Atoi(parts[constant.CodexMinorIndex])
	return r.provider != constant.EmptyString && err == nil && parts[constant.CodexMajorIndex] == constant.CodexKnownMajor && minor >= constant.CodexKnownMinor
}

type thread struct {
	Path        string                 `json:"path"`
	ID          string                 `json:"id"`
	CWD         string                 `json:"cwd"`
	Name        string                 `json:"name"`
	UpdatedAt   int64                  `json:"updatedAt"`
	Source      sonic.NoCopyRawMessage `json:"source"`
	Parent      string                 `json:"parentThreadId"`
	Provider    string                 `json:"modelProvider"`
	Model       string                 `json:"model"`
	Effort      string                 `json:"reasoningEffort"`
	HistoryMode string                 `json:"historyMode"`
	Archived    bool                   `json:"archived"`
	Ephemeral   bool                   `json:"ephemeral"`
	Status      struct {
		Type string `json:"type"`
	} `json:"status"`
}

var sources = []string{constant.CodexSourceCLI, constant.CodexSourceVSCode, constant.CodexSourceAppServer}

func (t thread) visible() bool {
	var source string
	internal := t.Archived || t.Ephemeral || t.Parent != constant.EmptyString
	return !internal && sonic.Unmarshal(t.Source, &source) == nil && slices.Contains(sources, source)
}

func (t thread) canWrite(provider string) error {
	if t.Status.Type == constant.CodexThreadActive {
		return native.ErrBusy
	}
	if t.Provider != provider || (t.Status.Type != constant.CodexThreadIdle && t.Status.Type != constant.CodexThreadUnloaded) {
		return native.ErrUnsupported
	}
	return nil
}

func (a *adapter) Scan(ctx context.Context, cwd string) (native.Snapshot, error) {
	return a.ScanKnown(ctx, cwd, native.Snapshot{})
}

func (a *adapter) ScanKnown(ctx context.Context, cwd string, prior native.Snapshot) (native.Snapshot, error) {
	if a.binary == constant.EmptyString {
		return native.Snapshot{Status: enum.AgentStatusMissing}, nil
	}
	r, err := open(ctx, a.binary, cmp.Or(cwd, constant.CodexFallbackCWD))
	if err != nil {
		return native.Snapshot{}, err
	}
	defer r.close()
	snapshot := native.Snapshot{
		Status: enum.AgentStatusReady, Binary: a.binary, Version: r.version,
		Capabilities: []string{enum.AgentActionHistory},
	}
	write := r.writable()
	if write {
		snapshot.Capabilities = append(snapshot.Capabilities,
			enum.AgentActionCreate, enum.AgentActionSend, enum.AgentActionRename, enum.AgentActionArchive)
	}
	err = r.list(ctx, constant.EmptyString, func(t thread) { t.addTo(&snapshot, write, r.provider) })
	if err != nil || snapshot.Skipped > constant.ClientEmptyList && len(snapshot.Sessions) == constant.ClientEmptyList {
		return native.Snapshot{Status: enum.AgentStatusDegraded, Skipped: snapshot.Skipped}, err
	}
	sameBinary := prior.Binary == a.binary && prior.Version == r.version
	if sameBinary && slices.Equal(prior.Capabilities, snapshot.Capabilities) {
		snapshot.Models, snapshot.ModelSelection = prior.Models, prior.ModelSelection
		return snapshot, nil
	}
	supported, err := r.probeTurns(ctx, snapshot.Sessions)
	if err != nil {
		return native.Snapshot{Status: enum.AgentStatusDegraded, Skipped: snapshot.Skipped}, err
	}
	if !supported {
		snapshot.Capabilities = slices.DeleteFunc(snapshot.Capabilities, requiresTurns)
		for i := range snapshot.Sessions {
			session := &snapshot.Sessions[i]
			session.Capabilities = slices.DeleteFunc(session.Capabilities, requiresTurns)
		}
	} else if write {
		// 枚举异常时发布空模型表，保留已验证的历史能力。
		models, err := r.models(ctx)
		if ctx.Err() != nil || errors.Is(err, native.ErrApprovalRequired) {
			return native.Snapshot{}, cmp.Or(ctx.Err(), err)
		}
		snapshot.ModelSelection = !errors.Is(err, native.ErrUnsupported)
		snapshot.Models = models
	}
	return snapshot, nil
}

func (t thread) addTo(snapshot *native.Snapshot, write bool, provider string) {
	if !t.visible() {
		return
	}
	if strings.TrimSpace(t.ID) == constant.EmptyString || !filepath.IsAbs(t.CWD) || t.UpdatedAt <= constant.CodexEpochSeconds {
		snapshot.Skipped++
		return
	}
	capabilities := []string{enum.AgentActionHistory}
	if !write && t.HistoryMode != constant.CodexPaginated {
		capabilities = []string{}
	}
	if write && t.canWrite(provider) == nil {
		capabilities = append(capabilities, enum.AgentActionSend, enum.AgentActionRename, enum.AgentActionArchive)
	}
	session := native.Session{
		ID: t.ID, CWD: t.CWD, Title: t.Name, UpdatedAt: time.Unix(t.UpdatedAt, constant.CodexNoNanoseconds).UTC(),
		Busy: t.Status.Type == constant.CodexThreadActive, Capabilities: capabilities,
	}
	// thread/list 返回线程配置。只按线程自身的提供方绑定，缺失的档位留给用户确认。
	if strings.TrimSpace(t.Provider) != constant.EmptyString && strings.TrimSpace(t.Model) != constant.EmptyString {
		session.ModelKey = native.ModelKey(enum.AgentHarnessCodex, t.Provider, t.Model)
		if slices.Contains(strings.Fields(constant.CodexEffortOrder), t.Effort) {
			session.Effort = t.Effort
		}
	}
	snapshot.Sessions = append(snapshot.Sessions, session)
}

func requiresTurns(action string) bool {
	return action == enum.AgentActionHistory || action == enum.AgentActionCreate || action == enum.AgentActionSend
}

// 每轮扫描重新探测，不跨程序版本缓存能力。空目录用固定非法 ID 区分方法存在与未知方法。
func (r *rpc) probeTurns(ctx context.Context, sessions []native.Session) (bool, error) {
	id := constant.CodexProbeThreadID
	for _, session := range sessions {
		if slices.Contains(session.Capabilities, enum.AgentActionHistory) {
			id = session.ID
			break
		}
	}
	result, err := r.call(ctx, constant.CodexTurnsList, parameters{ThreadID: id, ItemsView: constant.CodexThreadUnloaded, Limit: constant.CodexLatestTurnLimit})
	if id == constant.CodexProbeThreadID && errors.Is(err, native.ErrTargetChanged) {
		return true, nil
	}
	if errors.Is(err, native.ErrUnsupported) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var turns []turn
	if sonic.Unmarshal(result.Data, &turns) != nil || turns == nil {
		return false, native.ErrNative
	}
	return len(turns) == constant.ClientEmptyList || len(turns) == constant.CodexLatestTurnLimit &&
		turns[constant.CodexFirstTurn].ItemsView == constant.CodexThreadUnloaded && len(turns[constant.CodexFirstTurn].Items) == constant.ClientEmptyList, nil
}

// 显式向所有提供方查询活动线程。单个目标也沿用同一筛选，避免 thread/read 读到已归档的线程。
func (r *rpc) list(ctx context.Context, id string, visit func(thread)) error {
	p := parameters{ModelProviders: &[]string{}, Archived: new(bool), SourceKinds: sources}
	if id != constant.EmptyString {
		p.IncludedIDs = []string{id}
	}
	seen := map[string]bool{}
	for range constant.CodexMaxCursorPages {
		result, err := r.call(ctx, constant.CodexThreadList, p)
		if err != nil {
			return err
		}
		var page []thread
		if sonic.Unmarshal(result.Data, &page) != nil || page == nil {
			return native.ErrUnsupported
		}
		for _, t := range page {
			if id == constant.EmptyString || t.ID == id {
				visit(t)
			}
		}
		if result.Next == constant.EmptyString {
			return nil
		}
		if seen[result.Next] {
			return native.ErrNative
		}
		seen[result.Next] = true
		p.Cursor = result.Next
	}
	return native.ErrOutputLimit
}

func (r *rpc) verify(t thread, target native.Target, action string) error {
	if !t.visible() || t.ID == constant.EmptyString || t.ID != target.NativeID {
		return native.ErrTargetChanged
	}
	if !filepath.IsAbs(t.CWD) || (t.CWD != target.CWD && t.CWD != target.RecordedCWD) {
		return native.ErrTargetChanged
	}
	if action == enum.AgentActionHistory {
		if !r.writable() && t.HistoryMode != constant.CodexPaginated {
			return native.ErrUnsupported
		}
		return nil
	}
	if target.Model != nil && t.Provider != target.Model.Provider {
		return native.ErrTargetChanged
	}
	return t.canWrite(r.provider)
}

func (r *rpc) active(ctx context.Context, target native.Target, action string) error {
	var current thread
	var count int
	err := r.list(ctx, target.NativeID, func(t thread) { current = t; count++ })
	if err != nil {
		return err
	}
	if count != constant.CodexUniqueThread {
		return native.ErrTargetChanged
	}
	if err := r.verify(current, target, action); err != nil {
		return err
	}
	if action == enum.AgentActionHistory || current.Path == constant.EmptyString {
		return nil
	}
	return r.checkExternalTurn(ctx, current)
}

func (a *adapter) launcher(ctx context.Context, target native.Target, action string) func(context.Context, string) error {
	if action != enum.AgentActionSend && (action != enum.AgentActionCreate || target.Model != nil) {
		return nil
	}
	if a.launch != nil {
		return a.launch
	}
	return DesktopLauncher(ctx, target.Binary)
}

func (a *adapter) Run(ctx context.Context, target native.Target, in wire.TaskInput, emit func(wire.Event) error) error {
	if err := target.Check(in); err != nil {
		return err
	}
	if target.Harness != enum.AgentHarnessCodex {
		return native.ErrUnsupported
	}
	if path, err := filepath.EvalSymlinks(a.binary); err != nil || path != target.Binary {
		return native.ErrTargetChanged
	}
	cwd := target.CWD
	if target.DirInfo == nil {
		cwd = constant.CodexFallbackCWD
	}
	launch := a.launcher(ctx, target, in.Action)
	r, err := connect(
		ctx,
		target.Binary,
		cwd,
		launch != nil,
	)
	if err != nil {
		return err
	}
	defer r.close()
	if target.Model != nil && (!r.writable() || r.provider != target.Model.Provider) {
		return native.ErrTargetChanged
	}
	if in.Action != enum.AgentActionHistory && !r.writable() {
		return native.ErrUnsupported
	}
	if launch != nil && r.queueSupported {
		compatible, err := r.canQueue(ctx, target)
		if err != nil {
			return err
		}
		if compatible {
			task := desktopTask{target: target, input: in, emit: emit}
			return task.run(ctx, r, launch)
		}
	}
	return r.independent(ctx, target, in, emit)
}

func (r *rpc) independent(ctx context.Context, target native.Target, in wire.TaskInput, emit func(wire.Event) error) error {
	if in.Action != enum.AgentActionCreate {
		if err := r.active(ctx, target, in.Action); err != nil {
			return err
		}
	}
	var err error
	done := wire.Event{Type: enum.AgentEventDone, SessionID: in.SessionID}
	switch in.Action {
	case enum.AgentActionArchive:
		err = r.archive(ctx, target.NativeID)
	case enum.AgentActionRename:
		done.Title = in.Title
		err = r.rename(ctx, target, in.Title)
	case enum.AgentActionHistory:
		err = r.baseline(ctx, target, in, emit)
	case enum.AgentActionCreate, enum.AgentActionSend:
		record := target.RecordRoutedModel
		target.RecordRoutedModel = func(name string) {
			done.RoutedModel = name
			if record != nil {
				record(name)
			}
		}
		done.SessionID, err = r.generate(ctx, target, in, emit)
		done.Title = in.Title
	default:
		return native.ErrUnsupported
	}
	if err != nil {
		return cmp.Or(ctx.Err(), err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return emit(done)
}

func (r *rpc) rename(ctx context.Context, target native.Target, name string) error {
	p := parameters{ThreadID: target.NativeID, Name: name}
	if _, err := r.call(ctx, constant.CodexThreadName, p); err != nil {
		return err
	}
	result, err := r.call(ctx, constant.CodexThreadRead, parameters{ThreadID: target.NativeID})
	if err != nil {
		return err
	}
	if err := r.verify(result.Thread, target, enum.AgentActionRename); err != nil {
		return err
	}
	if result.Thread.Name != name {
		return native.ErrNative
	}
	return nil
}

func (r *rpc) archive(ctx context.Context, id string) error {
	if _, err := r.call(ctx, constant.CodexThreadArchive, parameters{ThreadID: id}); err != nil {
		return err
	}
	active := false
	if err := r.list(ctx, id, func(thread) { active = true }); err != nil {
		return err
	}
	if active {
		return native.ErrNative
	}
	return nil
}

func (r *rpc) create(ctx context.Context, target native.Target) (string, error) {
	result, err := r.call(ctx, constant.CodexThreadStart, parameters{CWD: target.CWD})
	if err != nil {
		return constant.EmptyString, err
	}
	target.NativeID = result.Thread.ID
	if err := r.verify(result.Thread, target, enum.AgentActionCreate); err != nil {
		return constant.EmptyString, err
	}
	if result.Provider != r.provider {
		if target.Model != nil {
			return constant.EmptyString, native.ErrTargetChanged
		}
		return constant.EmptyString, native.ErrUnsupported
	}
	return target.NativeID, nil
}

func (r *rpc) checkedModels(ctx context.Context, target native.Target) ([]native.Model, error) {
	models, err := r.models(ctx)
	if errors.Is(err, native.ErrApprovalRequired) {
		return nil, err
	}
	return models, target.CheckModel(models)
}

func (r *rpc) generate(ctx context.Context, target native.Target, in wire.TaskInput, emit func(wire.Event) error) (string, error) {
	sessionID := in.SessionID
	id := target.NativeID
	if in.Action == enum.AgentActionCreate {
		var err error
		id, err = r.create(ctx, target)
		if err != nil {
			return constant.EmptyString, err
		}
		sessionID = native.SessionID(in.Harness, in.WorkspaceID, id)
		if err := emit(wire.Event{Type: enum.AgentEventBound, SessionID: sessionID}); err != nil {
			return constant.EmptyString, err
		}
	} else if err := r.baseline(ctx, target, in, emit); err != nil {
		return constant.EmptyString, err
	}
	s := stream{threadID: id, cwd: target.CWD, emit: emit, record: target.RecordRoutedModel}
	if target.Model != nil {
		models, err := r.checkedModels(ctx, target)
		if err != nil {
			return constant.EmptyString, err
		}
		s.models = models
	}
	now := time.Now().UTC()
	if err := emit(wire.Event{Type: enum.AgentEventUser, MessageID: in.TaskID, Text: in.Text, CreatedAt: &now}); err != nil {
		return constant.EmptyString, err
	}
	// 回调受上行背压影响，真正提交前按原始目标再次核对目录和程序身份。
	if err := target.Check(in); err != nil {
		return constant.EmptyString, err
	}
	if err := s.startTurn(ctx, r, target, in); err != nil {
		return constant.EmptyString, err
	}
	if in.Title != constant.EmptyString {
		target.NativeID = id
		if err := r.rename(ctx, target, in.Title); err != nil {
			return constant.EmptyString, err
		}
	}
	return sessionID, nil
}
