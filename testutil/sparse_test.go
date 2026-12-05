package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// sparseGate mirrors the env-var gate in internal/server/webdav_tls_e2e_test.go:
// it skips without failing and without creating files when
// ESPEJOSYNC_WEBDAV_E2E_MB is unset or not greater than 1024.
func sparseGate(t *testing.T) int64 {
	t.Helper()
	size, ok := SparseGateSize()
	if !ok {
		t.Skipf("%s unset or not above %d MiB; skipping sparse test", SparseGateEnv, SparseGateThresholdMiB)
	}
	return size
}

func TestSparseHelperSkipsWhenVarUnsetOrNotAboveThreshold(t *testing.T) {
	for _, value := range []string{"", "   ", "not-a-number", "0", "1", "1024", "-5"} {
		t.Run("value="+value, func(t *testing.T) {
			t.Setenv(SparseGateEnv, value)
			dir := t.TempDir()
			if _, ok := SparseGateSize(); ok {
				t.Fatalf("SparseGateSize ok=true for %q; expected skip", value)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("read temp dir: %v", err)
			}
			if len(entries) != 0 {
				t.Fatalf("no files should be created when the test skips, found %d", len(entries))
			}
		})
	}
}

func TestSparseHelperGatePassesAboveThreshold(t *testing.T) {
	t.Setenv(SparseGateEnv, "1025")
	size, ok := SparseGateSize()
	if !ok {
		t.Fatal("SparseGateSize ok=false for 1025; expected pass")
	}
	if want := int64(1025) * 1024 * 1024; size != want {
		t.Fatalf("SparseGateSize=%d, want %d", size, want)
	}
}

func TestSparseHelperLength(t *testing.T) {
	sparseGate(t)
	const size = int64(1<<20 + 123) // odd size proves exact length
	path := filepath.Join(t.TempDir(), "sparse.bin")
	got, err := CreateSparseFile(path, size)
	if err != nil {
		t.Fatalf("CreateSparseFile: %v", err)
	}
	if got != size {
		t.Fatalf("unexpected length %d, want %d", got, size)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() != size {
		t.Fatalf("unexpected length on disk %d, want %d", info.Size(), size)
	}
}

func TestSparseHelperLarge(t *testing.T) {
	size := sparseGate(t) // large test sits behind the same variable
	path := filepath.Join(t.TempDir(), "sparse-large.bin")
	got, err := CreateSparseFile(path, size)
	if err != nil {
		t.Fatalf("CreateSparseFile: %v", err)
	}
	if got != size {
		t.Fatalf("unexpected length %d, want %d", got, size)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() != size {
		t.Fatalf("unexpected length on disk %d, want %d", info.Size(), size)
	}
}
