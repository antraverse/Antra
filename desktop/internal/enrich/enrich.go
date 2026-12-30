// Package enrich fills what a loader left out: ISRC (guessed, flagged),
// release date, preview URL and a row id per track.
package enrich

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/match"
	"github.com/anandprtp/Antra/desktop/internal/meta"
)

const (
	poolSize    = 8
	maxLookups  = 5000
	minScore    = 0.82
	maxDeltaSec = 5
)

// guessCandidate decides whether a Deezer hit is the wanted recording
// (C4-R3): the score (which caps any mix/version mismatch at 0.40) must reach
// 0.82 and both durations must be known and within 5 s.
func guessCandidate(t, c meta.Track) bool {
	if t.DurationMs <= 0 || c.DurationMs <= 0 {
		return false
	}
	if d := t.DurationMs - c.DurationMs; d > maxDeltaSec*1000 || d < -maxDeltaSec*1000 {
		return false
	}
	title := c.Title
	if v := strings.TrimSpace(c.Version); v != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(v)) {
		title += " (" + v + ")"
	}
	return match.Score(t, match.Candidate{Title: title, Artists: c.Artists, DurationMs: c.DurationMs}) >= minScore
}

// Limiter spaces Deezer calls for every Enrich in the process. Deezer allows about 50
// calls per 5 s per IP, and several previews can enrich at once.
type Limiter struct {
	mu    sync.Mutex
	every time.Duration
	next  time.Time
}

func NewLimiter(every time.Duration) *Limiter { return &Limiter{every: every} }

// Wait blocks until the caller's turn or ctx ends.
func (l *Limiter) Wait(ctx context.Context) error {
	l.mu.Lock()
	now := time.Now()
	at := l.next
	if at.Before(now) {
		at = now
	}
	l.next = at.Add(l.every)
	l.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}

var (
	Limit     = NewLimiter(time.Second / 8) // shared by every Enrich; tests may swap it
	quotaWait = 5 * time.Second             // pause before the one retry after Deezer's quota error
	errBudget = errors.New("enrich: lookup budget spent")
)

// Budget caps Deezer lookups across all the releases of one preview.
type Budget struct{ left atomic.Int64 }

// NewBudget allows 5,000 lookups.
func NewBudget() *Budget { return newBudget(maxLookups) }

func newBudget(n int64) *Budget {
	b := &Budget{}
	b.left.Store(n)
	return b
}

// lookup runs the Deezer calls of one track and remembers whether one failed for a
// reason other than "not there" (quota, network, budget).
type lookup struct {
	ctx    context.Context
	d      *meta.Deezer
	b      *Budget
	failed bool
}

func (lk *lookup) do(fn func() error) error {
	if lk.b.left.Add(-1) < 0 {
		lk.failed = true
		return errBudget
	}
	for try := 0; ; try++ {
		if err := Limit.Wait(lk.ctx); err != nil {
			return err
		}
		err := fn()
		if try == 0 && errors.Is(err, meta.ErrDeezerQuota) {
			t := time.NewTimer(quotaWait)
			select {
			case <-t.C:
			case <-lk.ctx.Done():
				t.Stop()
				return lk.ctx.Err()
			}
			continue
		}
		if err != nil && !errors.Is(err, meta.ErrDeezerNotFound) && lk.ctx.Err() == nil {
			lk.failed = true
		}
		return err
	}
}

func (lk *lookup) read(ref string) (meta.Track, bool) {
	var tr meta.Track
	err := lk.do(func() (e error) { tr, e = lk.d.TrackByRef(lk.ctx, ref); return })
	return tr, err == nil
}

// GuessISRC searches Deezer for t and returns the ISRC of the best hit that
// passes guessCandidate. It costs one search plus one track read.
func GuessISRC(ctx context.Context, d *meta.Deezer, t meta.Track) (string, bool) {
	tr, ok := (&lookup{ctx: ctx, d: d, b: NewBudget()}).guess(t)
	return tr.ISRC, ok && tr.ISRC != ""
}

func (lk *lookup) guess(t meta.Track) (meta.Track, bool) {
	var hits []meta.Track
	if err := lk.do(func() (e error) { hits, e = lk.d.SearchTracks(lk.ctx, strings.TrimSpace(t.Artist+" "+t.Title)); return }); err != nil {
		return lk.guessSecond(t)
	}
	best := bestHit(t, hits)
	if best < 0 {
		return lk.guessSecond(t)
	}
	full, ok := lk.read(hits[best].DeezerID) // search hits lack the ISRC
	if !ok || full.ISRC == "" {
		return meta.Track{}, false
	}
	return full, true
}

