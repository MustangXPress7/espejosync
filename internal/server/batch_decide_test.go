package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestDecideAllIncoming pins the batch accept/reject endpoint: one call
// resolves every pending incoming change of a remote project — the first-sync
// and flood-cleanup path the UI exposes as "Aceptar todos"/"Rechazar todos".
func TestDecideAllIncoming(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projDir, ".espejosync", "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	if err := d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, projDir); err != nil {
		t.Fatal(err)
	}
	rp, _ := d.GetRemoteProject("http://owner:8080", project.ID)

	// Change 1: brand new file (no local copy).
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "nuevo.txt"), []byte("nuevo"), 0o644)
	if _, err := d.CreateIncomingChange(int64(rp.ID), "upload", "nuevo.txt", "", 5, 1, hashOf("nuevo")); err != nil {
		t.Fatal(err)
	}
	// Change 2: local edition conflicts (different content).
	os.WriteFile(filepath.Join(projDir, "editado.txt"), []byte("mi edit"), 0o644)
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "editado.txt"), []byte("version owner"), 0o644)
	if _, err := d.CreateIncomingChange(int64(rp.ID), "upload", "editado.txt", "", 13, 1, hashOf("version owner")); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	// ---- Aceptar todos (default conflict resolution: keep_both). ----
	body, _ := json.Marshal(map[string]interface{}{"remote_project_id": rp.ID, "decision": "accept"})
	req := httptest.NewRequest("POST", "/api/remote-projects/incoming/decide-all", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecideAll(rec, req)
	if rec.Code != 200 {
		t.Fatalf("decide-all accept: %d %s", rec.Code, rec.Body.String())
	}
	if b, _ := os.ReadFile(filepath.Join(projDir, "nuevo.txt")); string(b) != "nuevo" {
		t.Fatalf("nuevo.txt should be written through, got %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(projDir, "editado.txt")); string(b) != "version owner" {
		t.Fatalf("editado.txt should hold the owner version, got %q", b)
	}
	// keep_both preserves the local edition as <base>_local_<ts>.txt.
	matches, _ := filepath.Glob(filepath.Join(projDir, "editado_local_*.txt"))
	if len(matches) == 0 {
		t.Fatal("expected a keep_both local copy for the conflicting file")
	}
	backups, _ := d.ListLocalBackups(int64(rp.ID))
	if len(backups) == 0 {
		t.Fatal("expected a backup record for the conflict")
	}

	changes, _ := d.ListIncomingChanges(int64(rp.ID))
	if len(changes) != 0 {
		t.Fatalf("expected 0 incoming records after decide-all accept (rows deleted), got %d", len(changes))
	}

	// ---- Rechazar todos on a fresh pending change. ----
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "descarta.txt"), []byte("basura"), 0o644)
	descartaID, err := d.CreateIncomingChange(int64(rp.ID), "upload", "descarta.txt", "", 6, 1, hashOf("basura"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]interface{}{"remote_project_id": rp.ID, "decision": "reject"})
	req = httptest.NewRequest("POST", "/api/remote-projects/incoming/decide-all", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecideAll(rec, req)
	if rec.Code != 200 {
		t.Fatalf("decide-all reject: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".espejosync", "inbox", "descarta.txt")); !os.IsNotExist(err) {
		t.Fatal("rejected staged file must be removed from the inbox")
	}
	_, err = d.GetIncomingChange(descartaID)
	if err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after decide-all reject (row deleted), got %v", err)
	}
}

