package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/ffmpeg"
	"github.com/anandprtp/Antra/desktop/internal/locallib"
	"github.com/anandprtp/Antra/desktop/internal/meta"
)

// Playable audio (V301-LINUX-AUDIO): on Linux the webview (WebKitGTK) decodes <audio> through the host's GStreamer,
// and a system without its MP3/AAC/FLAC plugins plays nothing. When the webview reports a media error the frontend
// asks for the same audio as plain WAV, decoded by our own FFmpeg; WAV needs only GStreamer's base wavparse.

const (
	playableMax   = 20 << 20    // a preview is under 2 MB; anything larger is not a preview
	playableCodec = "pcm_f32le" // the trimmed bundled FFmpeg has no pcm_s16le encoder; f32le is in every build
)

var (
	playableMu   sync.Mutex
	playableKeep = map[string]string{} // token -> wav path, the last few only
	playableLRU  []string
	playableTok  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	playableFind = ffmpeg.Find // a var so tests can stub it
)

// Playable returns a /local/w/<token> URL that plays src (an https preview URL or a Downloaded Music audio id) as
// WAV, or "" when it cannot be made (no FFmpeg, download failed, unknown id).
func (a *App) Playable(src string) string {
	ff, err := playableFind()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(src))
	tok := hex.EncodeToString(sum[:16])
	playableMu.Lock()
	p, ok := playableKeep[tok]
	playableMu.Unlock()
	if ok {
		if _, err := os.Stat(p); err == nil {
			return "/local/w/" + tok
		}
	}
	ctx, cancel := context.WithTimeout(a.context(), 2*time.Minute)
	defer cancel()
	dir := filepath.Join(os.TempDir(), "antra-playable")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	in := ""
	if strings.HasPrefix(src, "https://") {
		in = filepath.Join(dir, tok+".src")
		defer os.Remove(in)
		if err := fetchCapped(ctx, meta.Client(), src, in); err != nil {
			log.Printf("playable: preview download failed: %v", err)
			return ""
		}
	} else if in, err = locallib.Default().Path(a.localRoot(), src); err != nil {
		return ""
	}
	out := filepath.Join(dir, tok+".wav")
	if err := ffmpeg.Run(ctx, ff, ffmpeg.Job{In: in, Out: out, Codec: playableCodec, Muxer: "wav"}); err != nil {
		log.Printf("playable: %v", err)
		return ""
	}
	playableMu.Lock()
	defer playableMu.Unlock()
	if _, ok := playableKeep[tok]; !ok {
		playableLRU = append(playableLRU, tok)
	}
	playableKeep[tok] = out
	for len(playableLRU) > 4 { // a full track is ~100 MB of float WAV: keep only the last few
		os.Remove(playableKeep[playableLRU[0]])
		delete(playableKeep, playableLRU[0])
		playableLRU = playableLRU[1:]
	}
	return "/local/w/" + tok
}

// fetchCapped saves at most playableMax bytes of u to dst.
func fetchCapped(ctx context.Context, hc *http.Client, u, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, io.LimitReader(resp.Body, playableMax)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// mediaHandler serves /local/w/<token> (WAV made by Playable) and hands every other path to the library's handler.
func mediaHandler(lib http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.URL.Path, "/local/w/")
		if !ok {
			lib.ServeHTTP(w, r)
			return
		}
		playableMu.Lock()
		p, known := playableKeep[tok]
		playableMu.Unlock()
		if !playableTok.MatchString(tok) || !known || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "audio.wav", time.Time{}, f) // Range works, so the local player can seek
	})
}
