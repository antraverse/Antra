package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/direct"
	"github.com/anandprtp/Antra/desktop/internal/slskd"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Soulseek (back from v2, opt-in): Antra runs its own slskd and uses it as the last source in Auto
// mode, or where the user puts it in a custom order. The account lives in the secrets store; with
// none set, Antra makes one (Soulseek registers a new name on its first login).
type soulseekState struct {
	once sync.Once
	mgr  *slskd.Manager
	src  *direct.Soulseek
}

var soulseekStates sync.Map // *App -> *soulseekState

func (a *App) slsk() *soulseekState {
	v, _ := soulseekStates.LoadOrStore(a, &soulseekState{})
	st := v.(*soulseekState)
	st.once.Do(func() {
		dir, err := os.UserCacheDir() // the binary is ~55 MB: not in the roaming config dir
		if err != nil {
			dir = os.TempDir()
		}
		st.mgr = slskd.New(filepath.Join(dir, profile, "slskd"))
		st.src = direct.NewSoulseek(func(ctx context.Context) (*slskd.Client, string, error) {
			user, pass, err := a.soulseekAccount(true)
			if err != nil {
				return nil, "", err
			}
			c, err := st.mgr.Ensure(ctx, user, pass)
			return c, st.mgr.Downloads(), err
		})
	})
	return st
}

// soulseekAccount reads the account; create makes one when there is none.
func (a *App) soulseekAccount(create bool) (user, pass string, err error) {
	s, err := a.secretStore()
	if err != nil {
		return "", "", err
	}
	user, pass = s.Get("soulseek_username"), s.Get("soulseek_password")
	if (user != "" && pass != "") || !create {
		return user, pass, nil
	}
	b := make([]byte, 16)
	rand.Read(b)
	user, pass = "antra"+hex.EncodeToString(b[:5]), hex.EncodeToString(b[5:])
	if err := s.Set("soulseek_username", user); err != nil {
		return "", "", err
	}
	return user, pass, s.Set("soulseek_password", pass)
}

// SoulseekStatus is what Settings shows: off, installing, starting, connecting, ready or error.
func (a *App) SoulseekStatus() slskd.Status {
	st := a.slsk().mgr.Status()
	if st.User == "" {
		st.User, _, _ = a.soulseekAccount(false)
	}
	if !a.Settings().SoulseekEnabled {
		st.State, st.Detail = "off", ""
	}
	return st
}

// SetSoulseekAccount stores the user's own Soulseek account; both empty goes back to one Antra
// makes. slskd restarts with it on the next search.
func (a *App) SetSoulseekAccount(user, pass string) error {
	user, pass = strings.TrimSpace(user), strings.TrimSpace(pass)
	s, err := a.secretStore()
	if err != nil {
		return err
	}
	switch {
	case user == "" && pass == "":
		s.Clear("soulseek_username")
		s.Clear("soulseek_password")
	case user == "" || pass == "" || len(user) > 30:
		return errors.New("enter both a user name (up to 30 characters) and a password")
	default:
		if err := s.Set("soulseek_username", user); err != nil {
			return err
		}
		if err := s.Set("soulseek_password", pass); err != nil {
			return err
		}
	}
	a.slsk().mgr.Stop()
	return nil
}

// warmSoulseek starts slskd in the background when Soulseek is on, so the install, the login and the
// minutes the Soulseek server can take to answer lookups after a login pass before a track needs it.
// Only in the running app (a.ctx): tests and the CLI never start it this way.
func (a *App) warmSoulseek() {
	if a.ctx == nil || !a.Settings().SoulseekEnabled {
		return
	}
	go func() {
		user, pass, err := a.soulseekAccount(true)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
		defer cancel()
		a.slsk().mgr.Ensure(ctx, user, pass)
	}()
}

// stopSoulseek ends slskd (Soulseek switched off, or the app closing). A no-op when it never ran.
func (a *App) stopSoulseek() {
	if v, ok := soulseekStates.Load(a); ok {
		if st := v.(*soulseekState); st.mgr != nil {
			st.mgr.Stop()
		}
	}
}

// OpenSoulseekWeb opens Antra's own slskd page (loopback only; the URL never comes from the UI).
func (a *App) OpenSoulseekWeb() error {
	u := a.slsk().mgr.Status().WebURL
	if !strings.HasPrefix(u, "http://127.0.0.1:") {
		return errors.New("slskd is not running")
	}
	if a.openURL != nil {
		a.openURL(u)
		return nil
	}
	runtime.BrowserOpenURL(a.context(), u)
	return nil
}
