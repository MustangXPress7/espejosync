//go:build !windows && ((!linux && !darwin) || headless)
// +build !windows
// +build !linux,!darwin headless

package server

import "errors"

// autostartSupported reports that the HKCU Run autostart is a Windows feature.
func autostartSupported() bool { return false }

// autostartEnabled is a no-op on platforms without an HKCU Run key.
func autostartEnabled() (bool, string) { return false, "" }

// autostartSet fails loudly instead of pretending a setting was saved.
func autostartSet(enabled bool) error {
	return errors.New("autostart is not supported on this platform")
}

// autostartDelete fails loudly instead of pretending a setting was removed.
func autostartDelete() error {
	return errors.New("autostart is not supported on this platform")
}
