package direct

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/match"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/slskd"
)

// Soulseek finds and fetches files on the Soulseek network through Antra's own slskd.
// Better than v2's adapter: it waits for the whole answer instead of taking the first peer's files,
// matches on the artist named in the path and on duration, prefers peers with a free slot, falls
// back to the next peer when one refuses, queues too long or stalls, and finds the finished file
// by name and size on any OS (v2 guessed paths and split Windows paths with the local separator).
type Soulseek struct {
	get func(ctx context.Context) (*slskd.Client, string, error) // a ready client and its downloads folder

	mu   sync.Mutex
	alts map[string][]slskFile // per returned id: the next best files, tried when it fails

	// timings, short in tests
	poll, settle, searchMax, queueMax, stallMax, totalMax, saveMax time.Duration
}

// NewSoulseek uses get to start or reach slskd when a search needs it.
func NewSoulseek(get func(ctx context.Context) (*slskd.Client, string, error)) *Soulseek {
	return &Soulseek{get: get, alts: map[string][]slskFile{}, poll: time.Second, settle: 8 * time.Second,
		searchMax: 25 * time.Second, queueMax: 2 * time.Minute, stallMax: time.Minute, totalMax: 15 * time.Minute,
		saveMax: 15 * time.Second}
}

func (s *Soulseek) Name() string { return "soulseek" }

type slskFile struct {
	user string
	f    slskd.File
	free bool
	qlen int
	kbs  int // peer upload speed, KB/s
	cand match.Candidate
}

func (f slskFile) id() string {
	return f.user + "|" + f.f.Filename + "|" + strconv.FormatInt(f.f.Size, 10)
}

var (
	featRe    = regexp.MustCompile(`(?i)\s*[\(\[]\s*(feat\.?|ft\.?|featuring|with)\s[^\)\]]*[\)\]]`)
	nonWordRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	trackNoRe = regexp.MustCompile(`^\s*(?:\d{1,2}[-.])?\d{1,3}\s*[-._)\]]?\s+`)
	// another edition or version, refused when the word is anywhere in the path (folder names count: a
	// "Random Access Memories (drumless edition)" folder was picked live) unless the track asks for it
	unwanted = []string{"karaoke", "instrumental", "instrumentals", "drumless", "nightcore", "8d", "sped up", "slowed",
		"acapella", "a cappella", "remix", "remixes", "remixed", "live", "acoustic", "demo", "cover", "covers", "tribute", "reverb"}
)

func words(s string) string {
	return strings.TrimSpace(nonWordRe.ReplaceAllString(strings.ToLower(s), " "))
}

// slskQueries are what we type into Soulseek: every word must appear in a path, so version text
// ("- Remastered 2011", "(Live)") and credits are left out; matching still checks them.
func slskQueries(t meta.Track) []string {
	title := featRe.ReplaceAllString(t.Title, "")
	if i := strings.Index(title, " - "); i > 0 {
		title = title[:i]
	}
	if i := strings.IndexAny(title, "(["); i > 0 {
		title = title[:i]
	}
	artist := t.Artist
	if len(t.Artists) > 0 {
		artist = t.Artists[0]
	}
	title, artist = words(title), words(artist)
	if title == "" {
		return nil
	}
	qs := []string{strings.TrimSpace(artist + " " + title)}
	if a := words(t.Album); a != "" && a != title && artist != "" {
		qs = append(qs, artist+" "+a) // the album folder, then the track by name within it
	}
	return qs
}

// split cuts a Soulseek path on either separator: peers share from Windows and Unix alike.
func split(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' })
}

func hasWords(hay, needle string) bool {
	h, n := " "+words(hay)+" ", " "+words(needle)+" "
	return strings.TrimSpace(n) != "" && strings.Contains(h, n)
}

