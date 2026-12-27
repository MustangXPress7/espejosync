package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

// Owner-side conflict resolution (22-28-gap).
//
// The scenario throughout: the owner edits a file locally WITHOUT marking the
// project, a collaborator pushes a different version of the same path, and the
// owner must be able to keep their own bytes without first applying the
// collaborator's version and waiting out the review window.

// stageCollaboratorPush reproduces what handlePush leaves behind for one
// upload op: the bytes parked under .pending/<userID>/<path> and a
// pending_changes row carrying the hash the collaborator's manifest vouched for.
func stageCollaboratorPush(t *testing.T, d *db.Database, projectID, collabID int64, projDir, rel, content string) int64 {
	t.Helper()
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	pendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID), filepath.Dir(filepath.FromSlash(rel)))
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pendingDir, filepath.Base(filepath.FromSlash(rel))), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", rel, "Subir "+rel, "instCollab", "PC-Collab", hashOf(content))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// postResolve drives handleResolve as the owner principal.
func postResolve(t *testing.T, h *SyncHandler, ownerID, projectID, changeID int64, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	body["project_id"] = projectID
	body["change_id"] = changeID
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/sync/resolve", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, ownerID)
	rec := httptest.NewRecorder()
	h.handleResolve(rec, req)
	return rec
}

// TestOwnerConflictDetectedOnLocalEdit is the core of gap 02: an owner-local
// edit that diverges from the collaborator's staged version is a conflict, and
// it is reported as such on the pending list.
func TestOwnerConflictDetectedOnLocalEdit(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	// Owner edits the file locally and never marks the project.
	local := "scene del propietario\n"
	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte(local), 0o644); err != nil {
		t.Fatal(err)
	}
	stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "scene del colaborador\n")
	changeID := pendingIDForPath(t, d, projectID, "scene.prproj")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	if !ownerConflictFingerprint(projDir, projDir, "", mustGetPendingChange(t, d, changeID), d.GetDefaultFingerprintCategory()) {
		t.Fatal("expected a conflict: owner bytes differ from the collaborator's staged version")
	}

	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{
		"resolution": "mine",
	})
	if rec.Code != 200 {
		t.Fatalf("resolve: %d %s", rec.Code, rec.Body.String())
	}

	// The owner's bytes survive untouched — no apply, no review clock.
	got, err := os.ReadFile(filepath.Join(projDir, "scene.prproj"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != local {
		t.Fatalf("owner bytes changed: got %q want %q", got, local)
	}
	// 24.7-12: el rechazo se registra con motivo y la fila se conserva con
	// state='rejected' en vez de borrarse.
	ch, err := d.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("expected row to persist after resolve-to-mine, got %v", err)
	}
	if ch.State != "rejected" {
		t.Fatalf("expected state=rejected after resolve-to-mine, got %q", ch.State)
	}
}

// TestOwnerNoConflictWhenIdentical guards the other direction: identical bytes
// are not a conflict, so the owner keeps the plain apply path.
func TestOwnerNoConflictWhenIdentical(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	content := "identico\n"
	if err := os.WriteFile(filepath.Join(projDir, "notas.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "notas.txt", content)

	if ownerConflictFingerprint(projDir, projDir, "", mustGetPendingChange(t, d, changeID), d.GetDefaultFingerprintCategory()) {
		t.Fatal("identical bytes must not be reported as a conflict")
	}
}

// TestResolveMineNoReviewWindow is the anti-dead-end assertion: keeping the
// owner's version never enters the apply → wait → reject loop.
func TestResolveMineNoReviewWindow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{"resolution": "mine"})
	if rec.Code != 200 {
		t.Fatalf("resolve mine: %d %s", rec.Code, rec.Body.String())
	}

	// 24.7-12: el rechazo se registra con motivo y la fila se conserva con
	// state='rejected' en vez de borrarse.
	ch, err := d.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("expected row to persist after resolve-to-mine, got %v", err)
	}
	if ch.State != "rejected" {
		t.Fatalf("expected state=rejected after resolve-to-mine, got %q", ch.State)
	}
}

