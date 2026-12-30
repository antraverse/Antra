package remotecfg

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// throwaway keys, made per test run: no real key is ever in this repository
func keyPair(t *testing.T) (ed25519.PrivateKey, string) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return priv, base64.StdEncoding.EncodeToString(pub)
}

var now = time.Unix(1798600000, 0)

func docJSON(kid string, serial int64, issued, expires int64, extra string) []byte {
	return []byte(fmt.Sprintf(`{"schema":1,"kid":%q,"serial":%d,"issued_at":%d,"expires_at":%d,"min_app_version":"3.0.1",`+
		`"endpoints":{"gateway":"https://go.anandserver.cfd","site":"https://antra.hoshi.cfd","status":"https://status.anandserver.cfd/status.json"},`+
		`"sources":{"amazon":{"enabled":false,"note":"Amazon is down on our side."},"tidal":{"enabled":true},"future_src":{"enabled":false}}%s}`,
		kid, serial, issued, expires, extra))
}

func sign(priv ed25519.PrivateKey, b []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, b)) + "\n")
}

func rig(t *testing.T) (*Store, ed25519.PrivateKey, ed25519.PrivateKey, map[string]string) {
	p1, k1 := keyPair(t)
	p2, k2 := keyPair(t)
	ks := map[string]string{"cfg1": k1, "cfg2": k2}
	return open(t.TempDir(), ks, func() time.Time { return now }), p1, p2, ks
}

func good(serial int64) []byte {
	return docJSON("cfg1", serial, now.Unix()-60, now.Unix()+7*86400, "")
}

func TestAcceptsAGoodDocument(t *testing.T) {
	s, p1, _, _ := rig(t)
	d := good(3)
	if err := s.Accept(d, sign(p1, d)); err != nil {
		t.Fatal(err)
	}
	c := s.Current()
	if c == nil || c.Serial != 3 || c.Endpoints.Gateway != "https://go.anandserver.cfd" {
		t.Fatalf("%+v", c)
	}
	if dis := c.Disabled(); len(dis) != 1 || dis["amazon"] != "Amazon is down on our side." {
		t.Fatalf("disabled %v (an unknown source id must be ignored)", dis)
	}
}

func TestBadSignatureRejected(t *testing.T) {
	s, p1, _, _ := rig(t)
	d := good(3)
	sig := sign(p1, d)
	bad := append([]byte(nil), d...)
	bad[len(bad)-2] = ' ' // one byte changed after signing
	if err := s.Accept(bad, sig); !errors.Is(err, ErrSig) {
		t.Fatalf("tampered bytes: %v", err)
	}
	other, _ := keyPair(t)
	if err := s.Accept(d, sign(other, d)); !errors.Is(err, ErrSig) {
		t.Fatalf("a key not compiled in: %v", err)
	}
	if err := s.Accept(d, []byte("not base64!")); !errors.Is(err, ErrSig) {
		t.Fatalf("garbage signature: %v", err)
	}
	if s.Current() != nil {
		t.Fatal("a refused document is in force")
	}
}

// kid must be the key that verified: a document claiming cfg1 but signed with cfg2 is refused.
func TestKidMustMatchTheSigningKey(t *testing.T) {
	s, _, p2, _ := rig(t)
	d := good(3)
	if err := s.Accept(d, sign(p2, d)); !errors.Is(err, ErrSig) {
		t.Fatalf("%v", err)
	}
	d2 := docJSON("cfg2", 3, now.Unix()-60, now.Unix()+86400, "")
	if err := s.Accept(d2, sign(p2, d2)); err != nil {
		t.Fatalf("the spare key: %v", err)
	}
}

func TestRollbackSerialRejected(t *testing.T) {
	s, p1, _, _ := rig(t)
	d5, d4 := good(5), good(4)
	if err := s.Accept(d5, sign(p1, d5)); err != nil {
		t.Fatal(err)
	}
	if err := s.Accept(d4, sign(p1, d4)); !errors.Is(err, ErrRollback) {
		t.Fatalf("serial 4 after 5: %v", err)
	}
	if s.Current().Serial != 5 {
		t.Fatal("the rollback replaced the good copy")
	}
	// the floor survives a restart: a replay of 4 is refused by a reopened store too
	r := open(s.dir, s.keys, s.now)
	if err := r.Accept(d4, sign(p1, d4)); !errors.Is(err, ErrRollback) {
		t.Fatalf("after reopen: %v", err)
	}
}

