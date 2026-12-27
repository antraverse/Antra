package tag

import (
	"bytes"
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Issue 112: Opus downloads had FFmpeg's tags but no cover.
func TestOpusCover(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "big.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	small, err := ProcessCover(raw, 0, false, 90)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 300, 300)) // noise: a PNG well past one Ogg page (65,025 bytes)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.IntN(256))
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	big, err := ProcessCover(buf.Bytes(), 0, true, 90)
	if err != nil {
		t.Fatal(err)
	}
	if len(big.Data)*4/3 < 70000 {
		t.Fatalf("PNG cover only %d bytes: the multi-page case is not exercised", len(big.Data))
	}
	for name, c := range map[string]Cover{"one page": small, "many pages": big} {
		t.Run(name, func(t *testing.T) {
			p := copyFixture(t, "t.opus")
			f := Fields{Title: "New Title", Artists: []string{"A1"}, Album: "Alb", Track: 3, Cover: &c}
			for i := 0; i < 2; i++ { // twice: a rewrite must keep one picture, not add one
				if err := Write(p, f, Options{}); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Read(p)
			if err != nil {
				t.Fatal(err)
			}
			if got.Title != "New Title" || got.Album != "Alb" || got.Track != 3 {
				t.Fatalf("fields: %+v", got)
			}
			if got.Cover == nil || !bytes.Equal(got.Cover.Data, c.Data) || got.Cover.MIME != c.MIME {
				t.Fatal("cover did not round-trip")
			}
			s, err := os.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			o, err := openOpus(s)
			s.Close()
			if err != nil {
				t.Fatal(err)
			}
			m, _ := o.meta()
			if n := len(m.get(pictureKey)); n != 1 {
				t.Fatalf("%d pictures after two writes", n)
			}
			if n := len(m.get("TITLE")); n != 1 {
				t.Fatalf("%d titles: the old FFmpeg title was not replaced", n)
			}
			ff := needFFmpeg(t)
			out, _ := exec.Command(ff, "-hide_banner", "-v", "error", "-i", p, "-map", "0:a", "-f", "null", "-").CombinedOutput()
			if s := strings.TrimSpace(string(out)); s != "" {
				t.Fatalf("FFmpeg decode errors (pages or CRCs broken):\n%s", s)
			}
			info, _ := exec.Command(ff, "-hide_banner", "-i", p).CombinedOutput()
			if !strings.Contains(string(info), "attached pic") || !strings.Contains(string(info), "Duration: 00:00:01.01") {
				t.Fatalf("FFmpeg does not see the cover or the duration changed:\n%s", info)
			}
		})
	}
}

func TestOpusRejectsNonOpus(t *testing.T) {
	src := copyFixture(t, "t.flac")
	p := strings.TrimSuffix(src, ".flac") + ".opus"
	if err := os.Rename(src, p); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	if err := Write(p, Fields{Title: "x"}, Options{}); err == nil {
		t.Fatal("a FLAC named .opus was rewritten")
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Fatal("a failed write changed the file")
	}
}
