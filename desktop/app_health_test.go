package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchHealth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte(`{"updated_at":"2026-12-24T17:46:53Z","services":{"tidal":{"status":"down"},"qobuz":{"status":"operational"}},"uptime":{"qobuz":{"24h":99.86}}}`))
		case "/lanes":
			w.Write([]byte(`{"services":{"tidal":{"status":"operational"},"qobuz":{"status":"operational"}},"lanes":{"free":{"services":{"tidal":{"status":"restocking"}}},"go":{"services":{"tidal":{"status":"operational"}}}}}`))
		case "/empty":
			w.Write([]byte(`{"services":{}}`))
		default:
			http.Error(w, "no", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	h := fetchHealth(ctx, srv.Client(), srv.URL+"/ok")
	if h.Err != "" || h.Services["tidal"].Status != "down" || h.Services["qobuz"].Status != "operational" || h.Services["qobuz"].Uptime24 != 99.86 {
		t.Fatalf("ok page read wrong: %+v", h)
	}
	if h.Updated != "2026-12-24T17:46:53Z" {
		t.Errorf("updated = %q", h.Updated)
	}
	if _, ok := h.Services["amazon"]; ok {
		t.Error("a source the page does not list must stay absent (unknown), not be filled in")
	}
	// this is the free app: its row comes from the free lane when the page has lanes
	h = fetchHealth(ctx, srv.Client(), srv.URL+"/lanes")
	if h.Services["tidal"].Status != "restocking" || h.Services["qobuz"].Status != "operational" {
		t.Fatalf("lanes page read wrong: %+v", h)
	}
	for _, p := range []string{"/empty", "/fail"} {
		if h := fetchHealth(ctx, srv.Client(), srv.URL+p); h.Err == "" || len(h.Services) != 0 {
			t.Errorf("%s: want an error and no services, got %+v", p, h)
		}
	}
	if h := fetchHealth(ctx, srv.Client(), "http://127.0.0.1:1/x"); h.Err == "" {
		t.Error("unreachable page must report an error")
	}
}
