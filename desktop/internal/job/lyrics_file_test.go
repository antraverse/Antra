package job

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anandprtp/Antra/desktop/internal/lyrics"
	"github.com/anandprtp/Antra/desktop/internal/meta"
)

// lyrics_lrc_file (Discord ask): on, FLAC and MP3 get a .lrc (synced) or .txt (plain) beside them as well as the
// embedded lyrics; off, only Opus does.
func TestLyricsFileBesideEveryFormat(t *testing.T) {
	var rec []string
	hooks(t, &rec)
	fetchArt = func(context.Context, *http.Client, string) ([]byte, error) { return nil, os.ErrNotExist }
	for _, on := range []bool{false, true} {
		for _, ext := range []string{".flac", ".mp3"} {
			for _, synced := range []bool{true, false} {
				lyricsFor = func(context.Context, *lyrics.Fetcher, meta.Track) lyrics.Result {
					if synced {
						return lyrics.Result{Plain: "hi", Synced: "[00:01.00]hi"}
					}
					return lyrics.Result{Plain: "hi"}
				}
				root := t.TempDir()
				p := filepath.Join(root, "A", "01"+ext)
				os.MkdirAll(filepath.Dir(p), 0o755)
				os.WriteFile(p, []byte("x"), 0o644)
				cfg := Config{Root: root, memo: &memo{}, Files: Files{Lyrics: true, LyricsFile: on}}
				finish(context.Background(), cfg, meta.Track{Title: "t"}, p, "src", "", false)
				side, want := strings.TrimSuffix(p, ext)+".txt", "hi"
				if synced {
					side, want = strings.TrimSuffix(p, ext)+".lrc", "[00:01.00]hi"
				}
				b, err := os.ReadFile(side)
				if on && (err != nil || string(b) != want) {
					t.Errorf("on %s synced=%v: %q %v", ext, synced, b, err)
				}
				if !on && err == nil {
					t.Errorf("off %s synced=%v: %s written", ext, synced, side)
				}
			}
		}
	}
}
