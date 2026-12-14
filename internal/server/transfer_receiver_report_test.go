package server

// Tests for 24.15-04 (G-24.15-2/3d/3e): receiver-side transfer reporting.
// Direction-isolated composite keys, exact clear per direction/session,
// live reporting during reception, and post-completion TTL behaviour.
// All status reads go through the real mux + gate cookie.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"espejosync/internal/db"
	espsync "espejosync/internal/sync"
)

type receiverStatus struct {
	Active    bool   `json:"active"`
	Phase     string `json:"phase"`
	Direction string `json:"direction"`
	Bytes     int64  `json:"bytes"`
	Total     int64  `json:"total"`
}

func receiverStatusMux(t *testing.T) (*http.ServeMux, string) {
	t.Helper()
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return mux, cookieVal
}

func receiverGetStatus(t *testing.T, mux *http.ServeMux, cookieVal, kind string, id int64) receiverStatus {
	t.Helper()
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/remote-projects/%s/status?id=%d", kind, id), nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s/status: got %d (%s)", kind, rec.Code, rec.Body.String())
	}
	var st receiverStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("%s/status bad JSON: %v (%s)", kind, err, rec.Body.String())
	}
	return st
}

// TestTransferDirectionIsolation (24.15-04 Task 1 tracer, G-24.15-3e):
// a pull and a push reported as composites (id empty) for the same rpID
// must not overwrite each other: push/status reads push, pull/status
// reads pull.
func TestTransferDirectionIsolation(t *testing.T) {
	mux, cookieVal := receiverStatusMux(t)
	const rpID = 910401

	ReportTransferDetailed(rpID, "pull", "http", 111, 222, "sync", "pull", "media", "", "", "", "", "transfer", "sess-pull-1", false, false, false)
	ReportTransferDetailed(rpID, "push", "http", 333, 444, "sync", "push", "media", "", "", "", "", "transfer", "sess-push-1", false, false, false)
	defer func() {
		clearTransferComposite(rpID, "sync", "pull", "sess-pull-1")
		clearTransferComposite(rpID, "sync", "push", "sess-push-1")
	}()

	push := receiverGetStatus(t, mux, cookieVal, "push", rpID)
	if !push.Active || push.Direction != "push" || push.Phase != "push" || push.Bytes != 333 {
		t.Errorf("push/status = %+v, want active push bytes 333", push)
	}
	pull := receiverGetStatus(t, mux, cookieVal, "pull", rpID)
	if !pull.Active || pull.Direction != "pull" || pull.Phase != "pull" || pull.Bytes != 111 {
		t.Errorf("pull/status = %+v, want active pull bytes 111", pull)
	}
}

// TestTransferDirectionIsolationClearExact (24.15-04 Task 1, G-24.15-3e):
// clearing the push composite must leave the live pull composite for the
// same rpID intact. A direction-blind prefix sweep would delete both and
// fail here.
func TestTransferDirectionIsolationClearExact(t *testing.T) {
	mux, cookieVal := receiverStatusMux(t)
	const rpID = 910402

	ReportTransferDetailed(rpID, "push", "http", 10, 20, "sync", "push", "media", "", "", "", "", "transfer", "sess-push-2", false, false, false)
	ReportTransferDetailed(rpID, "pull", "http", 30, 40, "sync", "pull", "media", "", "", "", "", "transfer", "sess-pull-2", false, false, false)
	defer clearTransferComposite(rpID, "sync", "pull", "sess-pull-2")

	clearTransferComposite(rpID, "sync", "push", "sess-push-2")

	push := receiverGetStatus(t, mux, cookieVal, "push", rpID)
	if push.Active {
		t.Errorf("push/status active=%v after exact push clear, want false (%+v)", push.Active, push)
	}
	pull := receiverGetStatus(t, mux, cookieVal, "pull", rpID)
	if !pull.Active || pull.Direction != "pull" || pull.Bytes != 30 {
		t.Errorf("pull/status = %+v after push clear, want active pull bytes 30 (other direction untouched)", pull)
	}
}

