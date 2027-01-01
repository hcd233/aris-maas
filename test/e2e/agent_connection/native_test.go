package agentconnection_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// 只验证 Aris 控制面；真实宿主仍须单独通过双会话和模型调用计数验收。
func TestNativeCatalog(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := modelDevice(t)
	f.publish(t)
	if h := f.machine(t).Harnesses; len(h) != 1 || h[0].Harness != "codex" {
		t.Fatal("未上报的工具不应出现", h)
	}
	order := []string{"codex", "pi", "dsh", "minimax-code", "qoder-cn"}
	for i := len(order) - 1; i > 0; i-- {
		name := order[i]
		f.catalog.Harness, f.catalog.BaseRevision = name, int64(i)
		key := dispatchPrefix + "machine:" + f.device.MachineID
		if err := f.client.HSet(ctx, key, name+":revision", i).Err(); err != nil {
			t.Fatal(err)
		}
		f.catalog.Capabilities = []string{"history", "send"}
		f.catalog.Sessions[0].Capabilities = []string{"history", "send"}
		other := f.catalog.Sessions[0]
		other.SessionID, other.Capabilities = strings.Repeat("e", 64), []string{"history"}
		f.catalog.Sessions = []wire.Session{f.catalog.Sessions[0], other}
		f.publish(t)
	}
	reg, err := f.store.Register(ctx, f.device, f.reg)
	if err != nil {
		t.Fatal(err)
	}
	machine := f.machine(t)
	if len(machine.Harnesses) != len(order) {
		t.Fatal(machine.Harnesses)
	}
	for i, name := range order {
		want := int64(i)
		if i == 0 {
			want = 12
		}
		if machine.Harnesses[i].Harness != name || reg.CatalogRevisions[name] != want {
			t.Fatal("清单或版本错位", name, machine.Harnesses, reg.CatalogRevisions)
		}
	}
	for i, name := range order[2:] {
		h := machine.Harnesses[i+2]
		q := wire.CatalogQuery{MachineID: f.device.MachineID, Harness: name, CatalogID: h.CatalogID}
		page, err := f.store.Catalog(ctx, f.owner, q)
		if err != nil || len(page.Sessions) != 2 || page.Sessions[0].Title != page.Sessions[1].Title {
			t.Fatal(page, err)
		}
		f.send.TaskID, f.send.Harness = uuid.NewString(), name
		denied := f.send
		denied.SessionID = page.Sessions[1].SessionID
		if _, err := f.store.Submit(ctx, f.owner, denied); !errors.Is(err, ierr.ErrResourceLocked) {
			t.Fatal("误向同名只读会话发消息", err)
		}
		f.submit(t, f.send)
		if tasks := f.machine(t).ActiveTasks; len(tasks) != 1 || tasks[0].Harness != name {
			t.Fatal("活动任务偏移错误", tasks)
		}
		p := f.pollInput(1)
		got := f.poll(t, p)
		if got.Task == nil || *got.Task != f.send || len(got.Leases) != 1 || got.Leases[0].TaskID != f.send.TaskID {
			t.Fatal("领取任务或续租错位", got)
		}
		if got.CatalogRevisions[name] != int64(i+2) {
			t.Fatal("轮询版本错位", got.CatalogRevisions)
		}
		f.ack(t, f.send.TaskID, eventFixture(t).Events...)
		if latest, err := f.store.Latest(ctx, f.owner, f.target()); err != nil || latest == nil || latest.TaskID != f.send.TaskID {
			t.Fatal(latest, err)
		}
		if again := f.poll(t, p); again.Task != nil || again.CatalogRevisions[name] != int64(i+3) {
			t.Fatal("重复领取或写后版本不正确", again)
		}
	}
}

