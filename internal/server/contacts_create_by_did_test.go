package server

// 22.12-14 (G-22.12-2-2) handler regression tests for the manual DID add:
//
//   - TestCreateByDID_AdoptsLiveMemberTriple pins the fix: a DID that
//     correlates to a live member this instance already holds (a DID-bearing
//     contact row with a positive remote_user_id plus a project_members row
//     under one of the caller's projects) resolves the created/merged row to
//     that real identity, fills/keeps the transport, stamps verified, and
//     makes GetContactSharedProjects resolve the shared project — the
//     dead-card shape is gone.
//   - TestCreateByDID_UnknownDIDKeepsPlaceholder pins the fallback: a valid
//     but truly-unknown DID still lands as a pending-first-encounter row
//     (negative placeholder, empty transport, unverified) — no id invented.
//   - TestCreateByDID_NeverRepointsBoundPositiveID pins the locked
//     placeholder-only adoption rule (T-22.12-14-02): an already-bound
//     positive id stands and no duplicate row is minted.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// validTestDID builds a genuinely well-formed did:ed25519 identifier (a
// crypto.VerifyUserID-valid public key) distinct per seed byte so tests can
// hold several independent identities.
func validTestDID(seedByte byte) string {
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = seedByte
	priv := ed25519.NewKeyFromSeed(seed)
	return crypto.UserIDFromPublicKey(priv.Public().(ed25519.PublicKey))
}

func postCreateByDID(t *testing.T, mux *http.ServeMux, userID int64, did string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"did": did})
	req := httptest.NewRequest("POST", "/api/contacts/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, userID))
	return rec
}

func contactRowForDID(t *testing.T, d *db.Database, localUserID int64, did string) *db.Contact {
	t.Helper()
	contacts, err := d.GetContacts(localUserID)
	if err != nil {
		t.Fatal(err)
	}
	var found *db.Contact
	count := 0
	for i := range contacts {
		if contacts[i].DID != did {
			continue
		}
		count++
		found = &contacts[i]
	}
	if count != 1 {
		t.Fatalf("contact rows for DID = %d, want exactly 1 (single-row invariant)", count)
	}
	return found
}

func TestCreateByDID_AdoptsLiveMemberTriple(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("compartido", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("collab_9_1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// A real member row under a project the caller owns (the "live member"
	// half of the triple).
	if err := d.AddProjectMember(proj.ID, member.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	did := validTestDID(1)
	const tailcat = "100.64.0.9:41641"
	const serverURL = "https://peer.tailcat"
	// The DID-binding half: a contact row carrying the DID plus the real
	// positive member id and the reachable transport learned from an earlier
	// accept, still unverified.
	if _, err := d.UpsertContactDIDFirst(owner.ID, member.ID, did, "Colaborador", tailcat, serverURL); err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)
	rec := postCreateByDID(t, mux, owner.ID, did)
	if rec.Code != http.StatusOK {
		t.Fatalf("create-by-DID: status = %d, want 200 merged (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"merged":true`) {
		t.Errorf("duplicate answer must stay a 200 merge, got: %s", rec.Body.String())
	}

	row := contactRowForDID(t, d, owner.ID, did)
	if row.RemoteUserID != member.ID || row.RemoteUserID <= 0 {
		t.Errorf("contact remote_user_id = %d, want the real member id %d (positive)", row.RemoteUserID, member.ID)
	}
	if row.TailcatAddr == "" || row.ServerURL == "" {
		t.Errorf("transport dropped: tailcat=%q server_url=%q, want the stored triple", row.TailcatAddr, row.ServerURL)
	}
	if row.VerifiedAt == "" {
		t.Error("live-member DID add must stamp verified_at (the membership already exists on this instance)")
	}

	shared, err := d.GetContactSharedProjects(owner.ID, row.ID)
	if err != nil {
		t.Fatalf("GetContactSharedProjects: %v", err)
	}
	resolved := false
	for _, p := range shared.MyProjectsWhereTheyCollaborate {
		if p.ID == proj.ID {
			resolved = true
		}
	}
	if !resolved {
		t.Errorf("shared project %d not resolved for the adopted contact — dead-card shape persists", proj.ID)
	}
}

func TestCreateByDID_UnknownDIDKeepsPlaceholder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	did := validTestDID(2)
	mux := newContactsRenameMux(d)
	rec := postCreateByDID(t, mux, owner.ID, did)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create-by-DID unknown: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"pending_first_encounter":true`) {
		t.Errorf("unknown DID must keep the pending-first-encounter shape, got: %s", rec.Body.String())
	}

	row := contactRowForDID(t, d, owner.ID, did)
	if row.RemoteUserID >= 0 {
		t.Errorf("unknown DID remote_user_id = %d, want a negative placeholder", row.RemoteUserID)
	}
	if row.TailcatAddr != "" || row.ServerURL != "" {
		t.Errorf("unknown DID must not invent transport: tailcat=%q server_url=%q", row.TailcatAddr, row.ServerURL)
	}
	if row.VerifiedAt != "" {
		t.Errorf("unknown DID must stay unverified, got verified_at=%q", row.VerifiedAt)
	}
}

func TestCreateByDID_NeverRepointsBoundPositiveID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("compartido", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := d.CreateUser("collab_9_2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// A second live member the handler must never adopt onto the bound row.
	other, err := d.CreateUser("collab_9_3", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, bound.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, other.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	did := validTestDID(3)
	if _, err := d.UpsertContactDIDFirst(owner.ID, bound.ID, did, "Ya vinculado", "", ""); err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)
	rec := postCreateByDID(t, mux, owner.ID, did)
	if rec.Code != http.StatusOK {
		t.Fatalf("create-by-DID bound: status = %d, want 200 merged (body: %s)", rec.Code, rec.Body.String())
	}

	row := contactRowForDID(t, d, owner.ID, did)
	if row.RemoteUserID != bound.ID {
		t.Errorf("bound positive id re-pointed: got %d, want %d (placeholder-only adoption)", row.RemoteUserID, bound.ID)
	}
}
