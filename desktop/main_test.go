package main

import "testing"

func TestFramelessPerOS(t *testing.T) {
	for goos, want := range map[string]bool{"windows": true, "linux": false, "darwin": false} {
		if got := frameless(goos); got != want {
			t.Errorf("frameless(%q) = %v, want %v", goos, got, want)
		}
	}
}
