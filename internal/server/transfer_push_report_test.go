package server

// Test for 24.9-05 Task 1 (tracer): ReportTransferDetailed is wired at the
// real push byte boundary in handleRemoteProjectPush, called through the real
// mux + gate cookie. Verifies routes are registered (push/pull/push/status/
// pull/status via gateMW) and /api/remote-projects/push/cancel is NOT
// registered (must not be used, D-24.9-18).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	espsync "espejosync/internal/sync"
)

func TestRemoteProjectPushReportsTransfer(t *testing.T) {
	owner := newMoveLargeOwner(t)
	collab := newTestServerWithWiring(t)

	mux := http.NewServeMux()
	if err := collab.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	withCookie := func(req *http.Request) *http.Request {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		return req
	}

	// --- Route registration verification -----------------------------------
	// push, pull, push/status, pull/status must exist behind gateMW.
	// Probe with the opposite method: a registered route returns 405
	// (method not allowed) from its handler; an unregistered route returns
	// 404 from the mux.
	mustRegister := func(method, path string) {
		t.Helper()
		probeMethod := "GET"
		if method == "GET" {
			probeMethod = "POST"
		}
		req := httptest.NewRequest(probeMethod, path, nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound {
			t.Errorf("route %s %s not registered (got 404 from mux)", method, path)
		}
	}
	mustRegister("POST", "/api/remote-projects/push?id=1")
	mustRegister("POST", "/api/remote-projects/pull?id=1")
	mustRegister("GET", "/api/remote-projects/push/status?id=1")
	mustRegister("GET", "/api/remote-projects/pull/status?id=1")

	// /api/remote-projects/push/cancel must NOT be registered (D-24.9-18).
	req := httptest.NewRequest("POST", "/api/remote-projects/push/cancel?id=1", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("/api/remote-projects/push/cancel registered (got %d), must be absent", rec.Code)
	}

	// --- Capture ReportTransferDetailed via test hook ----------------------
	var mu sync.Mutex
	var captured TransferState
	testHookReportTransferDetailed = func(st TransferState) {
		mu.Lock()
		captured = st
		mu.Unlock()
	}
	defer func() { testHookReportTransferDetailed = nil }()

	// --- Set up a local file to push (real bytes) --------------------------
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("AAAA")
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = os.Stat(filepath.Join(localDir, "clip.mp4"))
	_, _ = espsync.HashFile(filepath.Join(localDir, "clip.mp4"))
	// Outgoing manifest does NOT include clip.mp4 => it appears as a new upload.
	initial := espsync.Manifest{}

	if err := collab.database.AddRemoteProject(owner.server.URL, "media", owner.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetRemoteProjectOutgoingManifest(1, initial.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := collab.database.GetRemoteProject(owner.server.URL, owner.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	// --- Push through the real mux + gate cookie ---------------------------
	req = withCookie(httptest.NewRequest("POST", fmt.Sprintf("/api/remote-projects/push?id=%d", rp.ID), nil))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push: %d %s", rec.Code, rec.Body.String())
	}

	// --- Verify ReportTransferDetailed was called with push phase ---------
	mu.Lock()
	st := captured
	mu.Unlock()
	if st.Phase != "push" {
		t.Errorf("phase=%q, want push", st.Phase)
	}
	if st.Direction != "push" {
		t.Errorf("direction=%q, want push", st.Direction)
	}
	if st.Source != "remote_projects" {
		t.Errorf("source=%q, want remote_projects", st.Source)
	}
	if st.Bytes == 0 {
		t.Errorf("bytes=%d, want > 0 (real bytes crossed the wire)", st.Bytes)
	}
	if st.ProjectName != rp.ProjectName {
		t.Errorf("project_name=%q, want %q", st.ProjectName, rp.ProjectName)
	}
	if st.Server != rp.ServerURL {
		t.Errorf("server=%q, want %q", st.Server, rp.ServerURL)
	}
	if st.RealAck {
		t.Errorf("real_ack=%v, want false (canonical apply happens on owner side)", st.RealAck)
	}
	if st.ID != strconv.FormatInt(int64(rp.ID), 10) {
		t.Errorf("id=%q, want %q", st.ID, strconv.FormatInt(int64(rp.ID), 10))
	}
}

// Regression coverage for WR-03 + WR-04 (24.9-13 gap closure): compound-key
// lookup in the status endpoints and the ClearTransferByKey cleanup call site.

// TestTransferStatusFindsCompoundKey: a transfer stored under a detailed
// compound key (<rpID>|source|direction|session_id) must stay visible to
// /api/remote-projects/{push,pull}/status?id=<rpID> via the compound-key
// fallback, and pull/status must keep gating on the pull phase.
func TestTransferStatusFindsCompoundKey(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	withCookie := func(req *http.Request) *http.Request {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		return req
	}
	getStatus := func(kind, id string) *httptest.ResponseRecorder {
		req := withCookie(httptest.NewRequest("GET", "/api/remote-projects/"+kind+"/status?id="+id, nil))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	key := "910301|remote_projects|push|sess-1"
	transfers[key] = TransferState{
		Phase:       "push",
		Transport:   "http",
		Bytes:       42,
		Total:       100,
		Source:      "remote_projects",
		Direction:   "push",
		SessionID:   "sess-1",
		ProjectName: "media",
	}
	defer ClearTransferByKey(key)

	type status struct {
		Active bool   `json:"active"`
		Phase  string `json:"phase"`
		Bytes  int64  `json:"bytes"`
	}

	// Compound key found through the legacy rpID query param.
	var push status
	if err := json.Unmarshal(getStatus("push", "910301").Body.Bytes(), &push); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if !push.Active || push.Phase != "push" || push.Bytes != 42 {
		t.Errorf("push/status = %+v, want active push bytes 42", push)
	}

	// pull/status stays inactive for a push-phase entry (phase gate intact).
	var pull struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(getStatus("pull", "910301").Body.Bytes(), &pull); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if pull.Active {
		t.Errorf("pull/status active=%v for push-phase entry, want false", pull.Active)
	}
}

// TestClearTransferByKeyRemovesCompoundKeyedEntry: ClearTransferByKey deletes
// the exact detailed key, covering the cleanup call site wired for WR-03.
func TestClearTransferByKeyRemovesCompoundKeyedEntry(t *testing.T) {
	key := "910302|bridge|push|sess-2"
	transfers[key] = TransferState{
		Phase:      "push",
		Bytes:      7,
		Total:      7,
		Source:     "bridge",
		Direction:  "push",
		SessionID:  "sess-2",
	}
	ClearTransferByKey(key)
	transferMu.Lock()
	defer transferMu.Unlock()
	if _, ok := transfers[key]; ok {
		t.Fatalf("ClearTransferByKey(%q) did not remove the entry", key)
	}
}
