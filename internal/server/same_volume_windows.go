//go:build windows

package server

import (
	"path/filepath"
	"strings"
)

// platformSameVolume reports whether a and b reside on the same volume. On
// Windows, compare canonical volume names (drive letters / UNC roots)
// case-insensitively. A rename-direct attempt that still fails falls back to
// the verified streaming copy, so a conservative true here is safe. Fails
// closed toward copy when volumes cannot be determined.
func platformSameVolume(a, b string) bool {
	av, aok := windowsVolumeName(a)
	bv, bok := windowsVolumeName(b)
	if !aok || !bok {
		return false
	}
	return strings.EqualFold(av, bv)
}

func windowsVolumeName(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	vol := filepath.VolumeName(abs)
	if vol == "" {
		return "", false
	}
	return vol, true
}