// candidate reads title and artist from the path: "Artist/Album/01 - Title.flac",
// "Artist - Album/01. Artist - Title.flac" and the like.
func candidate(t meta.Track, f slskd.File) match.Candidate {
	segs := split(f.Filename)
	if len(segs) == 0 {
		return match.Candidate{}
	}
	stem := segs[len(segs)-1]
	if i := strings.LastIndexByte(stem, '.'); i > 0 {
		stem = stem[:i]
	}
	stem = trackNoRe.ReplaceAllString(stem, "")
	artists := t.Artists
	if len(artists) == 0 && t.Artist != "" {
		artists = []string{t.Artist}
	}
	var found []string
	for _, a := range artists {
		for _, seg := range segs {
			if hasWords(seg, a) {
				found = append(found, a)
				break
			}
		}
	}
	var keep []string
	for _, part := range strings.Split(stem, " - ") {
		w := words(part)
		if w == "" || strings.Trim(w, "0123456789 ") == "" || w == words(t.Album) {
			continue
		}
		drop := false
		for _, a := range artists {
			drop = drop || w == words(a)
		}
		if !drop {
			keep = append(keep, strings.TrimSpace(part))
		}
	}
	title := strings.Join(keep, " - ")
	if title == "" {
		title = stem
	}
	if len(found) == 0 && len(segs) >= 3 { // Artist/Album/file: the folder above the album
		found = []string{segs[len(segs)-3]}
	}
	return match.Candidate{Title: title, Artists: found, DurationMs: f.Length * 1000}
}

func ext(name string) string {
	segs := split(name)
	if len(segs) == 0 {
		return ""
	}
	b := strings.ToLower(segs[len(segs)-1])
	if i := strings.LastIndexByte(b, '.'); i >= 0 {
		return b[i:]
	}
	return ""
}

// usable keeps files the job can turn into f without a lossy-to-lossy re-encode.
func usable(f format.Format, sf slskd.File) bool {
	if vinylRip(sf.Filename) {
		return false // another master, with surface noise: not the release the track is from
	}
	switch ext(sf.Filename) {
	case ".flac":
		return true
	case ".mp3":
		return f == format.MP3 && sf.BitRate >= 256
	}
	return false
}

// vinylRip reports a path that names a vinyl transfer ("Vinyl", "LP rip", "needle drop").
func vinylRip(name string) bool {
	s := " " + strings.Join(strings.Fields(words(name)), " ") + " "
	for _, w := range []string{" vinyl ", " vinylrip ", " lp rip ", " lprip ", " needle drop ", " needledrop "} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// rank orders files: duration close to the track's, then the best fit for f, then a peer that can
// send now, then a short queue, then a fast peer.
func rank(t meta.Track, f format.Format, fs []slskFile) {
	durTier := func(x slskFile) int {
		if t.DurationMs <= 0 || x.f.Length <= 0 {
			return 1
		}
		d := t.DurationMs/1000 - x.f.Length
		if d < 0 {
			d = -d
		}
		if d <= 3 {
			return 0
		}
		return 2
	}
	fit := func(x slskFile) int {
		switch {
		case f == format.MP3:
			if ext(x.f.Filename) == ".mp3" {
				return 0 // no encode needed
			}
			return 1
		case f == format.FLAC16 || f == format.ALAC16:
			if x.f.BitDepth == 16 {
				return 0 // no down-conversion
			}
			return 1
		case x.f.BitDepth >= 24:
			return 0
		case x.f.BitDepth == 16:
			return 1
		}
		return 2
	}
	avail := func(x slskFile) int {
		switch {
		case x.free:
			return 0
		case x.qlen <= 10:
			return 1
		}
		return 2
	}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if x, y := durTier(a), durTier(b); x != y {
			return x < y
		}
		if x, y := fit(a), fit(b); x != y {
			return x < y
		}
		if x, y := avail(a), avail(b); x != y {
			return x < y
		}
		if a.qlen != b.qlen {
			return a.qlen < b.qlen
		}
		return a.kbs > b.kbs
	})
}

