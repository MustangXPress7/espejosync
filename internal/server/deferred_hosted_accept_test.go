package server

// Phase 23.18 plan 02 gates. These tests lock the two authority/custodian
// boundaries on the deferred-invitation path:
//
//   - a contact request that cannot be delivered directly is parked in the
//     custodian's single parking queue as contact_request with the signed
//     token, instead of being dropped;
//   - accepting a hosted project invitation binds the owner DID from the
//     authority-signed join token itself — the token is the only grant, the
//     collaborator accept mints no new credential and opens no second
//     invitation flow (INV-10).
//
// Both drive real handlers through a mux with the same identity plumbing the
// production routes use, so a 404/401 cannot hide behind a direct call.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// TestDeferredContactRequestParkedWhenUndeliverable pins the first must-have:
// handleCreateByDID with no route to the peer parks the request in pending_inbox
// with kind contact_request and the owner-signed token, so the recipient can
// pull and accept it later (23.18 D-02/D-07).
func TestDeferredContactRequestParkedWhenUndeliverable(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// A genuinely valid DID with no server URL, tailcat address or LAN peer:
	// delivery is exhausted immediately and the request must be parked.
	did := validTestDID(31)
	mux := newContactsRenameMux(d)
	rec := postCreateByDID(t, mux, owner.ID, did)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create-by-DID status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	var created struct {
		Token    string `json:"share_token"`
		Delivery string `json:"delivery"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Token == "" {
		t.Fatal("create-by-DID returned no signed token")
	}

	// The async deliverer parks on the no-route path; poll briefly instead of
	// sleeping a fixed amount so the assertion stays deterministic.
	deadline := time.Now().Add(3 * time.Second)
	var parked *db.InboxEntry
	for time.Now().Before(deadline) {
		entries, qerr := d.GetQueuedInbox(200)
		if qerr != nil {
			t.Fatalf("GetQueuedInbox: %v", qerr)
		}
		for i := range entries {
			if entries[i].Kind != "contact_request" {
				continue
			}
			if !strings.Contains(entries[i].Payload, created.Token) {
				continue
			}
			e := entries[i]
			parked = &e
			break
		}
		if parked != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if parked == nil {
		t.Fatalf("no parked contact_request row carrying the signed token %q", created.Token)
	}
	// The parked shape stays opaque: the signed token and the two DIDs ride in
	// the payload, and no hub_* handshake field is introduced (D-04/D-14).
	for _, want := range []string{"token", "from_did", "did"} {
		if !strings.Contains(parked.Payload, want) {
			t.Errorf("parked payload missing %q: %s", want, parked.Payload)
		}
	}
	for _, forbidden := range []string{"hub_did", "hub_url", "hub_ip"} {
		if strings.Contains(parked.Payload, forbidden) {
			t.Errorf("parked payload must not carry %q (D-14): %s", forbidden, parked.Payload)
		}
	}
}

// TestHostedAcceptBindsOwnerAndReusesSignedToken pins the second must-have:
// the collaborator accepts with the authority's signed join token; the accept
// binds the owner DID from that token and reuses it as the read credential, so
// the custodian neither mints a second credential nor opens a second invitation
// (T-23.18-04 / INV-10).
func TestHostedAcceptBindsOwnerAndReusesSignedToken(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("deferredhosted", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(ownerDB).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil || ownerIdent.UserID == "" {
		t.Fatalf("owner identity: %v", err)
	}

	const joinSecret = "deferredhostedsecret"
	var sent map[string]interface{}
	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join/accept", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		_ = json.Unmarshal(raw, &sent)
		r.Body = io.NopCloser(bytes.NewReader(raw))
		(&ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)}).ServeHTTP(w, r)
	}))
	ownerSrv := httptest.NewServer(ownerMux)
	defer ownerSrv.Close()

	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	joinerOp, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joinerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil || joinerIdent == nil {
		t.Fatalf("joiner identity: %v", err)
	}
	// The authority signs the invitation with its own identity. The HMAC part
	// still satisfies the live /api/project/join/accept endpoint; the appended
	// Ed25519 signature makes the SAME token the deferred read grant.
	token, err := GenerateAuthorityJoinToken([]byte(joinSecret), ownerIdent,
		ownerSrv.URL, ownerSrv.URL, proj.Name, proj.ID, "/", "rw",
		joinerIdent.UserID, ownerDB.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if claims, err := ValidateJoinTokenByDID(token); err != nil || claims == nil ||
		!strings.EqualFold(claims.Issuer, ownerIdent.UserID) ||
		!strings.EqualFold(claims.Audience, joinerIdent.UserID) || claims.ProjectID != proj.ID {
		t.Fatalf("invite token is not the authority's grant: %v", err)
	}
	share, err := joinerDB.CreateIncomingShare(token, "OwnerPC", ownerSrv.URL, proj.ID, "deferredhosted", "/", "rw", time.Now().Add(30*time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}

	joinerMux := http.NewServeMux()
	joinerMux.Handle("/api/network/shares/accept", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(&NetworkHandler{database: joinerDB}).handleAcceptShare(w, r)
	}))
	body, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "deferred-hosted-copy"),
	})
	req := withUserID(httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(body)), joinerOp.ID)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	joinerMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("shares/accept status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// The distinguisher for this project is bound to the DID the owner signed
	// in its accept response — the invite gate reads exactly this value.
	boundDID, err := joinerDB.GetHostedProjectOwnerDID(proj.ID)
	if err != nil {
		t.Fatalf("GetHostedProjectOwnerDID: %v", err)
	}
	if boundDID != ownerIdent.UserID {
		t.Errorf("bound owner DID = %q, want %q", boundDID, ownerIdent.UserID)
	}

	// The request reused the already-signed token; no hosted Basic Auth pair
	// was minted by this collaborator accept and no hub_* handshake field was
	// added to it.
	if got, _ := sent["token"].(string); got != token {
		t.Errorf("accept token = %q, want the signed share token %q", got, token)
	}
	for _, field := range []string{"hosted_sync_user", "hosted_sync_pass"} {
		if v, _ := sent[field].(string); v != "" {
			t.Errorf("accept must not mint %s (got %q)", field, v)
		}
	}
	for _, field := range []string{"hub_did", "hub_url", "hub_ip"} {
		if _, ok := sent[field]; ok {
			t.Errorf("accept body must not carry %s (D-14)", field)
		}
	}

	// The accepted remote project keeps the signed token as its read
	// credential, alongside the credentials the live owner answered with.
	rp, err := joinerDB.GetRemoteProject(ownerSrv.URL, proj.ID)
	if err != nil || rp == nil {
		t.Fatalf("remote project after accept: %v", err)
	}
	stored, err := joinerDB.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil || stored != token {
		t.Errorf("stored invite token = %q (err %v), want %q", stored, err, token)
	}
}

// TestHostedAcceptWithAuthorityOffline closes CR-02. The authority process is
// gone, but the Ed25519 signature inside the parked project_invite token is
// verifiable by the custodian itself (D-03). The collaborator accepts through
// the real mux + gate cookie, a remote_projects row is bound to the verified
// issuer and custodian URL, and the first pull runs. No join_secret is shared,
// no Basic Auth pair is invented and no hub_* handshake field appears
// (D-04, INV-10/16/18).
func TestHostedAcceptWithAuthorityOffline(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	op, err := srv.database.CreateUser("offline_operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	const projectID int64 = 78002
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	joinerIdent, err := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	if err != nil || joinerIdent == nil {
		t.Fatalf("joiner identity: %v", err)
	}
	// Dialable in shape but nothing listens: the live authority hop must fail,
	// so the locally verified token is the only route to a 200.
	const authorityURL = "http://127.0.0.1:1"
	const custodianURL = "http://127.0.0.2:9091"
	token, err := GenerateAuthorityJoinToken([]byte("authority-only-join-secret"), owner,
		authorityURL, custodianURL, "offlinehosted", projectID, "/", "rw",
		joinerIdent.UserID, srv.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil || claims.ProjectID != projectID ||
		!strings.EqualFold(claims.Issuer, owner.UserID) ||
		!strings.EqualFold(claims.Audience, joinerIdent.UserID) ||
		claims.CustodianURL != custodianURL {
		t.Fatalf("parked token is not the authority's grant: %v", err)
	}

	// The parked project_invite carries the ONE authority-signed grant. No
	// delegation key and no hub_* handshake field (D-04/INV-10).
	payload, err := json.Marshal(map[string]interface{}{
		"token":         token,
		"from_did":      owner.UserID,
		"to_did":        joinerIdent.UserID,
		"project_id":    projectID,
		"project_name":  "offlinehosted",
		"custodian_url": custodianURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"hub_did", "hub_url", "hub_ip", "delegation"} {
		if strings.Contains(string(payload), forbidden) {
			t.Fatalf("parked payload must not carry %s (D-04)", forbidden)
		}
	}
	if _, err := srv.database.EnqueueInbox(projectID, owner.UserID, "project_invite",
		string(payload), time.Now().Add(time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}

	share, err := srv.database.CreateIncomingShare(token, "Autoridad", authorityURL,
		projectID, "offlinehosted", "/", "rw", time.Now().Add(30*time.Minute), "", 0, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}

	// The first custodian pull is the accept tail. Capture the remote row it
	// received so the assertions stay deterministic even though the tail runs
	// in a goroutine.
	type pulledRow struct {
		url      string
		username string
		password string
	}
	pulled := make(chan pulledRow, 1)
	srv.network.testPullChanges = func(rp *db.RemoteProject, userID int64) (int, error) {
		pulled <- pulledRow{rp.ServerURL, rp.Username, rp.Password}
		return 1, nil
	}

	var credsBefore int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM users WHERE username LIKE 'hosted_%'`).Scan(&credsBefore); err != nil {
		t.Fatal(err)
	}

	// The accept request carries no extra credential field: the handler must
	// verify the authority signature inside the share's own token, so no new
	// handshake surface is introduced (D-04/INV-18).
	body, err := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "offline-hosted-copy"),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		var rows int
		_ = srv.database.QueryRow(`SELECT COUNT(*) FROM remote_projects WHERE project_id = ?`, projectID).Scan(&rows)
		t.Fatalf("shares/accept with authority offline: status = %d, want 200; remote_projects rows = %d (body: %s)", rec.Code, rows, rec.Body.String())
	}

	var found *db.RemoteProject
	rps, err := srv.database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	for i := range rps {
		if rps[i].ProjectID == projectID {
			rp := rps[i]
			found = &rp
			break
		}
	}
	if found == nil {
		t.Fatal("no remote_projects row for the accepted offline hosted invite")
	}
	boundDID, err := srv.database.GetHostedProjectOwnerDID(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if boundDID != owner.UserID {
		t.Errorf("bound owner DID = %q, want the verified issuer %q", boundDID, owner.UserID)
	}
	select {
	case row := <-pulled:
		if row.url != custodianURL {
			t.Errorf("pull targeted %q, want the signed custodian_url %q", row.url, custodianURL)
		}
		if row.username != "" || row.password != "" {
			t.Errorf("offline accept invented Basic Auth credentials %q/%q", row.username, row.password)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first custodian pull did not run after the offline accept")
	}
	if found.ServerURL != custodianURL {
		t.Errorf("remote server_url = %q, want the signed custodian_url %q", found.ServerURL, custodianURL)
	}
	stored, err := srv.database.GetRemoteProjectInviteToken(int64(found.ID))
	if err != nil || stored != token {
		t.Errorf("stored invite token = %q (err %v), want the signed grant %q", stored, err, token)
	}
	var credsAfter int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM users WHERE username LIKE 'hosted_%'`).Scan(&credsAfter); err != nil {
		t.Fatal(err)
	}
	if credsAfter != credsBefore {
		t.Errorf("offline accept minted %d hosted credentials (%d -> %d)", credsAfter-credsBefore, credsBefore, credsAfter)
	}
}
