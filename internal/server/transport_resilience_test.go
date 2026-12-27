package server

// Transport resilience backstop (graphify family: Transporte / RemoteProject).
//
// Two deterministic scenarios that do NOT need a multi-GB file:
//  1. an injected offset cut makes the server answer 409 with the confirmed
//     offset; the client-side contract can resume from that number.
//  2. the server's in-memory upload session is dropped (restart simulation);
//     the old upload id becomes a 404 and a fresh session must re-send from
//     byte zero. This pins the KNOWN LIMITATION of upload.go:65-67 instead of
//     pretending cross-session resume exists.
//
// Both drive the real registerRoutes mux with real Basic Auth — no direct
// handler calls and no context injected by the test.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type transportUploadFixture struct {
	srv      *Server
	d        *db.Database
	project  *db.Project
	root     string
	collabID int64
	mux      *http.ServeMux
	do       func(method, target string, body []byte, contentType string) *httptest.ResponseRecorder
}

func setupTransportUploadFixture(t *testing.T) transportUploadFixture {
	t.Helper()
	srv := bootReadinessServer(t)
	d := srv.database

	owner, err := d.CreateUser("transport_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("transport_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("transport", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	do := func(method, target string, body []byte, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, bytes.NewReader(body))
		req.SetBasicAuth("transport_collab", "pass")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	return transportUploadFixture{
		srv: srv, d: d, project: project,
		root: filepath.Dir(projDir), collabID: collab.ID, mux: mux, do: do,
	}
}

func transportContent(size int) []byte {
	pattern := []byte("espejosync-transport-0123456789")
	out := make([]byte, size)
	for i := range out {
		out[i] = pattern[i%len(pattern)]
	}
	return out
}

func transportInit(t *testing.T, f transportUploadFixture, content []byte) string {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"project_id":    f.project.ID,
		"path":          "media/big.bin",
		"size":          len(content),
		"sha256":        shaHex(content),
		"instance_id":   "inst-transport",
		"instance_name": "PC",
	})
	rec := f.do("POST", "/api/sync/upload/init", body, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload init: got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &init); err != nil || init.UploadID == "" {
		t.Fatalf("upload init payload: %q (%v)", rec.Body.String(), err)
	}
	return init.UploadID
}

func transportSendChunk(t *testing.T, f transportUploadFixture, id string, offset int64, chunk []byte, hash string) *httptest.ResponseRecorder {
	t.Helper()
	target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=%d", id, offset)
	req := httptest.NewRequest("PUT", target, bytes.NewReader(chunk))
	req.SetBasicAuth("transport_collab", "pass")
	req.Header.Set("X-Chunk-Sha256", hash)
	rec := httptest.NewRecorder()
	// The real mux with real syncAuth Basic middleware — not a handler call.
	f.mux.ServeHTTP(rec, req)
	return rec
}

func transportStatus(t *testing.T, f transportUploadFixture, id string) *httptest.ResponseRecorder {
	t.Helper()
	return f.do("GET", "/api/sync/upload/status?upload_id="+id, nil, "")
}

func transportComplete(t *testing.T, f transportUploadFixture, id string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"upload_id": id})
	return f.do("POST", "/api/sync/upload/complete", body, "application/json")
}

