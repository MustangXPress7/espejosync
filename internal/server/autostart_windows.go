//go:build windows
// +build windows

package server

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath is the per-user Run key. HKCU needs no administrator, elevation
// or scheduled task: the command runs when this user signs in.
const runKeyPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`

const autostartValueName = "EspejoSync"

// autostartSupported reports that the HKCU Run autostart is a Windows feature.
func autostartSupported() bool { return true }

// autostartEnabled reads the HKCU Run value. The registry is the single source
// of truth for both the HTTP facade and the in-process tray accessor.
func autostartEnabled() (bool, string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, "" // a missing key or value means autostart is off
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostartValueName)
	if err != nil || v == "" {
		return false, ""
	}
	return true, v
}

// autostartQuotedCommand wraps the executable path in double quotes so a space
// in the install path cannot make Windows execute a planted neighbouring binary
// (T-24-04). The quoting lives here, in the Win32 adapter, and nowhere else.
func autostartQuotedCommand(exe string) string {
	return `"` + exe + `" --minimized`
}

// autostartSet writes the autostart command into HKCU Run. The executable path
// always comes from os.Executable and is double-quoted by autostartQuotedCommand
// so an install path with spaces cannot make Windows launch a planted binary
// (T-24-04). No admin token is requested or stored.
func autostartSet(enabled bool) error {
	if !enabled {
		return autostartDelete()
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKCU Run key: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(autostartValueName, autostartQuotedCommand(exe)); err != nil {
		return fmt.Errorf("set HKCU Run value: %w", err)
	}
	return nil
}

// autostartDelete removes the autostart value; an already-absent value is a
// successful no-op so the toggle stays idempotent.
func autostartDelete() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKCU Run key: %w", err)
	}
	defer k.Close()
	if err := k.DeleteValue(autostartValueName); err != nil && err != registry.ErrNotExist {
		return fmt.Errorf("delete HKCU Run value: %w", err)
	}
	return nil
}
