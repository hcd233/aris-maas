package handler

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/hcd233/aris-maas/internal/api/response"
	"github.com/hcd233/aris-maas/internal/application/memory/port"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/util"
)

type MemoryHandler struct {
	service      port.Service
	isWebSession bool
}

func NewMemoryHandler(s port.Service) MemoryHandler { return MemoryHandler{service: s} }

// ForWeb 只在 JWT 路由注册时调用，不改变 CLI 使用的原始 handler。
func (h MemoryHandler) ForWeb() MemoryHandler {
	h.isWebSession = true
	h.service.CLI = nil
	return h
}

func (h MemoryHandler) actor(ctx context.Context) m.Actor {
	return m.Actor{
		UserID:     util.CtxValueUint(ctx, constant.CtxKeyUserID),
		KeyID:      util.CtxValueUint(ctx, constant.CtxKeyAPIKeyID),
		WebSession: h.isWebSession,
	}
}

func expectedMemoryVersion(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

func memoryResult(err error) dto.MemoryResult {
	if err == nil {
		return dto.MemoryResult{}
	}
	d := &dto.MemoryDiagnostic{Reason: constant.MemoryRequestFailed}
	var failure *m.Failure
	switch {
	case errors.As(err, &failure):
		d.Reason = failure.Reason
	case errors.As(err, &d.QuotaViolation):
		d.Reason = constant.MemoryQuotaExceeded
	case errors.Is(err, ierr.ErrNoPermission):
		d.Reason = constant.MemoryDenied
	case errors.Is(err, ierr.ErrBadRequest):
		d.Reason = constant.MemoryInvalidInput
	}
	return dto.MemoryResult{
		CommonRsp:  dto.CommonRsp{Error: ierr.ToBizError(err, ierr.ErrInternal.BizError())},
		Diagnostic: d,
	}
}

func (h MemoryHandler) HandleMemoryIdentity(
	ctx context.Context, r *dto.MemoryIdentityReq,
) (*dto.HTTPResponse[*dto.MemoryIdentityRsp], error) {
	if h.service.CLI == nil {
		return response.WrapHTTPResponse(&dto.MemoryIdentityRsp{
			MemoryResult: memoryResult(ierr.ErrNoPermission),
		}, nil)
	}
	value, err := h.service.CLI.Identity(ctx, h.actor(ctx))
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryIdentityRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryIdentityRsp{Identity: value, LegacyAccess: constant.LegacyMemoryWrite}, nil)
}

func (h MemoryHandler) HandleMemoryCreation(
	ctx context.Context, r *dto.MemoryCreationReq,
) (*dto.HTTPResponse[*dto.MemoryCreationRsp], error) {
	value, err := h.service.Reader.Creation(ctx, h.actor(ctx), r.Type, r.Project, r.RequestID)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryCreationRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryCreationRsp{Receipt: value}, nil)
}

func (h MemoryHandler) HandleMemoryCreateProject(
	ctx context.Context, r *dto.MemoryCreateProjectReq,
) (*dto.HTTPResponse[*dto.MemoryCreateProjectRsp], error) {
	if r.Body == nil {
		return response.WrapHTTPResponse(&dto.MemoryCreateProjectRsp{
			MemoryResult: memoryResult(ierr.ErrBadRequest),
		}, nil)
	}
	input := m.Project{Name: r.Body.Name, Description: r.Body.Description}
	value, err := h.service.Projects.CreateProject(ctx, h.actor(ctx), r.Body.RequestID, input)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryCreateProjectRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryCreateProjectRsp{
		Name:             value.Name,
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
	}, nil)
}

func (h MemoryHandler) HandleMemoryListProjects(
	ctx context.Context, r *dto.MemoryListProjectsReq,
) (*dto.HTTPResponse[*dto.MemoryListProjectsRsp], error) {
	value, err := h.service.Projects.ListProjects(ctx, h.actor(ctx), m.Page{Limit: r.Limit, Cursor: r.Cursor})
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryListProjectsRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryListProjectsRsp{ProjectPage: value}, nil)
}

func (h MemoryHandler) HandleMemoryGetProject(
	ctx context.Context, r *dto.MemoryGetProjectReq,
) (*dto.HTTPResponse[*dto.MemoryGetProjectRsp], error) {
	value, err := h.service.Projects.GetProject(ctx, h.actor(ctx), r.Name)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryGetProjectRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryGetProjectRsp{Project: value}, nil)
}

func (h MemoryHandler) HandleMemoryUpdateProject(
	ctx context.Context, r *dto.MemoryUpdateProjectReq,
) (*dto.HTTPResponse[*dto.MemoryUpdateProjectRsp], error) {
	if r.Body == nil {
		return response.WrapHTTPResponse(&dto.MemoryUpdateProjectRsp{
			MemoryResult: memoryResult(ierr.ErrBadRequest),
		}, nil)
	}
	patch := m.ProjectPatch{NewName: r.Body.NewName, Description: r.Body.Description}
	value, err := h.service.Projects.UpdateProject(ctx, h.actor(ctx), r.Name, r.Body.ExpectedVersion, patch)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryUpdateProjectRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryUpdateProjectRsp{
		Name:             value.Name,
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
	}, nil)
}

func (h MemoryHandler) HandleMemoryDeleteProject(
	ctx context.Context, r *dto.MemoryDeleteProjectReq,
) (*dto.HTTPResponse[*dto.MemoryDeleteProjectRsp], error) {
	err := h.service.Projects.DeleteProject(ctx, h.actor(ctx), r.Name, r.ExpectedVersion)
	return response.WrapHTTPResponse(&dto.MemoryDeleteProjectRsp{MemoryResult: memoryResult(err)}, nil)
}

