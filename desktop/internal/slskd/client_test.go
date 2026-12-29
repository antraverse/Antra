package slskd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A Soulseek server that ignores peer-address lookups for a while (seen live for ~6 minutes after a login)
// is waited out on the same peer; a real refusal is not retried.
func TestEnqueueWaitsOutAStalledServer(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v0/transfers/downloads/stall":
			if n.Add(1) <= 3 {
				w.WriteHeader(500)
				w.Write([]byte(`"The wait timed out after 5000 milliseconds"`))
				return
			}
			w.WriteHeader(201)
			w.Write([]byte(`{"enqueued":[{"id":"t1","username":"stall","filename":"a.flac"}]}`))
		default:
			w.WriteHeader(500)
			w.Write([]byte(`"User x appears to be offline"`))
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "k")
	c.backoff = time.Millisecond
	tr, err := c.Enqueue(context.Background(), "stall", File{Filename: "a.flac", Size: 1})
	if err != nil || tr.ID != "t1" || n.Load() != 4 {
		t.Fatalf("%+v %v after %d tries", tr, err, n.Load())
	}
	start := time.Now()
	if _, err := c.Enqueue(context.Background(), "gone", File{Filename: "a.flac", Size: 1}); err == nil || time.Since(start) > time.Second {
		t.Fatalf("an offline peer was retried: %v", err)
	}
	c.stallMax = 20 * time.Millisecond
	n.Store(-1000)
	if _, err := c.Enqueue(context.Background(), "stall", File{Filename: "a.flac", Size: 1}); err == nil {
		t.Fatal("a stall longer than stallMax should give up")
	}
}
