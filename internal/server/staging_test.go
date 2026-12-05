package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

func stagingMux(t *testing.T) (*Server, http.Handler, *db.User, string, *db.User, string, *db.Project) {
	t.Helper()
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("owner", "pass12345", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabPass := "pass12345"
	collab, err := srv.database.CreateUser("collab", collabPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj, err := srv.database.CreateProject("media", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return srv, mux, owner, "pass12345", collab, collabPass, proj
}

func doPush(t *testing.T, mux http.Handler, user, pass string, projectID int64, rel string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	return doPushAs(t, mux, user, pass, projectID, rel, rel, content)
}

func doPushAs(t *testing.T, mux http.Handler, user, pass string, projectID int64, opPath, partName string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := sha256.Sum256(content)
	manifest := fmt.Sprintf(`{%q:{"h":%q,"s":%d,"m":1}}`, opPath, hex.EncodeToString(h[:]), len(content))
	ops := fmt.Sprintf(`[{"type":"upload","path":%q,"target_path":""}]`, opPath)
	_ = mw.WriteField("project_id", fmt.Sprintf("%d", projectID))
	_ = mw.WriteField("manifest", manifest)
	_ = mw.WriteField("ops", ops)
	_ = mw.WriteField("instance_id", "inst1")
	_ = mw.WriteField("instance_name", "pc")
	part, err := mw.CreateFormFile(partName, filepath.Base(partName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth(user, pass)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestStagingExactKey(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)
	_ = srv

	rec1 := doPush(t, mux, collab.Username, collabPass, proj.ID, "media/clip.mp4", []byte("CONTENT-ONE"))
	if rec1.Code != http.StatusOK {
		t.Fatalf("push1: %d %s", rec1.Code, rec1.Body.String())
	}
	rec2 := doPush(t, mux, collab.Username, collabPass, proj.ID, "media/clip.mp4", []byte("CONTENT-TWO-DIFFERENT"))
	if rec2.Code != http.StatusOK {
		t.Fatalf("push2: %d %s", rec2.Code, rec2.Body.String())
	}

	changes, err := srv.database.GetPendingChanges(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 pending changes, got %d", len(changes))
	}
	var first, second *db.PendingChange
	for i := range changes {
		c := changes[i]
		if first == nil || c.ID < first.ID {
			if first != nil {
				second = first
			}
			first = &c
		} else {
			second = &c
		}
	}
	if first == nil || second == nil {
		t.Fatalf("missing changes")
	}
	if first.StagedKey == "" || second.StagedKey == "" {
		t.Fatalf("expected staged keys, got %q %q", first.StagedKey, second.StagedKey)
	}
	if first.StagedKey == second.StagedKey {
		t.Fatalf("staged keys must differ for two pushes of same file")
	}
	p1, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, "media/clip.mp4", first.StagedKey)
	if err != nil {
		t.Fatalf("stagedFile first: %v", err)
	}
	b1, _ := os.ReadFile(p1)
	if string(b1) != "CONTENT-ONE" {
		t.Fatalf("first staged content = %q", string(b1))
	}
	p2, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, "media/clip.mp4", second.StagedKey)
	if err != nil {
		t.Fatalf("stagedFile second: %v", err)
	}
	b2, _ := os.ReadFile(p2)
	if string(b2) != "CONTENT-TWO-DIFFERENT" {
		t.Fatalf("second staged content = %q", string(b2))
	}
}

func TestStagingWrongPartName(t *testing.T) {
	_, mux, _, _, collab, collabPass, proj := stagingMux(t)
	rec := doPushAs(t, mux, collab.Username, collabPass, proj.ID, "media/clip.mp4", "wrong-name.mp4", []byte("X"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestStagingOldRowRead(t *testing.T) {
	srv, _, _, _, collab, _, proj := stagingMux(t)
	legacyRel := "legacy/old.mp4"
	id, err := srv.database.CreatePendingChangeFull(proj.ID, collab.ID, "upload", "", legacyRel, "Subir old", "inst", "pc", "")
	if err != nil {
		t.Fatal(err)
	}
	change, err := srv.database.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	if change.StagedKey != "" {
		t.Fatalf("expected empty staged_key for legacy row, got %q", change.StagedKey)
	}
	base, err := stagingDir(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID)
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(base, strconv.FormatInt(collab.ID, 10), filepath.FromSlash(legacyRel))
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte("LEGACY"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotPath, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, legacyRel, change.StagedKey)
	if err != nil {
		t.Fatalf("legacy stagedFile: %v", err)
	}
	b, _ := os.ReadFile(gotPath)
	if string(b) != "LEGACY" {
		t.Fatalf("legacy content = %q", string(b))
	}
}

func TestStagingPathCollision(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)
	for _, rel := range []string{"a/clip.mp4", "b/clip.mp4"} {
		rec := doPush(t, mux, collab.Username, collabPass, proj.ID, rel, []byte("CONTENT-"+rel))
		if rec.Code != http.StatusOK {
			t.Fatalf("push %s: %d %s", rel, rec.Code, rec.Body.String())
		}
	}
	changes, _ := srv.database.GetPendingChanges(proj.ID)
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	byPath := map[string]*db.PendingChange{}
	for i := range changes {
		c := changes[i]
		byPath[c.TargetPath] = &c
	}
	for _, rel := range []string{"a/clip.mp4", "b/clip.mp4"} {
		c := byPath[rel]
		if c == nil {
			t.Fatalf("missing change for %s", rel)
		}
		p, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, rel, c.StagedKey)
		if err != nil {
			t.Fatalf("stagedFile %s: %v", rel, err)
		}
		b, _ := os.ReadFile(p)
		if string(b) != "CONTENT-"+rel {
			t.Fatalf("content for %s = %q", rel, string(b))
		}
	}
}

func TestStagingCaseCollision(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)
	rec1 := doPush(t, mux, collab.Username, collabPass, proj.ID, "a/clip.mp4", []byte("lower"))
	if rec1.Code != http.StatusOK {
		t.Fatalf("push lower: %d %s", rec1.Code, rec1.Body.String())
	}
	rec2 := doPush(t, mux, collab.Username, collabPass, proj.ID, "A/CLIP.MP4", []byte("UPPER"))
	if rec2.Code != http.StatusOK {
		t.Fatalf("push upper: %d %s", rec2.Code, rec2.Body.String())
	}
	changes, _ := srv.database.GetPendingChanges(proj.ID)
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	byPath := map[string]*db.PendingChange{}
	for i := range changes {
		c := changes[i]
		byPath[c.TargetPath] = &c
	}
	lower := byPath["a/clip.mp4"]
	upper := byPath["A/CLIP.MP4"]
	if lower == nil || upper == nil {
		t.Fatalf("expected both case variants, got %v", keysOf(byPath))
	}
	if lower.StagedKey == upper.StagedKey {
		t.Fatalf("case-variant pushes must not share staged key")
	}
	p1, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, "a/clip.mp4", lower.StagedKey)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(p1)
	if string(b1) != "lower" {
		t.Fatalf("lower content = %q", string(b1))
	}
	p2, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, "A/CLIP.MP4", upper.StagedKey)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p2)
	if string(b2) != "UPPER" {
		t.Fatalf("upper content = %q", string(b2))
	}
}

