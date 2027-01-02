package query

import (
	"bufio"
	"context"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/application/agentconnection/port"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func (s subscriber) SubscribeLive(ctx context.Context, a port.Actor, q wire.LiveQuery) (port.Subscription, error) {
	reader, err := s.store.SubscribeLive(ctx, a, q)
	if err != nil {
		return nil, err
	}
	return &LiveSubscription{LiveReader: reader}, nil
}

type LiveSubscription struct {
	port.LiveReader
	count int64
}

func (s *LiveSubscription) Progress() (count int64, reason string) { return s.count, "" }

func (s *LiveSubscription) Write(ctx context.Context, w *bufio.Writer) error {
	defer s.Close()
	for {
		frame, err := s.Next(ctx)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if frame.Type == "" {
			_, err = w.WriteString(constant.SSEPingFrame)
		} else {
			body, marshalErr := sonic.Marshal(frame)
			if marshalErr != nil {
				return ierr.ErrInternal
			}
			_, err = fmt.Fprintf(w, constant.SSEDataFrameTemplate, body)
		}
		if err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
		if frame.Type == enum.AgentLiveUnavailable {
			return nil
		}
		if frame.Type != "" {
			s.count++
		}
	}
}
