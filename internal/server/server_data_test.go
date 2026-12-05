package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
)

func setupDataFolderFixture(t *testing.T) (int64, *db.Database, string) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	oldDir := t.TempDir()
	d.SetSetting("server_data_dir", oldDir)
	return op.ID, d, oldDir
}

func TestDataFolderQuery(t *testing.T) {
	opID, d, oldDir := setupDataFolderFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = oldDir

	req := httptest.NewRequest("GET", "/api/server/data-folder", nil)
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleServerDataFolder(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["path"] == nil {
		t.Fatal("missing path")
	}
	gotPath, _ := body["path"].(string)
	if !strings.EqualFold(gotPath, mustAbs(t, oldDir)) {
		t.Fatalf("unexpected path: %s vs %s", gotPath, oldDir)
	}
}

func TestDataFolderMove(t *testing.T) {
	opID, d, oldDir := setupDataFolderFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = oldDir

	projDir := filepath.Join(oldDir, "projects", "p1")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("p1", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}

	newDir := filepath.Join(t.TempDir(), "newdata")
	expectedAbs := mustAbs(t, newDir)

	body := map[string]interface{}{
		"new_path":          newDir,
		"confirm_overwrite": true,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/server/data-folder/move", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleServerDataFolderMove(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	v, _ := d.GetSetting("server_data_dir")
	if !strings.EqualFold(v, expectedAbs) {
		t.Fatalf("setting not updated: %s vs %s", v, expectedAbs)
	}

	p, err := d.GetProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(p.StoragePath), strings.ToLower(expectedAbs)) {
		t.Fatalf("storage_path not updated: %s", p.StoragePath)
	}

	if _, err := os.Stat(filepath.Join(expectedAbs, "projects", "p1", "file.txt")); err != nil {
		t.Fatalf("file not moved: %v", err)
	}
}

func TestDataFolderMoveUnwritable(t *testing.T) {
	opID, d, oldDir := setupDataFolderFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = oldDir

	f := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(f, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	body := map[string]interface{}{
		"new_path":          filepath.Join(f, "sub"),
		"confirm_overwrite": true,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/server/data-folder/move", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleServerDataFolderMove(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDataFolderMoveConflict(t *testing.T) {
	opID, d, oldDir := setupDataFolderFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = oldDir

	// Create a project in the old directory so it's not empty (required for conflict test)
	projDir := filepath.Join(oldDir, "projects", "p1")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := d.CreateProject("p1", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}

	newDir := filepath.Join(t.TempDir(), "newdata")
	if err := os.MkdirAll(newDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "x.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	body := map[string]interface{}{
		"new_path":          newDir,
		"confirm_overwrite": false,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/server/data-folder/move", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleServerDataFolderMove(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDataFolderMoveSafeEndToEnd(t *testing.T) {
	opID, d, oldDir := setupDataFolderFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = oldDir

	projDir := filepath.Join(oldDir, "projects", "p1")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("p1", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}

	newDir := filepath.Join(t.TempDir(), "newdata")
	if err := os.MkdirAll(newDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "witness.txt"), []byte("witness"), 0644); err != nil {
		t.Fatal(err)
	}

	body := map[string]interface{}{
		"new_path":          newDir,
		"confirm_overwrite": true,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/server/data-folder/move", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleServerDataFolderMove(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if _, err := os.Stat(filepath.Join(newDir, "projects", "p1", "file.txt")); err != nil {
		t.Fatalf("file not moved: %v", err)
	}
	// witness should be in backup
	found := false
	entries, _ := os.ReadDir(filepath.Dir(newDir))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".bak-") {
			if _, err := os.Stat(filepath.Join(filepath.Dir(newDir), e.Name(), "witness.txt")); err == nil {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("witness.txt not found in backup")
	}
	if _, err := os.Stat(filepath.Join(oldDir, "projects", "p1", "file.txt")); err == nil {
		t.Fatalf("old data still present")
	}
	p, err := d.GetProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(p.StoragePath), strings.ToLower(mustAbs(t, newDir))) {
		t.Fatalf("storage_path not updated: %s", p.StoragePath)
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
