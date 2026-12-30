package job

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/direct"
	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/freelane/freelanetest"
	"github.com/anandprtp/Antra/desktop/internal/meta"
)

// F4 (contract_b4.md): the free gateway's "not now" answers.

func b4Rig(t *testing.T) (*freelane.Client, *freelanetest.Server, *placer, *[]time.Duration, string) {
	ff := needFF(t)
	c, fk, p := setup(t)
	fk.IDsBody = map[string]any{"tidal": "222", "qobuz": "333"}
	fk.Stream("tidal", "222", flacWith(5000, 24, 96000), "audio/flac")
	fk.Stream("qobuz", "333", flacWith(5000, 24, 96000), "audio/flac")
	waited := &[]time.Duration{}
	old := pause
	pause = func(_ context.Context, d time.Duration) error { *waited = append(*waited, d); return nil }
	t.Cleanup(func() { pause = old })
	return c, fk, p, waited, ff
}

var b4Track = meta.Track{Title: "Song", Artist: "Band", Album: "LP", ISRC: "USUM72401994"}

func busy(pos int, ticket string) freelanetest.NotNow {
	return freelanetest.NotNow{Status: 429, Body: map[string]any{"error": "rate_limited", "code": "busy", "retry_after_s": 2,
		"retry_after": 2, "lane": "free", "service": "tidal", "queue_position": pos, "queue_length": 9, "ticket": ticket, "ticket_ttl_s": 22}}
}

// A busy answer is waited out on the SAME step (TIDAL hires is kept, Qobuz never asked), the first try says
// X-Antra-Ticket: new, every retry carries the ticket, and the row hears its place in line.
func TestB4BusyWaitsKeepsQualityAndSendsTicket(t *testing.T) {
	c, fk, p, waited, ff := b4Rig(t)
	fk.NotNow = map[string][]freelanetest.NotNow{"tidal/222": {busy(3, "t1.abc"), busy(1, "t1.abc")}}
	var seen []Wait
	ctx := WithWaitReport(context.Background(), func(w Wait) { seen = append(seen, w) })
	r, err := DownloadTrack(ctx, c, p, b4Track, Config{Format: format.FLAC24, FFmpeg: ff}, nil)
	if err != nil || r.Source != "tidal" || !strings.Contains(r.Format, "24-bit") {
		t.Fatalf("%+v %v", r, err)
	}
	if want := []string{"new", "t1.abc", "t1.abc"}; !reflect.DeepEqual(fk.Tickets, want) {
		t.Fatalf("tickets %q, want %q", fk.Tickets, want)
	}
	if fk.Hits["/go/v1/free/stream/qobuz/333"] != 0 {
		t.Fatal("stepped to Qobuz while TIDAL said busy")
	}
	if len(*waited) != 2 || (*waited)[0] < 2*time.Second || (*waited)[0] > 2400*time.Millisecond {
		t.Fatalf("waits %v, want 2 s + up to 20%% jitter, twice", *waited)
	}
	if len(seen) != 2 || seen[0].Service != "tidal" || seen[0].Position != 3 || seen[0].Length != 9 || seen[1].Position != 1 {
		t.Fatalf("wait reports %+v", seen)
	}
}

// slot_held and paced are waits too; the fail-over codes move to the next source at once; daily_limit and
// refused take the whole free lane out for this track.
func TestB4FailOverOnlyOnFailOverCodes(t *testing.T) {
	not := func(status int, legacy, code string) freelanetest.NotNow {
		b := map[string]any{"error": legacy, "code": code, "lane": "free", "service": "tidal"}
		if status == 429 || status == 503 || status == 403 {
			b["retry_after_s"] = 5
		}
		return freelanetest.NotNow{Status: status, Body: b}
	}
	for _, c := range []struct {
		ans      freelanetest.NotNow
		want     string // the saved source, "" = none from the gateway
		waits    int
		qobuzHit int
	}{
		{not(429, "rate_limited", "slot_held"), "tidal", 2, 0}, // two answers: both waited out on the same step
		{not(429, "rate_limited", "paced"), "tidal", 2, 0},
		{not(404, "not_found", "not_found"), "qobuz", 0, 1},
		{not(409, "no_lossless", "no_lossless"), "qobuz", 0, 1},
		{not(503, "unavailable", "unavailable"), "qobuz", 0, 1},
		{not(502, "upstream", "upstream"), "qobuz", 0, 1},
		{not(429, "daily_limit", "daily_limit"), "", 0, 0},
		{not(403, "refused", "refused"), "", 0, 0},
	} {
		t.Run(c.ans.Body["code"].(string), func(t *testing.T) {
			cl, fk, p, waited, ff := b4Rig(t)
			fk.NotNow = map[string][]freelanetest.NotNow{"tidal/222": {c.ans}}
			if c.waits == 2 {
				fk.NotNow["tidal/222"] = append(fk.NotNow["tidal/222"], c.ans)
			}
			r, err := DownloadTrack(context.Background(), cl, p, b4Track, Config{Format: format.FLAC24, FFmpeg: ff}, nil)
			if r.Source != c.want || len(*waited) != c.waits || fk.Hits["/go/v1/free/stream/qobuz/333"] != c.qobuzHit {
				t.Fatalf("source %q waits %v qobuz %d (%v %v)", r.Source, *waited, fk.Hits["/go/v1/free/stream/qobuz/333"], r.Reasons, err)
			}
			if c.ans.Body["code"] == "refused" {
				var re *freelane.RefusedError
				if _, err := cl.IDs(context.Background(), b4Track, false); !errors.As(err, &re) {
					t.Fatalf("the free lane was asked again after refused: %v", err)
				}
			}
		})
	}
}

