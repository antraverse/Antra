package job

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/direct"
	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/slskd"
)

// TestSoulseekLiveJob downloads through the whole job (match, fetch, convert, tag, place) with Soulseek
// as the only source. Off unless ANTRA_SLSK_LIVE=1; uses the account and slskd in $ANTRA_SLSK_DIR that
// internal/direct's TestSoulseekLive made.
func TestSoulseekLiveJob(t *testing.T) {
	if os.Getenv("ANTRA_SLSK_LIVE") != "1" || os.Getenv("ANTRA_SLSK_DIR") == "" {
		t.Skip("set ANTRA_SLSK_LIVE=1 and ANTRA_SLSK_DIR (run internal/direct TestSoulseekLive first)")
	}
	dir := os.Getenv("ANTRA_SLSK_DIR")
	b, err := os.ReadFile(filepath.Join(dir, "test-account.txt"))
	if err != nil {
		t.Fatal(err)
	}
	user, pass := string(b[:15]), string(b[16:])
	ff := needFF(t)
	m := slskd.New(filepath.Join(dir, "slskd"))
	defer m.Stop()
	src := direct.NewSoulseek(func(ctx context.Context) (*slskd.Client, string, error) {
		c, err := m.Ensure(ctx, user, pass)
		return c, m.Downloads(), err
	})
	c, _, lib, root := libSetup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	for _, tc := range []struct {
		f   format.Format
		t   meta.Track
		ext string
	}{
		{format.FLAC, meta.Track{Title: "Get Lucky", Artist: "Daft Punk", Artists: []string{"Daft Punk"}, Album: "Random Access Memories", DurationMs: 369_000, TrackNumber: 8}, ".flac"},
		{format.MP3, meta.Track{Title: "Around the World", Artist: "Daft Punk", Artists: []string{"Daft Punk"}, Album: "Homework", DurationMs: 429_000, TrackNumber: 7}, ".mp3"},
	} {
		start := time.Now()
		cfg := Config{Format: tc.f, FFmpeg: ff, Allow16: true, SourceOrder: []string{"soulseek"}, Direct: map[string]direct.Source{"soulseek": src}}
		r, err := DownloadTrack(ctx, c, lib, tc.t, cfg, nil)
		t.Logf("%s %s: %s in %s, reasons %v", tc.f, tc.t.Title, r.Format, time.Since(start).Round(time.Second), r.Reasons)
		if err != nil || r.Source != "soulseek" || !strings.HasSuffix(r.Path, tc.ext) || !strings.HasPrefix(r.Path, root) {
			t.Fatalf("%+v %v", r, err)
		}
		i := probe(t, ff, r.Path)
		if out := ffText(ff, r.Path); !strings.Contains(out, tc.t.Title) {
			t.Errorf("not tagged with the title: %s", out)
		}
		t.Logf("  -> %s (%s, %d-bit, %d Hz, %.0f s)", r.Path, i.Codec, i.Bits, i.SampleRate, i.Seconds)
	}
	if left, _ := os.ReadDir(m.Downloads()); len(left) != 0 {
		t.Errorf("slskd's copies left behind: %d", len(left))
	}
}
