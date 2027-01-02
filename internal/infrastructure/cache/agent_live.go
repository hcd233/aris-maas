package cache

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/hcd233/aris-maas/internal/application/agentconnection/command"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/query"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/util"
)

//go:embed agent_live.lua
var liveLua string
var liveScript = newAgentScript(liveLua)

// 通知只唤醒读取。先等订阅成功再查状态，覆盖握手时的并发写入。
func (s *AgentStore) listen(ctx context.Context, channels ...string) (*redis.PubSub, error) {
	sub := s.client.Subscribe(ctx, channels...)
	for range channels {
		if _, err := sub.ReceiveTimeout(ctx, constant.AgentLivePing); err != nil {
			_ = sub.Close() //nolint:errcheck // 订阅不再复用，租期独立回收。
			return nil, ierr.Wrap(ierr.ErrInternal, err, "agent subscribe")
		}
	}
	return sub, nil
}

func (s *AgentStore) Watch(ctx context.Context, a port.Actor, in wire.WatchInput) (wire.WatchResult, error) {
	start := time.Now()
	var empty wire.WatchResult
	if err := command.ValidateDevice(a, in.BootID); err != nil {
		return empty, err
	}
	if in.Version != "" && !wire.ValidID(in.Version) {
		return empty, ierr.ErrBadRequest
	}
	sub, err := s.listen(ctx, agentPrefix(a.UserID)+constant.AgentLiveWatchChannel+a.MachineID)
	if err != nil {
		return empty, err
	}
	defer sub.Close() //nolint:errcheck // 本次只读请求已结束。
	events := sub.ChannelWithSubscriptions()
	// 设备撤权和 Redis 中断未必伴随目标通知；仅做授权存活探测，不重扫清单。
	check := time.Tick(constant.AgentLivePing)
	keys := deviceKeys(a)
	deadline := time.NewTimer(constant.AgentLivePoll)
	defer deadline.Stop()
	args := []string{constant.AgentLiveWatch, a.MachineID, in.BootID, strconv.FormatUint(uint64(a.APIKeyID), constant.DecimalBase)}
	for {
		waited := time.Since(start).Milliseconds()
		out, err := s.agentRun(ctx, liveScript, keys, args)
		if err != nil {
			return empty, err
		}
		result, err := watchResult(out)
		result.WaitedMs = waited
		if err != nil || result.Version != in.Version {
			return result, err
		}
		select {
		case <-ctx.Done():
			return empty, ctx.Err()
		case _, ok := <-events:
			if !ok {
				return empty, ierr.ErrInternal
			}
		case <-check:
			if revoked, e := s.client.Exists(ctx, keys[len(keys)-1]).Result(); e != nil {
				return empty, ierr.Wrap(ierr.ErrInternal, e, "agent watch")
			} else if revoked != 0 {
				return empty, ierr.ErrNoPermission
			}
		case <-deadline.C:
			in.Version = ""
		}
	}
}

func watchResult(out []string) (wire.WatchResult, error) {
	result := wire.WatchResult{Targets: []wire.WatchTarget{}}
	now, err := strconv.ParseInt(out[1], constant.DecimalBase, constant.AgentCacheIntBits)
	if err != nil {
		return result, ierr.ErrInternal
	}
	digest := sha256.New()
	for row := out[2:]; len(row) > 0; row = row[4:] {
		var item wire.WatchTarget
		if len(row) < 4 || sonic.UnmarshalString(row[0], &item.Target) != nil {
			return result, ierr.ErrInternal
		}
		item.WatchID = row[1]
		until, err := strconv.ParseInt(row[2], constant.DecimalBase, constant.AgentCacheIntBits)
		if err != nil {
			return result, ierr.ErrInternal
		}
		item.RemainingMs = until - now
		item.LastSeq, err = strconv.ParseInt(row[3], constant.DecimalBase, constant.AgentCacheIntBits)
		if err != nil {
			return result, ierr.ErrInternal
		}
		result.Targets = append(result.Targets, item)
		digest.Write([]byte(item.WatchID + row[2]))
	}
	result.Version = hex.EncodeToString(digest.Sum(nil))
	return result, nil
}

func (s *AgentStore) PublishLive(ctx context.Context, a port.Actor, in wire.LiveInput) (wire.LiveResult, error) {
	var result wire.LiveResult
	if err := command.ValidateLive(a, in); err != nil {
		return result, err
	}
	body, err := sonic.MarshalString(in.LiveUpdate)
	if err != nil || len(body) > constant.AgentMaxPageBytes {
		return result, ierr.ErrBadRequest
	}
	t := in.Target
	args := []string{constant.AgentLivePublish, a.MachineID, in.BootID, strconv.FormatUint(uint64(a.APIKeyID), constant.DecimalBase),
		t.Harness, t.WorkspaceID, t.SessionID, "", in.WatchID, strconv.FormatInt(in.Seq, constant.DecimalBase), body}
	out, err := s.agentRun(ctx, liveScript, deviceKeys(a), args)
	if err != nil {
		return result, err
	}
	result.AckSeq, err = strconv.ParseInt(out[1], constant.DecimalBase, constant.AgentCacheIntBits)
	if err != nil {
		return result, ierr.ErrInternal
	}
	return result, nil
}

