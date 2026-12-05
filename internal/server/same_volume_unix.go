//go:build !windows

package server

import (
	"os"
	"syscall"
)

// platformSameVolume reports whether a and b reside on the same filesystem
// (same device id). Used to decide whether a verified staged file can be
// renamed directly onto the destination instead of re-copied. Fails closed:
// any stat error reports not-same-volume so the streaming-copy fallback runs.
func platformSameVolume(a, b string) bool {
	sa, err := volumeID(a)
	if err != nil {
		return false
	}
	sb, err := volumeID(b)
	if err != nil {
		return false
	}
	return sa == sb
}

func volumeID(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, os.ErrInvalid
	}
	return uint64(st.Dev), nil
}
