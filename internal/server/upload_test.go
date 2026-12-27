package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

func shaHex(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func setupUploadFixture(t *testing.T) (*SyncHandler, *db.Database, *db.Project, int64) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("media", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	return h, d, project, collab.ID
}

func doSyncReq(h *SyncHandler, method, target, body string, userID int64, contentType string) *httptest.ResponseRecorder {
	r := reqWithUser(method, target, body, userID, contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestChunkedUploadFlow(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)

	content := bytes.Repeat([]byte("0123456789"), 100) // 1000 B
	totalHash := shaHex(content)
	pid := strconv.FormatInt(project.ID, 10)

	// ---- init ----
	initBody := fmt.Sprintf(`{"project_id":%s,"path":"media/video.mp4","size":%d,"sha256":%q,"instance_id":"instA","instance_name":"PC-Collab"}`,
		pid, len(content), totalHash)
	rec := doSyncReq(h, "POST", "/api/sync/upload/init", initBody, collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("init: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID  string `json:"upload_id"`
		ChunkSize int    `json:"chunk_size"`
	}
	json.Unmarshal(rec.Body.Bytes(), &init)
	if init.UploadID == "" || init.ChunkSize <= 0 {
		t.Fatalf("init returned bad payload: %s", rec.Body.String())
	}

	sendChunk := func(offset int64, chunk []byte, hashOverride string) *httptest.ResponseRecorder {
		target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=%d", init.UploadID, offset)
		r := reqWithUser("PUT", target, "", collabID, "")
		r.Body = io.NopCloser(bytes.NewReader(chunk))
		if hashOverride != "" {
			r.Header.Set("X-Chunk-Sha256", hashOverride)
		} else {
			r.Header.Set("X-Chunk-Sha256", shaHex(chunk))
		}
		wrec := httptest.NewRecorder()
		h.ServeHTTP(wrec, r)
		return wrec
	}

	chunk1, chunk2 := content[:400], content[400:]

	// ---- first chunk OK ----
	if rec = sendChunk(0, chunk1, ""); rec.Code != http.StatusOK {
		t.Fatalf("chunk1: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// ---- second chunk with corrupted hash must be rejected ----
	if rec = sendChunk(400, chunk2, shaHex([]byte("corrupted!"))); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad-hash chunk: expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// ---- status reflects only the accepted bytes (resume info) ----
	rec = doSyncReq(h, "GET", "/api/sync/upload/status?upload_id="+init.UploadID, "", collabID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: expected 200, got %d", rec.Code)
	}
	var st struct {
		Received int64 `json:"received"`
		Size     int64 `json:"size"`
	}
	json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Received != 400 || st.Size != int64(len(content)) {
		t.Fatalf("status after bad chunk: got received=%d size=%d, want 400/%d", st.Received, st.Size, len(content))
	}

	// ---- retry second chunk with correct hash ----
	if rec = sendChunk(400, chunk2, ""); rec.Code != http.StatusOK {
		t.Fatalf("chunk2 retry: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// ---- complete verifies total hash and stages a pending change ----
	rec = doSyncReq(h, "POST", "/api/sync/upload/complete",
		fmt.Sprintf(`{"upload_id":%q}`, init.UploadID), collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("complete: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	changes, err := d.GetPendingChanges(project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	if changes[0].TargetPath != "media/video.mp4" {
		t.Fatalf("pending target = %q", changes[0].TargetPath)
	}
	if changes[0].SourceInstance != "instA" {
		t.Fatalf("pending source instance = %q", changes[0].SourceInstance)
	}
	if changes[0].StagedKey == "" {
		t.Fatal("expected staged_key to be set")
	}
	staged, err := stagedFile(project.ID, filepath.Join(h.StorageRoot, "proj"), h.StorageRoot, "", collabID, "media/video.mp4", changes[0].StagedKey)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch (%d bytes vs %d)", len(got), len(content))
	}
}

func TestChunkedUploadRejectsBadPathAndForeignUser(t *testing.T) {
	h, _, project, collabID := setupUploadFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	// Path traversal rejected at init.
	body := fmt.Sprintf(`{"project_id":%s,"path":"../../escape.mp4","size":10,"sha256":"x"}`, pid)
	if rec := doSyncReq(h, "POST", "/api/sync/upload/init", body, collabID, "application/json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal init: expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	// A user who is not a member cannot even start.
	stranger, _ := h.Database.CreateUser("stranger", "pass", "user", 0)
	body = fmt.Sprintf(`{"project_id":%s,"path":"media/v.mp4","size":10,"sha256":"x"}`, pid)
	if rec := doSyncReq(h, "POST", "/api/sync/upload/init", body, stranger.ID, "application/json"); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign init: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestManifestETag304(t *testing.T) {
	h, _, project, collabID := setupUploadFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	os.WriteFile(filepath.Join(h.StorageRoot, "proj", "clip.txt"), []byte("uno"), 0o644)

	target := "/api/sync/manifest?project_id=" + pid
	rec := doSyncReq(h, "GET", target, "", collabID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("manifest response missing ETag")
	}

	// Unchanged tree → 304 Not Modified.
	r := reqWithUser("GET", target, "", collabID, "")
	r.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, r)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("conditional manifest: expected 304, got %d", rec304.Code)
	}

	// Tree changed → new ETag and 200 again.
	os.WriteFile(filepath.Join(h.StorageRoot, "proj", "clip.txt"), []byte("dos!!"), 0o644)
	r = reqWithUser("GET", target, "", collabID, "")
	r.Header.Set("If-None-Match", etag)
	rec200 := httptest.NewRecorder()
	h.ServeHTTP(rec200, r)
	if rec200.Code != http.StatusOK {
		t.Fatalf("manifest after change: expected 200, got %d", rec200.Code)
	}
	if rec200.Header().Get("ETag") == etag {
		t.Fatal("ETag did not change after file modification")
	}
}

func TestRangedDownload206(t *testing.T) {
	h, _, project, collabID := setupUploadFixture(t)
	pid := strconv.FormatInt(project.ID, 10)

	content := []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
	os.WriteFile(filepath.Join(h.StorageRoot, "proj", "take.bin"), content, 0o644)

	target := "/api/sync/file?project_id=" + pid + "&path=take.bin"
	r := reqWithUser("GET", target, "", collabID, "")
	r.Header.Set("Range", "bytes=5-9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("ranged GET: expected 206, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), content[5:10]) {
		t.Fatalf("range slice mismatch: %q", rec.Body.String())
	}
	if rec.Header().Get("Content-Range") == "" {
		t.Fatal("missing Content-Range header")
	}
}

// fakeOwner emulates the owner side of the chunk protocol + manifest endpoint
// so the SyncClient's large-file path can be exercised end to end.
type fakeOwner struct {
	mux        *http.ServeMux
	sessions   map[string]*bytes.Buffer
	received   map[string]int64
	manifest   string // canonical manifest JSON served by pull
	rules      string // effective-rules snapshot published in X-EspejoSync-Rules
	pullCalls  int
	pushCalls  int
	etagCalls  int
	completeOK bool
}

func newFakeOwner(content map[string][]byte) *fakeOwner {
	f := &fakeOwner{
		mux:      http.NewServeMux(),
		sessions: map[string]*bytes.Buffer{},
		received: map[string]int64{},
	}
	m := sync.Manifest{}
	for p, c := range content {
		m[p] = sync.FileMeta{Hash: shaHex(c), Size: int64(len(c))}
	}
	f.manifest = m.Marshal()

	auth := func(w http.ResponseWriter, r *http.Request) bool {
		u, p, ok := r.BasicAuth()
		if !ok || u != "collab" || p != "pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}

	f.mux.HandleFunc("/api/sync/upload/init", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var req struct {
			ProjectID int64  `json:"project_id"`
			Path      string `json:"path"`
			Size      int64  `json:"size"`
			SHA256    string `json:"sha256"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		id := fmt.Sprintf("up-%s", req.Path)
		f.sessions[id] = &bytes.Buffer{}
		f.received[id] = 0
		w.Write([]byte(fmt.Sprintf(`{"upload_id":%q,"chunk_size":%d}`, id, sync.ChunkSize)))
	})

	f.mux.HandleFunc("/api/sync/upload/chunk", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		id := r.URL.Query().Get("upload_id")
		offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		buf := f.sessions[id]
		if buf == nil || offset != f.received[id] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || shaHex(body) != r.Header.Get("X-Chunk-Sha256") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		buf.Write(body)
		f.received[id] += int64(len(body))
		w.Write([]byte(`{"received":` + strconv.FormatInt(f.received[id], 10) + `}`))
	})

	// Status is the read-only capability probe the bridge client uses to tell
	// a connected chunked route from an old target without one (D-22).
	f.mux.HandleFunc("/api/sync/upload/status", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"unknown upload"}`))
	})

	f.mux.HandleFunc("/api/sync/upload/complete", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var req struct {
			UploadID string `json:"upload_id"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		// upload_id has the form "up-<path>"; resolve expected bytes by path.
		expected, ok := content[strings.TrimPrefix(req.UploadID, "up-")]
		if !ok {
			http.Error(w, `{"error":"unknown upload"}`, http.StatusNotFound)
			return
		}
		if !bytes.Equal(f.sessions[req.UploadID].Bytes(), expected) {
			http.Error(w, `{"error":"content mismatch"}`, http.StatusBadRequest)
			return
		}
		f.completeOK = true
		w.Write([]byte(`{"change_id":99}`))
	})

	f.mux.HandleFunc("/api/sync/push", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.pushCalls++
		w.Write([]byte(`{"message":"ok","count":1}`))
	})

	f.mux.HandleFunc("/api/sync/manifest", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.etagCalls++
		etag := `"` + sync.ShortHash(f.manifest) + `"`
		if f.rules != "" {
			w.Header().Set("X-EspejoSync-Rules", f.rules)
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Write([]byte(`{"manifest":` + strconv.Quote(f.manifest) + `,"etag":` + strconv.Quote(etag) + `}`))
	})

	f.mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.pullCalls++
		if f.rules != "" {
			w.Header().Set("X-EspejoSync-Rules", f.rules)
		}
		w.Write([]byte(`{"manifest":` + strconv.Quote(f.manifest) + `,"ops":[]}`))
	})
	return f
}

func TestClientLargeFilePushUsesChunks(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024 // shrink for the test
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(filepath.Join(localDir, "media"), 0o755)
	big := bytes.Repeat([]byte("V"), 3000)
	os.WriteFile(filepath.Join(localDir, "media", "big.mp4"), big, 0o644)
	small := []byte("small file")
	os.WriteFile(filepath.Join(localDir, "small.txt"), small, 0o644)

	content := map[string][]byte{"media/big.mp4": big, "small.txt": small}
	owner := newFakeOwner(content)
	server := httptest.NewServer(owner.mux)
	defer server.Close()

	d.AddRemoteProject(server.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, localDir)
	rp, err := d.GetRemoteProject(server.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	n, err := c.PushChanges(rp)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 ops pushed, got %d", n)
	}
	if !owner.completeOK {
		t.Fatal("chunked upload never completed")
	}
	if owner.pushCalls != 1 {
		t.Fatalf("expected exactly 1 multipart push (small files), got %d", owner.pushCalls)
	}
	if got := owner.sessions["up-media/big.mp4"]; got == nil || !bytes.Equal(got.Bytes(), big) {
		t.Fatalf("owner received wrong big-file content (%d bytes)", len(got.Bytes()))
	}

	// Outgoing manifest must now include both files so nothing is re-sent.
	rp2, _ := d.GetRemoteProject(server.URL, 42)
	outgoing, err := sync.LoadManifest(rp2.OutgoingManifest)
	if err != nil {
		t.Fatalf("outgoing manifest corrupt: %v", err)
	}
	if len(outgoing) != 2 {
		t.Fatalf("outgoing manifest has %d entries, want 2", len(outgoing))
	}
	if outgoing["media/big.mp4"].Hash != shaHex(big) {
		t.Fatal("big file hash not recorded in outgoing manifest")
	}
}

func TestPullSkipsWhenOwnerUnchanged(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)

	content := map[string][]byte{"clip.mp4": []byte("video-bytes")}
	owner := newFakeOwner(content)
	server := httptest.NewServer(owner.mux)
	defer server.Close()

	d.AddRemoteProject(server.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, localDir)
	rp, err := d.GetRemoteProject(server.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	// Create collaborator user for acting principal
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}

	// First pull: no stored manifest → full pull path.
	if _, err := c.PullChanges(rp, collab.ID); err != nil {
		t.Fatalf("first pull failed: %v", err)
	}
	if owner.pullCalls != 1 || owner.etagCalls != 0 {
		t.Fatalf("first pull: pullCalls=%d etagCalls=%d, want 1/0", owner.pullCalls, owner.etagCalls)
	}

	// Second pull with unchanged owner tree must short-circuit via ETag 304.
	rp2, _ := d.GetRemoteProject(server.URL, 42)
	n, err := c.PullChanges(rp2, collab.ID)
	if err != nil {
		t.Fatalf("second pull failed: %v", err)
	}
	if n != 0 {
		t.Fatalf("second pull staged %d changes, want 0", n)
	}
	if owner.pullCalls != 1 {
		t.Fatalf("304 fast path did not skip /api/sync/pull (pullCalls=%d)", owner.pullCalls)
	}
	if owner.etagCalls != 1 {
		t.Fatalf("expected exactly one ETag check, got %d", owner.etagCalls)
	}
	// 23.19-fix: a 304 is still a successful exchange; presence must advance
	// so a forced sync does not look like a disconnection in the UI.
	rp3, _ := d.GetRemoteProject(server.URL, 42)
	if rp3.LastSeenAt == nil {
		t.Fatal("304 fast path did not refresh last_seen_at")
	}
}

// 23.19-fix (owner bug 3): the ETag covers only the tree. A rule change with
// no file change must still trigger a full pull, otherwise the collaborator
// keeps the old classification forever while the manifest answers 304.
func TestPullForcesFullWhenClassificationChanges(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)
	owner := newFakeOwner(map[string][]byte{"clip.mp4": []byte("video-bytes")})
	owner.rules = `{"rules":{".mp4":"persistent"}}`
	server := httptest.NewServer(owner.mux)
	defer server.Close()
	d.AddRemoteProject(server.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, localDir)
	rp, err := d.GetRemoteProject(server.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, collab.ID); err != nil {
		t.Fatalf("first pull: %v", err)
	}
	if owner.pullCalls != 1 {
		t.Fatalf("first pull calls = %d, want 1", owner.pullCalls)
	}

	owner.rules = `{"rules":{".mp4":"project"}}` // same tree, different rule
	rp2, _ := d.GetRemoteProject(server.URL, 42)
	if _, err := c.PullChanges(rp2, collab.ID); err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if owner.pullCalls != 2 {
		t.Fatalf("classification change was skipped by ETag 304 (pullCalls=%d)", owner.pullCalls)
	}
	stored, err := d.GetSetting(rulesFingerprintKey(rp))
	if err != nil || stored != owner.rules {
		t.Fatalf("stored rules fingerprint = %q, want %q (%v)", stored, owner.rules, err)
	}
}

// TestChunkedUploadRejectsBadTotalHash proves the integrity guarantee at the
// complete step: a session initialised with the wrong total SHA-256 streams its
// chunks fine but is refused when complete verifies the assembled blob.
func TestChunkedUploadRejectsBadTotalHash(t *testing.T) {
	h, _, project, collabID := setupUploadFixture(t)
	content := bytes.Repeat([]byte("media"), 200)
	pid := strconv.FormatInt(project.ID, 10)

	initBody := fmt.Sprintf(`{"project_id":%s,"path":"media/take.mp4","size":%d,"sha256":%q}`,
		pid, len(content), shaHex([]byte("the wrong content")))
	rec := doSyncReq(h, "POST", "/api/sync/upload/init", initBody, collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("init: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	json.Unmarshal(rec.Body.Bytes(), &init)

	target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=0", init.UploadID)
	r := reqWithUser("PUT", target, "", collabID, "")
	r.Body = io.NopCloser(bytes.NewReader(content))
	r.Header.Set("X-Chunk-Sha256", shaHex(content))
	if rec = doSyncReqRecorder(h, r); rec.Code != http.StatusOK {
		t.Fatalf("chunk: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doSyncReq(h, "POST", "/api/sync/upload/complete",
		fmt.Sprintf(`{"upload_id":%q}`, init.UploadID), collabID, "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("complete with bad total hash: expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	staged := filepath.Join(h.StorageRoot, "proj", ".pending", strconv.FormatInt(collabID, 10), "media", "take.mp4")
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatalf("a bad-hash upload must not be staged: %v", err)
	}
	changes, _ := h.Database.GetPendingChanges(project.ID)
	if len(changes) != 0 {
		t.Fatalf("expected no pending changes after bad hash, got %d", len(changes))
	}
}

func doSyncReqRecorder(h *SyncHandler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// TestBridgeLargeFilePushUsesChunkedRoute is the D-22 integration: a file
// above the (simulated) 64 MiB guard traverses bridge → /api/sync/upload/* →
// staging under data_root, with per-chunk and total SHA-256 and no multipart
// body. The threshold is shrunk instead of materialising 35 GB on disk.
func TestBridgeLargeFilePushUsesChunkedRoute(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)
	big := bytes.Repeat([]byte("B"), 3000)
	os.WriteFile(filepath.Join(localDir, "big.mp4"), big, 0o644)

	owner := newFakeOwner(map[string][]byte{"big.mp4": big})
	server := httptest.NewServer(owner.mux)
	defer server.Close()

	d.AddRemoteProject(server.URL, "bridge-proj", 42, "/", "rw", "collab", "pass", "", 0)
	rps, _ := d.ListRemoteProjects()
	if err := d.SetRemoteProjectBridge(int64(rps[0].ID), true, "inst-c"); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rps[0].ID), localDir); err != nil {
		t.Fatal(err)
	}
	rps, _ = d.ListRemoteProjects()
	rp := rps[0]

	c := &SyncClient{Database: d}
	n, err := c.PushChanges(&rp)
	if err != nil {
		t.Fatalf("bridge push failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 large op via chunks, got %d", n)
	}
	if !owner.completeOK {
		t.Fatal("chunked upload never completed on the bridge route")
	}
	if owner.pushCalls != 0 {
		t.Fatalf("large file must not use the in-memory multipart bridge body, pushCalls=%d", owner.pushCalls)
	}
	if got := owner.sessions["up-big.mp4"]; got == nil || !bytes.Equal(got.Bytes(), big) {
		t.Fatalf("bridge received wrong big-file content (%v bytes)", len(got.Bytes()))
	}
}

// TestBridgeChunkedRouteUnconnectedKeepsGuard proves the guard is only lifted
// for a connected route: a target whose mux has no /api/sync/upload/status
// handler answers a plain-text 404, so the original 64 MiB rejection stands.
func TestBridgeChunkedRouteUnconnectedKeepsGuard(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)
	os.WriteFile(filepath.Join(localDir, "big.bin"), bytes.Repeat([]byte("B"), 3000), 0o644)

	server := httptest.NewServer(http.NewServeMux())
	defer server.Close()

	d.AddRemoteProject(server.URL, "old-bridge", 42, "/", "rw", "collab", "pass", "", 0)
	rps, _ := d.ListRemoteProjects()
	d.SetRemoteProjectBridge(int64(rps[0].ID), true, "inst-c")
	d.UpdateRemoteProjectLocalPath(int64(rps[0].ID), localDir)
	rps, _ = d.ListRemoteProjects()
	rp := rps[0]

	c := &SyncClient{Database: d}
	if _, err := c.PushChanges(&rp); err == nil || !strings.Contains(err.Error(), "exceeds bridge limit") {
		t.Fatalf("expected bridge guard error for unconnected route, got %v", err)
	}
}