// Today's gateway (no "code"): v3.0.0 behaviour, wait min(Retry-After, 30 s) once, then the next source.
func TestB4OldGatewayUnchanged(t *testing.T) {
	c, fk, p, waited, ff := b4Rig(t)
	old := freelanetest.NotNow{Status: 429, Body: map[string]any{"error": "rate_limited", "retry_after": 9, "retry_after_s": 9}}
	fk.NotNow = map[string][]freelanetest.NotNow{"tidal/222": {old, old}}
	r, err := DownloadTrack(context.Background(), c, p, b4Track, Config{Format: format.FLAC24, FFmpeg: ff}, nil)
	if err != nil || r.Source != "qobuz" || len(*waited) != 1 || (*waited)[0] != 9*time.Second {
		t.Fatalf("%+v %v waits %v", r, err, *waited)
	}
}

// A busy line that never moves is given up after the per-track cap (counted in time waited), then the next source.
func TestB4BusyCapFailsOver(t *testing.T) {
	c, fk, p, waited, ff := b4Rig(t)
	q := make([]freelanetest.NotNow, 400)
	for i := range q {
		q[i] = busy(5, "t1.abc")
	}
	fk.NotNow = map[string][]freelanetest.NotNow{"tidal/222": q}
	old := busyMax
	busyMax = 10 * time.Second // 2 s waits: gives up after a handful
	t.Cleanup(func() { busyMax = old })
	r, err := DownloadTrack(context.Background(), c, p, b4Track, Config{Format: format.FLAC24, FFmpeg: ff}, nil)
	if err != nil || r.Source != "qobuz" || len(*waited) < 4 || len(*waited) > 6 {
		t.Fatalf("%+v %v waits %d", r, err, len(*waited))
	}
}

// peerSource is a direct source that, like Soulseek, fetches the whole file from a peer before it streams.
type peerSource struct{ *fakeSource }

func (p peerSource) Open(ctx context.Context, r direct.Result, from int64) (*freelane.Stream, error) {
	if rep := direct.PeerReportOf(ctx); rep.Queued != nil && rep.Progress != nil {
		rep.Queued("ember", 2)
		rep.Progress(100, int64(len(p.body)))
	}
	return p.fakeSource.Open(ctx, r, from)
}

// QA301-B3: a peer transfer shows on the row: its upload-queue place as a wait, then its bytes as progress.
func TestPeerTransferShownOnRow(t *testing.T) {
	c, fk, _ := setup(t)
	fk.NotFound["deezer"] = true
	ne := hit("netease", track.Title, track.Artist)
	ne.body = flacWith(5000, 16, 44100)
	var waits []Wait
	var prog [][2]int64
	ctx := WithWaitReport(context.Background(), func(w Wait) { waits = append(waits, w) })
	DownloadTrack(ctx, c, &placer{dir: t.TempDir()}, track, Config{Format: format.FLAC16,
		Direct: map[string]direct.Source{"netease": peerSource{ne}}}, func(d, tot int64) { prog = append(prog, [2]int64{d, tot}) })
	if len(waits) != 1 || waits[0] != (Wait{Service: "netease", Peer: "ember", Position: 2}) {
		t.Fatalf("waits %+v", waits)
	}
	if len(prog) == 0 || prog[0] != [2]int64{100, int64(len(ne.body))} {
		t.Fatalf("progress %v", prog)
	}
}
