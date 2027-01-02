package handler

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/util"
)

func (h AgentHandler) HandleWatch(ctx context.Context, req *dto.AgentWatchReq) (*dto.HTTPResponse[*dto.AgentWatchRsp], error) {
	out, err := deviceCommand(ctx, req.DeviceToken, req.Body, h.store.Watch)
	return agentReply(ctx, &dto.AgentWatchRsp{WatchResult: out}, err)
}
func (h AgentHandler) HandleLive(ctx context.Context, req *dto.AgentLiveReq) (*dto.HTTPResponse[*dto.AgentLiveRsp], error) {
	out, err := deviceCommand(ctx, req.DeviceToken, req.Body, h.store.PublishLive)
	return agentReply(ctx, &dto.AgentLiveRsp{LiveResult: out}, err)
}
func (h AgentHandler) HandleLiveStream(ctx context.Context, req *dto.AgentLiveStreamReq) (*huma.StreamResponse, error) {
	expiresAt := util.CtxValueTime(ctx, constant.CtxKeyJWTExpiresAt)
	if time.Until(expiresAt) <= 0 {
		return nil, response.NewHumaBizErrorFromModel(ctx, ierr.ErrUnauthorized.BizError())
	}
	reader, err := h.subscriber.SubscribeLive(ctx, agentOwner(ctx), req.LiveQuery)
	if err != nil {
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrInternal.BizError())
	}
	return agentStreamResponse(ctx, expiresAt, reader, 0)
}
