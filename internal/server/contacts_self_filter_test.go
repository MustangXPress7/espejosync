package server

// Bug 3 (UAT 2026-12-13): on a collaborator instance the connections column
// showed a nameless "Contacto sin nombre" card pointing at the node's OWN DID
// (the self-contact materialised when registering as member). The contacts
// list must never include the row whose DID is this node's identity: a node
// is not its own contact. The filter lives in the list handler so every
// consumer of GET /api/contacts (connections column, contacts page, share
// matching) stops seeing it; the stored row is untouched.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const selfContactOwnDID = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
const selfContactOtherDID = "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"

func TestContactsListExcludesSelfContact(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("identity_user_id", selfContactOwnDID); err != nil {
		t.Fatal(err)
	}
	// Self row stored under the underscore spelling (the sync-principal form):
	// the exclusion must compare canonical forms, not raw strings.
	selfUnderscore := "did_ed25519_" + strings.TrimPrefix(selfContactOwnDID, "did:ed25519:")
	if _, err := d.UpsertContactByDID(owner.ID, selfUnderscore, "", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := d.UpsertContactByDID(owner.ID, selfContactOtherDID, "Vecina", "", ""); err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)
	req := httptest.NewRequest(http.MethodGet, "/api/contacts/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/contacts/ = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var contacts []struct {
		DID         string `json:"did"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&contacts); err != nil {
		t.Fatalf("decode contacts: %v", err)
	}
	for _, c := range contacts {
		if strings.EqualFold(normalizeInviteDID(c.DID), normalizeInviteDID(selfContactOwnDID)) {
			t.Fatalf("contacts list includes the self-contact %q; want it excluded: %+v", c.DID, contacts)
		}
	}
	foundOther := false
	for _, c := range contacts {
		if c.DisplayName == "Vecina" {
			foundOther = true
		}
	}
	if !foundOther {
		t.Fatalf("contacts list lost the regular contact: %+v", contacts)
	}
}