type liveReader struct {
	store      *AgentStore
	keys, args []string
	watchID    string
	sub        *redis.PubSub
	close      func()
	last       int64
	ready      bool
	pending    bool
}

func (s *AgentStore) SubscribeLive(ctx context.Context, a port.Actor, q wire.LiveQuery) (port.LiveReader, error) {
	if a.UserID == 0 {
		return nil, ierr.ErrUnauthorized
	}
	q.MachineID, q.Harness = strings.Clone(q.MachineID), strings.Clone(q.Harness)
	q.SessionID, q.WorkspaceID = strings.Clone(q.SessionID), strings.Clone(q.WorkspaceID)
	prefix := agentPrefix(a.UserID)
	channels := []string{prefix + constant.AgentLiveChannel}
	if q != (wire.LiveQuery{}) {
		if err := query.ValidateLatest(a, wire.Target(q)); err != nil {
			return nil, err
		}
		channels = append(channels, prefix+constant.AgentLiveTargetChannel+strings.Join([]string{q.MachineID, q.Harness, q.WorkspaceID, q.SessionID}, ":"))
	}
	ttl := time.Minute
	if expires := util.CtxValueTime(ctx, constant.CtxKeyJWTExpiresAt); !expires.IsZero() {
		ttl = min(ttl, time.Until(expires))
	}
	if ttl.Milliseconds() <= 0 {
		return nil, ierr.ErrUnauthorized
	}
	target, err := sonic.MarshalString(wire.Target(q))
	if err != nil {
		return nil, ierr.ErrBadRequest
	}
	sub, err := s.listen(ctx, channels...)
	if err != nil {
		return nil, err
	}
	keys := machineKeys(prefix, q.MachineID)
	args := []string{constant.AgentLiveOpen, q.MachineID, "", "", q.Harness, q.WorkspaceID, q.SessionID, uuid.NewString()}
	cleanup := util.CopyContextValues(ctx)
	release := sync.OnceFunc(func() {
		_ = sub.Close() //nolint:errcheck // 订阅不再复用，租期独立回收。
		timeout, cancel := context.WithTimeout(cleanup, time.Second)
		defer cancel()
		_, _ = s.agentRun(timeout, liveScript, keys, append([]string{constant.AgentLiveClose}, args[1:]...)) //nolint:errcheck // Redis 不可达时 TTL 回收。
	})
	open := append(slices.Clone(args), strconv.FormatInt(ttl.Milliseconds(), constant.DecimalBase), strconv.Itoa(constant.AgentLiveReaders), target)
	out, err := s.agentRun(ctx, liveScript, keys, open)
	if err != nil {
		release()
		return nil, err
	}
	expiry := time.AfterFunc(ttl, release)
	return &liveReader{store: s, keys: keys, args: args, watchID: out[1], sub: sub, pending: true,
		close: func() { expiry.Stop(); release() }}, nil
}

func (r *liveReader) Close() { r.close() }

func (r *liveReader) Next(ctx context.Context) (wire.LiveFrame, error) {
	if !r.ready {
		r.ready = true
		return wire.LiveFrame{Type: enum.AgentLiveReady}, nil
	}
	var empty wire.LiveFrame
	tick := time.NewTimer(constant.AgentLivePing)
	defer tick.Stop()
	var ping bool
	for {
		if !r.pending {
			select {
			case <-ctx.Done():
				return empty, ctx.Err()
			case <-tick.C:
				ping = true
			case event, ok := <-r.sub.ChannelWithSubscriptions():
				if !ok {
					return empty, context.Canceled
				}
				if message, ok := event.(*redis.Message); !ok || strings.HasSuffix(message.Channel, constant.AgentLiveChannel) {
					r.pending = true
					return wire.LiveFrame{Type: enum.AgentLiveCatalog}, nil
				}
			}
		}
		r.pending = false
		frame, err := r.current(ctx)
		if err != nil || frame.Type != "" || ping {
			return frame, err
		}
	}
}

func (r *liveReader) current(ctx context.Context) (wire.LiveFrame, error) {
	var empty wire.LiveFrame
	args := append([]string{constant.AgentLiveRead}, r.args[1:]...)
	out, err := r.store.agentRun(ctx, liveScript, r.keys, append(args, r.watchID, strconv.FormatInt(r.last, constant.DecimalBase)))
	if errors.Is(err, ierr.ErrResourceLocked) {
		return wire.LiveFrame{Type: enum.AgentLiveUnavailable}, nil
	}
	if err != nil {
		return empty, err
	}
	if out[1] != "" {
		var update wire.LiveUpdate
		if sonic.UnmarshalString(out[1], &update) != nil || update.WatchID != r.watchID {
			return empty, ierr.ErrInternal
		}
		r.last = update.Seq
		return wire.LiveFrame{Type: enum.AgentLiveWindow, LiveUpdate: &update}, nil
	}
	return empty, nil
}
