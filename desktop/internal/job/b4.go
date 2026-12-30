package job

import (
	"context"
	"math/rand/v2"
	"time"
)

// Wait is a B4 "not now" the job is waiting out on one step (contract_b4.md): the service, the place in its
// wait line (busy only; 0 = not known) and how long until the next try.
type Wait struct {
	Service          string
	Peer             string // Soulseek: the file waits in this peer's upload queue (Seconds unused)
	Position, Length int
	Seconds          int
}

type waitKey struct{}

// WithWaitReport has DownloadTrack tell report about each wait (the row shows "Waiting for TIDAL, #3 in line").
func WithWaitReport(ctx context.Context, report func(Wait)) context.Context {
	return context.WithValue(ctx, waitKey{}, report)
}

// busyMax is how long one step waits on busy answers before it moves on (contract: suggested 10 min).
var busyMax = 10 * time.Minute

func reportWait(ctx context.Context, w Wait) {
	if f, ok := ctx.Value(waitKey{}).(func(Wait)); ok && f != nil {
		f(w)
	}
}

// b4Delay is the wait before the next try: Retry-After plus 0-20% jitter, never sooner; without one,
// 250 ms doubling to 4 s (contract_b4.md section 3).
func b4Delay(ra time.Duration, try int) time.Duration {
	if ra <= 0 {
		ra = min(250*time.Millisecond<<min(try, 4), 4*time.Second)
	}
	return ra + time.Duration(rand.Int64N(int64(ra)/5+1))
}
