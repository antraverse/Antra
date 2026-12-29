package slskd

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/applog"
)

// Version is the slskd release Antra runs. Pinned with its SHA-256 per platform: a new release is
// a deliberate update here, never whatever "latest" is that day (v2 took latest, unchecked).
const Version = "0.26.2"

var releases = map[string]struct{ suffix, sha string }{
	"windows/amd64": {"win-x64", "ffe186ecbedce15bf19b6a690c6213c669f34acc793ef53aa92390a5cd9c48f0"},
	"windows/arm64": {"win-arm64", "9ec6903048fa6484cbda1a428302b326be163a0d901eed17988507e53a39e9cc"},
	"linux/amd64":   {"linux-x64", "53102e91e0123f62d17627d5e02a24d9dcd08a165e75182c0f1d76d087510f37"},
	"linux/arm64":   {"linux-arm64", "b8acb302df08f7751f2068c779380dec136882adb5af82a081cd0ead8f028a51"},
	"darwin/amd64":  {"osx-x64", "1df5c0cbe3b44dd6fae78f2461b5dd3353930a3c5b4128a8309d63b6bd435d95"},
	"darwin/arm64":  {"osx-arm64", "18d3ebf7760cd93296b61f640c87b383b41a142cd445a04a633d3b596313ef85"},
}

// releaseURL and platform are vars so tests can serve a fake release.
var (
	releaseURL = "https://github.com/slskd/slskd/releases/download/"
	platform   = runtime.GOOS + "/" + runtime.GOARCH
)

// Status is what Settings shows. State: off, installing, starting, connecting, ready, error.
type Status struct {
	State   string `json:"state"`
	Detail  string `json:"detail"`
	User    string `json:"user"`
	WebURL  string `json:"web_url"`
	WebUser string `json:"web_user"`
	WebPass string `json:"web_pass"`
}

// Manager installs, starts and stops Antra's own slskd under dir. Safe for concurrent use.
type Manager struct {
	dir string
	hc  *http.Client

	mu     sync.Mutex // one Ensure/Stop at a time
	cmd    *exec.Cmd
	exited chan struct{} // closed when cmd ends
	client *Client

	stMu sync.Mutex
	st   Status
}

// New keeps everything under dir: bin/<version>, app (slskd's data), downloads, incomplete.
func New(dir string) *Manager {
	return &Manager{dir: dir, hc: &http.Client{Timeout: 10 * time.Minute}, st: Status{State: "off"}}
}

// Downloads is where slskd saves finished files.
func (m *Manager) Downloads() string { return filepath.Join(m.dir, "downloads") }

// Status is the last known state.
func (m *Manager) Status() Status {
	m.stMu.Lock()
	defer m.stMu.Unlock()
	return m.st
}

func (m *Manager) set(state, detail string) {
	m.stMu.Lock()
	m.st.State, m.st.Detail = state, detail
	m.stMu.Unlock()
}

// state survives restarts, so a daemon left by a crash is found again by its key, never by its name
// (v2 killed every process called slskd, the user's own included).
type state struct {
	Port    int    `json:"port"`
	Key     string `json:"key"`
	WebPass string `json:"web_pass"`
	PID     int    `json:"pid"`
	Sum     string `json:"sum"` // of the account the running daemon was started with
}

func (m *Manager) statePath() string { return filepath.Join(m.dir, "state.json") }

