package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// forcePushFixture builds the owner side of the force-sync feature (22-13):
// an owner, a collaborator with rw access, a project on disk, and the
// SyncHandler. The handler is called directly with withUserID, which stands
// in for the real GateMiddleware/AuthMiddleware context injection.
type forcePushFixture struct {
	database *db.Database
	handler  *SyncHandler
	project  *db.Project
	ownerID  int64
	collabID int64
	projDir  string
}

func newForcePushFixture(t *testing.T) *forcePushFixture {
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

	return &forcePushFixture{
		database: d,
		handler:  &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d},
		project:  project,
		ownerID:  owner.ID,
		collabID: collab.ID,
		projDir:  projDir,
	}
}

func writeForceFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// currentTreeManifest computes the manifest string of the fixture tree, the
// same value handlePull recomputes — a client that already holds it pulls
// with since=manifest and gets an empty ordinary delta.
func (f *forcePushFixture) currentTreeManifest(t *testing.T) string {
	t.Helper()
	base, _ := sync.LoadManifest("")
	m, err := sync.ComputeManifestCached(f.projDir, base)
	if err != nil {
		t.Fatal(err)
	}
	return m.Marshal()
}

// forcePushReq builds a POST /api/sync/force-push request as the given user.
func forcePushReq(t *testing.T, projectID int64, actorID int64, targets []int64, paths []string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(map[string]interface{}{
		"project_id":      projectID,
		"target_user_ids": targets,
		"paths":           paths,
	}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/sync/force-push", &body)
	req.Header.Set("Content-Type", "application/json")
	return withUserID(req, actorID)
}

// pullReq builds a POST /api/sync/pull request as the given user.
func pullReq(t *testing.T, projectID int64, actorID int64, since string) *http.Request {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"project_id": projectID, "since": since})
	req := httptest.NewRequest("POST", "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return withUserID(req, actorID)
}

type forcePushResponse struct {
	Enqueued int `json:"enqueued"`
	Failed   []struct {
		UserID int64  `json:"user_id"`
		Reason string `json:"reason"`
	} `json:"failed"`
}

type pullResponse struct {
	Manifest       string    `json:"manifest"`
	Ops            []sync.Op `json:"ops"`
	AutoSyncPaths  []string  `json:"auto_sync_paths"`
	ForcePushPaths []string  `json:"force_push_paths"`
}

