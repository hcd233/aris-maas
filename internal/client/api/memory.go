package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
	"github.com/hcd233/aris-mass/internal/dto"
)

type MemoryError struct {
	*dto.MemoryDiagnostic
	TraceID string `json:"traceId,omitempty"`
}

func (e *MemoryError) Error() string { return e.Reason }

type memoryResponse interface{ Result() dto.MemoryResult }

func (c *Client) memoryRequest(ctx context.Context, method, path string, q url.Values, payload []byte, out memoryResponse) (err error) {
	endpoint := c.baseURL + constant.CLIAPIPrefix + path
	if len(q) > emptyLength {
		endpoint += querySeparator + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return ierr.ErrBadRequest
	}
	req.Header.Set(constant.HTTPHeaderAuthorization, constant.HTTPAuthBearerPrefix+c.apiKey)
	if payload != nil {
		req.Header.Set(contentTypeHeader, jsonContentType)
	}
	transport := *c.http
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var trace string
	failure := func(reason string) error {
		return &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: reason}, TraceID: trace}
	}
	rsp, err := transport.Do(req)
	if err != nil {
		return failure(memoryRequestFailed)
	}
	trace = responseTraceID(rsp.Header)
	defer func() {
		if closeErr := rsp.Body.Close(); closeErr != nil && err == nil {
			err = failure(memoryRequestFailed)
		}
	}()
	if rsp.StatusCode < http.StatusOK || rsp.StatusCode >= http.StatusMultipleChoices {
		return failure(memoryHTTPError)
	}
	data, err := io.ReadAll(io.LimitReader(rsp.Body, clientModelsListMaxBodyBytes+overflowProbeBytes))
	if err != nil || len(data) > clientModelsListMaxBodyBytes || len(data) == emptyLength || data[firstByteIndex] != '{' || sonic.Unmarshal(data, out) != nil {
		return failure(memoryInvalidResponse)
	}
	result := out.Result()
	if result.Error != nil {
		if result.Diagnostic != nil {
			return &MemoryError{MemoryDiagnostic: result.Diagnostic, TraceID: trace}
		}
		switch result.Error.Code {
		case memoryUnauthorizedCode:
			return failure(memoryUnauthorized)
		case memoryDeniedCode:
			return failure(memoryDenied)
		}
		return failure(memoryRequestFailed)
	}
	return nil
}

