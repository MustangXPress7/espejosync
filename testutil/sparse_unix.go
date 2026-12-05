//go:build !windows

package testutil

import (
	"fmt"
	"os"
	"syscall"
)

// createSparsePlatform creates a sparse file on Unix by extending the file
// with ftruncate (syscall) without writing any content; no blocks are
// allocated for the unwritten range. The handle is always closed.
func createSparsePlatform(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("testutil: create sparse file: %w", err)
	}
	defer f.Close()

	if err := syscall.Ftruncate(int(f.Fd()), size); err != nil {
		return fmt.Errorf("testutil: ftruncate sparse file: %w", err)
	}
	return nil
}