// TestForcePushEndpointOwnerOnly: a non-owner (even an active member) is
// rejected with 403; the owner is allowed.
func TestForcePushEndpointOwnerOnly(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "a.txt", "alpha")

	req := forcePushReq(t, f.project.ID, f.collabID, []int64{f.collabID}, nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("collaborator force-push: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	req = forcePushReq(t, f.project.ID, f.ownerID, []int64{f.collabID}, nil)
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner force-push: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp forcePushResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Enqueued != 1 || len(resp.Failed) != 0 {
		t.Fatalf("expected enqueued=1 failed=0, got %+v", resp)
	}
}

// TestForcePushEndpointSelectsNonPersistent: with empty paths the forced set
// is exactly the manifest minus the persistent rows (exact-only semantics:
// a path that merely starts with a persistent path is still forced).
func TestForcePushEndpointSelectsNonPersistent(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "keep.txt", "keep me")
	writeForceFile(t, f.projDir, "junk.bin", "junk")
	writeForceFile(t, f.projDir, "folder/notes.txt", "notes")
	if err := f.database.MarkPersistentWithKind(f.project.ID, "keep.txt", db.PersistentKindOrdinary, false, f.ownerID); err != nil {
		t.Fatal(err)
	}
	// A child of a persistent path is NOT persistent (prefix guard) — it must
	// be forced.
	if err := f.database.MarkPersistentWithKind(f.project.ID, "folder", db.PersistentKindOrdinary, false, f.ownerID); err != nil {
		t.Fatal(err)
	}

	req := forcePushReq(t, f.project.ID, f.ownerID, []int64{f.collabID}, nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp forcePushResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Enqueued != 1 || len(resp.Failed) != 0 {
		t.Fatalf("expected enqueued=1 failed=0, got %+v", resp)
	}

	got, err := f.database.TakeForcePushPaths(f.project.ID, f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"folder/notes.txt", "junk.bin"}
	if len(got) != len(want) {
		t.Fatalf("forced paths %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("forced paths %v, want %v", got, want)
		}
	}
}

// TestForcePushPersistentExcludedFromExplicitList: an explicit paths list is
// intersected against the manifest AND the persistent set — a persistent file
// is never forceable.
func TestForcePushPersistentExcludedFromExplicitList(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "keep.txt", "keep me")
	writeForceFile(t, f.projDir, "junk.bin", "junk")
	if err := f.database.MarkPersistentWithKind(f.project.ID, "keep.txt", db.PersistentKindOrdinary, true, f.ownerID); err != nil {
		t.Fatal(err)
	}

	req := forcePushReq(t, f.project.ID, f.ownerID, []int64{f.collabID}, []string{"keep.txt", "junk.bin", "ghost.txt"})
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	got, err := f.database.TakeForcePushPaths(f.project.ID, f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "junk.bin" {
		t.Fatalf("explicit list forced %v, want [junk.bin]", got)
	}
}

// TestForcePushEndpointSkipsNonMemberAndOwner: the owner itself is never a
// valid target, and a non-member is failed with a reason — never enqueued.
func TestForcePushEndpointSkipsNonMemberAndOwner(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "a.txt", "alpha")
	outsider, err := f.database.CreateUser("outsider", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	req := forcePushReq(t, f.project.ID, f.ownerID, []int64{outsider.ID, f.ownerID}, nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp forcePushResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Enqueued != 0 || len(resp.Failed) != 2 {
		t.Fatalf("expected enqueued=0 failed=2, got %+v", resp)
	}
	reasons := map[int64]string{}
	for _, f := range resp.Failed {
		reasons[f.UserID] = f.Reason
	}
	if reasons[outsider.ID] != "no es miembro" {
		t.Fatalf("outsider reason %q, want %q", reasons[outsider.ID], "no es miembro")
	}
	if reasons[f.ownerID] != "es el propietario" {
		t.Fatalf("owner reason %q, want %q", reasons[f.ownerID], "es el propietario")
	}
	if _, err := f.database.TakeForcePushPaths(f.project.ID, f.collabID); err != nil {
		t.Fatal(err)
	}
}

// TestForcePushDeliveryOnPull: the intent is drained by the collaborator's
// pull — forced paths arrive as upload ops plus force_push_paths — and a
// second pull delivers nothing (intent cleared). A pending intent also breaks
// the manifest ETag fast path so the pull is never skipped.
func TestForcePushDeliveryOnPull(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "a.txt", "alpha")
	writeForceFile(t, f.projDir, "sub/b.txt", "beta")
	since := f.currentTreeManifest(t)

	// Enqueue for the collaborator (empty paths → all non-persistent files).
	req := forcePushReq(t, f.project.ID, f.ownerID, []int64{f.collabID}, nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("force-push: expected 200, got %d", rec.Code)
	}

	if pending, err := f.database.HasForcePushIntent(f.project.ID, f.collabID); err != nil || !pending {
		t.Fatalf("expected pending intent, got pending=%v err=%v", pending, err)
	}

	// While the intent is pending, the manifest ETag fast path must NOT
	// answer 304 — that would strand the intent.
	etag := `"` + sync.ShortHash(since) + `"`
	mreq := httptest.NewRequest("GET", "/api/sync/manifest?project_id="+strconv.FormatInt(f.project.ID, 10), nil)
	mreq.Header.Set("If-None-Match", etag)
	mreq = withUserID(mreq, f.collabID)
	mrec := httptest.NewRecorder()
	f.handler.ServeHTTP(mrec, mreq)
	if mrec.Code == http.StatusNotModified {
		t.Fatal("manifest endpoint answered 304 with a pending force-push intent")
	}

	// First pull: deletes nothing, uploads exactly the forced paths.
	prec := httptest.NewRecorder()
	f.handler.ServeHTTP(prec, pullReq(t, f.project.ID, f.collabID, since))
	if prec.Code != http.StatusOK {
		t.Fatalf("pull: expected 200, got %d (%s)", prec.Code, prec.Body.String())
	}
	var out pullResponse
	if err := json.Unmarshal(prec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.ForcePushPaths) != 2 {
		t.Fatalf("force_push_paths %v, want 2 paths", out.ForcePushPaths)
	}
	uploads := map[string]bool{}
	for _, op := range out.Ops {
		if op.Type == "upload" {
			uploads[op.Path] = true
		}
	}
	if !uploads["a.txt"] || !uploads["sub/b.txt"] {
		t.Fatalf("forced uploads missing from ops: %v", out.Ops)
	}
	if len(out.Ops) != 2 {
		t.Fatalf("expected exactly 2 ops (forced only), got %v", out.Ops)
	}

	// Intent is cleared after delivery.
	if pending, err := f.database.HasForcePushIntent(f.project.ID, f.collabID); err != nil || pending {
		t.Fatalf("expected intent cleared, got pending=%v err=%v", pending, err)
	}

	// Now the ETag fast path resumes: 304.
	mrec = httptest.NewRecorder()
	f.handler.ServeHTTP(mrec, mreq)
	if mrec.Code != http.StatusNotModified {
		t.Fatalf("manifest endpoint: expected 304 after delivery, got %d", mrec.Code)
	}

	// Second pull: nothing forced remains.
	prec = httptest.NewRecorder()
	f.handler.ServeHTTP(prec, pullReq(t, f.project.ID, f.collabID, since))
	if err := json.Unmarshal(prec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Ops) != 0 || len(out.ForcePushPaths) != 0 {
		t.Fatalf("second pull expected empty, got ops=%v force_push_paths=%v", out.Ops, out.ForcePushPaths)
	}
}

// TestForcePushDeliveryOutOfSection: a forced path outside the target's
// section is silently dropped at delivery, never delivered (T-22-05-01).
func TestForcePushDeliveryOutOfSection(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "top.txt", "top")
	writeForceFile(t, f.projDir, "docs/a.txt", "docs a")
	collab2, err := f.database.CreateUser("collab2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.database.AddProjectMember(f.project.ID, collab2.ID, "/docs", "rw"); err != nil {
		t.Fatal(err)
	}
	since := f.currentTreeManifest(t)

	// Force everything to both collaborators: top.txt and docs/a.txt are each
	// non-persistent, but collab2 only owns /docs.
	req := forcePushReq(t, f.project.ID, f.ownerID, []int64{f.collabID, collab2.ID}, nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("force-push: expected 200, got %d", rec.Code)
	}

	// collab (root "/") receives both paths.
	prec := httptest.NewRecorder()
	f.handler.ServeHTTP(prec, pullReq(t, f.project.ID, f.collabID, since))
	var out pullResponse
	if err := json.Unmarshal(prec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.ForcePushPaths) != 2 {
		t.Fatalf("root member force_push_paths %v, want 2", out.ForcePushPaths)
	}

	// collab2 (/docs only) receives only the in-section path.
	prec = httptest.NewRecorder()
	f.handler.ServeHTTP(prec, pullReq(t, f.project.ID, collab2.ID, since))
	if err := json.Unmarshal(prec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.ForcePushPaths) != 1 || out.ForcePushPaths[0] != "docs/a.txt" {
		t.Fatalf("/docs member force_push_paths %v, want [docs/a.txt]", out.ForcePushPaths)
	}
}

