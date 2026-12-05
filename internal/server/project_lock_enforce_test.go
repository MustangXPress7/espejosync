package server

// Principal-aware lock enforcement (22.12-03, D-14, F-22.12-04): a locked
// project refuses collaborator pushes with an actionable Spanish 4xx while
// the owner path stays untouched. The gate reuses the locked_until_synced
// flag on the owner's own projects row (BL-01: write side SetProjectLock,
// read side IsProjectLocked) — no new permission table or system.
//
// Topology note: the flag lives on the owner's projects row because the
// owner keeps no remote_projects row for its own projects
// (22.10-GAP-GHOST-REMOTE). Tests below assert the owner-DB shape directly
// (no seeded remote row); the legacy remote_projects write stays as a
// best-effort no-op for single-DB deployments.

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/sync"
)

// lockPushFixture reuses the exclusion push rig (same package): owner,
// rw collaborator, on-disk project, SyncHandler dispatch by path.
func newLockPushFixture(t *testing.T) *exclusionFixture {
	t.Helper()
	return newExclusionFixture(t)
}

// seedRemoteRow plants the collaborator-side remote_projects row the lock
// flag lives on (accept would create it in production).
func seedRemoteRow(t *testing.T, f *exclusionFixture) {
	t.Helper()
	if err := f.database.AddRemoteProject("http://owner:9091", f.project.Name, f.project.ID, f.projDir, "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
}

// pushUploadsAs mirrors exclusionFixture.pushUploads but lets the test pick
// the pushing principal (owner vs collaborator). Defined here so
// exclusions_test.go stays untouched.
func (f *exclusionFixture) pushUploadsAs(t *testing.T, userID int64, files map[string][]byte) (int, []byte) {
	t.Helper()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(f.project.ID, 10))
	mw.WriteField("instance_id", "instA")
	mw.WriteField("instance_name", "PC-Prueba")

	ops := make([]sync.Op, 0, len(files))
	manifest := sync.Manifest{}
	for path, content := range files {
		ops = append(ops, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
		manifest[path] = sync.FileMeta{Hash: shaHex(content), Size: int64(len(content))}
	}
	opsJSON, err := json.Marshal(ops)
	if err != nil {
		t.Fatal(err)
	}
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", manifest.Marshal())

	for path, content := range files {
		part, err := mw.CreateFormFile(path, filepath.Base(path))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = withUserID(req, userID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// TestProjectLockOwnerDBShape_BlocksWithoutRemoteRow (BL-01 regression):
// the owner keeps no remote_projects row for its own projects, so the gate
// must engage on the owner's projects row alone. Pre-fix this fails: the
// old read side counted remote_projects rows and the push went through (200).
func TestProjectLockOwnerDBShape_BlocksWithoutRemoteRow(t *testing.T) {
	f := newLockPushFixture(t)
	// No seedRemoteRow: this is the production owner-DB shape.
	if err := f.database.SetProjectLock(f.project.ID, true); err != nil {
		t.Fatal(err)
	}

	locked, err := f.database.IsProjectLocked(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !locked {
		t.Fatal("owner-DB lock: IsProjectLocked must be true with zero remote_projects rows")
	}

	code, raw := f.pushUploads(t, map[string][]byte{"clip/a.mp4": []byte("bytes del colaborador")})
	if code != http.StatusLocked {
		t.Fatalf("owner-DB locked collaborator push: expected 423, got %d (%s)", code, raw)
	}

	pending, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("locked push must stage nothing, got %d pending rows", len(pending))
	}
}

// TestProjectUnlockReopensPush (BL-01 unlock path): the explicit owner
// unlock transition reopens the push path; a non-owner unlock is refused.
func TestProjectUnlockReopensPush(t *testing.T) {
	f := newLockPushFixture(t)
	srv := &Server{database: f.database}

	if err := f.database.SetProjectLock(f.project.ID, true); err != nil {
		t.Fatal(err)
	}

	unlockReq := func(userID int64) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]interface{}{"project_id": f.project.ID})
		req := httptest.NewRequest("POST", "/api/projects/unlock", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.handleProjectUnlock(rec, withUserID(req, userID))
		return rec
	}

	if rec := unlockReq(f.collabID); rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner unlock: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := unlockReq(f.ownerID); rec.Code != http.StatusOK {
		t.Fatalf("owner unlock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	code, raw := f.pushUploads(t, map[string][]byte{"clip/a.mp4": []byte("bytes tras desbloqueo")})
	if code != http.StatusOK {
		t.Fatalf("post-unlock collaborator push: expected 200, got %d (%s)", code, raw)
	}
}

// TestProjectUnlockRouteThroughMux: the unlock route answers through the
// real mux behind gateMW (F-UAT-14 lesson) — 200 with cookie, 401 without.
func TestProjectUnlockRouteThroughMux(t *testing.T) {
	_, _, proj, mux, cookieVal := bootDIDFirstServer(t)

	rec := postMuxJSON(t, mux, "/api/projects/unlock", map[string]interface{}{"project_id": proj.ID}, cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("mux unlock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = postMuxJSON(t, mux, "/api/projects/unlock", map[string]interface{}{"project_id": proj.ID}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mux unlock without cookie: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// TestProjectLockRejectsLockedCollaboratorPush: with the flag set through
// the SetProjectLock mechanism, a collaborator push is refused with an
// actionable Spanish 423 before any staging (zero pending rows).
func TestProjectLockRejectsLockedCollaboratorPush(t *testing.T) {
	f := newLockPushFixture(t)
	seedRemoteRow(t, f)
	if err := f.database.SetProjectLock(f.project.ID, true); err != nil {
		t.Fatal(err)
	}

	code, raw := f.pushUploads(t, map[string][]byte{"clip/a.mp4": []byte("bytes del colaborador")})
	if code != http.StatusLocked {
		t.Fatalf("locked collaborator push: expected 423, got %d (%s)", code, raw)
	}
	if !strings.Contains(strings.ToLower(string(raw)), "bloque") {
		t.Fatalf("locked push must name the lock in Spanish, got %s", raw)
	}
	if !strings.Contains(string(raw), "Actualiza") {
		t.Fatalf("locked push must name the remedy (actualizar), got %s", raw)
	}

	pending, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("locked push must stage nothing, got %d pending rows", len(pending))
	}
}

// TestProjectLockAllowsPushWhenUnlocked: clearing the flag through the same
// mechanism reopens the push path — the flag (not something else) gates.
func TestProjectLockAllowsPushWhenUnlocked(t *testing.T) {
	f := newLockPushFixture(t)
	seedRemoteRow(t, f)
	if err := f.database.SetProjectLock(f.project.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.database.SetProjectLock(f.project.ID, false); err != nil {
		t.Fatal(err)
	}

	code, raw := f.pushUploads(t, map[string][]byte{"clip/a.mp4": []byte("bytes del colaborador")})
	if code != http.StatusOK {
		t.Fatalf("unlocked collaborator push: expected 200, got %d (%s)", code, raw)
	}
}

// TestProjectLockOwnerPushBypassesGate: with the flag set, the owner
// principal never meets the lock gate (member check answers first with its
// pre-existing 403 — never a 423). The owner keeps editing locally.
func TestProjectLockOwnerPushBypassesGate(t *testing.T) {
	f := newLockPushFixture(t)
	seedRemoteRow(t, f)
	if err := f.database.SetProjectLock(f.project.ID, true); err != nil {
		t.Fatal(err)
	}

	code, raw := f.pushUploadsAs(t, f.ownerID, map[string][]byte{"clip/a.mp4": []byte("bytes del owner")})
	if code == http.StatusLocked {
		t.Fatalf("owner principal must never hit the lock gate, got 423 (%s)", raw)
	}
}

// TestProjectLockHandlersKeepOwnerGuard: the lock/unlock control stays
// owner-only (T-22.12-08) — a non-owner gets 403, the owner 200.
func TestProjectLockHandlersKeepOwnerGuard(t *testing.T) {
	f := newLockPushFixture(t)
	srv := &Server{database: f.database}

	lockReq := func(userID int64) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]interface{}{"project_id": f.project.ID})
		req := httptest.NewRequest("POST", "/api/projects/lock", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.handleProjectLock(rec, withUserID(req, userID))
		return rec
	}

	if rec := lockReq(f.collabID); rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner lock: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := lockReq(f.ownerID); rec.Code != http.StatusOK {
		t.Fatalf("owner lock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// TestProjectLockRouteThroughMux: the lock route answers through the real
// mux behind gateMW (F-UAT-14 lesson) — 200 with cookie, 401 without.
func TestProjectLockRouteThroughMux(t *testing.T) {
	_, _, proj, mux, cookieVal := bootDIDFirstServer(t)

	rec := postMuxJSON(t, mux, "/api/projects/lock", map[string]interface{}{"project_id": proj.ID}, cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("mux lock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = postMuxJSON(t, mux, "/api/projects/lock", map[string]interface{}{"project_id": proj.ID}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mux lock without cookie: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// TestUnlockRequeuesBlockedBridgeItems: a 423 lock rejection reschedules the
// queued collaborator change to a future backoff slot. Clearing the lock
// through the real mux + gate cookie must make that item immediately due
// again, instead of waiting up to an hour for the next retry.
func TestUnlockRequeuesBlockedBridgeItems(t *testing.T) {
	srv, _, proj, mux, cookieVal := bootDIDFirstServer(t)
	if err := srv.database.EnqueueBridgePush(proj.ID, "src", "dst", `{}`, 0); err != nil {
		t.Fatalf("enqueue bridge push: %v", err)
	}
	items, err := srv.database.ListBridgeQueueForProject(proj.ID)
	if err != nil || len(items) == 0 {
		t.Fatalf("list bridge queue: err=%v items=%d", err, len(items))
	}
	itemID := items[0].ID
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if err := srv.database.IncrementParkingAttempt(itemID, "bridge_queues", future); err != nil {
		t.Fatalf("simulate 423 backoff: %v", err)
	}
	for _, e := range srv.database.GetDueBridge() {
		if e.ID == itemID {
			t.Fatalf("item %d was due before unlock — backoff fixture invalid", itemID)
		}
	}

	rec := postMuxJSON(t, mux, "/api/projects/unlock", map[string]interface{}{"project_id": proj.ID}, cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("mux unlock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Requeued int `json:"requeued"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode unlock response: %v", err)
	}
	if body.Requeued == 0 {
		t.Fatalf("unlock must requeue at least one parked bridge item: %s", rec.Body.String())
	}
	found := false
	for _, e := range srv.database.GetDueBridge() {
		if e.ID == itemID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("bridge item %d still not due after unlock", itemID)
	}
}


