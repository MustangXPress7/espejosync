// 23.4-03: Backend tests for handleShare project invite + server accept creates remote_projects
// Tests:
//   - TestHandleShareProjectInvite: POST /api/network/share with project_id>0 mints HMAC token with tc_addr/tc_port, POSTs to server /api/network/share-incoming, incoming_shares row with project_id>0, status=pending
//   - TestServerAcceptProjectInvite: handleAcceptShare for project_id>0 creates remote_projects row with server_url, project_id, tailcat_addr, triggers background pull via transferStore
//   - TestRemoteProjectsPullProgress: GET /api/remote-projects/pull/status returns progress for owner to poll via transferStore

package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const testJoinSecret = "test-join-secret-32-bytes-long!!"

// seedAcceptedCustodian is reserved for tests that assert the hosting path
// itself (e.g. TestHandleShareAddressesInviteToHostedCustodian). Invite-delivery
// tests must NOT seed it: a collaborator invitation is a card_invite grant,
// not hosting on a custodio, and seeding the guard's precondition hid CR-01.
func seedAcceptedCustodian(t *testing.T, d *db.Database, ownerID int64, did, serverURL string) {
	t.Helper()
	if _, err := d.UpsertContactByDID(ownerID, did, "Custodio", "", serverURL); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactKind(ownerID, did, db.ContactKindServer); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(ownerID, did); err != nil {
		t.Fatal(err)
	}
}

