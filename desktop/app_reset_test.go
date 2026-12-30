package main

import (
	"os"
	"path/filepath"
	"testing"
)

func resetTouch(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func resetExists(p string) bool { _, err := os.Stat(p); return err == nil }

// Reset Antra clears the profile (keeping the old app's files and dev profiles), Soulseek's data and the window's
// web storage, and never the music folder.
func TestResetClearsAppDataOnly(t *testing.T) {
	root := t.TempDir()
	cfg, cache := filepath.Join(root, "Roaming"), filepath.Join(root, "Local")
	music := filepath.Join(root, "Music", "Daft Punk", "a.flac")
	p := planReset(cfg, cache, "Antra", filepath.Join(root, "Apps", "Antra.exe"), "windows") // native path: CI runs this on Linux
	for _, f := range []string{"settings.json", "device.key", "session.json", "at.json", "free-queue.json", "free-history.json", "lyrics_cache.json", "sub/x.json",
		"history.json", "config.json", "dev/settings.json"} {
		resetTouch(t, filepath.Join(p.Profile, f))
	}
	os.WriteFile(filepath.Join(p.Profile, "settings.json"), []byte(`{"library":`+jsonString(filepath.Dir(filepath.Dir(music)))+`}`), 0o600)
	resetTouch(t, filepath.Join(cache, "Antra", "slskd", "bin", "slskd.exe"))
	resetTouch(t, filepath.Join(cache, "Antra", "bin", "ffmpeg.exe"))
	resetTouch(t, filepath.Join(cfg, "Antra.exe", "EBWebView", "Local State"))
	resetTouch(t, music)
	if err := resetData(p); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"settings.json", "device.key", "session.json", "at.json", "free-queue.json", "free-history.json", "lyrics_cache.json", "sub"} {
		if resetExists(filepath.Join(p.Profile, gone)) {
			t.Errorf("%s left", gone)
		}
	}
	for _, kept := range []string{"history.json", "config.json", "dev/settings.json"} { // the old app's files, the dev profile
		if !resetExists(filepath.Join(p.Profile, kept)) {
			t.Errorf("%s removed", kept)
		}
	}
	if resetExists(filepath.Join(cache, "Antra", "slskd")) || resetExists(filepath.Join(cfg, "Antra.exe")) {
		t.Error("Soulseek data or web storage left")
	}
	if !resetExists(filepath.Join(cache, "Antra", "bin", "ffmpeg.exe")) || !resetExists(music) {
		t.Error("bundled tools or music removed")
	}
}

func TestResetRefusesWhenMusicIsInside(t *testing.T) {
	root := t.TempDir()
	p := planReset(filepath.Join(root, "cfg"), filepath.Join(root, "cache"), "Antra", "/usr/bin/antra", "linux")
	music := filepath.Join(p.Profile, "Music")
	resetTouch(t, filepath.Join(music, "a.flac"))
	os.WriteFile(filepath.Join(p.Profile, "settings.json"), []byte(`{"library":`+jsonString(music)+`}`), 0o600)
	if err := resetData(p); err == nil {
		t.Fatal("reset ran with the music folder inside the profile")
	}
	if !resetExists(filepath.Join(music, "a.flac")) || !resetExists(filepath.Join(p.Profile, "settings.json")) {
		t.Fatal("something was deleted")
	}
	if len(p.Dirs) != 1 { // no web storage folder off Windows
		t.Fatalf("dirs %v", p.Dirs)
	}
}

func TestInside(t *testing.T) {
	d := filepath.Join("a", "b")
	for path, want := range map[string]bool{d: true, filepath.Join(d, "c"): true, filepath.Join("a", "bc"): false, "a": false, "": false} {
		if inside(path, d) != want {
			t.Errorf("inside(%q) want %v", path, want)
		}
	}
}

func jsonString(s string) string {
	b := []byte{'"'}
	for _, r := range s {
		if r == '\\' || r == '"' {
			b = append(b, '\\')
		}
		b = append(b, string(r)...)
	}
	return string(append(b, '"'))
}
