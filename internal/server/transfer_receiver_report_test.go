package server

// Tests for 24.15-04 (G-24.15-2/3d/3e): receiver-side transfer reporting.
// Direction-isolated composite keys, exact clear per direction/session,
// live reporting during reception, and post-completion TTL behaviour.
// All status reads go through the real mux + gate cookie.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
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
