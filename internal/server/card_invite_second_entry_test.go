package server

// WR-09-03 / WR-09-01 (23.18-13): the second Conexiones invite entry —
// inviteContact -> POST /api/network/share with card_invite=true — must feed
// the SAME single parked queue as the /api/projects/members branch. A contact
// reachable only by Tailcat must resolve the custodian's credentials from the
// verified remote_projects identity and never build an empty-host URL from a
// blank peer_ip and a zero peer_port. Everything below goes through registerRoutes
// real gate cookie and real Basic Auth: no context injection, no direct
// handler call, so a 401/404 cannot hide.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const (
	secondEntryRecipient = "did_ed25519_second_entry"
	secondEntrySyncUser  = "secondentry_sync"
	secondEntrySyncPass  = "secondentry-sync-pass"
	secondEntryTailcat   = "did:tailcat:second-entry-custodian"
)

// secondEntryRig wires an authority node and a real 24/7 custodian. The
// custodian binds the authority DID through the same helper a real accept uses
// (with the same project id the invite gate reads); the first invite is then
// admitted by its own authority-signed token, not by a hand-seeded member row.
type secondEntryRig struct {
	owner       *Server
	custodian   *Server
	ownerMux    http.Handler
	custMux     http.Handler
	custURL     string
	custClient  *http.Client
	ownerCookie string
	project     *db.Project
	identity    *crypto.Identity

	peerPosts *int32

	mu         sync.Mutex
	pushURLs   []string
	pushHosts  []string
	pushAuths  []string
	pushBodies []string
}

func bootSecondEntryRig(t *testing.T) *secondEntryRig {
	t.Helper()
	owner := bootReadinessServer(t)
	ownerUser, err := owner.database.CreateUser("second_entry_owner", "pass", "admin", 0)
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
	project, err := owner.database.CreateProject("secondentry", "", t.TempDir(), ownerUser.ID)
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
	op, err := custodian.database.CreateUser("second_entry_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := custodian.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(secondEntrySyncUser, secondEntrySyncPass, "user", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(secondEntryRecipient, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	// Bind the owner DID exactly as handleAcceptShare does, keyed by the
	// project id the push-to-server gate reads.
	bindHostedProjectOwner(custodian.database, project.ID, identity.UserID)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}

	rig := &secondEntryRig{
		owner: owner, custodian: custodian, ownerMux: ownerMux, custMux: custMux,
		ownerCookie: ownerCookie, project: project, identity: identity,
	}
	var peerPosts int32
	rig.peerPosts = &peerPosts
	custServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/network/share-incoming" {
			atomic.AddInt32(&peerPosts, 1)
		}
		if r.URL.Path == "/api/sync/push-to-server" {
			raw, _ := io.ReadAll(r.Body)
			rig.mu.Lock()
			rig.pushURLs = append(rig.pushURLs, r.URL.Path)
			rig.pushHosts = append(rig.pushHosts, r.Host)
			rig.pushAuths = append(rig.pushAuths, r.Header.Get("Authorization"))
			rig.pushBodies = append(rig.pushBodies, string(raw))
			rig.mu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		custMux.ServeHTTP(w, r)
	}))
	t.Cleanup(custServer.Close)
	rig.custURL = custServer.URL
	rig.custClient = custServer.Client()

	// The owner already holds the custodian's sync credentials, including its
	// Tailcat identity, so both the URL entry and the Tailcat-only entry have
	// one verified remote_projects row to resolve from.
	if err := owner.database.AddRemoteProject(custServer.URL, project.Name, project.ID,
		"/", "rw", secondEntrySyncUser, secondEntrySyncPass, secondEntryTailcat, 9091); err != nil {
		t.Fatal(err)
	}
	return rig
}

