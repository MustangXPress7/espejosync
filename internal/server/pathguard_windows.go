//go:build windows

package server

import (
	"os/exec"
	"syscall"
)

// hideCmdWindow sets HideWindow on the command's SysProcAttr on Windows so the
// spawned process does not flash a console window.
func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// clearReadOnlyAttr is a no-op on Windows (read-only attribute handling is
// performed elsewhere). Mirrors pathguard_other.go (!windows).
func clearReadOnlyAttr(path string) {}
