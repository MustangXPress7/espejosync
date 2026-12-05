package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// newTrashFixture builds the OWNER side of the trash feature: an owner
// project where the owner deletes files, which go to the owner's trash.
type trashFixture struct {
	database *db.Database
	handler  *TrashHandler
	project  *db.Project
	ownerID  int64
	collabID int64
	projDir  string
}

func newTrashFixture(t *testing.T) *trashFixture {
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

	return &trashFixture{
		database: d,
		handler:  &TrashHandler{Database: d, StorageRoot: filepath.Dir(projDir)},
		project:  project,
		ownerID:  owner.ID,
		collabID: collab.ID,
		projDir:  projDir,
	}
}

// trashFile parks rel into the fixture's project trash and registers the row,
// mirroring an owner delete (files go to owner's trash with owner's user_id).
func (f *trashFixture) trashFile(t *testing.T, rel string, content string) int64 {
	t.Helper()
	full := filepath.Join(f.projDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	tf, err := sync.TrashFile(f.projDir, rel)
	if err != nil {
		t.Fatal(err)
	}
	if tf == nil {
		t.Fatalf("TrashFile(%q) returned no entry", rel)
	}
	id, err := f.database.AddTrashItem(db.TrashItem{
		ProjectID:       f.project.ID,
		UserID:          f.ownerID, // owner's trash
		RemoteProjectID: 0,
		OriginalPath:    tf.OriginalPath,
		TrashPath:       filepath.Join(f.projDir, filepath.FromSlash(tf.TrashPath)),
		OriginalHash:    "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
		Size:            tf.Size,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *trashFixture) do(t *testing.T, method, path string, userID int64, body string) (*httptest.ResponseRecorder, map[string]interface{}) {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r = withUserID(r, userID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	var payload map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec, payload
}

func TestTrashOwnerSeesTheirTrash(t *testing.T) {
	f := newTrashFixture(t)
	id := f.trashFile(t, "docs/a.txt", "alpha")

	// Owner sees their own entry.
	rec, _ := f.do(t, "GET", "/api/trash?project_id="+strconv.FormatInt(f.project.ID, 10), f.ownerID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []db.TrashItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 {
		t.Fatalf("expected 1 item, got %d (%s)", len(payload.Items), rec.Body.String())
	}
	if payload.Items[0].OriginalPath != "docs/a.txt" {
		t.Fatalf("original_path = %q", payload.Items[0].OriginalPath)
	}
	if payload.Items[0].UserID != f.ownerID {
		t.Fatalf("trash item should belong to owner, got %d", payload.Items[0].UserID)
	}
	if payload.Items[0].ID != id {
		t.Fatalf("trash item ID mismatch: %d != %d", payload.Items[0].ID, id)
	}

	// Collaborator sees nothing.
	rec, _ = f.do(t, "GET", "/api/trash?project_id="+strconv.FormatInt(f.project.ID, 10), f.collabID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("collab list status = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 0 {
		t.Fatalf("collaborator should see no items, got %d", len(payload.Items))
	}
}

func TestTrashOwnerCanRestore(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "alpha")
	full := filepath.Join(f.projDir, "docs", "a.txt")
	if _, err := os.Stat(full); !os.IsNotExist(err) {
		t.Fatalf("file should be in the trash before restore: %v", err)
	}

	rec, payload := f.do(t, "POST", "/api/trash/restore", f.ownerID, `{"id":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body %s", rec.Code, rec.Body.String())
	}
	if payload["restored_path"] != "docs/a.txt" {
		t.Fatalf("restored_path = %v", payload["restored_path"])
	}
	got, err := os.ReadFile(full)
	if err != nil || string(got) != "alpha" {
		t.Fatalf("file not restored: %v %q", err, got)
	}
	// A restored entry no longer appears in the list.
	rec, _ = f.do(t, "GET", "/api/trash?project_id="+strconv.FormatInt(f.project.ID, 10), f.ownerID, "")
	var listed struct {
		Items []db.TrashItem `json:"items"`
	}
	json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Items) != 0 {
		t.Fatalf("restored entry still listed: %d", len(listed.Items))
	}
}

func TestTrashRestoreLandsBesideCollision(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "trashed")
	// Something else occupies the original spot; the restore must land beside
	// it instead of overwriting it (uniqueRestoreRel).
	full := filepath.Join(f.projDir, "docs", "a.txt")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("new content"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, payload := f.do(t, "POST", "/api/trash/restore", f.ownerID, `{"id":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body %s", rec.Code, rec.Body.String())
	}
	// Restored path should have a numeric suffix.
	if payload["restored_path"] == "docs/a.txt" {
		t.Fatalf("restored_path should have suffix to avoid collision, got %v", payload["restored_path"])
	}
	// Both files should exist now.
	orig := filepath.Join(f.projDir, "docs", "a.txt")
	restored := filepath.Join(f.projDir, payload["restored_path"].(string))
	if _, err := os.Stat(orig); err != nil {
		t.Fatalf("original file missing after restore with collision: %v", err)
	}
	if _, err := os.Stat(restored); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}
}

func TestTrashOwnerCanPurge(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "alpha")

	rec, _ := f.do(t, "POST", "/api/trash/purge", f.ownerID, `{"id":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("purge status = %d, body %s", rec.Code, rec.Body.String())
	}
	// Purged entry no longer appears.
	rec, _ = f.do(t, "GET", "/api/trash?project_id="+strconv.FormatInt(f.project.ID, 10), f.ownerID, "")
	var payload struct {
		Items []db.TrashItem `json:"items"`
	}
	json.Unmarshal(rec.Body.Bytes(), &payload)
	if len(payload.Items) != 0 {
		t.Fatalf("purged entry still listed: %d", len(payload.Items))
	}
	// File should be gone from disk.
	trashPath := filepath.Join(f.projDir, ".espejosync", "trash", "docs", "a.txt")
	if _, err := os.Stat(trashPath); !os.IsNotExist(err) {
		t.Fatalf("trashed file still exists on disk after purge")
	}
}

func TestTrashCollaboratorCannotRestore(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "alpha")

	// Collaborator tries to restore -> not found (404, same as owner with wrong ID)
	rec, _ := f.do(t, "POST", "/api/trash/restore", f.collabID, `{"id":1}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("collaborator restore should 404, got %d", rec.Code)
	}
}

func TestTrashCollaboratorCannotPurge(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "alpha")

	rec, _ := f.do(t, "POST", "/api/trash/purge", f.collabID, `{"id":1}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("collaborator purge should 404, got %d", rec.Code)
	}
}

func TestTrashListRejectsBadParams(t *testing.T) {
	f := newTrashFixture(t)
	f.trashFile(t, "docs/a.txt", "alpha")

	rec, _ := f.do(t, "GET", "/api/trash?project_id=invalid", f.ownerID, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad project_id should 400, got %d", rec.Code)
	}
}

func TestTrashForeignIdIsNotFound(t *testing.T) {
	f := newTrashFixture(t)
	// Create a second owner with their own project
	otherOwner, _ := f.database.CreateUser("otherowner", "pass", "admin", 0)
	otherProject, _ := f.database.CreateProject("other", "", filepath.Join(t.TempDir(), "other"), otherOwner.ID)
	f.database.AddProjectMember(otherProject.ID, f.collabID, "/", "rw")

	// First owner creates trash item (ID=1)
	f.trashFile(t, "docs/a.txt", "alpha")

	// Second owner's trash item directly in DB (ID=2) - simulate existing trash row
	// Use a fake trash path that won't be accessed since we 404 on ownership check first
	_, err := f.database.AddTrashItem(db.TrashItem{
		ProjectID:       otherProject.ID,
		UserID:          otherOwner.ID,
		RemoteProjectID: 0,
		OriginalPath:    "docs/b.txt",
		TrashPath:       `C:\fake\path\.espejosync\trash\docs\b.txt`,
		OriginalHash:    "hash",
		Size:            100,
	})
	if err != nil {
		t.Fatal(err)
	} // ID=2

	// First owner tries to restore second owner's trash item -> 404
	rec, _ := f.do(t, "POST", "/api/trash/restore", f.ownerID, `{"id":2}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("owner restoring other owner's trash should 404, got %d", rec.Code)
	}
}