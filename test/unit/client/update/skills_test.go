package update

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hcd233/aris-mass/internal/client/update"
	"github.com/hcd233/aris-mass/internal/common/constant"
)

func TestDownloadSkillsPinsVersion(t *testing.T) {
	const (
		archive = "release archive"
		latest  = "/mirror/releases/latest/download"
		pinned  = "/mirror/releases/download/v1.2.3/aris-skills.tar.gz"
	)
	for _, requested := range []string{"latest", "v1.2.3"} {
		t.Run(requested, func(t *testing.T) {
			mux := http.NewServeMux()
			if requested == "latest" {
				mux.HandleFunc("HEAD "+latest+"/aris-skills.tar.gz", func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, pinned, http.StatusFound)
				})
			}
			mux.HandleFunc("GET "+pinned, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, archive)
			})
			mux.HandleFunc("GET "+pinned+".sha256", func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, "%x  aris-skills.tar.gz\n", sha256.Sum256([]byte(archive)))
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			t.Setenv(constant.ArisClientUpdateBaseURLEnv, server.URL+latest+"/")

			got, tag, err := update.DownloadSkills(t.Context(), requested)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != archive || tag != "v1.2.3" {
				t.Fatalf("got archive %q with tag %q", got, tag)
			}
		})
	}
}

func TestDownloadSkillsRejectsInvalidVersionBeforeRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request for invalid version: %s", r.URL)
	}))
	defer server.Close()
	t.Setenv(constant.ArisClientUpdateBaseURLEnv, server.URL)
	for _, version := range []string{"", "1.2.3", "v1", "v1.2", "v+1.2.3", "v1.2.3-beta", "v1.2.3/..", "latest?x=y"} {
		if _, _, err := update.DownloadSkills(t.Context(), version); err == nil {
			t.Errorf("accepted invalid version %q", version)
		}
	}
}

func TestDownloadSkillsRejectsInvalidLatestTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/aris-skills.tar.gz" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		http.Redirect(w, r, "/releases/download/v2/aris-skills.tar.gz", http.StatusFound)
	}))
	defer server.Close()
	t.Setenv(constant.ArisClientUpdateBaseURLEnv, server.URL)
	if _, _, err := update.DownloadSkills(t.Context(), "latest"); err == nil {
		t.Fatal("accepted incomplete latest tag")
	}
}

func TestDownloadSkillsRejectsInvalidRelease(t *testing.T) {
	const archive = "release archive"
	oversized := strings.Repeat("x", (4<<20)+1)
	checksum := func(data string) string {
		return fmt.Sprintf("%x  aris-skills.tar.gz\n", sha256.Sum256([]byte(data)))
	}
	for _, tc := range []struct {
		name   string
		data   string
		digest string
	}{
		{name: "checksum mismatch", data: archive, digest: checksum("other")},
		{name: "wrong asset", data: archive, digest: strings.ReplaceAll(checksum(archive), "skills", "binary")},
		{name: "oversized archive", data: oversized, digest: checksum(oversized)},
		{name: "oversized checksum", data: archive, digest: checksum(archive) + strings.Repeat(" ", 4<<10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/download/v1.2.3/aris-skills.tar.gz":
					_, _ = io.WriteString(w, tc.data)
				case "/releases/download/v1.2.3/aris-skills.tar.gz.sha256":
					_, _ = io.WriteString(w, tc.digest)
				default:
					t.Errorf("unexpected request: %s", r.URL)
				}
			}))
			defer server.Close()
			t.Setenv(constant.ArisClientUpdateBaseURLEnv, server.URL)

			got, tag, err := update.DownloadSkills(t.Context(), "v1.2.3")
			if err == nil || got != nil || tag != "" {
				t.Errorf("received %d bytes for tag %q, error %v", len(got), tag, err)
			}
		})
	}
}
