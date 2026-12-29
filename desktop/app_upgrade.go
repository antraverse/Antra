package main

import (
	"context"
	"errors"
	"sync"

	"github.com/anandprtp/Antra/desktop/internal/job"
	"github.com/anandprtp/Antra/desktop/internal/locallib"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/tag"
)

// Library upgrade (F5c): on a local album, the 16-bit FLAC files are fetched again as 24-bit masters
// through the normal download path, and each replaces its file only once the new one is checked
// (job.Upgrade). It holds the download slot, so it never runs beside the queue.

// UpgradeState is what the album screen shows while an upgrade runs and after.
type UpgradeState struct {
	Running  bool     `json:"running"`
	Release  string   `json:"release"`
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Upgraded int      `json:"upgraded"`
	NoMaster int      `json:"no_master"`
	Failed   int      `json:"failed"`
	Current  string   `json:"current"`
	Notes    []string `json:"notes"` // "<title>: <why>" for every file kept after a failed check or swap
}

var (
	upgMu     sync.Mutex
	upgStates = map[*App]*UpgradeState{}
)

func (a *App) upgradeState() *UpgradeState { // upgMu held
	if upgStates[a] == nil {
		upgStates[a] = &UpgradeState{Notes: []string{}}
	}
	return upgStates[a]
}

// upgradable lists a release's 16-bit FLAC files with what their tags say.
func (a *App) upgradable(releaseID string) ([]string, []meta.Track) {
	root := a.localRoot()
	ts, err := locallib.Tracks(root, releaseID)
	if err != nil {
		return nil, nil
	}
	var paths []string
	var tracks []meta.Track
	for _, lt := range ts {
		p, err := locallib.Default().Path(root, lt.ID)
		if err != nil || job.FLACBits(p) != 16 {
			continue
		}
		t := meta.Track{Title: lt.Title, Artist: lt.Artist, Album: lt.Album, TrackNumber: lt.Track, DiscNumber: lt.Disc}
		if f, err := tag.Read(p); err == nil {
			t.Artists, t.ISRC = f.Artists, f.ISRC
			if len(f.AlbumArtists) > 0 {
				t.AlbumArtist = f.AlbumArtists[0]
			}
		}
		if len(t.Artists) == 0 && t.Artist != "" {
			t.Artists = []string{t.Artist}
		}
		paths, tracks = append(paths, p), append(tracks, t)
	}
	return paths, tracks
}

// UpgradeScan counts a release's 16-bit FLAC files: the ones an upgrade would try. No network.
func (a *App) UpgradeScan(releaseID string) int {
	p, _ := a.upgradable(releaseID)
	return len(p)
}

// UpgradeRelease starts upgrading a release's 16-bit FLAC files to 24-bit in the background.
func (a *App) UpgradeRelease(releaseID string) error {
	paths, tracks := a.upgradable(releaseID)
	if len(paths) == 0 {
		return errors.New("no 16-bit FLAC files here")
	}
	acc, err := a.acct()
	if err != nil {
		return err
	}
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, release, err := a.claim(parent)
	if err != nil {
		return err
	}
	upgMu.Lock()
	*a.upgradeState() = UpgradeState{Running: true, Release: releaseID, Total: len(paths), Notes: []string{}}
	upgMu.Unlock()
	cfg, _ := a.jobConfig()
	go func() {
		defer release()
		for i, p := range paths {
			upgMu.Lock()
			a.upgradeState().Current = tracks[i].Title
			upgMu.Unlock()
			r, err := job.Upgrade(ctx, acc.lane, p, tracks[i], cfg)
			upgMu.Lock()
			s := a.upgradeState()
			s.Done++
			switch r.Outcome {
			case job.Upgraded:
				s.Upgraded++
			case job.NoMaster:
				s.NoMaster++
			case job.Failed:
				s.Failed++
				why := r.Why
				if why == "" && err != nil {
					why = err.Error()
				}
				s.Notes = append(s.Notes, tracks[i].Title+": "+why)
			}
			upgMu.Unlock()
			if ctx.Err() != nil {
				break
			}
		}
		upgMu.Lock()
		s := a.upgradeState()
		s.Running, s.Current = false, ""
		upgMu.Unlock()
	}()
	return nil
}

// UpgradeStatus is the running or last upgrade.
func (a *App) UpgradeStatus() UpgradeState {
	upgMu.Lock()
	defer upgMu.Unlock()
	s := *a.upgradeState()
	s.Notes = append([]string{}, s.Notes...)
	return s
}
