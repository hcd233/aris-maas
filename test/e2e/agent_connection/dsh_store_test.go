package agentconnection_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func TestAgentDSHStore(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newDispatch(t)
	dsh := catalogFixture(t)
	dsh.Harness, dsh.BaseRevision = "dsh", 0
	dsh.Capabilities = []string{"history", "send", "create"}
	dsh.Sessions[0].Capabilities = []string{"history", "send"}

	legacy := map[string]int64{"codex": 12, "pi": 0}
	reg, err := f.store.Register(ctx, f.device, f.reg)
	if err != nil || !maps.Equal(reg.CatalogRevisions, legacy) || !maps.Equal(f.poll(t, f.pollInput(0)).CatalogRevisions, legacy) {
		t.Fatal("v1 revision map changed", reg, err)
	}
	if _, err := f.store.Report(ctx, f.device, dsh); !errors.Is(err, ierr.ErrBadRequest) {
		t.Fatal("accepted dsh on v1", err)
	}
	offline := func() {
		t.Helper()
		if _, err := f.store.Offline(ctx, f.device, wire.OfflineInput{BootID: f.reg.BootID}); err != nil {
			t.Fatal(err)
		}
	}
	offline()
	f.reg.BootID, f.reg.ProtocolVersion = uuid.NewString(), 2
	revisions := map[string]int64{"codex": 12, "pi": 0, "dsh": 0}
	reg, err = f.store.Register(ctx, f.device, f.reg)
	if err != nil || !maps.Equal(reg.CatalogRevisions, revisions) {
		t.Fatal("v2 registration", reg, err)
	}
	f.catalog.BootID = f.reg.BootID
	f.publish(t)
	f.catalog.Harness, f.catalog.BaseRevision = "pi", 0
	f.publish(t)
	if machine := f.machine(t); len(machine.Harnesses) != 2 {
		t.Fatal("legacy v2 device must only show reported tools", machine)
	}

	dsh.BootID = f.reg.BootID
	f.catalog = dsh
	f.publish(t)
	f.send.Harness = "dsh"
	f.submit(t, f.send)
	poll := f.pollInput(1)
	for range 2 {
		got := f.poll(t, poll)
		if got.Task == nil || *got.Task != f.send || !maps.Equal(got.CatalogRevisions, revisions) ||
			len(got.Leases) != 1 || got.Leases[0].TaskID != f.send.TaskID || got.Leases[0].RemainingMs <= 0 {
			t.Fatal("dsh delivery or receipt", got)
		}
	}
	machine := f.machine(t)
	if len(machine.Harnesses) != 3 || len(machine.ActiveTasks) != 1 || machine.ActiveTasks[0].Harness != "dsh" {
		t.Fatal("tool or task summary misplaced", machine)
	}
	events := eventFixture(t).Events
	events[2] = wire.Event{
		Seq: 3, Type: "part", MessageID: "a1", Op: "append",
		Part: &wire.Part{ID: "a1", Type: "text", Text: "hello"},
	}
	if ack := f.ack(t, f.send.TaskID, events...); ack.State != "succeeded" {
		t.Fatal("unselected dsh text part", ack)
	}
	revisions["dsh"]++
	if got := f.poll(t, f.pollInput(0)); !maps.Equal(got.CatalogRevisions, revisions) {
		t.Fatal("write must only change dsh revision", got)
	}
	machine = f.machine(t)
	summary := machine.Harnesses[2]
	q := wire.CatalogQuery{MachineID: f.device.MachineID, Harness: "dsh", CatalogID: summary.CatalogID}
	if page, err := f.store.Catalog(ctx, f.owner, q); err != nil || len(page.Sessions) != 1 {
		t.Fatal(page, err)
	}
	live := wire.LiveQuery{
		MachineID: f.device.MachineID, Harness: "dsh", WorkspaceID: f.send.WorkspaceID, SessionID: f.send.SessionID,
	}
	reader, err := f.store.SubscribeLive(ctx, f.owner, live)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	offline()
	if machine := f.machine(t); machine.Online || len(machine.Harnesses)+len(machine.ActiveTasks) != 0 {
		t.Fatal("offline machine leaked state", machine)
	}
	checkHidden := func() {
		t.Helper()
		if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
			t.Error("DSH 断连或换批后仍可取得任务摘要")
		}
		if _, err := f.store.Read(ctx, f.owner, wire.StreamQuery{ID: f.send.TaskID}); err == nil {
			t.Error("DSH 断连或换批后仍可回放旧任务正文")
		}
		previous, _ := f.store.Latest(ctx, f.owner, wire.Target(live))
		if previous != nil {
			t.Error("DSH 断连或换批后仍可读取旧任务")
		}
		if _, err := f.store.Catalog(ctx, f.owner, q); err == nil {
			t.Error("old dsh catalog still readable")
		}
		if sub, err := f.store.SubscribeLive(ctx, f.owner, live); err == nil {
			sub.Close()
			t.Error("old dsh session still observable")
		}
		task := f.send
		task.TaskID = uuid.NewString()
		if _, err := f.store.Submit(ctx, f.owner, task); err == nil {
			t.Error("old dsh session accepted task")
		}
	}
	checkHidden()
	f.reg.BootID = uuid.NewString()
	reg, err = f.store.Register(ctx, f.device, f.reg)
	if err != nil || !maps.Equal(reg.CatalogRevisions, revisions) {
		t.Fatal("restart", reg, err)
	}
	checkHidden()
	if slices.ContainsFunc(f.machine(t).Harnesses, func(h wire.Harness) bool { return h.Harness == "dsh" }) {
		t.Fatal("dsh still advertised before authorization")
	}
	f.catalog.BootID, f.catalog.BaseRevision, f.catalog.Generation = f.reg.BootID, 1, 0
	f.publish(t)
	if machine := f.machine(t); len(machine.Harnesses) != 3 || machine.Harnesses[2].Status != "ready" {
		t.Fatal("new batch failed to publish dsh", machine)
	}
	if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
		t.Fatal("重新授权后旧任务回放重新可见")
	}
	// 先在本批次完成一次发送，避免旧批次校验掩盖本批次的目录撤权问题。
	f.send.TaskID = uuid.NewString()
	f.submit(t, f.send)
	if got := f.poll(t, f.pollInput(1)); got.Task == nil || *got.Task != f.send {
		t.Fatal(got)
	}
	f.ack(t, f.send.TaskID, events...)
	f.catalog.BaseRevision++
	if _, err := f.store.Read(ctx, f.owner, wire.StreamQuery{ID: f.send.TaskID}); err != nil {
		t.Fatal("当前会话回放失败", err)
	}
	sessions := f.catalog.Sessions
	f.catalog.Sessions = []wire.Session{}
	f.publish(t)
	checkHidden()
	f.catalog.Sessions = slices.Clone(sessions)
	f.catalog.Sessions[0].Capabilities = []string{}
	f.publish(t)
	checkHidden()
	f.catalog.Sessions = sessions
	f.publish(t)
	// 同时保留在途任务和排队任务，确认端点重连后旧回执和队列均不会重新交付。
	creating := f.send
	creating.TaskID, creating.Action, creating.SessionID = uuid.NewString(), "create", ""
	f.submit(t, creating)
	receipt := f.pollInput(1)
	if got := f.poll(t, receipt); got.Task == nil || got.Task.TaskID != creating.TaskID {
		t.Fatal(got)
	}
	queued := creating
	queued.TaskID = uuid.NewString()
	f.submit(t, queued)
	pi := f.catalog
	pi.Harness, pi.BaseRevision = "pi", 0
	if _, err := f.store.Report(ctx, f.device, pi); err != nil {
		t.Fatal(err)
	}
	other := f.send
	other.Harness, other.TaskID = "pi", uuid.NewString()
	f.submit(t, other)
	// 端点下线时只显示本批次的连接状态，不能继续使用旧目录。
	unavailable := wire.ReportInput{
		BootID: f.reg.BootID, Harness: "dsh", Generation: f.catalog.Generation + 1, Parts: 1, BaseRevision: f.catalog.BaseRevision,
		Status: "missing", Capabilities: []string{}, Workspaces: []wire.Workspace{}, Sessions: []wire.Session{},
	}
	if _, err := f.store.Report(ctx, f.device, unavailable); err != nil {
		t.Fatal(err)
	}
	machine = f.machine(t)
	if len(machine.Harnesses) != 3 || machine.Harnesses[2].Status != "missing" ||
		machine.Harnesses[2].CatalogID != "" || machine.Harnesses[2].SessionCount != 0 {
		t.Fatal("断连后应保留插件状态并撤回目录", machine)
	}
	checkHidden()
	f.catalog.Generation = unavailable.Generation
	f.publish(t)
	if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
		t.Error("重连后仍可回放断开前的正文")
	}
	if got := f.poll(t, receipt); got.Task != nil || len(got.Leases) != 0 {
		t.Error("重连后重新交付旧回执", got)
	}
	if got := f.poll(t, f.pollInput(1, creating.TaskID)); got.Task == nil || *got.Task != other ||
		len(got.Leases) != 1 || got.Leases[0].TaskID != other.TaskID || len(f.machine(t).ActiveTasks) != 1 {
		t.Error("重连后应只保留并交付 Pi 的任务", got)
	}
	f.send.TaskID = uuid.NewString()
	f.submit(t, f.send)
}