// forcePushOwnerServer mocks the owner side for client PullChanges tests:
// /api/sync/pull answers with a manifest, an op list and the dedicated
// force_push_paths field; /api/sync/file serves the tree content. This
// mirrors the real handlePull contract (22-13) without the full handler.
// autoSyncPaths is the owner's per-resource approval list, the mechanism that
// replaced the per-project auto_apply toggle (22.6).
func forcePushOwnerServer(t *testing.T, trees map[string]string, ops []sync.Op, forcePaths, autoSyncPaths []string, user, pass string) *httptest.Server {
	t.Helper()
	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		m := sync.Manifest{}
		for path, content := range trees {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest":         m.Marshal(),
			"ops":              ops,
			"force_push_paths": forcePaths,
			"auto_sync_paths":  autoSyncPaths,
		})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := trees[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	t.Cleanup(owner.Close)
	return owner
}

// TestForcePushPullStagesIncomingReviewedMode: a reviewed-mode collaborator
// receiving a force-push gets the content staged in the inbox with a pending
// incoming change — the exact same path a normal push takes — and the real
// folder is untouched.
func TestForcePushPullStagesIncomingReviewedMode(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	trees := map[string]string{"a.txt": "forced-alpha"}
	owner := forcePushOwnerServer(t, trees,
		[]sync.Op{{Type: "upload", Path: "a.txt", Size: int64(len("forced-alpha"))}},
		[]string{"a.txt"}, nil, "collab", "pass")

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

	n, err := c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 staged change, got %d", n)
	}
	// Content staged in the inbox for review...
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "a.txt")); err != nil || string(b) != "forced-alpha" {
		t.Fatalf("inbox a.txt corrupt: %q %v", b, err)
	}
	// ...never applied to the real folder.
	if _, err := os.Stat(filepath.Join(localDir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("forced upload must not be applied before review")
	}
	changes, err := d.ListIncomingChanges(1)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 incoming change, got %d (%v)", len(changes), err)
	}
	if changes[0].Path != "a.txt" || changes[0].Status != "pending" {
		t.Fatalf("incoming change %+v, want a.txt pending", changes[0])
	}
}

