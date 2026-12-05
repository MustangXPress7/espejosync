package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
	"espejosync/testutil"
)

// sha256Hex returns lowercase hex SHA-256 of b.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// applyEnv builds a real SyncHandler + DB + project laid out like production:
// dataRoot/projects/<name> projDir, dataRoot/storage storageRoot.
type applyEnv struct {
	h         *SyncHandler
	d         *db.Database
	projDir   string
	dataRoot  string
	projectID int64
	ownerID   int64
	collabID  int64
}

func newApplyEnv(t *testing.T) *applyEnv {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	dataRoot := t.TempDir()
	projDir := filepath.Join(dataRoot, "projects", "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("proj", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{
		StorageRoot: filepath.Join(dataRoot, "storage"),
		TempDir:     filepath.Join(dataRoot, "temp"),
		Database:    d,
	}
	return &applyEnv{
		h:         h,
		d:         d,
		projDir:   projDir,
		dataRoot:  dataRoot,
		projectID: project.ID,
		ownerID:   owner.ID,
		collabID:  collab.ID,
	}
}

// stagedPath returns the production-style staging location for rel under
// projDir/.espejosync/staging/<uid>/<rel>; same volume as projDir.
func (e *applyEnv) stagedPath(rel string, uid int64) string {
	return filepath.Join(e.projDir, ".espejosync", "staging", strconv.FormatInt(uid, 10), filepath.FromSlash(rel))
}

// stage writes content for rel to the staging area and returns the staged path.
func (e *applyEnv) stage(t *testing.T, rel string, uid int64, content []byte) string {
	t.Helper()
	dst := e.stagedPath(rel, uid)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// newUploadChange creates a real pending change row.
func (e *applyEnv) newUploadChange(t *testing.T, target, contentHash string, uid int64) *db.PendingChange {
	t.Helper()
	id, err := e.d.CreatePendingChangeFull(e.projectID, uid, "upload", "", target, "Subir "+target, "instA", "PC", contentHash)
	if err != nil {
		t.Fatal(err)
	}
	change, err := e.d.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	return change
}

func (e *applyEnv) snapshotDir() string { return filepath.Join(e.dataRoot, "snapshots") }

func (e *applyEnv) destPath(rel string) string {
	return filepath.Join(e.projDir, filepath.FromSlash(rel))
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// noLeftoverTemporal asserts no apply temporal remains in dir.
func noLeftoverTemporal(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if len(name) >= len(".espejosync-apply-") && name[:len(".espejosync-apply-")] == ".espejosync-apply-" {
			t.Fatalf("orphan temporal left in %s: %s", dir, name)
		}
	}
}

// forceCopyMode forces the streaming-copy path for the duration of a test.
func forceCopyMode(t *testing.T) {
	t.Helper()
	prev := applyChangeSameVolumeFn
	applyChangeSameVolumeFn = func(string, string) bool { return false }
	t.Cleanup(func() { applyChangeSameVolumeFn = prev })
}

// TestApplyChangeStreaming: with streaming-copy mode, a staged file whose
// SHA-256 matches ContentHash is applied byte-for-byte; no in-memory full
// read; temporal renamed into place and cleaned up.
func TestApplyChangeStreaming(t *testing.T) {
	e := newApplyEnv(t)
	forceCopyMode(t)

	staged := []byte("contenido de vídeo staged, byte a byte idéntico al destino")
	e.stage(t, "clip.mp4", e.collabID, staged)

	change := e.newUploadChange(t, "clip.mp4", sha256Hex(staged), e.collabID)

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err != nil {
		t.Fatalf("apply failed: %v", err)
	}

	got := readFile(t, e.destPath("clip.mp4"))
	if string(got) != string(staged) {
		t.Fatalf("destination not byte-identical: got %q want %q", got, staged)
	}
	noLeftoverTemporal(t, e.projDir)

	// Staged file removed after apply.
	if _, err := os.Stat(e.stagedPath("clip.mp4", e.collabID)); !os.IsNotExist(err) {
		t.Fatalf("staged file should be removed after apply")
	}
}

// TestApplyChangeHashMismatch: a single byte altered in staging makes the
// accumulated SHA-256 differ from ContentHash; abort without touching the
// destination; change remains pending.
func TestApplyChangeHashMismatch(t *testing.T) {
	e := newApplyEnv(t)

	originalDest := []byte("contenido canónico original, no tocar")
	if err := os.WriteFile(e.destPath("doc.bin"), originalDest, 0o644); err != nil {
		t.Fatal(err)
	}

	staged := []byte("staged bytes that do NOT match the declared hash")
	e.stage(t, "doc.bin", e.collabID, staged)

	// ContentHash claims a hash of different bytes.
	declaredHash := sha256Hex([]byte("some other bytes entirely"))
	change := e.newUploadChange(t, "doc.bin", declaredHash, e.collabID)

	err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID)
	if err == nil {
		t.Fatalf("expected hash mismatch error, got nil")
	}

	got := readFile(t, e.destPath("doc.bin"))
	if string(got) != string(originalDest) {
		t.Fatalf("destino modificado tras hash mismatch: got %q want %q", got, originalDest)
	}
	noLeftoverTemporal(t, e.projDir)

	// Change not applied: still pending in the DB.
	after, gerr := e.d.GetPendingChange(change.ID)
	if gerr != nil {
		t.Fatalf("reload change: %v", gerr)
	}
	if after.Status != "pending" {
		t.Fatalf("cambio no quedó pending: status=%s", after.Status)
	}
	// Staged bytes not consumed on failure.
	if _, serr := os.Stat(e.stagedPath("doc.bin", e.collabID)); serr != nil {
		t.Fatalf("staged file should remain after mismatch: %v", serr)
	}
}

