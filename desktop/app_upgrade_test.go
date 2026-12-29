package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// F5c: the album screen's upgrade counts only the 16-bit FLAC files (no network), and an album with none
// cannot start one.
func TestUpgradeScanCountsSixteenBitFLAC(t *testing.T) {
	r := newRig(t)
	lib := r.setLib(t)
	b, err := os.ReadFile("internal/tag/testdata/t.flac") // 16-bit
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(lib, "Band", "2019 - Album")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "01 - One.flac"), b, 0o644)
	os.WriteFile(filepath.Join(dir, "02 - Two.flac"), b, 0o644)
	if ff, err := exec.LookPath("ffmpeg"); err == nil { // a 24-bit file is not counted
		exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=d=1", "-c:a", "flac", "-sample_fmt", "s32", filepath.Join(dir, "03 - Three.flac")).Run()
	}
	os.WriteFile(filepath.Join(dir, "04 - Four.mp3"), []byte("ID3\x04"), 0o644)
	rels := r.a.LocalLibrary()
	if len(rels) != 1 {
		t.Fatalf("releases: %+v", rels)
	}
	if n := r.a.UpgradeScan(rels[0].ID); n != 2 {
		t.Fatalf("16-bit FLAC files: %d, want 2", n)
	}
	if r.a.UpgradeScan("nope") != 0 || r.a.UpgradeRelease("nope") == nil {
		t.Fatal("an unknown release offered an upgrade")
	}
}