func keysOf(m map[string]*db.PendingChange) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestStagingFirstApprovedWins(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)

	rec1 := doPush(t, mux, collab.Username, collabPass, proj.ID, "media/clip.mp4", []byte("FIRST-CONTENT"))
	if rec1.Code != http.StatusOK {
		t.Fatalf("push1: %d %s", rec1.Code, rec1.Body.String())
	}
	rec2 := doPush(t, mux, collab.Username, collabPass, proj.ID, "media/clip.mp4", []byte("SECOND-CONTENT"))
	if rec2.Code != http.StatusOK {
		t.Fatalf("push2: %d %s", rec2.Code, rec2.Body.String())
	}

	changes, _ := srv.database.GetPendingChanges(proj.ID)
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	var first, second db.PendingChange
	for _, c := range changes {
		if first.ID == 0 || c.ID < first.ID {
			second = first
			first = c
		} else if second.ID == 0 || c.ID < second.ID {
			second = c
		}
	}

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"project_id":%d,"change_id":%d,"action":"accept"}`, proj.ID, first.ID)
	req := httptest.NewRequest(http.MethodPost, "/api/projects/pending", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}

	got, err := os.ReadFile(filepath.Join(projectDirFor(proj, srv.config.Storage.RootPath), "media", "clip.mp4"))
	if err != nil {
		t.Fatalf("read tree: %v", err)
	}
	if string(got) != "FIRST-CONTENT" {
		t.Fatalf("tree content = %q, want FIRST-CONTENT", string(got))
	}
	_ = second
}

func TestStagingGarbageCollection(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)
	rec := doPush(t, mux, collab.Username, collabPass, proj.ID, "orphan.mp4", []byte("orphan"))
	if rec.Code != http.StatusOK {
		t.Fatalf("push: %d %s", rec.Code, rec.Body.String())
	}
	changes, _ := srv.database.GetPendingChanges(proj.ID)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	ch := changes[0]
	stagedPath, err := stagedFile(proj.ID, projectDirFor(proj, srv.config.Storage.RootPath), srv.config.Storage.RootPath, srv.config.TempDir, collab.ID, "orphan.mp4", ch.StagedKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("staged file should exist: %v", err)
	}

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"project_id":%d,"change_id":%d,"action":"reject"}`, proj.ID, ch.ID)
	req := httptest.NewRequest(http.MethodPost, "/api/projects/pending", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("reject: %d %s", w.Code, w.Body.String())
	}

	old := time.Now().Add(-1 * time.Hour)
	_ = os.Chtimes(stagedPath, old, old)

	uploadsDir := filepath.Join(projectDirFor(proj, srv.config.Storage.RootPath), ".espejosync", "uploads")
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	orphanBlob := filepath.Join(uploadsDir, "orphan123.blob")
	liveBlob := filepath.Join(uploadsDir, "live123.blob")
	if err := os.WriteFile(orphanBlob, []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(liveBlob, []byte("live"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(orphanBlob, old, old)
	_ = os.Chtimes(liveBlob, old, old)
	uploadMu.Lock()
	uploads["live123"] = &uploadSession{ID: "live123", ProjectID: proj.ID, UserID: collab.ID, RelPath: "x", Size: 4, SHA256: "x", Received: 0, CreatedAt: time.Now()}
	uploadMu.Unlock()
	t.Cleanup(func() { uploadMu.Lock(); delete(uploads, "live123"); uploadMu.Unlock() })

	srv.sync.sweepStaleUploads()

	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatalf("orphan staged file should be removed, err=%v", err)
	}
	if _, err := os.Stat(orphanBlob); !os.IsNotExist(err) {
		t.Fatalf("orphan blob should be removed, err=%v", err)
	}
	if _, err := os.Stat(liveBlob); err != nil {
		t.Fatalf("live session blob must not be removed: %v", err)
	}
}

func TestUploadStatusAfterRestart(t *testing.T) {
	srv, mux, _, _, collab, collabPass, proj := stagingMux(t)
	if err := os.MkdirAll(projectDirFor(proj, srv.config.Storage.RootPath), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"project_id":%d,"path":"big.bin","size":10,"sha256":"%064x"}`, proj.ID, 1)
	req := httptest.NewRequest(http.MethodPost, "/api/sync/upload/init", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(collab.Username, collabPass)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("init: %d %s", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &init)
	if init.UploadID == "" {
		t.Fatal("no upload id")
	}

	uploadMu.Lock()
	delete(uploads, init.UploadID)
	uploadMu.Unlock()

	statusReq := httptest.NewRequest(http.MethodGet, "/api/sync/upload/status?upload_id="+init.UploadID, nil)
	statusReq.SetBasicAuth(collab.Username, collabPass)
	statusRec := httptest.NewRecorder()
	mux.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusNotFound {
		t.Fatalf("status after restart: got %d %s", statusRec.Code, statusRec.Body.String())
	}
	msg := statusRec.Body.String()
	if !bytes.Contains([]byte(msg), []byte("no es posible")) {
		t.Fatalf("status message must be honest about no resume, got: %s", msg)
	}
	if bytes.Contains(bytes.ToLower([]byte(msg)), []byte("reanuda")) && bytes.Contains(bytes.ToLower([]byte(msg)), []byte("puede reanudar")) {
		t.Fatalf("status message must not promise resume: %s", msg)
	}
}