func (h MemoryHandler) HandleMemoryGetPreference(
	ctx context.Context, r *dto.MemoryGetPreferenceReq,
) (*dto.HTTPResponse[*dto.MemoryGetPreferenceRsp], error) {
	value, err := h.service.Preferences.GetPreference(ctx, h.actor(ctx))
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryGetPreferenceRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryGetPreferenceRsp{
		Preference: value,
		UsedChars:  utf8.RuneCountInString(value.Body),
		MaxChars:   constant.MemoryPreferenceLimit,
	}, nil)
}

func (h MemoryHandler) HandleMemoryPutPreference(
	ctx context.Context, r *dto.MemoryPutPreferenceReq,
) (*dto.HTTPResponse[*dto.MemoryPutPreferenceRsp], error) {
	if r.Body == nil {
		return response.WrapHTTPResponse(&dto.MemoryPutPreferenceRsp{
			MemoryResult: memoryResult(ierr.ErrBadRequest),
		}, nil)
	}
	value, err := h.service.Preferences.PutPreference(ctx, h.actor(ctx), r.Body.Body, r.Body.ExpectedVersion)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryPutPreferenceRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryPutPreferenceRsp{
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
	}, nil)
}

func (h MemoryHandler) HandleMemoryClearPreference(
	ctx context.Context, r *dto.MemoryClearPreferenceReq,
) (*dto.HTTPResponse[*dto.MemoryClearPreferenceRsp], error) {
	value, err := h.service.Preferences.ClearPreference(ctx, h.actor(ctx), r.ExpectedVersion)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryClearPreferenceRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryClearPreferenceRsp{
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
	}, nil)
}

func (h MemoryHandler) HandleMemoryQuota(
	ctx context.Context, r *dto.MemoryQuotaReq,
) (*dto.HTTPResponse[*dto.MemoryQuotaRsp], error) {
	value, err := h.service.Reader.Quota(ctx, h.actor(ctx), r.Project)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryQuotaRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryQuotaRsp{QuotaReport: value}, nil)
}

func (h MemoryHandler) HandleMemoryList(
	ctx context.Context, r *dto.MemoryListReq,
) (*dto.HTTPResponse[*dto.MemoryListRsp], error) {
	filter := m.Filter{Page: m.Page{Limit: r.Limit, Cursor: r.Cursor}, Kind: r.Kind, Status: r.Status}
	value, err := h.service.Reader.List(ctx, h.actor(ctx), r.Project, filter)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryListRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryListRsp{EntryPage: value}, nil)
}

func (h MemoryHandler) HandleMemoryGet(
	ctx context.Context, r *dto.MemoryGetReq,
) (*dto.HTTPResponse[*dto.MemoryGetRsp], error) {
	value, err := h.service.Reader.Get(ctx, h.actor(ctx), r.Project, r.ID, expectedMemoryVersion(r.ExpectedVersion))
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryGetRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryGetRsp{Entry: value, Project: strings.TrimSpace(r.Project)}, nil)
}

func (h MemoryHandler) HandleMemoryPublish(
	ctx context.Context, r *dto.MemoryPublishReq,
) (*dto.HTTPResponse[*dto.MemoryPublishRsp], error) {
	if r.Body == nil {
		return response.WrapHTTPResponse(&dto.MemoryPublishRsp{
			MemoryResult: memoryResult(ierr.ErrBadRequest),
		}, nil)
	}
	input := m.PublishInput{
		RequestID:              r.Body.RequestID,
		ExpectedProjectVersion: r.Body.ExpectedProjectVersion,
		Kind:                   r.Body.Kind,
		Text:                   m.Text{Title: r.Body.Title, Description: r.Body.Description, Body: r.Body.Body},
	}
	value, err := h.service.Writer.Publish(ctx, h.actor(ctx), r.Project, input)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryPublishRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryPublishRsp{
		ID:               value.ID,
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
		Project:          strings.TrimSpace(r.Project),
	}, nil)
}

func (h MemoryHandler) HandleMemoryUpdate(
	ctx context.Context, r *dto.MemoryUpdateReq,
) (*dto.HTTPResponse[*dto.MemoryUpdateRsp], error) {
	if r.Body == nil {
		return response.WrapHTTPResponse(&dto.MemoryUpdateRsp{
			MemoryResult: memoryResult(ierr.ErrBadRequest),
		}, nil)
	}
	patch := m.EntryPatch{
		Title: r.Body.Title, Description: r.Body.Description,
		Body: r.Body.Body, Status: r.Body.Status,
	}
	value, err := h.service.Writer.Update(ctx, h.actor(ctx), r.Project, r.ID, r.Body.ExpectedVersion, patch)
	if err != nil {
		return response.WrapHTTPResponse(&dto.MemoryUpdateRsp{MemoryResult: memoryResult(err)}, nil)
	}
	return response.WrapHTTPResponse(&dto.MemoryUpdateRsp{
		ID:               value.ID,
		MemoryWriteStamp: dto.MemoryWriteStamp{Version: value.Version, UpdatedAt: value.UpdatedAt},
		Project:          strings.TrimSpace(r.Project),
	}, nil)
}

func (h MemoryHandler) HandleMemoryDelete(
	ctx context.Context, r *dto.MemoryDeleteReq,
) (*dto.HTTPResponse[*dto.MemoryDeleteRsp], error) {
	err := h.service.Writer.Delete(ctx, h.actor(ctx), r.Project, r.ID, r.ExpectedVersion)
	return response.WrapHTTPResponse(&dto.MemoryDeleteRsp{MemoryResult: memoryResult(err)}, nil)
}
