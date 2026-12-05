package sync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Bug C (H2): ComputeManifestCached reused the baseline hash whenever size
// and mtime (seconds) matched. A same-size edit made in the same second was
// invisible to ComputeDelta; because a zero-op push never advances the
// baseline, the collaborator stayed stuck reporting 0 changes forever.
func TestComputeManifestCachedDetectsSameSizeSameSecondEdit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(path, []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(time.Now().Unix(), 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	baseline := Manifest{"clip.mp4": {Hash: "OLD_HASH", Size: 4, MTime: stamp.Unix()}}

	// Same size, same second, different content.
	if err := os.WriteFile(path, []byte("BBBB"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	local, err := ComputeManifestCached(dir, baseline)
	if err != nil {
		t.Fatal(err)
	}
	ops := ComputeDelta(local, baseline)
	if len(ops) != 1 || ops[0].Type != "upload" || ops[0].Path != "clip.mp4" {
		t.Fatalf("same-size/same-second edit invisible: ops = %+v", ops)
	}
}

// testHashCacheMinSize mirrors the production threshold so this test also runs
// against a version without the fix (behavioral revert-and-reconfirm, not a
// build failure).
const testHashCacheMinSize = 1 << 20

// Boundary neighbor: large media still uses the size+mtime fast path, so a
// tens-of-GB tree is not re-hashed on every push. The cache is only skipped
// below the threshold; above it, a real size change must still invalidate.
func TestComputeManifestCachedLargeFileKeepsFastPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "grande.mp4")
	big := make([]byte, testHashCacheMinSize+16)
	if err := os.WriteFile(path, big, 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(time.Now().Unix(), 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	baseline := Manifest{"grande.mp4": {Hash: "CACHED", Size: int64(len(big)), MTime: stamp.Unix()}}
	local, err := ComputeManifestCached(dir, baseline)
	if err != nil {
		t.Fatal(err)
	}
	if local["grande.mp4"].Hash != "CACHED" {
		t.Fatalf("large file must reuse the cached hash, got %q", local["grande.mp4"].Hash)
	}
	if ops := ComputeDelta(local, baseline); len(ops) != 0 {
		t.Fatalf("unchanged large file must produce no ops, got %+v", ops)
	}

	// Size change invalidates the cache even for a large file.
	if err := os.WriteFile(path, big[:len(big)-1], 0o644); err != nil {
		t.Fatal(err)
	}
	local2, err := ComputeManifestCached(dir, baseline)
	if err != nil {
		t.Fatal(err)
	}
	if local2["grande.mp4"].Hash == "CACHED" {
		t.Fatal("a size change must invalidate the cached hash")
	}
}
