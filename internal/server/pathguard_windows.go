//go:build windows
// +build windows

package server

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"unsafe"
)

// verifyHandleIdentityWindowsImpl uses GetFinalPathNameByHandleW to get the
// final path of the opened handle and compares it with the expected path.
func verifyHandleIdentityWindowsImpl(f *os.File, expectedPath string) bool {
	handle := windows.Handle(f.Fd())
	if handle == 0 {
		return false
	}

	// GetFinalPathNameByHandleW requires a buffer. Start with a reasonable size.
	const initialBufSize = 512
	buf := make([]uint16, initialBufSize)

	for {
		n, err := windows.GetFinalPathNameByHandle(handle, &buf[0], uint32(len(buf)), 0) // FILE_NAME_NORMALIZED = 0
		if err != nil {
			return false
		}
		if n == 0 {
			return false
		}
		if int(n) < len(buf) {
			// Success
			finalPath := windows.UTF16ToString(buf[:n])
			// GetFinalPathNameByHandleW returns paths like "\??\C:\path" or "\\?\C:\path"
			// Normalize to a clean absolute path
			finalPath = normalizeWindowsPath(finalPath)
			expectedPath = normalizeWindowsPath(expectedPath)
			return strings.EqualFold(finalPath, expectedPath)
		}
		// Buffer too small, double it
		buf = make([]uint16, len(buf)*2)
	}
}

// normalizeWindowsPath strips the \??\ or \\?\ prefix and normalizes separators.
func normalizeWindowsPath(p string) string {
	p = strings.TrimPrefix(p, `\??\`)
	p = strings.TrimPrefix(p, `\\?\`)
	p = filepath.Clean(p)
	return p
}

// verifyHandleIdentityWindows uses GetFinalPathNameByHandleW to get the
// final path of the opened handle and compares it with the expected path.
func verifyHandleIdentityWindows(f *os.File, expectedPath string) bool {
	return verifyHandleIdentityWindowsImpl(f, expectedPath)
}

// hideCmdWindow sets HideWindow on the command's SysProcAttr on Windows so the
// spawned process does not flash a console window.
func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// clearReadOnlyAttr is a no-op on Windows (read-only attribute handling is
// performed elsewhere). Mirrors pathguard_other.go (!windows).
func clearReadOnlyAttr(path string) {}

// dummy reference to os package to avoid unused import on non-windows builds
var _ = unsafe.Sizeof(0)