// bestHit is the best of rankHits, or -1.
func bestHit(t meta.Track, hits []meta.Track) int {
	if r := rankHits(t, hits); len(r) > 0 {
		return r[0]
	}
	return -1
}

// rankHits is the hits passing guessCandidate, best first: the same explicitness as t when both say (a clean edit
// has the explicit one's length, so length alone picked it as often as not), then the closest length.
func rankHits(t meta.Track, hits []meta.Track) []int {
	var ok []int
	for i, h := range hits {
		if guessCandidate(t, h) {
			ok = append(ok, i)
		}
	}
	miss := func(h meta.Track) bool { return t.Explicit != nil && h.Explicit != nil && *t.Explicit != *h.Explicit }
	dist := func(h meta.Track) int {
		if d := t.DurationMs - h.DurationMs; d >= 0 {
			return d
		} else {
			return -d
		}
	}
	sort.SliceStable(ok, func(x, y int) bool {
		a, b := hits[ok[x]], hits[ok[y]]
		if miss(a) != miss(b) {
			return !miss(a)
		}
		return dist(a) < dist(b)
	})
	return ok
}

// Second is a second ISRC guess source, tried when Deezer's search has no acceptable hit: Deezer is not offered in
// some countries (India) and its search answers [] there. Search gives candidates without an ISRC; Full reads one
// hit with its ISRC and album date (false = no ISRC).
type Second struct {
	Search func(ctx context.Context, q string) ([]meta.Track, error)
	Full   func(ctx context.Context, hit meta.Track) (meta.Track, bool)
}

// SecondGuess is set once by the app (Spotify search); nil = Deezer only.
var SecondGuess *Second

var isrcRe = regexp.MustCompile(`^[A-Z0-9]{12}$`)

var secondLimit = NewLimiter(150 * time.Millisecond) // a few searches a second at most, whatever the pool size

// guessSecond applies the same acceptance rule (guessCandidate) to the second source's hits; the ISRC it finds is
// then read on Deezer for the date, preview and album, as a Deezer guess would give them.
func (lk *lookup) guessSecond(t meta.Track) (meta.Track, bool) {
	sg := SecondGuess
	if sg == nil || lk.ctx.Err() != nil {
		return meta.Track{}, false
	}
	if lk.b.left.Add(-1) < 0 {
		lk.failed = true
		return meta.Track{}, false
	}
	if secondLimit.Wait(lk.ctx) != nil {
		return meta.Track{}, false
	}
	hits, err := sg.Search(lk.ctx, strings.TrimSpace(t.Artist+" "+t.Title))
	if err != nil {
		if lk.ctx.Err() == nil {
			lk.failed = true
		}
		return meta.Track{}, false
	}
	i := bestHit(t, hits)
	if i < 0 {
		return meta.Track{}, false
	}
	h, ok := sg.Full(lk.ctx, hits[i])
	isrc := strings.ToUpper(strings.TrimSpace(h.ISRC))
	if !ok || !isrcRe.MatchString(isrc) {
		return meta.Track{}, false
	}
	if full, ok := lk.read("isrc:" + isrc); ok && strings.EqualFold(full.ISRC, isrc) {
		return full, true
	}
	h.ISRC = isrc // not on Deezer: the second source's own album and date
	return h, true
}

// altReads caps how many ranked hits AltISRC reads looking for another ISRC.
const altReads = 3

var bracketRe = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)

// AltISRC finds t's song under another ISRC: the same song on another release (a compilation's remaster ISRC that
// no store but the compilation's carries, live: Oasis "Lyla (Remastered)" GBQCP2000025 vs "Lyla" GBBQY0500089).
// The free gateway matches by ISRC only, so this is the text search v2's mirrors did. Same acceptance rule as a
// guess (score, length within 5 s); Deezer's search first, then the second source.
func AltISRC(ctx context.Context, d *meta.Deezer, t meta.Track) (string, bool) {
	own := strings.ToUpper(strings.TrimSpace(t.ISRC))
	lk := &lookup{ctx: ctx, d: d, b: newBudget(2 * (1 + altReads))}
	q := strings.TrimSpace(t.Artist + " " + bracketRe.ReplaceAllString(t.Title, ""))
	other := func(isrc string) bool {
		isrc = strings.ToUpper(strings.TrimSpace(isrc))
		return isrcRe.MatchString(isrc) && isrc != own
	}
	var hits []meta.Track
	if lk.do(func() (e error) { hits, e = d.SearchTracks(ctx, q); return }) == nil {
		for k, i := range rankHits(t, hits) {
			if k == altReads {
				break
			}
			if full, ok := lk.read(hits[i].DeezerID); ok && other(full.ISRC) {
				return strings.ToUpper(full.ISRC), true
			}
		}
	}
	sg := SecondGuess
	if sg == nil || ctx.Err() != nil || secondLimit.Wait(ctx) != nil {
		return "", false
	}
	if hits, err := sg.Search(ctx, q); err == nil {
		for k, i := range rankHits(t, hits) {
			if k == altReads {
				break
			}
			if h, ok := sg.Full(ctx, hits[i]); ok && other(h.ISRC) {
				return strings.ToUpper(strings.TrimSpace(h.ISRC)), true
			}
		}
	}
	return "", false
}

