package server

// DID-first invite matching through the mux (22.12-01, D-07, owner verdict
// "merge-now (with backup)" — one-way).
//
// POST /api/projects/members + POST /api/projects/invites carry joiner_did:
// inviting the same DID twice yields exactly one contact row, malformed DIDs
// are tolerated without failing the 2xx, and the DID steps never change the
// member-creation result (warn-only). Every assertion goes through
// registerRoutes (F-UAT-14 lesson: handler-direct tests stay green while
// production 404s).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

const (
	muxTestDIDX = "did:ed25519:DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	muxTestDIDY = "did:ed25519:EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
)

func bootDIDFirstServer(t *testing.T) (*Server, *db.User, *db.Project, http.Handler, string) {
	t.Helper()
	srv := bootReadinessServer(t)

	owner, err := srv.database.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := srv.database.CreateProject("didfirst", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return srv, owner, proj, mux, cookieVal
}

func postMuxJSON(t *testing.T, mux http.Handler, path string, body map[string]interface{}, cookieVal string) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookieVal != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func contactRowsForDID(t *testing.T, d *db.Database, localUserID int64, did string) []db.Contact {
	t.Helper()
	contacts, err := d.GetContacts(localUserID)
	if err != nil {
		t.Fatal(err)
	}
	var out []db.Contact
	for _, c := range contacts {
		if c.DID == did {
			out = append(out, c)
		}
	}
	return out
}

// TestMembersInviteDIDFirst_SingleRow: two different user ids invited with the
// same joiner_did through the mux collapse into exactly one contact row, and
// inviting the known DID via the invites path adds zero new rows.
func TestMembersInviteDIDFirst_SingleRow(t *testing.T) {
	srv, owner, proj, mux, cookieVal := bootDIDFirstServer(t)

	m1, err := srv.database.CreateUser("miembro1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := srv.database.CreateUser("miembro2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	before, err := srv.database.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	rec := postMuxJSON(t, mux, "/api/projects/members", map[string]interface{}{
		"project_id": proj.ID, "user_id": m1.ID, "folder_path": "/", "access": "rw",
		"joiner_did": muxTestDIDX,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("members POST with joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = postMuxJSON(t, mux, "/api/projects/members", map[string]interface{}{
		"project_id": proj.ID, "user_id": m2.ID, "folder_path": "/", "access": "rw",
		"joiner_did": muxTestDIDX,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("second members POST with same joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	rows := contactRowsForDID(t, srv.database, owner.ID, muxTestDIDX)
	if len(rows) != 1 {
		t.Fatalf("same DID invited twice produced %d contact rows, want exactly 1", len(rows))
	}

	// The invites path with the known DID adds zero new rows.
	rec = postMuxJSON(t, mux, "/api/projects/invites", map[string]interface{}{
		"project_id": proj.ID, "folder_path": "/", "access": "rw",
		"joiner_did": muxTestDIDX,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invites POST with joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var inviteResp struct {
		Token    string   `json:"token"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &inviteResp); err != nil {
		t.Fatalf("invalid invite JSON: %v (%s)", err, rec.Body.String())
	}
	if inviteResp.Token == "" {
		t.Error("invites POST did not mint a token")
	}
	if inviteResp.Warnings == nil {
		t.Error("invites warnings must be an array, never null")
	}
	after, err := srv.database.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before)+1 {
		t.Errorf("inviting known DID added %d rows, want exactly 1 total new row (the first members invite)", len(after)-len(before))
	}
	if rows := contactRowsForDID(t, srv.database, owner.ID, muxTestDIDX); len(rows) != 1 {
		t.Errorf("known DID now has %d rows, want exactly 1", len(rows))
	}

	// An unknown DID on the invites path seeds one pending-first-encounter
	// row (D-22 precedent) — never a duplicate on repeat.
	rec = postMuxJSON(t, mux, "/api/projects/invites", map[string]interface{}{
		"project_id": proj.ID, "joiner_did": muxTestDIDY,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invites POST with unknown DID: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = postMuxJSON(t, mux, "/api/projects/invites", map[string]interface{}{
		"project_id": proj.ID, "joiner_did": muxTestDIDY,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("repeat invites POST with unknown DID: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rows := contactRowsForDID(t, srv.database, owner.ID, muxTestDIDY); len(rows) != 1 {
		t.Errorf("unknown DID invited twice has %d rows, want exactly 1", len(rows))
	}
}

// TestMembersDIDFirst_NoVerifyWithoutExchange (BL-04): a members-add
// carrying a self-asserted DID unifies the contact row (D-07 merge intact)
// but leaves it sin verificar — the verified stamp requires the
// token-authenticated join/accept exchange (F-UAT-11). Pre-fix this fails:
// the members path stamped verified from the bare DID, so anyone holding an
// invite could claim any victim's DID and earn the "verificado" badge.
func TestMembersDIDFirst_NoVerifyWithoutExchange(t *testing.T) {
	srv, owner, proj, mux, cookieVal := bootDIDFirstServer(t)

	m, err := srv.database.CreateUser("miembroverify", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	rec := postMuxJSON(t, mux, "/api/projects/members", map[string]interface{}{
		"project_id": proj.ID, "user_id": m.ID, "folder_path": "/", "access": "rw",
		"joiner_did": muxTestDIDX,
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("members POST with joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	rows := contactRowsForDID(t, srv.database, owner.ID, muxTestDIDX)
	if len(rows) != 1 {
		t.Fatalf("members DID-first merge broke: %d rows, want exactly 1 (D-07)", len(rows))
	}
	if rows[0].VerifiedAt != "" {
		t.Fatalf("bare-DID members row stamped verified_at=%q: verification needs the authenticated join/accept exchange", rows[0].VerifiedAt)
	}
}

// TestMembersInviteDIDFirst_MalformedTolerated: a malformed joiner_did never
// fails the 2xx and member creation stands; unauthenticated callers still get
// 401 on both routes.
func TestMembersInviteDIDFirst_MalformedTolerated(t *testing.T) {
	srv, _, proj, mux, cookieVal := bootDIDFirstServer(t)

	m, err := srv.database.CreateUser("miembro3", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	rec := postMuxJSON(t, mux, "/api/projects/members", map[string]interface{}{
		"project_id": proj.ID, "user_id": m.ID, "joiner_did": "not-a-did",
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("members POST with malformed joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	members, err := srv.database.GetProjectMembers(proj.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, mm := range members {
		if mm.UserID == m.ID {
			found = true
		}
	}
	if !found {
		t.Error("member creation missing after malformed joiner_did: the 201 must stand")
	}

	rec = postMuxJSON(t, mux, "/api/projects/invites", map[string]interface{}{
		"project_id": proj.ID, "joiner_did": "did:ed25519:",
	}, cookieVal)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invites POST with malformed joiner_did: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Gate still applies: no cookie → 401 on both routes.
	rec = postMuxJSON(t, mux, "/api/projects/members", map[string]interface{}{
		"project_id": proj.ID, "user_id": m.ID,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("members without cookie: expected 401, got %d", rec.Code)
	}
	rec = postMuxJSON(t, mux, "/api/projects/invites", map[string]interface{}{
		"project_id": proj.ID,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("invites without cookie: expected 401, got %d", rec.Code)
	}
}