// addResolvedRpFixture inserts a dummy remote_projects row and then the
// row for projectID, so the resolved rpID differs from the local
// projectID (rpID != projectID). Returns the resolved rpID.
func addResolvedRpFixture(t *testing.T, d *db.Database, projectID int64) int64 {
	t.Helper()
	if err := d.AddRemoteProject("http://127.0.0.1:1", "dummy", 999999, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://127.0.0.1:2", "media", projectID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByProjectID(projectID)
	if err != nil || rp == nil {
		t.Fatalf("GetRemoteProjectByProjectID(%d): rp=%v err=%v", projectID, rp, err)
	}
	if int64(rp.ID) == projectID {
		t.Fatalf("fixture broken: resolved rpID %d equals projectID %d", rp.ID, projectID)
	}
	return int64(rp.ID)
}

// TestTransferReceiverPushLiveReportDuringMultipart (24.15-04 Task 2,
// Test 1 TIMING): a multipart push whose body is a slow io.Pipe must
// produce a live report (rpID resolved, push, sent > 0) BEFORE the body
// finishes being sent. A single post-parse report with sent = 0/bytes at
// the end cannot pass: the writer is still blocked holding the pipe open
// when the live report is asserted.
func TestTransferReceiverPushLiveReportDuringMultipart(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	_ = addResolvedRpFixture(t, d, project.ID) // colliding row stays in the DB (24.15-08 regression shape)
	reportID := project.ID                     // receiver reports key by the verified projectID, never the polymorphic row id
	receiverInstanceID, _ := d.GetOrCreateInstanceID()

	// A live pull entry for the same rpID must survive the push clear.
	ReportTransferDetailed(reportID, "pull", "http", 77, 88, "sync", "pull", project.Name, "", "", "", "", "transfer", "sess-pull-live", false, false, false)
	defer clearTransferComposite(reportID, "sync", "pull", "sess-pull-live")

	var mu sync.Mutex
	var reports []TransferState
	liveCh := make(chan TransferState, 1024)
	testHookReportTransferDetailed = func(st TransferState) {
		mu.Lock()
		reports = append(reports, st)
		mu.Unlock()
		liveCh <- st
	}
	defer func() { testHookReportTransferDetailed = nil }()

	content := bytes.Repeat([]byte("x"), 2000)
	pr, pw := io.Pipe()
	req := httptest.NewRequest("POST", "/api/sync/push", pr)
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	req = withUserID(req, collabID)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, req)
	}()

	cleanupBlocked := func() {
		_ = pw.CloseWithError(io.ErrUnexpectedEOF)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}

	mw := multipart.NewWriter(pw)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	// The emitter writes project_id as the first field (client_sync.go).
	if err := mw.WriteField("project_id", strconv.FormatInt(project.ID, 10)); err != nil {
		cleanupBlocked()
		t.Fatalf("write project_id: %v", err)
	}
	_ = mw.WriteField("instance_id", "inst-sender")
	_ = mw.WriteField("instance_name", "PC-Collab")
	opsJSON, _ := json.Marshal([]espsync.Op{{Type: "upload", Path: "clip.txt", Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(opsJSON))
	manifest := espsync.Manifest{"clip.txt": {Hash: shaHex(content), Size: int64(len(content))}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, err := mw.CreateFormFile("clip.txt", "clip.txt")
	if err != nil {
		cleanupBlocked()
		t.Fatalf("create file part: %v", err)
	}
	if _, err := part.Write(content[:300]); err != nil {
		cleanupBlocked()
		t.Fatalf("write partial file content: %v", err)
	}

	// TIMING ASSERTION: body is still open (writer has sent only part of
	// the file), yet a live push report with sent > 0 must already exist.
	var live TransferState
	liveFound := false
	deadline := time.After(10 * time.Second)
	for !liveFound {
		select {
		case st := <-liveCh:
			if st.Direction == "push" && st.Phase == "push" && st.Source == "sync" && st.Bytes > 0 {
				live = st
				liveFound = true
			}
		case <-deadline:
			cleanupBlocked()
			t.Fatalf("no live push report during reception (body still open); reports so far: %+v", reports)
		}
	}
	select {
	case <-done:
		t.Fatalf("handler finished before body completed; live=%+v", live)
	default:
	}
	if live.ID != strconv.FormatInt(reportID, 10) {
		t.Errorf("live report id=%q, want resolved rpID %d", live.ID, reportID)
	}
	if live.SessionID != receiverInstanceID {
		t.Errorf("live report session_id=%q, want receiver instance %q", live.SessionID, receiverInstanceID)
	}

	// Complete the body: handler must finish 200, the final report must
	// carry the resolved rpID, and the exact composite must be cleared.
	if _, err := part.Write(content[300:]); err != nil {
		cleanupBlocked()
		t.Fatalf("write rest of file: %v", err)
	}
	if err := mw.Close(); err != nil {
		cleanupBlocked()
		t.Fatalf("close multipart: %v", err)
	}
	_ = pw.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("handler did not finish after body completed")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("push: got %d (%s)", rec.Code, rec.Body.String())
	}
	mu.Lock()
	finalFound := false
	for _, st := range reports {
		if st.ProjectName == project.Name && st.Bytes == int64(len(content)) && st.Direction == "push" {
			finalFound = true
			if st.ID != strconv.FormatInt(reportID, 10) {
				t.Errorf("final report id=%q, want resolved rpID %d", st.ID, reportID)
			}
		}
	}
	mu.Unlock()
	if !finalFound {
		t.Errorf("no final push report with project name and %d bytes; reports=%+v", len(content), reports)
	}
	if st, ok := transferByIDDirection(reportID, "push"); ok {
		t.Errorf("push entry still readable after handler with live report: %+v, want cleared", st)
	}
	if st, ok := transferByIDDirection(reportID, "pull"); !ok || st.Bytes != 77 {
		t.Errorf("pull entry after push clear: ok=%v st=%+v, want intact pull bytes 77", ok, st)
	}
}

// TestTransferChunkReportsUnderProjectID (24.15-04 Task 2, Tests 2+3;
// remapped by 24.15-08): a chunked upload reports under the verified
// projectID (never sess.ID as the key, never the polymorphic remote row
// id); a partial chunk reads active through push/status; the completing
// chunk clears exactly its composite and leaves the other direction intact.
func TestTransferChunkReportsUnderProjectID(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	_ = addResolvedRpFixture(t, d, project.ID) // colliding row stays in the DB (24.15-08 regression shape)
	reportID := project.ID                     // receiver reports key by the verified projectID, never the polymorphic row id
	mux, cookieVal := receiverStatusMux(t)

	content := bytes.Repeat([]byte("0123456789"), 100) // 1000 B
	pid := strconv.FormatInt(project.ID, 10)
	initBody := fmt.Sprintf(`{"project_id":%s,"path":"media/video.mp4","size":%d,"sha256":%q,"instance_id":"instA","instance_name":"PC-Collab"}`,
		pid, len(content), shaHex(content))
	rec := doSyncReq(h, "POST", "/api/sync/upload/init", initBody, collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("init: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &init); err != nil || init.UploadID == "" {
		t.Fatalf("init payload: %s (%v)", rec.Body.String(), err)
	}
	defer clearTransferComposite(reportID, "upload", "upload", init.UploadID)

	sendChunk := func(offset int64, chunk []byte) *httptest.ResponseRecorder {
		target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=%d", init.UploadID, offset)
		r := reqWithUser("PUT", target, "", collabID, "")
		r.Body = io.NopCloser(bytes.NewReader(chunk))
		r.Header.Set("X-Chunk-Sha256", shaHex(chunk))
		wrec := httptest.NewRecorder()
		h.ServeHTTP(wrec, r)
		return wrec
	}

	// Partial chunk: status by resolved rpID reads active with real bytes.
	if rec := sendChunk(0, content[:400]); rec.Code != http.StatusOK {
		t.Fatalf("chunk1: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	st := receiverGetStatus(t, mux, cookieVal, "push", reportID)
	if !st.Active || st.Direction != "upload" || st.Bytes != 400 || st.Total != int64(len(content)) {
		t.Errorf("push/status after partial chunk = %+v, want active upload 400/%d under rpID %d", st, len(content), reportID)
	}
	transferMu.Lock()
	_, wrongKey := transfers[init.UploadID]
	_, rightKey := transfers[transferCompositeKey(reportID, "upload", "upload", init.UploadID)]
	transferMu.Unlock()
	if wrongKey {
		t.Errorf("chunk reported under legacy sess.ID key %q", init.UploadID)
	}
	if !rightKey {
		t.Errorf("no composite entry under rpID %d for upload session %q", reportID, init.UploadID)
	}

	// Seed a live pull for the same rpID, then complete the upload: only
	// the upload composite may be cleared.
	ReportTransferDetailed(reportID, "pull", "http", 55, 66, "sync", "pull", project.Name, "", "", "", "", "transfer", "sess-pull-chunk", false, false, false)
	defer clearTransferComposite(reportID, "sync", "pull", "sess-pull-chunk")

	if rec := sendChunk(400, content[400:]); rec.Code != http.StatusOK {
		t.Fatalf("chunk2: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	st = receiverGetStatus(t, mux, cookieVal, "push", reportID)
	if st.Active {
		t.Errorf("push/status active=%v after completing chunk, want cleared (%+v)", st.Active, st)
	}
	pull := receiverGetStatus(t, mux, cookieVal, "pull", reportID)
	if !pull.Active || pull.Direction != "pull" || pull.Bytes != 55 {
		t.Errorf("pull/status = %+v after upload clear, want intact pull bytes 55", pull)
	}
}

// TestDownloadReportObservableAfterHandlerReturn (24.15-04 Task 2,
// Test 4 POST-COMPLETION): a real download's single post-completion
// report must still be readable after the handler returns, and must
// expire by the 5-minute read TTL once its UpdatedAt is backdated. A
// clear on handler return would fail the first assertion.
func TestDownloadReportObservableAfterHandlerReturn(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	_ = addResolvedRpFixture(t, d, project.ID) // colliding row stays in the DB (24.15-08 regression shape)
	reportID := project.ID                     // receiver reports key by the verified projectID, never the polymorphic row id
	mux, cookieVal := receiverStatusMux(t)

	content := []byte("download observable after handler return")
	projDir := filepath.Join(h.StorageRoot, "proj")
	if err := os.WriteFile(filepath.Join(projDir, "download.txt"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	defer clearTransferComposite(reportID, "sync", "download", "")

	target := "/api/sync/file?project_id=" + strconv.FormatInt(project.ID, 10) + "&path=download.txt"
	rec := doSyncReq(h, "GET", target, "", collabID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("download: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != string(content) {
		t.Fatalf("downloaded content mismatch: %q", rec.Body.String())
	}

	// Handler has returned; the report must still be observable.
	st := receiverGetStatus(t, mux, cookieVal, "pull", reportID)
	if !st.Active || st.Direction != "download" || st.Bytes != int64(len(content)) {
		t.Errorf("pull/status after download handler return = %+v, want active download bytes %d", st, len(content))
	}
	push := receiverGetStatus(t, mux, cookieVal, "push", reportID)
	if push.Active {
		t.Errorf("push/status active=%v for download entry, want false", push.Active)
	}

	// Backdate past the TTL: the same status must now read inactive.
	transferMu.Lock()
	key := transferCompositeKey(reportID, "sync", "download", "")
	entry, ok := transfers[key]
	if !ok {
		transferMu.Unlock()
		t.Fatalf("download composite entry %q not found in transfers map", key)
	}
	entry.UpdatedAt = time.Now().Add(-6 * time.Minute)
	transfers[key] = entry
	transferMu.Unlock()

	st = receiverGetStatus(t, mux, cookieVal, "pull", reportID)
	if st.Active {
		t.Errorf("pull/status active=%v after TTL backdate, want false (%+v)", st.Active, st)
	}
}

// TestTransferPullFirstPushStatusMuxAuth (24.15-04 Task 3, G-24.15-3e):
// mux+auth regression through the real route table — a pull reported
// FIRST for an rpID must not make push/status return pull/download
// bytes (active:false for push), a later push report reads as push
// without displacing the pull, exact clear of the push leaves the pull
// intact, and the endpoints stay behind the gate cookie.
func TestTransferPullFirstPushStatusMuxAuth(t *testing.T) {
	mux, cookieVal := receiverStatusMux(t)
	const rpID = 910501

	// No cookie: the gate must reject before any status is served.
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/remote-projects/push/status?id=%d", rpID), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("push/status without gate cookie: got %d, want 401", rec.Code)
	}

	// Pull reported first.
	ReportTransferDetailed(rpID, "pull", "http", 700, 900, "sync", "pull", "media", "", "", "", "", "transfer", "sess-pull-3", false, false, false)
	defer clearTransferComposite(rpID, "sync", "pull", "sess-pull-3")

	push := receiverGetStatus(t, mux, cookieVal, "push", rpID)
	if push.Active {
		t.Errorf("push/status active=%v (%+v) with only a pull entry, want false", push.Active, push)
	}
	pull := receiverGetStatus(t, mux, cookieVal, "pull", rpID)
	if !pull.Active || pull.Direction != "pull" || pull.Bytes != 700 {
		t.Errorf("pull/status = %+v, want active pull bytes 700", pull)
	}

	// Later push report: reads as push, pull remains.
	ReportTransferDetailed(rpID, "push", "http", 300, 900, "sync", "push", "media", "", "", "", "", "transfer", "sess-push-3", false, false, false)
	push = receiverGetStatus(t, mux, cookieVal, "push", rpID)
	if !push.Active || push.Direction != "push" || push.Phase != "push" || push.Bytes != 300 {
		t.Errorf("push/status = %+v after push report, want active push bytes 300", push)
	}
	pull = receiverGetStatus(t, mux, cookieVal, "pull", rpID)
	if !pull.Active || pull.Direction != "pull" || pull.Bytes != 700 {
		t.Errorf("pull/status = %+v after push report, want pull intact bytes 700", pull)
	}

	// Exact clear of the push leaves the pull untouched.
	clearTransferComposite(rpID, "sync", "push", "sess-push-3")
	push = receiverGetStatus(t, mux, cookieVal, "push", rpID)
	if push.Active {
		t.Errorf("push/status active=%v after exact push clear, want false", push.Active)
	}
	pull = receiverGetStatus(t, mux, cookieVal, "pull", rpID)
	if !pull.Active || pull.Direction != "pull" || pull.Bytes != 700 {
		t.Errorf("pull/status = %+v after push clear, want intact pull bytes 700", pull)
	}
}

// TestTransferExpiredEntryNeverActive (24.15-04 Task 3, G-24.15-3d):
// entries whose UpdatedAt is older than the 5-minute read TTL never
// read active on either status endpoint, in either direction.
func TestTransferExpiredEntryNeverActive(t *testing.T) {
	mux, cookieVal := receiverStatusMux(t)
	const rpID = 910502

	ReportTransferDetailed(rpID, "push", "http", 10, 20, "sync", "push", "media", "", "", "", "", "transfer", "sess-push-ttl", false, false, false)
	ReportTransferDetailed(rpID, "pull", "http", 30, 40, "sync", "pull", "media", "", "", "", "", "transfer", "sess-pull-ttl", false, false, false)
	defer func() {
		clearTransferComposite(rpID, "sync", "push", "sess-push-ttl")
		clearTransferComposite(rpID, "sync", "pull", "sess-pull-ttl")
	}()

	// Sanity: both directions read active while fresh.
	if st := receiverGetStatus(t, mux, cookieVal, "push", rpID); !st.Active {
		t.Fatalf("fresh push/status inactive (%+v)", st)
	}
	if st := receiverGetStatus(t, mux, cookieVal, "pull", rpID); !st.Active {
		t.Fatalf("fresh pull/status inactive (%+v)", st)
	}

	// Backdate both entries past the TTL.
	transferMu.Lock()
	for _, key := range []string{
		transferCompositeKey(rpID, "sync", "push", "sess-push-ttl"),
		transferCompositeKey(rpID, "sync", "pull", "sess-pull-ttl"),
	} {
		entry, ok := transfers[key]
		if !ok {
			transferMu.Unlock()
			t.Fatalf("entry %q not found in transfers map", key)
		}
		entry.UpdatedAt = time.Now().Add(-6 * time.Minute)
		transfers[key] = entry
	}
	transferMu.Unlock()

	if st := receiverGetStatus(t, mux, cookieVal, "push", rpID); st.Active {
		t.Errorf("push/status active=%v for expired entry, want false (%+v)", st.Active, st)
	}
	if st := receiverGetStatus(t, mux, cookieVal, "pull", rpID); st.Active {
		t.Errorf("pull/status active=%v for expired entry, want false (%+v)", st.Active, st)
	}
}

// addCollidingRpFixture inserts a dummy remote row (so ids offset) plus ONE
// colliding remote_projects row whose project_id equals the local
// projectID but whose server_url is a different node. Returns the
// colliding row's id, which must differ from projectID. 24.15-08: the
// receiver must NOT key live reports under this row's id.
func addCollidingRpFixture(t *testing.T, d *db.Database, projectID int64) int64 {
	t.Helper()
	if err := d.AddRemoteProject("http://127.0.0.1:1", "dummy", 999999, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://127.0.0.1:2", "media-colision", projectID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByProjectID(projectID)
	if err != nil || rp == nil {
		t.Fatalf("GetRemoteProjectByProjectID(%d): rp=%v err=%v", projectID, rp, err)
	}
	if int64(rp.ID) == projectID {
		t.Fatalf("fixture broken: colliding row id %d equals projectID %d", rp.ID, projectID)
	}
	return int64(rp.ID)
}

// TestTransferReceiverReportsUnderProjectIDNoRowCollision (24.15-08 Task 2,
// Test 1): a slow-pipe multipart reception with NO remote row for the
// seeded id beyond one colliding row (same project_id, different
// server_url) must read ACTIVE under the seeded projectID during
// reception and clear exact at completion — today the live report keys
// under the colliding row id, so the seeded id reads inactive throughout.
func TestTransferReceiverReportsUnderProjectIDNoRowCollision(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	collidingID := addCollidingRpFixture(t, d, project.ID)
	mux, cookieVal := receiverStatusMux(t)

	content := bytes.Repeat([]byte("y"), 2000)
	pr, pw := io.Pipe()
	req := httptest.NewRequest("POST", "/api/sync/push", pr)
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	req = withUserID(req, collabID)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, req)
	}()
	cleanupBlocked := func() {
		_ = pw.CloseWithError(io.ErrUnexpectedEOF)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}

	mw := multipart.NewWriter(pw)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := mw.WriteField("project_id", strconv.FormatInt(project.ID, 10)); err != nil {
		cleanupBlocked()
		t.Fatalf("write project_id: %v", err)
	}
	_ = mw.WriteField("instance_id", "inst-sender")
	_ = mw.WriteField("instance_name", "PC-Collab")
	opsJSON, _ := json.Marshal([]espsync.Op{{Type: "upload", Path: "clip.txt", Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(opsJSON))
	manifest := espsync.Manifest{"clip.txt": {Hash: shaHex(content), Size: int64(len(content))}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, err := mw.CreateFormFile("clip.txt", "clip.txt")
	if err != nil {
		cleanupBlocked()
		t.Fatalf("create file part: %v", err)
	}
	if _, err := part.Write(content[:300]); err != nil {
		cleanupBlocked()
		t.Fatalf("write partial file content: %v", err)
	}

	// DURING reception (body still open): push/status under the SEEDED
	// projectID must read active; under the colliding row id it must not.
	deadline := time.Now().Add(10 * time.Second)
	var during receiverStatus
	for {
		during = receiverGetStatus(t, mux, cookieVal, "push", project.ID)
		if during.Active {
			break
		}
		if time.Now().After(deadline) {
			cleanupBlocked()
			t.Fatalf("push/status under seeded projectID %d never read active during reception (colliding row %d)", project.ID, collidingID)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if during.Direction != "push" || during.Bytes <= 0 {
		cleanupBlocked()
		t.Fatalf("live push/status = %+v, want active push with sent > 0", during)
	}
	if st := receiverGetStatus(t, mux, cookieVal, "push", collidingID); st.Active {
		cleanupBlocked()
		t.Fatalf("push/status under colliding row id %d active (%+v), want inactive: report must key by projectID", collidingID, st)
	}

	if _, err := part.Write(content[300:]); err != nil {
		cleanupBlocked()
		t.Fatalf("write rest of file: %v", err)
	}
	if err := mw.Close(); err != nil {
		cleanupBlocked()
		t.Fatalf("close multipart: %v", err)
	}
	_ = pw.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("handler did not finish after body completed")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("push: got %d (%s)", rec.Code, rec.Body.String())
	}
	if st := receiverGetStatus(t, mux, cookieVal, "push", project.ID); st.Active {
		t.Errorf("push/status active=%v after completion, want exact clear (%+v)", st.Active, st)
	}
}

// TestTransferChunkReportsUnderProjectIDNoRowCollision (24.15-08 Task 2,
// Test 2): chunked variant of the same fixture — a partial chunk reports
// under the verified projectID, not under the colliding row id, and the
// completing chunk clears exact under the projectID.
func TestTransferChunkReportsUnderProjectIDNoRowCollision(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	collidingID := addCollidingRpFixture(t, d, project.ID)
	mux, cookieVal := receiverStatusMux(t)

	content := bytes.Repeat([]byte("0123456789"), 100) // 1000 B
	pid := strconv.FormatInt(project.ID, 10)
	initBody := fmt.Sprintf(`{"project_id":%s,"path":"media/video.mp4","size":%d,"sha256":%q,"instance_id":"instA","instance_name":"PC-Collab"}`,
		pid, len(content), shaHex(content))
	rec := doSyncReq(h, "POST", "/api/sync/upload/init", initBody, collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("init: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &init); err != nil || init.UploadID == "" {
		t.Fatalf("init payload: %s (%v)", rec.Body.String(), err)
	}
	defer clearTransferComposite(project.ID, "upload", "upload", init.UploadID)

	sendChunk := func(offset int64, chunk []byte) *httptest.ResponseRecorder {
		target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=%d", init.UploadID, offset)
		r := reqWithUser("PUT", target, "", collabID, "")
		r.Body = io.NopCloser(bytes.NewReader(chunk))
		r.Header.Set("X-Chunk-Sha256", shaHex(chunk))
		wrec := httptest.NewRecorder()
		h.ServeHTTP(wrec, r)
		return wrec
	}

	if rec := sendChunk(0, content[:400]); rec.Code != http.StatusOK {
		t.Fatalf("chunk1: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	st := receiverGetStatus(t, mux, cookieVal, "push", project.ID)
	if !st.Active || st.Direction != "upload" || st.Bytes != 400 || st.Total != int64(len(content)) {
		t.Errorf("push/status after partial chunk = %+v, want active upload 400/%d under projectID %d", st, len(content), project.ID)
	}
	if st := receiverGetStatus(t, mux, cookieVal, "push", collidingID); st.Active {
		t.Errorf("push/status under colliding row id %d active (%+v), want inactive", collidingID, st)
	}

	if rec := sendChunk(400, content[400:]); rec.Code != http.StatusOK {
		t.Fatalf("chunk2: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	st = receiverGetStatus(t, mux, cookieVal, "push", project.ID)
	if st.Active {
		t.Errorf("push/status active=%v after completing chunk, want exact clear under projectID (%+v)", st.Active, st)
	}
}

// TestUploadCompleteStatusInactiveAfterComplete (24.15-08 Task 3, S3):
// after a chunked upload completes via handleUploadComplete, push/status
// under the projectID must read INACTIVE — the completing chunk already
// reported final bytes before its exact clear, and the post-completion
// re-report used to re-arm the entry until the 5-minute TTL (the phantom
// «bajando» source).
func TestUploadCompleteStatusInactiveAfterComplete(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	_ = d
	mux, cookieVal := receiverStatusMux(t)

	content := bytes.Repeat([]byte("0123456789"), 100) // 1000 B
	pid := strconv.FormatInt(project.ID, 10)
	initBody := fmt.Sprintf(`{"project_id":%s,"path":"media/video.mp4","size":%d,"sha256":%q,"instance_id":"instA","instance_name":"PC-Collab"}`,
		pid, len(content), shaHex(content))
	rec := doSyncReq(h, "POST", "/api/sync/upload/init", initBody, collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("init: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var init struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &init); err != nil || init.UploadID == "" {
		t.Fatalf("init payload: %s (%v)", rec.Body.String(), err)
	}
	defer clearTransferComposite(project.ID, "upload", "upload", init.UploadID)

	sendChunk := func(offset int64, chunk []byte) *httptest.ResponseRecorder {
		target := fmt.Sprintf("/api/sync/upload/chunk?upload_id=%s&offset=%d", init.UploadID, offset)
		r := reqWithUser("PUT", target, "", collabID, "")
		r.Body = io.NopCloser(bytes.NewReader(chunk))
		r.Header.Set("X-Chunk-Sha256", shaHex(chunk))
		wrec := httptest.NewRecorder()
		h.ServeHTTP(wrec, r)
		return wrec
	}
	if rec := sendChunk(0, content[:400]); rec.Code != http.StatusOK {
		t.Fatalf("chunk1: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := sendChunk(400, content[400:]); rec.Code != http.StatusOK {
		t.Fatalf("chunk2: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doSyncReq(h, "POST", "/api/sync/upload/complete",
		fmt.Sprintf(`{"upload_id":%q}`, init.UploadID), collabID, "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("complete: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	st := receiverGetStatus(t, mux, cookieVal, "push", project.ID)
	if st.Active {
		t.Errorf("push/status active=%v after handleUploadComplete, want inactive with no TTL re-arm (%+v)", st.Active, st)
	}
}
