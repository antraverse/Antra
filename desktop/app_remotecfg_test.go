package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/remotecfg"
)

// remoteRig puts a store with a throwaway key and one accepted document on the app.
func remoteRig(t *testing.T, a *App, minApp string, disabled string) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	now := time.Now()
	s := remotecfg.OpenWith(t.TempDir(), map[string]string{"cfg1": base64.StdEncoding.EncodeToString(pub)}, func() time.Time { return now })
	doc := []byte(fmt.Sprintf(`{"schema":1,"kid":"cfg1","serial":1,"issued_at":%d,"expires_at":%d,"min_app_version":%q,`+
		`"update_message":"Please update.","sources":{%q:{"enabled":false,"note":"down on our side"}}}`,
		now.Unix()-60, now.Unix()+86400, minApp, disabled))
	if err := s.Accept(doc, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, doc)))); err != nil {
		t.Fatal(err)
	}
	remoteMu.Lock()
	remoteStores[a] = s
	remoteMu.Unlock()
	t.Cleanup(func() { remoteMu.Lock(); delete(remoteStores, a); remoteMu.Unlock() })
}

// F6: a source the config switches off is left out of Auto; the user's own skip list is kept.
func TestRemoteDisabledSourceHiddenInAuto(t *testing.T) {
	r := newRig(t)
	r.setLib(t)
	remoteRig(t, r.a, "1.0.0", "amazon")
	cfg, _ := r.a.jobConfig()
	steps, _ := cfg.Chain()
	for _, s := range steps {
		if s.Service == "amazon" {
			t.Fatalf("amazon still in the Auto chain: %+v", steps)
		}
	}
	if len(steps) == 0 || r.a.RemoteConfig().Disabled["amazon"] != "down on our side" {
		t.Fatalf("steps %v info %+v", steps, r.a.RemoteConfig())
	}
	if need, _ := r.a.updateRequired(); need {
		t.Fatal("1.0.0 asked for an update")
	}
}

// F6: an app older than min_app_version refuses new downloads with the config's message.
func TestRemoteMinVersionBlocksNewDownloads(t *testing.T) {
	r := newRig(t)
	r.setLib(t)
	remoteRig(t, r.a, "99.0.0", "tidal")
	if need, msg := r.a.updateRequired(); !need || msg != "Please update." {
		t.Fatalf("%v %q", need, msg)
	}
	err := r.a.DownloadSelection("any", []string{"x"})
	if err == nil || err.Error() != "Please update." {
		t.Fatalf("%v", err)
	}
	if !r.a.RemoteConfig().UpdateRequired {
		t.Fatal("the UI is not told")
	}
}

// remoteFetchRig gives the app an empty store with a throwaway key and returns a signed pair for it.
func remoteFetchRig(t *testing.T, a *App, serial int) (doc, sig []byte) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	now := time.Now()
	s := remotecfg.OpenWith(t.TempDir(), map[string]string{"cfg1": base64.StdEncoding.EncodeToString(pub)}, func() time.Time { return now })
	doc = []byte(fmt.Sprintf(`{"schema":1,"kid":"cfg1","serial":%d,"issued_at":%d,"expires_at":%d}`, serial, now.Unix()-60, now.Unix()+86400))
	remoteMu.Lock()
	remoteStores[a] = s
	remoteMu.Unlock()
	t.Cleanup(func() { remoteMu.Lock(); delete(remoteStores, a); remoteMu.Unlock() })
	return doc, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, doc)))
}

// pair serves a config pair unsigned (the GitHub fallback) and counts its requests.
func pair(t *testing.T, doc, sig []byte, hits *int) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		switch r.URL.Path {
		case "/config.json":
			w.Write(doc)
		case "/config.json.sig":
			w.Write(sig)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/"
}

func setFallback(t *testing.T, base string) {
	old := remoteFallback
	remoteFallback = base
	t.Cleanup(func() { remoteFallback = old })
}

// F6 live edge: the gateway refuses unsigned requests, so the app asks it signed, like /free/stream; the
// GitHub fallback is not asked when the gateway answers.
func TestRemoteConfigGatewaySigned(t *testing.T) {
	r := newRig(t)
	doc, sig := remoteFetchRig(t, r.a, 7)
	r.fk.RemoteCfg = map[string][]byte{"config.json": doc, "config.json.sig": sig}
	if resp, err := http.Get(r.fk.URL + "/go/v1/free/config.json"); err != nil || resp.StatusCode != 401 {
		t.Fatalf("the fake gateway must refuse unsigned requests: %v %v", resp, err)
	}
	var fb int
	setFallback(t, pair(t, nil, nil, &fb))
	if err := r.a.fetchRemote(context.Background(), http.DefaultClient); err != nil {
		t.Fatal(err)
	}
	if c := r.a.remote().Current(); c == nil || c.Serial != 7 || fb != 0 {
		t.Fatalf("doc %+v, fallback hits %d", c, fb)
	}
}

// Nothing published on the gateway (404) or the fallback: ErrNone, which the loop does not log.
func TestRemoteConfigNonePublished(t *testing.T) {
	r := newRig(t)
	remoteFetchRig(t, r.a, 1)
	none := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(none.Close)
	setFallback(t, none.URL+"/")
	if err := r.a.fetchRemote(context.Background(), http.DefaultClient); !errors.Is(err, remotecfg.ErrNone) {
		t.Fatalf("want ErrNone, got %v", err)
	}
	if r.fk.Hits["/go/v1/free/config.json"] != 1 {
		t.Fatalf("gateway not asked: %v", r.fk.Hits)
	}
}

// Signed out: the gateway is not asked at all; the GitHub fallback is fetched unsigned.
func TestRemoteConfigSignedOutUsesFallback(t *testing.T) {
	r := newRig(t)
	r.a.acc.store.Clear()
	doc, sig := remoteFetchRig(t, r.a, 3)
	var fb int
	setFallback(t, pair(t, doc, sig, &fb))
	if err := r.a.fetchRemote(context.Background(), http.DefaultClient); err != nil {
		t.Fatal(err)
	}
	if c := r.a.remote().Current(); c == nil || c.Serial != 3 || fb != 2 {
		t.Fatalf("doc %+v, fallback hits %d", c, fb)
	}
	if n := r.fk.Hits["/go/v1/free/config.json"]; n != 0 {
		t.Fatalf("signed-out app asked the gateway %d times", n)
	}
}