// Search asks the network and returns the best file; the next few are kept for Open to fall back on.
func (s *Soulseek) Search(ctx context.Context, t meta.Track, f format.Format) ([]Result, error) {
	c, _, err := s.get(ctx)
	if err != nil {
		return nil, err
	}
	want := t.Title + " " + t.Version + " " + t.Album
	var ok []slskFile
	for _, q := range slskQueries(t) {
		rs, err := s.collect(ctx, c, q)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, r := range rs {
			if r.Username == "" {
				continue
			}
			for _, sf := range r.Files {
				bad := !usable(f, sf)
				for _, u := range unwanted {
					bad = bad || (hasWords(sf.Filename, u) && !hasWords(want, u))
				}
				x := slskFile{user: r.Username, f: sf, free: r.HasFreeUploadSlot, qlen: r.QueueLength, kbs: r.UploadSpeed / 1024}
				if bad || seen[x.id()] {
					continue
				}
				seen[x.id()] = true
				x.cand = candidate(t, sf)
				if _, good := match.Pick(t, []match.Candidate{x.cand}, match.Opts{}); good {
					ok = append(ok, x)
				}
			}
		}
		if len(ok) > 0 {
			break
		}
	}
	if len(ok) == 0 {
		return nil, nil
	}
	rank(t, f, ok)
	best := ok[0]
	s.mu.Lock()
	if len(s.alts) > 256 { // one entry per track searched: drop the lot now and then
		s.alts = map[string][]slskFile{}
	}
	s.alts[best.id()] = append([]slskFile(nil), ok[1:min(len(ok), 6)]...)
	s.mu.Unlock()
	return []Result{{Source: s.Name(), ID: best.id(), Candidate: best.cand, Kbps: best.f.BitRate,
		Extra: map[string]string{"user": best.user, "file": best.f.Filename, "size": strconv.FormatInt(best.f.Size, 10)}}}, nil
}

// collect runs one search: it waits for slskd to finish, or for enough answers once they stop
// arriving fast, and always deletes the search after.
func (s *Soulseek) collect(ctx context.Context, c *slskd.Client, text string) ([]slskd.Response, error) {
	id, err := c.StartSearch(ctx, text, s.searchMax)
	if err != nil {
		return nil, err
	}
	defer func() {
		dctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.DeleteSearch(dctx, id)
	}()
	start := time.Now()
	var st slskd.SearchState
	for {
		if st, err = c.Search(ctx, id); err != nil {
			return nil, err
		}
		took := time.Since(start)
		if st.IsComplete || (took >= s.settle && st.ResponseCount >= 40) || took >= s.searchMax {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(s.poll / 2):
		}
	}
	c.StopSearch(ctx, id)
	// QA301-B2: a stopped search reads complete before slskd has saved its responses, so an early read is
	// empty and the deferred delete then breaks slskd's own save. Wait until they are readable.
	for saved := time.Now().Add(s.saveMax); ; {
		rs, err := c.Responses(ctx, id)
		if err != nil || len(rs) > 0 || st.ResponseCount == 0 || time.Now().After(saved) {
			return rs, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(s.poll / 2):
		}
	}
}

// Open fetches the chosen file, or the next best when its peer fails, and streams it from disk.
// The file is deleted from slskd's folder when the stream is closed.
func (s *Soulseek) Open(ctx context.Context, r Result, from int64) (*freelane.Stream, error) {
	c, dir, err := s.get(ctx)
	if err != nil {
		return nil, err
	}
	size, _ := strconv.ParseInt(r.Extra["size"], 10, 64)
	tries := []slskFile{{user: r.Extra["user"], f: slskd.File{Filename: r.Extra["file"], Size: size}}}
	s.mu.Lock()
	tries = append(tries, s.alts[r.ID]...)
	s.mu.Unlock()
	var errs []string
	for i, x := range tries {
		path, err := s.fetch(ctx, c, dir, x)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		fh, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		start := int64(0)
		if i == 0 && from > 0 && from < x.f.Size { // a fallback file is another file: the part starts over
			if _, err := fh.Seek(from, io.SeekStart); err == nil {
				start = from
			}
		}
		return &freelane.Stream{Body: &slskBody{File: fh, path: path, root: dir}, Status: 200, Total: x.f.Size, Start: start}, nil
	}
	return nil, fmt.Errorf("soulseek: %s", strings.Join(errs, "; "))
}