func (m *Manager) load() state {
	var s state
	if b, err := os.ReadFile(m.statePath()); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func (m *Manager) save(s state) error {
	b, _ := json.Marshal(s)
	return writePrivate(m.statePath(), b)
}

func secret(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func base(port int) string { return "http://127.0.0.1:" + strconv.Itoa(port) }

func alive(ctx context.Context, c *Client) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := c.Server(ctx)
	return err == nil
}

// Ensure returns a client for a running, logged-in slskd for this account, installing and starting it
// as needed. A daemon started for another account is restarted.
func (m *Manager) Ensure(ctx context.Context, user, pass string) (*Client, error) {
	if user == "" || pass == "" {
		return nil, errors.New("soulseek: no account")
	}
	applog.RegisterSecret(pass)
	m.mu.Lock()
	defer m.mu.Unlock()
	h := sha256.Sum256([]byte(user + "\x00" + pass))
	sum := hex.EncodeToString(h[:8])
	st := m.load()
	m.stMu.Lock()
	m.st.User = user
	m.stMu.Unlock()
	if m.client == nil && st.Key != "" && st.Port > 0 { // left running by an earlier session: ours, since it takes our key
		if c := NewClient(base(st.Port), st.Key); alive(ctx, c) {
			if st.Sum == sum {
				m.client = c
			} else {
				killPID(st.PID)
			}
		}
	}
	if m.client != nil && st.Sum == sum && alive(ctx, m.client) {
		m.web(st)
		return m.client, m.waitLogin(ctx, m.client)
	}
	m.stopLocked()

	exe, err := m.install(ctx)
	if err != nil {
		m.set("error", "could not install slskd: "+err.Error())
		return nil, err
	}
	if st.Key == "" {
		st.Key = secret(32)
	}
	if st.WebPass == "" {
		st.WebPass = secret(12)
	}
	applog.RegisterSecret(st.Key)
	applog.RegisterSecret(st.WebPass)
	if st.Port, err = freePort(); err != nil {
		return nil, err
	}
	st.Sum = sum
	if err := m.writeConfig(st, user, pass); err != nil {
		return nil, err
	}
	m.set("starting", "")
	if err := m.start(exe); err != nil {
		m.set("error", "could not start slskd: "+err.Error())
		return nil, err
	}
	st.PID = m.cmd.Process.Pid
	if err := m.save(st); err != nil {
		return nil, err
	}
	c := NewClient(base(st.Port), st.Key)
	for end := time.Now().Add(90 * time.Second); !alive(ctx, c); { // the first start sets up slskd's databases
		if ctx.Err() != nil || time.Now().After(end) || m.gone() {
			m.stopLocked()
			m.set("error", "slskd did not start; see "+filepath.Join(m.dir, "slskd.log"))
			return nil, errors.New("soulseek: slskd did not start")
		}
		time.Sleep(500 * time.Millisecond)
	}
	m.client = c
	m.web(st)
	return c, m.waitLogin(ctx, c)
}

func (m *Manager) web(st state) {
	m.stMu.Lock()
	m.st.WebURL, m.st.WebUser, m.st.WebPass = base(st.Port), "antra", st.WebPass
	m.stMu.Unlock()
}

// waitLogin gives the Soulseek server up to 30 s. A wrong password or a name taken by someone else
// never logs in; slskd keeps retrying, and so will the next track.
func (m *Manager) waitLogin(ctx context.Context, c *Client) error {
	m.set("connecting", "")
	var last string
	for end := time.Now().Add(30 * time.Second); ; {
		s, err := c.Server(ctx)
		if err == nil && s.IsLoggedIn {
			m.set("ready", "")
			return nil
		}
		if err == nil {
			last = s.State
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(end) {
			why := "Soulseek did not accept the login (" + strings.ToLower(last) + "): check the user name and password"
			m.set("error", why)
			return errors.New("soulseek: not logged in")
		}
		time.Sleep(time.Second)
	}
}

// Stop ends Antra's slskd. Nothing else is touched.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	m.set("off", "")
}

func (m *Manager) stopLocked() {
	if m.cmd != nil && !m.gone() {
		m.cmd.Process.Kill()
	} else if st := m.load(); st.PID > 0 && m.client != nil { // adopted from an earlier session
		killPID(st.PID)
	}
	m.cmd, m.client = nil, nil
}

func killPID(pid int) {
	if pid <= 0 {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		p.Kill()
		time.Sleep(time.Second)
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func exeName() string {
	if strings.HasPrefix(platform, "windows/") {
		return "slskd.exe"
	}
	return "slskd"
}

// install fetches the pinned release once, checks its SHA-256, and unpacks it to bin/<version>.
func (m *Manager) install(ctx context.Context) (string, error) {
	dir := filepath.Join(m.dir, "bin", Version)
	exe := filepath.Join(dir, exeName())
	if fi, err := os.Stat(exe); err == nil && fi.Mode().IsRegular() {
		return exe, nil
	}
	rel, ok := releases[platform]
	if !ok {
		return "", fmt.Errorf("no slskd build for %s", platform)
	}
	m.set("installing", "downloading slskd "+Version)
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return "", err
	}
	name := "slskd-" + Version + "-" + rel.suffix + ".zip"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL+Version+"/"+name, nil)
	if err != nil {
		return "", err
	}
	resp, err := m.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp(m.dir, "slskd-*.zip")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, 200<<20)); err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != rel.sha {
		return "", fmt.Errorf("the slskd download failed its checksum (%s)", got[:12])
	}
	stage, err := os.MkdirTemp(m.dir, "bin-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := unzip(tmp.Name(), stage); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(stage, exeName())); err != nil {
		return "", errors.New("the slskd archive has no " + exeName())
	}
	os.Chmod(filepath.Join(stage, exeName()), 0o755) // zip does not keep the exec bit
	os.MkdirAll(filepath.Join(stage, "wwwroot"), 0o755)
	os.RemoveAll(dir)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return "", err
	}
	if err := os.Rename(stage, dir); err != nil {
		return "", err
	}
	return exe, nil
}

