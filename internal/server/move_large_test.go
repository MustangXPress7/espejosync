package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	stdsync "sync"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// moveLargeOwner spins up the real owner side: a SyncHandler behind
// AuthMiddleware on an httptest server, plus per-endpoint counters so the
// tests can prove which transport a push actually used.
type moveLargeOwner struct {
	server   *httptest.Server
	handler  *SyncHandler
	database *db.Database
	project  *db.Project
	ownerID  int64
	collabID int64
	projDir  string

	mu           stdsync.Mutex
	pushCalls    int
	initCalls    int
	completeCall int
	chunkOffsets []int64

	// dropAckAtOffset simulates a lost chunk acknowledgement: the request at
	// that offset is processed by the real handler, but the 200 the client
	// should have seen is replaced by a 409 carrying the server's true
	// "received" offset — exactly what the client sees when a connection
	// drops after the server committed the chunk. Negative disables.
	dropAckAtOffset int64
	dropAckDone     bool
}

func newMoveLargeOwner(t *testing.T) *moveLargeOwner {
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
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("media", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	o := &moveLargeOwner{
		handler: h, database: d, project: project,
		ownerID: owner.ID, collabID: collab.ID, projDir: projDir,
		dropAckAtOffset: -1,
	}

	counting := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/sync/push" && r.Method == "POST":
			o.mu.Lock()
			o.pushCalls++
			t.Logf("Push request Content-Length: %d", r.ContentLength)
			o.mu.Unlock()
		case r.URL.Path == "/api/sync/upload/init" && r.Method == "POST":
			o.mu.Lock()
			o.initCalls++
			o.mu.Unlock()
		case r.URL.Path == "/api/sync/upload/chunk" && r.Method == "PUT":
			off, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
			o.mu.Lock()
			o.chunkOffsets = append(o.chunkOffsets, off)
			drop := !o.dropAckDone && off == o.dropAckAtOffset
			if drop {
				o.dropAckDone = true
			}
			o.mu.Unlock()
			if drop {
				// Let the real handler commit the chunk, then swallow its
				// 200 and answer with the offset-conflict resync payload a
				// client sees when the ack was lost in transit.
				inner := httptest.NewRecorder()
				h.ServeHTTP(inner, r)
				if inner.Code == http.StatusOK {
					var ack struct {
						Received int64 `json:"received"`
					}
					json.Unmarshal(inner.Body.Bytes(), &ack)
					w.WriteHeader(http.StatusConflict)
					json.NewEncoder(w).Encode(map[string]interface{}{
						"error":    "offset mismatch",
						"received": ack.Received,
					})
					return
				}
				w.WriteHeader(inner.Code)
				w.Write(inner.Body.Bytes())
				return
			}
		case r.URL.Path == "/api/sync/upload/complete" && r.Method == "POST":
			o.mu.Lock()
			o.completeCall++
			o.mu.Unlock()
		}
		h.ServeHTTP(w, r)
	})

	srv := httptest.NewServer(AuthMiddleware(d)(counting))
	t.Cleanup(srv.Close)
	o.server = srv
	return o
}

