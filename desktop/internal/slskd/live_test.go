package slskd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLiveAdoptAndStop: an app restart finds the slskd it left running (by its key, without a second
// start), and Stop ends it. Off unless ANTRA_SLSK_LIVE=1 with ANTRA_SLSK_DIR from internal/direct's
// TestSoulseekLive.
func TestLiveAdoptAndStop(t *testing.T) {
	dir := os.Getenv("ANTRA_SLSK_DIR")
	if os.Getenv("ANTRA_SLSK_LIVE") != "1" || dir == "" {
		t.Skip("set ANTRA_SLSK_LIVE=1 and ANTRA_SLSK_DIR")
	}
	b, err := os.ReadFile(filepath.Join(dir, "test-account.txt"))
	if err != nil {
		t.Fatal(err)
	}
	user, pass := string(b[:15]), string(b[16:])
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	first := New(filepath.Join(dir, "slskd"))
	if _, err := first.Ensure(ctx, user, pass); err != nil {
		t.Fatal(err)
	}
	pid := first.load().PID
	// a new app session: same folder, no memory of the process
	second := New(filepath.Join(dir, "slskd"))
	start := time.Now()
	c, err := second.Ensure(ctx, user, pass)
	if err != nil {
		t.Fatal(err)
	}
	if second.load().PID != pid || second.cmd != nil {
		t.Fatalf("restarted instead of adopting: pid %d -> %d", pid, second.load().PID)
	}
	t.Logf("adopted pid %d in %s", pid, time.Since(start).Round(time.Millisecond))
	second.Stop()
	time.Sleep(2 * time.Second)
	if _, err := c.Server(context.Background()); err == nil {
		t.Fatal("still running after Stop")
	}
}
