package main

import (
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"

	"github.com/anandprtp/Antra/desktop/internal/applog"
)

const (
	issueNewURL = "https://github.com/antraverse/Antra/issues/new"
	// GitHub answers 414 somewhere past 8 KB; stay well under it.
	issueURLMax  = 6000
	issueLogTail = 40
)

var reEmail = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)

// ReportIssue opens a new GitHub issue pre-filled with the version, OS and the last log lines, redacted.
func (a *App) ReportIssue() error {
	home, _ := os.UserHomeDir()
	return a.OpenExternal(issueURL(a.Version(), runtime.GOOS+"/"+runtime.GOARCH, home, applog.Default.Tail(0).Lines))
}

// issueURL builds the pre-filled issue link. Log lines go through applog.Redact again (secrets registered
// since they were written), then emails and the home folder are taken out. Oldest lines are dropped until
// the link fits issueURLMax.
func issueURL(version, osArch, home string, lines []string) string {
	if len(lines) > issueLogTail {
		lines = lines[len(lines)-issueLogTail:]
	}
	clean := make([]string, len(lines))
	for i, l := range lines {
		l = reEmail.ReplaceAllString(applog.Redact(l), "[REDACTED:email]")
		if home != "" {
			l = strings.ReplaceAll(l, home, "~")
			l = strings.ReplaceAll(l, strings.ReplaceAll(home, `\`, "/"), "~")
		}
		clean[i] = l
	}
	build := func(log []string) string {
		body := "**What happened**\n\n\n**Steps to reproduce**\n\n\n---\nAntra " + version + " on " + osArch + "\n\n<details><summary>Last log lines</summary>\n\n```\n" +
			strings.Join(log, "\n") + "\n```\n</details>\n"
		return issueNewURL + "?" + url.Values{"body": {body}}.Encode()
	}
	u := build(clean)
	for len(u) > issueURLMax && len(clean) > 0 {
		clean = clean[1:]
		u = build(clean)
	}
	if len(u) > issueURLMax { // a huge version or OS string: never hand GitHub a link it rejects
		u = issueNewURL
	}
	return u
}
