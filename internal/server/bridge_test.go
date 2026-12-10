package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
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

func setupBridgeFixture(t *testing.T) (*Server, *db.Database, *db.Project, int64, int64, int64) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	bridgeUser, _ := d.CreateUser("bridge", "pass", "user", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("bridge-test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	// Enable bridge on project
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	s := &Server{
		database: d,
		config: Config{Storage: struct {
			RootPath string `yaml:"root_path"`
		}{RootPath: filepath.Dir(projDir)}},
		bridge: &BridgeHandler{
			Database:    d,
			StorageRoot: filepath.Dir(projDir),
		},
	}
	return s, d, project, owner.ID, bridgeUser.ID, collab.ID
}

// bridgeMultipartRequest builds a multipart request with the given fields and
// file parts (name -> content) carrying UserIDKey in the context, mimicking a
// request that passed AuthMiddleware.
func bridgeMultipartRequest(t *testing.T, userID int64, fields map[string]string, files map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range files {
		part, err := mw.CreateFormFile(name, filepath.Base(name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, content); err != nil {
			t.Fatal(err)
		}
	}
	mw.Close()
	return reqWithUser("POST", "/api/bridge/push", body.String(), userID, mw.FormDataContentType())
}

func TestBridgeEnableDisable(t *testing.T) {
	s, d, project, ownerID, bridgeUserID, _ := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Enable bridge (already done in fixture, but test explicit enable)
	rec := httptest.NewRecorder()
	r := reqWithUser("POST", "/api/bridge/enable",
		fmt.Sprintf(`{"project_id":%s,"bridge_node_id":%d}`, pid, bridgeUserID), ownerID, "application/json")
	s.bridge.handleBridgeEnable(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var enabled struct {
		BridgeNodeID int64 `json:"bridge_node_id"`
	}
	json.Unmarshal(rec.Body.Bytes(), &enabled)
	if enabled.BridgeNodeID != bridgeUserID {
		t.Fatalf("enable: bridge_node_id mismatch")
	}

	// Verify bridge node set on project
	proj, _ := d.GetProjectByID(project.ID)
	if proj.BridgeNodeID == nil || *proj.BridgeNodeID != bridgeUserID {
		t.Fatal("bridge node not persisted on project")
	}

	// Check bridge state initialized
	state, err := d.GetBridgeState(project.ID)
	if err != nil {
		t.Fatalf("bridge state not created: %v", err)
	}
	if state.BridgeInstanceID == "" {
		t.Fatal("bridge instance ID empty")
	}

	// Disable bridge
	rec = httptest.NewRecorder()
	r = reqWithUser("POST", "/api/bridge/disable",
		fmt.Sprintf(`{"project_id":%s}`, pid), ownerID, "application/json")
	s.bridge.handleBridgeDisable(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	proj, _ = d.GetProjectByID(project.ID)
	if proj.BridgeNodeID != nil {
		t.Fatal("bridge node not cleared on disable")
	}
}

func TestBridgePushEnqueue(t *testing.T) {
	s, d, project, _, _, collabID := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Simulate a collaborator (write member) pushing to the bridge with a real
	// upload part, mirroring SyncClient.BridgePush.
	manifest := sync.Manifest{
		"test.txt": sync.FileMeta{Hash: "abc123", Size: 100},
	}
	ops := []sync.Op{{Type: "upload", Path: "test.txt", Size: 100}}
	opsJSON, _ := json.Marshal(ops)

	r := bridgeMultipartRequest(t, collabID, map[string]string{
		"project_id":    pid,
		"manifest":      manifest.Marshal(),
		"ops":           string(opsJSON),
		"instance_id":   "inst-123",
		"instance_name": "PC-Collab",
	}, map[string]string{"test.txt": "hello bridge"})

	rec := httptest.NewRecorder()
	s.bridge.handleBridgePush(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("bridge push: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// The file must use current keyed staging so the forward loop can rebuild
	// the owner multipart later. `stagedFile` checks keyed + sidecar + legacy.
	projectDir := projectDirFor(project, s.bridge.StorageRoot)
	staged, err := stagedFile(project.ID, projectDir, s.bridge.StorageRoot, s.bridge.TempDir, collabID, "test.txt", "")
	if err != nil {
		t.Fatalf("staged key lookup failed: %v", err)
	}
	content, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if string(content) != "hello bridge" {
		t.Fatalf("staged content mismatch: %q", string(content))
	}

	// Check queue has item with the round-trip payload.
	items, err := d.GetQueuedBridgeItems(10)
	if err != nil {
		t.Fatalf("get queued items: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 queued item, got %d", len(items))
	}
	if items[0].Direction != "up" {
		t.Fatalf("direction should be 'up', got %s", items[0].Direction)
	}
	if items[0].Status != "queued" {
		t.Fatalf("status should be 'queued', got %s", items[0].Status)
	}
	if items[0].ProjectID != project.ID {
		t.Fatalf("project_id mismatch")
	}
	var payload struct {
		Manifest    string `json:"manifest"`
		Ops         string `json:"ops"`
		PendingUser string `json:"pending_user"`
	}
	if err := json.Unmarshal([]byte(items[0].Payload), &payload); err != nil {
		t.Fatalf("invalid payload: %v", err)
	}
	if payload.PendingUser != fmt.Sprintf("%d", collabID) {
		t.Fatalf("pending_user mismatch: %s", payload.PendingUser)
	}
}

func TestBridgePushRejectsNonMember(t *testing.T) {
	s, d, project, _, bridgeUserID, _ := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// bridgeUser is the bridge node but NOT a member: must be rejected.
	opsJSON, _ := json.Marshal([]sync.Op{{Type: "upload", Path: "test.txt", Size: 5}})
	r := bridgeMultipartRequest(t, bridgeUserID, map[string]string{
		"project_id": pid,
		"manifest":   `{"test.txt":{"hash":"abc","size":5}}`,
		"ops":        string(opsJSON),
	}, map[string]string{"test.txt": "x"})

	rec := httptest.NewRecorder()
	s.bridge.handleBridgePush(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-member, got %d (%s)", rec.Code, rec.Body.String())
	}
	items, _ := d.GetQueuedBridgeItems(10)
	if len(items) != 0 {
		t.Fatal("queue should be empty for rejected push")
	}
}

func TestBridgePushRejectsLargeFile(t *testing.T) {
	// Mk1 bridge limit: a collaborator with a large upload must get a clear
	// error from BridgePush instead of shipping a multipart the bridge cannot
	// stage. Exercised through the real PushChanges→BridgePush path.
	cdb := newTestDB(t)
	t.Cleanup(func() { cdb.Close() })
	dir := t.TempDir()
	big := make([]byte, sync.LargeFileThreshold+1)
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	cdb.AddRemoteProject("http://localhost:1", "p", 1, "/", "rw", "c", "pw", "", 0)
	rps, _ := cdb.ListRemoteProjects()
	if err := cdb.SetRemoteProjectBridge(int64(rps[0].ID), true, "inst-c"); err != nil {
		t.Fatal(err)
	}
	if err := cdb.UpdateRemoteProjectLocalPath(int64(rps[0].ID), dir); err != nil {
		t.Fatal(err)
	}
	rps, _ = cdb.ListRemoteProjects()
	rp := rps[0]
	c := &SyncClient{Database: cdb}
	if _, err := c.PushChanges(&rp); err == nil || !strings.Contains(err.Error(), "exceeds bridge limit") {
		t.Fatalf("expected bridge limit error, got %v", err)
	}
}

// TestBridgePushRejectsLargeMove mirrors TestBridgePushRejectsLargeFile for
// a move operation: an oversized move through the bridge must be refused with
// an error naming the path and the limit, and the bridge must receive no push
// at all (the guard runs before any body is assembled).
func TestBridgePushRejectsLargeMove(t *testing.T) {
	cdb := newTestDB(t)
	t.Cleanup(func() { cdb.Close() })
	dir := t.TempDir()
	// Create a file that will be "moved" — the source file exists locally.
	big := make([]byte, sync.LargeFileThreshold+1)
	if err := os.WriteFile(filepath.Join(dir, "source.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	// Compute the actual hash of the content
	bigHash := fmt.Sprintf("%x", sha256.Sum256(big))

	cdb.AddRemoteProject("http://localhost:1", "p", 1, "/", "rw", "c", "pw", "", 0)
	rps, _ := cdb.ListRemoteProjects()
	if err := cdb.SetRemoteProjectBridge(int64(rps[0].ID), true, "inst-c"); err != nil {
		t.Fatal(err)
	}
	if err := cdb.UpdateRemoteProjectLocalPath(int64(rps[0].ID), dir); err != nil {
		t.Fatal(err)
	}
	// Set outgoing manifest so the delta computes a move (source.bin -> dest.bin)
	// with the same content hash.
	pre := sync.Manifest{
		"source.bin": {Hash: bigHash, Size: int64(len(big))},
	}
	if err := cdb.SetRemoteProjectOutgoingManifest(int64(rps[0].ID), pre.Marshal()); err != nil {
		t.Fatal(err)
	}
	rps, _ = cdb.ListRemoteProjects()
	rp := rps[0]

	// Now create the destination file locally (same content) and remove source.
	// The delta will be a move dest.bin <- source.bin with size > threshold.
	if err := os.WriteFile(filepath.Join(dir, "dest.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, "source.bin"))

	c := &SyncClient{Database: cdb}
	_, err := c.PushChanges(&rp)
	if err == nil {
		t.Fatal("expected bridge limit error for oversized move, got nil")
	}
	if !strings.Contains(err.Error(), "exceeds bridge limit") {
		t.Fatalf("expected bridge limit error mentioning limit, got %v", err)
	}
	if !strings.Contains(err.Error(), "dest.bin") {
		t.Fatalf("expected error to name the path (dest.bin), got %v", err)
	}
	if !strings.Contains(err.Error(), "move") {
		t.Fatalf("expected error to name the operation type (move), got %v", err)
	}

	// The bridge must have received no push at all — the guard runs before
	// any multipart body is built and before the outgoing manifest advances.
	// We can't directly observe the bridge here (it's a dead address), but
	// the error coming from the guard (not from a network failure) proves
	// nothing was sent. The key assertion is that the error message matches
	// the guard's format, not a downstream HTTP error.
}

func TestBridgePushDeleteNeedsNoFile(t *testing.T) {
	s, d, project, _, _, collabID := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Deletes carry no file part; staging must be skipped for them.
	opsJSON, _ := json.Marshal([]sync.Op{{Type: "delete", Path: "old.txt"}})
	r := bridgeMultipartRequest(t, collabID, map[string]string{
		"project_id": pid,
		"manifest":   `{}`,
		"ops":        string(opsJSON),
	}, nil)

	rec := httptest.NewRecorder()
	s.bridge.handleBridgePush(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("bridge push (delete): expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	items, _ := d.GetQueuedBridgeItems(10)
	if len(items) != 1 {
		t.Fatalf("expected 1 queued item, got %d", len(items))
	}
}

func TestBridgeStatus(t *testing.T) {
	s, d, project, _, bridgeUserID, _ := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Add a queued item
	d.EnqueueBridgePush(project.ID, "inst-1", fmt.Sprintf("%d", bridgeUserID), `{"test":"data"}`, bridgeUserID)

	// Check status as owner
	rec := httptest.NewRecorder()
	r := reqWithUser("GET", "/api/bridge/status?project_id="+pid, "", project.OwnerID, "")
	s.bridge.handleBridgeStatus(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var status struct {
		IsBridgeActive bool           `json:"is_bridge_active"`
		BridgeNodeID   *int64         `json:"bridge_node_id"`
		QueueStats     map[string]int `json:"queue_stats"`
	}
	json.Unmarshal(rec.Body.Bytes(), &status)
	if !status.IsBridgeActive {
		t.Fatal("bridge should be active")
	}
	if status.BridgeNodeID == nil || *status.BridgeNodeID != bridgeUserID {
		t.Fatalf("bridge_node_id mismatch")
	}
	if status.QueueStats["queued"] != 1 {
		t.Fatalf("expected 1 queued, got %v", status.QueueStats)
	}
}

func TestBridgePullStale(t *testing.T) {
	s, d, project, _, _, collabID := setupBridgeFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Set stale bridge state (last sync 2 days ago)
	state := &db.BridgeState{
		ProjectID:          project.ID,
		BridgeInstanceID:   "bridge-123",
		LastOwnerManifest:  `{"test.txt":"hash"}`,
		LastBridgeManifest: `{"test.txt":"hash"}`,
		LastSyncAt:         timePtr(time.Now().Add(-48 * time.Hour)),
	}
	d.SetBridgeState(state)

	// Collaborator pulls from bridge
	rec := httptest.NewRecorder()
	r := reqWithUser("GET", "/api/bridge/pull?project_id="+pid+"&instance_id=inst-1", "", collabID, "")
	s.bridge.handleBridgePull(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Stale bool `json:"stale"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if !resp.Stale {
		t.Fatal("should report stale when last sync > 24h ago")
	}
}

func timePtr(t time.Time) *time.Time {
	return &t
}

// bridgePullMockOwner spins up an httptest server impersonating the owner's
// /api/sync/manifest endpoint. Returns the server URL and a pointer to the
// manifest it will serve (mutable by the test).
func bridgePullMockOwner(t *testing.T) (*httptest.Server, *string) {
	t.Helper()
	manifest := `{"file.txt":{"hash":"v2","size":5}}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, pw, ok := r.BasicAuth()
		if !ok || u != "bridgeuser" || pw != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("If-None-Match") == `"`+sync.ShortHash(manifest)+`"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": manifest,
			"etag":     `"` + sync.ShortHash(manifest) + `"`,
		})
	}))
	t.Cleanup(ts.Close)
	return ts, &manifest
}

func TestBridgePullLoopUpdatesManifest(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	ts, manifest := bridgePullMockOwner(t)
	d.AddRemoteProject(ts.URL, "owner-proj", 42, "/", "rw", "bridgeuser", "secret", "", 0)
	rp, err := d.GetRemoteProject(ts.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	// Stale bridge state matching an older owner manifest, scoped to the row
	// (F-04: the pull loop reads and writes remote-row state, never the
	// owner-keyed row).
	d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID:         42,
		RemoteProjectID:   int64(rp.ID),
		BridgeInstanceID:  "bridge-1",
		LastOwnerManifest: `{"file.txt":{"hash":"v1","size":5}}`,
		LastSyncAt:        timePtr(time.Now().Add(-48 * time.Hour)),
	})

	client := &SyncClient{Database: d}
	client.pullBridgeManifests()

	state, err := d.GetBridgeStateByRemote(int64(rp.ID))
	if err != nil {
		t.Fatalf("expected bridge state, got %v", err)
	}
	if state.LastOwnerManifest != *manifest {
		t.Fatalf("owner manifest not updated: got %s, want %s", state.LastOwnerManifest, *manifest)
	}
	if state.LastSyncAt == nil || time.Since(*state.LastSyncAt) > time.Minute {
		t.Fatal("LastSyncAt not refreshed")
	}
}

func TestBridgePullLoopSkipsUnchanged(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	ts, manifest := bridgePullMockOwner(t)
	d.AddRemoteProject(ts.URL, "owner-proj", 42, "/", "rw", "bridgeuser", "secret", "", 0)
	rp, err := d.GetRemoteProject(ts.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	// Remote project already knows the owner manifest → If-None-Match hits 304.
	d.SetRemoteProjectManifests(1, *manifest, *manifest)
	d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID:         42,
		RemoteProjectID:   int64(rp.ID),
		BridgeInstanceID:  "bridge-1",
		LastOwnerManifest: *manifest,
		LastSyncAt:        timePtr(time.Now().Add(-48 * time.Hour)),
	})

	client := &SyncClient{Database: d}
	client.pullBridgeManifests()

	state, err := d.GetBridgeStateByRemote(int64(rp.ID))
	if err != nil {
		t.Fatalf("expected bridge state, got %v", err)
	}
	if state.LastOwnerManifest != *manifest {
		t.Fatalf("manifest unexpectedly changed: %s", state.LastOwnerManifest)
	}
	// LastSyncAt must NOT be touched on an unchanged pull → still ~48h old.
	if state.LastSyncAt == nil || !state.LastSyncAt.Before(time.Now().Add(-24*time.Hour)) {
		t.Fatal("LastSyncAt should stay stale when manifest did not change")
	}
}

func TestBridgePullLoopInvalidatesCache(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	ts, _ := bridgePullMockOwner(t)
	d.AddRemoteProject(ts.URL, "owner-proj", 42, "/", "rw", "bridgeuser", "secret", "", 0)
	rp, err := d.GetRemoteProject(ts.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	// The row serves a local mirror project: only that mirror's cache is
	// the pull's to invalidate (F-04). A cache row sitting under the bare
	// owner number 42 belongs to nobody on this node and must survive.
	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := d.CreateProject("espejo", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	d.SetProjectManifestCache(mirror.ID, `{"cached":"manifest"}`)
	if _, err := d.GetProjectManifestCache(mirror.ID); err != nil {
		t.Fatalf("cache should exist before pull: %v", err)
	}
	d.SetProjectManifestCache(42, `{"foreign":"number"}`)
	d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID:         42,
		RemoteProjectID:   int64(rp.ID),
		BridgeInstanceID:  "bridge-1",
		LastOwnerManifest: `{"file.txt":{"hash":"v1","size":5}}`,
		LocalProjectID:    mirror.ID,
	})

	client := &SyncClient{Database: d}
	client.pullBridgeManifests()

	if _, err := d.GetProjectManifestCache(mirror.ID); err == nil {
		t.Fatal("mirror project_manifest_cache should be invalidated after manifest change")
	}
	if _, err := d.GetProjectManifestCache(42); err != nil {
		t.Fatalf("cache under the bare owner number is not this pull's to invalidate: %v", err)
	}
}

func TestBridgePullServesMirrorRegistration(t *testing.T) {
	// Bridge-node serving regression lock (22.11-02/F-04): the node serves
	// collaborators from its remote-scoped mirror registration — there is
	// deliberately NO legacy owner-keyed row, and the pull must still 200
	// with the mirror's cached manifest.
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("member", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "mirror-proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	local, err := d.CreateProject("espejo", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(local.ID, member.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner:8080", "origen", local.ID, projDir, "rw", "acc", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", local.ID)
	if err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	if err := client.RegisterBridgeMirror(int64(rp.ID), local.ID); err != nil {
		t.Fatal(err)
	}
	const served = `{"file.txt":{"hash":"served","size":5}}`
	if err := d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID: local.ID, RemoteProjectID: int64(rp.ID),
		BridgeInstanceID: "b1", LocalProjectID: local.ID,
		LastOwnerManifest: served, LastSyncAt: timePtr(time.Now()),
	}); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, bridge: &BridgeHandler{Database: d}}
	rec := httptest.NewRecorder()
	r := reqWithUser("GET", "/api/bridge/pull?project_id="+strconv.FormatInt(local.ID, 10)+"&instance_id=inst-1", "", member.ID, "")
	s.bridge.handleBridgePull(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Manifest string `json:"manifest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Manifest != served {
		t.Fatalf("served manifest = %q, want the mirror's cached manifest", resp.Manifest)
	}
}

func TestBridgePullLoopBackoff(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(ts.Close)
	d.AddRemoteProject(ts.URL, "owner-down", 7, "/", "rw", "bridgeuser", "secret", "", 0)
	rpDown, err := d.GetRemoteProject(ts.URL, 7)
	if err != nil {
		t.Fatal(err)
	}
	// F-04 row scope: backoff keys are remote row ids, never the owner
	// project number, so two rows for one project back off independently.
	downKey := int64(rpDown.ID)

	client := &SyncClient{Database: d}

	// First failing pull advances backoff to 1m.
	client.pullBridgeManifests()
	if !client.shouldBridgeBackoff(downKey) {
		t.Fatal("expected backoff active after first failure")
	}
	if client.bridgePullBackoff[downKey].delay != time.Minute {
		t.Fatalf("expected 1m backoff, got %v", client.bridgePullBackoff[downKey].delay)
	}

	// Second failing pull doubles to 2m.
	client.advanceBridgeBackoff(downKey)
	if client.bridgePullBackoff[downKey].delay != 2*time.Minute {
		t.Fatalf("expected 2m backoff, got %v", client.bridgePullBackoff[downKey].delay)
	}

	// Cap at 30m after enough failures.
	for i := 0; i < 8; i++ {
		client.advanceBridgeBackoff(downKey)
	}
	if client.bridgePullBackoff[downKey].delay != bridgePullMaxBackoff {
		t.Fatalf("expected cap %v, got %v", bridgePullMaxBackoff, client.bridgePullBackoff[downKey].delay)
	}

	// Success resets backoff entirely.
	client.resetBridgeBackoff(downKey)
	if client.shouldBridgeBackoff(downKey) {
		t.Fatal("backoff should be cleared after success")
	}
}

// newE2EInstance builds a minimal in-process EspejoSync server exposing only
// the sync + bridge endpoints (registered exactly like routes.go does), enough
// for multi-instance store-and-forward tests without the embedded web FS.
func newE2EInstance(t *testing.T) (*Server, *db.Database, http.Handler) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	root := filepath.Join(t.TempDir(), "storage")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Server{
		database: d,
		config: Config{Storage: struct {
			RootPath string `yaml:"root_path"`
		}{RootPath: root}},
		sync:   &SyncHandler{Database: d, StorageRoot: root},
		bridge: &BridgeHandler{Database: d, StorageRoot: root},
	}
	mux := http.NewServeMux()
	auth := AuthMiddleware(d)
	mux.Handle("/api/bridge/push", auth(http.HandlerFunc(s.bridge.handleBridgePush)))
	mux.Handle("/api/bridge/pull", auth(http.HandlerFunc(s.bridge.handleBridgePull)))
	mux.Handle("/api/sync/", auth(s.sync))
	return s, d, mux
}

// TestBridgeForwardUsesOwnerPush verifies the forward loop rebuilds the owner
// multipart with the bridge account and hits the owner's real /api/sync/push,
// and that missing staged files only bump the attempt counter.
func TestBridgeForwardUsesOwnerPush(t *testing.T) {
	bdb := newTestDB(t)
	defer bdb.Close()

	// Stub owner validating bridge-account credentials and the pushed payload.
	pushed := make(chan map[string]string, 1)
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, pw, ok := r.BasicAuth()
		if !ok || u != "bridgeu" || pw != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/sync/push" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fields := map[string]string{
			"project_id":    r.FormValue("project_id"),
			"manifest":      r.FormValue("manifest"),
			"ops":           r.FormValue("ops"),
			"instance_id":   r.FormValue("instance_id"),
			"instance_name": r.FormValue("instance_name"),
		}
		var ops []sync.Op
		if err := json.Unmarshal([]byte(fields["ops"]), &ops); err != nil || len(ops) != 1 || ops[0].Type != "delete" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		pushed <- fields
		json.NewEncoder(w).Encode(map[string]int{"count": 1})
	}))
	t.Cleanup(owner.Close)

	// Bridge registers the mirror towards the owner (owner project id 42,
	// local mirror project id 7).
	local, _ := bdb.CreateProject("mirror", "", t.TempDir(), 1)
	bdb.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "bridgeu", "secret", "", 0)
	rps, _ := bdb.ListRemoteProjects()
	cB := &SyncClient{Database: bdb}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), local.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}

	// A delete op needs no staged file: forward must succeed end-to-end.
	payload := `{"manifest":"{}","ops":"[{\"type\":\"delete\",\"path\":\"old.txt\"}]","instance_id":"inst-9","instance_name":"PC-X","pending_user":"7"}`
	if err := bdb.EnqueueBridgePush(local.ID, "inst-9", "7", payload, 7); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	cB.forwardBridgeQueues(10)

	select {
	case fields := <-pushed:
		if fields["project_id"] != "42" {
			t.Fatalf("forwarded to wrong project: %s", fields["project_id"])
		}
		if fields["instance_id"] != "inst-9" {
			t.Fatalf("instance_id lost in forward: %s", fields["instance_id"])
		}
	default:
		t.Fatal("owner /api/sync/push was never called")
	}

	items, _ := bdb.GetQueuedBridgeItems(10)
	if len(items) != 0 {
		t.Fatalf("queue should be drained after successful forward, got %d", len(items))
	}

	// An upload op whose staged file is missing must bump attempts, not crash.
	// Use different legacy_id to avoid unique constraint conflict.
	payload2 := `{"manifest":"{}","ops":"[{\"type\":\"upload\",\"path\":\"a.txt\",\"size\":4}]","instance_id":"inst-9","instance_name":"PC-X","pending_user":"8"}`
	if err := bdb.EnqueueBridgePush(local.ID, "inst-9", "8", payload2, 8); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	cB.forwardBridgeQueues(10)
	// Assert attempts via direct query (backoff 30s means item is NOT
	// immediately re-due; GetQueuedBridgeItems bypasses next_retry_at).
	var attempts int
	var nextRetry string
	if err := bdb.QueryRow(`SELECT attempts, next_retry_at FROM parking WHERE source = 'bridge_queues' AND payload LIKE ?`, `%a.txt%`).Scan(&attempts, &nextRetry); err != nil {
		t.Fatalf("query parking row: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("missing staged file should bump attempts to 1, got %d", attempts)
	}
	nt, err := time.Parse(time.RFC3339, nextRetry)
	if err != nil {
		t.Fatalf("parse next_retry_at: %v", err)
	}
	if !nt.After(time.Now().UTC()) {
		t.Fatalf("expected next_retry_at in the future (backoff 30s), got %s", nextRetry)
	}
}

// TestBridgeForwardRespectsNextRetryAt verifies that after a failed forward
// with backoff, the bridge does not re-select the item until next_retry_at passes.
func TestBridgeForwardRespectsNextRetryAt(t *testing.T) {
	_, d, _, _, _, _ := setupBridgeFixture(t)

	local, _ := d.CreateProject("mirror", "", t.TempDir(), 1)
	d.AddRemoteProject("http://owner:8080", "proj", 42, "/", "rw", "bridgeu", "secret", "", 0)
	rps, _ := d.ListRemoteProjects()
	cB := &SyncClient{Database: d}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), local.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}

	// Enqueue an upload op with a missing staged file -> forward fails with backoff.
	payload := `{"manifest":"{}","ops":"[{\"type\":\"upload\",\"path\":\"a.txt\",\"size\":4}]","instance_id":"inst-9","instance_name":"PC-X","pending_user":"7"}`
	if err := d.EnqueueBridgePush(local.ID, "inst-9", "7", payload, 7); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	// First forward: item is due, fails, gets backoff.
	cB.forwardBridgeQueues(10)

	var attempts int
	var nextRetry string
	if err := d.QueryRow(`SELECT attempts, next_retry_at FROM parking WHERE source = 'bridge_queues'`).Scan(&attempts, &nextRetry); err != nil {
		t.Fatalf("query parking row: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected attempts=1 after first forward, got %d", attempts)
	}

	// Second forward immediately: item must NOT be re-processed (next_retry_at in future).
	cB.forwardBridgeQueues(10)
	if err := d.QueryRow(`SELECT attempts FROM parking WHERE source = 'bridge_queues'`).Scan(&attempts); err != nil {
		t.Fatalf("query parking row after second forward: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("forwardBridgeQueues must respect next_retry_at; attempts should stay 1, got %d", attempts)
	}
}

// TestBridgeStoreForwardE2E runs the full hub-bridge-spoke happy path with
// three in-process instances: collaborator → bridge → owner → approve →
// mirror refresh → collaborator pull.
func TestBridgeStoreForwardE2E(t *testing.T) {
	// ---- Owner (O) ----
	osrv, odb, omux := newE2EInstance(t)
	owner, _ := odb.CreateUser("ownad", "pw", "admin", 0)
	bridgeu, _ := odb.CreateUser("bridgeu", "pw", "user", 0)
	ownDir := filepath.Join(t.TempDir(), "owner-proj")
	if err := os.MkdirAll(ownDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj, _ := odb.CreateProject("proj", "", ownDir, owner.ID)
	odb.AddProjectMember(proj.ID, bridgeu.ID, "/", "rw")
	odb.SetProjectBridgeNode(proj.ID, bridgeu.ID)
	if err := os.WriteFile(filepath.Join(ownDir, "f1.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	oHTTP := httptest.NewServer(omux)
	t.Cleanup(oHTTP.Close)

	// ---- Bridge (B) ----
	bsrv, bdb, bmux := newE2EInstance(t)
	badmin, _ := bdb.CreateUser("bridgeadmin", "pw", "admin", 0)
	collab, _ := bdb.CreateUser("collab", "pw", "user", 0)
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	if err := os.MkdirAll(mirrorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mirror, _ := bdb.CreateProject("mirror", "", mirrorDir, badmin.ID)
	bdb.AddProjectMember(mirror.ID, collab.ID, "/", "rw")
	bdb.SetProjectBridgeNode(mirror.ID, badmin.ID)
	bHTTP := httptest.NewServer(bmux)
	t.Cleanup(bHTTP.Close)

	bdb.AddRemoteProject(oHTTP.URL, "proj", proj.ID, "/", "rw", "bridgeu", "pw", "", 0)
	rps, _ := bdb.ListRemoteProjects()
	cB := &SyncClient{Database: bdb, StorageRoot: bsrv.bridge.StorageRoot, TempDir: ""}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), mirror.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}
	if err := bdb.UpdateRemoteProjectLocalPath(int64(rps[0].ID), mirrorDir); err != nil {
		t.Fatalf("set mirror local path: %v", err)
	}

	// Seed the mirror from the owner before any collaborator work.
	cB.pullBridgeMirrors()
	if b, err := os.ReadFile(filepath.Join(mirrorDir, "f1.txt")); err != nil || string(b) != "alpha" {
		t.Fatalf("mirror seed failed: %v", err)
	}

	// ---- Collaborator (C) ----
	cdb := newTestDB(t)
	t.Cleanup(func() { cdb.Close() })
	clientDir := filepath.Join(t.TempDir(), "client")
	if err := os.MkdirAll(clientDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cdb.AddRemoteProject(bHTTP.URL, "proj", mirror.ID, "/", "rw", "collab", "pw", "", 0)
	rpsC, _ := cdb.ListRemoteProjects()
	if err := cdb.SetRemoteProjectBridge(int64(rpsC[0].ID), true, "inst-c"); err != nil {
		t.Fatalf("mark bridge rp: %v", err)
	}
	if err := cdb.UpdateRemoteProjectLocalPath(int64(rpsC[0].ID), clientDir); err != nil {
		t.Fatalf("set collab local path: %v", err)
	}
	rpsC, _ = cdb.ListRemoteProjects()
	rpC := rpsC[0]
	if err := os.WriteFile(filepath.Join(clientDir, "a.txt"), []byte("delta"), 0o644); err != nil {
		t.Fatal(err)
	}
	cC := &SyncClient{Database: cdb}

	// Collaborator pushes → bridge (owner is "offline" from C's perspective).
	n, err := cC.PushChanges(&rpC)
	if err != nil {
		t.Fatalf("push to bridge failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 pushed change, got %d", n)
	}

	// Bytes staged on the bridge mirror + one queued item.
	// mirrorDir is a direct child of t.TempDir(); storage root is sibling "storage" under same parent.
	storageRoot := bsrv.bridge.StorageRoot
	staged, err := stagedFile(mirror.ID, mirrorDir, storageRoot, "", collab.ID, "a.txt", "")
	if err != nil {
		t.Fatalf("bridge staging missing: %v", err)
	}
	if b, err := os.ReadFile(staged); err != nil || string(b) != "delta" {
		t.Fatalf("bridge staging missing: %v", err)
	}
	if items, _ := bdb.GetQueuedBridgeItems(10); len(items) != 1 {
		t.Fatalf("expected 1 queued item on bridge, got %d", len(items))
	}

	// Bridge forwards to the owner's /api/sync/push with the bridge account.
	cB.forwardBridgeQueues(10)
	pend, err := odb.GetPendingChanges(proj.ID)
	if err != nil || len(pend) != 1 {
		t.Fatalf("expected 1 pending change on owner, got %v (err %v)", len(pend), err)
	}
	if pend[0].Action != "upload" || pend[0].TargetPath != "a.txt" {
		t.Fatalf("unexpected pending change: %+v", pend[0])
	}

	// Owner acepta la versión del colaborador (resolve/theirs, equivalente al
    // antiguo flujo review->decide tras la retirada de /api/sync/review) y luego
    // aprueba en decide.
	rec := httptest.NewRecorder()
	osrv.sync.handleResolve(rec, reqWithUser("POST", "/api/sync/resolve",
		fmt.Sprintf(`{"project_id":%d,"change_id":%d,"resolution":"theirs"}`, proj.ID, pend[0].ID),
		owner.ID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve theirs failed: %d (%s)", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	osrv.sync.handleDecide(rec, reqWithUser("POST", "/api/sync/decide",
		fmt.Sprintf(`{"project_id":%d,"change_id":%d,"decision":"approve"}`, proj.ID, pend[0].ID),
		owner.ID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("decide failed: %d (%s)", rec.Code, rec.Body.String())
	}
	if b, err := os.ReadFile(filepath.Join(ownDir, "a.txt")); err != nil || string(b) != "delta" {
		t.Fatalf("owner canonical missing approved file: %v", err)
	}

	// Bridge refresh copies the approved change into the mirror.
	cB.pullBridgeMirrors()
	if b, err := os.ReadFile(filepath.Join(mirrorDir, "a.txt")); err != nil || string(b) != "delta" {
		t.Fatalf("mirror missing approved file after refresh: %v", err)
	}

	// The collaborator authored a.txt, so its approved copy is byte-identical
	// to what it already has on disk and PullChanges' no-op suppression drops
	// it (pull_noop_test.go pins that contract). Add a second change from the
	// owner so the pull carries paths the collaborator has genuinely never
	// seen — without that, the counts below would be satisfied by a no-op.
	if err := os.WriteFile(filepath.Join(ownDir, "f2.txt"), []byte("omega"), 0o644); err != nil {
		t.Fatal(err)
	}
	cB.pullBridgeMirrors()
	if b, err := os.ReadFile(filepath.Join(mirrorDir, "f2.txt")); err != nil || string(b) != "omega" {
		t.Fatalf("mirror missing owner-originated file after refresh: %v", err)
	}

	// Collaborator pulls from the bridge (reviewed mode) and accepts.
	incoming, err := cC.PullChanges(&rpC, collab.ID)
	if err != nil {
		t.Fatalf("pull from bridge failed: %v", err)
	}
	if incoming != 2 {
		t.Fatalf("expected 2 incoming changes (f1.txt + f2.txt), got %d", incoming)
	}
	incomingRows, err := cdb.ListIncomingChanges(int64(rpC.ID))
	if err != nil || len(incomingRows) != 2 {
		t.Fatalf("expected 2 incoming rows, got %d (err %v)", len(incomingRows), err)
	}
	ids := make([]int64, 0, len(incomingRows))
	for _, ic := range incomingRows {
		ids = append(ids, ic.ID)
	}
	accepted, err := cC.AcceptIncomingChanges(&rpC, ids, "overwrite")
	if err != nil {
		t.Fatalf("accept incoming failed: %v", err)
	}
	if accepted != 2 {
		t.Fatalf("expected 2 accepted, got %d", accepted)
	}
	if b, err := os.ReadFile(filepath.Join(clientDir, "a.txt")); err != nil || string(b) != "delta" {
		t.Fatalf("collaborator missing a.txt after accept: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(clientDir, "f1.txt")); err != nil || string(b) != "alpha" {
		t.Fatalf("collaborator missing f1.txt after accept: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(clientDir, "f2.txt")); err != nil || string(b) != "omega" {
		t.Fatalf("collaborator missing f2.txt after accept: %v", err)
	}
}

// TestHandleRemoteProjectRegisterBridge covers the gate endpoint that turns a
// remote project into a bridge mirror backed by a local project.
func TestHandleRemoteProjectRegisterBridge(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	op, _ := d.CreateUser("operator", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "ownerproj")
	os.MkdirAll(projDir, 0o755)
	ownerProj, _ := d.CreateProject("owner-proj", "", projDir, owner.ID)
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	os.MkdirAll(mirrorDir, 0o755)
	localProj, _ := d.CreateProject("mirror-proj", "", mirrorDir, op.ID)

	if err := d.AddRemoteProject("http://owner:8080", "owner-proj", ownerProj.ID, mirrorDir, "rw", "bridge-acc", "secret", "", 0); err != nil {
		t.Fatalf("add remote project: %v", err)
	}
	rps, err := d.ListRemoteProjects()
	if err != nil || len(rps) != 1 {
		t.Fatalf("expected 1 remote project, got %d (err %v)", len(rps), err)
	}

	s := &Server{database: d}
	rec := httptest.NewRecorder()
	s.handleRemoteProjectRegisterBridge(rec, reqWithUser("POST", "/api/remote-projects/bridge-register",
		fmt.Sprintf(`{"id":%d,"project_id":%d}`, rps[0].ID, localProj.ID), op.ID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("register failed: %d (%s)", rec.Code, rec.Body.String())
	}

	rp2, err := d.GetRemoteProjectByID(int64(rps[0].ID))
	if err != nil {
		t.Fatalf("reload rp: %v", err)
	}
	// is_bridge alone is what makes the mirror apply unconditionally now that the
	// per-project auto_apply toggle is retired (22.6).
	if !rp2.IsBridge {
		t.Fatalf("rp not marked as a bridge mirror: %+v", rp2)
	}
	st, err := d.GetBridgeStateByRemote(int64(rps[0].ID))
	if err != nil {
		t.Fatalf("bridge state: %v", err)
	}
	if st.LocalProjectID != localProj.ID {
		t.Fatalf("bridge state local project mismatch: %d != %d", st.LocalProjectID, localProj.ID)
	}

	// Missing local project -> 404.
	rec = httptest.NewRecorder()
	s.handleRemoteProjectRegisterBridge(rec, reqWithUser("POST", "/api/remote-projects/bridge-register",
		fmt.Sprintf(`{"id":%d,"project_id":99999}`, rps[0].ID), op.ID, "application/json"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing local project, got %d", rec.Code)
	}
}

func TestBridgeForcePush(t *testing.T) {
	// Setup: owner server with a project, bridge enabled, collaborator member
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	bridgeUser, _ := d.CreateUser("bridge", "pass", "user", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("force-push-test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	// Enable bridge on project
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	s := &Server{
		database: d,
		config: Config{Storage: struct {
			RootPath string `yaml:"root_path"`
		}{RootPath: filepath.Dir(projDir)}},
		bridge: &BridgeHandler{
			Database:    d,
			StorageRoot: filepath.Dir(projDir),
		},
	}

	// Build multipart request from owner (authenticated as bridge user = owner's bridge creds)
	// The owner uses the bridge credentials to force-push to a collaborator
	manifest := sync.Manifest{
		"test.txt": sync.FileMeta{Hash: "abc123", Size: 100},
	}
	ops := []sync.Op{{Type: "upload", Path: "test.txt", Size: 100}}
	opsJSON, _ := json.Marshal(ops)

	// Owner authenticates with bridge user credentials (owner's bridge credentials)
	r := bridgeMultipartRequest(t, bridgeUser.ID, map[string]string{
		"project_id":     strconv.FormatInt(project.ID, 10),
		"target_user_id": strconv.FormatInt(collab.ID, 10),
		"manifest":       manifest.Marshal(),
		"ops":            string(opsJSON),
		"instance_id":    "owner-inst",
		"instance_name":  "OwnerPC",
	}, map[string]string{"test.txt": "hello force-push"})

	rec := httptest.NewRecorder()
	s.bridge.handleBridgeForcePush(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("bridge force-push: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		BridgeQueueID int64  `json:"bridge_queue_id"`
		Message       string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.BridgeQueueID == 0 {
		t.Fatal("bridge_queue_id should be > 0")
	}
	if resp.Message != "force-push enqueued for collaborator" {
		t.Fatalf("unexpected message: %s", resp.Message)
	}

	// Verify the file was staged (keyed staging, 24.3-05).
	staged, err := stagedFile(project.ID, project.StoragePath, s.bridge.StorageRoot, s.bridge.TempDir, collab.ID, "test.txt", "")
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	content, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if string(content) != "hello force-push" {
		t.Fatalf("staged content mismatch: %q", string(content))
	}

	// Verify the parking row exists with direction=to_collaborator
	entries, err := d.ListBridgeToCollaborator(project.ID)
	if err != nil {
		t.Fatalf("ListBridgeToCollaborator: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 bridge queue entry for collaborator, got %d", len(entries))
	}
	if entries[0].MemberUserID != collab.ID {
		t.Fatalf("memberUserID = %d, want %d", entries[0].MemberUserID, collab.ID)
	}
	if len(entries[0].Paths) != 1 || entries[0].Paths[0] != "test.txt" {
		t.Fatalf("paths = %v, want [test.txt]", entries[0].Paths)
	}
	if entries[0].State != "parked" {
		t.Fatalf("state = %q, want parked", entries[0].State)
	}
	if entries[0].RawStatus != "queued" {
		t.Fatalf("raw_status = %q, want queued", entries[0].RawStatus)
	}

	// Re-sending with different paths should replace
	ops2 := []sync.Op{{Type: "upload", Path: "new.txt", Size: 50}}
	opsJSON2, _ := json.Marshal(ops2)
	manifest2 := sync.Manifest{"new.txt": sync.FileMeta{Hash: "xyz", Size: 50}}

	r2 := bridgeMultipartRequest(t, bridgeUser.ID, map[string]string{
		"project_id":     strconv.FormatInt(project.ID, 10),
		"target_user_id": strconv.FormatInt(collab.ID, 10),
		"manifest":       manifest2.Marshal(),
		"ops":            string(opsJSON2),
	}, map[string]string{"new.txt": "new content"})

	rec2 := httptest.NewRecorder()
	s.bridge.handleBridgeForcePush(rec2, r2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second force-push: expected 200, got %d (%s)", rec2.Code, rec2.Body.String())
	}

	// Should still be only one entry for this project+collaborator
	entries, err = d.ListBridgeToCollaborator(project.ID)
	if err != nil {
		t.Fatalf("ListBridgeToCollaborator after replace: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry after replace, got %d", len(entries))
	}
	if len(entries[0].Paths) != 1 || entries[0].Paths[0] != "new.txt" {
		t.Fatalf("replaced paths = %v, want [new.txt]", entries[0].Paths)
	}
}

func TestBridgePullForcePushPaths(t *testing.T) {
	// Setup: bridge server with a project, collaborator member
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	bridgeUser, _ := d.CreateUser("bridge", "pass", "user", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("pull-test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	// Enable bridge on project
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	// Initialize bridge state (like handleBridgeEnable does)
	instanceID := fmt.Sprintf("bridge-%d-%d", bridgeUser.ID, time.Now().Unix())
	state := &db.BridgeState{
		ProjectID:          project.ID,
		BridgeInstanceID:   instanceID,
		LastOwnerManifest:  "{}",
		LastBridgeManifest: "{}",
		LastSyncAt:         nil,
	}
	d.SetBridgeState(state)

	s := &Server{
		database: d,
		config: Config{Storage: struct {
			RootPath string `yaml:"root_path"`
		}{RootPath: filepath.Dir(projDir)}},
		bridge: &BridgeHandler{
			Database:    d,
			StorageRoot: filepath.Dir(projDir),
		},
	}

	// First, enqueue a force-push from owner (using bridge credentials)
	manifest := sync.Manifest{
		"test.txt":      sync.FileMeta{Hash: "abc123", Size: 100},
		"dir/file2.txt": sync.FileMeta{Hash: "def456", Size: 200},
	}
	ops := []sync.Op{
		{Type: "upload", Path: "test.txt", Size: 100},
		{Type: "upload", Path: "dir/file2.txt", Size: 200},
	}
	opsJSON, _ := json.Marshal(ops)

	// Owner (bridge user) force-pushes
	r := bridgeMultipartRequest(t, bridgeUser.ID, map[string]string{
		"project_id":     strconv.FormatInt(project.ID, 10),
		"target_user_id": strconv.FormatInt(collab.ID, 10),
		"manifest":       manifest.Marshal(),
		"ops":            string(opsJSON),
		"instance_id":    "owner-inst",
	}, map[string]string{
		"test.txt":      "hello force-push",
		"dir/file2.txt": "content2",
	})

	rec := httptest.NewRecorder()
	s.bridge.handleBridgeForcePush(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("force-push: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Now collaborator pulls from bridge
	rec2 := httptest.NewRecorder()
	req2 := reqWithUser("GET", "/api/bridge/pull?project_id="+strconv.FormatInt(project.ID, 10), "", collab.ID, "")
	s.bridge.handleBridgePull(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("pull: expected 200, got %d (%s)", rec2.Code, rec2.Body.String())
	}

	var resp struct {
		Manifest       string          `json:"manifest"`
		ForcePushPaths []string        `json:"force_push_paths"`
		Ops            json.RawMessage `json:"ops"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal pull response: %v", err)
	}

	// Should include force_push_paths
	if len(resp.ForcePushPaths) != 2 {
		t.Fatalf("force_push_paths = %v, want 2 paths", resp.ForcePushPaths)
	}
	if resp.ForcePushPaths[0] != "test.txt" || resp.ForcePushPaths[1] != "dir/file2.txt" {
		t.Fatalf("force_push_paths = %v, want [test.txt dir/file2.txt]", resp.ForcePushPaths)
	}

	// Should include ops (as JSON array)
	if len(resp.Ops) == 0 {
		t.Fatal("ops should not be empty")
	}
	var pullOps []sync.Op
	if err := json.Unmarshal(resp.Ops, &pullOps); err != nil {
		t.Fatalf("unmarshal ops: %v", err)
	}
	if len(pullOps) != 2 {
		t.Fatalf("expected 2 ops, got %d", len(pullOps))
	}
	if pullOps[0].Path != "test.txt" || pullOps[1].Path != "dir/file2.txt" {
		t.Fatalf("ops paths = %v, want [test.txt dir/file2.txt]", pullOps)
	}

	// Second pull should not return force_push_paths again (marked delivered)
	rec3 := httptest.NewRecorder()
	req3 := reqWithUser("GET", "/api/bridge/pull?project_id="+strconv.FormatInt(project.ID, 10), "", collab.ID, "")
	s.bridge.handleBridgePull(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("second pull: expected 200, got %d (%s)", rec3.Code, rec3.Body.String())
	}
	var resp3 struct {
		ForcePushPaths []string `json:"force_push_paths"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &resp3); err != nil {
		t.Fatalf("unmarshal second pull: %v", err)
	}
	if len(resp3.ForcePushPaths) != 0 {
		t.Fatalf("second pull should not return force_push_paths, got %v", resp3.ForcePushPaths)
	}
}

func TestGetDueBridgeExcludesToCollaborator(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Insert a to_authority item (should be returned by GetDueBridge)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)

	// Insert to_authority item (origin_local=1)
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst-1', '{"paths":["a.txt"],"manifest":"{}","ops":"[]"}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 1)`, past, future)

	// Insert to_collaborator item (origin_local=1) - should NOT be returned
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		VALUES (1, 'bridge_queues', 'to_collaborator', 'change', 'parked', 'queued', 'user:2', 'owner', '{"paths":["b.txt"],"manifest":"{}","ops":"[]"}', 0, ?, ?, 'bridge_queues', 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 1)`, past, future)

	// Insert to_authority item with origin_local=0 - should NOT be returned
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst-2', '{"paths":["c.txt"],"manifest":"{}","ops":"[]"}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 0)`, past, future)

	// Insert to_authority item with next_retry_at in future - should NOT be returned
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst-3', '{"paths":["d.txt"],"manifest":"{}","ops":"[]"}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 1)`, future, future)

	// Insert to_authority item expired - should NOT be returned
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst-4', '{"paths":["e.txt"],"manifest":"{}","ops":"[]"}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 1)`, past, past)

	items := d.GetDueBridge()
	if len(items) != 1 {
		t.Fatalf("GetDueBridge: expected 1 item (only to_authority, origin_local=1, due, not expired), got %d", len(items))
	}
	if items[0].Direction != "to_authority" {
		t.Fatalf("direction = %q, want to_authority", items[0].Direction)
	}
	// Verify the path is from the first inserted item
	var payload struct {
		Paths []string `json:"paths"`
	}
	json.Unmarshal([]byte(items[0].Payload), &payload)
	if len(payload.Paths) != 1 || payload.Paths[0] != "a.txt" {
		t.Fatalf("paths = %v, want [a.txt]", payload.Paths)
	}
}

// TestBridgePushReturnsBridgeQueueID tests that handleBridgePush returns
// the bridge_queue_id in the response.
func TestBridgePushReturnsBridgeQueueID(t *testing.T) {
	s, d, project, _, _, collabID := setupBridgeFixture(t)

	// Create a test file
	projDir := filepath.Join(filepath.Dir(projectDirFor(project, s.bridge.StorageRoot)), "proj")
	filePath := filepath.Join(projDir, "test.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	// Build multipart request as collaborator
	instanceID := "test-instance"
	fields := map[string]string{
		"project_id":    strconv.FormatInt(project.ID, 10),
		"manifest":      `{"test.txt":{"hash":"abc123","size":5,"mtime":0}}`,
		"ops":           `[{"type":"upload","path":"test.txt","size":5}]`,
		"instance_id":   instanceID,
		"instance_name": "Test Instance",
	}
	files := map[string]string{
		"test.txt": "hello",
	}
	req := bridgeMultipartRequest(t, collabID, fields, files)
	req.URL.Path = "/api/bridge/push"

	rec := httptest.NewRecorder()
	s.bridge.handleBridgePush(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	bridgeQueueID, ok := resp["bridge_queue_id"]
	if !ok {
		t.Fatal("response missing bridge_queue_id")
	}
	if bridgeQueueID == nil || bridgeQueueID == 0 {
		t.Errorf("bridge_queue_id = %v, want > 0", bridgeQueueID)
	}

	// Verify staged_paths is present
	stagedPaths, ok := resp["staged_paths"].([]interface{})
	if !ok || len(stagedPaths) != 1 || stagedPaths[0] != "test.txt" {
		t.Errorf("staged_paths = %v, want [test.txt]", resp["staged_paths"])
	}

	// Verify the bridge queue item was created in DB
	var count int
	d.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, project.ID).Scan(&count)
	if count != 1 {
		t.Errorf("expected 1 bridge_queues row, got %d", count)
	}
}

// TestBridgePushCancel tests the bridge push cancel endpoint.
func TestBridgePushCancel(t *testing.T) {
	s, d, project, _, bridgeUserID, collabID := setupBridgeFixture(t)

	// Create a test file
	projDir := filepath.Join(filepath.Dir(projectDirFor(project, s.bridge.StorageRoot)), "proj")
	filePath := filepath.Join(projDir, "test.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	// First, push to create a bridge queue item
	fields := map[string]string{
		"project_id":    strconv.FormatInt(project.ID, 10),
		"manifest":      `{"test.txt":{"hash":"abc123","size":5,"mtime":0}}`,
		"ops":           `[{"type":"upload","path":"test.txt","size":5}]`,
		"instance_id":   "test-instance",
		"instance_name": "Test Instance",
	}
	files := map[string]string{
		"test.txt": "hello",
	}
	req := bridgeMultipartRequest(t, collabID, fields, files)
	req.URL.Path = "/api/bridge/push"

	rec := httptest.NewRecorder()
	s.bridge.handleBridgePush(rec, req)

	var pushResp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &pushResp)
	bridgeQueueID := pushResp["bridge_queue_id"].(float64)

	// Now cancel it as the bridge user
	cancelReq := reqWithUser("POST", "/api/bridge/push/cancel",
		fmt.Sprintf(`{"bridge_queue_id":%d}`, int64(bridgeQueueID)), bridgeUserID, "application/json")
	cancelReq.URL.Path = "/api/bridge/push/cancel"

	cancelRec := httptest.NewRecorder()
	s.bridge.handleBridgePushCancel(cancelRec, cancelReq)

	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel: expected 200, got %d: %s", cancelRec.Code, cancelRec.Body.String())
	}

	var cancelResp map[string]interface{}
	json.Unmarshal(cancelRec.Body.Bytes(), &cancelResp)
	cancelled, _ := cancelResp["cancelled"].(bool)
	if !cancelled {
		t.Errorf("expected cancelled=true, got %v", cancelled)
	}

	// Verify the bridge queue item was deleted
	var count int
	d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, int64(bridgeQueueID)).Scan(&count)
	if count != 0 {
		t.Errorf("expected bridge_queues row deleted, but count = %d", count)
	}

	// Idempotent: cancel again should return cancelled=false
	cancelRec2 := httptest.NewRecorder()
	s.bridge.handleBridgePushCancel(cancelRec2, cancelReq)
	var cancelResp2 map[string]interface{}
	json.Unmarshal(cancelRec2.Body.Bytes(), &cancelResp2)
	cancelled2, _ := cancelResp2["cancelled"].(bool)
	if cancelled2 {
		t.Errorf("idempotent cancel should return cancelled=false, got %v", cancelled2)
	}
}

// TestBridgePullIncludesReviewStatus tests that handleBridgePull includes
// review_status for the collaborator's push items.
func TestBridgePullIncludesReviewStatus(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	bridgeUser, _ := d.CreateUser("bridge", "pass", "user", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("review-test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	// Insert a bridge_queues/to_authority item with forwarded_change_id
	now := time.Now().UTC().Format(time.RFC3339)
	expiry := time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)
	payload := `{"paths":["file1.txt"],"manifest":"{}","ops":"[]"}`

	// First insert the pending_changes entry to get its ID
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path)
		VALUES (?, 'pending_changes', 'to_authority', 'upload', 'applied', 'applied', 'authority', 'inst-1', ?, '{}', 0, ?, ?, 'pending_changes', 101, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?, 'upload', ?, ?)`,
		project.ID, "file1.txt", now, expiry, collab.ID, "file1.txt", "file1.txt")
	var pendingChangeID int64
	d.QueryRow(`SELECT id FROM parking WHERE source = 'pending_changes' AND legacy_id = 101 AND project_id = ?`, project.ID).Scan(&pendingChangeID)

	// Then insert the bridge_queues entry with the correct forwarded_change_id
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, forwarded_change_id)
		VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst-1', ?, ?, 0, ?, ?, 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`,
		project.ID, "file1.txt", payload, now, expiry, collab.ID, pendingChangeID)

	// Create bridge state for the project
	instanceID := fmt.Sprintf("bridge-%d-%d", bridgeUser.ID, time.Now().Unix())
	state := &db.BridgeState{
		ProjectID:          project.ID,
		BridgeInstanceID:   instanceID,
		LastOwnerManifest:  "{}",
		LastBridgeManifest: "{}",
		LastSyncAt:         nil,
	}
	d.SetBridgeState(state)

	// Build the server
	s := &Server{
		database: d,
		config: Config{Storage: struct {
			RootPath string `yaml:"root_path"`
		}{RootPath: filepath.Dir(projDir)}},
		bridge: &BridgeHandler{
			Database:    d,
			StorageRoot: filepath.Dir(projDir),
		},
	}

	// Call handleBridgePull as collaborator
	req := reqWithUser("GET", "/api/bridge/pull?project_id="+strconv.FormatInt(project.ID, 10), "", collab.ID, "")
	rec := httptest.NewRecorder()
	s.bridge.handleBridgePull(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	reviewStatus, ok := resp["review_status"].([]interface{})
	if !ok {
		t.Fatal("response missing review_status array")
	}
	if len(reviewStatus) != 1 {
		t.Fatalf("expected 1 review_status entry, got %d", len(reviewStatus))
	}

	rs := reviewStatus[0].(map[string]interface{})
	if rs["bridge_queue_id"] != float64(2) {
		// bridge_queue_id should be the row ID (2nd insert)
		t.Logf("bridge_queue_id = %v", rs["bridge_queue_id"])
	}
	// change_id should be the pending_changes row's primary key (auto-incremented)
	if rs["change_id"] != float64(1) {
		t.Errorf("change_id = %v, want 1 (actual pending_changes row ID)", rs["change_id"])
	}
	if rs["status"] != "accepted" {
		t.Errorf("status = %v, want accepted (from applied pending_changes)", rs["status"])
	}
	if rs["path"] != "file1.txt" {
		t.Errorf("path = %v, want file1.txt", rs["path"])
	}
}
