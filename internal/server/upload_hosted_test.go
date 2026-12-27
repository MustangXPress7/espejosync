package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Real mux + sync auth + hosted remote project. Bug 1: chunked uploads for a
// server-hosted project must not fail at `project not found`; remote approved
// membership is checked, `remote_projects` alone is not enough. No `approved`
// change state is introduced; parking remains `parked`.
func TestHostedRemoteProjectChunkedUploadReachesParkedChange(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	storageRoot := filepath.Join(tmp, "storage")
	tempDir := filepath.Join(tmp, "temp")
	remoteDir := filepath.Join(tmp, "server-projects", "hosted")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(storageRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const remoteProjectID int64 = 41
	const serverURL = "http://proprietor.example"
	if err := d.AddRemoteProject(serverURL, "Hosted", remoteProjectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, remoteProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), remoteDir); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(remoteProjectID, nil, user.Username, "rw", "approved"); err != nil {
		t.Fatal(err)
	}

	syncHandler := &SyncHandler{Database: d, StorageRoot: storageRoot, TempDir: tempDir}
	auth := AuthMiddlewareWithLimiter(d, NewAuthLimiter(time.Now))
	mux := http.NewServeMux()
	mux.Handle("/api/sync/upload/init", auth(http.HandlerFunc(syncHandler.handleUploadInit)))
	mux.Handle("/api/sync/upload/chunk", auth(http.HandlerFunc(syncHandler.handleUploadChunk)))
	mux.Handle("/api/sync/upload/complete", auth(http.HandlerFunc(syncHandler.handleUploadComplete)))

	do := func(req *http.Request) *httptest.ResponseRecorder {
		t.Helper()
		req.SetBasicAuth(user.Username, "pass")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	content := []byte("hosted collaborator chunked upload")
	sum := sha256.Sum256(content)
	sha256Hex := hex.EncodeToString(sum[:])
	initBody, _ := json.Marshal(map[string]interface{}{
		"project_id": remoteProjectID,
		"path":       "media/clip.bin",
		"size":       len(content),
		"sha256":     sha256Hex,
	})
	initReq := httptest.NewRequest(http.MethodPost, "/api/sync/upload/init", bytes.NewReader(initBody))
	initReq.Header.Set("Content-Type", "application/json")
	initRec := do(initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("init: status=%d body=%s", initRec.Code, initRec.Body.String())
	}
	var initResp struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(initRec.Body.Bytes(), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.UploadID == "" {
		t.Fatalf("missing upload_id in %s", initRec.Body.String())
	}

	chunkSum := sha256.Sum256(content)
	chunkURL := "/api/sync/upload/chunk?upload_id=" + initResp.UploadID + "&offset=0"
	chunkReq := httptest.NewRequest(http.MethodPut, chunkURL, bytes.NewReader(content))
	chunkReq.Header.Set("X-Chunk-Sha256", hex.EncodeToString(chunkSum[:]))
	chunkRec := do(chunkReq)
	if chunkRec.Code != http.StatusOK {
		t.Fatalf("chunk: status=%d body=%s", chunkRec.Code, chunkRec.Body.String())
	}

	completeBody, _ := json.Marshal(map[string]string{"upload_id": initResp.UploadID})
	completeReq := httptest.NewRequest(http.MethodPost, "/api/sync/upload/complete", bytes.NewReader(completeBody))
	completeReq.Header.Set("Content-Type", "application/json")
	completeRec := do(completeReq)
	if completeRec.Code != http.StatusOK {
		t.Fatalf("complete: status=%d body=%s", completeRec.Code, completeRec.Body.String())
	}
	var completeResp struct {
		ChangeID int64 `json:"change_id"`
	}
	if err := json.Unmarshal(completeRec.Body.Bytes(), &completeResp); err != nil {
		t.Fatal(err)
	}
	if completeResp.ChangeID <= 0 {
		t.Fatalf("invalid change_id in %s", completeRec.Body.String())
	}

	var state, action, stagedKey string
	if err := d.QueryRow(`SELECT state, action, staged_key FROM parking WHERE id=?`, completeResp.ChangeID).Scan(&state, &action, &stagedKey); err != nil {
		t.Fatal(err)
	}
	if state != "parked" || action != "upload" || stagedKey == "" {
		t.Fatalf("parked=%q action=%q staged_key=%q", state, action, stagedKey)
	}
	projectDir := remoteDir
	stagedPath, err := stagedFile(remoteProjectID, projectDir, storageRoot, tempDir, user.ID, "media/clip.bin", stagedKey)
	if err != nil {
		t.Fatalf("staged file lookup: %v", err)
	}
	got, err := os.ReadFile(stagedPath)
	if err != nil {
		t.Fatalf("read staged key file %s: %v", stagedPath, err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch")
	}
}

// A `remote_projects` row alone is not a grant; upload requires matching
// `remote_project_members` `approved`, a project-scoped verified token, or
// local `project_members` rw.
func TestHostedRemoteProjectChunkedUploadRequiresApprovedMember(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := d.AddRemoteProject("http://proprietor.example", "Hosted", 42, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	syncHandler := &SyncHandler{Database: d, StorageRoot: tmp, TempDir: tmp}
	auth := AuthMiddlewareWithLimiter(d, NewAuthLimiter(time.Now))
	mux := http.NewServeMux()
	mux.Handle("/api/sync/upload/init", auth(http.HandlerFunc(syncHandler.handleUploadInit)))

	sum := sha256.Sum256([]byte("x"))
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": 42,
		"path":       "x",
		"size":       1,
		"sha256":     fmt.Sprintf("%x", sum),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/upload/init", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(user.Username, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestProjectForUploadRejectsRevokedHostedProject(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if _, err := d.CreateUser("user", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://server.example", "Hosted", 99, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://server.example", 99)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.RevokeRemoteProject(int64(rp.ID)); err != nil {
		t.Fatal(err)
	}
	h := &SyncHandler{Database: d}
	if _, err := h.projectForUpload(99); err == nil {
		t.Fatal("revoked remote_projects row must not resolve")
	}
}
