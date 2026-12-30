package job

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/naming"
	"github.com/anandprtp/Antra/desktop/internal/tag"
)

// Upgrade outcomes.
const (
	Upgraded = "upgraded"  // the 24-bit file replaced the old one
	Already  = "already"   // the file is not a 16-bit FLAC: nothing to do
	NoMaster = "no_master" // no source gave a 24-bit file: the old one stays
	Failed   = "failed"    // a 24-bit file came but could not be checked or swapped in: the old one stays
)

// UpgradeResult is one file's upgrade.
type UpgradeResult struct {
	Outcome string
	Why     string // short, for the user
	Source  string
	Format  string
}

// renameFile is os.Rename (a var so tests can fail the swap).
var renameFile = os.Rename

// lengthSlack is how far the new file's length may be from the old one's (another edit is refused).
const lengthSlack = 3.0

// Upgrade (F5c, library upgrade) fetches a 24-bit master for the 16-bit FLAC at old through the normal
// download path (DownloadTrack: the same sources, matching, conversion, fingerprint check and tags), into
// a temporary folder beside it. The new file must be 24-bit FLAC of the same length; only then is the old
// one renamed aside, the new one renamed in, and the old one deleted. Any failure leaves old as it was.
// cfg is the user's; Upgrade asks for FLAC 24-bit without the 16-bit fallback and writes no sidecars.
// progress (may be nil) gets the new file's bytes as they arrive.
func Upgrade(ctx context.Context, c *freelane.Client, old string, t meta.Track, cfg Config, progress func(done, total int64)) (UpgradeResult, error) {
	if !strings.EqualFold(filepath.Ext(old), ".flac") {
		return UpgradeResult{Outcome: Already, Why: "not a FLAC file"}, nil
	}
	bits, _, secs, err := streamInfo(old)
	if err != nil {
		return UpgradeResult{Outcome: Failed, Why: "unreadable file"}, err
	}
	if bits >= 24 {
		return UpgradeResult{Outcome: Already, Why: "already 24-bit"}, nil
	}
	if t.DurationMs == 0 && secs > 0 {
		t.DurationMs = int(secs * 1000)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(old), ".antra-upgrade-") // same folder: the swap is a rename
	if err != nil {
		return UpgradeResult{Outcome: Failed, Why: "could not write beside the file"}, err
	}
	defer os.RemoveAll(tmp)

	cfg.Format, cfg.Allow16 = format.FLAC24, false
	f := &cfg.Files
	f.CoverFile, f.ArtistImage, f.LyricsFile, f.CUE, f.NFO, f.JSON = false, false, false, false, false, false
	f.Post.Enabled = false
	r, err := DownloadTrack(ctx, c, tempPlacer{tmp}, t, cfg, progress)
	if ctx.Err() != nil {
		return UpgradeResult{Outcome: Failed, Why: "cancelled"}, ctx.Err()
	}
	if err != nil {
		return UpgradeResult{Outcome: NoMaster, Why: "no 24-bit master found: " + strings.Join(r.Reasons, "; ")}, nil
	}
	nb, _, ns, err := streamInfo(r.Path)
	switch {
	case err != nil:
		return UpgradeResult{Outcome: Failed, Why: "the new file is unreadable"}, err
	case nb < 24:
		return UpgradeResult{Outcome: NoMaster, Why: "no 24-bit master found"}, nil
	case secs > 0 && ns > 0 && math.Abs(ns-secs) > lengthSlack:
		return UpgradeResult{Outcome: Failed, Why: fmt.Sprintf("the 24-bit file is %.0f s, yours %.0f s: kept yours", ns, secs)}, nil
	}
	// The lookup behind t is thin (local tags only), so keep the old file's cover, date and ids.
	if err := tag.CarryFLAC(old, r.Path); err != nil {
		return UpgradeResult{Outcome: Failed, Why: "could not copy your tags to the 24-bit file: kept yours"}, err
	}
	bak := old + ".antra-old"
	if err := renameFile(old, bak); err != nil {
		return UpgradeResult{Outcome: Failed, Why: "could not move the old file aside"}, err
	}
	if err := renameFile(r.Path, old); err != nil {
		if rerr := renameFile(bak, old); rerr != nil {
			return UpgradeResult{Outcome: Failed, Why: "kept as " + filepath.Base(bak)}, errors.Join(err, rerr)
		}
		return UpgradeResult{Outcome: Failed, Why: "could not put the new file in place"}, err
	}
	os.Remove(bak)
	return UpgradeResult{Outcome: Upgraded, Source: r.Source, Format: r.Format}, nil
}

// tempPlacer puts the downloaded file in dir, whatever the naming says.
type tempPlacer struct{ dir string }

func (p tempPlacer) Target(t meta.Track, out naming.Output) (string, string, bool, error) {
	return filepath.Join(p.dir, "upgrade"+out.Ext), "", false, nil
}

func (p tempPlacer) Place(_ context.Context, t meta.Track, part string, out naming.Output) (string, error) {
	dst, _, _, _ := p.Target(t, out)
	return dst, renameFile(part, dst)
}

func (p tempPlacer) Tidy(meta.Track, string) {}

// FLACBits is a FLAC file's bit depth from its STREAMINFO (no decode), 0 when it is not a readable FLAC.
func FLACBits(p string) int {
	if !strings.EqualFold(filepath.Ext(p), ".flac") {
		return 0
	}
	b, _, _, err := streamInfo(p)
	if err != nil {
		return 0
	}
	return b
}