// share posts a card invite through the real /api/network/share gate route.
func (r *secondEntryRig) share(t *testing.T, body map[string]interface{}) map[string]interface{} {
	t.Helper()
	rec := postMuxJSON(t, r.ownerMux, "/api/network/share", body, r.ownerCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("network/share status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (r *secondEntryRig) assertParkedInvite(t *testing.T, token string) {
	t.Helper()
	r.mu.Lock()
	envelopes := append([]string(nil), r.pushBodies...)
	r.mu.Unlock()
	envelope := ""
	if len(envelopes) == 1 {
		envelope = envelopes[0]
	}
	grant, claims := assertSingleParkedGrant(t, r.custodian.database, r.project.ID,
		r.identity.UserID, secondEntryRecipient, envelope)
	if grant != token {
		t.Errorf("parked token = %q, want %q", grant, token)
	}
	if claims.CustodianURL != r.custURL {
		t.Errorf("signed custodian_url = %q, want %q", claims.CustodianURL, r.custURL)
	}
}

// TestCardInviteSecondEntryParks is the WR-09-03 regression: the card invite
// that reaches handleShare with card_invite=true parks one authority-signed
// project_invite in the custodio and makes ZERO POSTs to the peer's legacy
// /api/network/share-incoming endpoint.
func TestCardInviteSecondEntryParks(t *testing.T) {
	r := bootSecondEntryRig(t)

	invite := r.share(t, map[string]interface{}{
		"project_id":      r.project.ID,
		"folder_path":     "/",
		"access":          "rw",
		"joiner_did":      secondEntryRecipient,
		"card_invite":     true,
		"peer_server_url": r.custURL,
	})
	if invite["parked"] != true || invite["delivered"] != true {
		t.Fatalf("second-entry invite = %+v, want parked=true delivered=true", invite)
	}
	if msg, _ := invite["message"].(string); !strings.Contains(msg, "custodio") || !strings.Contains(msg, "Pendientes") {
		t.Errorf("invite message = %q, want the honest 'enviado al custodio' wording", msg)
	}
	token, _ := invite["token"].(string)
	if token == "" {
		t.Fatal("second entry minted no token")
	}
	r.assertParkedInvite(t, token)

	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("legacy share-incoming POSTs = %d, want 0", hits)
	}
	shares, err := r.custodian.database.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	if len(shares) != 0 {
		t.Fatalf("custodian received %d legacy incoming shares, want 0", len(shares))
	}

	r.mu.Lock()
	urls := append([]string(nil), r.pushURLs...)
	auths := append([]string(nil), r.pushAuths...)
	r.mu.Unlock()
	if len(urls) != 1 || urls[0] != "/api/sync/push-to-server" {
		t.Fatalf("authenticated hop paths = %v, want /api/sync/push-to-server", urls)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(secondEntrySyncUser+":"+secondEntrySyncPass))
	if len(auths) != 1 || auths[0] != wantAuth {
		t.Fatalf("authenticated hop Authorization = %v, want exactly one custodian Basic Auth header", auths)
	}
}

// TestCardInviteSecondEntryManualFallback pins the honest backstop when the
// custodian hop cannot be completed: a token is still handed back, but the
// response never claims delivery and nothing is parked (INV-12).
func TestCardInviteSecondEntryManualFallback(t *testing.T) {
	r := bootSecondEntryRig(t)
	// WR-09-02: the peer address is irrelevant once the custodian is known.
	// Point the verified remote_projects row at an unreachable address to
	// exercise the honest backstop when the REAL custodian hop fails.
	if _, err := r.owner.database.Exec(`UPDATE remote_projects SET server_url=? WHERE project_id=?`, "http://127.0.0.1:1", r.project.ID); err != nil {
		t.Fatal(err)
	}

	invite := r.share(t, map[string]interface{}{
		"project_id":      r.project.ID,
		"folder_path":     "/",
		"access":          "rw",
		"joiner_did":      secondEntryRecipient,
		"card_invite":     true,
		"peer_server_url": "http://127.0.0.1:1",
	})
	if invite["parked"] != false || invite["delivered"] != false {
		t.Fatalf("fallback = %+v, want parked=false delivered=false", invite)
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
	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("fallback made %d legacy share-incoming POSTs, want 0", hits)
	}
}

// TestTailcatOnlyCustodianCredentials is the WR-09-01 regression: a contact
// with no peer_server_url, no peer_ip and port 0 resolves the custodian from
// the verified remote_projects Tailcat identity, dials the tunnel client and
// parks exactly one project_invite. The empty-host URL is never built and the
// manual-link backstop is not taken.
func TestTailcatOnlyCustodianCredentials(t *testing.T) {
	r := bootSecondEntryRig(t)

	// Replace only the tunnel dialer with a loopback client; production keeps
	// tailcatHTTPClient. No credential resolver or endpoint is substituted.
	previous := tailcatHTTPClientFn
	tailcatHTTPClientFn = func(string, int) *http.Client { return r.custClient }
	t.Cleanup(func() { tailcatHTTPClientFn = previous })

	invite := r.share(t, map[string]interface{}{
		"project_id":        r.project.ID,
		"folder_path":       "/",
		"access":            "rw",
		"joiner_did":        secondEntryRecipient,
		"card_invite":       true,
		"peer_tailcat_addr": secondEntryTailcat,
	})
	if invite["parked"] != true || invite["delivered"] != true {
		t.Fatalf("tailcat-only invite = %+v, want parked=true delivered=true", invite)
	}
	if msg, _ := invite["message"].(string); !strings.Contains(msg, "custodio") || strings.Contains(msg, "manualmente") {
		t.Errorf("tailcat-only message = %q, want the custodio outcome, not the manual fallback", msg)
	}
	token, _ := invite["token"].(string)
	if token == "" {
		t.Fatal("tailcat-only invite minted no token")
	}
	r.assertParkedInvite(t, token)

	if hits := atomic.LoadInt32(r.peerPosts); hits != 0 {
		t.Fatalf("legacy share-incoming POSTs = %d, want 0", hits)
	}

	r.mu.Lock()
	urls := append([]string(nil), r.pushURLs...)
	hosts := append([]string(nil), r.pushHosts...)
	auths := append([]string(nil), r.pushAuths...)
	r.mu.Unlock()
	if len(urls) != 1 || urls[0] != "/api/sync/push-to-server" {
		t.Fatalf("authenticated hop paths = %v, want the custodian push-to-server path", urls)
	}
	wantHost := strings.TrimPrefix(r.custURL, "http://")
	if len(hosts) != 1 || hosts[0] != wantHost {
		t.Fatalf("authenticated hop host = %v, want %q; the empty-host URL must never be dialed", hosts, wantHost)
	}
	for _, h := range hosts {
		if strings.TrimSpace(h) == "" || strings.HasSuffix(h, ":0") {
			t.Fatalf("authenticated hop host %q is the reassembled empty-host shape", h)
		}
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(secondEntrySyncUser+":"+secondEntrySyncPass))
	if len(auths) != 1 || auths[0] != wantAuth {
		t.Fatalf("authenticated hop Authorization = %v, want the verified custodian pair", auths)
	}
}
