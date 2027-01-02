package agentconnection_test

import (
	"bufio"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/infrastructure/cache"
)

func TestAgentLiveReadBarrier(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"offline", "expired", "reconnected", "removed"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			f := newDispatch(t)
			ctx := t.Context()
			q := wire.LiveQuery(f.target())
			reader, err := f.store.SubscribeLive(ctx, f.owner, q)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if _, err = reader.Next(ctx); err != nil {
				t.Fatal(err)
			}
			watching, err := f.store.Watch(ctx, f.device, wire.WatchInput{BootID: f.reg.BootID})
			if err != nil || len(watching.Targets) != 1 {
				t.Fatal(err)
			}
			input := wire.LiveInput{BootID: f.reg.BootID, LiveUpdate: wire.LiveUpdate{Target: f.target(), WatchID: watching.Targets[0].WatchID, Seq: 1, LiveWindow: wire.LiveWindow{State: "idle", ActiveMessageIDs: []string{}, Messages: []wire.Message{{Role: "user", Text: "never deliver", MessageID: "one", CreatedAt: time.Now()}}}}}
			if _, err = f.store.PublishLive(ctx, f.device, input); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "offline":
				_, err = f.store.Offline(ctx, f.device, wire.OfflineInput{BootID: f.reg.BootID})
			case "expired":
				f.expireHeartbeat(t)
			case "reconnected":
				f.expireHeartbeat(t)
				f.poll(t, f.pollInput(0))
				next, subErr := cache.NewAgentStore(f.client).SubscribeLive(ctx, f.owner, q)
				if subErr != nil {
					t.Fatal(subErr)
				}
				defer next.Close()
				later, e := f.store.Watch(ctx, f.device, wire.WatchInput{BootID: f.reg.BootID})
				if e != nil || len(later.Targets) != 1 || later.Targets[0].WatchID == input.WatchID || later.Targets[0].LastSeq != 0 {
					t.Fatal("同批次掉线恢复不应重新暴露旧窗口", later, e)
				}
			case "removed":
				sessions := f.catalog.Sessions
				f.catalog.Sessions = []wire.Session{}
				f.publish(t)
				f.catalog.Sessions = sessions
				f.publish(t)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, err := reader.Next(ctx); err == nil && (got.Type != "unavailable" || got.LiveUpdate != nil) {
				t.Fatal("失效后读取了旧窗口", got.Type)
			}
			input.Seq++
			if _, err := f.store.PublishLive(ctx, f.device, input); err == nil {
				t.Fatal("失效后接受了旧观察代次")
			}
		})
	}
}