func TestNativeWithdrawal(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newDispatch(t)
	f.catalog.Harness, f.catalog.BaseRevision = "dsh", 0
	f.catalog.Capabilities = []string{"history", "send"}
	f.catalog.Sessions[0].Capabilities = slices.Clone(f.catalog.Capabilities)
	if _, err := f.store.Report(ctx, f.device, f.catalog); !errors.Is(err, ierr.ErrBadRequest) {
		t.Fatal("v1 设备接受了新工具", err)
	}
	if _, err := f.store.Offline(ctx, f.device, wire.OfflineInput{BootID: f.reg.BootID}); err != nil {
		t.Fatal(err)
	}
	f.reg.BootID, f.reg.ProtocolVersion = uuid.NewString(), 2
	reg, err := f.store.Register(ctx, f.device, f.reg)
	if _, ok := reg.CatalogRevisions["dsh"]; err != nil || !ok {
		t.Fatal("注册未声明版本", reg, err)
	}
	f.catalog.BootID, f.send.Harness = f.reg.BootID, "dsh"
	f.publish(t)
	f.deliver(t, f.send)
	f.ack(t, f.send.TaskID, eventFixture(t).Events...)
	f.catalog.BaseRevision++
	h := f.machine(t).Harnesses[1]
	q := wire.CatalogQuery{MachineID: f.device.MachineID, Harness: "dsh", CatalogID: h.CatalogID}
	reader, err := f.store.SubscribeLive(ctx, f.owner, wire.LiveQuery(f.target()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	history := f.send
	history.TaskID, history.Action, history.Text = uuid.NewString(), "history", ""
	f.submit(t, history)
	ready := f.catalog
	f.catalog.Status, f.catalog.Capabilities = "missing", []string{}
	f.catalog.Sessions, f.catalog.Workspaces = []wire.Session{}, []wire.Workspace{}
	f.publish(t)
	if _, err := f.store.Catalog(ctx, f.owner, q); err == nil {
		t.Fatal("撤销后仍能读取旧清单")
	}
	if _, err := f.store.Read(ctx, f.owner, wire.StreamQuery{ID: f.send.TaskID}); err == nil {
		t.Fatal("撤销后仍能回放")
	}
	if _, err := f.store.Submit(ctx, f.owner, f.send); err == nil {
		t.Fatal("撤销后仍能取得旧任务回执")
	}
	ready.Generation = f.catalog.Generation
	f.catalog = ready
	f.publish(t)
	if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
		t.Fatal("重新授权后旧任务复活")
	}
	if watch, err := f.store.Watch(ctx, f.device, wire.WatchInput{BootID: f.reg.BootID}); err != nil || len(watch.Targets) != 0 {
		t.Fatal("旧读者复活", watch, err)
	}
	p := f.pollInput(1, uuid.NewString())
	if poll := f.poll(t, p); poll.Task != nil {
		t.Fatal("撤销前排队的任务被交付", poll)
	}
	history.TaskID = uuid.NewString()
	f.deliver(t, history)
}

func TestNativeAccessChanges(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"unavailable", "reappear", "reconnect", "readonly", "busy"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			f := modelDevice(t)
			f.catalog.Harness, f.send.Harness, f.catalog.BaseRevision = "dsh", "dsh", 0
			f.catalog.Capabilities = []string{"history", "send"}
			f.catalog.Sessions[0].Capabilities = slices.Clone(f.catalog.Capabilities)
			f.publish(t)
			f.submit(t, f.send)
			poll := f.pollInput(1)
			if f.poll(t, poll).Task == nil {
				t.Fatal("未取得写任务")
			}
			if mode == "readonly" || mode == "busy" {
				f.catalog.Sessions[0].Capabilities = []string{"history"}
				f.catalog.Sessions[0].Busy = mode == "busy"
				f.publish(t)
				if retry := f.poll(t, poll); retry.Task != nil || len(retry.Leases) != 0 {
					t.Fatal("重取旧回执重新下发禁写任务")
				}
				renew := f.poll(t, f.pollInput(0, f.send.TaskID))
				if (mode == "busy") != (len(renew.Leases) == 1) {
					t.Fatal("仅本轮执行造成的忙碌允许已有任务续租", renew.Leases)
				}
				return
			}
			f.ack(t, f.send.TaskID, eventFixture(t).Events...)
			f.catalog.BaseRevision++
			switch mode {
			case "unavailable":
				f.catalog.Workspaces[0].Available = false
				f.publish(t)
			case "reconnect":
				f.expireHeartbeat(t)
				result := f.poll(t, f.pollInput(0))
				if result.CatalogRevisions["dsh"] <= f.catalog.BaseRevision {
					t.Error("重连未触发新清单复核")
				}
			case "reappear":
				sessions := f.catalog.Sessions
				f.catalog.Sessions = []wire.Session{}
				f.publish(t)
				f.catalog.Sessions = sessions
				f.publish(t)
			}
			if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
				t.Error("已失效的旧任务又能读取")
			}
			if latest, err := f.store.Latest(ctx, f.owner, f.target()); err != nil || latest != nil {
				t.Error("不应恢复已失效回放", err)
			}
			if mode == "reappear" {
				f.send.TaskID = uuid.NewString()
				f.deliver(t, f.send)
				return
			}
			if reader, err := f.store.SubscribeLive(ctx, f.owner, wire.LiveQuery(f.target())); err == nil {
				reader.Close()
				t.Error("未经复核仍接受新读者")
			}
			history := f.send
			history.TaskID, history.Action, history.Text = uuid.NewString(), "history", ""
			if _, err := f.store.Submit(ctx, f.owner, history); err == nil {
				t.Error("失效目录获准读取历史")
			}
		})
	}
}

