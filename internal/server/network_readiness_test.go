package server

// 23.5-08: handleShareIncoming accepts contact requests even in server mode.
//
//   - TestHandleShareIncomingContactRequestInServerMode: POST a contact-request
//     share (project_id=0, project_name="Contacto") to handleShareIncoming with
//     server_mode="1" -> expect HTTP 200 and an incoming_shares row stored with
//     status=pending.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"espejosync/internal/crypto"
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

	// 24.3-02: share-incoming requires a canonical payload signed with the
	// sender's Ed25519 identity; to_did must equal this node's local identity.
	local, lerr := NewIdentityHandler(d).GetOrCreateIdentity()
	if lerr != nil || local == nil {
		t.Fatalf("local identity: %v", lerr)
	}
	sender, serr := crypto.GenerateIdentity()
	if serr != nil {
		t.Fatal(serr)
	}
	signed := signedShareBody(t, sender, crypto.SignedPayload{
		ToDID:       local.UserID,
		ProjectID:   0,
		ProjectName: "Contacto",
		Token:       "contact-request-server-mode-123",
		ServerURL:   "http://10.0.0.50:9091",
		FromName:    "Owner Usuario",
		TcAddr:      "tcpOWNER.ts.net",
		TcPort:      9091,
		FolderPath:  "/",
		Access:      "rw",
	})
	req := reqWithUser("POST", "/api/network/share-incoming", string(signed), serverUser.ID, "application/json")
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