func TestAgentLiveReaderLimit(t *testing.T) {
	t.Parallel()
	f := newDispatch(t)
	ctx := t.Context()
	other := cache.NewAgentStore(f.client)
	for range 8 {
		r, err := f.store.SubscribeLive(ctx, f.owner, wire.LiveQuery{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
	}
	if r, err := other.SubscribeLive(ctx, f.owner, wire.LiveQuery{}); err == nil {
		r.Close()
		t.Fatal("跨副本绕过读者上限")
	}
}

func TestAgentLive(t *testing.T) {
	t.Parallel()
	f := newDispatch(t)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	other := cache.NewAgentStore(f.client)
	target := f.target()
	q := wire.LiveQuery(target)
	if _, err := other.SubscribeLive(ctx, port.Actor{UserID: 2}, q); err == nil {
		t.Fatal("cross-account subscription")
	}
	sub := func() port.LiveReader {
		r, err := other.SubscribeLive(ctx, f.owner, q)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		if frame, err := r.Next(ctx); err != nil || frame.Type != "ready" {
			t.Fatalf("handshake: %+v %v", frame, err)
		}
		return r
	}
	watch := func() []wire.WatchTarget {
		v, err := f.store.Watch(ctx, f.device, wire.WatchInput{BootID: f.reg.BootID})
		if err != nil {
			t.Fatal(err)
		}
		return v.Targets
	}
	// 两个执行槽都在新建其他会话时，旁观也不占派单队列。
	active := []string{}
	for range 2 {
		task := f.send
		task.Action = "create"
		task.SessionID = ""
		task.TaskID = uuid.NewString()
		f.submit(t, task)
		if got := f.poll(t, f.pollInput(1, active...)); got.Task == nil || got.Task.TaskID != task.TaskID {
			t.Fatal("未占用执行槽")
		}
		active = append(active, task.TaskID)
	}
	a := sub()
	w := watch()
	if len(w) != 1 || w[0].Target != target || w[0].RemainingMs <= 0 {
		t.Fatal(w)
	}
	b := sub()
	if again := watch(); len(again) != 1 || again[0].WatchID != w[0].WatchID {
		t.Fatal("duplicate observer", again)
	}
	in := wire.LiveInput{BootID: f.reg.BootID, LiveUpdate: wire.LiveUpdate{Target: target, WatchID: w[0].WatchID, Seq: 1, LiveWindow: wire.LiveWindow{State: "running", Messages: []wire.Message{{MessageID: "a", Role: "user", CreatedAt: time.Now().UTC(), Text: "start"}}, ActiveMessageIDs: []string{}}}}
	for range 2 {
		if ack, err := f.store.PublishLive(ctx, f.device, in); err != nil || ack.AckSeq != 1 {
			t.Fatal(ack, err)
		}
	}
	for _, r := range []port.LiveReader{a, b} {
		frame, err := r.Next(ctx)
		if err != nil || frame.Type != "window" || frame.Seq != 1 || frame.Messages[0].Text != "start" {
			t.Fatal(frame, err)
		}
	}
	in.State = "idle"
	if _, err := f.store.PublishLive(ctx, f.device, in); err == nil {
		t.Fatal("conflicting retry")
	}
	if latest, err := f.store.Latest(ctx, f.owner, target); err != nil || latest != nil {
		t.Fatal("polluted task replay", err)
	}
	a.Close()
	a.Close()
	if len(watch()) != 1 {
		t.Fatal("another reader still active")
	}
	b.Close()
	if len(watch()) != 0 {
		t.Fatal("observer leaked")
	}
	in.Seq++
	if _, err := f.store.PublishLive(ctx, f.device, in); err == nil {
		t.Fatal("unsolicited upload")
	}
	c := sub()
	next := watch()[0]
	if next.WatchID == in.WatchID {
		t.Fatal("old ID reused")
	}
	if _, err := f.store.PublishLive(ctx, f.device, in); err == nil {
		t.Fatal("stale subscription")
	}
	in.WatchID = next.WatchID
	in.Seq = 1
	if _, err := f.store.PublishLive(ctx, f.device, in); err != nil {
		t.Fatal(err)
	}
	if err := f.client.Set(ctx, dispatchPrefix+"revoked:2", "1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if frame, err := c.Next(ctx); err == nil && frame.Type != "unavailable" {
		t.Fatal("delivered after revocation")
	}
	if _, err := f.store.PublishLive(ctx, f.device, in); err == nil {
		t.Fatal("accepted after revocation")
	}
}

//nolint:paralleltest // 真实路由夹具需要隔离全局签名配置。
func TestAgentLiveHTTP(t *testing.T) {
	a := newAgentHTTP(t, agentRedis(t))
	agentRejected(t, a.web(t, "/live/stream?machineId="+strings.Repeat("b", 64), nil), 200, 10006)
	a.jwt = agentJWT(t, 1, 2*time.Second)
	res := a.web(t, "/live/stream?", nil)
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(res.Header.Get("Content-Type"))
	}
	reader := bufio.NewReader(res.Body)
	data, err := readAgentData(t, reader)
	var frame wire.LiveFrame
	if err != nil || sonic.Unmarshal(data, &frame) != nil || frame.Type != "ready" {
		t.Fatalf("invalid live handshake: %s %v", data, err)
	}
	if _, err := readAgentData(t, reader); err != io.EOF {
		t.Fatalf("expired JWT still streaming: %v", err)
	}
}