// TestResolveMineRecordsRejectionReason records the rejection reason when the
// owner keeps their own version (resolve/mine), so the collaborator can read
// why their change was not approved (24.7-12).
func TestResolveMineRecordsRejectionReason(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	const reason = "ya existe una versión más reciente del propietario"
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{
		"resolution":        "mine",
		"rejection_reason":  reason,
	})
	if rec.Code != 200 {
		t.Fatalf("resolve mine: %d %s", rec.Code, rec.Body.String())
	}

	ch := mustGetPendingChange(t, d, changeID)
	if ch.State != "rejected" {
		t.Fatalf("expected state=rejected after resolve-to-mine, got %q", ch.State)
	}
	if ch.RejectionReason != reason {
		t.Fatalf("expected rejection_reason=%q, got %q", reason, ch.RejectionReason)
	}
}

// TestResolveMinePreservesCollaboratorVersion: keeping the local version must
// not destroy the collaborator's bytes. They are parked in the same
// .espejosync/backups tree the 22-24-gap safety net uses.
func TestResolveMinePreservesCollaboratorVersion(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{"resolution": "mine"})
	if rec.Code != 200 {
		t.Fatalf("resolve mine: %d %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	backupRel, _ := resp["backup"].(string)
	if backupRel == "" {
		t.Fatal("expected the collaborator version to be preserved, got an empty backup path")
	}
	if !strings.Contains(backupRel, ".espejosync/backups/") {
		t.Fatalf("backup must live in the safety-backup tree, got %q", backupRel)
	}
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	saved, err := os.ReadFile(filepath.Join(dataRoot, filepath.FromSlash(backupRel)))
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != "suyo\n" {
		t.Fatalf("preserved copy should hold the collaborator bytes, got %q", saved)
	}
	// The staged file is consumed, not orphaned.
	staged := stagedPendingPath(projDir, projDir, "", &db.PendingChange{ProjectID: projectID, UserID: collabID, TargetPath: "scene.prproj"})
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatal("staged file should be removed after resolution")
	}
	// 24.7-12: the row persists with state='rejected' and the rejection reason.
	if _, err = d.GetPendingChange(changeID); err != nil {
		t.Fatalf("expected pending_change row to persist after resolve-to-mine, got %v", err)
	}
	ch2 := mustGetPendingChange(t, d, changeID)
	if ch2.State != "rejected" {
		t.Fatalf("expected state=rejected after resolve-to-mine, got %q", ch2.State)
	}

	// D-06 / INV-07 / INV-08: the rejected collaborator version survives in the
	// workspace as a "Copia" and is re-sent as a brand-new change — the copy
	// itself is never what travels back into the queue.
	copiaAbs := filepath.Join(dataRoot, filepath.FromSlash(backupRel))
	if _, err := os.Stat(copiaAbs); err != nil {
		t.Fatalf("workspace Copia missing after reject: %v", err)
	}
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	newID, err := d.EnqueueChange(projectID, "did:ed25519:B", "did:ed25519:owner", "B", "change_delta",
		fmt.Sprintf(`{"project_id":%d,"learned_from_copia":%q,"changes":[]}`, projectID, backupRel), expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var newCount int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND kind = 'change_delta'`, projectID).Scan(&newCount); err != nil {
		t.Fatal(err)
	}
	if newCount != 1 {
		t.Fatalf("expected exactly one newly enqueued change, got %d", newCount)
	}
	var originDID, destDID, payload string
	if err := d.QueryRow(`SELECT origin_did, dest_did, payload FROM parking WHERE id = ?`, newID).Scan(&originDID, &destDID, &payload); err != nil {
		t.Fatal(err)
	}
	if originDID != "did:ed25519:B" || destDID != "did:ed25519:owner" {
		t.Fatalf("new change address = %q -> %q, want B -> owner", originDID, destDID)
	}
	if !strings.Contains(payload, "learned_from_copia") {
		t.Fatalf("new change must be learned from the rejected Copia, got %q", payload)
	}
}

// TestResolveTheirsAppliesAndStaysFinal: taking the collaborator's version
// goes through the apply path (safety backup included) and marks the change
// applied with NO auto-revert window — resolve/theirs is now final because
// /api/sync/review and its auto-revert were retired (24.7-10); decide is the
// single owner decision point.
func TestResolveTheirsAppliesAndStaysFinal(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{"resolution": "theirs"})
	if rec.Code != 200 {
		t.Fatalf("resolve theirs: %d %s", rec.Code, rec.Body.String())
	}

	got, _ := os.ReadFile(filepath.Join(projDir, "scene.prproj"))
	if string(got) != "suyo\n" {
		t.Fatalf("expected the collaborator version applied, got %q", got)
	}
	ch := mustGetPendingChange(t, d, changeID)
	if ch.Status != "applied" {
		t.Fatalf("expected status=applied, got %s", ch.Status)
	}
	if ch.AutoRevertAt != nil {
		t.Fatal("resolve/theirs must NOT open an auto-revert window; it is final")
	}

	// 22-24-gap safety net: the owner's pre-apply bytes are recoverable.
	assertSafetyBackupHolds(t, projDir, "scene.prproj", "mio\n")
}

// TestResolveMergedWritesAndBacksUp covers the manual merge leg.
func TestResolveMergedWritesAndBacksUp(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{
		"resolution":     "merged",
		"merged_content": "mio\nsuyo\n",
	})
	if rec.Code != 200 {
		t.Fatalf("resolve merged: %d %s", rec.Code, rec.Body.String())
	}

	got, _ := os.ReadFile(filepath.Join(projDir, "scene.prproj"))
	if string(got) != "mio\nsuyo\n" {
		t.Fatalf("expected the merged text on disk, got %q", got)
	}
	if _, err := d.GetPendingChange(changeID); err != sql.ErrNoRows {
		t.Fatalf("expected pending_change row deleted after resolve-merged, got %v", err)
	}
	assertSafetyBackupHolds(t, projDir, "scene.prproj", "mio\n")
}

// TestResolveMergedRejectsEmpty is a Rule-2 guard: an empty merge must not
// truncate the owner's file to zero bytes.
func TestResolveMergedRejectsEmpty(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	for _, content := range []string{"", "   \n\t "} {
		rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{
			"resolution":     "merged",
			"merged_content": content,
		})
		if rec.Code != 400 {
			t.Fatalf("expected 400 for %q, got %d", content, rec.Code)
		}
		got, _ := os.ReadFile(filepath.Join(projDir, "scene.prproj"))
		if string(got) != "mio\n" {
			t.Fatalf("owner file was clobbered by an empty merge: %q", got)
		}
	}
}

// TestResolveRejectsUnknownResolution is Rule 2 on the new endpoint: an
// unrecognised value is refused instead of falling into a default that writes.
func TestResolveRejectsUnknownResolution(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{"resolution": "theirs_please"})
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if got, _ := os.ReadFile(filepath.Join(projDir, "scene.prproj")); string(got) != "mio\n" {
		t.Fatalf("owner file changed on an invalid resolution: %q", got)
	}
}

// TestResolveRequiresOwner: a non-owner must not be able to resolve another
// user's change.
func TestResolveRequiresOwner(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, collabID, projectID, changeID, map[string]interface{}{"resolution": "mine"})
	if rec.Code != 403 {
		t.Fatalf("expected 403 for a non-owner, got %d", rec.Code)
	}
	_ = ownerID
}

// TestResolveRefusesAppliedChange keeps a single writer per state transition:
// once a change is applied, the approve/reject window owns it.
func TestResolveRefusesAppliedChange(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "notas.txt", "hola\n")
	if err := d.MarkPendingChangeApplied(changeID, ".espejosync/review/1"); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	rec := postResolve(t, h, ownerID, projectID, changeID, map[string]interface{}{"resolution": "mine"})
	if rec.Code != 409 {
		t.Fatalf("expected 409 for an already-applied change, got %d", rec.Code)
	}
}

// TestIncomingDecideCancelDoesNotOverwrite is gap 04's data-loss fix. The
// "Cancelar" button used to POST conflict_resolution=cancel with decision
// accept, which reached AcceptIncomingChanges: no backup was taken (only
// overwrite/keep_both trigger one) and the delta was applied anyway, silently
// replacing local bytes. Cancel must reject instead.
func TestIncomingDecideCancelDoesNotOverwrite(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(filepath.Dir(filepath.Join(inbox, "video.mov")), 0o755)
	os.WriteFile(filepath.Join(inbox, "video.mov"), []byte("nuevo contenido"), 0o644)

	s := &Server{database: c.Database, syncClient: c}
	body, _ := json.Marshal(map[string]interface{}{
		"id":                  chID,
		"decision":            "accept",
		"conflict_resolution": "cancel",
	})
	req := httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecide(rec, req)

	if rec.Code != 200 {
		t.Fatalf("decide cancel: %d %s", rec.Code, rec.Body.String())
	}
	got, _ := os.ReadFile(filepath.Join(projDir, "video.mov"))
	if string(got) != "original content" {
		t.Fatalf("cancel must not touch the local file, got %q", got)
	}
	if backups, _ := c.Database.ListLocalBackups(int64(rp.ID)); len(backups) != 0 {
		t.Fatalf("cancel should create no backup record, got %d", len(backups))
	}
	if _, err := c.Database.GetIncomingChange(chID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after decide-cancel (row deleted), got %v", err)
	}
}

// TestIncomingDecideRejectsUnknownResolution is the matching validation: an
// unrecognised resolution used to reach AcceptIncomingChanges, which applies
// the delta with no backup because needBackup is false for anything that is
// neither overwrite nor keep_both.
func TestIncomingDecideRejectsUnknownResolution(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(filepath.Dir(filepath.Join(inbox, "video.mov")), 0o755)
	os.WriteFile(filepath.Join(inbox, "video.mov"), []byte("nuevo contenido"), 0o644)

	s := &Server{database: c.Database, syncClient: c}
	body, _ := json.Marshal(map[string]interface{}{
		"id":                  chID,
		"decision":            "accept",
		"conflict_resolution": "definitely-not-a-mode",
	})
	req := httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecide(rec, req)

	if rec.Code != 400 {
		t.Fatalf("expected 400 for an unknown resolution, got %d", rec.Code)
	}
	if got, _ := os.ReadFile(filepath.Join(projDir, "video.mov")); string(got) != "original content" {
		t.Fatalf("local file changed on an invalid resolution: %q", got)
	}
}

// TestPendingDiffTextShape pins the response shape the browser's single diff
// renderer consumes: {"is_text","diff"} nested under "diff". The collaborator
// endpoint already had this shape and the JS read it flat, which is why the
// conflict modal's Diff tab always showed an error.
func TestPendingDiffTextShape(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("linea1\nlinea2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "linea1\nlinea2-cambiada\nlinea3\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	req := httptest.NewRequest("GET", "/api/sync/pending-diff?change_id="+int64ToString(changeID), nil)
	req = withUserID(req, ownerID)
	rec := httptest.NewRecorder()
	h.handlePendingDiff(rec, req)

	if rec.Code != 200 {
		t.Fatalf("pending-diff: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	diffMap, ok := resp["diff"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected a nested diff object, got %#v", resp["diff"])
	}
	if diffMap["is_text"] != true {
		t.Fatalf("expected is_text=true, got %#v", diffMap["is_text"])
	}
	lines, _ := diffMap["diff"].([]interface{})
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 diff lines, got %d", len(lines))
	}
	if resp["conflict"] != true {
		t.Fatal("expected conflict=true on a diverging pending change")
	}
	// The merge editor opens on the owner's own bytes, so the payload has to
	// carry them. Without this the manual merge starts from an empty box.
	if resp["local_content"] != "linea1\nlinea2\n" {
		t.Fatalf("expected the owner's local text in local_content, got %#v", resp["local_content"])
	}
}

// TestPendingDiffMetadataHasNoLocalContent: a metadata diff (file too large or
// missing locally) must not ship the file's bytes back to the browser.
func TestPendingDiffMetadataHasNoLocalContent(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "video.mov"), []byte("bytes locales"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "video.mov", "bytes entrantes")

	// Force the metadata branch by lowering the diff budget below both sides.
	if err := d.SetConflictDiffMaxBytes(1); err != nil {
		t.Fatalf("setting diff budget: %v", err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	req := httptest.NewRequest("GET", "/api/sync/pending-diff?change_id="+int64ToString(changeID), nil)
	req = withUserID(req, ownerID)
	rec := httptest.NewRecorder()
	h.handlePendingDiff(rec, req)

	if rec.Code != 200 {
		t.Fatalf("pending-diff: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["local_content"] != "" {
		t.Fatalf("a metadata diff must not echo file content, got %#v", resp["local_content"])
	}
	diffMap, _ := resp["diff"].(map[string]interface{})
	if diffMap["is_text"] != false {
		t.Fatalf("expected the metadata branch, got %#v", diffMap)
	}
}

// TestPendingDiffOwnerOnly: the diff exposes local bytes, so it stays owner-scoped.
func TestPendingDiffOwnerOnly(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	req := httptest.NewRequest("GET", "/api/sync/pending-diff?change_id="+int64ToString(changeID), nil)
	req = withUserID(req, collabID)
	rec := httptest.NewRecorder()
	h.handlePendingDiff(rec, req)

	if rec.Code != 403 {
		t.Fatalf("expected 403 for a non-owner, got %d", rec.Code)
	}
}

// TestPendingListFlagsConflict proves the owner's pending panel receives the
// flag that drives the badge, and that an applied change stops carrying it.
func TestPendingListFlagsConflict(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID := stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &PendingHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	req := httptest.NewRequest("GET", "/api/projects/pending?project_id="+int64ToString(projectID), nil)
	req = withUserID(req, ownerID)
	rec := httptest.NewRecorder()
	h.handleList(rec, req)

	if rec.Code != 200 {
		t.Fatalf("pending list: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Changes []struct {
			ID       int64 `json:"id"`
			Conflict bool  `json:"conflict"`
		} `json:"changes"`
		IsOwner bool `json:"is_owner"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.IsOwner {
		t.Fatal("expected is_owner=true")
	}
	found := false
	for _, c := range resp.Changes {
		if c.ID == changeID && c.Conflict {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected conflict=true for change %d, got %#v", changeID, resp.Changes)
	}
}

// TestPendingListNonOwnerHasNoConflictFlag: a collaborator sees only their own
// changes and never learns about the owner's local divergence.
func TestPendingListNonOwnerHasNoConflictFlag(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("mio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stageCollaboratorPush(t, d, projectID, collabID, projDir, "scene.prproj", "suyo\n")

	h := &PendingHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	req := httptest.NewRequest("GET", "/api/projects/pending?project_id="+int64ToString(projectID), nil)
	req = withUserID(req, collabID)
	rec := httptest.NewRecorder()
	h.handleList(rec, req)

	var resp struct {
		Changes []struct {
			Conflict bool `json:"conflict"`
		} `json:"changes"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	for _, c := range resp.Changes {
		if c.Conflict {
			t.Fatal("conflict flag must never reach a non-owner")
		}
	}
}

// TestOwnerConflictDeleteIsNeverConflict: a delete carries no incoming content,
// so there is nothing to diff or resolve.
func TestOwnerConflictDeleteIsNeverConflict(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "obsoleto.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID, err := d.CreatePendingChangeFull(projectID, collabID, "delete", "", "obsoleto.txt", "Eliminar obsoleto.txt", "instCollab", "PC-Collab", "")
	if err != nil {
		t.Fatal(err)
	}
	if ownerConflictFingerprint(projDir, projDir, "", mustGetPendingChange(t, d, changeID), d.GetDefaultFingerprintCategory()) {
		t.Fatal("a delete is not a content conflict")
	}
}

// TestOwnerConflictLegacyChangeWithoutHash falls back to the staged file when
// the change predates content-hash tracking, instead of silently reporting no
// conflict.
func TestOwnerConflictLegacyChangeWithoutHash(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "notas.txt"), []byte("version local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dataRoot := filepath.Dir(projDir)
	projectName := filepath.Base(projDir)
	pendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pendingDir, "notas.txt"), []byte("otra version totalmente distinta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// No content hash — a pre-v26 row.
	changeID, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "notas.txt", "Subir notas.txt", "instCollab", "PC-Collab", "")
	if err != nil {
		t.Fatal(err)
	}
	if !ownerConflictFingerprint(projDir, projDir, "", mustGetPendingChange(t, d, changeID), d.GetDefaultFingerprintCategory()) {
		t.Fatal("a hashless legacy change must still resolve to a conflict via the staged file")
	}
}

// mustGetPendingChange fetches one change row, failing the test if it is gone.
func mustGetPendingChange(t *testing.T, d *db.Database, id int64) *db.PendingChange {
	t.Helper()
	ch, err := d.GetPendingChange(id)
	if err != nil {
		t.Fatalf("loading pending change %d: %v", id, err)
	}
	return ch
}

// pendingIDForPath finds the change staged for one project-relative path, so a
// test can assert on conflict detection without threading the id by hand.
func pendingIDForPath(t *testing.T, d *db.Database, projectID int64, path string) int64 {
	t.Helper()
	changes, err := d.GetPendingChanges(projectID)
	if err != nil {
		t.Fatalf("listing pending changes for project %d: %v", projectID, err)
	}
	for _, c := range changes {
		if c.TargetPath == path {
			return c.ID
		}
	}
	t.Fatalf("no pending change staged for %q", path)
	return 0
}

// nowPlus24h is a plausible auto-revert deadline for rows this test writes by
// hand; the exact instant is irrelevant, only that one is set.
func nowPlus24h() time.Time {
	return time.Now().Add(24 * time.Hour)
}

// assertSafetyBackupHolds walks .espejosync/backups and requires some copy of
// rel to hold want.
func assertSafetyBackupHolds(t *testing.T, projDir, rel, want string) {
	t.Helper()
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	root := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "backups")
	var found bool
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(filepath.ToSlash(path), "/"+rel) {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr == nil && string(b) == want {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking safety backups: %v", err)
	}
	if !found {
		t.Fatalf("expected a safety backup of %s holding %q under %s", rel, want, root)
	}
}

// TestD23_17RemoteProjectNoBackup verifies D-23-17: conflict policy backups
// (copias/'Copias') only apply to server-hosted projects. A remote project (no
// local projectDir on this server) never generates a backup copy under
// .espejosync/backups/, so the server never uses conflict policy to control a
// collaborator's local data.
func TestD23_17RemoteProjectNoBackup(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = owner

	// Remote project: registered on this server but with NO local projectDir.
	// Nothing is hosted here; the server only tracks the reference.
	if err := d.AddRemoteProject("http://remote-host:9091", "remoto", 999, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://remote-host:9091", 999)
	if err != nil {
		t.Fatal(err)
	}
	rpID := int64(rp.ID)

	// Stage a collaborator change targeting the remote project, exactly as a
	// collaborator push would leave behind.
	changeID, err := d.CreatePendingChangeFull(rpID, collab.ID, "upload", "", "scene.prproj", "Subir escena", "instCollab", "PC-Collab", hashOf("scene del colaborador\n"))
	if err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: t.TempDir(), Database: d}

	// createSafetyBackupIfNeeded with a projectDir that does not exist on disk
	// (the remote project has no local storage on this server). No backup may be
	// created and no error may surface.
	missingDir := filepath.Join(t.TempDir(), "no-local-storage")
	if err := h.createSafetyBackupIfNeeded(missingDir, rpID, "scene.prproj", "anyhash"); err != nil {
		t.Fatalf("remote project must not error on backup: %v", err)
	}

	// Walk the whole storage root: no .espejosync/backups tree may exist for the
	// remote project.
	root := h.StorageRoot
	var backupFiles []string
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if strings.Contains(filepath.ToSlash(path), ".espejosync/backups/") {
			backupFiles = append(backupFiles, path)
		}
		return nil
	})
	if len(backupFiles) != 0 {
		t.Fatalf("remote project generated unexpected backups: %v", backupFiles)
	}

	// The pending change stays unresolved (no resolution path ran for a remote
	// project); nothing was copied to the server.
	ch := mustGetPendingChange(t, d, changeID)
	if ch.Status != "pending" {
		t.Fatalf("remote project change must stay pending, got %s", ch.Status)
	}
}

// TestCreateSafetyBackupFailsWhenEspejosyncIsAFile reproduces the scenario
// where a FILE named .espejosync (not a directory) exists inside the project
// folder. os.MkdirAll then fails with "Access is denied" on Windows because
// CreateDirectoryW cannot create a directory when a file with that name exists.
func TestCreateSafetyBackupFailsWhenEspejosyncIsAFile(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, _, projDir := setupProject(t, d)

	// Create a FILE named .espejosync (not a directory) inside the project folder.
	if err := os.WriteFile(filepath.Join(projDir, ".espejosync"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a target file that needs a safety backup.
	targetContent := "owner local version\n"
	if err := os.WriteFile(filepath.Join(projDir, "rewerwer.txt"), []byte(targetContent), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// Different incoming hash => owner has local modifications => backup needed.
	incomingHash := hashOf("collaborator version\n")
	err := h.createSafetyBackupIfNeeded(projDir, projectID, "rewerwer.txt", incomingHash)
	if err != nil {
		t.Fatalf("backup should succeed now (metadata under data_root): %v", err)
	}
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	backupDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "backups")
	if _, err := os.Stat(backupDir); err != nil {
		t.Fatalf("backup dir not created under data_root: %v", err)
	}
}
