//go:build darwin && !headless
// +build darwin,!headless

package server

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// autostartPlistPath resolves the per-user LaunchAgent location.
func autostartPlistPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.espejosync.plist")
}

// autostartSupported probes launchd in the user's session at runtime.
func autostartSupported() bool {
	if _, err := exec.LookPath("launchctl"); err != nil {
		return false
	}
	uid := os.Getuid()
	cmd := exec.Command("launchctl", "print", fmt.Sprintf("gui/%d", uid))
	return cmd.Run() == nil
}

// autostartEnabled reads the plist as the single source of truth.
func autostartEnabled() (bool, string) {
	data, err := os.ReadFile(autostartPlistPath())
	if err != nil {
		return false, ""
	}
	command := ""
	// Extract the first <string> after ProgramArguments.
	idx := strings.Index(string(data), "<key>ProgramArguments</key>")
	if idx >= 0 {
		rest := string(data)[idx:]
		// find first <string>...</string>
		s := strings.Index(rest, "<string>")
		if s >= 0 {
			rest = rest[s:]
			e := strings.Index(rest, "</string>")
			if e >= 0 {
				command = rest[len("<string>"):e]
			}
		}
	}
	if autostartCommandIsDeadMount(command) {
		return false, command
	}
	return true, command
}

// autostartSet writes the LaunchAgent plist and bootstraps it.
func autostartSet(enabled bool) error {
	if !enabled {
		return autostartDelete()
	}
	exe, err := autostartExecutable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	path := autostartPlistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create LaunchAgents directory: %w", err)
	}
	escExe := html.EscapeString(exe)
	content := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.espejosync</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + escExe + `</string>
		<string>--minimized</string>
	</array>
	<key>KeepAlive</key>
	<true/>
</dict>
</plist>
`
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return fmt.Errorf("open plist file: %w", err)
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return fmt.Errorf("write plist file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close plist file: %w", err)
	}
	// Ensure mode 0600 even if file pre-existed.
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("chmod plist: %w", err)
	}
	uid := os.Getuid()
	domain := fmt.Sprintf("gui/%d", uid)
	_ = exec.Command("launchctl", "bootout", domain, path).Run()
	_ = exec.Command("launchctl", "bootstrap", domain, path).Run()
	return nil
}

// autostartDelete removes the plist and bootouts it. A missing file is a
// successful no-op so the toggle stays idempotent.
func autostartDelete() error {
	path := autostartPlistPath()
	uid := os.Getuid()
	domain := fmt.Sprintf("gui/%d", uid)
	_ = exec.Command("launchctl", "bootout", domain, path).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove plist: %w", err)
	}
	return nil
}