func TestNativeGrantBoundaries(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"key", "boot", "legacy boot", "degraded", "removed"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			f := modelDevice(t)
			f.catalog.Harness, f.catalog.BaseRevision, f.send.Harness = "minimax-code", 0, "minimax-code"
			f.catalog.Capabilities = []string{"history", "send"}
			f.catalog.Sessions[0].Capabilities = slices.Clone(f.catalog.Capabilities)
			f.publish(t)
			f.submit(t, f.send)
			p := f.pollInput(1)
			if f.poll(t, p).Task == nil {
				t.Fatal("未领取初始任务")
			}
			switch mode {
			case "key":
				if err := f.client.Set(ctx, dispatchPrefix+"revoked:2", 1, 0).Err(); err != nil {
					t.Fatal(err)
				}
			case "legacy boot":
				// 旧副本换批只清理 codex 和 pi；不会清掉它不认识的扩展工具字段。
				if _, err := f.store.Offline(ctx, f.device, wire.OfflineInput{BootID: f.reg.BootID}); err != nil {
					t.Fatal(err)
				}
				key := dispatchPrefix + "machine:" + f.device.MachineID
				f.reg.BootID = uuid.NewString()
				if err := f.client.HSet(ctx, key, "boot", f.reg.BootID, "offline", 0).Err(); err != nil {
					t.Fatal(err)
				}
				f.catalog.BootID, f.catalog.Generation = f.reg.BootID, 0
				f.publish(t)
			case "boot":
				if _, err := f.store.Offline(ctx, f.device, wire.OfflineInput{BootID: f.reg.BootID}); err != nil {
					t.Fatal(err)
				}
				f.reg.BootID = uuid.NewString()
				if _, err := f.store.Register(ctx, f.device, f.reg); err != nil {
					t.Fatal(err)
				}
				f.catalog.BootID = f.reg.BootID
				f.publish(t)
			case "degraded":
				f.catalog.Status, f.catalog.Capabilities = "degraded", []string{}
				f.catalog.Workspaces, f.catalog.Sessions = []wire.Workspace{}, []wire.Session{}
				f.publish(t)
			case "removed":
				f.catalog.Sessions = []wire.Session{}
				f.publish(t)
			}
			if _, err := f.store.Task(ctx, f.owner, f.send.TaskID); err == nil {
				t.Fatal("授权失效后仍返回任务")
			}
			if retry, err := f.store.Poll(ctx, f.device, p); err == nil && (retry.Task != nil || len(retry.Leases) != 0) {
				t.Fatal("重取回执恢复了已失效任务")
			}
			if tasks := f.machine(t).ActiveTasks; len(tasks) != 0 {
				t.Fatal("活动任务仍可见", tasks)
			}
		})
	}
}
