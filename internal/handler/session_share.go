package handler

import (
	"context"
	"maps"

	"go.uber.org/zap"

	"github.com/hcd233/aris-mass/internal/api/response"
	"github.com/hcd233/aris-mass/internal/application/session/port"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/common/model"
	"github.com/hcd233/aris-mass/internal/dto"
	"github.com/hcd233/aris-mass/internal/logger"
	"github.com/hcd233/aris-mass/internal/util"
)

// HandleCreateShare 创建分享链接（JWT认证）
func (h *sessionHandler) HandleCreateShare(ctx context.Context, req *dto.CreateShareReq) (*dto.HTTPResponse[*dto.CreateShareRsp], error) {
	rsp := &dto.CreateShareRsp{}

	result, err := h.createShare.Handle(ctx, port.CreateShareCommand{
		RequesterID:         util.CtxValueUint(ctx, constant.CtxKeyUserID),
		RequesterPermission: util.CtxValuePermission(ctx),
		SessionID:           req.Body.SessionID,
		ExpiresIn:           req.Body.ExpiresIn,
		ExpiresAt:           req.Body.ExpiresAt,
	})
	if err != nil {
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrInternal.BizError())
	}

	rsp.ShareID = result.ShareID
	rsp.ExpiresAt = result.ExpiresAt
	return response.WrapHTTPResponse(rsp, nil)
}

// HandleListShares 获取当前用户的分享列表（JWT认证）
func (h *sessionHandler) HandleListShares(ctx context.Context, req *dto.ListSharesReq) (*dto.HTTPResponse[*dto.ListSharesRsp], error) {
	rsp := &dto.ListSharesRsp{}
	userID := util.CtxValueUint(ctx, constant.CtxKeyUserID)

	shares, pageInfo, err := h.shareCache.ListUserShares(ctx, userID, req.Page, req.PageSize)
	if err != nil {
		logger.WithCtx(ctx).Error("[SessionHandler] List shares failed", zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrInternal.BizError())
	}

	rsp.Shares = shares
	rsp.PageInfo = pageInfo
	return response.WrapHTTPResponse(rsp, nil)
}

// HandleDeleteShare 取消分享（JWT认证）
func (h *sessionHandler) HandleDeleteShare(ctx context.Context, req *dto.DeleteShareReq) (*dto.HTTPResponse[*dto.CommonRsp], error) {
	rsp := &dto.CommonRsp{}
	userID := util.CtxValueUint(ctx, constant.CtxKeyUserID)

	err := h.shareCache.DeleteShare(ctx, userID, req.ShareID)
	if err != nil {
		logger.WithCtx(ctx).Error("[SessionHandler] Delete share failed",
			zap.String("shareID", req.ShareID), zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrInternal.BizError())
	}

	logger.WithCtx(ctx).Info("[SessionHandler] Share deleted",
		zap.String("shareID", req.ShareID))

	return response.WrapHTTPResponse(rsp, nil)
}

// HandleGetShareMetadata 获取分享 Session 元数据（公开，IP 限流）
func (h *sessionHandler) HandleGetShareMetadata(ctx context.Context, req *dto.GetShareMetadataReq) (*dto.HTTPResponse[*dto.GetShareMetadataRsp], error) {
	rsp := &dto.GetShareMetadataRsp{}

	sessionID, err := h.shareCache.GetShareSessionID(ctx, req.ShareID)
	if err != nil {
		logger.WithCtx(ctx).Warn("[SessionHandler] Get share metadata: share not found",
			zap.String("shareID", req.ShareID), zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrDataNotExists.BizError())
	}

	view, viewErr := h.getMetaByUser.Handle(ctx, port.GetSessionMetaByUserQuery{
		UserID:    0,
		IsAdmin:   true,
		SessionID: sessionID,
	})
	if viewErr != nil {
		logger.WithCtx(ctx).Error("[SessionHandler] Get share metadata: fetch meta failed",
			zap.Uint("sessionID", sessionID), zap.Error(viewErr))
		return nil, response.NewHumaBizError(ctx, viewErr, ierr.ErrInternal.BizError())
	}

	metadata := maps.Clone(view.Metadata)
	delete(metadata, constant.SessionMetadataClientSessionID)
	delete(metadata, constant.SessionMetadataAgentID)
	delete(metadata, constant.SessionMetadataParentAgentID)

	rsp.Session = &dto.ShareSessionMetadata{
		ID:           view.ID,
		CreatedAt:    view.CreatedAt,
		UpdatedAt:    view.UpdatedAt,
		Metadata:     metadata,
		MessageCount: view.MessageCount,
		ToolCount:    view.ToolCount,
		Score:        view.Score,
	}
	return response.WrapHTTPResponse(rsp, nil)
}

