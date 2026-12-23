package job

import (
	"context"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/meta"
)

func rows(ids ...string) []meta.Track {
	var ts []meta.Track
	for _, id := range ids {
		ts = append(ts, meta.Track{RowID: id, Title: "Intro"})
	}
	return ts
}

func stub(t *testing.T, f func(ctx context.Context, tr meta.Track, progress func(d, tot int64)) (Result, error)) {
	old := downloadTrack
	downloadTrack = func(ctx context.Context, _ *freelane.Client, _ Placer, tr meta.Track, _ Config, p func(d, tot int64)) (Result, error) {
		return f(ctx, tr, p)
	}
	t.Cleanup(func() { downloadTrack = old })
}

func collect(ctx context.Context, tracks []meta.Track) (Summary, []RowEvent) {
	var evs []RowEvent
	s := DownloadRelease(ctx, nil, nil, tracks, Config{}, func(e RowEvent) { evs = append(evs, e) })
	return s, evs
}

func final(evs []RowEvent, id string) (RowEvent, bool) {
	var last RowEvent
	ok := false
	for _, e := range evs {
		if e.RowID == id {
			last, ok = e, true
		}
	}
	return last, ok
}

func TestRunsInOrder(t *testing.T) {
	var order []string
	stub(t, func(_ context.Context, tr meta.Track, p func(d, tot int64)) (Result, error) {
		order = append(order, tr.RowID)
		p(5, 10)
		return Result{Path: "p" + tr.RowID}, nil
	})
	s, evs := collect(context.Background(), rows("a", "b", "c"))
	if len(order) != 3 || order[0] != "a" || order[1] != "b" || order[2] != "c" {
		t.Fatalf("order %v", order)
	}
	if s.Done != 3 {
		t.Fatalf("%+v", s)
	}
	var doneOrder []string
	sawProgress := false
	for _, e := range evs {
		if e.State == "done" {
			doneOrder = append(doneOrder, e.RowID)
			if e.Result == nil || e.Result.Path != "p"+e.RowID {
				t.Fatalf("result on %s: %+v", e.RowID, e.Result)
			}
		}
		if e.State == "downloading" && e.Total == 10 {
			sawProgress = true
		}
	}
	if len(doneOrder) != 3 || doneOrder[0] != "a" || doneOrder[2] != "c" || !sawProgress {
		t.Fatalf("%v %v", doneOrder, sawProgress)
	}
}

func TestSameTitleRows(t *testing.T) {
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		if tr.RowID == "r2" {
			return Result{}, &NoSourceError{Reasons: []string{"x"}}
		}
		return Result{}, nil
	})
	_, evs := collect(context.Background(), rows("r1", "r2"))
	e1, _ := final(evs, "r1")
	e2, _ := final(evs, "r2")
	if e1.State != "done" || e2.State != "failed" {
		t.Fatalf("%+v %+v", e1, e2)
	}
}

func TestFailureContinues(t *testing.T) {
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		if tr.RowID == "b" {
			return Result{}, &NoSourceError{Reasons: []string{"deezer: not available"}}
		}
		return Result{}, nil
	})
	s, evs := collect(context.Background(), rows("a", "b", "c"))
	if s.Done != 2 || s.Skipped != 0 || s.Failed != 1 {
		t.Fatalf("%+v", s)
	}
	if e, _ := final(evs, "b"); e.State != "failed" || e.Err == "" {
		t.Fatalf("%+v", e)
	}
}

func TestDailyLimitContinues(t *testing.T) {
	reset := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		if tr.RowID == "a" {
			return Result{}, &ErrDailyLimit{Reset: reset}
		}
		if tr.RowID == "c" {
			return Result{DailyLimit: true, Skipped: false}, nil // direct source served it
		}
		return Result{Skipped: true}, nil
	})
	s, evs := collect(context.Background(), rows("a", "b", "c"))
	if s.DailyLimit != 2 || s.Failed != 1 || s.Skipped != 1 || s.Done != 1 {
		t.Fatalf("%+v", s)
	}
	if e, _ := final(evs, "b"); e.State != "skipped" {
		t.Fatalf("%+v", e)
	}
	if e, _ := final(evs, "a"); e.Kind != "daily_limit" || s.Reset == nil || !s.Reset.Equal(reset) {
		t.Fatalf("%+v %v", e, s.Reset)
	}
}

