package applog

import (
	"errors"
	"log"
	"strings"
	"testing"
)

// badStderr is what a Windows GUI exe started from Explorer has: every write fails ("The handle is invalid").
type badStderr struct{ n int }

func (b *badStderr) Write(p []byte) (int, error) {
	b.n++
	return 0, errors.New("write /dev/stderr: The handle is invalid.")
}

func TestLogReachesRingWhenStderrIsInvalid(t *testing.T) {
	r, bad := NewRing(), &badStderr{}
	l := log.New(tee(r, bad), "", 0)
	l.Printf("saved from deezer")
	l.Printf("second line")
	if got := r.Text(); !strings.Contains(got, "saved from deezer") || !strings.Contains(got, "second line") {
		t.Fatalf("ring = %q, want both lines", got)
	}
	if bad.n != 2 {
		t.Fatalf("stderr got %d writes, want 2 (it is still tried)", bad.n)
	}
}

func TestLogStillRedactsThroughTee(t *testing.T) {
	r := NewRing()
	l := log.New(tee(r, &badStderr{}), "", 0)
	l.Printf("X-Go-Token: abcdefghijklmnop")
	if strings.Contains(r.Text(), "abcdefghijklmnop") {
		t.Fatalf("token not redacted: %q", r.Text())
	}
}
