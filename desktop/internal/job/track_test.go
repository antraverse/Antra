package job

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/devicekey"
	"github.com/anandprtp/Antra/desktop/internal/download"
	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/freelane/freelanetest"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/naming"
	"github.com/anandprtp/Antra/desktop/internal/tag"
)

var ctx = context.Background()

type placer struct {
	dir     string
	exists  bool
	placed  int
	partErr error
}

func (p *placer) Target(_ meta.Track, out naming.Output) (string, string, bool, error) {
	final := filepath.Join(p.dir, "t"+out.Ext)
	if p.partErr != nil {
		return "", "", false, p.partErr
	}
	if p.exists {
		return "", final, true, nil
	}
	return final, "", false, nil
}
func (*placer) Tidy(meta.Track, string) {}
func (p *placer) Place(_ context.Context, _ meta.Track, part string, out naming.Output) (string, error) {
	p.placed++
	final := filepath.Join(p.dir, "t"+out.Ext)
	return final, os.Rename(part, final)
}

func setup(t *testing.T) (*freelane.Client, *freelanetest.Server, *placer) {
	t.Helper()
	fk := freelanetest.New(t)
	dir := t.TempDir()
	k, _, err := devicekey.LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := freelane.New(fk.URL, k, freelane.NewStore(dir))
	if err := c.Activate(ctx, freelanetest.GoodAT, "pc"); err != nil {
		t.Fatal(err)
	}
	old := writeTags // these tests compare file bytes; tagging has its own tests
	writeTags = func(string, tag.Fields, tag.Options) error { return nil }
	t.Cleanup(func() { writeTags = old })
	return c, fk, &placer{dir: t.TempDir()}
}

func flac(n int) []byte { return flacWith(n, 16, 44100) }

// flacWith is "fLaC", a valid STREAMINFO for bits/rate, then filler frames.
func flacWith(n, bits, rate int) []byte {
	si := make([]byte, 34)
	binary.BigEndian.PutUint16(si[0:], 4096)
	binary.BigEndian.PutUint16(si[2:], 4096)
	binary.BigEndian.PutUint64(si[10:], uint64(rate)<<44|uint64(1)<<41|uint64(bits-1)<<36)
	b := append([]byte{'f', 'L', 'a', 'C', 0x80, 0, 0, 34}, si...)
	for len(b) < n {
		b = append(b, 'x')
	}
	return b
}

var cfg16 = Config{Format: format.FLAC16, Allow16: true, PreferExplicit: true}

var track = meta.Track{Title: "T", Artist: "A", ISRC: "USUM72401994", DeezerID: "111", DurationMs: 200000}

func TestDeezerFirst(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || r.Source != "deezer" || p.placed != 1 || fk.Hits["/go/v1/free/ids"] != 0 {
		t.Fatalf("%+v %v placed=%d ids=%d", r, err, p.placed, fk.Hits["/go/v1/free/ids"])
	}
}

