package memory_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hcd233/aris-mass/internal/client/api"
	"github.com/hcd233/aris-mass/internal/client/config"
	m "github.com/hcd233/aris-mass/internal/client/memory"
	"github.com/hcd233/aris-mass/internal/dto"
)

func TestMemoryCredentials(t *testing.T) {
	t.Parallel()
	var redirected atomic.Bool
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			redirected.Store(true)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer main", "Bearer dedicated":
			if _, err := io.WriteString(w, `{"userId":1}`); err != nil {
				t.Error(err)
			}
		case "Bearer another":

			if _, err := io.WriteString(w, `{"userId":2}`); err != nil {
				t.Error(err)
			}
		case "Bearer redirect":
			http.Redirect(w, r, "/target", http.StatusFound)
		default:

			if _, err := io.WriteString(w, `{"error":{"code":10002,"message":"SECRET"}}`); err != nil {
				t.Error(err)
			}
		}
	}))
	defer h.Close()
	for _, secret := range []string{"", "dedicated", "another", "redirect", "bad"} {
		_, id, e := m.ResolveClient(t.Context(), config.Config{Host: h.URL, APIKey: "main", MemoryAPIKey: secret}, h.Client())
		wantOK := secret == "" || secret == "dedicated"
		if wantOK != (e == nil) || e == nil && id.UserID != 1 || e != nil && strings.Contains(e.Error(), "SECRET") {
			t.Fatal(id, e)
		}
	}
	if redirected.Load() {
		t.Fatal("redirect followed")
	}
}

func TestMemoryInvalidAcknowledgment(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "{}"); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	client := api.New(srv.URL, "fake", srv.Client())
	if _, err := client.MemoryPublish(t.Context(), &dto.MemoryPublishReq{Project: "demo", Body: &dto.MemoryPublishReqBody{}}); err == nil {
		t.Error("empty publish acknowledgment")
	}
	if _, err := client.MemoryCreateProject(t.Context(), &dto.MemoryCreateProjectReq{Body: &dto.MemoryCreateProjectReqBody{Name: "demo"}}); err == nil {
		t.Error("empty project acknowledgment")
	}
}
