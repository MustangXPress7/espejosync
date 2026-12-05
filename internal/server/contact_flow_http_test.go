package server

// 23.9: end-to-end contact handshake over real HTTP.
//
// Two independent instances are started on real listeners (A = user adding a
// DID, B = server accepting it). The request travels A -> B through
// /api/network/share-incoming, B accepts through its own mux, and B answers on
// A's public /api/contacts/requests/answer. Nothing is called handler-to-
// handler: the wire shape, the token, the DID binding and the HTTP statuses are
// the same ones production uses.
//
// Pinned properties:
//  1. A's request reaches B with A's DID and direction="in".
//  2. Accepting on B creates B's contact and answers A.
//  3. A's contact ends verified and complete (DID + server URL + name).
//  4. Both contacts exist by DID, exactly once.
//  5. Re-accepting and re-adding are idempotent (no duplicate rows).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestContactRequestHTTPFlow(t *testing.T) {
	// The accept path runs the real outbound answer hop; other tests stub it.
	originalNotify := contactRequestAnswerNotify
	contactRequestAnswerNotify = notifyContactRequestAnswer
	t.Cleanup(func() { contactRequestAnswerNotify = originalNotify })

	// --- Instance A: the user adding the DID ------------------------------
	aDB, err := db.New(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer aDB.Close()
	aUser, err := aDB.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := aDB.UpdateDisplayName(aUser.ID, "Alicia"); err != nil {
		t.Fatal(err)
	}
	if err := aDB.SetSetting("operator_user_id", strconv.FormatInt(aUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := aDB.SetSetting("lan_invite_host", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	aIdent, err := NewIdentityHandler(aDB).GetOrCreateIdentity()
	if err != nil || aIdent == nil {
		t.Fatalf("A identity: %v", err)
	}

	aHandler := &ContactsHandler{Database: aDB}
	aMux := http.NewServeMux()
	aMux.Handle("/api/contacts/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aHandler.ServeHTTP(w, withUserID(r, aUser.ID))
	}))
	aMux.Handle(contactRequestAnswerPath, http.HandlerFunc(aHandler.handleContactRequestAnswer))
	aSrv := httptest.NewServer(aMux)
	defer aSrv.Close()
	aURL, err := url.Parse(aSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	aPort, _ := strconv.Atoi(aURL.Port())
	aHandler.Port = aPort

	// --- Instance B: the server that accepts ------------------------------
	bDB, err := db.New(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer bDB.Close()
	bUser, err := bDB.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := bDB.UpdateDisplayName(bUser.ID, "Servidor B"); err != nil {
		t.Fatal(err)
	}
	if err := bDB.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := bDB.SetSetting("operator_user_id", strconv.FormatInt(bUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := bDB.SetSetting("server_data_dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := bDB.SetSetting("lan_invite_host", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	bIdent, err := NewIdentityHandler(bDB).GetOrCreateIdentity()
	if err != nil || bIdent == nil {
		t.Fatalf("B identity: %v", err)
	}

	bHandler := newTestNetworkHandler(t, bDB)
	bMux := http.NewServeMux()
	bMux.Handle("/api/network/share-incoming", http.HandlerFunc(bHandler.handleShareIncoming))
	bMux.Handle("/api/network/shares/accept", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHandler.handleAcceptShare(w, withUserID(r, bUser.ID))
	}))
	bMux.Handle("/api/network/shares", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHandler.handleListShares(w, withUserID(r, bUser.ID))
	}))
	bSrv := httptest.NewServer(bMux)
	defer bSrv.Close()
	bURL, err := url.Parse(bSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	bPort, _ := strconv.Atoi(bURL.Port())
	bHandler.port = bPort

	// --- 1. A adds B's DID, with B's reachable URL -----------------------
	body := fmt.Sprintf(`{"did":%q,"server_url":%q}`, bIdent.UserID, bSrv.URL)
	rec := httptest.NewRecorder()
	aMux.ServeHTTP(rec, reqWithUser("POST", "/api/contacts/", body, aUser.ID, "application/json"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("add contact: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var created struct {
		ShareID int64  `json:"share_id"`
		Token   string `json:"share_token"`
		Pending bool   `json:"pending"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("add contact: invalid JSON: %v", err)
	}
	if created.ShareID == 0 || created.Token == "" || !created.Pending {
		t.Fatalf("add contact: expected a pending handshake (share_id/token/pending), got %+v", created)
	}

	// --- 2. B receives the request with A's DID --------------------------
	var incoming *db.IncomingShare
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		shares, lerr := bDB.ListIncomingShares()
		if lerr != nil {
			t.Fatal(lerr)
		}
		for i := range shares {
			if shares[i].ProjectID == 0 && shares[i].ProjectName == "Contacto" && shares[i].Status == "pending" {
				incoming = &shares[i]
				break
			}
		}
		if incoming != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if incoming == nil {
		t.Fatal("B never received the contact request (delivery hop failed)")
	}
	if incoming.Direction != db.ShareDirectionIn {
		t.Errorf("incoming share direction = %q, want %q", incoming.Direction, db.ShareDirectionIn)
	}
	if incoming.FromDID != aIdent.UserID {
		t.Errorf("incoming share from_did = %q, want A's DID %q", incoming.FromDID, aIdent.UserID)
	}
	if incoming.FromName != "Alicia" {
		t.Errorf("incoming share from_name = %q, want %q", incoming.FromName, "Alicia")
	}

	// --- 3. B accepts through its own mux --------------------------------
	acceptBody := fmt.Sprintf(`{"share_id":%d}`, incoming.ID)
	rec = httptest.NewRecorder()
	acceptReq := reqWithUser("POST", "/api/network/shares/accept", acceptBody, bUser.ID, "application/json")
	bMux.ServeHTTP(rec, acceptReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// --- 4. A receives the answer and ends verified ----------------------
	var aContact *db.Contact
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		contacts, lerr := aDB.GetContacts(aUser.ID)
		if lerr != nil {
			t.Fatal(lerr)
		}
		for i := range contacts {
			if contacts[i].DID == bIdent.UserID {
				aContact = &contacts[i]
				break
			}
		}
		if aContact != nil && aContact.VerifiedAt != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if aContact == nil {
		t.Fatal("A never received B's contact in the answer")
	}
	if aContact.VerifiedAt == "" {
		t.Errorf("A's contact for B is still sin verificar; the answer did not land")
	}
	if aContact.ServerURL != bSrv.URL {
		t.Errorf("A's contact server_url = %q, want B's URL %q", aContact.ServerURL, bSrv.URL)
	}
	if aContact.DisplayName != "Servidor B" {
		t.Errorf("A's contact display_name = %q, want %q", aContact.DisplayName, "Servidor B")
	}
	// The answer says the peer is a server: the contact is typed as one and the
	// UI stops offering "Invitar" for it.
	if aContact.Kind != db.ContactKindServer {
		t.Errorf("A's contact kind = %q, want %q", aContact.Kind, db.ContactKindServer)
	}

	// B's side of the same handshake.
	bContact := contactRowForDID(t, bDB, bUser.ID, aIdent.UserID)
	if bContact.VerifiedAt == "" {
		t.Errorf("B's contact for A is not verified")
	}
	if bContact.DisplayName != "Alicia" {
		t.Errorf("B's contact display_name = %q, want %q", bContact.DisplayName, "Alicia")
	}

	// The outgoing row on A resolved to accepted.
	outgoing, err := aDB.GetPendingOutgoingContactRequest(aUser.ID, bIdent.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if outgoing != nil {
		t.Errorf("A still has a pending outgoing request after B accepted: %+v", outgoing)
	}
	aShares, err := aDB.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	acceptedOut := 0
	for _, s := range aShares {
		if s.Direction == db.ShareDirectionOut && s.ToDID == bIdent.UserID && s.Status == "accepted" {
			acceptedOut++
		}
	}
	if acceptedOut != 1 {
		t.Errorf("A's accepted outgoing rows = %d, want exactly 1", acceptedOut)
	}

	// --- 5. Idempotency: re-accept and re-add ----------------------------
	rec = httptest.NewRecorder()
	bMux.ServeHTTP(rec, reqWithUser("POST", "/api/network/shares/accept", acceptBody, bUser.ID, "application/json"))
	if rec.Code != http.StatusConflict {
		t.Errorf("re-accept: status = %d, want 409 (already resolved)", rec.Code)
	}

	rec = httptest.NewRecorder()
	aMux.ServeHTTP(rec, reqWithUser("POST", "/api/contacts/", body, aUser.ID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("re-add: status = %d, want 200 merged (body: %s)", rec.Code, rec.Body.String())
	}
	var merged struct {
		Merged bool `json:"merged"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &merged); err != nil || !merged.Merged {
		t.Errorf("re-add must merge, got %s", rec.Body.String())
	}
	// 5. Re-adding an already accepted contact starts a new handshake: the
	// server must be able to receive requests from users it already knows.
	var repending *db.IncomingShare
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		shares, lerr := bDB.ListIncomingShares()
		if lerr != nil {
			t.Fatal(lerr)
		}
		for i := range shares {
			if shares[i].ProjectID == 0 && shares[i].ProjectName == "Contacto" &&
				shares[i].Status == "pending" && shares[i].FromDID == aIdent.UserID {
				repending = &shares[i]
				break
			}
		}
		if repending != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if repending == nil {
		t.Error("B did not receive a new request after A re-added it")
	}
	if again, _ := aDB.GetPendingOutgoingContactRequest(aUser.ID, bIdent.UserID); again == nil {
		t.Error("A did not mint a new outgoing request on re-add")
	}
	contactRowForDID(t, aDB, aUser.ID, bIdent.UserID) // still exactly one contact row
}
