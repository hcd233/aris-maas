package clientcmd_e2e

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type skillEntry struct {
	name string
	text string
	kind byte
}

func skillArchive(t *testing.T, entries []skillEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Size: int64(len(e.text)), Typeflag: e.kind, Mode: 0o644}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSkillRelease(t *testing.T) {
	t.Parallel()
	bin := buildClient(t, projectRoot(t), "")
	const name = "aris-test/SKILL.md"
	const body = "---\nname: aris-test\ndescription: published\n---\nrelease only\n"
	valid := skillEntry{name, body, tar.TypeReg}
	for _, tc := range []struct {
		label   string
		entries []skillEntry
		ok      bool
	}{
		{"pinned", []skillEntry{valid}, true},
		{"empty", nil, false},
		{"traversal", []skillEntry{valid, {"../outside", body, tar.TypeReg}}, false},
		{"other", []skillEntry{valid, {"aris-test/script", body, tar.TypeReg}}, false},
		{"duplicate", []skillEntry{valid, valid}, false},
		{"link", []skillEntry{{name, "", tar.TypeSymlink}}, false},
		{"wrong name", []skillEntry{{"aris-next/SKILL.md", body, tar.TypeReg}}, false},
		{"missing description", []skillEntry{{name, "---\nname: aris-test\n---\ntext", tar.TypeReg}}, false},
		{"oversize", []skillEntry{{name, body + strings.Repeat("a", 1024*1024), tar.TypeReg}}, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			t.Parallel()
			archive := skillArchive(t, tc.entries)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/download/v1.2.3/aris-skills.tar.gz":
					if _, err := w.Write(archive); err != nil {
						t.Error(err)
					}
				case "/releases/download/v1.2.3/aris-skills.tar.gz.sha256":
					if _, err := fmt.Fprintf(w, "%x  aris-skills.tar.gz\n", sha256.Sum256(archive)); err != nil {
						t.Error(err)
					}
				default:
					t.Error(r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			home := t.TempDir()
			dir := filepath.Join(home, "skills")
			cmd := exec.CommandContext(t.Context(), bin, "skill", "install", "--version", "v1.2.3", "--dir", dir, "--all")
			cmd.Env = []string{"HOME=" + home, "ARIS_UPDATE_BASE_URL=" + server.URL + "/releases/latest/download"}
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Fatalf("%v: %s", err, out)
			}
			if !tc.ok {
				if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
					t.Fatalf("unexpected files %v (%v)", files, err)
				}
				return
			}
			got, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || string(got) != body || !strings.Contains(string(out), "v1.2.3") {
				t.Fatalf("%s: %v %s", out, err, got)
			}
		})
	}
}
