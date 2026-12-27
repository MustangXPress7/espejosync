package server

// Test for 24.9-03: ReportTransferDetailed records all extended metadata
// fields and round-trips through handleTransferStatus with active=true,
// phase='push', real bytes. No new endpoint or route: the existing
// /api/remote-projects/push/status route is used.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestTransferDetailedRecordsAllFields(t *testing.T) {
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
	if rec := get("910201", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("push/status without cookie: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// Idle project: no invented progress, active=false (never read as success).
	rec := get("910201", cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("idle push/status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var idle map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &idle); err != nil {
		t.Fatalf("idle push/status JSON: %v (%s)", err, rec.Body.String())
	}
	if idle["active"] != false {
		t.Errorf("idle push/status active=%v, want false", idle["active"])
	}

	// Detailed record with real bytes and full metadata.
	const rpID = 910201
	ReportTransferDetailed(
		rpID, "push", "http", 1234, 5678,
		"remote_projects", "push", "Proyecto A", "192.168.1.10", "192.168.1.20",
		"", "910201", "transfer", "sess-249-03", false, false, true,
	)
	defer ClearTransfer(rpID)

	type status struct {
		Active       bool   `json:"active"`
		Phase        string `json:"phase"`
		Transport    string `json:"transport"`
		Bytes        int64  `json:"bytes"`
		Total        int64  `json:"total"`
		Source       string `json:"source"`
		Direction    string `json:"direction"`
		ProjectName  string `json:"project_name"`
		Origin       string `json:"origin"`
		Destination  string `json:"destination"`
		Server       string `json:"server"`
		ID           string `json:"id"`
		Kind         string `json:"kind"`
		SessionID    string `json:"session_id"`
		Staged       bool   `json:"staged"`
		Parked       bool   `json:"parked"`
		RealAck      bool   `json:"real_ack"`
	}
	var live status
	rec = get(strconv.FormatInt(rpID, 10), cookieVal)
	if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil {
		t.Fatalf("live push/status JSON: %v (%s)", err, rec.Body.String())
	}
	if !live.Active {
		t.Errorf("live push/status active=%v, want true", live.Active)
	}
	if live.Phase != "push" {
		t.Errorf("phase=%q, want push", live.Phase)
	}
	if live.Transport != "http" {
		t.Errorf("transport=%q, want http", live.Transport)
	}
	if live.Bytes != 1234 {
		t.Errorf("bytes=%d, want 1234", live.Bytes)
	}
	if live.Total != 5678 {
		t.Errorf("total=%d, want 5678", live.Total)
	}
	if live.Source != "remote_projects" {
		t.Errorf("source=%q, want remote_projects", live.Source)
	}
	if live.Direction != "push" {
		t.Errorf("direction=%q, want push", live.Direction)
	}
	if live.ProjectName != "Proyecto A" {
		t.Errorf("project_name=%q, want Proyecto A", live.ProjectName)
	}
	if live.Origin != "192.168.1.10" {
		t.Errorf("origin=%q, want 192.168.1.10", live.Origin)
	}
	if live.Destination != "192.168.1.20" {
		t.Errorf("destination=%q, want 192.168.1.20", live.Destination)
	}
	if live.ID != "910201" {
		t.Errorf("id=%q, want 910201", live.ID)
	}
	if live.Kind != "transfer" {
		t.Errorf("kind=%q, want transfer", live.Kind)
	}
	if live.SessionID != "sess-249-03" {
		t.Errorf("session_id=%q, want sess-249-03", live.SessionID)
	}
	if live.Staged != false {
		t.Errorf("staged=%v, want false", live.Staged)
	}
	if live.Parked != false {
		t.Errorf("parked=%v, want false", live.Parked)
	}
	if live.RealAck != true {
		t.Errorf("real_ack=%v, want true", live.RealAck)
	}
}