func TestHostNotAllowlistedRejected(t *testing.T) {
	s, p1, _, _ := rig(t)
	for _, gw := range []string{"https://evil.example.com", "https://anandserver.cfd.evil.com", "http://go.anandserver.cfd",
		"https://go.anandserver.cfd:8443", "https://user@go.anandserver.cfd", "https://go.anandserver.cfd/path"} {
		d := []byte(strings.Replace(string(good(3)), `"gateway":"https://go.anandserver.cfd"`, fmt.Sprintf(`"gateway":%q`, gw), 1))
		if err := s.Accept(d, sign(p1, d)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", gw, err)
		}
	}
	if s.Current() != nil {
		t.Fatal("a document naming a foreign host is in force")
	}
	d := []byte(strings.Replace(string(good(3)), `"gateway":"https://go.anandserver.cfd"`, `"gateway":"https://go2.anandserver.cfd"`, 1))
	if err := s.Accept(d, sign(p1, d)); err != nil {
		t.Fatalf("an allowlisted suffix: %v", err)
	}
}

// An expired download is refused and the last good copy stays in force until its own expiry; then the
// built-in defaults (nil).
func TestExpiredFallsBackToLastGood(t *testing.T) {
	s, p1, _, _ := rig(t)
	d2 := docJSON("cfg1", 2, now.Unix()-3600, now.Unix()+3600, "")
	if err := s.Accept(d2, sign(p1, d2)); err != nil {
		t.Fatal(err)
	}
	d3 := docJSON("cfg1", 3, now.Unix()-7200, now.Unix()-60, "") // already expired
	if err := s.Accept(d3, sign(p1, d3)); !errors.Is(err, ErrExpired) {
		t.Fatalf("%v", err)
	}
	if c := s.Current(); c == nil || c.Serial != 2 {
		t.Fatalf("not the last good copy: %+v", c)
	}
	later := now.Add(2 * time.Hour)
	s.now = func() time.Time { return later }
	if s.Current() != nil {
		t.Fatal("an expired last good copy is still in force")
	}
}

func TestFieldRules(t *testing.T) {
	s, p1, _, _ := rig(t)
	for name, d := range map[string][]byte{
		"46 days":      docJSON("cfg1", 3, now.Unix(), now.Unix()+46*86400, ""),
		"schema 2":     []byte(strings.Replace(string(good(3)), `"schema":1`, `"schema":2`, 1)),
		"long note":    []byte(strings.Replace(string(good(3)), "Amazon is down on our side.", strings.Repeat("x", 201), 1)),
		"bad version":  []byte(strings.Replace(string(good(3)), `"3.0.1"`, `"3.0"`, 1)),
		"notice level": docJSON("cfg1", 3, now.Unix()-60, now.Unix()+86400, `,"notice":{"id":"a","level":"loud","text":"x"}`),
		"recommended<": docJSON("cfg1", 3, now.Unix()-60, now.Unix()+86400, `,"recommended_app_version":"3.0.0"`),
	} {
		if err := s.Accept(d, sign(p1, d)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// No key compiled in (TODO(F6-KEYS) not done): nothing is ever accepted.
func TestNoKeysAcceptsNothing(t *testing.T) {
	p1, _ := keyPair(t)
	s := open(t.TempDir(), map[string]string{"cfg1": "", "cfg2": ""}, func() time.Time { return now })
	d := good(3)
	if err := s.Accept(d, sign(p1, d)); !errors.Is(err, ErrOff) {
		t.Fatalf("%v", err)
	}
	if keys["cfg1"] != PublicKeyCfg1 || keys["cfg2"] != PublicKeyCfg2 {
		t.Fatal("the compiled keys are not the marked constants")
	}
}

// The shipped keys are two different, well-formed Ed25519 public keys (a typo would fail closed silently).
func TestCompiledKeysWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for kid, k := range keys {
		b, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(b) != ed25519.PublicKeySize {
			t.Fatalf("%s: not a base64 Ed25519 public key (%v, %d bytes)", kid, err, len(b))
		}
		if seen[k] {
			t.Fatalf("%s: same key as another kid", kid)
		}
		seen[k] = true
	}
}

// The saved copy is verified again on start: one changed byte on disk and the defaults are used.
func TestSavedCopyReverified(t *testing.T) {
	s, p1, _, ks := rig(t)
	d := good(3)
	if err := s.Accept(d, sign(p1, d)); err != nil {
		t.Fatal(err)
	}
	if r := open(s.dir, ks, s.now); r.Current() == nil || r.Current().Serial != 3 {
		t.Fatal("the good copy did not survive a restart")
	}
	p := filepath.Join(s.dir, "config.json")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), `"enabled":false`, `"enabled":true `, 1)), 0o600)
	if r := open(s.dir, ks, s.now); r.Current() != nil {
		t.Fatal("an edited saved copy was trusted")
	}
}

