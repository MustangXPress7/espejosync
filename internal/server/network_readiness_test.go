package server

// 23.5-08: handleShareIncoming accepts contact requests even in server mode.
//
//   - TestHandleShareIncomingContactRequestInServerMode: POST a contact-request
//     share (project_id=0, project_name="Contacto") to handleShareIncoming with
//     server_mode="1" -> expect HTTP 200 and an incoming_shares row stored with
//     status=pending.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHandleShareIncomingContactRequestInServerMode verifies that a
// contact-request share is accepted and stored by handleShareIncoming even
// when the receiving instance is in server mode (server_mode="1"). This is the
// gap closed by plan 23.5-08: Plan 07's IsServerMode gate (symptom 7) used to
// reject all contact-request shares with HTTP 403 before storage, causing the
// client to surface "el peer rechazó la invitación".
func TestHandleShareIncomingContactRequestInServerMode(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Put the receiving instance in server mode.
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	serverUser, err := d.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	handler := newTestNetworkHandler(t, d)
	handler.port = 9091

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":   0,
		"project_name": "Contacto",
		"token":        "contact-request-server-mode-123",
		"server_url":   "http://10.0.0.50:9091",
		"from_name":    "Owner Usuario",
		"tc_addr":      "tcpOWNER.ts.net",
		"tc_port":      9091,
	})
	req := reqWithUser("POST", "/api/network/share-incoming", string(body), serverUser.ID, "application/json")
	rec := httptest.NewRecorder()
	handler.handleShareIncoming(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleShareIncoming: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// Verify the incoming_shares row was stored with status=pending.
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range shares {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" && s.FromName == "Owner Usuario" {
			found = true
			if s.Status != "pending" {
				t.Errorf("share status = %q, want pending", s.Status)
			}
			if s.FromURL != "http://10.0.0.50:9091" {
				t.Errorf("share from_url = %q, want http://10.0.0.50:9091", s.FromURL)
			}
			if s.TcAddr != "tcpOWNER.ts.net" {
				t.Errorf("share tc_addr = %q, want tcpOWNER.ts.net", s.TcAddr)
			}
		}
	}
	if !found {
		t.Error("contact request incoming_share row not found (project_id=0, project_name=Contacto)")
	}
}
