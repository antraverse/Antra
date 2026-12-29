package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/anandprtp/Antra/desktop/internal/applog"
)

func issueBody(t *testing.T, u string) string {
	t.Helper()
	p, err := url.Parse(u)
	if err != nil || !strings.HasPrefix(u, issueNewURL) {
		t.Fatalf("bad url %q: %v", u, err)
	}
	return p.Query().Get("body")
}

func TestIssueURLRedacts(t *testing.T) {
	applog.RegisterSecret("held-secret-value-123")
	home := `C:\Users\someone`
	lines := []string{
		"auth: X-Go-Token: abcdefghijklmnop",
		"device at_abcdefgh12345678.sig456789xyz",
		"signed in as fan.person@example.com",
		`saved C:\Users\someone\Music\a.flac`,
		"saved C:/Users/someone/Music/b.flac",
		"leaked held-secret-value-123 later",
	}
	body := issueBody(t, issueURL("3.0.1", "windows/amd64", home, lines))
	for _, bad := range []string{"abcdefghijklmnop", "at_abcdefgh", "fan.person@example.com", "someone", "held-secret-value-123"} {
		if strings.Contains(body, bad) {
			t.Errorf("body still holds %q:\n%s", bad, body)
		}
	}
	for _, want := range []string{"Antra 3.0.1 on windows/amd64", `~\Music\a.flac`, "~/Music/b.flac", "[REDACTED:email]"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestIssueURLCapped(t *testing.T) {
	var lines []string
	for i := 0; i < 500; i++ {
		lines = append(lines, strings.Repeat("x", 300))
	}
	lines = append(lines, "the newest line")
	u := issueURL("3.0.1", "linux/amd64", "", lines)
	if len(u) > issueURLMax {
		t.Fatalf("url is %d long, cap %d", len(u), issueURLMax)
	}
	body := issueBody(t, u)
	if !strings.Contains(body, "the newest line") || !strings.Contains(body, "Antra 3.0.1") {
		t.Fatalf("trim dropped the wrong end:\n%s", body)
	}
	if n := strings.Count(body, strings.Repeat("x", 300)); n >= issueLogTail {
		t.Fatalf("kept %d long lines", n)
	}
	if u := issueURL(strings.Repeat("v", 9000), "x", "", nil); u != issueNewURL {
		t.Fatalf("oversized header should fall back to the bare link, got %d chars", len(u))
	}
}
