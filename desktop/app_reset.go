package main

// Reset Antra (owner 2026-12-31): Settings > About clears what Antra keeps on this computer (settings, queue, history,
// sign-in and device key, caches, Soulseek's data, the window's web storage) and restarts it as a fresh install. The
// music folder is never touched. The window's own files are open while it runs, so the running copy only signs out,
// stops its helpers and starts a new copy with resetEnv set; that copy waits for this one to go, clears the folders
// before its window exists, then starts as usual (first run, sign in).

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"
)

const resetEnv = "ANTRA_RESET"

// resetWait is how long the new copy gives the old one to exit (it calls os.Exit right after the start), and
// resetRetry how long it keeps retrying files the old window's helpers still hold.
var resetWait, resetRetry = 1500 * time.Millisecond, 10 * time.Second

// ResetApp signs out, stops downloads and Soulseek, and restarts Antra with everything it keeps cleared.
// It does not return on success. In the Flatpak the restart is left to the user (the sandbox ends with this process).
func (a *App) ResetApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if p := os.Getenv("APPIMAGE"); p != "" { // the mounted copy disappears with this process
		exe = p
	}
	a.CancelDownload()
	if err := a.SignOut(); err != nil {
		log.Printf("reset: sign-out on the server failed (local sign-in is cleared anyway): %v", err)
	}
	a.shutdown()
	if inFlatpak() {
		if err := resetData(resetTargets()); err != nil { // nothing restarts it, so clear what can be cleared now
			log.Printf("reset: %v", err)
		}
		os.Exit(0)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), resetEnv+"=1")
	if err := cmd.Start(); err != nil {
		return errors.New("could not restart Antra: " + err.Error())
	}
	os.Exit(0)
	return nil
}

// resetAtStart runs in main before the window when this copy was started by ResetApp.
func resetAtStart() {
	if os.Getenv(resetEnv) == "" {
		return
	}
	os.Unsetenv(resetEnv)
	time.Sleep(resetWait)
	if err := resetData(resetTargets()); err != nil {
		log.Printf("reset: %v", err)
	}
}

// resetPlan is what a reset clears: whole folders, and the profile folder's entries except Keep.
type resetPlan struct {
	Profile string          // settings, queue, history, sign-in, device key, caches
	Keep    map[string]bool // entries of Profile left alone: the old app's files (macOS shares the folder) and dev profiles
	Dirs    []string        // removed whole: Soulseek's data, the window's web storage (Windows)
}

func resetTargets() resetPlan {
	cfg, _ := os.UserConfigDir()
	cache, _ := os.UserCacheDir()
	exe, _ := os.Executable()
	return planReset(cfg, cache, profile, exe, goruntime.GOOS)
}

func planReset(cfg, cache, prof, exe, goos string) resetPlan {
	p := resetPlan{Keep: map[string]bool{"dev": true}}
	for _, f := range oldAppFiles {
		p.Keep[f] = true
	}
	if cfg != "" {
		p.Profile = filepath.Join(cfg, prof)
	}
	if cache != "" {
		p.Dirs = append(p.Dirs, filepath.Join(cache, prof, "slskd"))
	}
	// WebView2 keeps the window's storage (theme, sidebar, Downloads switches) in %APPDATA%\<exe name>
	if goos == "windows" && cfg != "" && strings.EqualFold(filepath.Ext(exe), ".exe") {
		if d := filepath.Join(cfg, filepath.Base(exe)); !strings.EqualFold(d, p.Profile) {
			p.Dirs = append(p.Dirs, d)
		}
	}
	return p
}

// inside reports whether path is dir or below it.
func inside(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// resetData clears p. It refuses (and deletes nothing) when the music folder is inside a folder it would clear.
func resetData(p resetPlan) error {
	var lib struct {
		Library string `json:"library"`
	}
	if b, err := os.ReadFile(filepath.Join(p.Profile, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &lib)
	}
	for _, d := range append([]string{p.Profile}, p.Dirs...) {
		if inside(lib.Library, d) {
			return errors.New("the music folder is inside " + d + ": nothing was cleared")
		}
	}
	deadline := time.Now().Add(resetRetry)
	for {
		err := wipe(p)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func wipe(p resetPlan) error {
	var errs []error
	if p.Profile != "" {
		ents, err := os.ReadDir(p.Profile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
		for _, e := range ents {
			if !p.Keep[e.Name()] {
				if err := os.RemoveAll(filepath.Join(p.Profile, e.Name())); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	for _, d := range p.Dirs {
		if err := os.RemoveAll(d); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
