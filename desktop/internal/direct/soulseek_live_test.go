package direct

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/slskd"
)

// TestSoulseekLive runs the real thing: installs the pinned slskd into $ANTRA_SLSK_DIR, logs in to the
// Soulseek network with the account kept there (made once, like the app makes one), searches, downloads
// one FLAC and checks it. Off unless ANTRA_SLSK_LIVE=1: it downloads ~55 MB and talks to real peers.
func TestSoulseekLive(t *testing.T) {
	if os.Getenv("ANTRA_SLSK_LIVE") != "1" {
		t.Skip("set ANTRA_SLSK_LIVE=1 (and ANTRA_SLSK_DIR) to run against the Soulseek network")
	}
	dir := os.Getenv("ANTRA_SLSK_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	acct := filepath.Join(dir, "test-account.txt")
	b, err := os.ReadFile(acct)
	if err != nil || len(b) < 20 {
		r := make([]byte, 16)
		rand.Read(r)
		b = []byte("antra" + hex.EncodeToString(r[:5]) + "\n" + hex.EncodeToString(r[5:]))
		os.MkdirAll(dir, 0o700)
		if err := os.WriteFile(acct, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	user, pass := string(b[:15]), string(b[16:])

	m := slskd.New(filepath.Join(dir, "slskd"))
	defer m.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	start := time.Now()
	c, err := m.Ensure(ctx, user, pass)
	t.Logf("ensure: %s, state %s %s", time.Since(start).Round(time.Second), m.Status().State, m.Status().Detail)
	if err != nil {
		t.Fatalf("slskd not ready: %v", err)
	}

	s := NewSoulseek(func(context.Context) (*slskd.Client, string, error) { return c, m.Downloads(), nil })
	tr := meta.Track{Title: "Get Lucky", Artists: []string{"Daft Punk"}, Album: "Random Access Memories", DurationMs: 369_000}
	start = time.Now()
	rs, err := s.Search(ctx, tr, format.FLAC)
	if err != nil || len(rs) == 0 {
		t.Fatalf("search (%s): %v %v", time.Since(start).Round(time.Second), rs, err)
	}
	r := rs[0]
	t.Logf("search %s: %s from %s (%d fallbacks)", time.Since(start).Round(time.Second), r.Extra["file"], r.Extra["user"], len(s.alts[r.ID]))

	start = time.Now()
	st, err := s.Open(ctx, r, 0)
	if err != nil {
		t.Fatalf("open (%s): %v", time.Since(start).Round(time.Second), err)
	}
	out := filepath.Join(dir, "got.flac")
	f, _ := os.Create(out)
	n, err := io.Copy(f, st.Body)
	f.Close()
	st.Body.Close()
	t.Logf("download %s: %d bytes -> %s", time.Since(start).Round(time.Second), n, out)
	if err != nil || n != st.Total {
		t.Fatalf("read %d of %d: %v", n, st.Total, err)
	}
	head := make([]byte, 4)
	if g, _ := os.Open(out); g != nil {
		io.ReadFull(g, head)
		g.Close()
	}
	if string(head) != "fLaC" {
		t.Fatalf("not a FLAC: %q", head)
	}
	if left, _ := os.ReadDir(m.Downloads()); len(left) != 0 {
		t.Errorf("slskd's copy left in %s: %d entries", m.Downloads(), len(left))
	}

	m.Stop()
	if _, err := c.Server(context.Background()); err == nil {
		t.Error("slskd still answers after Stop")
	}
}
