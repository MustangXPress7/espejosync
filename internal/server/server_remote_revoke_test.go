package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
)

// revokeResp mirrors the /api/remote-projects/revoke response shape.
type revokeResp struct {
	Message string `json:"message"`
	Revoked int    `json:"revoked"`
}

const qt5RevokeGID = "11111111-2222-3333-4444-555555555555"

// addRemoteProjectRow inserts a remote_projects row and returns its id. The
// row carries a known global identity and the stored sync credentials
// collab/pass the qt5 revoke contract verifies against.
func addRemoteProjectRow(t *testing.T, d *db.Database, serverURL string, projectID int64, localPath string) int64 {
	t.Helper()
	if err := d.AddRemoteProject(serverURL, "Proyecto Test", projectID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectGlobalID(int64(rp.ID), qt5RevokeGID); err != nil {
		t.Fatal(err)
	}
	if localPath != "" {
		// The qt5 pathguard validates LocalPath under the data root: pin the
		// data root to the temp parent of the hosted folder.
		if err := d.SetSetting("server_data_dir", filepath.Dir(localPath)); err != nil {
			t.Fatal(err)
		}
		if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), localPath); err != nil {
			t.Fatal(err)
		}
	}
	return int64(rp.ID)
}

func postRevoke(t *testing.T, s *Server, ownerURL string, projectID int64) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"owner_url": ownerURL, "project_id": projectID, "global_project_id": qt5RevokeGID})
	req := httptest.NewRequest("POST", "/api/remote-projects/revoke", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("collab", "pass")
	rec := httptest.NewRecorder()
	s.handleRemoteProjectRevoke(rec, req)
	return rec
}

// TestRemoteProjectRevokeDeletesFolder: row with non-empty LocalPath →
// os.RemoveAll called (folder deleted), revoked_at stamped.
func TestRemoteProjectRevokeDeletesFolder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	_, err := d.CreateUser("user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "hosted_proj")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "masters.mov"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}

	rpID := addRemoteProjectRow(t, d, "http://owner:9091", 42, localDir)
	s := &Server{database: d}

	rec := postRevoke(t, s, "http://owner:9091", 42)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp revokeResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("revoke: invalid JSON: %v", err)
	}
	if resp.Revoked != 1 {
		t.Fatalf("revoke: revoked = %d, want 1", resp.Revoked)
	}

	// Folder must be deleted.
	if _, err := os.Stat(localDir); !os.IsNotExist(err) {
		t.Fatalf("revoke: local folder still exists at %s (err: %v)", localDir, err)
	}

	// revoked_at must be stamped.
	rp, err := d.GetRemoteProjectByID(rpID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.RevokedAt == nil {
		t.Fatal("revoke: revoked_at not stamped")
	}
}

// TestRemoteProjectRevokeEmptyLocalPathDeletesNothing: row with empty
// LocalPath (own-register tracking row) → os.RemoveAll NOT called,
// revoked_at stamped.
func TestRemoteProjectRevokeEmptyLocalPathDeletesNothing(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	_, err := d.CreateUser("user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// A separate folder that must NOT be deleted.
	otherDir := filepath.Join(t.TempDir(), "other_proj")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rpID := addRemoteProjectRow(t, d, "http://owner:9091", 42, "") // own-register: LocalPath == ""
	s := &Server{database: d}

	rec := postRevoke(t, s, "http://owner:9091", 42)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp revokeResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("revoke: invalid JSON: %v", err)
	}
	if resp.Revoked != 1 {
		t.Fatalf("revoke: revoked = %d, want 1", resp.Revoked)
	}

	// The unrelated folder must still exist (nothing deleted).
	if _, err := os.Stat(otherDir); err != nil {
		t.Fatalf("revoke: unrelated folder was deleted: %v", err)
	}

	// revoked_at must be stamped even though nothing was deleted.
	rp, err := d.GetRemoteProjectByID(rpID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.RevokedAt == nil {
		t.Fatal("revoke: revoked_at not stamped for empty LocalPath row")
	}
}

// TestRemoteProjectRevokeLocalMarksRevokedAt: operator revoke-local sets
// revoked_at, deletes the local folder (LocalPath != ""), returns server_urls.
func TestRemoteProjectRevokeLocalMarksRevokedAt(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "hosted_proj")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "masters.mov"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	rpID := addRemoteProjectRow(t, d, "http://owner:9091", 42, localDir)

	s := &Server{database: d}
	body, _ := json.Marshal(map[string]interface{}{"global_project_id": qt5RevokeGID})
	req := httptest.NewRequest("POST", "/api/remote-projects/revoke-local", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, oper.ID))
	rec := httptest.NewRecorder()
	s.handleRemoteProjectRevokeLocal(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("revoke-local: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// revoked_at must be stamped.
	rp, err := d.GetRemoteProjectByID(rpID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.RevokedAt == nil {
		t.Fatal("revoke-local: revoked_at not stamped")
	}

	// Local folder IS deleted by revoke-local (G-1 of 23.4-06, LocalPath guarded).
	if _, err := os.Stat(localDir); !os.IsNotExist(err) {
		t.Fatalf("revoke-local: local folder still exists at %s (err: %v)", localDir, err)
	}

	// Revoke is idempotent: re-calling public revoke succeeds with revoked=0.
	rec2 := postRevoke(t, s, "http://owner:9091", 42)
	if rec2.Code != http.StatusOK {
		t.Fatalf("revoke idempotent: status = %d, want 200", rec2.Code)
	}
}

// TestRemoteProjectRevokeLocalNoticeBestEffort: revoke-local invokes the Go
// HTTP client to the owner's public revoke endpoint and swallows connection
// errors (best-effort) while still stamping revoked_at.
func TestRemoteProjectRevokeLocalNoticeBestEffort(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "hosted_proj")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rpID := addRemoteProjectRow(t, d, "http://owner:9091", 42, localDir)

	// Capture the notice call; return a connection error to simulate an
	// unreachable owner. Best-effort must swallow it.
	var noticedURL string
	var noticedProjectID int64
	var noticeCalls int
	originalNotify := ownerNotifyDo
	defer func() { ownerNotifyDo = originalNotify }()
	ownerNotifyDo = func(n revokeNotify) error {
		noticedURL = n.OwnerURL
		noticedProjectID = n.ProjectID
		noticeCalls++
		return errors.New("connection refused")
	}

	s := &Server{database: d}
	body, _ := json.Marshal(map[string]interface{}{"global_project_id": qt5RevokeGID})
	req := httptest.NewRequest("POST", "/api/remote-projects/revoke-local", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, oper.ID))
	rec := httptest.NewRecorder()
	s.handleRemoteProjectRevokeLocal(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("revoke-local: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// revoked_at must be stamped even though the notice failed.
	rp, err := d.GetRemoteProjectByID(rpID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.RevokedAt == nil {
		t.Fatal("revoke-local: revoked_at not stamped despite notice failure")
	}

	// The notice must have been attempted exactly once per revoked project.
	if noticeCalls != 1 {
		t.Errorf("notice calls = %d, want 1", noticeCalls)
	}
	if noticedURL != "http://owner:9091" {
		t.Errorf("notice owner_url = %q, want http://owner:9091", noticedURL)
	}
	if noticedProjectID != 42 {
		t.Errorf("notice project_id = %d, want 42", noticedProjectID)
	}

	// Local folder IS deleted (LocalPath guarded).
	if _, err := os.Stat(localDir); !os.IsNotExist(err) {
		t.Fatalf("revoke-local: local folder still exists at %s (err: %v)", localDir, err)
	}
}