// fetch enqueues one file and waits for slskd to finish it. A peer that refuses, keeps us queued
// too long or stops sending is given up on, and the transfer cancelled.
func (s *Soulseek) fetch(ctx context.Context, c *slskd.Client, dir string, x slskFile) (string, error) {
	tr, err := c.Enqueue(ctx, x.user, x.f)
	if err != nil {
		return "", err
	}
	defer func() {
		dctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.Cancel(dctx, x.user, tr.ID) // drops it from slskd's list either way
	}()
	start, moved, last := time.Now(), time.Now(), int64(-1)
	rep := PeerReportOf(ctx)
	for {
		t, err := c.Transfer(ctx, x.user, tr.ID)
		switch {
		case err != nil && slskd.IsStatus(err, 404): // gone from the list: finished if the file is there
			if p := locate(dir, x.f); p != "" {
				return p, nil
			}
			return "", errors.New("transfer lost")
		case err != nil:
			return "", err
		case t.OK():
			for i := 0; i < 10; i++ { // slskd moves it out of "incomplete" right after
				if p := locate(dir, x.f); p != "" {
					return p, nil
				}
				time.Sleep(s.poll / 2)
			}
			return "", errors.New("finished file not found")
		case t.Done():
			return "", fmt.Errorf("peer %s", strings.ToLower(strings.TrimPrefix(t.State, "Completed, ")))
		}
		if t.BytesTransferred != last {
			last, moved = t.BytesTransferred, time.Now()
		}
		switch {
		case t.BytesTransferred == 0 && rep.Queued != nil:
			place := 0
			if t.PlaceInQueue != nil {
				place = *t.PlaceInQueue
			}
			rep.Queued(x.user, place)
		case t.BytesTransferred > 0 && rep.Progress != nil:
			rep.Progress(t.BytesTransferred, x.f.Size)
		}
		now := time.Now()
		switch {
		case t.BytesTransferred == 0 && now.Sub(start) > s.queueMax:
			return "", errors.New("peer queue too long")
		case t.BytesTransferred > 0 && now.Sub(moved) > s.stallMax:
			return "", errors.New("transfer stalled")
		case now.Sub(start) > s.totalMax:
			return "", errors.New("transfer too slow")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(s.poll):
		}
	}
}

// locate finds the finished file under dir by its name (slskd may add a suffix on a clash) and size.
func locate(dir string, f slskd.File) string {
	segs := split(f.Filename)
	if dir == "" || len(segs) == 0 {
		return ""
	}
	name := segs[len(segs)-1]
	e := filepath.Ext(name)
	stem := strings.TrimSuffix(name, e)
	var best string
	var when time.Time
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		n := d.Name()
		if n != name && !(strings.HasPrefix(n, stem+"_") && strings.EqualFold(filepath.Ext(n), e)) {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.Size() == f.Size && !fi.ModTime().Before(when) {
			best, when = p, fi.ModTime()
		}
		return nil
	})
	return best
}

// slskBody removes the file, and the folders slskd made for it, once the job is done with it.
type slskBody struct {
	*os.File
	path, root string
}

func (b *slskBody) Close() error {
	err := b.File.Close()
	os.Remove(b.path)
	root := filepath.Clean(b.root)
	for d := filepath.Dir(b.path); strings.HasPrefix(d, root+string(os.PathSeparator)); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break
		}
	}
	return err
}
