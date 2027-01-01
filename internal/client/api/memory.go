package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	"github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
)

type MemoryError struct {
	*dto.MemoryDiagnostic
	TraceID         string              `json:"traceId,omitempty"`
	PreviousReceipt *memoryview.Receipt `json:"previousReceipt,omitempty"`
}

func (e *MemoryError) Error() string { return e.Reason }

type memoryResponse interface{ Result() dto.MemoryResult }

func (c *Client) memoryRequest(ctx context.Context, method, path string, q url.Values, payload []byte, out memoryResponse) (err error) {
	endpoint := c.baseURL + constant.CLIAPIPrefix + path
	if len(q) > constant.ClientEmptyLength {
		endpoint += constant.ClientAPIQuerySeparator + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return ierr.ErrBadRequest
	}
	req.Header.Set(constant.HTTPHeaderAuthorization, constant.HTTPAuthBearerPrefix+c.apiKey)
	if payload != nil {
		req.Header.Set(constant.HTTPHeaderContentType, constant.HTTPContentTypeJSON)
	}
	transport := *c.http
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var trace string
	failure := func(reason string) error {
		return &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: reason}, TraceID: trace}
	}
	rsp, err := transport.Do(req)
	if err != nil {
		return failure(constant.MemoryRequestFailed)
	}
	trace = responseTraceID(rsp.Header)
	defer func() {
		if closeErr := rsp.Body.Close(); closeErr != nil && err == nil {
			err = failure(constant.MemoryRequestFailed)
		}
	}()
	if rsp.StatusCode < http.StatusOK || rsp.StatusCode >= http.StatusMultipleChoices {
		return failure(constant.MemoryHTTPError)
	}
	data, err := io.ReadAll(io.LimitReader(rsp.Body, constant.ClientModelsListMaxBodyBytes+constant.ClientOverflowProbeBytes))
	if err != nil ||
		len(data) > constant.ClientModelsListMaxBodyBytes ||
		len(data) == constant.ClientEmptyLength ||
		data[constant.ClientAPIFirstByteIndex] != '{' ||
		sonic.Unmarshal(data, out) != nil {
		return failure(constant.MemoryInvalidResponse)
	}
	result := out.Result()
	if result.Error != nil {
		if result.Diagnostic != nil {
			return &MemoryError{MemoryDiagnostic: result.Diagnostic, TraceID: trace}
		}
		switch result.Error.Code {
		case constant.MemoryUnauthorizedCode:
			return failure(constant.MemoryUnauthorized)
		case constant.MemoryDeniedCode:
			return failure(constant.MemoryDenied)
		}
		return failure(constant.MemoryRequestFailed)
	}
	return nil
}

func queryMemory(
	ctx context.Context,
	c *Client,
	method, path string,
	q url.Values,
	out memoryResponse,
	valid func() bool,
) error {
	if err := c.memoryRequest(ctx, method, path, q, nil, out); err != nil {
		return err
	}
	if valid != nil && !valid() {
		return invalidMemoryResponseError()
	}
	return nil
}

func bodyMemory(
	ctx context.Context,
	c *Client,
	method, path string,
	q url.Values,
	body any,
	out memoryResponse,
	valid func() bool,
) error {
	payload, err := sonic.Marshal(body)
	if err != nil {
		return ierr.ErrDTOMarshal
	}
	if err := c.memoryRequest(ctx, method, path, q, payload, out); err != nil {
		return err
	}
	if valid != nil && !valid() {
		return invalidMemoryResponseError()
	}
	return nil
}

func invalidMemoryResponseError() error {
	return &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: constant.MemoryInvalidResponse}}
}

func hasMemoryWriteStamp(version int64, updatedAt time.Time) bool {
	return version > constant.ClientAPIUnsetQueryValue && !updatedAt.IsZero()
}

