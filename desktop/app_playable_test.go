package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/anandprtp/Antra/desktop/internal/ffmpeg"
)

func TestMediaHandlerServesOnlyKnownWav(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.wav")
	os.WriteFile(p, []byte("RIFF....WAVE"), 0o600)
	tok := "0123456789abcdef0123456789abcdef"
	playableMu.Lock()
	playableKeep[tok] = p
	playableMu.Unlock()
	t.Cleanup(func() { playableMu.Lock(); delete(playableKeep, tok); playableMu.Unlock() })
	lib := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(299) })
	h := mediaHandler(lib)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	if w := get("/local/w/" + tok); w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" || w.Body.String() != "RIFF....WAVE" {
		t.Fatalf("known token: %d %q", w.Code, w.Body.String())
	}
	for _, bad := range []string{"/local/w/ffffffffffffffffffffffffffffffff", "/local/w/x/../../etc", "/local/w/"} {
		if w := get(bad); w.Code != 404 {
			t.Fatalf("%s: %d", bad, w.Code)
		}
	}
	if w := get("/local/a/0123456789abcdef0123456789abcdef"); w.Code != 299 { // the library's own paths pass through
		t.Fatalf("pass-through %d", w.Code)
	}
}

func TestPlayableWithoutFFmpegIsEmpty(t *testing.T) {
	old := playableFind
	playableFind = func() (string, error) { return "", errors.New("no ffmpeg") }
	t.Cleanup(func() { playableFind = old })
	if u := (&App{}).Playable("https://example.invalid/p.mp3"); u != "" {
		t.Fatalf("%q", u)
	}
}

// F4: the bundled FFmpeg lacked pcm_s16le, so every Playable conversion failed with "Encoder not found".
func TestPlayableCodecInBundledFFmpeg(t *testing.T) {
	ff, err := ffmpeg.Find()
	if err != nil {
		t.Skip("ffmpeg not found: " + err.Error())
	}
	c, err := ffmpeg.Capabilities(context.Background(), ff)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Can(playableCodec, "wav") {
		t.Fatalf("%s cannot encode %s into wav", ff, playableCodec)
	}
}
