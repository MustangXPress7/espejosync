//go:build !windows

package server

import (
	"os/exec"
)

// clearReadOnlyAttr is a no-op on non-Windows platforms.
func clearReadOnlyAttr(path string) {}

// hideCmdWindow is a no-op on non-Windows platforms.
func hideCmdWindow(cmd *exec.Cmd) {}