func (c *Client) MemoryIdentity(ctx context.Context, r *dto.MemoryIdentityReq) (*dto.MemoryIdentityRsp, error) {
	q := url.Values{}

	var out dto.MemoryIdentityRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryIdentityRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryCreation(ctx context.Context, r *dto.MemoryCreationReq) (*dto.MemoryCreationRsp, error) {
	q := url.Values{}
	q.Set(operationQuery, r.Type)
	q.Set(projectQuery, r.Project)
	q.Set(requestIDQuery, r.RequestID)

	var out dto.MemoryCreationRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryCreationRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryCreateProject(ctx context.Context, r *dto.MemoryCreateProjectReq) (*dto.MemoryCreateProjectRsp, error) {
	q := url.Values{}

	payload, err := sonic.Marshal(r.Body)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	var out dto.MemoryCreateProjectRsp
	if e := c.memoryRequest(ctx, http.MethodPost, constant.MemoryCreateProjectRoutePath, q, payload, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() || out.Name == emptyField {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryListProjects(ctx context.Context, r *dto.MemoryListProjectsReq) (*dto.MemoryListProjectsRsp, error) {
	q := url.Values{}
	if r.Limit != unsetQueryValue {
		q.Set(limitQuery, strconv.Itoa(r.Limit))
	}
	q.Set(cursorQuery, r.Cursor)

	var out dto.MemoryListProjectsRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryListProjectsRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryGetProject(ctx context.Context, r *dto.MemoryGetProjectReq) (*dto.MemoryGetProjectRsp, error) {
	q := url.Values{}
	q.Set(nameQuery, r.Name)

	var out dto.MemoryGetProjectRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryCreateProjectRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryUpdateProject(ctx context.Context, r *dto.MemoryUpdateProjectReq) (*dto.MemoryUpdateProjectRsp, error) {
	q := url.Values{}
	q.Set(nameQuery, r.Name)
	payload, err := sonic.Marshal(r.Body)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	var out dto.MemoryUpdateProjectRsp
	if e := c.memoryRequest(ctx, http.MethodPatch, constant.MemoryCreateProjectRoutePath, q, payload, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() || out.Name == emptyField {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryDeleteProject(ctx context.Context, r *dto.MemoryDeleteProjectReq) (*dto.MemoryDeleteProjectRsp, error) {
	q := url.Values{}
	q.Set(nameQuery, r.Name)
	q.Set(expectedVersionQuery, strconv.FormatInt(r.ExpectedVersion, decimalBase))

	var out dto.MemoryDeleteProjectRsp
	if e := c.memoryRequest(ctx, http.MethodDelete, constant.MemoryCreateProjectRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryGetPreference(ctx context.Context, r *dto.MemoryGetPreferenceReq) (*dto.MemoryGetPreferenceRsp, error) {
	q := url.Values{}

	var out dto.MemoryGetPreferenceRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryGetPreferenceRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryPutPreference(ctx context.Context, r *dto.MemoryPutPreferenceReq) (*dto.MemoryPutPreferenceRsp, error) {
	q := url.Values{}

	payload, err := sonic.Marshal(r.Body)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	var out dto.MemoryPutPreferenceRsp
	if e := c.memoryRequest(ctx, http.MethodPut, constant.MemoryGetPreferenceRoutePath, q, payload, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryClearPreference(ctx context.Context, r *dto.MemoryClearPreferenceReq) (*dto.MemoryClearPreferenceRsp, error) {
	q := url.Values{}
	q.Set(expectedVersionQuery, strconv.FormatInt(r.ExpectedVersion, decimalBase))

	var out dto.MemoryClearPreferenceRsp
	if e := c.memoryRequest(ctx, http.MethodDelete, constant.MemoryGetPreferenceRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryQuota(ctx context.Context, r *dto.MemoryQuotaReq) (*dto.MemoryQuotaRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)

	var out dto.MemoryQuotaRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryQuotaRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryList(ctx context.Context, r *dto.MemoryListReq) (*dto.MemoryListRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)
	if r.Limit != unsetQueryValue {
		q.Set(limitQuery, strconv.Itoa(r.Limit))
	}
	q.Set(cursorQuery, r.Cursor)
	if r.Kind != emptyField {
		q.Set(kindQuery, string(r.Kind))
	}
	if r.Status != emptyField {
		q.Set(statusQuery, string(r.Status))
	}

	var out dto.MemoryListRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryListRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryGet(ctx context.Context, r *dto.MemoryGetReq) (*dto.MemoryGetRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)
	q.Set(entryIDQuery, r.ID)
	if r.ExpectedVersion != unsetQueryValue {
		q.Set(expectedVersionQuery, strconv.FormatInt(r.ExpectedVersion, decimalBase))
	}

	var out dto.MemoryGetRsp
	if e := c.memoryRequest(ctx, http.MethodGet, constant.MemoryGetRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}

func (c *Client) MemoryPublish(ctx context.Context, r *dto.MemoryPublishReq) (*dto.MemoryPublishRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)
	payload, err := sonic.Marshal(r.Body)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	var out dto.MemoryPublishRsp
	if e := c.memoryRequest(ctx, http.MethodPost, constant.MemoryGetRoutePath, q, payload, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() || out.ID == emptyField || out.Project != r.Project {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryUpdate(ctx context.Context, r *dto.MemoryUpdateReq) (*dto.MemoryUpdateRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)
	q.Set(entryIDQuery, r.ID)
	payload, err := sonic.Marshal(r.Body)
	if err != nil {
		return nil, ierr.ErrDTOMarshal
	}
	var out dto.MemoryUpdateRsp
	if e := c.memoryRequest(ctx, http.MethodPatch, constant.MemoryGetRoutePath, q, payload, &out); e != nil {
		return nil, e
	}
	if out.Version <= unsetQueryValue || out.UpdatedAt.IsZero() || out.ID == emptyField || out.Project != r.Project {
		return nil, &MemoryError{MemoryDiagnostic: &dto.MemoryDiagnostic{Reason: memoryInvalidResponse}}
	}
	return &out, nil
}

func (c *Client) MemoryDelete(ctx context.Context, r *dto.MemoryDeleteReq) (*dto.MemoryDeleteRsp, error) {
	q := url.Values{}
	q.Set(projectQuery, r.Project)
	q.Set(entryIDQuery, r.ID)
	q.Set(expectedVersionQuery, strconv.FormatInt(r.ExpectedVersion, decimalBase))

	var out dto.MemoryDeleteRsp
	if e := c.memoryRequest(ctx, http.MethodDelete, constant.MemoryGetRoutePath, q, nil, &out); e != nil {
		return nil, e
	}
	return &out, nil
}
