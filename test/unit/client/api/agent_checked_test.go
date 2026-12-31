package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	clientapi "github.com/hcd233/aris-maas/internal/client/api"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

const agentTestTraceID = "11111111-1111-4111-8111-111111111111"

func newAgentStubClient(t *testing.T, path string, status int, traceID, body string) *clientapi.AgentClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			t.Errorf("request path = %q, want %q", r.URL.Path, path)
		}
		if r.Header.Get("X-Aris-Device") == "" {
			t.Error("missing device header")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("unexpected authorization header: %q", got)
		}
		if traceID != "" {
			w.Header().Set(constant.HTTPHeaderTraceID, traceID)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	client, err := clientapi.NewAgentClient(srv.URL, "test-key", [32]byte{})
	if err != nil {
		t.Fatalf("NewAgentClient: %v", err)
	}
	return client
}

func TestAgentCheckedValidResponses(t *testing.T) {
	t.Parallel()

	t.Run("register", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentRegisterPath, http.StatusOK, agentTestTraceID,
			`{"machineId":"machine-1","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":15,"offlineSeconds":60,"catalogRevisions":{"codex":1}}`)
		out, err := c.Register(t.Context(), wire.RegisterInput{BootID: "boot"})
		if err != nil {
			t.Fatalf("Register error: %v", err)
		}
		if out.MachineID != "machine-1" || out.HeartbeatSeconds != 15 || out.CatalogRevisions["codex"] != 1 {
			t.Fatalf("unexpected register result: %+v", out)
		}
	})

	t.Run("report staged ahead", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentReportPath, http.StatusOK, agentTestTraceID,
			`{"generation":7,"nextPart":2,"committed":false}`)
		out, err := c.Report(t.Context(), wire.ReportInput{Generation: 7, Part: 1, Parts: 3})
		if err != nil {
			t.Fatalf("Report error: %v", err)
		}
		if out.Generation != 7 || out.NextPart != 2 || out.Committed {
			t.Fatalf("unexpected report result: %+v", out)
		}
	})

	t.Run("report final page committed", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentReportPath, http.StatusOK, "",
			`{"generation":7,"nextPart":3,"committed":true}`)
		out, err := c.Report(t.Context(), wire.ReportInput{Generation: 7, Part: 2, Parts: 3})
		if err != nil || !out.Committed || out.NextPart != 3 {
			t.Fatalf("unexpected report result: %+v, %v", out, err)
		}
	})

	t.Run("poll null task", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentPollPath, http.StatusOK, agentTestTraceID,
			`{"task":null,"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`)
		out, err := c.Poll(t.Context(), wire.PollInput{BootID: "boot"})
		if err != nil {
			t.Fatalf("Poll error: %v", err)
		}
		if out.Task != nil || out.Leases == nil || out.CatalogRevisions == nil {
			t.Fatalf("unexpected poll result: %+v", out)
		}
	})

	t.Run("poll with task", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentPollPath, http.StatusOK, agentTestTraceID,
			`{"task":{"taskId":"t1","action":"create","machineId":"m1","harness":"codex","workspaceId":"w1"},"serverTime":"2026-12-31T12:00:00Z","leases":[{"taskId":"t1","remainingMs":1000}],"catalogRevisions":{"pi":2}}`)
		out, err := c.Poll(t.Context(), wire.PollInput{BootID: "boot"})
		if err != nil {
			t.Fatalf("Poll error: %v", err)
		}
		if out.Task == nil || out.Task.TaskID != "t1" || len(out.Leases) != 1 {
			t.Fatalf("unexpected poll task: %+v", out)
		}
	})

	t.Run("offline", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentOfflinePath, http.StatusOK, agentTestTraceID, `{"offline":true}`)
		out, err := c.Offline(t.Context(), wire.OfflineInput{BootID: "boot"})
		if err != nil || !out.Offline {
			t.Fatalf("Offline result = %+v, err = %v", out, err)
		}
	})
}

