// Package testutil provides shared helpers for tests.
package testutil

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// SparseGateEnv is the environment variable that enables sparse test payloads.
const SparseGateEnv = "ESPEJOSYNC_WEBDAV_E2E_MB"

// SparseGateThresholdMiB is the value (in MiB) at or below which sparse tests
// skip, mirroring internal/server/webdav_tls_e2e_test.go.
const SparseGateThresholdMiB int64 = 1024

const miB = 1024 * 1024

// SparseGateSize reports the sparse test payload size in bytes. ok is false
// when SparseGateEnv is unset, unparsable, or not greater than
// SparseGateThresholdMiB.
func SparseGateSize() (size int64, ok bool) {
	raw := strings.TrimSpace(os.Getenv(SparseGateEnv))
	if raw == "" {
		return 0, false
	}
	var n int64
	if _, err := fmt.Sscanf(raw, "%d", &n); err != nil || n <= SparseGateThresholdMiB {
		return 0, false
	}
	return n * miB, true
}

// CreateSparseFile creates a sparse file at path of exactly size bytes without
// materializing its contents (no zero-filled buffer is written). The platform
// implementation is selected per OS and the handle is always closed. It
// returns the created length, verified against the filesystem.
func CreateSparseFile(path string, size int64) (int64, error) {
	if size < 0 {
		return 0, fmt.Errorf("testutil: negative sparse size %d", size)
	}
	if err := createSparsePlatform(path, size); err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("testutil: stat sparse file: %w", err)
	}
	got := info.Size()
	if got != size {
		return got, fmt.Errorf("testutil: unexpected length %d, want %d", got, size)
	}
	return got, nil
}

// errNotImplemented is used while the platform implementation is wired up.
var errNotImplemented = errors.New("testutil: not implemented")