// Enrich fills r in place. Existing ISRCs, dates, previews and row ids are
// never replaced. b is shared by the releases of one preview; nil means a fresh
// 5,000-lookup budget. Tracks left without an ISRC because a lookup failed are
// counted in r.Note.
func Enrich(ctx context.Context, d *meta.Deezer, r *meta.Release, b *Budget, progress func(done, total int)) {
	stampRowIDs(r)
	if b == nil {
		b = NewBudget()
	}
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		done   int
		failed atomic.Int64
		sem    = make(chan struct{}, poolSize)
	)
	total := len(r.Tracks)
	for i := range r.Tracks {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(t *meta.Track) {
			defer func() { <-sem; wg.Done() }()
			lk := &lookup{ctx: ctx, d: d, b: b}
			enrichTrack(lk, t)
			if lk.failed && t.ISRC == "" {
				failed.Add(1)
			}
			if progress != nil {
				mu.Lock()
				done++
				progress(done, total)
				mu.Unlock()
			}
		}(&r.Tracks[i])
	}
	wg.Wait()
	if n := failed.Load(); n > 0 {
		msg := fmt.Sprintf("%d tracks could not be matched", n)
		if n == 1 {
			msg = "1 track could not be matched"
		}
		if r.Note != "" {
			msg = r.Note + "; " + msg
		}
		r.Note = msg
	}
}

func enrichTrack(lk *lookup, t *meta.Track) {
	if t.ISRC != "" && t.PreviewURL != "" && (t.Year > 0 || t.ReleaseDate != "") {
		return
	}
	var src meta.Track
	var ok bool
	switch {
	case t.ISRC != "":
		src, ok = lk.read("isrc:" + t.ISRC)
	case t.DeezerID != "":
		src, ok = lk.read(t.DeezerID)
	}
	if t.ISRC == "" && !ok {
		if g, gok := lk.guess(*t); gok {
			src, ok = g, true
			t.ISRC, t.ISRCGuessed = g.ISRC, true
		}
	} else if t.ISRC == "" && ok && src.ISRC != "" {
		t.ISRC = src.ISRC // read by Deezer id: the source's own ISRC, not a guess
	}
	if !ok {
		return
	}
	if t.PreviewURL == "" {
		t.PreviewURL = src.PreviewURL
	}
	if t.Album == "" && src.Album != "" { // a lone YouTube Music song: the album its recording was found on (v2 filled it too)
		// its art is a video frame: take that album's cover and the song's place on it (QA301-B4)
		t.Album = src.Album
		if src.ArtURL != "" {
			t.ArtURL = src.ArtURL
		}
		if t.TrackNumber == 0 {
			t.TrackNumber, t.DiscNumber = src.TrackNumber, src.DiscNumber
		}
		if t.TrackTotal == 0 {
			t.TrackTotal = src.TrackTotal
		}
		if t.TrackTotal == 0 && src.Source == "deezer" && src.AlbumID != "" { // "3/14", not a bare "3"
			lk.do(func() error { t.TrackTotal = lk.d.AlbumTotal(lk.ctx, src.AlbumID); return nil })
		}
	}
	if t.ReleaseDate == "" && t.Year == 0 {
		t.ReleaseDate, t.Year = src.ReleaseDate, src.Year
	}
	if t.Year == 0 && len(t.ReleaseDate) >= 4 {
		t.Year, _ = strconv.Atoi(t.ReleaseDate[:4])
	}
}

func stampRowIDs(r *meta.Release) {
	seen := map[string]bool{}
	for i := range r.Tracks {
		if id := r.Tracks[i].RowID; id != "" {
			seen[id] = true
		}
	}
	for i := range r.Tracks {
		if r.Tracks[i].RowID != "" {
			continue
		}
		for {
			var b [3]byte
			_, _ = rand.Read(b[:])
			id := fmt.Sprintf("r%d-%s", i, hex.EncodeToString(b[:]))
			if !seen[id] {
				seen[id], r.Tracks[i].RowID = true, id
				break
			}
		}
	}
}
