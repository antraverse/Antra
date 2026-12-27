package main

import (
	"path/filepath"
	"testing"
)

// A dev profile must not share the real profile's lock, or wails dev could not run beside the installed app.
func TestInstanceIDPerProfile(t *testing.T) {
	real, dev := instanceID("Antra"), instanceID(filepath.Join("Antra", "dev"))
	if real == dev {
		t.Fatalf("dev and real profile share lock %q", real)
	}
	if real != "io.github.antraverse.antra.antra" || dev != "io.github.antraverse.antra.antra.dev" {
		t.Fatalf("unexpected ids %q %q", real, dev)
	}
}
