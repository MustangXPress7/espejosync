package server

// Phase 24.3 bug fix — contact-card project invite must NOT degrade to a
// manual token link on a NON-HOSTED project. The Conexiones card sends the
// contact's own address as peer_server_url (contact.server_url), not the
// project's custodian; on a non-hosted project the custodian IS this node.
// parkCardInviteInCustodian previously required a stored owner-to-custodian
// sync credential keyed by peer_server_url, found none, and returned
// delivered=false + manual token. Now a non-hosted project parks the
// authority-signed invite directly in THIS node's single parking queue.
//
// Everything goes through registerRoutes + real gate cookie (no direct
// handler call), production-faithful peer shape, NO remote_projects seeding.
// Primitiva: Conexión + Grant + Proyecto (INV-05/06/09/10/12; PRODUCT
// "entrega diferida en el custodio"). Nothing is added; no second invite.

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestContactCardInviteNonHostedParksLocally(t *testing.T) {
	authority := bootReadinessServer(t)
	owner, err := authority.database.CreateUser("cc_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"operator_user_id": strconv.FormatInt(owner.ID, 10),
		"lan_invite_host":  "127.0.0.1",
	} {
		if err := authority.database.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	authorityMux := http.NewServeMux()
	if err := authority.registerRoutes(authorityMux); err != nil {
		t.Fatal(err)
	}
	authorityServer := httptest.NewServer(authorityMux)
	defer authorityServer.Close()
	authorityCookie, err := authority.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	peer := bootReadinessServer(t)
	peerUser, err := peer.database.CreateUser("cc_peer", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.database.SetSetting("operator_user_id", strconv.FormatInt(peerUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	peerMux := http.NewServeMux()
	if err := peer.registerRoutes(peerMux); err != nil {
		t.Fatal(err)
	}
	peerServer := httptest.NewServer(peerMux)
	defer peerServer.Close()

	// Non-hosted project owned here; custodian == this node; NO remote_projects.
	project, err := authority.database.CreateProject("ccproj", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	peerIdent, err := NewIdentityHandler(peer.database).GetOrCreateIdentity()
	if err != nil || peerIdent == nil {
		t.Fatalf("peer identity: %v", err)
	}
	ownerIdent, err := NewIdentityHandler(authority.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}

	// Mutual contact; contact.server_url points at the contact, not a custodian.
	if _, err := authority.database.UpsertContactDIDFirst(owner.ID, 0, peerIdent.UserID, "Peer", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := authority.database.Exec(`UPDATE contacts SET server_url=? WHERE local_user_id=? AND did=?`, peerServer.URL, owner.ID, peerIdent.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.database.UpsertContactDIDFirst(peerUser.ID, 0, ownerIdent.UserID, "Owner", "", ""); err != nil {
		t.Fatal(err)
	}

	postInvite := func() (int, map[string]interface{}) {
		body := map[string]interface{}{
			"project_id":      project.ID,
			"user_id":         0,
			"folder_path":     "/",
			"access":          "rw",
			"joiner_did":      peerIdent.UserID, // contact.did
			"card_invite":     true,
			"peer_ip":         "127.0.0.1",
			"peer_port":       peerServerPortOf(t, peerServer.URL),
			"peer_server_url": peerServer.URL, // contact.server_url (the contact, NOT a custodian)
		}
		raw, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authorityServer.URL+"/api/projects/members", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: authorityCookie})
		authorityMux.ServeHTTP(rec, req)
		var out map[string]interface{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// 1. Contact-card invite on a non-hosted project: NOT a token-fallback.
	code, out := postInvite()
	if code != http.StatusCreated {
		t.Fatalf("status = %d, body = %+v", code, out)
	}
	if out["parked"] != true || out["delivered"] != true {
		t.Fatalf("non-hosted card invite = %+v, want parked=true delivered=true (no token fallback)", out)
	}
	token, _ := out["token"].(string)
	if token == "" {
		t.Fatal("invite minted no token")
	}

	// 2. Exactly one parked project_invite in THIS node's single queue,
	//    addressed to the contact DID, holding the authority-signed token.
	var rows int
	if err := authority.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("parked project_invite rows = %d, want exactly 1", rows)
	}
	var kind, state, recipient, payload string
	if err := authority.database.QueryRow(
		`SELECT kind, state, recipient, payload FROM parking WHERE kind = 'project_invite'`,
	).Scan(&kind, &state, &recipient, &payload); err != nil {
		t.Fatal(err)
	}
	if kind != "project_invite" || state != "parked" {
		t.Fatalf("parked row kind=%q state=%q", kind, state)
	}
	if !strings.EqualFold(recipient, peerIdent.UserID) {
		t.Fatalf("recipient = %q, want contact DID %q", recipient, peerIdent.UserID)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		t.Fatalf("parked payload: %v", err)
	}
	parkedToken, _ := fields["token"].(string)
	if parkedToken != token {
		t.Fatalf("parked token != response token")
	}
	claims, err := ValidateJoinTokenByDID(parkedToken)
	if err != nil || claims == nil {
		t.Fatalf("parked token is not an authority-signed grant: %v", err)
	}
	if claims.ProjectID != project.ID {
		t.Fatalf("grant project_id = %d, want %d", claims.ProjectID, project.ID)
	}
	if !strings.EqualFold(strings.TrimSpace(claims.Issuer), strings.TrimSpace(ownerIdent.UserID)) {
		t.Fatalf("grant iss = %q, want authority %q", claims.Issuer, ownerIdent.UserID)
	}
	if !strings.EqualFold(strings.TrimSpace(claims.Audience), strings.TrimSpace(peerIdent.UserID)) {
		t.Fatalf("grant aud = %q, want contact DID %q", claims.Audience, peerIdent.UserID)
	}
	// No parallel delegation; token-as-grant (INV-10).
	if _, ok := fields["delegation"]; ok {
		t.Fatalf("parked payload carries a delegation: %s", payload)
	}
	// No phantom member row from a meaningless id (INV-01/INV-16).
	if m, _ := authority.database.GetProjectMember(project.ID, 0); m != nil {
		t.Fatalf("phantom member row written")
	}

	// 3. Re-inviting the same contact is idempotent — no second parked row.
	if code, out := postInvite(); code != http.StatusCreated || out["parked"] != true {
		t.Fatalf("re-invite = %d %+v, want 201 parked=true", code, out)
	}
	if err := authority.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("re-invite produced %d parked rows, want still 1", rows)
	}

	// 4. The parked invite is in the single queue for this project; the real
	//    /api/sync/inbox serving of kind=project_invite to the addressed DID is
	//    pinned by TestDeferredCardInviteParkedForOfflineCollaborator (same
	//    parked shape). Here assert the single-queue read sees it.
	entries, err := authority.database.GetInboxForProject(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	served := false
	for _, e := range entries {
		if e.Kind == "project_invite" && strings.Contains(e.Payload, parkedToken) {
			served = true
		}
	}
	if !served {
		t.Fatalf("single queue does not carry the parked project_invite: %+v", entries)
	}
}

func peerServerPortOf(t *testing.T, rawURL string) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	_, p, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return n
}