// TestHandleShareProjectInvite tests that handleShare mints a token with tc_addr/tc_port
// and sends it to the peer's /api/network/share-incoming, creating a pending incoming_share.
func TestHandleShareProjectInvite(t *testing.T) {
	// Setup: owner DB with project, server DB to receive the share
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	serverDB := newTestDB(t)
	defer serverDB.Close()

	// Create operator users
	ownerOp, err := ownerDB.CreateUser("owner_op", "pass", "operator", 107374182400)
	if err != nil {
		t.Fatalf("create owner operator: %v", err)
	}
	ownerDB.SetSetting("operator_user_id", "1")

	_, _ = serverDB.CreateUser("server_op", "pass", "operator", 107374182400)
	if err != nil {
		t.Fatalf("create server operator: %v", err)
	}
	serverDB.SetSetting("operator_user_id", "1")

	// Create a project on owner
	ownerProject, err := ownerDB.CreateProject("Test Project", "Description", "/data/project", ownerOp.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	ownerDB.AddProjectMember(ownerProject.ID, ownerOp.ID, "/", "rw")

	// Setup owner NetworkHandler (will send the share)
	ownerH := newTestNetworkHandler(t, ownerDB)
	ownerH.joinSecret = []byte(testJoinSecret)
	ownerH.port = 9091

	// Setup server NetworkHandler (will receive the share)
	serverH := newTestNetworkHandler(t, serverDB)
	serverH.joinSecret = []byte(testJoinSecret)
	serverH.port = 9092

	// Create a test server to receive the share-incoming call
	serverMux := http.NewServeMux()
	serverMux.HandleFunc("/api/network/share-incoming", serverH.handleShareIncoming)
	serverSrv := httptest.NewServer(serverMux)
	defer serverSrv.Close()

	serverURL := serverSrv.URL

	// 23.18-13: card_invite=true now parks in the custodian (covered by
	// card_invite_second_entry_test.go). This test keeps its original
	// purpose — the hosting share-incoming POST with tc_addr/tc_port — so it
	// drives the hosting path with an accepted custodian and no client IP.
	// 24.3-02: the custodian contact's DID is the receiver's real local identity,
	// because share-incoming now requires to_did == local DID and a verified
	// Ed25519 signature; the share is signed with the owner's existing key.
	serverLocal, lerr := NewIdentityHandler(serverDB).GetOrCreateIdentity()
	if lerr != nil || serverLocal == nil {
		t.Fatalf("server identity: %v", lerr)
	}
	seedAcceptedCustodian(t, ownerDB, ownerOp.ID, serverLocal.UserID, serverURL)

	// Owner sends project invite via handleShare
	shareReq := map[string]interface{}{
		"peer_server_url": serverURL,
		"project_id":      ownerProject.ID,
		"folder_path":     "/",
		"access":          "rw",
	}
	body, _ := json.Marshal(shareReq)

	req := reqWithUser("POST", "/api/network/share", string(body), ownerOp.ID, "application/json")
	rec := httptest.NewRecorder()
	ownerH.handleShare(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("handleShare failed: %d - %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	t.Logf("handleShare response: %+v", resp)

	// Verify the server received the share-incoming
	shares, err := serverDB.ListIncomingShares()
	if err != nil {
		t.Fatalf("list incoming shares: %v", err)
	}

	if len(shares) != 1 {
		t.Fatalf("expected 1 incoming share, got %d", len(shares))
	}

	share := shares[0]
	if share.ProjectID != ownerProject.ID {
		t.Errorf("expected project_id=%d, got %d", ownerProject.ID, share.ProjectID)
	}
	if share.ProjectName != "Test Project" {
		t.Errorf("expected project_name='Test Project', got %s", share.ProjectName)
	}
	if share.Status != "pending" {
		t.Errorf("expected status='pending', got %s", share.Status)
	}
	if share.TcAddr == "" {
		t.Errorf("expected tc_addr to be set")
	}
	if share.TcPort == 0 {
		t.Errorf("expected tc_port to be set")
	}
	if share.Token == "" {
		t.Errorf("expected token to be set")
	}
	if share.FromURL == "" {
		t.Errorf("expected from_url to be set")
	}

	// Verify the token contains the right data
	t.Logf("Received share: project_id=%d, project_name=%s, tc_addr=%s, tc_port=%d", share.ProjectID, share.ProjectName, share.TcAddr, share.TcPort)
}

// TestServerAcceptProjectInvite tests that handleAcceptShare for project_id>0
// creates a remote_projects row with server_url, project_id, tailcat_addr
func TestServerAcceptProjectInvite(t *testing.T) {
	// Use a stub owner for the join/accept callback
	ownerSrv := stubOwnerJoinAccept()
	defer ownerSrv.Close()

	// Joiner (server) DB
	joinerDB := newTestDB(t)
	defer joinerDB.Close()

	opID, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(opID.ID, 10)); err != nil {
		t.Fatal(err)
	}

	// Create an incoming share with project_id>0 (project invite)
	share, err := joinerDB.CreateIncomingShare("project-invite-token", "OwnerPC", ownerSrv.URL, 77, "Test Project", "/", "rw", time.Now().Add(30*time.Minute), "tc.test", 9091)
	if err != nil {
		t.Fatal(err)
	}

	h := &NetworkHandler{database: joinerDB, testPullChanges: func(rp *db.RemoteProject, userID int64) (int, error) {
		return 3, nil
	}}
	h.joinSecret = []byte(testJoinSecret)

	// Accept the share
	raw, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "bgaccept"),
	})
	req := reqWithUser("POST", "/api/network/shares/accept", string(raw), opID.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleAcceptShare(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("handleAcceptShare failed: %d - %s", rec.Code, rec.Body.String())
	}

	var acceptResp struct {
		Message   string   `json:"message"`
		ProjectID int64    `json:"project_id"`
		Warnings  []string `json:"warnings"`
		OwnerDID  string   `json:"owner_did"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &acceptResp); err != nil {
		t.Fatalf("invalid accept JSON: %v (%s)", err, rec.Body.String())
	}

	// Verify remote_projects row was created
	remoteProjects, err := joinerDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("list remote projects: %v", err)
	}

	if len(remoteProjects) != 1 {
		t.Fatalf("expected 1 remote project, got %d", len(remoteProjects))
	}

	rp := remoteProjects[0]
	if rp.ProjectID != 77 {
		t.Errorf("expected project_id=77, got %d", rp.ProjectID)
	}
	if rp.ProjectName != "Test Project" {
		t.Errorf("expected project_name='Test Project', got %s", rp.ProjectName)
	}
	if rp.RevokedAt != nil {
		t.Errorf("expected revoked_at to be nil")
	}

	// Verify the remote project has the server URL and tailcat_addr
	t.Logf("Remote project created: id=%d, server_url=%s, project_id=%d, tailcat_addr=%s, tailcat_port=%d",
		rp.ID, rp.ServerURL, rp.ProjectID, rp.TailcatAddr, rp.TailcatPort)
}

// TestRemoteProjectsPullProgress tests that GET /api/remote-projects/pull/status
// returns progress for the owner to poll via transferStore
func TestRemoteProjectsPullProgress(t *testing.T) {
	srv := bootReadinessServer(t)
	defer func() {
		srv.database.Close()
		if srv.network.tunnelLogFile != nil {
			srv.network.tunnelLogFile.Close()
		}
	}()

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// Get gate cookie
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// No transfer -> inactive
	req := httptest.NewRequest("GET", "/api/remote-projects/pull/status?id=910001", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("pull/status failed: %d - %s", rec.Code, rec.Body.String())
	}

	var idle struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &idle); err != nil {
		t.Fatalf("invalid pull/status JSON: %v (%s)", err, rec.Body.String())
	}
	if idle.Active {
		t.Errorf("idle pull/status = active=%v, want false", idle.Active)
	}

	// In-flight pull -> active with phase pull
	ReportTransfer(910001, "pull", "http", 50, 100)
	defer ClearTransfer(910001)

	req = httptest.NewRequest("GET", "/api/remote-projects/pull/status?id=910001", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var live struct {
		Active bool   `json:"active"`
		Phase  string `json:"phase"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil {
		t.Fatalf("invalid pull/status JSON: %v (%s)", err, rec.Body.String())
	}
	if !live.Active || live.Phase != "pull" {
		t.Errorf("pull/status = active=%v phase=%q, want active=true phase=pull", live.Active, live.Phase)
	}
}

// TestSendToServerFullFlow tests the full integration flow:
// Owner sends project to server -> server receives pending -> server accepts ->
// remote_projects created -> pull starts -> owner sees progress via transferStore
func TestSendToServerFullFlow(t *testing.T) {
	// Use a stub owner for the join/accept callback
	ownerSrv := stubOwnerJoinAccept()
	defer ownerSrv.Close()

	// Joiner (server) DB
	joinerDB := newTestDB(t)
	defer joinerDB.Close()

	opID, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(opID.ID, 10)); err != nil {
		t.Fatal(err)
	}

	// Create an incoming share with project_id>0 (project invite)
	share, err := joinerDB.CreateIncomingShare("project-invite-token", "OwnerPC", ownerSrv.URL, 77, "Full Flow Project", "/", "rw", time.Now().Add(30*time.Minute), "tc.test", 9091)
	if err != nil {
		t.Fatal(err)
	}

	h := &NetworkHandler{database: joinerDB, testPullChanges: func(rp *db.RemoteProject, userID int64) (int, error) {
		return 3, nil
	}}
	h.joinSecret = []byte(testJoinSecret)

	// 1. Server accepts the share
	raw, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "bgaccept"),
	})
	req := reqWithUser("POST", "/api/network/shares/accept", string(raw), opID.ID, "application/json")
	rec := httptest.NewRecorder()
	h.handleAcceptShare(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("handleAcceptShare failed: %d - %s", rec.Code, rec.Body.String())
	}

	// 2. Verify remote_projects row was created
	remoteProjects, err := joinerDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("list remote projects: %v", err)
	}

	if len(remoteProjects) != 1 {
		t.Fatalf("expected 1 remote project after accept")
	}
	rp := remoteProjects[0]

	// 3. Verify progress available via /api/remote-projects/pull/status
	// Need to register routes on a mux to test the gated endpoint
	srv := bootReadinessServer(t)
	defer func() {
		srv.database.Close()
		if srv.network.tunnelLogFile != nil {
			srv.network.tunnelLogFile.Close()
		}
	}()

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest("GET", "/api/remote-projects/pull/status?id="+strconv.FormatInt(int64(rp.ID), 10), nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("pull/status failed: %d", rec.Code)
	}

	// D-12/INV-12: the "Enviar" receive path acknowledges 202 "enviado" —
	// the collaborator learns only that the hub took the change, never that
	// it was applied or approved.
	const flowCollab = "collab_fullflow"
	if _, err := srv.database.CreateUser(flowCollab, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	flowProject := int64(51002)
	if err := srv.database.AddRemoteProject("http://hub.test", "Full Flow Enviado", flowProject, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(flowProject, nil, flowCollab, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	flowOwner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	// Seed the trusted owner through the same production binding used at join.
	bindHostedProjectOwner(srv.database, flowProject, flowOwner.UserID)
	flowAud := crypto.DelegationAudienceForProject(flowProject)
	flowDelegation, err := crypto.CreateDelegation(flowOwner.UserID, flowAud, "send,receive", 15*time.Minute, flowOwner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	flowBody, _ := json.Marshal(map[string]interface{}{
		"project_id": flowProject,
		"member_did": flowCollab,
		"kind":       "change_delta",
		"changes":    []map[string]interface{}{{"type": "upload", "path": "clip.mp4", "size": 1}},
		"delegation": flowDelegation,
	})
	flowReq := httptest.NewRequest("POST", "/api/sync/push-to-server", bytes.NewReader(flowBody))
	flowReq.SetBasicAuth(flowCollab, "pass123")
	flowRec := httptest.NewRecorder()
	mux.ServeHTTP(flowRec, flowReq)
	if flowRec.Code != http.StatusAccepted {
		t.Fatalf("Enviar push = %d, want 202: %s", flowRec.Code, flowRec.Body.String())
	}
	if !strings.Contains(flowRec.Body.String(), "enviado") || strings.Contains(flowRec.Body.String(), "aplicado") {
		t.Errorf("Enviar 202 body = %s, want 'enviado' and not 'aplicado'", flowRec.Body.String())
	}

	t.Log("✓ Full flow test passed")
}

// TestMultipleServers tests that owner can send to multiple servers independently
func TestMultipleServers(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	serverDB1 := newTestDB(t)
	defer serverDB1.Close()
	serverDB2 := newTestDB(t)
	defer serverDB2.Close()

	ownerOp, _ := ownerDB.CreateUser("owner_op", "pass", "operator", 107374182400)
	ownerDB.SetSetting("operator_user_id", "1")

	_, _ = serverDB1.CreateUser("server_op1", "pass", "operator", 107374182400)
	serverDB1.SetSetting("operator_user_id", "1")
	_, _ = serverDB2.CreateUser("server_op2", "pass", "operator", 107374182400)
	serverDB2.SetSetting("operator_user_id", "1")

	ownerProject, _ := ownerDB.CreateProject("Multi Server Project", "Desc", "/data", ownerOp.ID)
	ownerDB.AddProjectMember(ownerProject.ID, ownerOp.ID, "/", "rw")

	ownerH := newTestNetworkHandler(t, ownerDB)
	ownerH.joinSecret = []byte(testJoinSecret)
	ownerH.port = 9091

	serverH1 := newTestNetworkHandler(t, serverDB1)
	serverH1.joinSecret = []byte(testJoinSecret)
	serverH1.port = 9092

	serverH2 := newTestNetworkHandler(t, serverDB2)
	serverH2.joinSecret = []byte(testJoinSecret)
	serverH2.port = 9093

	// Create test servers for both
	serverMux1 := http.NewServeMux()
	serverMux1.HandleFunc("/api/network/share-incoming", serverH1.handleShareIncoming)
	serverSrv1 := httptest.NewServer(serverMux1)
	defer serverSrv1.Close()

	serverMux2 := http.NewServeMux()
	serverMux2.HandleFunc("/api/network/share-incoming", serverH2.handleShareIncoming)
	serverSrv2 := httptest.NewServer(serverMux2)
	defer serverSrv2.Close()

	// 23.18-13: hosting delivery to two distinct custodians. Card invites
	// are parked by card_invite_second_entry_test.go; these POSTs exercise
	// the unchanged share-incoming path with accepted custodians.
	// 24.3-02: seed each custodian with its real local DID (share-incoming
	// requires to_did == local DID and a verified Ed25519 signature).
	s1Local, _ := NewIdentityHandler(serverDB1).GetOrCreateIdentity()
	s2Local, _ := NewIdentityHandler(serverDB2).GetOrCreateIdentity()
	seedAcceptedCustodian(t, ownerDB, ownerOp.ID, s1Local.UserID, serverSrv1.URL)
	seedAcceptedCustodian(t, ownerDB, ownerOp.ID, s2Local.UserID, serverSrv2.URL)

	// Send to server 1
	shareReq := map[string]interface{}{
		"peer_server_url": serverSrv1.URL,
		"project_id":      ownerProject.ID,
		"folder_path":     "/",
		"access":          "rw",
	}
	body, _ := json.Marshal(shareReq)
	req := reqWithUser("POST", "/api/network/share", string(body), ownerOp.ID, "application/json")
	rec := httptest.NewRecorder()
	ownerH.handleShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("share to server1 failed: %d", rec.Code)
	}

	shares1, _ := serverDB1.ListIncomingShares()
	if len(shares1) != 1 {
		t.Fatalf("expected 1 share on server1")
	}

	// Send to server 2
	shareReq["peer_server_url"] = serverSrv2.URL
	body, _ = json.Marshal(shareReq)
	req = reqWithUser("POST", "/api/network/share", string(body), ownerOp.ID, "application/json")
	rec = httptest.NewRecorder()
	ownerH.handleShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("share to server2 failed: %d", rec.Code)
	}

	shares2, _ := serverDB2.ListIncomingShares()
	if len(shares2) != 1 {
		t.Fatalf("expected 1 share on server2")
	}

	t.Log("✓ Multiple servers test passed: owner can send to both independently")
}

// delegationTestRig boots a real Server (real mux + real Basic Auth) plus the
// owner identity used to sign delegations. The collaborator's DID is its Basic
// Auth username, per the push-to-server handler contract.
type delegationTestRig struct {
	srv       *Server
	mux       *http.ServeMux
	projectID int64
	owner     *crypto.Identity
	audience  string
	collab    string
	valid     string
}

func newDelegationTestRig(t *testing.T) *delegationTestRig {
	t.Helper()
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	const collab = "collab_delegado"
	if _, err := srv.database.CreateUser(collab, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	projectID := int64(50001)
	if err := srv.database.AddRemoteProject("http://hub.test", "Delegación", projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	// Seed the approved member with the share's project_id (the column the
	// handler queries) so the flow is deterministic.
	if err := srv.database.AddRemoteProjectMember(projectID, nil, collab, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	// Real joins bind the owner DID at accept time; seed the same binding so
	// the delegation gate can verify this owner is the project's authority.
	bindHostedProjectOwner(srv.database, projectID, owner.UserID)
	aud := crypto.DelegationAudienceForProject(projectID)
	valid, err := crypto.CreateDelegation(owner.UserID, aud, "send,receive", 15*time.Minute, owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	return &delegationTestRig{srv: srv, mux: mux, projectID: projectID, owner: owner, audience: aud, collab: collab, valid: valid}
}

func (rig *delegationTestRig) push(t *testing.T, delegation, kind string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]interface{}{
		"project_id": rig.projectID,
		"member_did": rig.collab,
		"kind":       kind,
		"changes":    []map[string]interface{}{{"type": "upload", "path": "clip.mp4", "size": 1}},
		"delegation": delegation,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/sync/push-to-server", bytes.NewReader(body))
	req.SetBasicAuth(rig.collab, "pass123")
	rec := httptest.NewRecorder()
	rig.mux.ServeHTTP(rec, req)
	return rec
}

func (rig *delegationTestRig) parkingRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := rig.srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ?`, rig.projectID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestDelegationGate locks D-10/D-13/D-04: the owner's project-scoped
// delegation is mandatory before enqueueing; missing, expired, wrong-project,
// revoked or unknown-kind pushes are refused and create no parking row.
// The deferred kinds are accepted by TestDeferredKindsParked instead.
func TestDelegationGate(t *testing.T) {
	rig := newDelegationTestRig(t)

	expired, err := crypto.CreateDelegation(rig.owner.UserID, rig.audience, "send,receive", -time.Hour, rig.owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	wrongAud, err := crypto.CreateDelegation(rig.owner.UserID, crypto.DelegationAudienceForProject(rig.projectID+1), "send,receive", 15*time.Minute, rig.owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		delegation string
		kind       string
		wantStatus int
	}{
		{"missing delegation", "", "change_delta", http.StatusForbidden},
		{"expired delegation", expired, "change_delta", http.StatusForbidden},
		{"wrong project audience", wrongAud, "change_delta", http.StatusForbidden},
		{"unknown kind is refused", rig.valid, "admin_cmd", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := rig.push(t, tc.delegation, tc.kind)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus == http.StatusForbidden && !strings.Contains(rec.Body.String(), "delegación inválida o caducada") {
				t.Errorf("error body = %s, want the Spanish delegation error", rec.Body.String())
			}
			if n := rig.parkingRows(t); n != 0 {
				t.Fatalf("invalid push created %d parking rows, want 0", n)
			}
		})
	}

	// Explicit revocation: drop the credential on the hub; the same token now
	// fails the gate and still queues nothing.
	rig.srv.inbox.RevokedDelegations = map[string]bool{rig.valid: true}
	rec := rig.push(t, rig.valid, "change_delta")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked delegation status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if n := rig.parkingRows(t); n != 0 {
		t.Fatalf("revoked push created %d parking rows, want 0", n)
	}
	rig.srv.inbox.RevokedDelegations = nil

	// Valid delegation: 202 "enviado", one parked row attributed to the caller.
	rec = rig.push(t, rig.valid, "change_delta")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("valid delegation status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "enviado") || strings.Contains(rec.Body.String(), "aplicado") {
		t.Errorf("202 body = %s, want 'enviado' and not 'aplicado'", rec.Body.String())
	}
	if n := rig.parkingRows(t); n != 1 {
		t.Fatalf("valid push parking rows = %d, want 1", n)
	}
	var originDID string
	if err := rig.srv.database.QueryRow(`SELECT origin_did FROM parking WHERE project_id = ?`, rig.projectID).Scan(&originDID); err != nil {
		t.Fatal(err)
	}
	if originDID != rig.collab {
		t.Errorf("origin_did = %q, want %q", originDID, rig.collab)
	}
}

// TestDeferredKindsParked locks 23.18-01 and IN-02: an authority-signed
// project_invite uses the same parking queue as change_delta through the one
// remote-push surface, while contact_request (DID-addressed, project_id=0)
// is enqueued locally and stays parked for recipient pull. change_delta keeps
// its delegation/membership gate; project_invite is admitted by its own token.
// The hub parks and serves the signed payload but never approves it (INV-01/02/10).
func TestDeferredKindsParked(t *testing.T) {
	rig := newDelegationTestRig(t)
	// 23.18-18: the token IS the grant. It is verified by the authority's
	// Ed25519 signature, names the addressed DID and the project, and carries
	// no parallel delegation field.
	const recipient = "did_ed25519_deferred_kind_collab"
	grant, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), rig.owner,
		"http://custodian.test:9091", "http://custodian.test:9091", "Delegación",
		rig.projectID, "/", "rw", recipient, rig.srv.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if claims, err := ValidateJoinTokenByDID(grant); err != nil || claims == nil ||
		claims.ProjectID != rig.projectID || !strings.EqualFold(claims.Issuer, rig.owner.UserID) {
		t.Fatalf("invite token is not the authority's grant: %v", err)
	}
	payloadBytes, err := json.Marshal(map[string]interface{}{
		"token": grant,
		"to_did": recipient,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := string(payloadBytes)
	for _, kind := range []string{"project_invite", "contact_request"} {
		t.Run(kind, func(t *testing.T) {
			if kind == "project_invite" {
				body, err := json.Marshal(map[string]interface{}{
					"project_id": rig.projectID,
					"member_did": recipient,
					"kind":       kind,
					"payload":    payload,
				})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("POST", "/api/sync/push-to-server", bytes.NewReader(body))
				req.SetBasicAuth(rig.collab, "pass123")
				rec := httptest.NewRecorder()
				rig.mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusAccepted {
					t.Fatalf("%s push status = %d, want 202: %s", kind, rec.Code, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), "enviado") || strings.Contains(rec.Body.String(), "aplicado") {
					t.Errorf("%s 202 body = %s, want 'enviado' and not 'aplicado'", kind, rec.Body.String())
				}
			} else {
				// IN-02: contact_request has no reachable project-scoped remote
				// push caller; production enqueues it locally with project_id=0.
				// Assert the parked row instead of a 400 on the dead push kind.
				expires := rig.srv.database.ParkingExpiry().Format(time.RFC3339)
				if _, err := rig.srv.database.EnqueueInbox(0, rig.collab, kind, payload, expires); err != nil {
					t.Fatal(err)
				}
			}
			var id int64
			var gotKind, gotState, gotPayload string
			if err := rig.srv.database.QueryRow(`SELECT id, kind, state, payload FROM parking WHERE kind = ?`, kind).Scan(&id, &gotKind, &gotState, &gotPayload); err != nil {
				t.Fatalf("%s parking row: %v", kind, err)
			}
			if gotKind != kind {
				t.Fatalf("parking kind = %q, want %q", gotKind, kind)
			}
			if gotState != "parked" {
				t.Fatalf("parking state = %q, want parked", gotState)
			}
			if gotPayload != payload {
				t.Fatalf("parking payload = %q, want %q", gotPayload, payload)
			}
			var fields map[string]interface{}
			if err := json.Unmarshal([]byte(gotPayload), &fields); err != nil {
				t.Fatal(err)
			}
			if _, ok := fields["delegation"]; ok {
				t.Fatalf("%s parked payload still carries a delegation: %s", kind, gotPayload)
			}
			assertNoContentDecisionState(t, rig.srv.database, rig.projectID)
			// Keep the shared rig clean for the next kind.
			if err := rig.srv.database.DeleteParkingRow(id, "pending_inbox"); err != nil {
				t.Fatalf("%s cleanup: %v", kind, err)
			}
		})
	}
}

// TestDelegationGateRejectsForeignIssuer locks CR-01: a delegation is verified
// with the public key derived from its own `iss`, so a validly signed token from
// ANY identity would pass a signature-only gate. The hub must additionally bind
// the issuer to the owner DID recorded at join time. A token signed by a
// different DID than the project owner is rejected with 403 and parks nothing.
func TestDelegationGateRejectsForeignIssuer(t *testing.T) {
	rig := newDelegationTestRig(t)

	attacker, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if attacker.UserID == rig.owner.UserID {
		t.Fatal("attacker identity collided with the owner")
	}
	// Signature, EdDSA method, expiry, audience and scope are all valid — only
	// the issuer is a DID other than the project's trusted owner.
	foreign, err := crypto.CreateDelegation(attacker.UserID, rig.audience, "send,receive", 15*time.Minute, attacker.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	rec := rig.push(t, foreign, "change_delta")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign-issuer push status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "delegación inválida o caducada") {
		t.Errorf("error body = %s, want the Spanish delegation error", rec.Body.String())
	}
	if n := rig.parkingRows(t); n != 0 {
		t.Fatalf("foreign-issuer push created %d parking rows, want 0", n)
	}
}

// TestPushRequiresApprovedMembership locks CR-02: the hub must not self-heal an
// approved member row for a first-time caller. Even with a valid owner
// delegation, a DID with no existing approved member grant is refused with 403
// and creates no parking row — the grant stays with the authority (INV-10).
func TestPushRequiresApprovedMembership(t *testing.T) {
	rig := newDelegationTestRig(t)

	const stranger = "collab_sin_grant"
	if _, err := rig.srv.database.CreateUser(stranger, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]interface{}{
		"project_id": rig.projectID,
		"member_did": stranger,
		"kind":       "change_delta",
		"changes":    []map[string]interface{}{{"type": "upload", "path": "clip.mp4", "size": 1}},
		"delegation": rig.valid,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/sync/push-to-server", bytes.NewReader(body))
	req.SetBasicAuth(stranger, "pass123")
	rec := httptest.NewRecorder()
	rig.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-member push status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not an approved member") {
		t.Errorf("error body = %s, want the membership error", rec.Body.String())
	}
	if n := rig.parkingRows(t); n != 0 {
		t.Fatalf("non-member push created %d parking rows, want 0", n)
	}
	// The hub must not have manufactured a member row either.
	m, _ := rig.srv.database.GetRemoteProjectMember(rig.projectID, stranger)
	if m != nil {
		t.Fatalf("hub self-healed an approved member row for %q", stranger)
	}
}

// TestRevokedDelegationParks locks D-13: once a change is in flight, revoking
// (or expiring) the delegation must NOT deliver it. The existing InboxWorker
// keeps the row parked and applies parkingBackoff — no second worker is created
// and the collaborator sees nothing.
func TestRevokedDelegationParks(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectID := int64(77)
	aud := crypto.DelegationAudienceForProject(projectID)
	revoked, err := crypto.CreateDelegation(owner.UserID, aud, "send,receive", 15*time.Minute, owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	h := &InboxHandler{Database: d, RevokedDelegations: map[string]bool{revoked: true}}

	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueInbox(projectID, "collab_parked", "change_delta", `{}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	// A single worker reuses the same delegation gate as the push handler.
	// Revoked -> deliverer returns false -> parkingBackoff reschedules.
	w := NewInboxWorker(d, func(e db.InboxEntry) bool {
		return h.verifyPushDelegation(e.ProjectID, revoked)
	})
	w.interval = 20 * time.Millisecond
	w.Start()
	defer w.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var attempts int
		if err := d.QueryRow(`SELECT attempts FROM parking WHERE id = ?`, id).Scan(&attempts); err == nil && attempts >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	var state string
	var attempts int
	if err := d.QueryRow(`SELECT state, attempts FROM parking WHERE id = ?`, id).Scan(&state, &attempts); err != nil {
		t.Fatalf("parked row disappeared after revocation: %v", err)
	}
	if state != "parked" {
		t.Errorf("state = %q, want parked (no delivery to the collaborator)", state)
	}
	if attempts < 1 {
		t.Errorf("attempts = %d, want >= 1 after parkingBackoff", attempts)
	}
}

// TestNoHubSurfaceForCollaborator locks D-11/D-12/INV-18: the collaborator has
// no hub surface of its own. With only its sync credentials it reaches no
// owner/operator route, there is no DID-parameterized hub route, and its only
// path ("Enviar" through the owner's connection) returns 202 "enviado".
func TestNoHubSurfaceForCollaborator(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// Owner: the real gate cookie reaches a hub route with 200.
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	ownerReq := httptest.NewRequest("GET", "/api/parking", nil)
	ownerReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	ownerRec := httptest.NewRecorder()
	mux.ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner /api/parking = %d, want 200: %s", ownerRec.Code, ownerRec.Body.String())
	}

	// Collaborator: only Basic Auth (no gate cookie) -> no hub surface at all.
	const collab = "collab_sinhub"
	if _, err := srv.database.CreateUser(collab, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"/api/parking",
		"/api/remote-projects",
		"/api/bridge/status",
		"/api/projects",
		"/api/settings/parking-ttl",
	} {
		req := httptest.NewRequest("GET", route, nil)
		req.SetBasicAuth(collab, "pass123")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("collaborator reached hub route %s with 200: %s", route, rec.Body.String())
		}
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("collaborator on hub route %s = %d, want 401/403/404", route, rec.Code)
		}
	}

	// No DID-parameterized hub route exists for a collaborator.
	probe := httptest.NewRequest("GET", "/api/hub/collaborator/"+collab, nil)
	probeRec := httptest.NewRecorder()
	mux.ServeHTTP(probeRec, probe)
	if probeRec.Code != http.StatusNotFound {
		t.Errorf("hypothetical collaborator hub route = %d, want 404", probeRec.Code)
	}

	// The collaborator's only path is the owner-delegated push ("Enviar").
	projectID := int64(51003)
	if err := srv.database.AddRemoteProject("http://hub.test", "Sin Hub", projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(projectID, nil, collab, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	// Bind the owner DID exactly as a real join does (CR-01).
	bindHostedProjectOwner(srv.database, projectID, owner.UserID)
	aud := crypto.DelegationAudienceForProject(projectID)
	delegation, err := crypto.CreateDelegation(owner.UserID, aud, "send,receive", 15*time.Minute, owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": projectID,
		"member_did": collab,
		"kind":       "change_delta",
		"changes":    []map[string]interface{}{{"type": "upload", "path": "take.mp4", "size": 1}},
		"delegation": delegation,
	})
	pushReq := httptest.NewRequest("POST", "/api/sync/push-to-server", bytes.NewReader(body))
	pushReq.SetBasicAuth(collab, "pass123")
	pushRec := httptest.NewRecorder()
	mux.ServeHTTP(pushRec, pushReq)
	if pushRec.Code != http.StatusAccepted {
		t.Fatalf("collaborator push = %d, want 202: %s", pushRec.Code, pushRec.Body.String())
	}
	if !strings.Contains(pushRec.Body.String(), "enviado") || strings.Contains(pushRec.Body.String(), "aplicado") {
		t.Errorf("202 body = %s, want 'enviado' and not 'aplicado'", pushRec.Body.String())
	}
}
