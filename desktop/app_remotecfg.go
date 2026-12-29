package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/remotecfg"
)

// F6, signed remote config (contract_f6.md): fetched at start and every 6 h, the last good copy kept in the
// profile. It may switch sources off, ask for a newer app, show a notice and move the gateway/status within
// the compiled allowlist. It never switches off the updater or sign-in, and never turns on a source the user
// switched off. A dev override (ANTRA_FREE_GATEWAY) wins over it.

var (
	remoteMu       sync.Mutex
	remoteStores   = map[*App]*remotecfg.Store{}
	remoteFallback = remotecfg.Fallback
)

const remoteEvery = 6 * time.Hour

func (a *App) remote() *remotecfg.Store {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if s := remoteStores[a]; s != nil {
		return s
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	s := remotecfg.Open(filepath.Join(dir, profile, "remote"))
	remoteStores[a] = s
	return s
}

// startRemoteConfig fetches now and every 6 h while the app runs; a failure keeps the last good copy.
func (a *App) startRemoteConfig(ctx context.Context) {
	go func() {
		hc := &http.Client{Timeout: 20 * time.Second}
		for {
			fctx, cancel := context.WithTimeout(ctx, time.Minute)
			if err := a.fetchRemote(fctx, hc); err != nil && !errors.Is(err, remotecfg.ErrNone) {
				log.Printf("remote config: kept the last good copy: %v", err)
			}
			cancel()
			select {
			case <-ctx.Done():
				return
			case <-time.After(remoteEvery):
			}
		}
	}()
}

// fetchRemote tries the gateway (signed), then the GitHub copy (unsigned). ErrNone: nothing published.
func (a *App) fetchRemote(ctx context.Context, hc *http.Client) error {
	return a.remote().Fetch(ctx, []remotecfg.Getter{a.remoteGateway, remotecfg.Plain(hc, remoteFallback)})
}

// remoteGateway asks the gateway as a signed free-lane request: the edge answers 401 to unsigned ones. A
// signed-out app has no way to ask, so it goes straight to the fallback.
func (a *App) remoteGateway(ctx context.Context, name string) (*http.Response, error) {
	acc, err := a.acct()
	if err != nil {
		return nil, err
	}
	if _, err := acc.store.Load(); errors.Is(err, freelane.ErrSignedOut) {
		return nil, remotecfg.ErrNone
	}
	return acc.lane.Do(ctx, http.MethodGet, remotecfg.GatewayPath+name, nil, nil)
}

// remoteDisabled is what the config switches off right now (id -> note).
func (a *App) remoteDisabled() map[string]string { return a.remote().Current().Disabled() }

// updateRequired says the running app is older than the config's min_app_version: new downloads are refused
// with the config's message (the updater itself is never blocked).
func (a *App) updateRequired() (bool, string) {
	d := a.remote().Current()
	if d == nil || d.MinApp == "" || !remotecfg.Newer(d.MinApp, a.Version()) {
		return false, ""
	}
	msg := d.UpdateMsg
	if msg == "" {
		msg = "This version of Antra is too old for the free lane. Update from Settings > About."
	}
	return true, msg
}

// gatewayBase is the gateway the account uses: the config's when one is in force (allowlisted host only),
// else the built-in one; a dev override always wins.
func (a *App) gatewayBase() string {
	if profile == "Antra" {
		if d := a.remote().Current(); d != nil && d.Endpoints.Gateway != "" {
			return d.Endpoints.Gateway
		}
	}
	return gatewayURL
}

func (a *App) statusSource() string {
	if d := a.remote().Current(); d != nil && d.Endpoints.Status != "" {
		return d.Endpoints.Status
	}
	return statusURL
}

// RemoteInfo is what the UI shows from the config.
type RemoteInfo struct {
	Notice         *remotecfg.Notice `json:"notice"`
	UpdateRequired bool              `json:"update_required"`
	Recommended    string            `json:"recommended"` // a newer version the config suggests, "" = none
	UpdateMessage  string            `json:"update_message"`
	Disabled       map[string]string `json:"disabled"` // source id -> note
}

// RemoteConfig is the config in force for the UI (empty when none: built-in defaults).
func (a *App) RemoteConfig() RemoteInfo {
	out := RemoteInfo{Disabled: a.remoteDisabled()}
	d := a.remote().Current()
	if d == nil {
		return out
	}
	out.Notice = d.Notice
	out.UpdateRequired, out.UpdateMessage = a.updateRequired()
	if d.Recommended != "" && remotecfg.Newer(d.Recommended, a.Version()) {
		out.Recommended = d.Recommended
		if out.UpdateMessage == "" {
			out.UpdateMessage = d.UpdateMsg
		}
	}
	return out
}