// HandleListShareMessages 分页获取分享 Session 消息（公开，IP 限流）
func (h *sessionHandler) HandleListShareMessages(ctx context.Context, req *dto.ListShareMessagesReq) (*dto.HTTPResponse[*dto.ListShareMessagesRsp], error) {
	rsp := &dto.ListShareMessagesRsp{}

	sessionID, err := h.shareCache.GetShareSessionID(ctx, req.ShareID)
	if err != nil {
		logger.WithCtx(ctx).Warn("[SessionHandler] List share messages: share not found",
			zap.String("shareID", req.ShareID), zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrDataNotExists.BizError())
	}

	result, resultErr := h.listMessages.Handle(ctx, port.ListSessionMessagesQuery{
		UserID:    0,
		IsAdmin:   true,
		SessionID: sessionID,
		Page:      req.Page,
		PageSize:  req.PageSize,
	})
	if resultErr != nil {
		logger.WithCtx(ctx).Error("[SessionHandler] List share messages failed",
			zap.Uint("sessionID", sessionID),
			zap.Int("page", req.Page), zap.Int("pageSize", req.PageSize), zap.Error(resultErr))
		return nil, response.NewHumaBizError(ctx, resultErr, ierr.ErrInternal.BizError())
	}

	rsp.Messages = toMessageItems(result.Messages)
	rsp.PageInfo = &model.PageInfo{
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    result.Total,
	}
	return response.WrapHTTPResponse(rsp, nil)
}

// HandleListShareTools 分页获取分享 Session 工具（公开，IP 限流）
func (h *sessionHandler) HandleListShareTools(ctx context.Context, req *dto.ListShareToolsReq) (*dto.HTTPResponse[*dto.ListShareToolsRsp], error) {
	rsp := &dto.ListShareToolsRsp{}

	sessionID, err := h.shareCache.GetShareSessionID(ctx, req.ShareID)
	if err != nil {
		logger.WithCtx(ctx).Warn("[SessionHandler] List share tools: share not found",
			zap.String("shareID", req.ShareID), zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrDataNotExists.BizError())
	}

	result, resultErr := h.listTools.Handle(ctx, port.ListSessionToolsQuery{
		UserID:    0,
		IsAdmin:   true,
		SessionID: sessionID,
		Page:      req.Page,
		PageSize:  req.PageSize,
		Keyword:   req.Query,
	})
	if resultErr != nil {
		logger.WithCtx(ctx).Error("[SessionHandler] List share tools failed",
			zap.Uint("sessionID", sessionID),
			zap.Int("page", req.Page), zap.Int("pageSize", req.PageSize), zap.Error(resultErr))
		return nil, response.NewHumaBizError(ctx, resultErr, ierr.ErrInternal.BizError())
	}

	rsp.Tools = toToolItems(result.Tools)
	rsp.PageInfo = &model.PageInfo{
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    result.Total,
	}
	return response.WrapHTTPResponse(rsp, nil)
}

// HandleGetShareImage 获取分享 Session 中一张已外置图片的读取方式（公开，IP 限流）
//
//	权限与分享消息接口一致：凭分享码解析出的 session 视为已授权，图片仍必须被该会话引用。
func (h *sessionHandler) HandleGetShareImage(ctx context.Context, req *dto.GetShareImageReq) (*dto.HTTPResponse[*dto.GetSessionImageRsp], error) {
	rsp := &dto.GetSessionImageRsp{}

	sessionID, err := h.shareCache.GetShareSessionID(ctx, req.ShareID)
	if err != nil {
		logger.WithCtx(ctx).Warn("[SessionHandler] Get share image: share not found",
			zap.String("shareID", req.ShareID), zap.Error(err))
		return nil, response.NewHumaBizError(ctx, err, ierr.ErrDataNotExists.BizError())
	}

	view, viewErr := h.getImage.Handle(ctx, port.GetSessionImageQuery{
		UserID:    0,
		IsAdmin:   true,
		SessionID: sessionID,
		SHA256:    req.SHA256,
	})
	if viewErr != nil {
		logger.WithCtx(ctx).Warn("[SessionHandler] Get share image failed",
			zap.Uint("sessionID", sessionID), zap.String("sha256", req.SHA256), zap.Error(viewErr))
		return nil, response.NewHumaBizError(ctx, viewErr, ierr.ErrInternal.BizError())
	}

	rsp.Image = &dto.SessionImage{
		URL:       view.URL,
		DataURL:   view.DataURL,
		ExpiresAt: view.ExpiresAt,
		Mime:      view.Mime,
		Size:      view.Size,
		Width:     view.Width,
		Height:    view.Height,
	}
	return response.WrapHTTPResponse(rsp, nil)
}
