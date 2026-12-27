package server

// Slice 2 verification (24.5 gap): the dashboard monitors BOTH directions.
// The push/status route is mux-registered behind gateMW and must report a
// live upload with its real phase and byte counters — the same contract the
// pull/status route already pins for downloads. Without this assertion a
// regression that only ever reports downloads would still pass the suite.
// No new endpoint or state: ReportTransfer and the existing route are used.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPushStatusRoute_MuxGatedReportsUploadPhase(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	get := func(id string, cookieVal string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/remote-projects/push/status?id="+id, nil)
		if cookieVal != "" {
			req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// The real gate applies to the upload monitor too.
	if rec := get("1", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("push/status without cookie: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	type status struct {
		Active    bool   `json:"active"`
		Phase     string `json:"phase"`
		Transport string `json:"transport"`
		Bytes     int64  `json:"bytes"`
		Total     int64  `json:"total"`
	}

	// Idle project: no invented progress.
	var idle status
	rec := get("910101", cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("idle push/status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &idle); err != nil {
		t.Fatalf("idle push/status JSON: %v (%s)", err, rec.Body.String())
	}
	if idle.Active {
		t.Errorf("idle push/status active=%v, want false", idle.Active)
	}

	// In-flight upload: the exact phase and counters the UI ring consumes.
	ReportTransfer(910101, "push", "http", 10, 20)
	defer ClearTransfer(910101)
	var live status
	rec = get("910101", cookieVal)
	if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil {
		t.Fatalf("live push/status JSON: %v (%s)", err, rec.Body.String())
	}
	if !live.Active || live.Phase != "push" || live.Transport != "http" || live.Bytes != 10 || live.Total != 20 {
		t.Errorf("push/status = %+v, want active push/http 10/20", live)
	}
}