// addCollaboratorClient registers the remote project pointing at the owner
// server with localDir as the collaborator's folder, and sets the outgoing
// manifest to the pre-rename state so the next delta is a move. The remote
// project row is fetched AFTER the manifest write so the returned struct
// carries it — PushChanges reads rp.OutgoingManifest directly.
func (o *moveLargeOwner) addCollaboratorClient(t *testing.T, localDir string, outgoing *sync.Manifest) (*SyncClient, *db.RemoteProject) {
	t.Helper()
	if err := o.database.AddRemoteProject(o.server.URL, "media", o.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := o.database.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if outgoing != nil {
		if err := o.database.SetRemoteProjectOutgoingManifest(1, outgoing.Marshal()); err != nil {
			t.Fatal(err)
		}
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &SyncClient{Database: o.database}, rp
}

// markAutoSync marks paths as owner-approved for unattended delivery, kind
// 'persistent'. This is the decision that replaced the per-project "Auto-aplicar"
// toggle (22.6): the owner picks per resource what lands on its own, and
// everything else waits in the inbox.
//
// A test that expects files to appear in the collaborator's folder must call
// this first, otherwise the pull legitimately stages them for review.
func (o *moveLargeOwner) markAutoSync(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := o.database.MarkPersistentWithKind(o.project.ID, p, db.PersistentKindOrdinary, true, o.ownerID); err != nil {
			t.Fatalf("mark auto-sync %q: %v", p, err)
		}
	}
}

func (o *moveLargeOwner) counters() (push, init, complete int, offsets []int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.pushCalls, o.initCalls, o.completeCall, append([]int64(nil), o.chunkOffsets...)
}

// TestLargeMoveChunked drives a push in which a single file above the
// large-file threshold has been renamed: the move must travel the resumable
// chunk protocol instead of the 512 MB multipart (whose ceiling is the 413
// a 35 GB rename hits today), and the owner's canonical tree must end up
// with the file at its NEW path after review.
func TestLargeMoveChunked(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024 // shrink for the test
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)

	content := bytes.Repeat([]byte("M"), 3000)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "renamed.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	// Outgoing manifest records the file at its old path, so the delta is a
	// move renamed.mp4 <- oldname.mp4, not an upload.
	pre := &sync.Manifest{"oldname.mp4": {Hash: shaHex(content), Size: int64(len(content))}}
	c, rp := o.addCollaboratorClient(t, localDir, pre)

	n, err := c.PushChanges(rp)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 op pushed, got %d", n)
	}

	// The move must have used the chunk protocol, never the multipart push.
	push, init, complete, _ := o.counters()
	if init == 0 || complete == 0 {
		t.Fatalf("large move did not use the chunk protocol: init=%d complete=%d push=%d", init, complete, push)
	}
	if push != 0 {
		t.Fatalf("large move went through the multipart push (%d call(s)), the very path whose 512 MB ceiling rejects real 35 GB renames", push)
	}

	// Bytes staged under keyed staging (24.3-05), not .pending/<user>/<path>.
	changes, err := o.database.GetPendingChanges(o.project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	stagedKey := ""
	for _, change := range changes {
		if change.TargetPath == "renamed.mp4" {
			stagedKey = change.StagedKey
			break
		}
	}
	if stagedKey == "" {
		t.Fatal("pending change has no staged_key")
	}
	staged, err := stagedFile(o.project.ID, o.projDir, o.handler.StorageRoot, o.handler.TempDir, o.collabID, "renamed.mp4", stagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch (%d bytes vs %d)", len(got), len(content))
	}
	if changes[0].Action != "move" {
		t.Fatalf("pending action = %q, want move", changes[0].Action)
	}
	if changes[0].SourcePath != "oldname.mp4" {
		t.Fatalf("pending source = %q, want oldname.mp4", changes[0].SourcePath)
	}
	if changes[0].TargetPath != "renamed.mp4" {
		t.Fatalf("pending target = %q, want renamed.mp4", changes[0].TargetPath)
	}

	// Owner reviews: the canonical tree ends with the file at its new path
	// with the original bytes, and the old path is gone.
	reviewBody, _ := json.Marshal(map[string]interface{}{
		"project_id": o.project.ID, "change_ids": []int64{changes[0].ID}, "hours": 24,
	})
	rec := httptest.NewRecorder()
	o.handler.ServeHTTP(rec, reqWithUser("POST", "/api/sync/review", string(reviewBody), o.ownerID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("review failed: %d %s", rec.Code, rec.Body.String())
	}
	got, err = os.ReadFile(filepath.Join(o.projDir, "renamed.mp4"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("canonical tree missing renamed.mp4 with original bytes: %v (%d bytes)", err, len(got))
	}
	if _, err := os.Stat(filepath.Join(o.projDir, "oldname.mp4")); !os.IsNotExist(err) {
		t.Fatalf("old path must be gone after review, stat err = %v", err)
	}

	// The outgoing manifest must reflect the rename: new path recorded, old
	// path dropped, so the next push is a no-op.
	rp2, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	outgoing, err := sync.LoadManifest(rp2.OutgoingManifest)
	if err != nil {
		t.Fatalf("outgoing manifest corrupt: %v", err)
	}
	if outgoing["renamed.mp4"].Hash != shaHex(content) {
		t.Fatalf("outgoing manifest missing renamed.mp4: %v", outgoing)
	}
	if _, stillThere := outgoing["oldname.mp4"]; stillThere {
		t.Fatalf("outgoing manifest still lists the pre-rename path: %v", outgoing)
	}
	if n, err := c.PushChanges(rp2); err != nil || n != 0 {
		t.Fatalf("second push after completed move must be a no-op, got %d ops (err %v)", n, err)
	}
}

// TestLargeMoveResume proves the chunked move inherits the protocol's resume:
// after a chunk is committed by the server but its acknowledgement is lost,
// the remaining bytes transfer without re-sending the acknowledged prefix.
func TestLargeMoveResume(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024 // shrink for the test
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)

	// Three chunks: two full ChunkSize pieces plus a tail, so there are
	// remaining bytes to transfer after the interrupted chunk.
	content := bytes.Repeat([]byte("R"), 2*sync.ChunkSize+4096)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "renamed.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	pre := &sync.Manifest{"oldname.mp4": {Hash: shaHex(content), Size: int64(len(content))}}
	c, rp := o.addCollaboratorClient(t, localDir, pre)

	// Drop the ack of the SECOND chunk (offset == ChunkSize): the server
	// commits it, the client never sees the 200.
	o.dropAckAtOffset = int64(sync.ChunkSize)

	if _, err := c.PushChanges(rp); err != nil {
		t.Fatalf("push with lost chunk ack failed: %v", err)
	}

	push, init, complete, offsets := o.counters()
	if init == 0 || complete == 0 {
		t.Fatalf("large move did not use the chunk protocol: init=%d complete=%d push=%d", init, complete, push)
	}
	if push != 0 {
		t.Fatalf("large move went through the multipart push (%d call(s))", push)
	}

	// Chunk 1 (offset 0) and chunk 2 (offset ChunkSize) were each sent
	// exactly once: the 409 resync told the client the server already holds
	// those bytes, so only the remaining tail was transferred.
	chunkSize := int64(sync.ChunkSize)
	prefixSends := 0
	for _, off := range offsets {
		if off == 0 || off == chunkSize {
			prefixSends++
		}
	}
	if prefixSends != 2 {
		t.Fatalf("acknowledged prefix re-sent: chunk requests at offsets %v, want [0 %d] exactly once each plus the tail",
			offsets, chunkSize)
	}
	tailSends := 0
	for _, off := range offsets {
		if off == 2*chunkSize {
			tailSends++
		}
	}
	if tailSends == 0 {
		t.Fatalf("remaining bytes never transferred: chunk requests at offsets %v", offsets)
	}

	// The assembled blob must be byte-perfect before it is staged under keyed staging.
	changes, err := o.database.GetPendingChanges(o.project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	stagedKey := ""
	for _, change := range changes {
		if change.TargetPath == "renamed.mp4" {
			stagedKey = change.StagedKey
			break
		}
	}
	if stagedKey == "" {
		t.Fatal("pending change has no staged_key")
	}
	staged, err := stagedFile(o.project.ID, o.projDir, o.handler.StorageRoot, o.handler.TempDir, o.collabID, "renamed.mp4", stagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch after resume (%d bytes vs %d)", len(got), len(content))
	}
	if changes[0].Action != "move" || changes[0].SourcePath != "oldname.mp4" {
		t.Fatalf("pending change is not the move: %+v", changes[0])
	}
}

// TestLargeMoveChunkedViaBridge is the bridge-flavoured D-22 move: once the
// chunked route is connected on the bridge target, an oversized rename streams
// through init/chunk/complete instead of hitting the 64 MiB multipart guard.
// The real SyncHandler behind AuthMiddleware answers the capability probe, so
// the guard is lifted for the move and no multipart body is ever assembled.
func TestLargeMoveChunkedViaBridge(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)
	content := bytes.Repeat([]byte("M"), 3000)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "renamed.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	pre := &sync.Manifest{"oldname.mp4": {Hash: shaHex(content), Size: int64(len(content))}}
	c, rp := o.addCollaboratorClient(t, localDir, pre)
	// Force the bridge path: PushChanges delegates to BridgePush, whose guard
	// is now conditioned on the connected chunked route.
	if err := o.database.SetRemoteProjectBridge(int64(rp.ID), true, "inst-c"); err != nil {
		t.Fatal(err)
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	n, err := c.PushChanges(rp)
	if err != nil {
		t.Fatalf("bridge move push failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 move via chunks, got %d", n)
	}
	push, init, complete, _ := o.counters()
	if init == 0 || complete == 0 || push != 0 {
		t.Fatalf("bridge move must use chunks only: init=%d complete=%d push=%d", init, complete, push)
	}
	// Staged under keyed staging (24.3-05), resolved via staged_key.
	changes, err := o.database.GetPendingChanges(o.project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	stagedKey := ""
	for _, change := range changes {
		if change.TargetPath == "renamed.mp4" {
			stagedKey = change.StagedKey
			break
		}
	}
	if stagedKey == "" {
		t.Fatal("pending change has no staged_key")
	}
	staged, err := stagedFile(o.project.ID, o.projDir, o.handler.StorageRoot, o.handler.TempDir, o.collabID, "renamed.mp4", stagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("staged bridge move missing or wrong: %v (%d bytes)", err, len(got))
	}
	if changes[0].Action != "move" || changes[0].SourcePath != "oldname.mp4" {
		t.Fatalf("expected one move change with source oldname.mp4, got %+v", changes)
	}
}

// TestPushFiveThousandEntryDelta drives a push in which a folder of five
// thousand small files has been renamed. The delta must produce five thousand
// move operations (no uploads), cross the network via the chunked protocol
// (one init+complete per move), and leave the owner with five thousand pending
// changes. This is the tracer slice for the five-thousand-entry claim: the
// scale is about entries, not bytes, so every file is a few bytes with distinct
// content to force five thousand genuine move ops and keep the total well below
// the body ceiling.
const fiveThousandEntries = 5000

// requireScaleEntries gates the five-thousand-entry scale tests behind
// ESPEJOSYNC_SCALE_ENTRIES (default off). Every entry crosses as one chunked
// move — an init plus a complete — so a single run is ten thousand sequential
// HTTP round trips on top of ten thousand filesystem operations, plus five
// thousand rows of pending-change bookkeeping on the owner. Measured on
// windows-latest that overruns Go's default 600s per-package timeout, which
// aborts the whole internal/server binary with a goroutine dump rather than a
// failure, and it also overruns CI's 15-minute job budget in ci.yml.
//
// This is the same tradeoff the >1GB WebDAV round trip already makes behind
// ESPEJOSYNC_WEBDAV_E2E_MB: expensive coverage that must not run on every push,
// but that must remain runnable. Run it with ESPEJOSYNC_SCALE_ENTRIES=1.
func requireScaleEntries(t *testing.T) {
	t.Helper()
	if os.Getenv("ESPEJOSYNC_SCALE_ENTRIES") == "" {
		t.Skip("skipping five-thousand-entry scale test: set ESPEJOSYNC_SCALE_ENTRIES=1")
	}
}

func TestPushFiveThousandEntryDelta(t *testing.T) {
	requireScaleEntries(t)
	o := newMoveLargeOwner(t)

	// Build a folder of 5000 small files with distinct contents.
	// Use slash paths consistently because ComputeManifest produces slash paths.
	localDir := filepath.Join(t.TempDir(), "local")
	oldFolder := filepath.Join(localDir, "footage_v1")
	if err := os.MkdirAll(oldFolder, 0o755); err != nil {
		t.Fatal(err)
	}

	// Pre-populate with the old folder structure so the first push
	// establishes the baseline (outgoing manifest records old paths).
	preManifest := sync.Manifest{}
	for i := 0; i < fiveThousandEntries; i++ {
		rel := fmt.Sprintf("footage_v1/clip_%05d.bin", i)
		content := []byte(fmt.Sprintf("payload-%05d", i))
		absPath := filepath.Join(localDir, filepath.FromSlash(rel))
		if err := os.WriteFile(absPath, content, 0o644); err != nil {
			t.Fatal(err)
		}
		preManifest[rel] = sync.FileMeta{Hash: shaHex(content), Size: int64(len(content))}
	}

	// First push: baseline — owner receives the folder at footage_v1/.
	// The outgoing manifest is set to preManifest, so delta should be empty.
	c, rp := o.addCollaboratorClient(t, localDir, &preManifest)
	if n, err := c.PushChanges(rp); err != nil || n != 0 {
		t.Fatalf("baseline push expected 0 ops, got %d ops, err %v", n, err)
	}

	// Now rename the folder on the collaborator side: move all files to footage_v2/.
	// We do this by creating new files at the new paths and removing the old ones.
	// The outgoing manifest still has the old paths, so the delta will be moves.
	postManifest := sync.Manifest{}
	for i := 0; i < fiveThousandEntries; i++ {
		oldRel := fmt.Sprintf("footage_v1/clip_%05d.bin", i)
		newRel := fmt.Sprintf("footage_v2/clip_%05d.bin", i)
		content := []byte(fmt.Sprintf("payload-%05d", i))
		// Remove old file
		os.Remove(filepath.Join(localDir, filepath.FromSlash(oldRel)))
		// Write new file
		newAbs := filepath.Join(localDir, filepath.FromSlash(newRel))
		if err := os.MkdirAll(filepath.Dir(newAbs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(newAbs, content, 0o644); err != nil {
			t.Fatal(err)
		}
		postManifest[newRel] = sync.FileMeta{Hash: shaHex(content), Size: int64(len(content))}
	}

	// Verify the delta computation produces exactly 5000 moves locally.
	ops := sync.ComputeDelta(postManifest, preManifest)
	if len(ops) != fiveThousandEntries {
		t.Fatalf("expected %d ops from ComputeDelta, got %d: %v", fiveThousandEntries, len(ops), ops)
	}
	moveCount := 0
	for _, op := range ops {
		if op.Type != "move" {
			t.Fatalf("expected all moves, got %+v", op)
		}
		moveCount++
	}
	if moveCount != fiveThousandEntries {
		t.Fatalf("expected %d moves, got %d", fiveThousandEntries, moveCount)
	}

	// Second push: the renamed folder crosses to the owner.
	// Measure wall-clock duration and assert the chunked protocol was used.
	start := time.Now()
	n, err := c.PushChanges(rp)
	duration := time.Since(start)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if n != fiveThousandEntries {
		t.Fatalf("expected %d ops pushed, got %d", fiveThousandEntries, n)
	}

	pushCalls, initCalls, completeCalls, _ := o.counters()
	t.Logf("PushFiveThousandEntryDelta: duration=%v pushCalls=%d initCalls=%d completeCalls=%d",
		duration, pushCalls, initCalls, completeCalls)

	// The 5000 entries must travel via the chunked protocol (one init+complete
	// per move), so pushCalls == 0, initCalls == completeCalls == 5000.
	if pushCalls != 0 {
		t.Fatalf("expected 0 multipart push requests (all moves use chunked protocol), got %d", pushCalls)
	}
	if initCalls != fiveThousandEntries {
		t.Fatalf("expected %d chunk init calls (one per move), got %d", fiveThousandEntries, initCalls)
	}
	if completeCalls != fiveThousandEntries {
		t.Fatalf("expected %d chunk complete calls (one per move), got %d", fiveThousandEntries, completeCalls)
	}

	// Owner must have 5000 pending changes.
	changes, err := o.database.GetPendingChanges(o.project.ID)
	if err != nil {
		t.Fatalf("GetPendingChanges failed: %v", err)
	}
	if len(changes) != fiveThousandEntries {
		t.Fatalf("expected %d pending changes, got %d", fiveThousandEntries, len(changes))
	}
	for _, ch := range changes {
		if ch.Action != "move" {
			t.Fatalf("expected all pending changes to be moves, got %+v", ch)
		}
		if ch.SourcePath == "" || ch.TargetPath == "" {
			t.Fatalf("move pending change missing source/target: %+v", ch)
		}
	}

	t.Logf("SUCCESS: 5000 moves in one exchange, duration=%v", duration)
}

// TestAutoSyncDownloadSpecialChars verifies that auto-sync download works
// correctly with filenames containing special characters (parentheses, spaces,
// brackets, hyphens) that are valid on Windows but can cause path issues.
// This is the tracer test for plan 22-18 (R22-08).
func TestAutoSyncDownloadSpecialChars(t *testing.T) {
	// Use the same test infrastructure as the large move tests
	o := newMoveLargeOwner(t)

	// Create a file with special characters in the name
	specialName := "Test (File) - Name [1].m4a"
	content := []byte("special-chars-content")

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Owner has the file in their project tree
	ownerPath := filepath.Join(o.projDir, specialName)
	if err := os.MkdirAll(filepath.Dir(ownerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ownerPath, content, 0o644); err != nil {
		t.Fatal(err)
	}

	// Set up manifests: owner has the file (in filesystem), collaborator doesn't (yet)
	emptyManifest := &sync.Manifest{}

	// Owner approves the path for unattended delivery, so it lands without review.
	o.markAutoSync(t, specialName)
	// Use emptyManifest as outgoing (for push) and empty as last (for pull since)
	c, rp := o.addCollaboratorClient(t, localDir, emptyManifest)
	// Set LastManifest to empty string so the pull skips the fast path and computes delta from empty to owner's current state
	if err := o.database.SetRemoteProjectManifests(int64(rp.ID), "", emptyManifest.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Perform the pull - this triggers auto-sync download
	n, err := c.PullChanges(rp, o.collabID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 op applied, got %d", n)
	}

	// Verify the file was downloaded correctly with the special characters intact
	downloadedPath := filepath.Join(localDir, specialName)
	got, err := os.ReadFile(downloadedPath)
	if err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("downloaded content mismatch: got %q want %q", string(got), string(content))
	}

	t.Logf("SUCCESS: auto-sync download with special chars '%s' works", specialName)
}
