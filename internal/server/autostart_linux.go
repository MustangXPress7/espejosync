//go:build linux && !headless
// +build linux,!headless

package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// autostartUnitPath resolves the per-user systemd unit location from the user's
// configuration root. XDG_CONFIG_HOME wins; otherwise ~/.config is used.
func autostartUnitPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			base = filepath.Join(h, ".config")
		} else {
			base = "."
		}
	}
	return filepath.Join(base, "systemd", "user", "espejosync.service")
}

// autostartSupported probes the user systemd bus at runtime. A headless host
// without a user session (no bus) reports false so the toggle is disabled with
// a visible reason and the endpoint returns 501 (INV-13).
func autostartSupported() bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		return false
	}
	cmd := exec.Command("systemctl", "--user", "show-environment")
	return cmd.Run() == nil
}

// autostartEnabled reads the unit file as the single source of truth.
func autostartEnabled() (bool, string) {
	data, err := os.ReadFile(autostartUnitPath())
	if err != nil {
		return false, ""
	}
	command := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ExecStart=") {
			command = strings.TrimSpace(strings.TrimPrefix(line, "ExecStart="))
		}
	}
	if autostartCommandIsDeadMount(command) {
		return false, command
	}
	return true, command
}

// systemdExecStart escapes the executable path for the unit format and appends
// the --minimized flag. Quoting stays in the adapter; nothing is handed to a
// shell.
func systemdExecStart(exe string) string {
	esc := strings.ReplaceAll(exe, `\`, `\\`)
	esc = strings.ReplaceAll(esc, `"`, `\"`)
	if strings.ContainsAny(exe, " \t\"\\") {
		esc = `"` + esc + `"`
	}
	return esc + " --minimized"
}

// autostartSet writes the unit file and activates it through systemctl --user.
func autostartSet(enabled bool) error {
	if !enabled {
		return autostartDelete()
	}
	exe, err := autostartExecutable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	path := autostartUnitPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create unit directory: %w", err)
	}
	content := "[Unit]\n" +
		"Description=EspejoSync\n\n" +
		"[Service]\n" +
		"Type=exec\n" +
		"ExecStart=" + systemdExecStart(exe) + "\n" +
		"Restart=on-failure\n\n" +
		"[Install]\n" +
		"WantedBy=default.target\n"
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return fmt.Errorf("open unit file: %w", err)
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return fmt.Errorf("write unit file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close unit file: %w", err)
	}
	// Best-effort activation; the file remains the source of truth.
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	_ = exec.Command("systemctl", "--user", "enable", "--now", "espejosync.service").Run()
	return nil
}

// autostartDelete removes the unit file and deactivates it. A missing file is
// a successful no-op so the toggle stays idempotent.
func autostartDelete() error {
	path := autostartUnitPath()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove unit file: %w", err)
	}
	_ = exec.Command("systemctl", "--user", "disable", "--now", "espejosync.service").Run()
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}