// TestApplyChangeHashMismatchCopyPath: same guarantee on the streaming-copy
// (cross-volume) path; accumulated SHA-256 must match ContentHash.
func TestApplyChangeHashMismatchCopyPath(t *testing.T) {
	e := newApplyEnv(t)
	forceCopyMode(t)

	originalDest := []byte("original canonical bytes")
	if err := os.WriteFile(e.destPath("doc.bin"), originalDest, 0o644); err != nil {
		t.Fatal(err)
	}

	staged := []byte("altered staged bytes, same length!")
	e.stage(t, "doc.bin", e.collabID, staged)
	declaredHash := sha256Hex(originalDest) // mismatched vs staged
	change := e.newUploadChange(t, "doc.bin", declaredHash, e.collabID)

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err == nil {
		t.Fatalf("expected hash mismatch error, got nil")
	}
	got := readFile(t, e.destPath("doc.bin"))
	if string(got) != string(originalDest) {
		t.Fatalf("destino modificado tras hash mismatch: got %q want %q", got, originalDest)
	}
	noLeftoverTemporal(t, e.projDir)
}

// TestApplyChangeHeapBound: a 2 GiB sparse file applies with bounded heap and
// no full in-memory materialization. Gated by testutil sparse env var.
func TestApplyChangeHeapBound(t *testing.T) {
	size, ok := testutil.SparseGateSize()
	if !ok {
		t.Skipf("sparse heap test disabled; set %s > %d", testutil.SparseGateEnv, testutil.SparseGateThresholdMiB)
	}
	_ = size

	e := newApplyEnv(t)
	forceCopyMode(t) // exercise streaming-copy path explicitly

	const twoGiB = int64(2) << 30
	stagedPath := e.stagedPath("huge.bin", e.collabID)
	if err := os.MkdirAll(filepath.Dir(stagedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := testutil.CreateSparseFile(stagedPath, twoGiB); err != nil {
		t.Fatalf("create sparse: %v", err)
	}

	// SHA-256 of the staged sparse content (streamed; not held in memory).
	stagedHash, err := sync.HashFile(stagedPath)
	if err != nil {
		t.Fatalf("hash sparse staged: %v", err)
	}
	change := e.newUploadChange(t, "huge.bin", stagedHash, e.collabID)

	const heapThreshold = int64(64) << 20 // <64 MiB agreed bound
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err != nil {
		t.Fatalf("apply sparse failed: %v", err)
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	runtime.GC()
	var settled runtime.MemStats
	runtime.ReadMemStats(&settled)

	// Peak-ish: total bytes allocated during apply must be bounded, not ~2 GiB.
	if delta := int64(after.TotalAlloc) - int64(before.TotalAlloc); delta >= heapThreshold {
		t.Fatalf("heap por encima del umbral: allocated %d bytes during apply (>= %d)", delta, heapThreshold)
	}
	if int64(settled.HeapAlloc)-int64(before.HeapAlloc) >= heapThreshold {
		t.Fatalf("heap por encima del umbral after apply: %d vs %d", settled.HeapAlloc, before.HeapAlloc)
	}

	// Resulting destination is exactly 2 GiB.
	info, err := os.Stat(e.destPath("huge.bin"))
	if err != nil {
		t.Fatalf("stat applied sparse: %v", err)
	}
	if info.Size() != twoGiB {
		t.Fatalf("applied size %d, want %d", info.Size(), twoGiB)
	}
	noLeftoverTemporal(t, e.projDir)
}

// TestApplyChangeNoHistoricalHash: a change without ContentHash has its hash
// computed, recorded, and noted in log as verified a posteriori; applied.
func TestApplyChangeNoHistoricalHash(t *testing.T) {
	e := newApplyEnv(t)

	staged := []byte("cambio sin hash histórico, verificado a posteriori")
	e.stage(t, "nuevo.txt", e.collabID, staged)
	change := e.newUploadChange(t, "nuevo.txt", "", e.collabID) // no historical hash

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if got := readFile(t, e.destPath("nuevo.txt")); string(got) != string(staged) {
		t.Fatalf("not applied byte-identical: %q", got)
	}

	// hash recorded on the existing column, no schema change
	after, err := e.d.GetPendingChange(change.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ContentHash != sha256Hex(staged) {
		t.Fatalf("verified hash not recorded; got %q want %q", after.ContentHash, sha256Hex(staged))
	}
}


// TestApplyChangeSameVolumeRename: same-volume staged + destination verify
// hash then rename the staged file directly; no temporal; destination
// byte-identical; staged moved.
func TestApplyChangeSameVolumeRename(t *testing.T) {
	e := newApplyEnv(t)

	staged := []byte("same volume payload, moved not copied")
	stagedPath := e.stage(t, "nuevo.txt", e.collabID, staged)

	change := e.newUploadChange(t, "nuevo.txt", sha256Hex(staged), e.collabID)

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err != nil {
		t.Fatalf("apply failed: %v", err)
	}

	got := readFile(t, e.destPath("nuevo.txt"))
	if string(got) != string(staged) {
		t.Fatalf("destination not byte-identical: got %q", got)
	}
	// staged moved (renamed directly), not left behind
	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatalf("staged file should have been renamed away")
	}
	noLeftoverTemporal(t, e.projDir)
}

// TestApplyChangeFailureBetweenCopyAndRename: injected failure between verified
// copy and rename leaves destination byte-for-byte previous, temporal cleaned,
// change pending.
func TestApplyChangeFailureBetweenCopyAndRename(t *testing.T) {
	e := newApplyEnv(t)
	forceCopyMode(t)

	originalDest := []byte("destino byte a byte anterior")
	if err := os.WriteFile(e.destPath("doc.bin"), originalDest, 0o644); err != nil {
		t.Fatal(err)
	}

	staged := []byte("nuevo contenido verificado que NO debe aterrizar tras el fallo")
	stagedPath := e.stage(t, "doc.bin", e.collabID, staged)
	change := e.newUploadChange(t, "doc.bin", sha256Hex(staged), e.collabID)

	prev := applyChangeBeforeRename
	applyChangeBeforeRename = func() error { return errors.New("injected failure between copy and rename") }
	t.Cleanup(func() { applyChangeBeforeRename = prev })

	err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID)
	if err == nil {
		t.Fatalf("expected injected failure, got nil")
	}

	// destino byte a byte anterior
	got := readFile(t, e.destPath("doc.bin"))
	if string(got) != string(originalDest) {
		t.Fatalf("destino divergente tras fallo inyectado: got %q want %q", got, originalDest)
	}
	// temporal huérfano: cleaned up
	noLeftoverTemporal(t, e.projDir)
	// staged not consumed
	if _, serr := os.Stat(stagedPath); serr != nil {
		t.Fatalf("staged should remain after injected failure: %v", serr)
	}
	// cambio no aplicado tras fallo inyectado: sigue pending
	after, gerr := e.d.GetPendingChange(change.ID)
	if gerr != nil {
		t.Fatalf("reload change: %v", gerr)
	}
	if after.Status != "pending" {
		t.Fatalf("cambio aplicado tras fallo inyectado: status=%s", after.Status)
	}
}
// TestRevertChangeDoubleCall: revertChange is idempotent; a second call does
// not error and does not lose the snapshot.
func TestRevertChangeDoubleCall(t *testing.T) {
	e := newApplyEnv(t)

	original := []byte("original pre-review")
	if err := os.WriteFile(e.destPath("doc.txt"), original, 0o644); err != nil {
		t.Fatal(err)
	}

	staged := []byte("nuevo aplicado por la autoridad")
	e.stage(t, "doc.txt", e.collabID, staged)
	change := e.newUploadChange(t, "doc.txt", sha256Hex(staged), e.collabID)

	snapDir := e.snapshotDir()
	if err := e.h.applyChange(e.projDir, change, snapDir, e.projectID, e.ownerID); err != nil {
		t.Fatalf("apply failed: %v", err)
	}

	// snapshot of original recorded by applyChange
	snapFile := filepath.Join(snapDir, "doc.txt")
	if _, err := os.Stat(snapFile); err != nil {
		t.Fatalf("snapshot not created: %v", err)
	}

	// relSnapshot relative to dataRoot
	relSnap, err := filepath.Rel(e.dataRoot, snapDir)
	if err != nil {
		t.Fatal(err)
	}
	change.SnapshotPath = filepath.ToSlash(relSnap)

	// First revert
	if err := e.h.revertChange(e.projDir, change); err != nil {
		t.Fatalf("first revert failed: %v", err)
	}
	if got := readFile(t, e.destPath("doc.txt")); string(got) != string(original) {
		t.Fatalf("after first revert got %q want %q", got, original)
	}

	// Second revert: no error, snapshot not lost.
	if err := e.h.revertChange(e.projDir, change); err != nil {
		t.Fatalf("second revert failed: %v", err)
	}
	if got := readFile(t, e.destPath("doc.txt")); string(got) != string(original) {
		t.Fatalf("snapshot lost after double revert: got %q want %q", got, original)
	}
	if _, err := os.Stat(snapFile); err != nil {
		t.Fatalf("snapshot lost after double revert: %v", err)
	}
}

// TestApplyChangeCacheFalseNegative (C-11 regression on
// internal/sync/manifest.go cache fast path): content modified while
// preserving size AND mtime is still detected at apply; apply verification
// does not trust the hash cache; no hash format change.
func TestApplyChangeCacheFalseNegative(t *testing.T) {
	e := newApplyEnv(t)

	originalDest := []byte("AAA canonical original AAA")
	if err := os.WriteFile(e.destPath("clip.bin"), originalDest, 0o644); err != nil {
		t.Fatal(err)
	}

	// staged content A, record correct ContentHash
	stagedA := []byte("0123456789abcdef0123456789abcdef") // 32 bytes
	stagedPath := e.stage(t, "clip.bin", e.collabID, stagedA)
	contentHash := sha256Hex(stagedA)

	// capture original size + mtime
	info, err := os.Stat(stagedPath)
	if err != nil {
		t.Fatal(err)
	}
	origSize := info.Size()
	origMtime := info.ModTime()

	// Modify content preserving size, restore mtime -> cache fast-path would
	// claim "unchanged"; apply verification must still detect the difference.
	stagedB := []byte("fedcba9876543210fedcba9876543210") // same 32 length, different bytes
	if len(stagedA) != len(stagedB) {
		t.Fatalf("test bug: sizes differ %d %d", len(stagedA), len(stagedB))
	}
	if err := os.WriteFile(stagedPath, stagedB, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stagedPath, origMtime, origMtime); err != nil {
		t.Fatal(err)
	}
	if info2, _ := os.Stat(stagedPath); info2.Size() != origSize {
		t.Fatalf("size changed; test invalid")
	}

	change := e.newUploadChange(t, "clip.bin", contentHash, e.collabID)

	if err := e.h.applyChange(e.projDir, change, e.snapshotDir(), e.projectID, e.ownerID); err == nil {
		t.Fatalf("cache accepted modified content; expected hash mismatch")
	}
	// canonical tree untouched
	if got := readFile(t, e.destPath("clip.bin")); string(got) != string(originalDest) {
		t.Fatalf("destino modificado tras cache false-negative: got %q", got)
	}

	// No persisted hash format change: content hash stays 64-hex SHA-256;
	// hash cache min size unchanged (regression on internal/sync/manifest.go).
	if sync.HashCacheMinSize != int64(1)<<20 {
		t.Fatalf("hash cache min size changed: %d", sync.HashCacheMinSize)
	}
	if len(contentHash) != 64 {
		t.Fatalf("hash format changed: %s", contentHash)
	}
}
// TestReviewHashMismatchThroughMux: end-to-end through the real mux + real gate
// cookie, no direct handler call: a tampered staged byte -> hash mismatch ->
// change not applied, canonical tree unchanged, change stays pending.
func TestReviewHashMismatchThroughMux(t *testing.T) {
	srv, mux, cookie, ownerID := reviewTestServer(t)

	projDir := t.TempDir()
	project, err := srv.database.CreateProject("ApplyMux", "", projDir, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("apply_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// canonical original
	original := []byte("canonical original content")
	if err := os.WriteFile(filepath.Join(projDir, "real.txt"), original, 0o644); err != nil {
		t.Fatal(err)
	}

	// staged but TAMPERED bytes; declared hash matches untampered content
	stagedDir := filepath.Join(projDir, ".pending", strconv.FormatInt(collab.ID, 10))
	if err := os.MkdirAll(stagedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	declaredHash := hashOf("contenido real") // hash of the untampered intended bytes
	if err := os.WriteFile(filepath.Join(stagedDir, "real.txt"), []byte("tampered staged bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	changeID, err := srv.database.CreatePendingChangeFull(project.ID, collab.ID, "upload", "", "real.txt", "Subir real.txt", "instA", "PC-Collab", declaredHash)
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "change_ids": []int64{changeID}})
	rec := authed(t, mux, cookie, http.MethodPost, "/api/sync/review", body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("tampered staged byte should not apply; got %d (%s)", rec.Code, rec.Body.String())
	}

	// canonical tree unchanged byte-for-byte
	if got, _ := os.ReadFile(filepath.Join(projDir, "real.txt")); string(got) != string(original) {
		t.Fatalf("canonical tree modified after hash mismatch: %q", got)
	}

	// change not applied; still pending
	ch, err := srv.database.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("change missing: %v", err)
	}
	if ch.Status != "pending" {
		t.Fatalf("change not pending after mismatch: %s", ch.Status)
	}
}