func (c *Client) MemoryIdentity(ctx context.Context, _ *dto.MemoryIdentityReq) (*dto.MemoryIdentityRsp, error) {
	var out dto.MemoryIdentityRsp
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryIdentityRoutePath, nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryCreation(ctx context.Context, r *dto.MemoryCreationReq) (*dto.MemoryCreationRsp, error) {
	var out dto.MemoryCreationRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPIOperationQuery, r.Type),
		requiredQueryField(constant.ClientAPIProjectQuery, r.Project),
		requiredQueryField(constant.ClientAPIRequestIDQuery, r.RequestID),
	)
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryCreationRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryCreateProject(ctx context.Context, r *dto.MemoryCreateProjectReq) (*dto.MemoryCreateProjectRsp, error) {
	var out dto.MemoryCreateProjectRsp
	if err := bodyMemory(ctx, c, http.MethodPost, constant.MemoryCreateProjectRoutePath, nil, r.Body, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt) && out.Name != constant.EmptyString
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryListProjects(ctx context.Context, r *dto.MemoryListProjectsReq) (*dto.MemoryListProjectsRsp, error) {
	var out dto.MemoryListProjectsRsp
	q := buildQueryFields(optionalIntQueryField(constant.ClientAPILimitQuery, int64(r.Limit)), requiredQueryField(constant.ClientAPICursorQuery, r.Cursor))
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryListProjectsRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryGetProject(ctx context.Context, r *dto.MemoryGetProjectReq) (*dto.MemoryGetProjectRsp, error) {
	var out dto.MemoryGetProjectRsp
	q := buildQueryFields(requiredQueryField(constant.ClientAPINameQuery, r.Name))
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryCreateProjectRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryUpdateProject(ctx context.Context, r *dto.MemoryUpdateProjectReq) (*dto.MemoryUpdateProjectRsp, error) {
	var out dto.MemoryUpdateProjectRsp
	q := buildQueryFields(requiredQueryField(constant.ClientAPINameQuery, r.Name))
	if err := bodyMemory(ctx, c, http.MethodPatch, constant.MemoryCreateProjectRoutePath, q, r.Body, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt) && out.Name != constant.EmptyString
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryDeleteProject(ctx context.Context, r *dto.MemoryDeleteProjectReq) (*dto.MemoryDeleteProjectRsp, error) {
	var out dto.MemoryDeleteProjectRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPINameQuery, r.Name),
		requiredIntQueryField(constant.ClientAPIExpectedVersionQuery, r.ExpectedVersion),
	)
	if err := queryMemory(ctx, c, http.MethodDelete, constant.MemoryCreateProjectRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryGetPreference(ctx context.Context, _ *dto.MemoryGetPreferenceReq) (*dto.MemoryGetPreferenceRsp, error) {
	var out dto.MemoryGetPreferenceRsp
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryGetPreferenceRoutePath, nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryPutPreference(ctx context.Context, r *dto.MemoryPutPreferenceReq) (*dto.MemoryPutPreferenceRsp, error) {
	var out dto.MemoryPutPreferenceRsp
	if err := bodyMemory(ctx, c, http.MethodPut, constant.MemoryGetPreferenceRoutePath, nil, r.Body, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt)
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryClearPreference(ctx context.Context, r *dto.MemoryClearPreferenceReq) (*dto.MemoryClearPreferenceRsp, error) {
	var out dto.MemoryClearPreferenceRsp
	q := buildQueryFields(requiredIntQueryField(constant.ClientAPIExpectedVersionQuery, r.ExpectedVersion))
	if err := queryMemory(ctx, c, http.MethodDelete, constant.MemoryGetPreferenceRoutePath, q, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt)
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryQuota(ctx context.Context, r *dto.MemoryQuotaReq) (*dto.MemoryQuotaRsp, error) {
	var out dto.MemoryQuotaRsp
	q := buildQueryFields(requiredQueryField(constant.ClientAPIProjectQuery, r.Project))
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryQuotaRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryList(ctx context.Context, r *dto.MemoryListReq) (*dto.MemoryListRsp, error) {
	var out dto.MemoryListRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPIProjectQuery, r.Project),
		optionalIntQueryField(constant.ClientAPILimitQuery, int64(r.Limit)),
		requiredQueryField(constant.ClientAPICursorQuery, r.Cursor),
		optionalTextQueryField(constant.ClientAPIKindQuery, string(r.Kind)),
		optionalTextQueryField(constant.ClientAPIStatusQuery, string(r.Status)),
	)
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryListRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryGet(ctx context.Context, r *dto.MemoryGetReq) (*dto.MemoryGetRsp, error) {
	var out dto.MemoryGetRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPIProjectQuery, r.Project),
		requiredQueryField(constant.ClientAPIEntryIDQuery, r.ID),
		optionalIntQueryField(constant.ClientAPIExpectedVersionQuery, r.ExpectedVersion),
	)
	if err := queryMemory(ctx, c, http.MethodGet, constant.MemoryGetRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryPublish(ctx context.Context, r *dto.MemoryPublishReq) (*dto.MemoryPublishRsp, error) {
	var out dto.MemoryPublishRsp
	q := buildQueryFields(requiredQueryField(constant.ClientAPIProjectQuery, r.Project))
	if err := bodyMemory(ctx, c, http.MethodPost, constant.MemoryGetRoutePath, q, r.Body, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt) && out.ID != constant.EmptyString && out.Project == r.Project
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryUpdate(ctx context.Context, r *dto.MemoryUpdateReq) (*dto.MemoryUpdateRsp, error) {
	var out dto.MemoryUpdateRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPIProjectQuery, r.Project),
		requiredQueryField(constant.ClientAPIEntryIDQuery, r.ID),
	)
	if err := bodyMemory(ctx, c, http.MethodPatch, constant.MemoryGetRoutePath, q, r.Body, &out, func() bool {
		return hasMemoryWriteStamp(out.Version, out.UpdatedAt) && out.ID != constant.EmptyString && out.Project == r.Project
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) MemoryDelete(ctx context.Context, r *dto.MemoryDeleteReq) (*dto.MemoryDeleteRsp, error) {
	var out dto.MemoryDeleteRsp
	q := buildQueryFields(
		requiredQueryField(constant.ClientAPIProjectQuery, r.Project),
		requiredQueryField(constant.ClientAPIEntryIDQuery, r.ID),
		requiredIntQueryField(constant.ClientAPIExpectedVersionQuery, r.ExpectedVersion),
	)
	if err := queryMemory(ctx, c, http.MethodDelete, constant.MemoryGetRoutePath, q, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}
