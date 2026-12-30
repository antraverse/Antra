package job

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/tag"
)

// oldFile is a 16-bit FLAC in an album folder of the library.
func oldFile(t *testing.T) (string, []byte) {
	dir := filepath.Join(t.TempDir(), "Band", "LP")
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "01 - Song.flac")
	b := flacWith(5000, 16, 44100)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p, b
}

func same(t *testing.T, p string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("the old file changed or went missing: %v", err)
	}
	left, _ := os.ReadDir(filepath.Dir(p))
	if len(left) != 1 {
		t.Fatalf("leftovers beside the old file: %v", left)
	}
}

var upTrack = meta.Track{Title: "Song", Artist: "Band", Album: "LP", ISRC: "USUM72401994"}

// F5c: a 16-bit FLAC with a 24-bit master found is replaced by it, in place, with nothing left beside it.
func TestUpgradeReplaces(t *testing.T) {
	ff := needFF(t)
	c, fk, _ := setup(t)
	p, _ := oldFile(t)
	cover := &tag.Cover{Data: []byte("\xff\xd8\xff\xe0 jpeg"), MIME: "image/jpeg", W: 1, H: 1, Depth: 24}
	if err := tag.Write(p, tag.Fields{Title: "Song", Date: "2019-11-13", Year: "2019", SpotifyID: "sp1", Cover: cover}, tag.Options{}); err != nil {
		t.Fatal(err)
	}
	fk.IDsBody = map[string]any{"tidal": "222"}
	fk.Stream("tidal", "222", flacWith(6000, 24, 96000), "audio/flac")
	out, err := Upgrade(context.Background(), c, p, upTrack, Config{Format: format.FLAC, Allow16: true, FFmpeg: ff}, nil)
	if err != nil || out.Outcome != Upgraded {
		t.Fatalf("%+v %v", out, err)
	}
	if bits, _, _, _ := streamInfo(p); bits != 24 {
		t.Fatalf("not replaced: %d-bit", bits)
	}
	// QA301-B1: the thin lookup has no artwork or date, so they come from the old file.
	if f, err := tag.Read(p); err != nil || f.Cover == nil || f.Date != "2019-11-13" || f.Year != "2019" || f.SpotifyID != "sp1" {
		t.Fatalf("old tags lost: %+v %v", f, err)
	}
	if left, _ := os.ReadDir(filepath.Dir(p)); len(left) != 1 {
		t.Fatalf("leftovers: %v", left)
	}
}

// F5c: no 24-bit master (only a 16-bit body comes back): the old file is never touched.
func TestUpgradeNoMasterKeepsOld(t *testing.T) {
	ff := needFF(t)
	c, fk, _ := setup(t)
	p, b := oldFile(t)
	fk.IDsBody = map[string]any{"tidal": "222"}
	fk.Stream("tidal", "222", flacWith(6000, 16, 44100), "audio/flac")
	out, err := Upgrade(context.Background(), c, p, upTrack, Config{Format: format.FLAC, Allow16: true, FFmpeg: ff}, nil)
	if err != nil || out.Outcome != NoMaster {
		t.Fatalf("%+v %v", out, err)
	}
	same(t, p, b)
}

// F5c: the swap fails after the new file is verified: the old file is put back, unchanged.
func TestUpgradeFailedSwapKeepsOld(t *testing.T) {
	ff := needFF(t)
	c, fk, _ := setup(t)
	p, b := oldFile(t)
	fk.IDsBody = map[string]any{"tidal": "222"}
	fk.Stream("tidal", "222", flacWith(6000, 24, 96000), "audio/flac")
	n := 0
	old := renameFile
	renameFile = func(a, z string) error {
		if n++; n == 2 { // old -> backup worked; new -> old path fails (disk full, file locked)
			return errors.New("locked")
		}
		return old(a, z)
	}
	t.Cleanup(func() { renameFile = old })
	out, err := Upgrade(context.Background(), c, p, upTrack, Config{Format: format.FLAC, Allow16: true, FFmpeg: ff}, nil)
	if err == nil || out.Outcome != Failed {
		t.Fatalf("%+v %v", out, err)
	}
	same(t, p, b)
}

// F5c: a 24-bit file of another length (another edit, or a cut-off file) is not taken.
func TestUpgradeWrongLengthKeepsOld(t *testing.T) {
	ff := needFF(t)
	c, fk, _ := setup(t)
	p, _ := oldFile(t)
	b, _ := os.ReadFile(p)
	setSamples(b, 44100*200) // the old file is 200 s
	os.WriteFile(p, b, 0o644)
	hi := flacWith(6000, 24, 96000)
	setSamples(hi, 96000*150) // the new one 150 s
	fk.IDsBody = map[string]any{"tidal": "222"}
	fk.Stream("tidal", "222", hi, "audio/flac")
	out, err := Upgrade(context.Background(), c, p, upTrack, Config{Format: format.FLAC, Allow16: true, FFmpeg: ff}, nil)
	if out.Outcome == Upgraded {
		t.Fatalf("a 150 s file replaced a 200 s one: %+v %v", out, err)
	}
	same(t, p, b)
}

// setSamples writes the total sample count (the low 36 bits of STREAMINFO bytes 10..17) into a flacWith body.
func setSamples(b []byte, n uint64) {
	si := b[8:]
	v := binary.BigEndian.Uint64(si[10:18])
	binary.BigEndian.PutUint64(si[10:18], v&^(1<<36-1)|n&(1<<36-1))
}
