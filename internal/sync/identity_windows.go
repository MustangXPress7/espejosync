//go:build windows

package sync

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func verifyHandleIdentityPlatform(f *os.File, expectedPath string) bool {
	handle := windows.Handle(f.Fd())
	if handle == 0 {
		return false
	}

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
			finalPath := windows.UTF16ToString(buf[:n])
			finalPath = normalizeWindowsPath(finalPath)
			expectedPath = normalizeWindowsPath(expectedPath)
			return strings.EqualFold(finalPath, expectedPath)
		}
		buf = make([]uint16, len(buf)*2)
	}
}

func normalizeWindowsPath(p string) string {
	p = strings.TrimPrefix(p, `\??\`)
	p = strings.TrimPrefix(p, `\\?\`)
	p = filepath.Clean(p)
	return p
}