func TestDeezerNotAvailableUsesTidal(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil) // deezer 111 has no stream -> 404
	if err != nil || r.Source != "tidal" || len(r.Reasons) != 1 || r.Reasons[0] != "deezer:lossless: not available" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestNoDeezerIDUsesIDsAndSkipsDeezerStream(t *testing.T) {
	c, fk, p := setup(t)
	tr := track
	tr.DeezerID = ""
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	r, err := DownloadTrack(ctx, c, p, tr, cfg16, nil)
	if err != nil || r.Source != "tidal" || fk.Hits["/go/v1/free/stream/deezer/111"] != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestNoISRCNoTidal(t *testing.T) {
	c, fk, p := setup(t)
	tr := track
	tr.ISRC = ""
	_, err := DownloadTrack(ctx, c, p, tr, cfg16, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) || ns.Reasons[1] != "tidal:lossless: no ISRC" || fk.Hits["/go/v1/free/ids"] != 0 {
		t.Fatalf("%v", err)
	}
}

func TestNeedsConversionReasons(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("tidal", "222", []byte("\x00\x00\x00 ftypmp4 not flac data"), "audio/mp4")
	_, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	var ns *NoSourceError
	if !errors.Is(err, ErrNoSource) || !errors.As(err, &ns) ||
		ns.Reasons[0] != "deezer:lossless: not available" || ns.Reasons[1] != "tidal:lossless: needs FFmpeg (not found)" || p.placed != 0 {
		t.Fatalf("%v", err)
	}
	if _, e := os.Stat(filepath.Join(p.dir, "t.flac.part")); !os.IsNotExist(e) {
		t.Fatal("part left")
	}
}

func TestDailyLimitStopsAtOnce(t *testing.T) {
	c, fk, p := setup(t)
	fk.PerDay = 0
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	_, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	var dl *ErrDailyLimit
	if !errors.As(err, &dl) || !dl.Reset.After(time.Now()) || dl.Reset.Hour() != 0 ||
		p.placed != 0 || fk.Hits["/go/v1/free/ids"] != 0 || fk.Hits["/go/v1/free/stream/tidal/222"] != 0 {
		t.Fatalf("%v", err)
	}
	if _, e := os.Stat(filepath.Join(p.dir, "t.flac.part")); !os.IsNotExist(e) {
		t.Fatal("part left")
	}
}

func TestRateLimitedWaitsOnceAndRetries(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	fk.Force["/go/v1/free/stream/deezer/111"] = &freelanetest.Forced{Status: 429, Kind: "rate_limited", RetryAfter: 90, Times: 1}
	var waited []time.Duration
	old := pause
	pause = func(_ context.Context, d time.Duration) error { waited = append(waited, d); return nil }
	defer func() { pause = old }()
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || r.Source != "deezer" || len(waited) != 1 || waited[0] != 30*time.Second {
		t.Fatalf("%+v %v %v", r, err, waited)
	}
}

func TestExistsCostsNothing(t *testing.T) {
	c, fk, p := setup(t)
	p.exists = true
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || !r.Skipped || r.Path == "" || len(fk.Hits) != 1 { // only activate
		t.Fatalf("%+v %v %v", r, err, fk.Hits)
	}
}

func TestCancelKeepsPart(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(2<<20), "audio/flac")
	cctx, cancel := context.WithCancel(ctx)
	_, err := DownloadTrack(cctx, c, p, track, cfg16, func(done, total int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	if fi, e := os.Stat(filepath.Join(p.dir, "t.flac.part")); e != nil || fi.Size() == 0 {
		t.Fatalf("part not kept: %v", e)
	}
}

func TestSignedOut(t *testing.T) {
	c, fk, p := setup(t)
	fk.RevokeAll()
	_, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("%v", err)
	}
}

func TestTransportTimeoutIsPerSource(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	old := openStream
	openStream = func(ctx context.Context, c *freelane.Client, svc, id, q string, from int64) (*freelane.Stream, error) {
		if svc == "deezer" {
			return nil, fmt.Errorf("%w: %w", freelane.ErrUnavailable, context.DeadlineExceeded)
		}
		return old(ctx, c, svc, id, q, from)
	}
	defer func() { openStream = old }()
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || r.Source != "tidal" || r.Reasons[0] != "deezer:lossless: timed out" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestIDsFailureReason(t *testing.T) {
	c, fk, p := setup(t)
	fk.Force["/go/v1/free/ids"] = &freelanetest.Forced{Status: 503, Kind: "x"}
	_, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) || ns.Reasons[1] != "tidal:lossless: id lookup failed (temporarily unavailable)" || !ns.Transient {
		t.Fatalf("%v %+v", err, ns)
	}
}

// Negative control: every source answering "not available" is final, not transient.
func TestNotAvailableIsNotTransient(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": nil, "asin": nil}
	_, err := DownloadTrack(ctx, c, p, meta.Track{Title: track.Title, Artist: track.Artist, ISRC: track.ISRC}, cfg16, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) || ns.Transient {
		t.Fatalf("%v %+v", err, ns)
	}
}

func TestTransientKinds(t *testing.T) {
	for _, e := range []error{freelane.ErrUnavailable, download.ErrShort, context.DeadlineExceeded, io.ErrUnexpectedEOF,
		&freelane.LimitError{Kind: "rate_limited"}, &net.OpError{Op: "read", Err: errors.New("connection reset")}} {
		if !transient(e) {
			t.Errorf("%v should be transient", e)
		}
	}
	for _, e := range []error{freelane.ErrNotAvailable, freelane.ErrNoISRC, &download.WrongBodyError{}, context.Canceled,
		&freelane.LimitError{Kind: "daily_limit"}, errors.New("no match")} {
		if transient(e) {
			t.Errorf("%v should not be transient", e)
		}
	}
}

func TestSecondRateLimitedFailsOver(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	fk.Force["/go/v1/free/stream/deezer/111"] = &freelanetest.Forced{Status: 429, Kind: "rate_limited", RetryAfter: 1}
	old := pause
	pause = func(context.Context, time.Duration) error { return nil }
	defer func() { pause = old }()
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || r.Source != "tidal" || r.Reasons[0] != "deezer:lossless: rate limited" {
		t.Fatalf("%+v %v", r, err)
	}
}

func partFiles(p *placer) (part, marker bool) {
	_, e1 := os.Stat(filepath.Join(p.dir, "t.flac.part"))
	_, e2 := os.Stat(filepath.Join(p.dir, "t.flac.part.src"))
	return e1 == nil, e2 == nil
}

func TestShortOnDeezerThenTidalFreshPart(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	fk.Stream("deezer", "111", flac(200000), "audio/flac")
	tb := flac(900) // under the break point, so tidal finishes
	tb[100] = 'T'
	fk.Stream("tidal", "222", tb, "audio/flac")
	fk.BreakAfter, fk.BreakAlways = 1000, true // deezer breaks on every attempt
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if err != nil || r.Source != "tidal" || r.Reasons[0] != "deezer:lossless: download interrupted" {
		t.Fatalf("%+v %v", r, err)
	}
	if got, _ := os.ReadFile(r.Path); !bytes.Equal(got, tb) {
		t.Fatalf("final file is not tidal's bytes (%d)", len(got))
	}
	if a, b := partFiles(p); a || b {
		t.Fatal("part or marker left")
	}
}

func TestIDsFailureReportedForEverySource(t *testing.T) {
	c, fk, p := setup(t)
	tr := track
	tr.DeezerID = ""
	fk.Force["/go/v1/free/ids"] = &freelanetest.Forced{Status: 503, Kind: "x"}
	_, err := DownloadTrack(ctx, c, p, tr, cfg16, nil)
	var ns *NoSourceError
	want := "id lookup failed (temporarily unavailable)"
	if !errors.As(err, &ns) || ns.Reasons[0] != "deezer:lossless: "+want || ns.Reasons[1] != "tidal:lossless: "+want {
		t.Fatalf("%v", err)
	}
}

func TestPartNeverResumedByAnotherSource(t *testing.T) {
	c, fk, p := setup(t)
	part := filepath.Join(p.dir, "t.flac.part")
	os.WriteFile(part, append([]byte("fLaC"), bytes.Repeat([]byte("D"), 100)...), 0o600)
	os.WriteFile(part+".src", []byte("deezer:lossless:111"), 0o600)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": nil}
	tb := flac(5000)
	fk.Stream("tidal", "222", tb, "audio/flac") // deezer 111 not found -> tidal
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if got, _ := os.ReadFile(r.Path); err != nil || r.Source != "tidal" || !bytes.Equal(got, tb) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestSameSourceResumes(t *testing.T) {
	c, fk, p := setup(t)
	body := flac(5000)
	fk.Stream("deezer", "111", body, "audio/flac")
	part := filepath.Join(p.dir, "t.flac.part")
	os.WriteFile(part, body[:2000], 0o600)
	os.WriteFile(part+".src", []byte("deezer:lossless:111"), 0o600)
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if got, _ := os.ReadFile(r.Path); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("%v", err)
	}
	if fk.Hits["/go/v1/free/stream/deezer/111"] != 1 {
		t.Fatal("no single resume open")
	}
	if _, m := partFiles(p); m {
		t.Fatal("marker left after place")
	}
}

func TestMissingMarkerDeletesPart(t *testing.T) {
	c, fk, p := setup(t)
	body := flac(5000)
	fk.Stream("deezer", "111", body, "audio/flac")
	part := filepath.Join(p.dir, "t.flac.part")
	os.WriteFile(part, []byte("fLaCgarbagegarbage"), 0o600)
	r, err := DownloadTrack(ctx, c, p, track, cfg16, nil)
	if got, _ := os.ReadFile(r.Path); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("%v", err)
	}
}

