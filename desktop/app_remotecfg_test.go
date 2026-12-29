package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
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
