package server

// qt8 (261215-wcz Task 2): legacy local_backups rows can store an ABSOLUTE
// BackupPath (the keep_both producer TrimPrefix failed on a backslash
// LocalPath on Windows). restore/download/delete must resolve those through
// resolveStoredBackupPath: absolute-under-root works, absolute-outside-root
// is refused fail-closed (nothing copied, served, removed or row-deleted),
// and relative stored paths keep the sc3 behaviour. Every assertion goes
// through a real mux behind the REAL gate cookie (sc3 guard pattern).

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func qt8BackupMux(t *testing.T, srv *Server, callerID int64) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, callerID))
		})
	}
	mux.Handle("/api/remote-projects/backups/restore", guard(http.HandlerFunc(srv.handleRestoreBackup)))
	mux.Handle("/api/remote-projects/backups/download", guard(http.HandlerFunc(srv.handleDownloadBackup)))
	mux.Handle("/api/remote-projects/backups/delete", guard(http.HandlerFunc(srv.handleDeleteBackup)))
	return mux
}

// qt8BackupRig seeds a remote project whose LocalPath is a temp root and
// returns the server, the operator id, the remote row id and the root.
func qt8BackupRig(t *testing.T) (*Server, int64, int64, string, *http.ServeMux) {
	t.Helper()
	srv, opID, _, _ := capacityTestServer(t)
	root := t.TempDir()
	if err := srv.database.AddRemoteProject("http://127.0.0.1:9", "proj", 77, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProjectByProjectID(77)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rp.ID), root); err != nil {
		t.Fatal(err)
	}
	return srv, opID, int64(rp.ID), root, qt8BackupMux(t, srv, opID)
}

func qt8WriteFile(t *testing.T, absPath, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func qt8SeedBackup(t *testing.T, srv *Server, rpID int64, originalPath, storedPath string) int64 {
	t.Helper()
	id, err := srv.database.CreateLocalBackup(rpID, originalPath, storedPath, "recurso", "overwrite", 12, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func qt8PostBackup(t *testing.T, mux *http.ServeMux, srv *Server, path string, id int64) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"id":%d}`, id)
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.AddCookie(sc3GateCookie(t, srv))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestQt8BackupPathRestoreAbsoluteUnderRoot(t *testing.T) {
	srv, _, rpID, root, mux := qt8BackupRig(t)
	const content = "qt8-backup-bytes"
	backupAbs := filepath.Join(root, ".espejosync", "backups", "clip-old")
	qt8WriteFile(t, backupAbs, content)
	id := qt8SeedBackup(t, srv, rpID, "clip.mp4", filepath.ToSlash(backupAbs))

	rec := qt8PostBackup(t, mux, srv, "/api/remote-projects/backups/restore", id)
	if rec.Code != http.StatusOK {
		t.Fatalf("absolute-under-root restore: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "clip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Fatalf("restored content: want %q, got %q", content, string(got))
	}
}

func TestQt8BackupPathRestoreAbsoluteOutsideRootRefused(t *testing.T) {
	srv, _, rpID, root, mux := qt8BackupRig(t)
	outsideRoot := t.TempDir()
	outsideFile := filepath.Join(outsideRoot, "evil.txt")
	qt8WriteFile(t, outsideFile, "outside-bytes")
	id := qt8SeedBackup(t, srv, rpID, "evil.txt", filepath.ToSlash(outsideFile))

	rec := qt8PostBackup(t, mux, srv, "/api/remote-projects/backups/restore", id)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("absolute-outside-root restore: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("restore target must not exist, stat err = %v", err)
	}
	got, err := os.ReadFile(outsideFile)
	if err != nil {
		t.Fatalf("outside file must be untouched: %v", err)
	}
	if string(got) != "outside-bytes" {
		t.Fatalf("outside file changed: %q", string(got))
	}
}

func TestQt8BackupPathRestoreRelativeRegression(t *testing.T) {
	srv, _, rpID, root, mux := qt8BackupRig(t)
	const content = "qt8-relative-bytes"
	qt8WriteFile(t, filepath.Join(root, ".espejosync", "backups", "clip-old"), content)
	id := qt8SeedBackup(t, srv, rpID, "clip.mp4", ".espejosync/backups/clip-old")

	rec := qt8PostBackup(t, mux, srv, "/api/remote-projects/backups/restore", id)
	if rec.Code != http.StatusOK {
		t.Fatalf("relative restore: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "clip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Fatalf("restored content: want %q, got %q", content, string(got))
	}
}

func TestQt8BackupPathDownloadAbsoluteUnderRoot(t *testing.T) {
	srv, _, rpID, root, mux := qt8BackupRig(t)
	const content = "qt8-download-bytes"
	backupAbs := filepath.Join(root, ".espejosync", "backups", "clip-old")
	qt8WriteFile(t, backupAbs, content)
	id := qt8SeedBackup(t, srv, rpID, "clip.mp4", filepath.ToSlash(backupAbs))

	req := httptest.NewRequest("GET", fmt.Sprintf("/api/remote-projects/backups/download?id=%d", id), nil)
	req.AddCookie(sc3GateCookie(t, srv))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("absolute-under-root download: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != content {
		t.Fatalf("download body: want %q, got %q", content, rec.Body.String())
	}
}

func TestQt8BackupPathDeleteAbsoluteUnderRoot(t *testing.T) {
	srv, _, rpID, root, mux := qt8BackupRig(t)
	backupAbs := filepath.Join(root, ".espejosync", "backups", "clip-old")
	qt8WriteFile(t, backupAbs, "qt8-delete-bytes")
	id := qt8SeedBackup(t, srv, rpID, "clip.mp4", filepath.ToSlash(backupAbs))

	rec := qt8PostBackup(t, mux, srv, "/api/remote-projects/backups/delete", id)
	if rec.Code != http.StatusOK {
		t.Fatalf("absolute-under-root delete: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(backupAbs); !os.IsNotExist(err) {
		t.Fatalf("backup file must be gone, stat err = %v", err)
	}
	if _, err := srv.database.GetLocalBackup(id); err == nil {
		t.Fatalf("backup row must be gone")
	}
}

func TestQt8BackupPathDeleteAbsoluteOutsideRootRefused(t *testing.T) {
	srv, _, rpID, _, mux := qt8BackupRig(t)
	outsideRoot := t.TempDir()
	outsideFile := filepath.Join(outsideRoot, "evil.txt")
	qt8WriteFile(t, outsideFile, "outside-bytes")
	id := qt8SeedBackup(t, srv, rpID, "evil.txt", filepath.ToSlash(outsideFile))

	rec := qt8PostBackup(t, mux, srv, "/api/remote-projects/backups/delete", id)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("absolute-outside-root delete: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("outside file must still exist: %v", err)
	}
	if _, err := srv.database.GetLocalBackup(id); err != nil {
		t.Fatalf("backup row must be kept on refused delete: %v", err)
	}
}
