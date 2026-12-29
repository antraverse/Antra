package slskd

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	z.Close()
	return buf.Bytes()
}

// The pinned release is installed only when its SHA-256 matches; an archive entry that climbs out of
// the folder is refused.
func TestInstallChecksAndUnpacks(t *testing.T) {
	good := zipOf(t, map[string]string{exeName(): "bin", "wwwroot/index.html": "ui"})
	evil := zipOf(t, map[string]string{exeName(): "bin", "../escape.txt": "x"})
	var serve []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/"+Version+"/slskd-"+Version+"-test.zip") {
			w.WriteHeader(404)
			return
		}
		w.Write(serve)
	}))
	defer srv.Close()
	oldURL, oldP := releaseURL, platform
	t.Cleanup(func() { releaseURL, platform = oldURL, oldP; delete(releases, runtime.GOOS+"/test") })
	releaseURL, platform = srv.URL+"/", runtime.GOOS+"/test"
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

	m := New(t.TempDir())
	serve, releases[platform] = good, struct{ suffix, sha string }{"test", sum(evil)}
	if _, err := m.install(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a wrong checksum was accepted: %v", err)
	}
	serve, releases[platform] = evil, struct{ suffix, sha string }{"test", sum(evil)}
	if _, err := m.install(context.Background()); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("zip slip not refused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.dir, "escape.txt")); err == nil {
		t.Fatal("zip slip wrote outside the folder")
	}
	serve, releases[platform] = good, struct{ suffix, sha string }{"test", sum(good)}
	exe, err := m.install(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "bin" || filepath.Base(filepath.Dir(exe)) != Version {
		t.Fatalf("installed %s: %q", exe, b)
	}
	serve = nil // installed: no second download
	if again, err := m.install(context.Background()); err != nil || again != exe {
		t.Fatalf("reinstall: %s %v", again, err)
	}
}

// A password with quotes, a colon or a newline cannot break slskd.yml (v2's YAML injection), and the
// file is owner-only.
func TestConfigQuotesEverything(t *testing.T) {
	m := New(t.TempDir())
	pass := "p\"a: ss\nweb:\n  port: 1"
	if err := m.writeConfig(state{Port: 5099, Key: "k" + strings.Repeat("x", 20), WebPass: "w"}, "me", pass); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(m.dir, "app", "slskd.yml")
	b, _ := os.ReadFile(p)
	y := string(b)
	for _, want := range []string{`  password: "p\"a: ss\nweb:\n  port: 1"`, "  port: 5099", `  ip_address: "127.0.0.1"`, `cidr: "127.0.0.1/32,::1/128"`} {
		if !strings.Contains(y, want) {
			t.Errorf("missing %q in\n%s", want, y)
		}
	}
	if dl := filepath.Join(m.dir, "downloads"); !strings.Contains(y, "  downloads: "+q(dl)) || !filepath.IsAbs(dl) {
		t.Errorf("downloads must be the native absolute path %q (slskd refuses C:/x on Windows):\n%s", dl, y)
	}
	if strings.Count(y, "\nweb:") != 1 {
		t.Errorf("the password opened a second web block:\n%s", y)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
}

func TestEnsureNeedsAccount(t *testing.T) {
	if _, err := New(t.TempDir()).Ensure(context.Background(), "", ""); err == nil {
		t.Fatal("started without an account")
	}
}
