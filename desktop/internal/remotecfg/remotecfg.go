// Package remotecfg reads the signed remote config of the free app (contract_f6.md): config.json plus a
// detached Ed25519 signature over its exact bytes. Nothing is parsed before a compiled-in key verifies it;
// endpoint hosts come only from a compiled-in allowlist; a lower serial than the last one accepted, an
// expired document or any field outside its rule is refused, and the last good copy is kept.
package remotecfg

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Doc is a verified, valid config.
type Doc struct {
	Schema      int               `json:"schema"`
	Kid         string            `json:"kid"`
	Serial      int64             `json:"serial"`
	IssuedAt    int64             `json:"issued_at"`
	ExpiresAt   int64             `json:"expires_at"`
	MinApp      string            `json:"min_app_version"`
	Recommended string            `json:"recommended_app_version"`
	UpdateMsg   string            `json:"update_message"`
	Endpoints   Endpoints         `json:"endpoints"`
	Sources     map[string]Source `json:"sources"`
	Notice      *Notice           `json:"notice"`
}

type Endpoints struct {
	Gateway string `json:"gateway"`
	Site    string `json:"site"`
	Status  string `json:"status"`
}

type Source struct {
	Enabled *bool  `json:"enabled"`
	Note    string `json:"note"`
}

type Notice struct {
	ID    string `json:"id"`
	Level string `json:"level"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}

const (
	MaxDoc = 64 << 10
	maxSig = 256
	maxAge = 45 * 24 * time.Hour
)

var (
	ErrOff      = errors.New("remote config: no config key in this build")
	ErrSig      = errors.New("remote config: bad signature")
	ErrInvalid  = errors.New("remote config: invalid document")
	ErrRollback = errors.New("remote config: older serial than the last accepted")
	ErrExpired  = errors.New("remote config: expired")

	kidRe     = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	versionRe = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)
	sourceIDs = map[string]bool{"tidal": true, "qobuz": true, "amazon": true, "deezer": true, "apple": true,
		"netease": true, "youtube": true, "jiosaavn": true, "soulseek": true}
	// allowHosts / allowSuffix: the only hosts an endpoint may name. A new domain needs an app release, so a
	// stolen config key cannot send device tokens to a foreign host (section 3.3).
	allowHosts  = map[string]bool{"go.anandserver.cfd": true, "antra.hoshi.cfd": true, "status.anandserver.cfd": true}
	allowSuffix = []string{".anandserver.cfd", ".hoshi.cfd"}
)

func allowed(host string) bool {
	host = strings.ToLower(host)
	if allowHosts[host] {
		return true
	}
	for _, s := range allowSuffix {
		if strings.HasSuffix(host, s) && len(host) > len(s) {
			return true
		}
	}
	return false
}

// Verify checks sig over the exact bytes with every compiled key, and only then parses: the document's kid
// must be the key that verified it. ks maps kid to base64 public key.
func Verify(ks map[string]string, doc, sig []byte) (*Doc, error) {
	if len(doc) > MaxDoc || len(sig) > maxSig {
		return nil, ErrInvalid
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(s) != ed25519.SignatureSize {
		return nil, ErrSig
	}
	have, by := false, ""
	for kid, b64 := range ks {
		pub, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(pub) != ed25519.PublicKeySize {
			continue
		}
		have = true
		if ed25519.Verify(ed25519.PublicKey(pub), doc, s) {
			by = kid
			break
		}
	}
	if !have {
		return nil, ErrOff
	}
	if by == "" {
		return nil, ErrSig
	}
	var d Doc
	if err := json.NewDecoder(bytes.NewReader(doc)).Decode(&d); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if d.Kid != by {
		return nil, fmt.Errorf("%w: kid %q, signed by %q", ErrSig, d.Kid, by)
	}
	if err := d.check(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return &d, nil
}

func httpsURL(raw string, pathOK bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("not a plain https URL: %q", raw)
	}
	if !pathOK && u.Path != "" && u.Path != "/" {
		return fmt.Errorf("a path is not allowed: %q", raw)
	}
	if !allowed(u.Hostname()) {
		return fmt.Errorf("host not allowed: %q", u.Hostname())
	}
	return nil
}

func (d *Doc) check() error {
	switch {
	case d.Schema != 1:
		return fmt.Errorf("schema %d", d.Schema)
	case !kidRe.MatchString(d.Kid):
		return errors.New("kid")
	case d.Serial < 1:
		return errors.New("serial")
	case d.IssuedAt <= 0 || d.ExpiresAt <= d.IssuedAt || time.Duration(d.ExpiresAt-d.IssuedAt)*time.Second > maxAge:
		return errors.New("issued_at/expires_at")
	case d.MinApp != "" && !versionRe.MatchString(d.MinApp):
		return errors.New("min_app_version")
	case d.Recommended != "" && (!versionRe.MatchString(d.Recommended) || (d.MinApp != "" && Newer(d.MinApp, d.Recommended))):
		return errors.New("recommended_app_version")
	case len([]rune(d.UpdateMsg)) > 300:
		return errors.New("update_message")
	}
	for _, e := range []struct {
		v      string
		pathOK bool
	}{{d.Endpoints.Gateway, false}, {d.Endpoints.Site, false}, {d.Endpoints.Status, true}} {
		if e.v != "" {
			if err := httpsURL(e.v, e.pathOK); err != nil {
				return err
			}
		}
	}
	for id, s := range d.Sources {
		if !sourceIDs[id] {
			delete(d.Sources, id) // unknown ids are ignored (forward compatible)
			continue
		}
		if s.Enabled == nil || len([]rune(s.Note)) > 200 {
			return fmt.Errorf("sources.%s", id)
		}
	}
	if n := d.Notice; n != nil {
		if n.ID == "" || len(n.ID) > 64 || (n.Level != "info" && n.Level != "warn") || n.Text == "" || len([]rune(n.Text)) > 300 {
			return errors.New("notice")
		}
		if n.URL != "" {
			if u, err := url.Parse(n.URL); err != nil || u.Scheme != "https" || u.Host == "" {
				return errors.New("notice.url")
			}
		}
	}
	return nil
}

// Newer reports a > b for MAJOR.MINOR.PATCH (a malformed a is never newer; a malformed b is always older).
func Newer(a, b string) bool {
	var x, y [3]int
	if _, err := fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2]); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2]); err != nil {
		return true
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Store keeps the last good document (and its signature, re-verified on load) in dir.
type Store struct {
	dir  string
	keys map[string]string
	now  func() time.Time

	mu   sync.Mutex
	cur  *Doc
	last int64 // highest serial accepted (kept when the doc expires)
}

// GatewayPath is where the gateway serves the pair, as a signed free-lane request (the edge refuses unsigned
// ones). Fallback is the unsigned copy on GitHub; trust comes from the signature, not the host.
const (
	GatewayPath = "/go/v1/free/"
	Fallback    = "https://raw.githubusercontent.com/antraverse/Antra/main/remote/"
)

// Open loads and re-verifies the saved copy. A missing or bad copy is no error: built-in defaults.
func Open(dir string) *Store { return open(dir, keys, time.Now) }

// OpenWith is Open with other keys and clock (tests elsewhere use throwaway keys).
func OpenWith(dir string, ks map[string]string, now func() time.Time) *Store {
	return open(dir, ks, now)
}

func open(dir string, ks map[string]string, now func() time.Time) *Store {
	s := &Store{dir: dir, keys: ks, now: now}
	doc, err1 := os.ReadFile(filepath.Join(dir, "config.json"))
	sig, err2 := os.ReadFile(filepath.Join(dir, "config.json.sig"))
	if err1 == nil && err2 == nil {
		if d, err := Verify(ks, doc, sig); err == nil {
			s.cur, s.last = d, d.Serial
		}
	}
	return s
}

// Accept applies a downloaded pair: verified, valid, not older than the last accepted, not expired. The last
// good copy is kept on any refusal.
func (s *Store) Accept(doc, sig []byte) error {
	d, err := Verify(s.keys, doc, sig)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.Serial < s.last {
		return ErrRollback
	}
	if s.now().Unix() >= d.ExpiresAt {
		return ErrExpired
	}
	if d.Serial == s.last && s.cur != nil {
		return nil // the same document
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := write(filepath.Join(s.dir, "config.json.sig"), sig); err != nil {
		return err
	}
	if err := write(filepath.Join(s.dir, "config.json"), doc); err != nil {
		return err
	}
	s.cur, s.last = d, d.Serial
	return nil
}

func write(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Current is the config in force: the last good document until its own expiry, then nil (built-in defaults).
func (s *Store) Current() *Doc {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil || s.now().Unix() >= s.cur.ExpiresAt {
		return nil
	}
	return s.cur
}

// Getter answers for one file of the pair ("config.json" or "config.json.sig") from one place. The caller of
// Fetch closes nothing: Fetch closes every body.
type Getter func(ctx context.Context, name string) (*http.Response, error)

// Plain gets base+name with an unsigned GET (the GitHub fallback).
func Plain(c *http.Client, base string) Getter {
	return func(ctx context.Context, name string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		if err != nil {
			return nil, err
		}
		return c.Do(req)
	}
}

// ErrNone means no place has a document (404 everywhere, or a place the app cannot ask): the last good copy
// or the built-in defaults stay, and there is nothing worth logging.
var ErrNone = errors.New("remote config: none published")

// Fetch tries each place in turn and accepts the first good pair. It returns ErrNone when every place said
// it has none (a getter may return ErrNone itself, for example when signed out).
func (s *Store) Fetch(ctx context.Context, from []Getter) error {
	var errs []error // only real failures, so the joined error is never ErrNone
	for _, g := range from {
		doc, err := get(ctx, g, "config.json", MaxDoc)
		if err == nil {
			var sig []byte
			if sig, err = get(ctx, g, "config.json.sig", maxSig); err == nil {
				if err = s.Accept(doc, sig); err == nil {
					return nil
				}
			}
		}
		if !errors.Is(err, ErrNone) {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		return ErrNone
	}
	return errors.Join(errs...)
}

func get(ctx context.Context, g Getter, name string, max int64) ([]byte, error) {
	resp, err := g(ctx, name)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNone
	default:
		return nil, fmt.Errorf("remote config: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, ErrInvalid
	}
	return b, nil
}

// Disabled lists the sources the config switches off, with their notes. A config can only switch off: it
// never turns on a source the user switched off.
func (d *Doc) Disabled() map[string]string {
	out := map[string]string{}
	if d == nil {
		return out
	}
	for id, s := range d.Sources {
		if s.Enabled != nil && !*s.Enabled {
			out[id] = s.Note
		}
	}
	return out
}
