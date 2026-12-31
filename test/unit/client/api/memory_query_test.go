package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/bytedance/sonic"
	clientapi "github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/dto"
)

const memoryTestStamp = "2026-12-31T12:00:00Z"

func TestMemoryQueryEncoding(t *testing.T) {
	t.Parallel()

	t.Run("identity sends bare get without content type", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodGet, constant.CLIAPIPrefix+constant.MemoryIdentityRoutePath, func(q url.Values) {
			if len(q) != 0 {
				t.Errorf("identity query = %v, want empty", q)
			}
		}, "", "{}")
		defer srv.Close()

		if _, err := clientapi.New(srv.URL, "test-key", nil).MemoryIdentity(t.Context(), &dto.MemoryIdentityReq{}); err != nil {
			t.Fatalf("MemoryIdentity error: %v", err)
		}
	})

	t.Run("list projects keeps empty cursor and omits zero limit", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodGet, constant.CLIAPIPrefix+constant.MemoryListProjectsRoutePath, func(q url.Values) {
			if _, ok := q["cursor"]; !ok {
				t.Error("cursor key must be present even when empty")
			}
			if _, ok := q["limit"]; ok {
				t.Error("zero limit must be omitted")
			}
		}, "", "{}")
		defer srv.Close()

		if _, err := clientapi.New(srv.URL, "test-key", nil).MemoryListProjects(t.Context(), &dto.MemoryListProjectsReq{}); err != nil {
			t.Fatalf("MemoryListProjects error: %v", err)
		}
	})

	t.Run("get omits zero expected version", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodGet, constant.CLIAPIPrefix+constant.MemoryGetRoutePath, func(q url.Values) {
			if _, ok := q["expectedVersion"]; ok {
				t.Error("get with zero expectedVersion must omit query key")
			}
			if q.Get("project") != "p" || q.Get("id") != "m1" {
				t.Errorf("unexpected query: %v", q)
			}
		}, "", "{}")
		defer srv.Close()

		if _, err := clientapi.New(srv.URL, "test-key", nil).MemoryGet(t.Context(), &dto.MemoryGetReq{Project: "p", ID: "m1"}); err != nil {
			t.Fatalf("MemoryGet error: %v", err)
		}
	})

	t.Run("delete keeps zero expected version", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodDelete, constant.CLIAPIPrefix+constant.MemoryGetRoutePath, func(q url.Values) {
			if q.Get("expectedVersion") != "0" {
				t.Errorf("delete expectedVersion = %q, want 0", q.Get("expectedVersion"))
			}
			if q.Get("project") != "p" || q.Get("id") != "m1" {
				t.Errorf("unexpected delete query: %v", q)
			}
		}, "", "{}")
		defer srv.Close()

		if _, err := clientapi.New(srv.URL, "test-key", nil).MemoryDelete(t.Context(), &dto.MemoryDeleteReq{Project: "p", ID: "m1"}); err != nil {
			t.Fatalf("MemoryDelete error: %v", err)
		}
	})

	t.Run("list filters only set enum values and non zero limit", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodGet, constant.CLIAPIPrefix+constant.MemoryListRoutePath, func(q url.Values) {
			if _, ok := q["kind"]; ok {
				t.Error("empty kind must be omitted")
			}
			if q.Get("status") != "open" {
				t.Errorf("status = %q", q.Get("status"))
			}
			if q.Get("limit") != "25" {
				t.Errorf("limit = %q, want 25", q.Get("limit"))
			}
		}, "", "{}")
		defer srv.Close()

		_, err := clientapi.New(srv.URL, "test-key", nil).MemoryList(t.Context(), &dto.MemoryListReq{
			Project: "p",
			Limit:   25,
			Status:  enum.TaskStatus("open"),
		})
		if err != nil {
			t.Fatalf("MemoryList error: %v", err)
		}
	})

	t.Run("publish sends body query and decodes stamp", func(t *testing.T) {
		t.Parallel()
		srv := newMemoryTestServer(t, http.MethodPost, constant.CLIAPIPrefix+constant.MemoryGetRoutePath, func(q url.Values) {
			if q.Get("project") != "p" {
				t.Errorf("project = %q", q.Get("project"))
			}
		}, `{"requestId":"req-1","title":"t","body":"b"}`, `{"version":7,"updatedAt":"2026-12-31T12:00:00Z","id":"m1","project":"p"}`)
		defer srv.Close()

		rsp, err := clientapi.New(srv.URL, "test-key", nil).MemoryPublish(t.Context(), &dto.MemoryPublishReq{
			Project: "p",
			Body:    &dto.MemoryPublishReqBody{RequestID: "req-1", Title: "t", Body: "b"},
		})
		if err != nil {
			t.Fatalf("MemoryPublish error: %v", err)
		}
		if rsp.Version != 7 || rsp.ID != "m1" || rsp.Project != "p" {
			t.Errorf("unexpected publish response: %+v", rsp)
		}
	})

	t.Run("nil publish body marshals as json null", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
			}
			if string(data) != "null" {
				t.Errorf("body = %q, want null", string(data))
			}
			if ct := r.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			_, _ = w.Write([]byte(`{"version":1,"updatedAt":"2026-12-31T12:00:00Z","id":"m1","project":"p"}`))
		}))
		defer srv.Close()

		_, err := clientapi.New(srv.URL, "test-key", nil).MemoryPublish(t.Context(), &dto.MemoryPublishReq{Project: "p"})
		if err != nil {
			t.Fatalf("MemoryPublish with nil body error: %v", err)
		}
	})
}

func TestMemoryResponseValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		run  func(c *clientapi.Client) error
	}{
		{
			name: "publish rejects project mismatch",
			body: `{"version":1,"updatedAt":"2026-12-31T12:00:00Z","id":"m1","project":"other"}`,
			run: func(c *clientapi.Client) error {
				_, err := c.MemoryPublish(t.Context(), &dto.MemoryPublishReq{Project: "p", Body: &dto.MemoryPublishReqBody{}})
				return err
			},
		},
		{
			name: "create project rejects empty name",
			body: `{"version":1,"updatedAt":"2026-12-31T12:00:00Z","name":""}`,
			run: func(c *clientapi.Client) error {
				_, err := c.MemoryCreateProject(t.Context(), &dto.MemoryCreateProjectReq{Body: &dto.MemoryCreateProjectReqBody{Name: "x"}})
				return err
			},
		},
		{
			name: "put preference rejects non positive version",
			body: `{"version":0,"updatedAt":"2026-12-31T12:00:00Z"}`,
			run: func(c *clientapi.Client) error {
				_, err := c.MemoryPutPreference(t.Context(), &dto.MemoryPutPreferenceReq{Body: &dto.MemoryPutPreferenceReqBody{Body: "b"}})
				return err
			},
		},
		{
			name: "clear preference rejects zero updated at",
			body: `{"version":2,"updatedAt":"0001-01-01T00:00:00Z"}`,
			run: func(c *clientapi.Client) error {
				_, err := c.MemoryClearPreference(t.Context(), &dto.MemoryClearPreferenceReq{ExpectedVersion: 1})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			err := tc.run(clientapi.New(srv.URL, "test-key", nil))
			var memErr *clientapi.MemoryError
			if !errors.As(err, &memErr) {
				t.Fatalf("err = %v, want *MemoryError", err)
			}
			if memErr.Reason != "invalid_response" || memErr.TraceID != "" {
				t.Errorf("diagnostic = (%q, %q), want (invalid_response, empty trace)", memErr.Reason, memErr.TraceID)
			}
		})
	}
}

func TestMemoryUpdatedAtDecodesRFC3339(t *testing.T) {
	t.Parallel()
	var stamp dto.MemoryWriteStamp
	if err := sonic.Unmarshal([]byte(`{"version":1,"updatedAt":"2026-12-31T12:00:00Z"}`), &stamp); err != nil {
		t.Fatalf("unmarshal stamp: %v", err)
	}
	if stamp.UpdatedAt.Format("2006-01-02T15:04:05Z") != memoryTestStamp {
		t.Fatalf("UpdatedAt = %v", stamp.UpdatedAt)
	}
}

func newMemoryTestServer(
	t *testing.T,
	method, path string,
	checkQuery func(url.Values),
	expectedBody, responseBody string,
) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.Path, method, path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		checkQuery(r.URL.Query())
		assertMemoryRequestBody(t, r, expectedBody)
		_, _ = w.Write([]byte(responseBody))
	}))
}

func assertMemoryRequestBody(t *testing.T, r *http.Request, expectedBody string) {
	t.Helper()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
		return
	}
	if expectedBody == "" {
		if len(data) != 0 {
			t.Errorf("unexpected request body: %q", string(data))
		}
		if ct := r.Header.Get("Content-Type"); ct != "" {
			t.Errorf("unexpected Content-Type %q on empty body", ct)
		}
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	var got, want map[string]any
	if err := sonic.Unmarshal(data, &got); err != nil {
		t.Errorf("request body is not JSON: %v (%s)", err, string(data))
	}
	if err := sonic.Unmarshal([]byte(expectedBody), &want); err != nil {
		t.Errorf("bad expected fixture: %v", err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("body field %s = %v, want %v", k, got[k], v)
		}
	}
}
