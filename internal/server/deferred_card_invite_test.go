package server

// REGRESIÓN UAT-01 / ORIGIN-01 (23.18-09): the invitation button in Conexiones
// must reach the deferred machinery the custodian already serves. The token
// itself is the authority's grant: it carries the Ed25519 signature, the
// addressed recipient, the project and the custodian URL. Nothing else is
// parked. Everything below goes through registerRoutes and real Basic Auth /
// gate cookies — no context value injection and no direct handler call — so a
// 401/404 cannot hide.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const (
	cardInviteRecipient = "did_ed25519_cardinvite_collab"
	cardInviteSyncUser  = "cardinvite_sync"
	cardInviteSyncPass  = "syncpass"
)

type cardInviteRig struct {
	owner       *Server
	custodian   *Server
	ownerMux    http.Handler
	custMux     http.Handler
	custURL     string
	ownerCookie string
	custCookie  string
	project     *db.Project
	identity    *crypto.Identity
	peerPosts   *int32
}

// bootCardInviteRig wires an authority node and a 24/7 custodian node. The
// custodian hosts the project, so the only authority binding it needs is the
// one a real accept writes: bindHostedProjectOwner with the SAME projectID the
// invite gate reads. No member row is seeded — a first invite has no approved
// member and must be admitted by its own signed token (INV-10).
func bootCardInviteRig(t *testing.T) *cardInviteRig {
	t.Helper()
	owner := bootReadinessServer(t)
	ownerUser, err := owner.database.CreateUser("cardinvite_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"operator_user_id": strconv.FormatInt(ownerUser.ID, 10),
		"lan_invite_host":  "127.0.0.1",
	} {
		if err := owner.database.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	project, err := owner.database.CreateProject("cardinvite", "", t.TempDir(), ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := NewIdentityHandler(owner.database).GetOrCreateIdentity()
	if err != nil || identity == nil {
		t.Fatalf("owner identity: %v", err)
	}
	ownerMux := http.NewServeMux()
	if err := owner.registerRoutes(ownerMux); err != nil {
		t.Fatal(err)
	}
	ownerCookie, err := owner.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	custodian := bootReadinessServer(t)
	op, err := custodian.database.CreateUser("cardinvite_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := custodian.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(cardInviteSyncUser, cardInviteSyncPass, "user", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(cardInviteRecipient, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	// Production binds the authority DID at accept time. Use the same helper
	// and the same project id the push-to-server gate reads; a hand-seeded
	// member row or a binding keyed by a different id would mask the gate.
	bindHostedProjectOwner(custodian.database, project.ID, identity.UserID)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custCookie, err := custodian.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// Count any legacy direct delivery attempt at the custodian/peer boundary.
	var peerPosts int32
	custServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/network/share-incoming" {
			atomic.AddInt32(&peerPosts, 1)
		}
		custMux.ServeHTTP(w, r)
	}))
	t.Cleanup(custServer.Close)

	// The owner already holds the custodian's sync credentials (the
	// owner-to-custodio row), so the invitation uses real Basic Auth. The row
	// also carries the custodian Tailcat identity: a hosted invite with an
	// empty one fails closed (G-23.18-1).
	if err := owner.database.AddRemoteProject(custServer.URL, project.Name, project.ID,
		"/", "rw", cardInviteSyncUser, cardInviteSyncPass, "tcpCardInviteCustodian.example", 9595); err != nil {
		t.Fatal(err)
	}

	return &cardInviteRig{
		owner: owner, custodian: custodian, ownerMux: ownerMux, custMux: custMux,
		custURL: custServer.URL, ownerCookie: ownerCookie, custCookie: custCookie,
		project: project, identity: identity, peerPosts: &peerPosts,
	}
}