func TestAgentCheckedBusinessValidation(t *testing.T) {
	t.Parallel()

	t.Run("register invalid bodies", func(t *testing.T) {
		t.Parallel()
		bodies := map[string]string{
			"missing catalog revisions":  `{"machineId":"m1","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":15,"offlineSeconds":60}`,
			"null catalog revisions":     `{"machineId":"m1","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":15,"offlineSeconds":60,"catalogRevisions":null}`,
			"heartbeat too small":        `{"machineId":"m1","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":0,"offlineSeconds":60,"catalogRevisions":{}}`,
			"offline interval too small": `{"machineId":"m1","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":15,"offlineSeconds":0,"catalogRevisions":{}}`,
			"empty machine id":           `{"machineId":"","serverTime":"2026-12-31T12:00:00Z","heartbeatSeconds":15,"offlineSeconds":60,"catalogRevisions":{}}`,
			"zero server time":           `{"machineId":"m1","heartbeatSeconds":15,"offlineSeconds":60,"catalogRevisions":{}}`,
		}
		for name, body := range bodies {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := newAgentStubClient(t, constant.ArisClientAgentRegisterPath, http.StatusOK, agentTestTraceID, body)
				out, err := c.Register(t.Context(), wire.RegisterInput{BootID: "boot"})
				if !errors.Is(err, ierr.ErrProxyResponse) {
					t.Fatalf("expected zero result and ErrProxyResponse, got %+v, %v", out, err)
				}
				if out.MachineID != "" || !out.ServerTime.IsZero() || clientapi.TraceID(err) != agentTestTraceID {
					t.Fatalf("expected zero result with trace id, got %+v trace=%q", out, clientapi.TraceID(err))
				}
			})
		}
	})

	t.Run("report invalid bodies", func(t *testing.T) {
		t.Parallel()
		in := wire.ReportInput{Generation: 7, Part: 1, Parts: 3}
		bodies := map[string]string{
			"next part not advanced":   `{"generation":7,"nextPart":1,"committed":false}`,
			"next part beyond parts":   `{"generation":7,"nextPart":4,"committed":false}`,
			"final page not committed": `{"generation":7,"nextPart":3,"committed":false}`,
			"early page committed":     `{"generation":7,"nextPart":2,"committed":true}`,
			"generation mismatch":      `{"generation":8,"nextPart":2,"committed":false}`,
		}
		for name, body := range bodies {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := newAgentStubClient(t, constant.ArisClientAgentReportPath, http.StatusOK, agentTestTraceID, body)
				out, err := c.Report(t.Context(), in)
				if !errors.Is(err, ierr.ErrProxyResponse) || out != (wire.ReportResult{}) {
					t.Fatalf("expected zero result and ErrProxyResponse, got %+v, %v", out, err)
				}
				if clientapi.TraceID(err) != agentTestTraceID {
					t.Fatalf("trace id = %q, want %q", clientapi.TraceID(err), agentTestTraceID)
				}
			})
		}
	})

	t.Run("poll invalid bodies", func(t *testing.T) {
		t.Parallel()
		bodies := map[string]string{
			"zero server time":        `{"task":null,"leases":[],"catalogRevisions":{}}`,
			"nil leases":              `{"task":null,"serverTime":"2026-12-31T12:00:00Z","catalogRevisions":{}}`,
			"nil catalog revisions":   `{"task":null,"serverTime":"2026-12-31T12:00:00Z","leases":[]}`,
			"task missing machine id": `{"task":{"taskId":"t1","action":"create","harness":"codex","workspaceId":"w1"},"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`,
			"task missing harness":    `{"task":{"taskId":"t1","action":"create","machineId":"m1","workspaceId":"w1"},"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`,
			"task missing workspace":  `{"task":{"taskId":"t1","action":"create","machineId":"m1","harness":"codex"},"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`,
			"task missing task id":    `{"task":{"action":"create","machineId":"m1","harness":"codex","workspaceId":"w1"},"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`,
			"task missing action":     `{"task":{"taskId":"t1","machineId":"m1","harness":"codex","workspaceId":"w1"},"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`,
		}
		for name, body := range bodies {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := newAgentStubClient(t, constant.ArisClientAgentPollPath, http.StatusOK, agentTestTraceID, body)
				out, err := c.Poll(t.Context(), wire.PollInput{BootID: "boot"})
				if !errors.Is(err, ierr.ErrProxyResponse) || out.Task != nil || !out.ServerTime.IsZero() || out.Leases != nil {
					t.Fatalf("expected zero poll result and ErrProxyResponse, got %+v, %v", out, err)
				}
				if clientapi.TraceID(err) != agentTestTraceID {
					t.Fatalf("trace id = %q, want %q", clientapi.TraceID(err), agentTestTraceID)
				}
			})
		}
	})

	t.Run("offline false body", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentOfflinePath, http.StatusOK, agentTestTraceID, `{"offline":false}`)
		out, err := c.Offline(t.Context(), wire.OfflineInput{BootID: "boot"})
		if !errors.Is(err, ierr.ErrProxyResponse) || out.Offline {
			t.Fatalf("expected zero offline result and ErrProxyResponse, got %+v, %v", out, err)
		}
		if clientapi.TraceID(err) != agentTestTraceID {
			t.Fatalf("trace id = %q, want %q", clientapi.TraceID(err), agentTestTraceID)
		}
	})

	t.Run("validation failure without trace header returns bare sentinel", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentOfflinePath, http.StatusOK, "", `{"offline":false}`)
		_, err := c.Offline(t.Context(), wire.OfflineInput{BootID: "boot"})
		if err != ierr.ErrProxyResponse || clientapi.TraceID(err) != "" {
			t.Fatalf("expected bare ErrProxyResponse without trace, got %v", err)
		}
	})
}