// TestForcePushPullDeflectsEvenWhenOwnerApproved: a path the owner approved
// for unattended delivery is applied immediately, but a force-pushed path —
// even though it rides inside the same ops list — is deflected to the inbox as
// a pending incoming change instead of being applied (R22-04 transparency:
// force accelerates delivery, never skips review).
func TestForcePushPullDeflectsEvenWhenOwnerApproved(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	trees := map[string]string{"auto.txt": "auto-content", "forced.txt": "forced-content"}
	owner := forcePushOwnerServer(t, trees,
		[]sync.Op{
			{Type: "upload", Path: "auto.txt", Size: int64(len("auto-content"))},
			{Type: "upload", Path: "forced.txt", Size: int64(len("forced-content"))},
		},
		[]string{"forced.txt"}, []string{"auto.txt"}, "collab", "pass")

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

	n, err := c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 (1 owner-approved + 1 forced to review), got %d", n)
	}
	// Owner-approved op: applied immediately.
	if b, err := os.ReadFile(filepath.Join(localDir, "auto.txt")); err != nil || string(b) != "auto-content" {
		t.Fatalf("auto.txt should have been applied unattended: %q %v", b, err)
	}
	// Forced op: deflected to review, NOT auto-applied.
	if _, err := os.Stat(filepath.Join(localDir, "forced.txt")); !os.IsNotExist(err) {
		t.Fatalf("force-pushed path must not be auto-applied")
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "forced.txt")); err != nil || string(b) != "forced-content" {
		t.Fatalf("inbox forced.txt corrupt: %q %v", b, err)
	}
	changes, err := d.ListIncomingChanges(1)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 incoming change, got %d (%v)", len(changes), err)
	}
	if changes[0].Path != "forced.txt" || changes[0].Status != "pending" {
		t.Fatalf("incoming change %+v, want forced.txt pending", changes[0])
	}
}
func TestForcePushReplacesPriorIntent(t *testing.T) {
	f := newForcePushFixture(t)

	if err := f.database.EnqueueForcePush(f.project.ID, f.collabID, []string{"old.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := f.database.EnqueueForcePush(f.project.ID, f.collabID, []string{"new1.txt", "new2.txt"}); err != nil {
		t.Fatal(err)
	}

	got, err := f.database.TakeForcePushPaths(f.project.ID, f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	if len(got) != 2 || got[0] != "new1.txt" || got[1] != "new2.txt" {
		t.Fatalf("intent after re-enqueue %v, want [new1.txt new2.txt]", got)
	}

	again, err := f.database.TakeForcePushPaths(f.project.ID, f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("intent should be consumed once, got %v", again)
	}
}