func TestClassifyContext(t *testing.T) {
	live := context.Background()
	if _, fatal := classify(live, context.DeadlineExceeded); fatal {
		t.Fatal("transport deadline must not be fatal")
	}
	dead, cancel := context.WithCancel(live)
	cancel()
	if _, fatal := classify(dead, errors.New("x")); !fatal {
		t.Fatal("caller cancel must be fatal")
	}
}

type tidyPlacer struct {
	placer
	tidied int
	final  string
	perr   error
}

func (p *tidyPlacer) Tidy(meta.Track, string) { p.tidied++ }
func (p *tidyPlacer) Place(_ context.Context, _ meta.Track, part string, out naming.Output) (string, error) {
	if p.perr != nil {
		return p.final, p.perr
	}
	return p.placer.Place(ctx, track, part, out)
}

func TestFailedTrackTidiesFolders(t *testing.T) {
	c, fk, p := setup(t)
	fk.PerDay = 0
	tp := &tidyPlacer{placer: *p}
	DownloadTrack(ctx, c, tp, track, cfg16, nil)
	if tp.tidied != 1 {
		t.Fatalf("tidied %d", tp.tidied)
	}
}

func TestPlacedButPartNotRemovedIsSuccess(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	tp := &tidyPlacer{placer: *p, final: filepath.Join(p.dir, "t.flac"), perr: errors.New("part locked")}
	res, err := DownloadTrack(ctx, c, tp, track, cfg16, nil)
	if err != nil || res.Path != tp.final || tp.tidied != 0 {
		t.Fatalf("%v %v", res, err)
	}
}