// The primary is down: the fallback (another host) serves the pair; trust comes from the signature.
func TestFetchFallsBack(t *testing.T) {
	s, p1, _, _ := rig(t)
	d := good(4)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer down.Close()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sig") {
			w.Write(sign(p1, d))
			return
		}
		w.Write(d)
	}))
	defer up.Close()
	if err := s.Fetch(context.Background(), []Getter{Plain(http.DefaultClient, down.URL+"/"), Plain(http.DefaultClient, up.URL+"/")}); err != nil {
		t.Fatal(err)
	}
	if s.Current() == nil || s.Current().Serial != 4 {
		t.Fatal("fallback not used")
	}
}

// status answers every request with code.
func status(t *testing.T, code int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
	t.Cleanup(srv.Close)
	return srv
}

// 404 everywhere is "nothing published": ErrNone (not logged), and the last good copy stays.
func TestFetchNonePublished(t *testing.T) {
	s, p1, _, _ := rig(t)
	d := good(2)
	if err := s.Accept(d, sign(p1, d)); err != nil {
		t.Fatal(err)
	}
	a, b := status(t, 404), status(t, 404)
	err := s.Fetch(context.Background(), []Getter{Plain(http.DefaultClient, a.URL+"/"), Plain(http.DefaultClient, b.URL+"/")})
	if !errors.Is(err, ErrNone) {
		t.Fatalf("want ErrNone, got %v", err)
	}
	if s.Current() == nil || s.Current().Serial != 2 {
		t.Fatal("the last good copy was dropped")
	}
	// a getter that cannot ask (signed out) counts as none too
	skip := func(context.Context, string) (*http.Response, error) { return nil, ErrNone }
	if err := s.Fetch(context.Background(), []Getter{skip, Plain(http.DefaultClient, a.URL+"/")}); !errors.Is(err, ErrNone) {
		t.Fatalf("want ErrNone, got %v", err)
	}
}

// A 401 is a real failure: the fallback is tried, and when it has nothing the error is not ErrNone.
func TestFetch401FallsBack(t *testing.T) {
	s, p1, _, _ := rig(t)
	d := good(5)
	deny := status(t, 401)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sig") {
			w.Write(sign(p1, d))
			return
		}
		w.Write(d)
	}))
	defer up.Close()
	if err := s.Fetch(context.Background(), []Getter{Plain(http.DefaultClient, deny.URL+"/"), Plain(http.DefaultClient, up.URL+"/")}); err != nil {
		t.Fatal(err)
	}
	if s.Current() == nil || s.Current().Serial != 5 {
		t.Fatal("fallback not used after a 401")
	}
	none := status(t, 404)
	err := s.Fetch(context.Background(), []Getter{Plain(http.DefaultClient, deny.URL+"/"), Plain(http.DefaultClient, none.URL+"/")})
	if err == nil || errors.Is(err, ErrNone) {
		t.Fatalf("a 401 was hidden: %v", err)
	}
}
