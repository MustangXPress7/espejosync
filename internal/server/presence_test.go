package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Presence and transfer-event coverage for plan 22-03 (R22-03 presence per
// D-19, R22-02 transfer events). Presence derives exclusively from real sync
// activity: last_seen_at moves only when bytes actually moved.

// --- Task 1: presence (D-19) ---

// TestPresencePushStampsLastSeen is the tracer slice: one real push, one
// timestamp, all the way from the network round trip to the payload the
// browser reads. It also proves the negative half of the spoofing threat: a
// request body carrying a last-seen value never reaches the column.
func TestPresencePushStampsLastSeen(t *testing.T) {
	o := newMoveLargeOwner(t)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("presencia"), 0o644); err != nil {
		t.Fatal(err)
	}

	c, rp := o.addCollaboratorClient(t, localDir, nil)
	if rp.LastSeenAt != nil {
		t.Fatalf("never-synced remote project must read with no last-seen value, got %v", rp.LastSeenAt)
	}

	// A push whose multipart carries a last-seen value must not plant it:
	// no handler decodes a presence value from a request.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(o.project.ID, 10))
	mw.WriteField("instance_id", "instA")
	mw.WriteField("instance_name", "PC-Collab")
	mw.WriteField("last_seen_at", "1999-01-01 00:00:00")
	ops := []sync.Op{{Type: "upload", Path: "spoof.txt", Size: 6}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", sync.Manifest{"spoof.txt": {Hash: "x", Size: 6}}.Marshal())
	part, _ := mw.CreateFormFile("spoof.txt", "spoof.txt")
	part.Write([]byte("spoof!"))
	mw.Close()
	spoofReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	spoofReq.Header.Set("Content-Type", mw.FormDataContentType())
	spoofReq = spoofReq.WithContext(context.WithValue(spoofReq.Context(), UserIDKey, o.collabID))
	rec := httptest.NewRecorder()
	o.handler.ServeHTTP(rec, spoofReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("spoof push failed: %d %s", rec.Code, rec.Body.String())
	}
	if after, err := o.database.GetRemoteProjectByID(int64(rp.ID)); err != nil || after.LastSeenAt != nil {
		t.Fatalf("a remote-supplied last-seen value reached the column: %+v (%v)", after, err)
	}

	// The real exchange: a push to the live owner stamps a recent local time.
	if n, err := c.PushChanges(rp); err != nil || n != 1 {
		t.Fatalf("push failed: %d ops, err %v", n, err)
	}
	byID, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if byID.LastSeenAt == nil {
		t.Fatal("successful push must stamp last_seen_at")
	}
	if since := time.Since(*byID.LastSeenAt); since < 0 || since > time.Minute {
		t.Fatalf("last_seen_at not recent: %v (age %v)", byID.LastSeenAt, since)
	}

	// All four remote-project read paths return the same value for the row.
	byURL, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	byProj, err := o.database.GetRemoteProjectByProjectID(o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := o.database.ListRemoteProjects()
	if err != nil || len(list) == 0 {
		t.Fatalf("list remote projects failed: %v (%d rows)", err, len(list))
	}
	for name, got := range map[string]*time.Time{
		"GetRemoteProject":            byURL.LastSeenAt,
		"GetRemoteProjectByProjectID": byProj.LastSeenAt,
		"ListRemoteProjects":          list[0].LastSeenAt,
	} {
		if got == nil || !got.Equal(*byID.LastSeenAt) {
			t.Fatalf("%s disagrees with GetRemoteProjectByID: %v vs %v", name, got, byID.LastSeenAt)
		}
	}

	// The value rides the existing remote-project payload — no new endpoint.
	payload, err := json.Marshal(byID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"last_seen_at"`) {
		t.Fatalf("remote-project JSON payload lacks last_seen_at: %s", payload)
	}
}

// TestPresenceLargeFilePushStampsLastSeen covers the per-large-file stamp
// site: a file above the threshold completes through the chunk protocol and
// the outgoing manifest write-back stamps presence without waiting for the
// rest of the batch.
func TestPresenceLargeFilePushStampsLastSeen(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("L"), 3000)
	if err := os.WriteFile(filepath.Join(localDir, "gran.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	c, rp := o.addCollaboratorClient(t, localDir, nil)
	if n, err := c.PushChanges(rp); err != nil || n != 1 {
		t.Fatalf("large-file push failed: %d ops, err %v", n, err)
	}
	after, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if after.LastSeenAt == nil {
		t.Fatal("completed chunked upload must stamp last_seen_at")
	}
	if since := time.Since(*after.LastSeenAt); since < 0 || since > time.Minute {
		t.Fatalf("last_seen_at not recent: %v (age %v)", after.LastSeenAt, since)
	}
}

// TestPresenceNoNetworkOperationKeepsStamp is the negative tracer: an
// operation that performs no network request must leave the timestamp
// untouched. AcceptIncomingChanges applies already-downloaded inbox files
// locally and writes the outgoing manifest — with the owner offline it must
// still succeed and must not move presence.
func TestPresenceNoNetworkOperationKeepsStamp(t *testing.T) {
	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("presencia"), 0o644); err != nil {
		t.Fatal(err)
	}

	c, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := c.PushChanges(rp); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	stamped, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil || stamped.LastSeenAt == nil {
		t.Fatalf("push did not stamp presence: %+v (%v)", stamped, err)
	}

	// Stage an incoming change exactly as a reviewed pull would have.
	inbox := filepath.Join(localDir, ".espejosync", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "nuevo.txt"), []byte("nuevo"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := o.database.CreateIncomingChange(int64(rp.ID), "upload", "nuevo.txt", "", 5, 1, "hash")
	if err != nil {
		t.Fatal(err)
	}

	// Kill the owner so any accidental network probe fails loudly.
	o.server.Close()

	if n, err := c.AcceptIncomingChanges(rp, []int64{id}, "overwrite"); err != nil || n != 1 {
		t.Fatalf("local-only accept failed with the owner offline: %d ops, err %v", n, err)
	}
	after, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if after.LastSeenAt == nil || !after.LastSeenAt.Equal(*stamped.LastSeenAt) {
		t.Fatalf("no-network operation moved presence: %v -> %v", stamped.LastSeenAt, after.LastSeenAt)
	}
}

// TestPresenceFailedTransferKeepsStamp proves a transfer that errors never
// advances the timestamp: a push to an unreachable address fails and leaves
// last_seen_at exactly as it was.
func TestPresenceFailedTransferKeepsStamp(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("presencia"), 0o644); err != nil {
		t.Fatal(err)
	}

	dead := "http://127.0.0.1:1" // nothing listens: connection refused
	if err := d.AddRemoteProject(dead, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(dead, 42)
	if err != nil {
		t.Fatal(err)
	}
	if rp.LastSeenAt != nil {
		t.Fatalf("never-synced remote project must read with no last-seen value, got %v", rp.LastSeenAt)
	}

	c := &SyncClient{Database: d}
	if _, err := c.PushChanges(rp); err == nil {
		t.Fatal("push to an unreachable address must fail")
	}
	after, err := d.GetRemoteProjectByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if after.LastSeenAt != nil {
		t.Fatalf("failed transfer advanced presence: %v", after.LastSeenAt)
	}
}

// TestPresencePullStampsLastSeen covers both pull stamp sites: the reviewed
// branch (default) and the auto-apply branch each write back the owner
// manifest after a successful exchange, and each must stamp presence.
func TestPresencePullStampsLastSeen(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create collaborator user for acting principal
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	ownerTree := map[string]string{"new.txt": "nuevo"}
	var pullOps []sync.Op
	// autoSyncPaths is the owner's per-resource approval list, which is what
	// decides whether a path lands unattended (22.6 — the per-project
	// auto_apply toggle is retired).
	var autoSyncPaths []string
	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		m := sync.Manifest{}
		for path, content := range ownerTree {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": m.Marshal(), "ops": pullOps, "auto_sync_paths": autoSyncPaths,
		})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}

	// Reviewed mode (default): files staged into the inbox, then the
	// manifest write-back stamps presence.
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	pullOps = []sync.Op{{Type: "upload", Path: "new.txt", Size: 5}}
	if n, err := c.PullChanges(rp, collab.ID); err != nil || n != 1 {
		t.Fatalf("reviewed pull failed: %d ops, err %v", n, err)
	}
	after, err := d.GetRemoteProjectByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if after.LastSeenAt == nil {
		t.Fatal("successful reviewed pull must stamp last_seen_at")
	}
	if since := time.Since(*after.LastSeenAt); since < 0 || since > time.Minute {
		t.Fatalf("last_seen_at not recent: %v (age %v)", after.LastSeenAt, since)
	}

	// Owner-approved path: applied directly, same stamp rule.
	autoSyncPaths = []string{"auto.txt"}
	ownerTree["auto.txt"] = "directo"
	pullOps = []sync.Op{{Type: "upload", Path: "auto.txt", Size: 7}}
	rp, err = d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.PullChanges(rp, collab.ID); err != nil || n != 1 {
		t.Fatalf("owner-approved pull failed: %d ops, err %v", n, err)
	}
	after, err = d.GetRemoteProjectByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if after.LastSeenAt == nil {
		t.Fatal("a successful unattended pull must stamp last_seen_at")
	}
	if b, err := os.ReadFile(filepath.Join(localDir, "auto.txt")); err != nil || string(b) != "directo" {
		t.Fatalf("an owner-approved path was not placed: %q %v", b, err)
	}
}

// TestPullFiveThousandEntryDelta drives a pull of five thousand entries
// from the owner to the collaborator's disk. The owner's tree has five
// thousand small files of distinct content; the collaborator pulls with
// auto-apply enabled and every file must land at its expected path.
// This test uses the same fiveThousandEntries scale as the push test, and the
// same requireScaleEntries gate.
func TestPullFiveThousandEntryDelta(t *testing.T) {
	requireScaleEntries(t)
	const fiveThousandEntries = 5000

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create collaborator user for acting principal
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Build owner tree with 5000 small files of distinct content.
	ownerTree := make(map[string]string)
	for i := 0; i < fiveThousandEntries; i++ {
		name := fmt.Sprintf("clip_%05d.bin", i)
		content := fmt.Sprintf("payload-%05d", i)
		ownerTree[name] = content
	}

	var pullOps []sync.Op
	// Every path is owner-approved for unattended delivery, so the entries
	// land on the tree rather than piling up in the inbox.
	allApproved := []string{}
	for path, content := range ownerTree {
		pullOps = append(pullOps, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
		allApproved = append(allApproved, path)
	}

	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		m := sync.Manifest{}
		for path, content := range ownerTree {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"manifest": m.Marshal(), "ops": pullOps, "auto_sync_paths": allApproved})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}

	start := time.Now()
	n, err := c.PullChanges(rp, collab.ID)
	duration := time.Since(start)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != fiveThousandEntries {
		t.Fatalf("expected %d ops pulled, got %d", fiveThousandEntries, n)
	}

	// Count files on the filesystem — the full set, not a sample.
	entries, err := os.ReadDir(localDir)
	if err != nil {
		t.Fatalf("failed to read local dir: %v", err)
	}
	fileCount := 0
	for _, e := range entries {
		if !e.IsDir() && e.Name() != ".espejosync" {
			fileCount++
		}
	}
	if fileCount != fiveThousandEntries {
		t.Fatalf("expected %d files on disk, got %d", fiveThousandEntries, fileCount)
	}

	// Verify each expected file exists with correct content.
	for i := 0; i < fiveThousandEntries; i++ {
		name := fmt.Sprintf("clip_%05d.bin", i)
		expected := fmt.Sprintf("payload-%05d", i)
		path := filepath.Join(localDir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("missing file %s: %v", name, err)
		}
		if string(b) != expected {
			t.Fatalf("content mismatch for %s: got %q want %q", name, string(b), expected)
		}
	}

	t.Logf("PullFiveThousandEntryDelta: duration=%v ops=%d", duration, n)
}

// --- Task 2: transfer event vocabulary (R22-02 / D-12) ---

// transferEventRows returns every activity row with the given action name,
// read through the activity list query the notification widget uses.
func transferEventRows(t *testing.T, d *db.Database, action string) []db.Activity {
	t.Helper()
	rows, err := d.GetActivity(1, 200, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	var out []db.Activity
	for _, a := range rows {
		if a.Action == action {
			out = append(out, a)
		}
	}
	return out
}

// newTransferNode builds the collaborator-side server whose user-triggered
// handlers invoke the real transfer client, sharing the owner fixture's
// database so both sides of the trace are observable in one place.
func newTransferNode(t *testing.T, o *moveLargeOwner) (*Server, int64) {
	t.Helper()
	pusher, err := o.database.CreateUser("pusher", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{database: o.database, syncClient: &SyncClient{Database: o.database}}
	return s, pusher.ID
}

func TestTransferEventsPushLifecycle(t *testing.T) {
	o := newMoveLargeOwner(t)
	s, pusherID := newTransferNode(t, o)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/push?id="+strconv.FormatInt(int64(rp.ID), 10), "", pusherID, "")
	s.handleRemoteProjectPush(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push handler failed: %d %s", rec.Code, rec.Body.String())
	}

	// Exactly one started row, attributed to the pushing principal.
	started := transferEventRows(t, o.database, "sync_push_started")
	if len(started) != 1 {
		t.Fatalf("expected exactly 1 sync_push_started row, got %d", len(started))
	}
	if started[0].UserID != pusherID {
		t.Fatalf("sync_push_started attributed to user %d, want the pushing principal %d", started[0].UserID, pusherID)
	}
	// Exactly one received row, attributed to the pushing principal as the
	// owner's Basic-auth request identified them (never user zero).
	received := transferEventRows(t, o.database, "sync_push_received")
	if len(received) != 1 {
		t.Fatalf("expected exactly 1 sync_push_received row, got %d", len(received))
	}
	if received[0].UserID != o.collabID || received[0].UserID == 0 {
		t.Fatalf("sync_push_received attributed to user %d, want the pushing principal %d", received[0].UserID, o.collabID)
	}
	if failed := transferEventRows(t, o.database, "sync_push_failed"); len(failed) != 0 {
		t.Fatalf("successful push must not leave a failed row, got %d", len(failed))
	}
	// The pre-existing vocabulary is untouched: the plain sync_push row the
	// push path has always written is still there.
	if plain := transferEventRows(t, o.database, "sync_push"); len(plain) == 0 {
		t.Fatal("existing sync_push activity row was removed")
	}
}

func TestTransferEventsPushUnreachable(t *testing.T) {
	o := newMoveLargeOwner(t)
	_ = o // owner fixture unused; the peer is a dead address

	d := o.database
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	dead := "http://127.0.0.1:1"
	if err := d.AddRemoteProject(dead, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}

	pusher, err := d.CreateUser("pusher", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/push?id=1", "", pusher.ID, "")
	s.handleRemoteProjectPush(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatal("push to an unreachable peer must not answer 200")
	}

	// Started-without-received is the signature of a silently dropped
	// transfer: exactly one started and one failed row, no received row.
	started := transferEventRows(t, d, "sync_push_started")
	if len(started) != 1 || started[0].UserID != pusher.ID {
		t.Fatalf("expected 1 sync_push_started row for the pushing principal, got %+v", started)
	}
	failed := transferEventRows(t, d, "sync_push_failed")
	if len(failed) != 1 || failed[0].UserID != pusher.ID {
		t.Fatalf("expected 1 sync_push_failed row for the pushing principal, got %+v", failed)
	}
	if received := transferEventRows(t, d, "sync_push_received"); len(received) != 0 {
		t.Fatalf("failed push must leave no received row, got %d", len(received))
	}
}

func TestTransferEventsPullLifecycle(t *testing.T) {
	o := newMoveLargeOwner(t)
	s, pusherID := newTransferNode(t, o)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(int64(rp.ID), 10), "", pusherID, "")
	s.handleRemoteProjectPull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull handler failed: %d %s", rec.Code, rec.Body.String())
	}

	started := transferEventRows(t, o.database, "sync_pull_started")
	if len(started) != 1 || started[0].UserID != pusherID {
		t.Fatalf("expected 1 sync_pull_started row for the pulling principal, got %+v", started)
	}
	received := transferEventRows(t, o.database, "sync_pull_received")
	if len(received) != 1 {
		t.Fatalf("expected exactly 1 sync_pull_received row, got %d", len(received))
	}
	if received[0].UserID != o.collabID || received[0].UserID == 0 {
		t.Fatalf("sync_pull_received attributed to user %d, want the pulling principal %d", received[0].UserID, o.collabID)
	}
	if failed := transferEventRows(t, o.database, "sync_pull_failed"); len(failed) != 0 {
		t.Fatalf("successful pull must not leave a failed row, got %d", len(failed))
	}
}

func TestTransferEventsPullUnreachable(t *testing.T) {
	o := newMoveLargeOwner(t)
	d := o.database

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dead := "http://127.0.0.1:1"
	if err := d.AddRemoteProject(dead, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}

	pusher, err := d.CreateUser("pusher", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/pull?id=1", "", pusher.ID, "")
	s.handleRemoteProjectPull(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatal("pull from an unreachable peer must not answer 200")
	}

	started := transferEventRows(t, d, "sync_pull_started")
	if len(started) != 1 || started[0].UserID != pusher.ID {
		t.Fatalf("expected 1 sync_pull_started row for the pulling principal, got %+v", started)
	}
	failed := transferEventRows(t, d, "sync_pull_failed")
	if len(failed) != 1 || failed[0].UserID != pusher.ID {
		t.Fatalf("expected 1 sync_pull_failed row for the pulling principal, got %+v", failed)
	}
	if received := transferEventRows(t, d, "sync_pull_received"); len(received) != 0 {
		t.Fatalf("failed pull must leave no received row, got %d", len(received))
	}
}

// TestTransferEventsFiftyOperationsTwoRows pins the per-transfer bound: a
// push carrying fifty operations writes two rows of the new vocabulary, not
// one per operation in the batch.
func TestTransferEventsFiftyOperationsTwoRows(t *testing.T) {
	o := newMoveLargeOwner(t)
	s, pusherID := newTransferNode(t, o)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if err := os.WriteFile(filepath.Join(localDir, fmt.Sprintf("file%02d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/push?id="+strconv.FormatInt(int64(rp.ID), 10), "", pusherID, "")
	s.handleRemoteProjectPush(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push handler failed: %d %s", rec.Code, rec.Body.String())
	}

	total := 0
	for _, action := range []string{"sync_push_started", "sync_push_received", "sync_push_failed", "sync_pull_started", "sync_pull_received", "sync_pull_failed"} {
		total += len(transferEventRows(t, o.database, action))
	}
	if total != 2 {
		t.Fatalf("a 50-operation push produced %d transfer-event rows, want exactly 2 (started + received)", total)
	}
	if len(transferEventRows(t, o.database, "sync_push_started")) != 1 || len(transferEventRows(t, o.database, "sync_push_received")) != 1 {
		t.Fatal("the two rows must be one sync_push_started and one sync_push_received")
	}
}

// TestTransferEventsChunkedReceivedMatchesSmallFile proves the chunked
// completion path emits the same received action as the small-file path: a
// 30 GB file and a 30 KB file are indistinguishable in the trace.
func TestTransferEventsChunkedReceivedMatchesSmallFile(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)
	s, pusherID := newTransferNode(t, o)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "gran.mp4"), bytes.Repeat([]byte("G"), 3000), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)

	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/remote-projects/push?id="+strconv.FormatInt(int64(rp.ID), 10), "", pusherID, "")
	s.handleRemoteProjectPush(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push handler failed: %d %s", rec.Code, rec.Body.String())
	}

	// The file travelled the chunk protocol, never the multipart push, so
	// the received row can only come from the chunked completion path.
	pushCalls, _, completeCalls, _ := o.counters()
	if pushCalls != 0 || completeCalls == 0 {
		t.Fatalf("expected the chunked path (complete=%d, multipart push=%d)", completeCalls, pushCalls)
	}
	received := transferEventRows(t, o.database, "sync_push_received")
	if len(received) != 1 {
		t.Fatalf("expected exactly 1 sync_push_received row from the chunked path, got %d", len(received))
	}
	if received[0].UserID != o.collabID || received[0].UserID == 0 {
		t.Fatalf("chunked sync_push_received attributed to user %d, want the pushing principal %d", received[0].UserID, o.collabID)
	}
	if received[0].Details == "" {
		t.Fatal("received row must carry readable details")
	}
	if started := transferEventRows(t, o.database, "sync_push_started"); len(started) != 1 {
		t.Fatalf("expected 1 sync_push_started row, got %d", len(started))
	}
}

// TestPresenceOldDatabaseOpensClean is the migration check: a database from
// the previous version (no last_seen_at column, version marker 11) reopens,
// migrates, and reads remote projects with an absent last-seen value rather
// than an error.
func TestPresenceOldDatabaseOpensClean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	d, err := db.New(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner:1", "proj", 7, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	// Capture the converged version: the test rewinds exactly one step below
	// it, so later migrations appended on top do not break the fixture.
	full := d.SchemaVersion()
	if v := full; v < 12 {
		t.Fatalf("expected schema >= 12 after adding the presence column, got %d", v)
	}
	d.Close()

	// Rewind to the previous version's shape: drop the column and set the
	// version marker to 11 — one step below the migration that adds the
	// presence column (migration 12) — exactly what an old binary leaves on
	// disk. The convergence expectation stays relative so migrations
	// appended after 12 do not break this fixture.
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`ALTER TABLE remote_projects DROP COLUMN last_seen_at`); err != nil {
		t.Fatalf("drop column (fixture setup): %v", err)
	}
	if _, err := raw.Exec(`PRAGMA user_version = 11`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	d2, err := db.New(path)
	if err != nil {
		t.Fatalf("old database must reopen cleanly: %v", err)
	}
	defer d2.Close()
	if v := d2.SchemaVersion(); v != full {
		t.Fatalf("migration must converge to %d, got %d", full, v)
	}
	rp, err := d2.GetRemoteProjectByID(1)
	if err != nil {
		t.Fatalf("remote-project read path failed on migrated database: %v", err)
	}
	if rp.LastSeenAt != nil {
		t.Fatalf("row that never synced must read with no last-seen value, got %v", rp.LastSeenAt)
	}
}

// --- Task 1: auto-sync activity attribution (plan 22-08) ---

// TestAutoSyncActivityAttributed is the tracer slice: one auto-sync delivery,
// recorded against the person whose request caused it, and visible in the feed.
func TestAutoSyncActivityAttributed(t *testing.T) {
	o := newMoveLargeOwner(t)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Create a file the owner will mark for auto-sync (on the OWNER's project directory)
	if err := os.WriteFile(filepath.Join(o.projDir, "auto.txt"), []byte("auto content"), 0o644); err != nil {
		t.Fatal(err)
	}

	c, rp := o.addCollaboratorClient(t, localDir, nil)

	// Mark the path as auto-sync on the owner side
	if err := o.database.MarkPersistentWithKind(o.project.ID, "auto.txt", "auto_sync", true, o.ownerID); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}

	// Pull with auto-sync paths - this should write an activity record attributed to the pulling principal
	n, err := c.PullChanges(rp, o.collabID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	t.Logf("PullChanges returned n=%d, err=%v", n, err)
	// In reviewed mode, n is the number of staged (non-auto-sync) ops.
	// Since we only have an auto-sync op, n should be 0.
	// The auto-sync op is applied but not counted in the return value.

	// Verify the file was applied to the collaborator's local directory
	if b, err := os.ReadFile(filepath.Join(localDir, "auto.txt")); err != nil || string(b) != "auto content" {
		t.Fatalf("auto-sync file not applied correctly: %q %v", b, err)
	}

	// Check the activity feed returns the auto_sync_applied record attributed to the collaborator
	rows, err := o.database.GetActivity(o.collabID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}

	var found bool
	for _, a := range rows {
		if a.Action == "auto_sync_applied" && a.UserID == o.collabID {
			found = true
			if a.Path != "auto.txt" {
				t.Fatalf("auto_sync_applied path mismatch: got %q, want auto.txt", a.Path)
			}
			// Verify it has the Spanish details text
			if !strings.Contains(a.Details, "Aplicado automaticamente") {
				t.Fatalf("auto_sync_applied details missing Spanish text: %q", a.Details)
			}
			break
		}
	}
	if !found {
		t.Fatal("auto_sync_applied record not found in feed for the pulling principal")
	}
}

// TestAutoSyncActivityZeroPrincipalSkipped asserts that a pull handed a zero
// principal writes no activity row and logs a warning.
func TestAutoSyncActivityZeroPrincipalSkipped(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "auto.txt"), []byte("auto content"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set up owner server
	ownerTree := map[string]string{"auto.txt": "auto content"}
	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		m := sync.Manifest{}
		for path, content := range ownerTree {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"manifest": m.Marshal(), "ops": []sync.Op{{Type: "upload", Path: "auto.txt", Size: int64(len("auto content"))}}, "auto_sync_paths": []string{"auto.txt"}})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkPersistentWithKind(42, "auto.txt", "auto_sync", true, 1); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}

	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	// Call PullChanges with zero principal - this should skip the activity write
	c := &SyncClient{Database: d}
	_, err = c.PullChanges(rp, 0)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	// Check activity - with zero principal it should write no auto_sync_applied row
	rows, err := d.GetActivity(1, 50, 0) // user 1 is arbitrary
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}

	// With zero principal, no auto_sync_applied record should be written
	for _, a := range rows {
		if a.Action == "auto_sync_applied" {
			t.Fatal("auto_sync_applied record should not be written with zero principal")
		}
	}
}

// TestAutoSyncOneFailureWritesSyncPullFailed is the loop-driven failure case
// for autoSyncOne (24.15-02): a background pull whose owner is unreachable
// must leave exactly one durable sync_pull_failed row, attributed via
// eventPrincipal to the share credential owner (no operator is seeded here,
// so resolveAutoSyncPrincipal yields 0 and the credential owner wins), with
// the Spanish handler prefix. Before 24.15-02 this branch only backed off
// and logged, so the row was missing and the panel fell back to the generic
// cause.
func TestAutoSyncOneFailureWritesSyncPullFailed(t *testing.T) {
	o := newMoveLargeOwner(t)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	c, rp := o.addCollaboratorClient(t, localDir, nil)

	// Owner unreachable: the loop-driven PullChanges must fail.
	o.server.Close()

	c.autoSyncOne(context.Background(), int64(rp.ID))

	if !c.autoSyncBackingOff(int64(rp.ID)) {
		t.Fatal("autoSyncOne failure must keep the auto-sync backoff applied")
	}

	failed := transferEventRows(t, o.database, "sync_pull_failed")
	if len(failed) != 1 {
		t.Fatalf("expected exactly 1 sync_pull_failed row after autoSyncOne failure, got %d: %+v", len(failed), failed)
	}
	row := failed[0]
	if row.UserID != o.collabID {
		t.Fatalf("sync_pull_failed attributed to user %d, want the credential owner %d (eventPrincipal)", row.UserID, o.collabID)
	}
	if row.Path != rp.ProjectName {
		t.Fatalf("sync_pull_failed path = %q, want project name %q", row.Path, rp.ProjectName)
	}
	if !strings.Contains(row.Details, "Descarga de cambios fallida: ") {
		t.Fatalf("sync_pull_failed details missing Spanish prefix: %q", row.Details)
	}

	// The row must also be visible to the attributed collaborator's feed.
	feed, err := o.database.GetActivity(o.collabID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	visible := 0
	for _, a := range feed {
		if a.Action == "sync_pull_failed" {
			visible++
		}
	}
	if visible != 1 {
		t.Fatalf("expected the sync_pull_failed row visible exactly once to the collaborator, got %d", visible)
	}
}

// TestBridgeMirrorActivityOwner drives a real mirror pull and asserts the
// record is returned by the feed against the local project owner, not merely
// that a row exists.
func TestBridgeMirrorActivityOwner(t *testing.T) {
	// ---- Owner (O) ----
	od := newTestDB(t)
	t.Cleanup(func() { od.Close() })
	owner, _ := od.CreateUser("owner", "pw", "admin", 0)
	bridgeu, _ := od.CreateUser("bridgeu", "pw", "user", 0)
	ownDir := filepath.Join(t.TempDir(), "owner-proj")
	if err := os.MkdirAll(ownDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj, _ := od.CreateProject("proj", "", ownDir, owner.ID)
	od.AddProjectMember(proj.ID, bridgeu.ID, "/", "rw")
	od.SetProjectBridgeNode(proj.ID, bridgeu.ID)
	if err := os.WriteFile(filepath.Join(ownDir, "auto.txt"), []byte("owner auto"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Mark for auto-sync
	if err := od.MarkPersistentWithKind(proj.ID, "auto.txt", "auto_sync", true, owner.ID); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}
	// Create owner server with sync handler
	osrv := &Server{
		database: od,
		sync:     &SyncHandler{Database: od, StorageRoot: filepath.Dir(ownDir)},
	}
	omux := http.NewServeMux()
	auth := AuthMiddleware(od)
	omux.Handle("/api/sync/", auth(osrv.sync))
	oHTTP := httptest.NewServer(omux)
	t.Cleanup(oHTTP.Close)

	// ---- Bridge (B) ----
	bd := newTestDB(t)
	t.Cleanup(func() { bd.Close() })
	badmin, _ := bd.CreateUser("bridgeadmin", "pw", "admin", 0)
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	if err := os.MkdirAll(mirrorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mirror, _ := bd.CreateProject("mirror", "", mirrorDir, badmin.ID)
	// Bridge DB needs the bridge user to exist for auth
	bridgeUser, _ := bd.CreateUser("bridgeu", "pw", "user", 0)
	bd.AddProjectMember(mirror.ID, bridgeUser.ID, "/", "rw")
	bd.SetProjectBridgeNode(mirror.ID, badmin.ID)

	bHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Bridge doesn't need full handler for this test - we only test pullBridgeMirrors
		// which runs on the bridge's SyncClient, not via HTTP
		http.Error(w, "not implemented", http.StatusNotImplemented)
	}))
	t.Cleanup(bHTTP.Close)

	// Bridge registers remote project pointing to owner
	bd.AddRemoteProject(oHTTP.URL, "proj", proj.ID, "/", "rw", "bridgeu", "pw", "", 0)
	rps, _ := bd.ListRemoteProjects()
	if len(rps) == 0 {
		t.Fatal("no remote project on bridge")
	}
	cB := &SyncClient{Database: bd}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), mirror.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}
	if err := bd.UpdateRemoteProjectLocalPath(int64(rps[0].ID), mirrorDir); err != nil {
		t.Fatalf("set mirror local path: %v", err)
	}

	// Seed the mirror from the owner
	cB.pullBridgeMirrors()

	// Verify the mirror has the auto-synced file
	if b, err := os.ReadFile(filepath.Join(mirrorDir, "auto.txt")); err != nil || string(b) != "owner auto" {
		t.Fatalf("mirror missing auto.txt after seed: %q %v", b, err)
	}

	// Check the activity feed on the MIRROR's database for the auto_sync_applied record
	// The record should be attributed to the MIRROR's project owner (badmin)
	rows, err := bd.GetActivity(badmin.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}

	var found bool
	for _, a := range rows {
		if a.Action == "auto_sync_applied" && a.UserID == badmin.ID {
			found = true
			if a.Path != "auto.txt" {
				t.Fatalf("bridge auto_sync_applied path mismatch: got %q, want auto.txt", a.Path)
			}
			break
		}
	}
	if !found {
		t.Fatal("bridge mirror auto_sync_applied record not found in feed for the mirror project owner")
	}
}

// TestBridgeMirrorFailureWritesSyncPullFailed is the loop-driven failure
// case for pullBridgeMirrors (24.15-02): a bridge mirror whose owner is
// unreachable must leave exactly one durable sync_pull_failed row on the
// bridge node, attributed via eventPrincipal to the local mirror project's
// owner (actingPrincipal), with the Spanish handler prefix. Before
// 24.15-02 this branch only logged, so the row was missing and the panel
// fell back to the generic cause.
func TestBridgeMirrorFailureWritesSyncPullFailed(t *testing.T) {
	// ---- Owner (O) ----
	od := newTestDB(t)
	t.Cleanup(func() { od.Close() })
	owner, _ := od.CreateUser("owner", "pw", "admin", 0)
	bridgeu, _ := od.CreateUser("bridgeu", "pw", "user", 0)
	ownDir := filepath.Join(t.TempDir(), "owner-proj")
	if err := os.MkdirAll(ownDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj, _ := od.CreateProject("proj", "", ownDir, owner.ID)
	od.AddProjectMember(proj.ID, bridgeu.ID, "/", "rw")
	od.SetProjectBridgeNode(proj.ID, bridgeu.ID)
	if err := os.WriteFile(filepath.Join(ownDir, "auto.txt"), []byte("owner auto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := od.MarkPersistentWithKind(proj.ID, "auto.txt", "auto_sync", true, owner.ID); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}
	osrv := &Server{
		database: od,
		sync:     &SyncHandler{Database: od, StorageRoot: filepath.Dir(ownDir)},
	}
	omux := http.NewServeMux()
	auth := AuthMiddleware(od)
	omux.Handle("/api/sync/", auth(osrv.sync))
	oHTTP := httptest.NewServer(omux)
	t.Cleanup(oHTTP.Close)

	// ---- Bridge (B) ----
	bd := newTestDB(t)
	t.Cleanup(func() { bd.Close() })
	badmin, _ := bd.CreateUser("bridgeadmin", "pw", "admin", 0)
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	if err := os.MkdirAll(mirrorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mirror, _ := bd.CreateProject("mirror", "", mirrorDir, badmin.ID)
	bridgeUser, _ := bd.CreateUser("bridgeu", "pw", "user", 0)
	bd.AddProjectMember(mirror.ID, bridgeUser.ID, "/", "rw")
	bd.SetProjectBridgeNode(mirror.ID, badmin.ID)

	if err := bd.AddRemoteProject(oHTTP.URL, "proj", proj.ID, "/", "rw", "bridgeu", "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, _ := bd.ListRemoteProjects()
	if len(rps) == 0 {
		t.Fatal("no remote project on bridge")
	}
	cB := &SyncClient{Database: bd}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), mirror.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}
	if err := bd.UpdateRemoteProjectLocalPath(int64(rps[0].ID), mirrorDir); err != nil {
		t.Fatalf("set mirror local path: %v", err)
	}

	// Owner unreachable: the loop-driven PullChanges must fail.
	oHTTP.Close()

	cB.pullBridgeMirrors()

	rows, err := bd.GetActivity(badmin.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	var failed []db.Activity
	for _, a := range rows {
		if a.Action == "sync_pull_failed" {
			failed = append(failed, a)
		}
	}
	if len(failed) != 1 {
		t.Fatalf("expected exactly 1 sync_pull_failed row after pullBridgeMirrors failure, got %d: %+v", len(failed), failed)
	}
	row := failed[0]
	if row.UserID != badmin.ID {
		t.Fatalf("sync_pull_failed attributed to user %d, want the mirror project owner %d (eventPrincipal)", row.UserID, badmin.ID)
	}
	if row.Path != "proj" {
		t.Fatalf("sync_pull_failed path = %q, want %q", row.Path, "proj")
	}
	if !strings.Contains(row.Details, "Descarga de cambios fallida: ") {
		t.Fatalf("sync_pull_failed details missing Spanish prefix: %q", row.Details)
	}
}