func (r *cardInviteRig) invite(t *testing.T, peerURL string) map[string]interface{} {
	t.Helper()
	body := map[string]interface{}{
		"project_id":      r.project.ID,
		"user_id":         0,
		"folder_path":     "/",
		"access":          "rw",
		"joiner_did":      cardInviteRecipient,
		"card_invite":     true,
		"peer_server_url": peerURL,
	}
	rec := postMuxJSON(t, r.ownerMux, "/api/projects/members", body, r.ownerCookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("card invite status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// assertSingleParkedGrant is the token-as-grant contract shared by every
// deferred-invite test: exactly one parked project_invite, a self-verifiable
// authority signature, the addressed DID, the right project, and NO parallel
// delegation key in either the parked payload or the envelope that carried it.
func assertSingleParkedGrant(t *testing.T, database *db.Database, projectID int64, issuer, recipient, envelope string) (string, *JoinTokenPayload) {
	t.Helper()
	var rows int
	if err := database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("parked project_invite rows = %d, want exactly 1", rows)
	}
	var payload string
	if err := database.QueryRow(`SELECT payload FROM parking WHERE kind = 'project_invite'`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		t.Fatalf("parked payload: %v", err)
	}
	if _, ok := fields["delegation"]; ok {
		t.Errorf("parked payload still carries a delegation: %s", payload)
	}
	token, _ := fields["token"].(string)
	if token == "" {
		t.Fatalf("parked payload carries no token: %s", payload)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("parked token is not an authority-signed grant: %v", err)
	}
	if !strings.EqualFold(claims.Issuer, issuer) {
		t.Errorf("grant iss = %q, want authority %q", claims.Issuer, issuer)
	}
	if !strings.EqualFold(normalizeInviteDID(claims.Audience), normalizeInviteDID(recipient)) {
		t.Errorf("grant aud = %q, want addressed recipient %q", claims.Audience, recipient)
	}
	if claims.ProjectID != projectID {
		t.Errorf("grant project_id = %d, want %d", claims.ProjectID, projectID)
	}
	if envelope != "" {
		var env map[string]interface{}
		if err := json.Unmarshal([]byte(envelope), &env); err != nil {
			t.Fatalf("envelope: %v", err)
		}
		if _, ok := env["delegation"]; ok {
			t.Errorf("envelope still carries a top-level delegation: %s", envelope)
		}
		if got, _ := env["token"].(string); got != token {
			t.Errorf("envelope token = %q, want the parked grant %q", got, token)
		}
	}
	return token, claims
}

// invitePushRequest posts a project_invite to the real syncAuth-protected
// push-to-server route. The payload binds the addressed DID from `to_did`
// exactly as the custodian's parked invitation does.
func invitePushRequest(t *testing.T, projectID int64, token, recipient, user, pass string) *http.Request {
	t.Helper()
	payload, err := json.Marshal(map[string]interface{}{
		"token":      token,
		"from_did":   "autoridad",
		"to_did":     recipient,
		"project_id": projectID,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]interface{}{
		"project_id": projectID,
		"kind":       "project_invite",
		"payload":    string(payload),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push-to-server", bytes.NewReader(body))
	req.SetBasicAuth(user, pass)
	return req
}

// TestDeferredCardInviteParkedForOfflineCollaborator is the full UAT-01 replay:
// invite while the collaborator is asleep, wake and pull, accept with the
// authority gone, first custodian pull, and idempotent re-invite.
func TestDeferredCardInviteParkedForOfflineCollaborator(t *testing.T) {
	r := bootCardInviteRig(t)

	// 1. The owner invites a known contact through the real Conexiones mux.
	invite := r.invite(t, r.custURL)
	if invite["parked"] != true {
		t.Fatalf("invite response = %+v, want parked=true", invite)
	}
	if msg, _ := invite["message"].(string); !strings.Contains(msg, "custodio") || !strings.Contains(msg, "Pendientes") {
		t.Errorf("invite message = %q, want the honest 'enviado al custodio' wording", msg)
	}
	token, _ := invite["token"].(string)
	if token == "" {
		t.Fatal("invite minted no token")
	}

	// 2. Exactly one project_invite row. The token IS the grant: it verifies by
	// its own Ed25519 signature, names the authority and the addressed DID, and
	// carries the verified custodian address. No delegation is parked anywhere.
	grant, claims := assertSingleParkedGrant(t, r.custodian.database, r.project.ID,
		r.identity.UserID, cardInviteRecipient, "")
	if grant != token {
		t.Fatalf("parked token = %q, want %q", grant, token)
	}
	if claims.CustodianURL != r.custURL {
		t.Errorf("signed custodian_url = %q, want %q", claims.CustodianURL, r.custURL)
	}
	var kind, state, source, recipient string
	if err := r.custodian.database.QueryRow(
		`SELECT kind, state, source, recipient FROM parking WHERE kind = 'project_invite'`,
	).Scan(&kind, &state, &source, &recipient); err != nil {
		t.Fatalf("parked project_invite row: %v", err)
	}
	if kind != "project_invite" || state != "parked" || source != "pending_inbox" {
		t.Errorf("row = kind %q state %q source %q", kind, state, source)
	}
	if recipient != cardInviteRecipient {
		t.Errorf("recipient = %q, want the addressed DID %q", recipient, cardInviteRecipient)
	}
	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("legacy share-incoming POSTs = %d, want 0", hits)
	}

	// 3. The collaborator wakes and pulls the real /api/sync/inbox route with
	// Basic Auth. The parked row is served into Pendientes; no worker tick
	// marked it delivered.
	req := httptest.NewRequest(http.MethodGet, "/api/sync/inbox", nil)
	req.SetBasicAuth(cardInviteRecipient, "pass")
	rec := httptest.NewRecorder()
	r.custMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("inbox pull status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var served []db.InboxEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &served); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range served {
		if entry.Kind == "project_invite" && strings.Contains(entry.Payload, token) {
			found = true
		}
	}
	if !found {
		t.Fatalf("inbox pull did not serve the parked invite: %s", rec.Body.String())
	}

	// 4. The authority process is gone. The accepting node redeems an equivalent
	// authority-signed grant addressed to its OWN identity DID — that is what
	// the offline verifier requires. The grant is still verified locally, with
	// no join_secret, no delegated credential and no Basic Auth pair invented.
	const deadAuthorityURL = "http://127.0.0.1:1"
	joinerIdent, err := NewIdentityHandler(r.custodian.database).GetOrCreateIdentity()
	if err != nil || joinerIdent == nil {
		t.Fatalf("joiner identity: %v", err)
	}
	acceptToken, err := GenerateAuthorityJoinToken([]byte("authority-only-join-secret"), r.identity,
		deadAuthorityURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		joinerIdent.UserID, r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if claims, err := ValidateJoinTokenByDID(acceptToken); err != nil || claims == nil ||
		!strings.EqualFold(claims.Issuer, r.identity.UserID) ||
		!strings.EqualFold(claims.Audience, joinerIdent.UserID) {
		t.Fatalf("accept token is not the authority's grant for the waking node: %v", err)
	}
	share, err := r.custodian.database.CreateIncomingShare(acceptToken, "Autoridad", deadAuthorityURL,
		r.project.ID, r.project.Name, "/", "rw", time.Now().Add(30*time.Minute), "", 0, r.identity.UserID)
	if err != nil {
		t.Fatal(err)
	}
	pulled := make(chan struct{}, 1)
	r.custodian.network.testPullChanges = func(*db.RemoteProject, int64) (int, error) {
		pulled <- struct{}{}
		return 1, nil
	}
	acceptBody, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "deferred-card-invite-offline-accept"),
	})
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: r.custCookie})
	acceptRec := httptest.NewRecorder()
	r.custMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("offline accept status = %d, body = %s", acceptRec.Code, acceptRec.Body.String())
	}
	var joined struct {
		OwnerDID string   `json:"owner_did"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(acceptRec.Body.Bytes(), &joined); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(joined.OwnerDID, r.identity.UserID) {
		t.Errorf("accepted owner_did = %q, want the verified issuer %q", joined.OwnerDID, r.identity.UserID)
	}

	// 5. The first custodian pull is scheduled. The remote row points at the
	// SIGNED custodian_url (not the dead authority), keeps the signed token as
	// its read credential, and invents no Basic Auth username/password pair.
	select {
	case <-pulled:
	case <-time.After(5 * time.Second):
		t.Fatal("first custodian pull was not scheduled")
	}
	rp, err := r.custodian.database.GetRemoteProjectByProjectID(r.project.ID)
	if err != nil || rp == nil {
		t.Fatalf("project not materialized locally: %v", err)
	}
	if rp.LocalPath == "" {
		t.Error("remote project has no local path after accept")
	}
	if rp.ServerURL != r.custURL {
		t.Errorf("remote server_url = %q, want the signed custodian_url %q", rp.ServerURL, r.custURL)
	}
	if rp.Username != "" || rp.Password != "" {
		t.Errorf("offline accept invented Basic Auth credentials %q/%q", rp.Username, rp.Password)
	}
	storedToken, err := r.custodian.database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil || storedToken != acceptToken {
		t.Errorf("stored invite token = %q (err %v), want the signed grant %q", storedToken, err, acceptToken)
	}
	if bound, err := r.custodian.database.GetHostedProjectOwnerDID(r.project.ID); err != nil || !strings.EqualFold(bound, r.identity.UserID) {
		t.Errorf("hosted owner DID = %q, want %q (err %v)", bound, r.identity.UserID, err)
	}

	// 6. A second identical invite is a no-op in the single queue.
	r.invite(t, r.custURL)
	assertSingleParkedGrant(t, r.custodian.database, r.project.ID,
		r.identity.UserID, cardInviteRecipient, "")
	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("legacy share-incoming POSTs = %d, want 0", hits)
	}
}

// TestDeferredCardInviteManualLinkFallback pins the honest backstop: when the
// custodian hop itself fails the owner still gets the signed token, but the
// response never claims the invitation was delivered.
func TestDeferredCardInviteManualLinkFallback(t *testing.T) {
	r := bootCardInviteRig(t)
	// Make the real custodian unreachable while keeping the remote_project row
	// (so mintInviteForProject resolves a hosted custodian and credentials exist,
	// but the push-to-server hop fails).
	if _, err := r.owner.database.Exec(`UPDATE remote_projects SET server_url=? WHERE project_id=?`, "http://127.0.0.1:1", r.project.ID); err != nil {
		t.Fatal(err)
	}
	invite := r.invite(t, "http://127.0.0.1:1")
	if invite["delivered"] != false || invite["parked"] != false {
		t.Fatalf("fallback response = %+v, want delivered=false parked=false", invite)
	}
	if token, _ := invite["token"].(string); token == "" {
		t.Fatal("manual-link fallback must still hand back the signed token")
	}
	if msg, _ := invite["message"].(string); !strings.Contains(msg, "manualmente") || strings.Contains(msg, "enviada") {
		t.Errorf("fallback message = %q, must not claim delivery", msg)
	}
	var rows int
	if err := r.custodian.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("fallback parked %d rows, want 0", rows)
	}
}

// TestDeferredCardInviteRejectsForeignIssuer locks CR-01 on the first-invite
// path: a validly signed authority token from a DID that is not the project's
// bound owner must not park a row. The request goes through registerRoutes and
// real Basic Auth; no context value is injected and no handler is called
// directly.
func TestDeferredCardInviteRejectsForeignIssuer(t *testing.T) {
	r := bootCardInviteRig(t)

	attacker, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if attacker.UserID == r.identity.UserID {
		t.Fatal("attacker identity collided with the authority")
	}
	foreign, err := GenerateAuthorityJoinToken([]byte("attacker-only-secret"), attacker,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		cardInviteRecipient, r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	r.custMux.ServeHTTP(rec, invitePushRequest(t, r.project.ID, foreign, cardInviteRecipient,
		cardInviteSyncUser, cardInviteSyncPass))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign-issuer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invitación no válida o caducada") {
		t.Errorf("error body = %s, want the Spanish invitation error", rec.Body.String())
	}
	var rows int
	if err := r.custodian.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("foreign issuer parked %d rows, want 0", rows)
	}
	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("legacy share-incoming POSTs = %d, want 0", hits)
	}
}

// TestDeferredCardInviteFailsClosedWithoutOwnerBinding keeps the fail-closed
// half of CR-01: even the real authority's token is refused when the hosted
// project has no owner binding, and nothing is parked.
func TestDeferredCardInviteFailsClosedWithoutOwnerBinding(t *testing.T) {
	r := bootCardInviteRig(t)
	if _, err := r.custodian.database.Exec(
		`DELETE FROM settings WHERE key = ?`, db.HostedProjectOwnerDIDKey(r.project.ID)); err != nil {
		t.Fatal(err)
	}
	valid, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		cardInviteRecipient, r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.custMux.ServeHTTP(rec, invitePushRequest(t, r.project.ID, valid, cardInviteRecipient,
		cardInviteSyncUser, cardInviteSyncPass))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unbound owner status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	var rows int
	if err := r.custodian.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("unbound owner parked %d rows, want 0", rows)
	}
}

// TestDeferredInviteBearerDownloadsRealCustodianBytes is the honest end-to-end
// counterpart to the stubbed testPullChanges assertions: a sleeping collaborator
// wakes with ONLY the authority-signed invitation token and downloads real bytes
// from the custodio's canonical tree through the production route table. The
// middleware chain is registerRoutes' real ReadTokenAuth(syncAuth); no handler is
// called directly, and no Basic Auth user exists for the token recipient.
func TestDeferredInviteBearerDownloadsRealCustodianBytes(t *testing.T) {
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("bearer_custodian_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}

	// A real tree on disk in the custodian's database. Its SHA-256 is computed
	// from the bytes we wrote, so the assertions below prove content provenance
	// and not just a path or a channel wake-up.
	tree := t.TempDir()
	content := []byte("deferred-invite-bearer-real-bytes-2026-11-28\n" + strings.Repeat("frame-data-", 64))
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("bearer-custodian-tree", "", tree, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := srv.database.CreateProject("bearer-other-tree", "", t.TempDir(), op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other.StoragePath, "secret.mov"), []byte("other-tree-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	// Bind through the SAME helper the accept path uses, keyed by the project
	// id the read token names. The middleware corroborates iss against it.
	bindHostedProjectOwner(srv.database, project.ID, owner.UserID)
	bound, err := srv.database.GetHostedProjectOwnerDID(project.ID)
	if err != nil || !strings.EqualFold(bound, owner.UserID) {
		t.Fatalf("custodian owner binding = %q (err %v), want %q", bound, err, owner.UserID)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	defer ts.Close()

	const recipient = "did_ed25519_deferred_bearer_collab"
	if u, _ := srv.database.GetUser(recipient); u != nil {
		t.Fatal("fixture must have NO Basic Auth user for the token recipient")
	}
	token, err := GenerateAuthorityJoinToken([]byte("custodian-join-secret"), owner,
		ts.URL, ts.URL, project.Name, project.ID, "/", "rw", recipient,
		srv.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil || claims.ProjectID != project.ID ||
		!strings.EqualFold(claims.Issuer, bound) || claims.Audience != recipient {
		t.Fatalf("invite token is not the bound authority's grant for this project: %v", err)
	}

	// Real HTTP through httptest.NewServer + registerRoutes. Only a Bearer
	// header is attached: no Basic Auth, no gate cookie, no injected context.
	do := func(method, path string, body io.Reader, auth func(*http.Request)) (int, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if auth != nil {
			auth(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data
	}
	bearer := func(tok string) func(*http.Request) {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+tok) }
	}
	pid := strconv.FormatInt(project.ID, 10)

	// 1. Pull computes the manifest from the custodian's canonical tree. The
	// entry carries the exact SHA-256 and byte size of the file we wrote.
	status, data := do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+pid+`,"since":""}`), bearer(token))
	if status != http.StatusOK {
		t.Fatalf("Bearer pull = %d: %s", status, data)
	}
	var pulled struct {
		ProjectName string `json:"project_name"`
		Manifest    string `json:"manifest"`
		Ops         []struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"ops"`
	}
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatalf("decode pull: %v (%s)", err, data)
	}
	if pulled.ProjectName != project.Name {
		t.Errorf("pull project_name = %q, want %q", pulled.ProjectName, project.Name)
	}
	sum := sha256.Sum256(content)
	wantHash := hex.EncodeToString(sum[:])
	var entries map[string]struct {
		Hash string `json:"h"`
		Size int64  `json:"s"`
	}
	if err := json.Unmarshal([]byte(pulled.Manifest), &entries); err != nil {
		t.Fatalf("decode manifest: %v (%s)", err, pulled.Manifest)
	}
	entry, ok := entries["clip.mov"]
	if !ok || entry.Hash != wantHash || entry.Size != int64(len(content)) {
		t.Fatalf("manifest entry = %+v (present=%v), want sha256=%s size=%d; manifest=%s",
			entry, ok, wantHash, len(content), pulled.Manifest)
	}
	opFound := false
	for _, op := range pulled.Ops {
		if op.Type == "upload" && op.Path == "clip.mov" && op.Size == int64(len(content)) {
			opFound = true
		}
	}
	if !opFound {
		t.Fatalf("pull ops do not include the canonical clip.mov upload: %s", data)
	}

	// 2. The file endpoint streams those exact bytes back to the Bearer caller.
	status, data = do(http.MethodGet,
		"/api/sync/file?project_id="+pid+"&path=clip.mov", nil, bearer(token))
	if status != http.StatusOK || !bytes.Equal(data, content) {
		t.Fatalf("Bearer file download = %d, bytes = %q, want %q", status, data, content)
	}

	// 3. B+C write-grant contract (INV-01/04/16): a verified scoped rw Bearer
	// token is a single-project write grant on /api/sync/push (it reaches the
	// handler; a malformed body is rejected by the handler, not by auth).
	// /api/sync/push-to-server stays behind syncAuth only, so a Bearer-only
	// caller never reaches it (401, never 2xx).
	status, data = do(http.MethodPost, "/api/sync/push", strings.NewReader(`{}`), bearer(token))
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		t.Errorf("rw Bearer push should reach handler under B+C, got %d: %s", status, data)
	}
	if status >= http.StatusOK && status < http.StatusMultipleChoices {
		t.Errorf("rw Bearer push with empty body should not be 2xx, got %d: %s", status, data)
	}
	status, data = do(http.MethodPost, "/api/sync/push-to-server", strings.NewReader(`{}`), bearer(token))
	if status != http.StatusUnauthorized {
		t.Errorf("Bearer-only write to /api/sync/push-to-server = %d: %s; want 401 from syncAuth (no write scope)", status, data)
	}

	// 4. A read token is scoped to the one project named in its payload.
	otherID := strconv.FormatInt(other.ID, 10)
	for _, route := range []string{
		"/api/sync/manifest?project_id=" + otherID,
		"/api/sync/file?project_id=" + otherID + "&path=secret.mov",
	} {
		status, data = do(http.MethodGet, route, nil, bearer(token))
		if status != http.StatusForbidden || !strings.Contains(string(data), "el token solo autoriza este proyecto") {
			t.Errorf("cross-project %s = %d: %s; want the 403 scope error", route, status, data)
		}
	}
	status, data = do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+otherID+`,"since":""}`), bearer(token))
	if status != http.StatusForbidden || !strings.Contains(string(data), "el token solo autoriza este proyecto") {
		t.Errorf("cross-project pull = %d: %s; want the 403 scope error", status, data)
	}

	// 5. A foreign key can sign a well-formed token, but iss must match the
	// owner DID bound on this custodian; otherwise no bytes are served.
	foreign, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	foreignToken, err := GenerateAuthorityJoinToken([]byte("foreign-join-secret"), foreign,
		ts.URL, ts.URL, project.Name, project.ID, "/", "rw", recipient,
		srv.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	status, data = do(http.MethodGet,
		"/api/sync/file?project_id="+pid+"&path=clip.mov", nil, bearer(foreignToken))
	if status != http.StatusUnauthorized || !strings.Contains(string(data), "token de invitación inválido") {
		t.Fatalf("foreign-signed token = %d: %s; want 401", status, data)
	}
}
