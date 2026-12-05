package server

// Phase 23.17.1 plan 03 — server admission guard (D-27/D-29) and removal of
// the second project invitation (D-30/B2).
//
// Every HTTP assertion goes through a real mux and the real gate cookie
// (registerRoutes + gateSessionCookie + gateCookieName), because a handler
// called directly can hide a 404/401 (CLAUDE.md invariant).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// admissionTestDID mints a syntactically valid DID from a fixed public key so
// crypto.VerifyUserID accepts it on the real handleCreateByDID path.
func admissionTestDID(seed byte) string {
	return crypto.UserIDFromPublicKey(bytes.Repeat([]byte{seed}, 32))
}

func admissionTestServer(t *testing.T) (*Server, http.Handler, string, int64) {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("admission_operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return srv, mux, cookie, op.ID
}

func postAdmissionContact(t *testing.T, mux http.Handler, cookie, did, kind string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"did":          did,
		"display_name": "",
		"server_url":   "http://127.0.0.1:9099",
		"kind":         kind,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/contacts/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestAdmissionGuard is the mux+auth contract for D-27/D-29 after the gap
// closure: 401 without a gate cookie; the first POST /api/contacts with
// kind=server opens the DID handshake on a clean node (no dead button); a
// direct share on that pending contact is a Spanish 403 with no side effects;
// and the 200/hosting path is reached only after the peer's real answer.
func TestAdmissionGuard(t *testing.T) {
	srv, mux, cookie, opID := admissionTestServer(t)
	did := admissionTestDID(2)

	// 1. No cookie -> 401 through the real gateMW.
	rec := postAdmissionContact(t, mux, "", did, db.ContactKindServer)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("contact without cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. First connection through POST /api/contacts on a clean node: the
	// add-server button must not be dead (INV-13). The 403 now lives in the
	// hosting endpoint, not here.
	rec = postAdmissionContact(t, mux, cookie, did, db.ContactKindServer)
	if rec.Code != http.StatusCreated {
		t.Fatalf("first server connection: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var created map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("invalid registration JSON: %v (%s)", err, rec.Body.String())
	}
	if _, ok := created["delivery"]; !ok {
		t.Fatalf("registration must report delivery: %s", rec.Body.String())
	}
	token, _ := created["share_token"].(string)
	if token == "" {
		t.Fatalf("registration must return a handshake token: %s", rec.Body.String())
	}

	// 3. The contact is still pending: hosting is refused by the real share
	// endpoint, with no share_invites row and no legacy share for the DID.
	contact, err := srv.database.GetContactByDID(opID, did)
	if err != nil || contact == nil {
		t.Fatalf("DID request must create the pending contact: %v", err)
	}
	if contact.VerifiedAt != "" {
		t.Fatalf("contact must stay unverified until the peer answers: %+v", contact)
	}
	project, err := srv.database.CreateProject("Proyecto en parking", "", t.TempDir(), opID)
	if err != nil {
		t.Fatal(err)
	}
	rec = postAdmissionShare(t, mux, cookie, project.ID, contact.ServerURL)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("hosting on a pending contact: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Solo se puede alojar en una conexión de custodio aceptada mutuamente.") {
		t.Fatalf("403 must use the Spanish admission message: %s", rec.Body.String())
	}
	if n := admissionInviteCount(t, srv, project.ID); n != 0 {
		t.Fatalf("403 must not persist a share_invite: got %d rows", n)
	}
	shares, err := srv.database.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range shares {
		// The DID handshake row (project_id=0, direction=out) is expected;
		// only a project/legacy share would be an unauthorized side effect.
		if s.ToDID == did && s.ProjectID != 0 {
			t.Fatalf("403 must not create a project share for %s: %+v", did, s)
		}
	}

	// 4. The peer answers the DID request on the real public answer route.
	// handleContactRequestAnswer is the only place that types the contact as
	// a custodian and stamps verified_at (INV-09); no DB seeding here.
	answer, _ := json.Marshal(map[string]interface{}{
		"token":        token,
		"did":          did,
		"accepted":     true,
		"is_server":    true,
		"display_name": "Servidor de prueba",
		"server_url":   contact.ServerURL,
	})
	req := httptest.NewRequest(http.MethodPost, contactRequestAnswerPath, bytes.NewReader(answer))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DID answer: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	contact, err = srv.database.GetContactByDID(opID, did)
	if err != nil || contact == nil {
		t.Fatalf("accepted contact missing: %v", err)
	}
	if contact.VerifiedAt == "" || contact.Kind != db.ContactKindServer {
		t.Fatalf("acceptance must set verified_at and custodian kind: %+v", contact)
	}

	// 5. Hosting is no longer refused for lack of an accepted custodian. A
	// 502 for an unreachable test peer is fine; a 403 is not.
	rec = postAdmissionShare(t, mux, cookie, project.ID, contact.ServerURL)
	if rec.Code == http.StatusForbidden {
		t.Fatalf("accepted custodian must not get an admission 403: %s", rec.Body.String())
	}
}

// requestAdmissionRoute issues a single request through the real mux with a
// valid gate cookie so a removed route surfaces as 404 rather than a 401.
func requestAdmissionRoute(t *testing.T, mux http.Handler, cookie, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestLegacyInviteRoutesGone is the D-30/B2 removal contract: the three
// second-invitation routes are gone from the live mux (404 with a real gate
// cookie), while the join proxy stays registered.
func TestLegacyInviteRoutesGone(t *testing.T) {
	_, mux, cookie, _ := admissionTestServer(t)

	for _, route := range []string{
		"/api/invites/pending",
		"/api/invites/accept",
		"/api/invites/reject",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := requestAdmissionRoute(t, mux, cookie, method, route)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s must be gone: want 404, got %d (%s)", method, route, rec.Code, rec.Body.String())
			}
		}
	}

	// The join proxy is still live: a wrong method is 405/400, never a 404
	// caused by the selective prune.
	rec := requestAdmissionRoute(t, mux, cookie, http.MethodGet, "/api/remote-projects/preview-join")
	if rec.Code == http.StatusNotFound {
		t.Fatalf("live join proxy must stay registered: got 404 (%s)", rec.Body.String())
	}
}

// postAdmissionShare posts a hosting request through the real mux with a real
// gate cookie. Handlers are never called directly (CLAUDE.md invariant).
func postAdmissionShare(t *testing.T, mux http.Handler, cookie string, projectID int64, peerURL string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"project_id":      projectID,
		"peer_server_url": peerURL,
		"folder_path":     "/",
		"access":          "rw",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/network/share", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// postAdmissionBody posts an arbitrary /api/network/share body through the real
// mux with a real gate cookie. Handlers are never called directly (CLAUDE.md
// invariant), so a removed route or a 401 cannot hide behind a direct call.
func postAdmissionBody(t *testing.T, mux http.Handler, cookie string, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/network/share", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestCardInviteShareToCollaborator is the CR-01 regression contract: a
// collaborator invitation (card_invite=true) to a verified ContactKindUser
// must not be refused by the custodian admission guard. The "Invitar" button
// is a grant to a person, not hosting on a custodio (INV-13).
func TestCardInviteShareToCollaborator(t *testing.T) {
	srv, mux, cookie, opID := admissionTestServer(t)
	did := admissionTestDID(25)

	// Deliberately ContactKindUser: the very destination the old guard always
	// rejected, even though inviting an ordinary collaborator is legitimate.
	seedAdmissionContact(t, srv, opID, did, "http://127.0.0.1:9299", db.ContactKindUser, true)

	project, err := srv.database.CreateProject("Invitación a colaborador", "", t.TempDir(), opID)
	if err != nil {
		t.Fatal(err)
	}

	// A peer that accepts the push so a transport 502 cannot mask a 403.
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer peer.Close()

	rec := postAdmissionBody(t, mux, cookie, map[string]interface{}{
		"project_id":      project.ID,
		"peer_server_url": peer.URL,
		"card_invite":     true,
		"folder_path":     "/",
		"access":          "rw",
	})
	if rec.Code == http.StatusForbidden {
		t.Fatalf("card invite to an ordinary collaborator must not be refused: %s", rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("card invite: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// admissionInviteCount counts the persisted share_invites (the
// project_invites table) for a project. A 403 must leave this at zero.
func admissionInviteCount(t *testing.T, srv *Server, projectID int64) int {
	t.Helper()
	rows, err := srv.database.Query(`SELECT COUNT(*) FROM project_invites WHERE project_id = ?`, projectID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// seedAdmissionContact creates a contact row with the given kind and
// verification state. The upserts deliberately do not touch kind, so this
// helper is the only writer besides the real accept path.
func seedAdmissionContact(t *testing.T, srv *Server, opID int64, did, serverURL, kind string, verified bool) {
	t.Helper()
	if _, err := srv.database.UpsertContactByDID(opID, did, "Destino", "", serverURL); err != nil {
		t.Fatal(err)
	}
	if kind != "" {
		if err := srv.database.MarkContactKind(opID, did, kind); err != nil {
			t.Fatal(err)
		}
	}
	if verified {
		if err := srv.database.MarkContactVerified(opID, did); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCleanNodeServerRegistration is the CR-01 contract: the add-server
// button's first connection (kind=server on a clean node) opens the DID
// request/accept handshake with 201 + delivery, while hosting on that still
// pending contact is a 403 at the real /api/network/share entry point.
func TestCleanNodeServerRegistration(t *testing.T) {
	srv, mux, cookie, opID := admissionTestServer(t)
	did := admissionTestDID(11)

	// 1. First connection: no accepted custodian exists yet. The registration
	// must succeed (INV-13) and report the handshake as pending.
	rec := postAdmissionContact(t, mux, cookie, did, db.ContactKindServer)
	if rec.Code != http.StatusCreated {
		t.Fatalf("clean-node server registration: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var created map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("invalid registration JSON: %v (%s)", err, rec.Body.String())
	}
	if _, ok := created["delivery"]; !ok {
		t.Fatalf("registration must report delivery: %s", rec.Body.String())
	}
	if created["pending_first_encounter"] != true {
		t.Fatalf("registration must report a pending first encounter: %s", rec.Body.String())
	}
	contact, err := srv.database.GetContactByDID(opID, did)
	if err != nil || contact == nil {
		t.Fatalf("DID request must create a pending contact: %v", err)
	}
	if contact.VerifiedAt != "" {
		t.Fatalf("contact must stay pending until acceptance: %+v", contact)
	}

	// 2. Hosting on the pending contact: the backend guard must stop the
	// direct POST with a Spanish 403 and zero share_invites rows.
	project, err := srv.database.CreateProject("Proyecto pendiente", "", t.TempDir(), opID)
	if err != nil {
		t.Fatal(err)
	}
	rec = postAdmissionShare(t, mux, cookie, project.ID, contact.ServerURL)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("hosting on pending contact: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Solo se puede alojar en una conexión de custodio aceptada mutuamente.") {
		t.Fatalf("403 must use the Spanish admission message: %s", rec.Body.String())
	}
	if n := admissionInviteCount(t, srv, project.ID); n != 0 {
		t.Fatalf("403 must not persist a share_invite: got %d rows", n)
	}
}

// TestShareRequiresAcceptedCustodian locks WR-01: /api/network/share is the
// real hosting entry point and must refuse every destination that is not a
// mutually accepted custodian, with zero share_invites rows and no kind stamp.
// The fourth case proves the guard does not block legitimate admission.
func TestShareRequiresAcceptedCustodian(t *testing.T) {
	const forbiddenMsg = "Solo se puede alojar en una conexión de custodio aceptada mutuamente."

	type seedFn func(*testing.T, *Server, http.Handler, string, int64, string)
	cases := []struct {
		name          string
		peerURL       string
		seed          seedFn
		wantForbidden bool
	}{
		{
			name:          "destino desconocido",
			peerURL:       "http://127.0.0.1:9199",
			seed:          func(*testing.T, *Server, http.Handler, string, int64, string) {},
			wantForbidden: true,
		},
		{
			name:          "contacto pendiente del DID request",
			peerURL:       "http://127.0.0.1:9099",
			wantForbidden: true,
			seed: func(t *testing.T, _ *Server, mux http.Handler, cookie string, _ int64, did string) {
				rec := postAdmissionContact(t, mux, cookie, did, db.ContactKindUser)
				if rec.Code != http.StatusCreated {
					t.Fatalf("pending DID contact: want 201, got %d (%s)", rec.Code, rec.Body.String())
				}
			},
		},
		{
			name:          "contacto verificado pero colaborador",
			peerURL:       "http://127.0.0.1:9299",
			wantForbidden: true,
			seed: func(t *testing.T, srv *Server, _ http.Handler, _ string, opID int64, did string) {
				seedAdmissionContact(t, srv, opID, did, "http://127.0.0.1:9299", db.ContactKindUser, true)
			},
		},
		{
			name:    "custodio aceptado (control)",
			peerURL: "http://127.0.0.1:1",
			seed: func(t *testing.T, srv *Server, _ http.Handler, _ string, opID int64, did string) {
				seedAdmissionContact(t, srv, opID, did, "http://127.0.0.1:1", db.ContactKindServer, true)
			},
			wantForbidden: false,
		},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, mux, cookie, opID := admissionTestServer(t)
			did := admissionTestDID(byte(30 + i))
			tc.seed(t, srv, mux, cookie, opID, did)

			project, err := srv.database.CreateProject(tc.name, "", t.TempDir(), opID)
			if err != nil {
				t.Fatal(err)
			}
			before := admissionInviteCount(t, srv, project.ID)
			rec := postAdmissionShare(t, mux, cookie, project.ID, tc.peerURL)

			if !tc.wantForbidden {
				if rec.Code == http.StatusForbidden {
					t.Fatalf("accepted custodian must not be refused: %s", rec.Body.String())
				}
				return
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("destino %q: want 403, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), forbiddenMsg) {
				t.Fatalf("403 must use the Spanish admission message: %s", rec.Body.String())
			}
			if got := admissionInviteCount(t, srv, project.ID); got != before {
				t.Fatalf("403 must not persist a share_invite: before=%d after=%d", before, got)
			}
			if contact, cerr := srv.database.GetContactByDID(opID, did); cerr == nil && contact != nil {
				if contact.Kind == db.ContactKindServer {
					t.Fatalf("403 must not stamp kind=server on the contact: %+v", contact)
				}
			}
		})
	}
}

// TestHostingRejectsClientPeerAddress is the CR-02 contract: on the hosting
// path the client cannot supply peer_ip/peer_port. Those targets are tried
// first by peerPostTargets, so accepting them alongside a validated server URL
// would let a crafted POST pass the custodian guard and still hand the signed
// token to an arbitrary host. The verified-contact check itself is unchanged.
func TestHostingRejectsClientPeerAddress(t *testing.T) {
	srv, mux, cookie, opID := admissionTestServer(t)
	did := admissionTestDID(26)

	// A genuine verified custodian whose URL satisfies the admission guard.
	custodian := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer custodian.Close()
	seedAdmissionContact(t, srv, opID, did, custodian.URL, db.ContactKindServer, true)

	// A decoy reachable only through the crafted peer_ip/peer_port pair.
	var decoyHits atomic.Int32
	decoy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decoyHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer decoy.Close()
	decoyURL, err := url.Parse(decoy.URL)
	if err != nil {
		t.Fatal(err)
	}
	decoyPort, err := strconv.Atoi(decoyURL.Port())
	if err != nil {
		t.Fatal(err)
	}

	project, err := srv.database.CreateProject("Alojamiento con senuelo", "", t.TempDir(), opID)
	if err != nil {
		t.Fatal(err)
	}
	before := admissionInviteCount(t, srv, project.ID)
	rec := postAdmissionBody(t, mux, cookie, map[string]interface{}{
		"project_id":      project.ID,
		"peer_server_url": custodian.URL,
		"peer_ip":         decoyURL.Hostname(),
		"peer_port":       decoyPort,
		"folder_path":     "/",
		"access":          "rw",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("hosting with a client-supplied peer_ip: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "no se admiten direcciones IP/puerto del cliente") {
		t.Fatalf("400 must use the Spanish error message: %s", rec.Body.String())
	}
	if got := decoyHits.Load(); got != 0 {
		t.Fatalf("crafted peer_ip received the share token: %d hits", got)
	}
	if got := admissionInviteCount(t, srv, project.ID); got != before {
		t.Fatalf("rejected hosting must not persist a share_invite: before=%d after=%d", before, got)
	}
}
