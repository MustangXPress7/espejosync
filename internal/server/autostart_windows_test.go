//go:build windows
// +build windows

package server

import "testing"

// TestAutostartQuotedCommand locks the elevation/tampering mitigation: a path
// with spaces stays a single quoted command with the --minimized suffix.
func TestAutostartQuotedCommand(t *testing.T) {
	got := autostartQuotedCommand(`C:\Program Files\EspejoSync\espejosync.exe`)
	want := `"C:\Program Files\EspejoSync\espejosync.exe" --minimized`
	if got != want {
		t.Fatalf("quoted command = %q, want %q", got, want)
	}
}