func TestAgentCheckedTransportAndEnvelopeErrors(t *testing.T) {
	t.Parallel()

	t.Run("http 503 returns proxy send with trace and does not run validation", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentPollPath, http.StatusServiceUnavailable, agentTestTraceID, "upstream down")
		_, err := c.Poll(t.Context(), wire.PollInput{BootID: "boot"})
		if !errors.Is(err, ierr.ErrProxySend) || errors.Is(err, ierr.ErrProxyResponse) {
			t.Fatalf("expected ErrProxySend from transport, got %v", err)
		}
		if clientapi.TraceID(err) != agentTestTraceID {
			t.Fatalf("trace id = %q, want %q", clientapi.TraceID(err), agentTestTraceID)
		}
	})

	t.Run("http 401 returns unauthorized", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentOfflinePath, http.StatusUnauthorized, agentTestTraceID, "denied")
		_, err := c.Offline(t.Context(), wire.OfflineInput{BootID: "boot"})
		if !errors.Is(err, ierr.ErrUnauthorized) || clientapi.TraceID(err) != agentTestTraceID {
			t.Fatalf("expected ErrUnauthorized with trace, got %v", err)
		}
	})

	t.Run("report missing committed rejected by transport before valid", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentReportPath, http.StatusOK, agentTestTraceID,
			`{"generation":7,"nextPart":2}`)
		_, err := c.Report(t.Context(), wire.ReportInput{Generation: 7, Part: 1, Parts: 3})
		if !errors.Is(err, ierr.ErrProxyResponse) || clientapi.TraceID(err) != agentTestTraceID {
			t.Fatalf("expected envelope ErrProxyResponse with trace, got %v", err)
		}
	})

	t.Run("poll missing task key rejected by transport before valid", func(t *testing.T) {
		t.Parallel()
		c := newAgentStubClient(t, constant.ArisClientAgentPollPath, http.StatusOK, agentTestTraceID,
			`{"serverTime":"2026-12-31T12:00:00Z","leases":[],"catalogRevisions":{}}`)
		_, err := c.Poll(t.Context(), wire.PollInput{BootID: "boot"})
		if !errors.Is(err, ierr.ErrProxyResponse) || clientapi.TraceID(err) != agentTestTraceID {
			t.Fatalf("expected envelope ErrProxyResponse with trace, got %v", err)
		}
	})
}