func transportAssertStaged(t *testing.T, f transportUploadFixture, content []byte) {
	t.Helper()
	changes, err := f.d.GetPendingChanges(f.project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	stagedKey := changes[0].StagedKey
	if stagedKey == "" {
		t.Fatal("pending change has no staged_key")
	}
	projDir := filepath.Join(f.root, "proj")
	staged, err := stagedFile(f.project.ID, projDir, f.root, "", f.collabID, "media/big.bin", stagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch: got %d bytes, want %d", len(got), len(content))
	}
}

func TestChunkedUploadResumesAfterInjectedOffsetCut(t *testing.T) {
	f := setupTransportUploadFixture(t)
	content := transportContent(sync.ChunkSize*2 + 37)
	id := transportInit(t, f, content)

	c0 := content[:sync.ChunkSize]
	c1 := content[sync.ChunkSize : sync.ChunkSize*2]
	c2 := content[sync.ChunkSize*2:]

	if rec := transportSendChunk(t, f, id, 0, c0, shaHex(c0)); rec.Code != http.StatusOK {
		t.Fatalf("chunk 0: got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := transportSendChunk(t, f, id, int64(sync.ChunkSize), c1, shaHex(c1)); rec.Code != http.StatusOK {
		t.Fatalf("chunk 1: got %d (%s)", rec.Code, rec.Body.String())
	}

	// Inject the cut deterministically: the client comes back with a stale
	// offset. The server must reject with 409 AND publish the confirmed offset.
	wrong := int64(sync.ChunkSize*2 + 1)
	rec := transportSendChunk(t, f, id, wrong, c2, shaHex(c2))
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale offset: expected 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Received int64 `json:"received"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil || conflict.Received != int64(sync.ChunkSize*2) {
		t.Fatalf("409 must carry confirmed offset %d, got %q (%v)", sync.ChunkSize*2, rec.Body.String(), err)
	}

	// Resume from the number the server published, not from zero.
	if rec := transportSendChunk(t, f, id, conflict.Received, c2, shaHex(c2)); rec.Code != http.StatusOK {
		t.Fatalf("resumed chunk: got %d (%s)", rec.Code, rec.Body.String())
	}
	st := transportStatus(t, f, id)
	if st.Code != http.StatusOK {
		t.Fatalf("status: got %d", st.Code)
	}
	var state struct {
		Received int64 `json:"received"`
	}
	json.Unmarshal(st.Body.Bytes(), &state)
	if state.Received != int64(len(content)) {
		t.Fatalf("status received=%d, want %d", state.Received, len(content))
	}
	if rec := transportComplete(t, f, id); rec.Code != http.StatusOK {
		t.Fatalf("complete: got %d (%s)", rec.Code, rec.Body.String())
	}
	transportAssertStaged(t, f, content)
}

func TestChunkedUploadRestartsFromZeroAfterServerSessionLoss(t *testing.T) {
	f := setupTransportUploadFixture(t)
	content := transportContent(sync.ChunkSize + 57)
	oldID := transportInit(t, f, content)

	c0 := content[:sync.ChunkSize]
	c1 := content[sync.ChunkSize:]
	if rec := transportSendChunk(t, f, oldID, 0, c0, shaHex(c0)); rec.Code != http.StatusOK {
		t.Fatalf("chunk 0: got %d (%s)", rec.Code, rec.Body.String())
	}
	if st := transportStatus(t, f, oldID); st.Code != http.StatusOK {
		t.Fatalf("status before restart: got %d", st.Code)
	}

	// Simulate a process restart: upload sessions are in-memory only.
	uploadMu.Lock()
	uploads = make(map[string]*uploadSession)
	uploadMu.Unlock()

	if rec := transportStatus(t, f, oldID); rec.Code != http.StatusNotFound {
		t.Fatalf("status after restart: expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}

	newID := transportInit(t, f, content)
	if newID == oldID {
		t.Fatal("a fresh upload session must get a new id")
	}
	st := transportStatus(t, f, newID)
	var state struct {
		Received int64 `json:"received"`
	}
	if st.Code != http.StatusOK || json.Unmarshal(st.Body.Bytes(), &state) != nil || state.Received != 0 {
		t.Fatalf("fresh session must start at byte 0, got %d (%s)", state.Received, st.Body.String())
	}
	if rec := transportSendChunk(t, f, newID, 0, c0, shaHex(c0)); rec.Code != http.StatusOK {
		t.Fatalf("re-sent chunk 0: got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := transportSendChunk(t, f, newID, int64(sync.ChunkSize), c1, shaHex(c1)); rec.Code != http.StatusOK {
		t.Fatalf("re-sent chunk 1: got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := transportComplete(t, f, newID); rec.Code != http.StatusOK {
		t.Fatalf("complete: got %d (%s)", rec.Code, rec.Body.String())
	}
	transportAssertStaged(t, f, content)
}