// unzip refuses entries that would land outside dest.
func unzip(src, dest string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	root := filepath.Clean(dest) + string(os.PathSeparator)
	for _, f := range z.File {
		p := filepath.Join(dest, f.Name)
		if !strings.HasPrefix(p, root) {
			return fmt.Errorf("unsafe path in the slskd archive: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := copyEntry(f, p); err != nil {
			return err
		}
	}
	return nil
}

func copyEntry(f *zip.File, p string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, io.LimitReader(r, 500<<20)); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// writePrivate writes an owner-only file (it holds the Soulseek password and the API key) in place atomically.
func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	os.Chmod(tmp, 0o600) // WriteFile keeps the mode of a leftover tmp
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// q quotes a string for YAML (a JSON string is a valid YAML scalar): no value can break the file.
func q(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (m *Manager) writeConfig(st state, user, pass string) error {
	app := filepath.Join(m.dir, "app")
	for _, d := range []string{app, m.Downloads(), filepath.Join(m.dir, "incomplete")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	// native, absolute, clean: slskd refuses a path that Path.GetFullPath would change ("C:/x" on Windows)
	native := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			return a
		}
		return filepath.Clean(p)
	}
	yml := strings.Join([]string{
		"instance_name: " + q("antra"),
		"remote_configuration: false",
		"flags:",
		"  no_logo: true",
		"  no_version_check: true",
		"directories:",
		"  downloads: " + q(native(m.Downloads())),
		"  incomplete: " + q(native(filepath.Join(m.dir, "incomplete"))),
		"soulseek:",
		"  username: " + q(user),
		"  password: " + q(pass),
		"  description: " + q("Antra"),
		"web:",
		"  port: " + strconv.Itoa(st.Port),
		"  ip_address: " + q("127.0.0.1"),
		"  https:",
		"    disabled: true",
		"  authentication:",
		"    disabled: false",
		"    username: " + q("antra"),
		"    password: " + q(st.WebPass),
		"    api_keys:",
		"      antra:",
		"        key: " + q(st.Key),
		"        role: administrator",
		"        cidr: " + q("127.0.0.1/32,::1/128"),
	}, "\n") + "\n"
	return writePrivate(filepath.Join(app, "slskd.yml"), []byte(yml))
}

func (m *Manager) start(exe string) error {
	app := filepath.Join(m.dir, "app")
	cmd := exec.Command(exe, "--app-dir", app, "--config", filepath.Join(app, "slskd.yml"))
	cmd.Dir = filepath.Dir(exe)
	for _, kv := range os.Environ() { // an SLSKD_* variable would override our file
		if !strings.HasPrefix(strings.ToUpper(kv), "SLSKD_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if lf, err := os.OpenFile(filepath.Join(m.dir, "slskd.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		cmd.Stdout, cmd.Stderr = lf, lf
		defer lf.Close() // the child keeps its own handle
	}
	hide(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	m.cmd, m.exited = cmd, exited
	return nil
}

// gone says our child has exited.
func (m *Manager) gone() bool {
	select {
	case <-m.exited:
		return true
	default:
		return false
	}
}
