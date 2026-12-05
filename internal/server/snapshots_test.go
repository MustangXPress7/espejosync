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
)

// setupSnapshotFixture: project + owner; returns handler dirs and deps.
func setupSnapshotFixture(t *testing.T) (*Server, *db.Project, int64, string) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("media", "", projDir, owner.ID)

	var cfg Config
	cfg.Storage.RootPath = filepath.Dir(projDir)
	s := &Server{database: d, config: cfg}
	return s, project, owner.ID, projDir
}

func TestSnapshotCreateListRestoreDelete(t *testing.T) {
	s, project, ownerID, projDir := setupSnapshotFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Canonical tree with some content (note: .pending/ must be skipped).
	os.MkdirAll(filepath.Join(projDir, "media"), 0o755)
	os.WriteFile(filepath.Join(projDir, "media", "a.wav"), bytes.Repeat([]byte("A"), 500), 0o644)
	os.WriteFile(filepath.Join(projDir, "readme.md"), []byte("v1"), 0o644)
	os.MkdirAll(filepath.Join(projDir, ".pending", "2"), 0o755)
	os.WriteFile(filepath.Join(projDir, ".pending", "2", "draft.txt"), []byte("pending"), 0o644)

	// ---- create ----
	rec := httptest.NewRecorder()
	r := reqWithUser("POST", "/api/projects/snapshot",
		`{"project_id":`+pid+`,"name":"cp1"}`, ownerID, "application/json")
	s.snapshotCreate(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Files int   `json:"files"`
		Bytes int64 `json:"bytes"`
	}
	json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Files != 2 { // readme.md + media/a.wav; .pending never included
		t.Fatalf("snapshot captured %d files, want 2", created.Files)
	}
	if _, err := os.Stat(filepath.Join(projDir, ".espejosync", "snapshots", "cp1", "media", "a.wav")); err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}

	// ---- list ----
	rec = httptest.NewRecorder()
	r = reqWithUser("GET", "/api/projects/snapshots?project_id="+pid, "", ownerID, "")
	s.snapshotList(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var listed struct {
		Snapshots []struct {
			Name  string `json:"name"`
			Files int    `json:"files"`
		} `json:"snapshots"`
	}
	json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Snapshots) != 1 || listed.Snapshots[0].Name != "cp1" {
		t.Fatalf("list: %v", listed.Snapshots)
	}

	// ---- mutate tree ----
	os.WriteFile(filepath.Join(projDir, "readme.md"), []byte("v2-EDITED"), 0o644)
	os.WriteFile(filepath.Join(projDir, "media", "b.wav"), []byte("NEW"), 0o644)
	os.Remove(filepath.Join(projDir, "media", "a.wav"))

	// ---- restore ----
	rec = httptest.NewRecorder()
	r = reqWithUser("POST", "/api/projects/snapshot/restore",
		`{"project_id":`+pid+`,"name":"cp1"}`, ownerID, "application/json")
	s.snapshotRestore(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore: %d (%s)", rec.Code, rec.Body.String())
	}
	var restored struct {
		Safety string `json:"safety_snapshot"`
	}
	json.Unmarshal(rec.Body.Bytes(), &restored)
	if restored.Safety == "" {
		t.Fatal("restore should record a safety snapshot name")
	}

	// contents must equal the snapshot's
	if got, _ := os.ReadFile(filepath.Join(projDir, "readme.md")); string(got) != "v1" {
		t.Fatalf("readme.md after restore: %q", got)
	}
	if _, err := os.Stat(filepath.Join(projDir, "media", "b.wav")); !os.IsNotExist(err) {
		t.Fatal("b.wav (not in snapshot) should be gone after restore")
	}
	if got, _ := os.ReadFile(filepath.Join(projDir, "media", "a.wav")); !bytes.Equal(got, bytes.Repeat([]byte("A"), 500)) {
		t.Fatal("a.wav not restored from snapshot")
	}
	// safety snapshot must exist and capture post-mutation state
	if got, _ := os.ReadFile(filepath.Join(projDir, ".espejosync", "snapshots", restored.Safety, "readme.md")); string(got) != "v2-EDITED" {
		t.Fatal("safety snapshot did not capture pre-restore state")
	}

	// ---- delete ----
	rec = httptest.NewRecorder()
	r = reqWithUser("POST", "/api/projects/snapshot/delete",
		`{"project_id":`+pid+`,"name":"cp1"}`, ownerID, "application/json")
	s.snapshotDelete(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".espejosync", "snapshots", "cp1")); !os.IsNotExist(err) {
		t.Fatal("snapshot dir still present after delete")
	}
}

func TestSnapshotPermissionsAndNameGuard(t *testing.T) {
	s, project, ownerID, _ := setupSnapshotFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// stranger who is not the owner and not admin cannot create
	stranger, _ := s.database.CreateUser("stranger", "pass", "user", 0)
	rec := httptest.NewRecorder()
	r := reqWithUser("POST", "/api/projects/snapshot",
		`{"project_id":`+pid+`,"name":"x"}`, stranger.ID, "application/json")
	s.snapshotCreate(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner create: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// name traversal rejected at the regex
	rec = httptest.NewRecorder()
	r = reqWithUser("POST", "/api/projects/snapshot",
		`{"project_id":`+pid+`,"name":"../evil"}`, ownerID, "application/json")
	s.snapshotCreate(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal name: expected 400, got %d", rec.Code)
	}
}
