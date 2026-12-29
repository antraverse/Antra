package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// statusURL is the public status page's data: one up/down row per gateway source, polled by the server every minute.
// It needs no sign-in. When the page splits pools by app (lanes), this app reads the free pool's row:
// "restocking" there means Antra-GO was given the last accounts while new free ones are added.
const statusURL = "https://status.anandserver.cfd/status.json"

const healthFresh = 60 * time.Second // the page itself refreshes once a minute

// SourceState is one gateway source on the status page: operational | degraded | down | ... as the page says it.
type SourceState struct {
	Status   string  `json:"status"`
	Uptime24 float64 `json:"uptime24h"`
}

// SourceHealth is the Sources screen's live column. Err is set when the page could not be read; Services is then empty.
type SourceHealth struct {
	Updated  string                 `json:"updated"`
	Services map[string]SourceState `json:"services"`
	Err      string                 `json:"err,omitempty"`
}

var health struct {
	mu  sync.Mutex
	at  time.Time
	got SourceHealth
}

// SourceHealth reads the public status page (cached for a minute; a failed read is not cached).
func (a *App) SourceHealth() SourceHealth {
	health.mu.Lock()
	defer health.mu.Unlock()
	if !health.at.IsZero() && a.clock().Sub(health.at) < healthFresh {
		return health.got
	}
	hc := a.httpc
	if hc == nil {
		hc = http.DefaultClient
	}
	h := fetchHealth(a.context(), hc, a.statusSource())
	if h.Err == "" {
		health.at, health.got = a.clock(), h
	}
	return h
}

func fetchHealth(ctx context.Context, hc *http.Client, u string) SourceHealth {
	out := SourceHealth{Services: map[string]SourceState{}}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		out.Err = err.Error()
		return out
	}
	res, err := hc.Do(req)
	if err != nil {
		out.Err = "could not reach the status page"
		return out
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		out.Err = "the status page answered " + res.Status
		return out
	}
	var page struct {
		Updated  string `json:"updated_at"`
		Services map[string]struct {
			Status string `json:"status"`
		} `json:"services"`
		Uptime map[string]struct {
			H24 float64 `json:"24h"`
		} `json:"uptime"`
		Lanes struct {
			Free struct {
				Services map[string]struct {
					Status string `json:"status"`
				} `json:"services"`
			} `json:"free"`
		} `json:"lanes"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&page); err != nil || len(page.Services) == 0 {
		out.Err = "the status page sent nothing readable"
		return out
	}
	out.Updated = page.Updated
	for id, s := range page.Services {
		if f, ok := page.Lanes.Free.Services[id]; ok && f.Status != "" {
			s.Status = f.Status
		}
		out.Services[id] = SourceState{Status: s.Status, Uptime24: page.Uptime[id].H24}
	}
	return out
}
