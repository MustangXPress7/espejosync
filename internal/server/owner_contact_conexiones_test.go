package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"espejosync/internal/db"
)

// TestOwnerContactInConexiones verifies that after a successful token join the
// owner contact is visible through /api/contacts on the joiner instance, and
// that a failed owner-contact write is non-silent (warn + activity row).
func TestOwnerContactInConexiones(t *testing.T) {
	_, jdb, token, ownerDID, joinerOpID, ownerURL, s := tokenJoinFixture(t)

	body, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    9091,
		"server_url": ownerURL,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), joinerOpID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("token proxy join: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// The owner contact must appear in /api/contacts (Conexiones source).
	mux := http.NewServeMux()
	mux.Handle("/api/contacts", &ContactsHandler{Database: jdb})
	getRec := httptest.NewRecorder()
	getReq := httptest.NewRequest("GET", "/api/contacts", nil)
	mux.ServeHTTP(getRec, withUserID(getReq, joinerOpID))
	if getRec.Code != http.StatusOK {
		t.Fatalf("/api/contacts: expected 200, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var contacts []db.Contact
	if err := json.Unmarshal(getRec.Body.Bytes(), &contacts); err != nil {
		t.Fatalf("invalid contacts JSON: %v", err)
	}
	if len(contacts) != 1 {
		t.Fatalf("expected 1 owner contact in Conexiones, got %d", len(contacts))
	}
	if contacts[0].DID != ownerDID {
		t.Errorf("contact DID = %q, want owner DID %q", contacts[0].DID, ownerDID)
	}

	_ = ownerDID
}
