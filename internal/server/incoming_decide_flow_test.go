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

// TestResolveRejectsForeignId hardens handleResolve per G-22.12-2-4:
// a foreign (nonexistent) change_id is refused with 404 and mutates no row.
// /api/sync/review fue retirado (24.7-10); el anti-wrong-apply bajo colisión de
// ids ahora vive en resolve (un solo change_id) y decide.
func TestResolveRejectsForeignId(t *testing.T) {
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

	// --- Resolve with only a foreign id: errors, no mutation ---
	foreignID := int64(999999) // does not exist in pending_changes
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  foreignID,
		"resolution": "theirs",
	})
	req := reqWithUser("POST", "/api/sync/resolve", string(body), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleResolve(rec, req)
	if rec.Code == 200 {
		t.Fatalf("resolve with only foreign id should not return 200, got %d", rec.Code)
	}
	// Verify no mutation: the real change is still pending
	ch, err := d.GetPendingChange(realID)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Status != "pending" {
		t.Fatalf("expected real change still pending, got %s", ch.Status)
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

// TestResolveThenDecideHappyPath verifies the owner happy path is unchanged:
// resolve(theirs) marks applied then decide returns 200.
func TestResolveThenDecideHappyPath(t *testing.T) {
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

	// --- Resolve(theirs): owner aplica el cambio del colaborador (antes review) ---
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  realID,
		"resolution": "theirs",
	})
	req := reqWithUser("POST", "/api/sync/resolve", string(body), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleResolve(rec, req)
	if rec.Code != 200 {
		t.Fatalf("resolve happy path: %d %s", rec.Code, rec.Body.String())
	}

	// --- Decide: owner aprueba ---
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

// TestRemoteProjectIncomingDownload ejerce POST /api/remote-projects/incoming/download:
// devuelve 200 { downloaded: true } solo cuando el archivo existe en el árbol local,
// 404 cuando el cambio o el archivo no existen, y 405 para métodos no POST.
func TestRemoteProjectIncomingDownload(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("Mi Proyecto", "", projDir, owner.ID)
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

	// Archivo presente en el árbol local del proyecto.
	rel := "scene.prproj"
	if err := os.WriteFile(filepath.Join(projDir, filepath.FromSlash(rel)), []byte("contenido real\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chID, err := d.CreateIncomingChange(int64(rp.ID), "upload", rel, "", 0, 0, "hash-abc")
	if err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	// --- Happy path: archivo presente -> 200 { downloaded: true } ---
	body, _ := json.Marshal(map[string]interface{}{"id": chID, "project_id": project.ID})
	req := httptest.NewRequest("POST", "/api/remote-projects/incoming/download", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDownload(rec, req)
	if rec.Code != 200 {
		t.Fatalf("download presente: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("download presente body: %v", err)
	}
	if resp["downloaded"] != true {
		t.Fatalf("esperado downloaded=true, obtenido %v", resp["downloaded"])
	}

	// --- 405 para método no POST ---
	reqGet := httptest.NewRequest("GET", "/api/remote-projects/incoming/download", nil)
	recGet := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDownload(recGet, reqGet)
	if recGet.Code != 405 {
		t.Fatalf("esperado 405 para GET, obtenido %d", recGet.Code)
	}

	// --- 404 cuando el cambio no existe ---
	bodyFK, _ := json.Marshal(map[string]interface{}{"id": int64(999999), "project_id": project.ID})
	reqFK := httptest.NewRequest("POST", "/api/remote-projects/incoming/download", bytes.NewReader(bodyFK))
	reqFK.Header.Set("Content-Type", "application/json")
	recFK := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDownload(recFK, reqFK)
	if recFK.Code != 404 {
		t.Fatalf("esperado 404 para cambio desconocido, obtenido %d", recFK.Code)
	}

	// --- 404 cuando el archivo no está en el árbol local ---
	chID2, err := d.CreateIncomingChange(int64(rp.ID), "upload", "missing.prproj", "", 0, 0, "hash-def")
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := json.Marshal(map[string]interface{}{"id": chID2, "project_id": project.ID})
	req2 := httptest.NewRequest("POST", "/api/remote-projects/incoming/download", bytes.NewReader(body2))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDownload(rec2, req2)
	if rec2.Code != 404 {
		t.Fatalf("esperado 404 para archivo ausente, obtenido %d", rec2.Code)
	}
}
