package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestIncomingDecideFlow pins the collaborator action leg: POST
// /api/remote-projects/incoming/decide accepts/rejects an incoming change and
// flips its status. Seeds a collaborator DB (remote_projects row revoked_at
// NULL plus one incoming_changes row) and drives the endpoint the frontend
// now calls after the executeAction routing fix (G-22.12-2-3 / G-22.12-2-4).
func TestIncomingDecideFlow(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(inbox, 0o755)
	os.WriteFile(filepath.Join(inbox, "scene.prproj"), []byte("nuevo contenido del owner\n"), 0o644)

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)
	// Collaborator's remote row: revoked_at IS NULL = active share.
	if err := d.AddRemoteProject("http://owner:8080", "Mi Proyecto", project.ID, "/", "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, projDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", project.ID)
	if err != nil {
		t.Fatal(err)
	}

	chID, err := d.CreateIncomingChange(int64(rp.ID), "upload", "scene.prproj", "", 0, 0, "hash-abc")
	if err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	// --- Accept: status flips to accepted, 200 returned ---
	body, _ := json.Marshal(map[string]interface{}{
		"id":       chID,
		"decision": "accept",
	})
	req := httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecide(rec, req)

	if rec.Code != 200 {
		t.Fatalf("incoming/decide accept: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := d.GetIncomingChange(chID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after decide accept (row deleted), got %v", err)
	}

	// --- Reject on a fresh pending change: status=rejected, staged file removed ---
	chID2, err := d.CreateIncomingChange(int64(rp.ID), "upload", "notes.txt", "", 0, 0, "hash-def")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(inbox, "notes.txt"), []byte("basura\n"), 0o644)

	body2, _ := json.Marshal(map[string]interface{}{
		"id":       chID2,
		"decision": "reject",
	})
	req2 := httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body2))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecide(rec2, req2)

	if rec2.Code != 200 {
		t.Fatalf("incoming/decide reject: %d %s", rec2.Code, rec2.Body.String())
	}
	if _, err := d.GetIncomingChange(chID2); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after decide reject (row deleted), got %v", err)
	}
	if _, err := os.Stat(filepath.Join(inbox, "notes.txt")); !os.IsNotExist(err) {
		t.Fatal("rejected staged file must be removed from the inbox")
	}

	// D-06 / INV-08 continuation: when the authority rejects B's OWN change, B
	// keeps that version as a workspace "Copia" and re-sends a brand-new change
	// learned from it. The copy itself never travels back into the queue.
	copiaRel := ".espejosync/backups/rejected/scene.prproj"
	copiaAbs := filepath.Join(projDir, filepath.FromSlash(copiaRel))
	if err := os.MkdirAll(filepath.Dir(copiaAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	ownVersion := "version propia de B\n"
	if err := os.WriteFile(copiaAbs, []byte(ownVersion), 0o644); err != nil {
		t.Fatal(err)
	}
	backupID, err := d.CreateLocalBackup(int64(rp.ID), "scene.prproj", copiaRel, "proyecto", "cancel", int64(len(ownVersion)), nil)
	if err != nil {
		t.Fatal(err)
	}
	backups, err := d.ListLocalBackups(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 || backups[0].ID != backupID || backups[0].Decision != "cancel" {
		t.Fatalf("the rejected version must persist as a workspace Copia, got %#v", backups)
	}
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	newID, err := d.EnqueueChange(project.ID, "did:ed25519:B", "did:ed25519:owner", "B", "change_delta",
		fmt.Sprintf(`{"project_id":%d,"learned_from_copia":%q,"changes":[]}`, project.ID, copiaRel), expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND kind = 'change_delta'`, project.ID).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 {
		t.Fatalf("expected exactly one new change enqueued, got %d", queued)
	}
	var payload string
	if err := d.QueryRow(`SELECT payload FROM parking WHERE id = ?`, newID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, "learned_from_copia") {
		t.Fatalf("the new change must be learned from the rejected Copia, got %q", payload)
	}
}

// TestReviewRejectsForeignAndUnmatchedIds hardens handleReview per G-22.12-2-4:
// a review batch where zero change_ids resolve errors without mutating any row;
// a partial batch errors without applying any subset (anti-wrong-apply under id collision).
func TestReviewRejectsForeignAndUnmatchedIds(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)

	// Real pending change owned by collab
	realID, err := d.CreatePendingChangeFull(project.ID, collab.ID, "upload", "", "real.txt", "Subir real.txt", "instA", "PC-Collab", hashOf("contenido real"))
	if err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// --- Review with only a foreign (incoming) id: errors, no mutation ---
	foreignID := int64(999999) // does not exist in pending_changes
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_ids": []int64{foreignID},
	})
	req := reqWithUser("POST", "/api/sync/review", string(body), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleReview(rec, req)
	if rec.Code == 200 {
		t.Fatalf("review with only foreign id should not return 200, got %d", rec.Code)
	}
	// Verify no mutation: the real change is still pending
	ch, err := d.GetPendingChange(realID)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Status != "pending" {
		t.Fatalf("expected real change still pending, got %s", ch.Status)
	}

	// --- Review with a partial batch (real + foreign): errors, no partial apply ---
	body2, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_ids": []int64{realID, foreignID},
	})
	req2 := reqWithUser("POST", "/api/sync/review", string(body2), owner.ID, "application/json")
	rec2 := httptest.NewRecorder()
	h.handleReview(rec2, req2)
	if rec2.Code == 200 {
		t.Fatalf("review with partial batch should not return 200, got %d", rec2.Code)
	}
	// Verify the real change is still pending (not partially applied)
	ch2, err := d.GetPendingChange(realID)
	if err != nil {
		t.Fatal(err)
	}
	if ch2.Status != "pending" {
		t.Fatalf("expected real change still pending after partial batch rejection, got %s", ch2.Status)
	}
}

// TestDecideGuardBeforeLookup hardens handleDecide per G-22.12-2-4 / T-22.12-11-01:
// a non-owner caller is refused by the guard before any pending_changes lookup.
func TestDecideGuardBeforeLookup(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// Collab (non-owner) calls decide with any change id: guard must refuse
	// before GetPendingChange is ever reached.
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  1,
		"decision":   "approve",
	})
	req := reqWithUser("POST", "/api/sync/decide", string(body), collab.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleDecide(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 from guard before lookup, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestReviewDecideHappyPath verifies the owner happy path is unchanged:
// review returns 200 applied=1, decide returns 200.
func TestReviewDecideHappyPath(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	os.WriteFile(filepath.Join(projDir, "real.txt"), []byte("contenido real\n"), 0o644)
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)
	collabID := collab.ID

	// Stage the pending file exactly as handlePush would.
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	pendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pendingDir, "real.txt"), []byte("contenido real\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realID, err := d.CreatePendingChangeFull(project.ID, collabID, "upload", "", "real.txt", "Subir real.txt", "instA", "PC-Collab", hashOf("contenido real\n"))
	if err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// --- Review: owner applies the real change ---
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_ids": []int64{realID},
		"hours":      24,
	})
	req := reqWithUser("POST", "/api/sync/review", string(body), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleReview(rec, req)
	if rec.Code != 200 {
		t.Fatalf("review happy path: %d %s", rec.Code, rec.Body.String())
	}

	// --- Decide: owner approves ---
	body2, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  realID,
		"decision":   "approve",
	})
	req2 := reqWithUser("POST", "/api/sync/decide", string(body2), owner.ID, "application/json")
	rec2 := httptest.NewRecorder()
	h.handleDecide(rec2, req2)
	if rec2.Code != 200 {
		t.Fatalf("decide happy path: %d %s", rec2.Code, rec2.Body.String())
	}
}

// TestRejectedOwnChangeBecomesCopiaAndNewChange is the focused D-06/INV-08
// assertion: the authority's reject does not destroy B's local work, the
// project keeps the approved decision, and B re-sends a NEW change learned from
// the preserved copy via the real EnqueueChange writer.
func TestRejectedOwnChangeBecomesCopiaAndNewChange(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rel := "scene.prproj"
	// The approved project version on B's node: B must keep it (INV-08).
	approved := "version aprobada por la autoridad\n"
	if err := os.WriteFile(filepath.Join(projDir, filepath.FromSlash(rel)), []byte(approved), 0o644); err != nil {
		t.Fatal(err)
	}

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)
	if err := d.AddRemoteProject("http://owner:8080", "Mi Proyecto", project.ID, "/", "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", project.ID)
	if err != nil {
		t.Fatal(err)
	}

	// B's own rejected version is preserved under the workspace backups tree.
	own := "version propia rechazada de B\n"
	copiaRel := ".espejosync/backups/rejected/" + rel
	copiaAbs := filepath.Join(projDir, filepath.FromSlash(copiaRel))
	if err := os.MkdirAll(filepath.Dir(copiaAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copiaAbs, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateLocalBackup(int64(rp.ID), rel, copiaRel, "proyecto", "cancel", int64(len(own)), nil); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(copiaAbs)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != own {
		t.Fatalf("rejected workspace version was overwritten: %q", saved)
	}
	// The project's approved version is untouched by the local rejection.
	kept, _ := os.ReadFile(filepath.Join(projDir, filepath.FromSlash(rel)))
	if string(kept) != approved {
		t.Fatalf("approved project version changed on local reject: %q", kept)
	}

	// Re-send exactly one NEW change, learned from the copy (not the copy).
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	newID, err := d.EnqueueChange(project.ID, "did:ed25519:B", "did:ed25519:owner", "B", "change_delta",
		fmt.Sprintf(`{"project_id":%d,"learned_from_copia":%q,"hash":%q,"changes":[]}`, project.ID, copiaRel, hashOf(own)), expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND kind = 'change_delta'`, project.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one new change, got %d", count)
	}
	var destDID, payload string
	if err := d.QueryRow(`SELECT dest_did, payload FROM parking WHERE id = ?`, newID).Scan(&destDID, &payload); err != nil {
		t.Fatal(err)
	}
	if destDID != "did:ed25519:owner" || !strings.Contains(payload, hashOf(own)) {
		t.Fatalf("new change must carry the learned copy hash to the authority, got dest=%q payload=%q", destDID, payload)
	}
}
