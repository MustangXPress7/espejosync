//go:build !windows

package server

import (
	"os"
	"os/exec"
)

// clearReadOnlyAttr is a no-op on non-Windows platforms.
func clearReadOnlyAttr(path string) {}

// verifyHandleIdentityWindows is a no-op stub on non-Windows platforms; it is
// only ever called when runtime.GOOS == "windows".
func verifyHandleIdentityWindows(f *os.File, expectedPath string) bool { return true }

// hideCmdWindow is a no-op on non-Windows platforms.
func hideCmdWindow(cmd *exec.Cmd) {}