func TestSignedOutKeepsPart(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	part := filepath.Join(p.dir, "t.flac.part")
	os.WriteFile(part, flac(100), 0o644)
	os.WriteFile(part+".src", []byte("deezer:lossless:111"), 0o600)
	fk.RevokeAll()
	if _, err := DownloadTrack(ctx, c, p, track, cfg16, nil); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("%v", err)
	}
	if _, e := os.Stat(part); e != nil {
		t.Fatal("part removed on sign-out")
	}
}

func TestDisabledSourcesSkipsTidal(t *testing.T) {
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"deezer": nil, "tidal": "222", "asin": "B0X"}
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	cfg := cfg16
	cfg.DisabledSources = []string{"tidal", "youtube"}
	_, err := DownloadTrack(ctx, c, p, track, cfg, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) {
		t.Fatalf("tidal was disabled but it still downloaded: %v", err)
	}
	for _, r := range ns.Reasons {
		if strings.HasPrefix(r, "tidal") {
			t.Errorf("tidal step ran: %v", ns.Reasons)
		}
	}
}

func TestAllSourcesDisabledNote(t *testing.T) {
	c, _, p := setup(t)
	cfg := cfg16
	cfg.DisabledSources = []string{"deezer", "tidal", "amazon", "qobuz", "netease"}
	_, err := DownloadTrack(ctx, c, p, track, cfg, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) || len(ns.Reasons) != 1 || !strings.Contains(ns.Reasons[0], "turned off") {
		t.Fatalf("%v", err)
	}
	stub(t, func(context.Context, meta.Track, func(d, tot int64)) (Result, error) { return Result{}, err })
	s := DownloadRelease(ctx, c, nil, []meta.Track{track}, cfg, func(RowEvent) {})
	if len(s.Notes) == 0 || !strings.Contains(s.Notes[0], "turned off") {
		t.Fatalf("summary notes %v", s.Notes)
	}
}

