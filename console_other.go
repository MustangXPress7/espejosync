//go:build !windows
// +build !windows

package main

// consoleAttach is a no-op on Linux/macOS: those builds always own a console
// (including the headless Docker image), so stdout is always available.
func consoleAttach(force bool) bool {
	return true
}
