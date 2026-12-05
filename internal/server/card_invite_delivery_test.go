package server

// 22.12-07 (G-22.12-1-4 part 4a): the card general-invite delivery leg.
//
// The contact-card general invite used to be a same-instance-only local
// POST: handleAdd wrote a project_members row and toasted success while a
// cross-machine peer learned nothing. This test pins both legs at mux
// level through the production wiring (New, same as lan_share_test.go):
//
//   - cross-machine (peer_ip/peer_port present): NO local member row from
//     the meaningless user_id, a token artifact owner-side, and a real
//     incoming_shares row on the peer via its own handleShareIncoming —
//     the same deliverable the LAN share flow leaves.
//   - same-instance (no peer fields): exact historical behavior — local
//     member row only, zero new side effects, response shape without the
//     delivery keys.
//   - non-owner cross-machine: 403 before any peer artifact exists.

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCardInviteDelivery(t *testing.T) {
	s := newTestServerWithWiring(t)
	owner, err := s.database.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := s.database.CreateProject("cardproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic invite URL: no LAN poll, no tailnet lookup.
	if err := s.database.SetSetting("lan_invite_host", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	s.members.Port = 19191
	// newTestServerWithWiring builds with Port 0, so the invite-URL
	// override would mint :0 — pin the network port like production.
	s.network.port = 19191

	// ---- Peer instance: its own DB, real share-incoming handler ----
	peerDB := newTestDB(t)
	defer peerDB.Close()
	var shareIncomingBodies []string
	var pushBodies []string
	peerMux := http.NewServeMux()
	// 23.18-09: project invitations no longer use this endpoint. Keep the
	// recorder so the regression can assert it stays untouched.
	peerMux.HandleFunc("/api/network/share-incoming", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		shareIncomingBodies = append(shareIncomingBodies, string(raw))
		w.WriteHeader(http.StatusOK)
	})
	peerMux.HandleFunc("/api/sync/push-to-server", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		pushBodies = append(pushBodies, string(raw))
		w.WriteHeader(http.StatusAccepted)
	})
	peerSrv := httptest.NewServer(peerMux)
	defer peerSrv.Close()
	// The owner-to-custodio sync hop uses Basic Auth credentials already on
	// the owner's remote_projects row for this server; its Tailcat identity is
	// part of the signed custodian triple (G-23.18-1).
	if err := s.database.AddRemoteProject(peerSrv.URL, proj.Name, proj.ID, "/", "rw", "carduser", "cardpass", "tcpCardInviteDelivery.example", 9595); err != nil {
		t.Fatal(err)
	}
	peerURL, err := url.Parse(peerSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	peerIP, peerPortStr, err := net.SplitHostPort(peerURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	var peerPort = atoiTestPort(t, peerPortStr)

	peerIncomingCount := func() int {
		shares, err := peerDB.ListIncomingShares()
		if err != nil {
			t.Fatal(err)
		}
		return len(shares)
	}
	ownerInvitesCount := func() int {
		invites, err := s.database.ListProjectInvites(proj.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(invites)
	}

	postMembers := func(callerID int64, body map[string]interface{}) (int, map[string]interface{}) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := reqWithUser("POST", "/api/projects/members", string(raw), callerID, "application/json")
		rec := httptest.NewRecorder()
		s.members.ServeHTTP(rec, req)
		var decoded map[string]interface{}
		_ = json.NewDecoder(rec.Body).Decode(&decoded)
		if decoded == nil {
			decoded = map[string]interface{}{}
		}
		return rec.Code, decoded
	}

	const peerDID = "did:ed25519:peerkeysfortest000000000000000001"

	// ---- 1. Cross-machine leg delivers to the peer ----
	beforePeer, beforeInvites := peerIncomingCount(), ownerInvitesCount()
	code, resp := postMembers(owner.ID, map[string]interface{}{
		"project_id":  proj.ID,
		"user_id":     987654, // meaningless in the peer id space
		"folder_path": "/",
		"access":      "rw",
		"joiner_did":      peerDID,
		"peer_ip":         peerIP,
		"peer_port":       peerPort,
		"peer_server_url": peerSrv.URL,
	})
	if code != http.StatusCreated {
		t.Fatalf("cross-machine: expected 201, got %d: %v", code, resp)
	}
	if resp["delivered"] != true || resp["parked"] != true {
		t.Fatalf("cross-machine: delivered/parked != true: %v", resp)
	}
	if tok, _ := resp["token"].(string); tok == "" {
		t.Fatalf("cross-machine: empty token in response: %v", resp)
	}
	if got, want := len(pushBodies), 1; got != want {
		t.Fatalf("cross-machine: custodian push calls = %d, want %d", got, want)
	}
	if got := len(shareIncomingBodies); got != 0 {
		t.Fatalf("cross-machine: legacy share-incoming POSTs = %d, want 0", got)
	}
	if got, want := ownerInvitesCount(), beforeInvites+1; got != want {
		t.Fatalf("cross-machine: owner invite rows = %d, want %d", got, want)
	}
	// No phantom member row from the meaningless id: membership is minted
	// owner-side at accept time, like the LAN share flow.
	if m, _ := s.database.GetProjectMember(proj.ID, 987654); m != nil {
		t.Fatalf("cross-machine: phantom member row written for user_id 987654")
	}
	// The wire payload carries DID-plus-address correlation only — never
	// the local user_id as peer identity (T-22.12-07-01).
	if len(pushBodies) == 0 {
		t.Fatal("cross-machine: custodian received no push body")
	}
	var pushed map[string]interface{}
	if err := json.Unmarshal([]byte(pushBodies[len(pushBodies)-1]), &pushed); err != nil {
		t.Fatal(err)
	}
	if _, ok := pushed["user_id"]; ok {
		t.Fatalf("cross-machine: user_id crossed the wire: %v", pushed)
	}
	if _, ok := pushed["joiner_did"]; ok {
		t.Fatalf("cross-machine: joiner_did crossed the wire: %v", pushed)
	}
	if pushed["kind"] != "project_invite" {
		t.Fatalf("cross-machine: pushed kind = %v", pushed["kind"])
	}
	// The parked payload carries the authority-signed token alone — no
	// parallel delegation — and names the project and the addressed DID.
	payload, _ := pushed["payload"].(string)
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["delegation"]; ok {
		t.Fatalf("cross-machine: parked payload carries a delegation: %s", payload)
	}
	if _, ok := pushed["delegation"]; ok {
		t.Fatalf("cross-machine: envelope carries a delegation: %v", pushed)
	}
	var parked struct {
		ProjectName string `json:"project_name"`
		Token       string `json:"token"`
		ToDID       string `json:"to_did"`
	}
	if err := json.Unmarshal([]byte(payload), &parked); err != nil {
		t.Fatal(err)
	}
	if parked.ProjectName != "cardproj" || parked.Token == "" || parked.ToDID != peerDID {
		t.Fatalf("cross-machine: parked payload incomplete: %+v", parked)
	}
	ownerIdent, err := NewIdentityHandler(s.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}
	claims, err := ValidateJoinTokenByDID(parked.Token)
	if err != nil || claims == nil || claims.ProjectID != proj.ID ||
		!strings.EqualFold(claims.Audience, peerDID) ||
		!strings.EqualFold(claims.Issuer, ownerIdent.UserID) {
		t.Fatalf("cross-machine: token is not the authority's grant: %v", err)
	}

	// ---- 2. Same-instance leg keeps the exact historical behavior ----
	local, err := s.database.CreateUser("localmate", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	beforePeer, beforeInvites = peerIncomingCount(), ownerInvitesCount()
	code, resp = postMembers(owner.ID, map[string]interface{}{
		"project_id":  proj.ID,
		"user_id":     local.ID,
		"folder_path": "/",
		"access":      "rw",
		"joiner_did":  "",
	})
	if code != http.StatusCreated {
		t.Fatalf("same-instance: expected 201, got %d: %v", code, resp)
	}
	if resp["message"] != "member added" {
		t.Fatalf("same-instance: message = %v", resp)
	}
	if _, ok := resp["delivered"]; ok {
		t.Fatalf("same-instance: delivery keys leaked into the historical shape: %v", resp)
	}
	if _, ok := resp["token"]; ok {
		t.Fatalf("same-instance: token leaked into the historical shape: %v", resp)
	}
	if m, _ := s.database.GetProjectMember(proj.ID, local.ID); m == nil {
		t.Fatal("same-instance: local member row missing")
	}
	if got := peerIncomingCount(); got != beforePeer {
		t.Fatalf("same-instance: peer side effects (%d -> %d)", beforePeer, got)
	}
	if got := ownerInvitesCount(); got != beforeInvites {
		t.Fatalf("same-instance: owner invite rows grew (%d -> %d)", beforeInvites, got)
	}

	// ---- 2b. Degraded shape: joiner_did present, no peer fields ----
	// Must refuse truthfully: delivered:false + minted token, zero phantom
	// member row from the foreign remote_user_id, no peer artifact.
	degraded, err := s.database.CreateUser("degradedmate", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	beforePeer, beforeInvites = peerIncomingCount(), ownerInvitesCount()
	code, resp = postMembers(owner.ID, map[string]interface{}{
		"project_id":  proj.ID,
		"user_id":     degraded.ID, // foreign id in the local space
		"joiner_did":  peerDID,     // well-formed DID, but no address
		"card_invite": true,
		"folder_path": "/degraded",
	})
	if code != http.StatusCreated {
		t.Fatalf("degraded: expected 201, got %d: %v", code, resp)
	}
	if resp["delivered"] != false {
		t.Fatalf("degraded: delivered != false: %v", resp)
	}
	if tok, _ := resp["token"].(string); tok == "" {
		t.Fatalf("degraded: empty token in response: %v", resp)
	}
	if msg, _ := resp["message"].(string); msg == "" {
		t.Fatalf("degraded: empty message in response: %v", resp)
	}
	// Zero phantom member row: membership is never minted from a degraded shape.
	if m, _ := s.database.GetProjectMember(proj.ID, degraded.ID); m != nil {
		t.Fatalf("degraded: phantom member row written for user_id %d", degraded.ID)
	}
	// No peer artifact: the peer never learned about this invite.
	if got := peerIncomingCount(); got != beforePeer {
		t.Fatalf("degraded: peer incoming rows changed (%d -> %d)", beforePeer, got)
	}
	// Owner-side invite row exists (manual-link token was minted). Use a
	// distinct folder path so the deterministic token differs from the
	// cross-machine test's (INSERT OR REPLACE on unique token).
	if got := ownerInvitesCount(); got != beforeInvites+1 {
		t.Fatalf("degraded: owner invite rows = %d, want %d", got, beforeInvites+1)
	}

	// ---- 3. Non-owner cross-machine attempt 403s before any artifact ----
	intruder, err := s.database.CreateUser("intruder", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	beforePeer, beforeInvites = peerIncomingCount(), ownerInvitesCount()
	code, _ = postMembers(intruder.ID, map[string]interface{}{
		"project_id": proj.ID,
		"user_id":    111,
		"peer_ip":    peerIP,
		"peer_port":  peerPort,
	})
	if code != http.StatusForbidden {
		t.Fatalf("non-owner: expected 403, got %d", code)
	}
	if got := peerIncomingCount(); got != beforePeer {
		t.Fatalf("non-owner: peer artifact created despite 403 (%d -> %d)", beforePeer, got)
	}
	if got := ownerInvitesCount(); got != beforeInvites {
		t.Fatalf("non-owner: owner invite artifact created despite 403 (%d -> %d)", beforeInvites, got)
	}
}

func atoiTestPort(t *testing.T, s string) int {
	t.Helper()
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			t.Fatalf("non-numeric test port %q", s)
		}
		n = n*10 + int(c-'0')
	}
	if n <= 0 || n > 65535 {
		t.Fatalf("test port out of range %q", s)
	}
	return n
}