// The playlist case: a busy id lookup fails every source of a link without its own ids; the same track tried
// again (what DownloadRelease now does after a pause) looks the ids up afresh and is saved.
func TestBusyLookupThenFreshTryWorks(t *testing.T) {
	c, fk, p := setup(t)
	fk.Stream("deezer", "111", flac(5000), "audio/flac")
	fk.IDsBody = map[string]any{"deezer": "111", "tidal": nil, "asin": nil}
	fk.Force["/go/v1/free/ids"] = &freelanetest.Forced{Status: 503, Kind: "x", Times: 1}
	tr := track
	tr.DeezerID = ""
	_, err := DownloadTrack(ctx, c, p, tr, cfg16, nil)
	var ns *NoSourceError
	if !errors.As(err, &ns) || !ns.Transient {
		t.Fatalf("first try %v", err)
	}
	r, err := DownloadTrack(ctx, c, p, tr, cfg16, nil)
	if err != nil || r.Source != "deezer" {
		t.Fatalf("second try %+v %v", r, err)
	}
}

// The gateway matches by ISRC only. A compilation's remaster ISRC may be carried by no store but the compilation's
// (Oasis, Time Flies... (Remastered)): Deezer answers with a copy it cannot stream. When every step failed, the same
// song under its other ISRC is tried for the gateway steps that get another id.
func TestAltISRCSecondPass(t *testing.T) {
	c, fk, p := setup(t)
	tr := track
	tr.DeezerID = ""
	fk.IDsByISRC = map[string]map[string]any{"USUM72401994": {"deezer": "999"}, "GBBQY0500089": {"deezer": "999", "tidal": "222"}}
	fk.Stream("tidal", "222", flac(5000), "audio/flac")
	cfg := cfg16
	asked := 0
	cfg.AltISRC = func(_ context.Context, t meta.Track) (string, bool) { asked++; return "GBBQY0500089", true }
	r, err := DownloadTrack(ctx, c, p, tr, cfg, nil)
	if err != nil || r.Source != "tidal" || asked != 1 || fk.Hits["/go/v1/free/stream/deezer/999"] != 1 {
		t.Fatalf("%+v %v asked=%d deezer=%d", r, err, asked, fk.Hits["/go/v1/free/stream/deezer/999"])
	}

	asked = 0 // found under its own ISRC: no search
	fk.IDsByISRC["USUM72401994"] = map[string]any{"tidal": "222"}
	if _, err := DownloadTrack(ctx, c, &placer{dir: t.TempDir()}, tr, cfg, nil); err != nil || asked != 0 {
		t.Fatalf("%v asked=%d", err, asked)
	}
}

// F5b: a FLAC job whose TIDAL "hires" answer is an AAC MP4 refuses it from its head and saves Qobuz's
// 24-bit FLAC instead; the AAC is never saved as the track.
func TestLossyMP4RefusedNextSource(t *testing.T) {
	ff := needFF(t)
	c, fk, p := setup(t)
	aac := []byte("\x00\x00\x00\x18ftypiso6\x00\x00\x00\x00iso6dash\x00\x00\x00\x40moov\x00\x00\x00\x38trak\x00\x00\x00\x30stsd\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x00\x20mp4a")
	aac = append(aac, make([]byte, 2<<20)...)
	fk.IDsBody = map[string]any{"tidal": "222", "qobuz": "333"}
	fk.Stream("tidal", "222", aac, "audio/mp4")
	fk.Stream("qobuz", "333", flacWith(5000, 24, 96000), "audio/flac")
	tr := meta.Track{Title: "Song", Artist: "Band", Album: "LP", ISRC: "USUM72401994"}
	r, err := DownloadTrack(context.Background(), c, p, tr, Config{Format: format.FLAC24, FFmpeg: ff}, nil)
	if err != nil || r.Source != "qobuz" {
		t.Fatalf("%+v %v", r, err)
	}
	if !strings.Contains(strings.Join(r.Reasons, ";"), "tidal:hires: lossy, refused") {
		t.Fatalf("reasons %v", r.Reasons)
	}
}