func TestNoFFmpegKind(t *testing.T) {
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		if tr.RowID == "a" {
			return Result{}, &NoSourceError{Reasons: []string{"deezer: needs FFmpeg"}}
		}
		return Result{}, &NoSourceError{Reasons: []string{"deezer: not found"}}
	})
	_, evs := collect(context.Background(), rows("a", "b"))
	if e, _ := final(evs, "a"); e.Kind != "no_ffmpeg" {
		t.Fatalf("%+v", e)
	}
	if e, _ := final(evs, "b"); e.Kind != "no_source" {
		t.Fatalf("%+v", e)
	}
}

func TestSignedOutStops(t *testing.T) {
	calls := 0
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		calls++
		if tr.RowID == "b" {
			return Result{}, ErrSignedOut
		}
		return Result{}, nil
	})
	s, evs := collect(context.Background(), rows("a", "b", "c", "d"))
	if calls != 2 || s.Done != 1 || s.Failed != 3 || !s.SignedOut {
		t.Fatalf("calls %d %+v", calls, s)
	}
	for _, id := range []string{"b", "c", "d"} {
		if e, _ := final(evs, id); e.State != "failed" || e.Err != "signed out" || e.Kind != "signed_out" {
			t.Fatalf("%s %+v", id, e)
		}
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	stub(t, func(c context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		calls++
		cancel()
		return Result{}, c.Err()
	})
	s, evs := collect(ctx, rows("a", "b", "c"))
	if calls != 1 || !s.Cancelled || s.Failed != 0 || s.Done != 0 {
		t.Fatalf("calls %d %+v", calls, s)
	}
	if _, started := final(evs, "b"); started {
		for _, e := range evs {
			if e.RowID == "b" && e.State != "waiting" {
				t.Fatalf("b moved: %+v", e)
			}
		}
	}
	if e, _ := final(evs, "a"); e.State != "failed" || e.Err != "cancelled" {
		t.Fatalf("%+v", e)
	}
}

// A track whose sources failed only transiently (busy lane, dropped connection) is tried again after a pause
// before its row is marked failed; a plain "not available" answer is not (negative control).
func TestTransientFailureRetriedBeforeFailed(t *testing.T) {
	var waited []time.Duration
	old := pause
	pause = func(_ context.Context, d time.Duration) error { waited = append(waited, d); return nil }
	t.Cleanup(func() { pause = old })
	calls := map[string]int{}
	stub(t, func(_ context.Context, tr meta.Track, _ func(d, tot int64)) (Result, error) {
		calls[tr.RowID]++
		switch {
		case tr.RowID == "busy" && calls["busy"] < 3: // fails twice, works on the last try
			return Result{}, &NoSourceError{Reasons: []string{"qobuz:hires: download interrupted"}, Transient: true}
		case tr.RowID == "gone":
			return Result{}, &NoSourceError{Reasons: []string{"qobuz:hires: not available"}}
		case tr.RowID == "down":
			return Result{}, &NoSourceError{Reasons: []string{"qobuz:hires: timed out"}, Transient: true}
		}
		return Result{Path: "p"}, nil
	})
	s, evs := collect(context.Background(), rows("busy", "gone", "down"))
	if calls["busy"] != 3 || calls["gone"] != 1 || calls["down"] != 1+len(transientWaits) {
		t.Fatalf("calls %v", calls)
	}
	if e, _ := final(evs, "busy"); e.State != "done" {
		t.Fatalf("busy ended %+v", e)
	}
	if e, _ := final(evs, "down"); e.State != "failed" || e.Kind != "no_source" {
		t.Fatalf("down ended %+v", e)
	}
	if s.Done != 1 || s.Failed != 2 || len(waited) != 2*len(transientWaits) || waited[0] != transientWaits[0] || waited[1] != transientWaits[1] {
		t.Fatalf("%+v waited %v", s, waited)
	}
}

// A cancel during the pause ends the run instead of trying again.
func TestTransientRetryStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	old := pause
	pause = func(c context.Context, _ time.Duration) error { cancel(); return c.Err() }
	t.Cleanup(func() { pause = old })
	calls := 0
	stub(t, func(context.Context, meta.Track, func(d, tot int64)) (Result, error) {
		calls++
		return Result{}, &NoSourceError{Transient: true}
	})
	s, _ := collect(ctx, rows("a", "b"))
	if calls != 1 || !s.Cancelled {
		t.Fatalf("calls %d %+v", calls, s)
	}
}
