package tag

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/bogem/id3v2/v2"
)

// issue 112: the picture must follow the APIC description terminator directly. The check reads the
// raw frame, not our own reader, which shares the library that wrote the stray byte.
func apicPicture(t *testing.T, path string) []byte {
	t.Helper()
	raw, _ := os.ReadFile(path)
	i := bytes.Index(raw, []byte("APIC"))
	if i < 0 {
		t.Fatal("no APIC frame")
	}
	size := int(raw[i+4])<<24 | int(raw[i+5])<<16 | int(raw[i+6])<<8 | int(raw[i+7])
	body := raw[i+10 : i+10+size]
	if body[0] != 1 {
		t.Fatalf("encoding %d, want 1", body[0])
	}
	m := bytes.IndexByte(body[1:], 0) + 1
	d := body[m+2:] // after MIME terminator and picture type
	for j := 2; j+1 < len(d); j += 2 {
		if d[j] == 0 && d[j+1] == 0 {
			return d[j+2:]
		}
	}
	t.Fatal("no description terminator")
	return nil
}

func TestMP3CoverRawLayout(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mp3")
	b, _ := os.ReadFile("testdata/t.mp3")
	os.WriteFile(p, b, 0o644)
	jpg, _ := os.ReadFile("testdata/big.jpg")
	if err := Write(p, Fields{Title: "x", Cover: &Cover{Data: jpg, MIME: "image/jpeg"}}, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := apicPicture(t, p); !bytes.Equal(got, jpg) {
		t.Fatalf("picture starts % x, want % x", got[:4], jpg[:4])
	}
	// A second edit without a cover keeps the picture byte-exact (no stray byte per edit).
	if err := Write(p, Fields{Title: "y"}, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := apicPicture(t, p); !bytes.Equal(got, jpg) {
		t.Fatalf("after re-tag picture starts % x", got[:4])
	}
	f, err := Read(p)
	if err != nil || f.Cover == nil || !bytes.Equal(f.Cover.Data, jpg) {
		t.Fatalf("Read cover mismatch: %v", err)
	}
}

// A file broken by an older build (picture = 00 + JPEG) is healed by the next edit.
func TestMP3CoverHealsStrayByte(t *testing.T) {
	jpg, _ := os.ReadFile("testdata/big.jpg")
	if got := apicBody(id3v2.PictureFrame{MimeType: "image/jpeg", PictureType: 3, Description: "Cover", Picture: append([]byte{0}, jpg...)}); !bytes.HasSuffix(got, jpg) || got[len(got)-len(jpg)-1] != 0 || got[len(got)-len(jpg)-2] != 0 {
		t.Fatal("stray byte not removed")
	}
}
