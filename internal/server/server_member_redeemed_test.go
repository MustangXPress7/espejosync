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

// Bug 6 (fase 24.3, server-hosted + token redemption): a collaborator who
// canjea an authority-signed invitation token in a server-hosted project must
// become a member automatically — recorded as a person and as a member with
// the signed scope — without a second invitation, a manual "incluir contacto"
// trigger, or any later confirmation. Reuses the existing member primitives;
// `approved` is member status, NOT a change state (INV-01/04 untouched); no
// new credential; `parked` is unchanged.
//
// Real mux + real gate cookie + production token mint; no direct handler call.

func TestServerHostedTokenRedemptionRegistersMember(t *testing.T) {
	const joinSecret = "authority-join-secret"

	// --- custodian server node (server mode, hosts project) ---
	cust := bootReadinessServer(t)
	if err := cust.database.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	custOp, err := cust.database.CreateUser("cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := cust.database.SetSetting("operator_user_id", strconv.FormatInt(custOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewIdentityHandler(cust.database).GetOrCreateIdentity(); err != nil {
		t.Fatalf("custodian identity: %v", err)
	}
	custMux := http.NewServeMux()
	if err := cust.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custSrv := httptest.NewServer(custMux)
	defer custSrv.Close()

	// --- authority node (offline at redemption) ---
	auth := bootReadinessServer(t)
	authUser, err := auth.database.CreateUser("authority", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.database.SetSetting("operator_user_id", strconv.FormatInt(authUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	authIdent, err := NewIdentityHandler(auth.database).GetOrCreateIdentity()
	if err != nil || authIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}

	// project on both nodes, same id; hosted on custodian.
	authProj, err := auth.database.CreateProject("bug6hosted", "", t.TempDir(), authUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cust.database.CreateProject("bug6hosted", "", t.TempDir(), custOp.ID); err != nil {
		t.Fatal(err)
	}
	projectID := authProj.ID
	if _, err := cust.database.Exec(`UPDATE projects SET id=? WHERE name=?`, projectID, "bug6hosted"); err != nil {
		t.Fatal(err)
	}
	if err := cust.database.AddRemoteProject(custSrv.URL, "bug6hosted", projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(cust.database, projectID, authIdent.UserID)
	if err := auth.database.AddRemoteProject(custSrv.URL, "bug6hosted", projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}

	// --- collaborator node ---
	collab := bootReadinessServer(t)
	collabUser, err := collab.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetSetting("operator_user_id", strconv.FormatInt(collabUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabIdent, err := NewIdentityHandler(collab.database).GetOrCreateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collaborator identity: %v", err)
	}
	collabMux := http.NewServeMux()
	if err := collab.registerRoutes(collabMux); err != nil {
		t.Fatal(err)
	}
	collabCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// authority mints authority-signed grant for collaborator DID (custodian server-hosted).
	const authorityURL = "http://127.0.0.1:1" // dead authority
	token, _, _, _, hosted, err := mintInviteForProject(auth.database, []byte(joinSecret), authIdent,
		authorityURL, "bug6hosted", projectID, "/", "rw", collabIdent.UserID,
		time.Now().Add(time.Hour), "", 0, "")
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if !hosted {
		t.Fatal("expected server-hosted project")
	}
	if claims, verr := ValidateJoinTokenByDID(token); verr != nil || claims == nil {
		t.Fatalf("token invalid: %v", verr)
	}

	// custodian has no collaborator member before redemption.
	assertCount(t, cust.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=?`, 0, projectID, collabIdent.UserID)

	// collaborator canjea token.
	share, err := collab.database.CreateIncomingShare(token, "Autoridad", authorityURL,
		projectID, "bug6hosted", "/", "rw", time.Now().Add(time.Hour), "", 0, authIdent.UserID)
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, _ := json.Marshal(map[string]interface{}{"share_id": share.ID, "local_path": mustAcceptDir(t, "bug6-copy")})
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptReq = withUserID(acceptReq, collabUser.ID)
	acceptReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: collabCookie})
	acceptRec := httptest.NewRecorder()
	collabMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("shares/accept = %d body=%s", acceptRec.Code, acceptRec.Body.String())
	}

	// collaborator is a member on its own node: approved remote member + project member.
	assertCount(t, collab.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=? AND role='collaborator' AND status='approved'`, 1, projectID, collabIdent.UserID)
	assertCount(t, collab.database, `SELECT COUNT(*) FROM project_members WHERE project_id=? AND user_id=? AND access='rw'`, 1, projectID, collabUser.ID)

	// person registered + verified (INV-09).
	contact, err := collab.database.GetContactByDID(collabUser.ID, collabIdent.UserID)
	if err != nil || contact == nil {
		t.Fatalf("collaborator person not registered: %v", err)
	}

	// `approved` is member status, NOT a change state; no applied change (INV-01/04).
	assertCount(t, collab.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='applied'`, 0, projectID)

	// no second invitation generated.
	assertCount(t, collab.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='project_invite'`, 0, projectID)

	// GET /api/projects/members on the redeeming node lists the collaborator.
	mreq, _ := http.NewRequest(http.MethodGet, "/api/projects/members?project_id="+strconv.FormatInt(projectID, 10), nil)
	mreq.AddCookie(&http.Cookie{Name: gateCookieName, Value: collabCookie})
	mrec := httptest.NewRecorder()
	collabMux.ServeHTTP(mrec, mreq)
	if mrec.Code != http.StatusOK {
		t.Fatalf("GET members = %d body=%s", mrec.Code, mrec.Body.String())
	}
	var members []struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.Unmarshal(mrec.Body.Bytes(), &members); err != nil {
		t.Fatalf("members json: %v (%s)", err, mrec.Body.String())
	}
	found := false
	for _, m := range members {
		if m.UserID == collabUser.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("collaborator not listed as member: %s", mrec.Body.String())
	}
}

func assertCount(t *testing.T, d *db.Database, query string, want int, args ...interface{}) {
	t.Helper()
	var n int
	if err := d.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	if n != want {
		t.Fatalf("query %q = %d, want %d (args %v)", query, n, want, args)
	}
}

func TestServerHostedTokenPushReachesServer(t *testing.T) {
	const joinSecret = "wave0-authority-join-secret"
	const projectName = "244Wave0TokenPush"
	const pushedPath = "wave0-token.txt"
	const pushedContent = "authority token member + parked delivery"

	// --- CUSTODIO: server-mode custodian hosting one project; no local
	// `projects` row for projectID, only a live `remote_projects` row. ---
	cust := bootReadinessServer(t)
	if err := cust.database.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	custOp, err := cust.database.CreateUser("wave0_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := cust.database.SetSetting("operator_user_id", strconv.FormatInt(custOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	custIdent, err := NewIdentityHandler(cust.database).GetOrCreateIdentity()
	if err != nil || custIdent == nil {
		t.Fatalf("custodian identity: %v", err)
	}
	custMux := http.NewServeMux()
	if err := cust.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custSrv := httptest.NewServer(custMux)
	defer custSrv.Close()

	// --- AUTORIDAD offline: real production invitation mint; no live authority. ---
	auth := bootReadinessServer(t)
	authUser, err := auth.database.CreateUser("wave0_authority", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.database.SetSetting("operator_user_id", strconv.FormatInt(authUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	authIdent, err := NewIdentityHandler(auth.database).GetOrCreateIdentity()
	if err != nil || authIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}

	// --- COLABORADOR: real identity; verified mutual connection; token redemption. ---
	collab := bootReadinessServer(t)
	collabUser, err := collab.database.CreateUser("wave0_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetSetting("operator_user_id", strconv.FormatInt(collabUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabIdent, err := NewIdentityHandler(collab.database).GetOrCreateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collaborator identity: %v", err)
	}
	collabMux := http.NewServeMux()
	if err := collab.registerRoutes(collabMux); err != nil {
		t.Fatal(err)
	}
	collabCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	authProj, err := auth.database.CreateProject(projectName, "", t.TempDir(), authUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	projectID := authProj.ID

	if _, perr := cust.database.GetProjectByID(projectID); perr == nil {
		t.Fatalf("projects row for projectID=%d exists; want server-hosted remote_projects-only", projectID)
	}

	// The production mint reads a live hosting row pointing at a DISTINCT
	// custodian, never back at the offline authority. The same hosted copy is
	// present on the custodian; no second server invitation is created.
	if err := auth.database.AddRemoteProject(custSrv.URL, projectName, projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := cust.database.AddRemoteProject(custSrv.URL, projectName, projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	custRP, err := cust.database.GetRemoteProjectByProjectID(projectID)
	if err != nil || custRP == nil {
		t.Fatalf("custodian remote project: %v", err)
	}
	if custRP.RevokedAt != nil || custRP.ServerURL != custSrv.URL {
		t.Fatalf("custodian remote_projects server_url=%q revoked=%v, want live %q", custRP.ServerURL, custRP.RevokedAt != nil, custSrv.URL)
	}
	canonicalDir := t.TempDir()
	if err := cust.database.UpdateRemoteProjectLocalPath(int64(custRP.ID), canonicalDir); err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(cust.database, projectID, authIdent.UserID)

	verifyContact := func(s *Server, localUserID int64, did string) {
		t.Helper()
		if _, err := s.database.UpsertContactByDID(localUserID, did, "", "", ""); err != nil {
			t.Fatalf("UpsertContactByDID(%q): %v", did, err)
		}
		if err := s.database.MarkContactVerified(localUserID, did); err != nil {
			t.Fatalf("MarkContactVerified(%q): %v", did, err)
		}
		contact, err := s.database.GetContactByDID(localUserID, did)
		if err != nil || contact == nil {
			t.Fatalf("GetContactByDID(%q): %v", did, err)
		}
		if contact.VerifiedAt == "" {
			t.Fatalf("contact %q verified_at is empty", did)
		}
	}

	// Mutual verified contact on both sides; authority-side verification too.
	verifyContact(cust, custOp.ID, collabIdent.UserID)
	verifyContact(cust, custOp.ID, authIdent.UserID)
	verifyContact(collab, collabUser.ID, custIdent.UserID)
	verifyContact(collab, collabUser.ID, authIdent.UserID)
	verifyContact(auth, authUser.ID, collabIdent.UserID)
	verifyContact(auth, authUser.ID, custIdent.UserID)

	// Requirements for `mintInviteForProject` `hosted=true`.
	if rp, err := auth.database.GetRemoteProjectByProjectID(projectID); err != nil || rp == nil || rp.RevokedAt != nil {
		t.Fatalf("hosted remote_projects precondition: rp=%+v err=%v", rp, err)
	}
	ownerDID, err := cust.database.GetHostedProjectOwnerDID(projectID)
	if err != nil || ownerDID != authIdent.UserID {
		t.Fatalf("hosted_owner_did = %q err=%v, want authority %q", ownerDID, err, authIdent.UserID)
	}

	const authorityURL = "http://127.0.0.1:1" // dead authority, distinct from custSrv.URL
	if strings.EqualFold(strings.TrimSuffix(authorityURL, "/"), strings.TrimSuffix(custSrv.URL, "/")) {
		t.Fatalf("authorityURL %q must not equal remote_projects.ServerURL %q", authorityURL, custSrv.URL)
	}
	token, _, _, _, hosted, err := mintInviteForProject(
		auth.database,
		[]byte(joinSecret),
		authIdent,
		authorityURL,
		projectName,
		projectID,
		"/",
		"rw",
		collabIdent.UserID,
		time.Now().Add(time.Hour).UTC(),
		"", 0, "",
	)
	if err != nil {
		t.Fatalf("mintInviteForProject: %v", err)
	}
	if !hosted {
		t.Fatal("mintInviteForProject hosted = false, want true")
	}
	if claims, verr := ValidateJoinTokenGrant(token, collabIdent.UserID, projectID); verr != nil || claims == nil {
		t.Fatalf("production token invalid: %v", verr)
	} else {
		if !strings.EqualFold(strings.TrimSpace(claims.Issuer), strings.TrimSpace(ownerDID)) {
			t.Fatalf("token issuer %q != GetHostedProjectOwnerDID %q", claims.Issuer, ownerDID)
		}
		if !strings.EqualFold(normalizeInviteDID(claims.Audience), normalizeInviteDID(collabIdent.UserID)) {
			t.Fatalf("token audience %q != collaborator %q", claims.Audience, collabIdent.UserID)
		}
		if claims.ProjectID != projectID || claims.Access != "rw" {
			t.Fatalf("token scope project=%d access=%q, want project=%d rw", claims.ProjectID, claims.Access, projectID)
		}
	}

	// Redeem the SAME authority-signed token on the collaborator through the
	// real gate middleware + mux. No second invitation; no seeded membership.
	share, err := collab.database.CreateIncomingShare(
		token, "Autoridad", authorityURL, projectID, projectName, "/", "rw",
		time.Now().Add(time.Hour), "", 0, authIdent.UserID,
	)
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "wave0-copy"),
	})
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptReq = withUserID(acceptReq, collabUser.ID)
	acceptReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: collabCookie})
	acceptRec := httptest.NewRecorder()
	collabMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("POST /api/network/shares/accept = %d body=%s", acceptRec.Code, acceptRec.Body.String())
	}

	// Retrieve, never invent, the persisted authority grant. `setReadAuth`
	// would attach exactly this token first; no machine/parallel credential.
	rp, err := collab.database.GetRemoteProject(custSrv.URL, projectID)
	if err != nil || rp == nil {
		t.Fatalf("redeemed remote project on collaborator: rp=%+v err=%v", rp, err)
	}
	persistedToken, err := collab.database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(persistedToken) == "" {
		t.Fatal("SetRemoteProjectInviteToken path did not persist the authority token")
	}
	if persistedToken != token {
		t.Fatal("persisted invite token differs from production minted token")
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='project_invite'`, 0, projectID)

	// Before any member evidence, a valid local remote_projects row alone is
	// not a grant. This separate remote-only caller remains `hosted-non-member`.
	remoteOnlyUser, err := cust.database.CreateUser("wave0_remote_only", "pass123", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	var parkedCountBeforeRejected int
	if err := cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=?`, projectID).Scan(&parkedCountBeforeRejected); err != nil {
		t.Fatal(err)
	}
	statusRejected, bodyRejected := hostedPush(t, custMux, "wave0_remote_only", "pass123", "", projectID, "remote-only.txt", "no")
	if statusRejected != http.StatusForbidden {
		t.Fatalf("remote_projects-only non-member push = %d, want 403; body=%s", statusRejected, bodyRejected)
	}
	if !strings.Contains(bodyRejected, "access denied") {
		t.Fatalf("non-member body %s, want access denied", bodyRejected)
	}
	var parkedCountAfterRejected int
	if err := cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=?`, projectID).Scan(&parkedCountAfterRejected); err != nil {
		t.Fatal(err)
	}
	if parkedCountAfterRejected != parkedCountBeforeRejected {
		t.Fatalf("non-member created parking: before=%d after=%d", parkedCountBeforeRejected, parkedCountAfterRejected)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM project_members WHERE project_id=? AND user_id=?`, 0, projectID, remoteOnlyUser.ID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=?`, 0, projectID, remoteOnlyUser.Username)

	// Real token-first push through real `readTokenAuth` + `syncAuth` mux.
	// Bearer is the persisted authority grant; no second credential.
	status, pushBody := hostedPush(t, custMux, "", "", persistedToken, projectID, pushedPath, pushedContent)
	if status < 200 || status >= 300 {
		// `hosted-non-member`, `access denied`, `403`, or no `parking` is the
		// pre-fix reproduction; later phases make this contract green.
		var parkedAfterFailure int
		_ = cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=?`, projectID).Scan(&parkedAfterFailure)
		t.Fatalf("POST /api/sync/push status=%d body=%s parking=%d; reproduce hosted-non-member / access denied / 403; want parked+EnqueueBridgePush", status, pushBody, parkedAfterFailure)
	}
	if strings.Contains(pushBody, "hosted-non-member") || strings.Contains(pushBody, "access denied") {
		t.Fatalf("push body contains rejection %s", pushBody)
	}
	if strings.Contains(pushBody, "applied") || strings.Contains(pushBody, "approved") {
		t.Fatalf("push emitted applied/approved instead of parked-only: %s", pushBody)
	}
	var pushResp struct {
		Message   string  `json:"message"`
		Count     int     `json:"count"`
		Skipped   int     `json:"skipped"`
		ChangeIDs []int64 `json:"change_ids"`
	}
	if err := json.Unmarshal([]byte(pushBody), &pushResp); err != nil {
		t.Fatalf("push response json: %v (%s)", err, pushBody)
	}
	if pushResp.Count != 1 {
		t.Fatalf("push count=%d, want 1; body=%s", pushResp.Count, pushBody)
	}
	if len(pushResp.ChangeIDs) != 1 {
		t.Fatalf("change_ids=%v, want one change; body=%s", pushResp.ChangeIDs, pushBody)
	}

	persistedTokenAfterPush, err := collab.database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if persistedTokenAfterPush != persistedToken || strings.TrimSpace(persistedTokenAfterPush) == "" {
		t.Fatalf("token dropped/changed after push: before len=%d after len=%d", len(persistedToken), len(persistedTokenAfterPush))
	}

	// CUSTODIO parked + real member keyed projectID + normalized DID.
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND source='pending_changes' AND state='parked'`, 1, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND source='pending_changes' AND state='applied'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='parked'`, 2, projectID) // pending_changes + bridge_queues
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='applied'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='approved'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='project_invite'`, 0, projectID)

	// `EnqueueBridgePush`: one existing parking row, not a parallel queue.
	assertCount(t, cust.database, `
		SELECT COUNT(*) FROM parking
		WHERE project_id=? AND source='bridge_queues' AND direction='to_authority'
		  AND kind='change' AND state='parked'`, 1, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND source='bridge_queues' AND state='applied'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND source='bridge_queues' AND state='approved'`, 0, projectID)

	assertCount(t, cust.database, `SELECT COUNT(*) FROM project_members WHERE project_id=? AND access='rw'`, 1, projectID)
	var machineMemberID int64
	var machineUsername string
	if err := cust.database.QueryRow(`
		SELECT pm.user_id, u.username
		FROM project_members pm JOIN users u ON u.id=pm.user_id
		WHERE pm.project_id=? AND pm.access='rw' AND u.username LIKE 'collab_%'
		LIMIT 1`, projectID).Scan(&machineMemberID, &machineUsername); err != nil {
		t.Fatalf("real machine member keyed projectID: %v", err)
	}
	if machineMemberID == 0 || !strings.HasPrefix(machineUsername, "collab_") {
		t.Fatalf("machine member = id %d username %q, want real collaborator", machineMemberID, machineUsername)
	}

	canonicalDID := strings.TrimSpace(collabIdent.UserID)
	if !db.IsDIDShape(canonicalDID) || !strings.HasPrefix(canonicalDID, "did:ed25519:") {
		t.Fatalf("collaborator DID %q is not canonical did:ed25519", canonicalDID)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=? AND role='collaborator' AND status='approved'`, 1, projectID, canonicalDID)
	// `approved` means member status, never change state; no `approved_by_custodian`.
	assertCount(t, cust.database, `SELECT COUNT(*) FROM pragma_table_info('remote_project_members') WHERE name='approved_by_custodian'`, 0)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM pragma_table_info('parking') WHERE name='approved_by_custodian'`, 0)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM pragma_table_info('parking') WHERE name='applied_by_custodian'`, 0)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM pragma_table_info('remote_project_members') WHERE name='applied_by_custodian'`, 0)

	remoteMember, err := cust.database.GetRemoteProjectMember(projectID, canonicalDID)
	if err != nil || remoteMember == nil {
		t.Fatalf("GetRemoteProjectMember canonical: %v", err)
	}
	if remoteMember.ProjectID != projectID || remoteMember.DID != canonicalDID || remoteMember.Status != "approved" || remoteMember.Role != "collaborator" {
		t.Fatalf("remote member=%+v, want keyed projectID=%d did=%q approved collaborator", remoteMember, projectID, canonicalDID)
	}

	// `did_ed25519_` <-> `did:ed25519:` + case-insensitive; keyed projectID,
	// never `rp.ID`; no fabricated member on failures.
	rest := strings.TrimPrefix(canonicalDID, "did:ed25519:")
	underscoreCaseVariant := "did_ed25519_" + strings.ToUpper(rest)
	if underscoreCaseVariant == canonicalDID {
		t.Fatal("could not construct underscore case variant")
	}
	matched, err := cust.database.GetRemoteProjectMember(projectID, underscoreCaseVariant)
	if err != nil || matched == nil {
		t.Fatalf("GetRemoteProjectMember(%q) did_ed25519_ + case variant: %v", underscoreCaseVariant, err)
	}
	if matched.DID != canonicalDID || !strings.EqualFold(normalizeInviteDID(underscoreCaseVariant), canonicalDID) {
		t.Fatalf("DID matching variant %q -> %+v, want %q", underscoreCaseVariant, matched, canonicalDID)
	}
	contactOnCustodian, err := cust.database.GetContactByDID(custOp.ID, canonicalDID)
	if err != nil || contactOnCustodian == nil || contactOnCustodian.VerifiedAt == "" {
		t.Fatalf("custodian contact verified_at empty: %+v err=%v", contactOnCustodian, err)
	}

	// `remote_projects` itself was present for rejected callers; access came
	// only from the real member + verified grant, not `HasActiveRemoteProject`.
	// No self-heal; no second `project_invite`; no `applied`; canonical intact.
	if canonicalHasFile(t, canonicalDir, pushedPath) {
		t.Fatalf("canonical tree modified before authority decision")
	}
	if canonicalHasFile(t, canonicalDir, "remote-only.txt") {
		t.Fatalf("rejected non-member modified canonical tree")
	}

	// Owner-visible parked state through existing reads only.
	custCookie, err := cust.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	getWithGate := func(path string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: custCookie})
		rec := httptest.NewRecorder()
		custMux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	parkingStatus, parkingBody := getWithGate("/api/parking")
	if parkingStatus != http.StatusOK {
		t.Fatalf("GET /api/parking = %d body=%s", parkingStatus, parkingBody)
	}
	var parkingPayload struct {
		Entries []ParkingEntry `json:"entries"`
		Counts  map[string]int `json:"counts"`
	}
	if err := json.Unmarshal([]byte(parkingBody), &parkingPayload); err != nil {
		t.Fatalf("parking json: %v (%s)", err, parkingBody)
	}
	var pendingSeen, bridgeSeen bool
	for _, e := range parkingPayload.Entries {
		if e.ProjectID != projectID {
			continue
		}
		if e.State == "applied" || e.State == "approved" {
			t.Fatalf("parking entry emitted applied/approved: %+v", e)
		}
		if e.Source == "pending_changes" && e.State == "parked" {
			pendingSeen = true
		}
		if e.Source == "bridge_queues" && e.Direction == "to_authority" && e.State == "parked" {
			bridgeSeen = true
		}
	}
	if !pendingSeen || !bridgeSeen {
		t.Fatalf("GET /api/parking missing parked pending/bridge entries: %s", parkingBody)
	}

	inboxStatus, inboxBody := getWithGate("/api/sync/inbox?all=1")
	if inboxStatus != http.StatusOK {
		t.Fatalf("GET /api/sync/inbox = %d body=%s", inboxStatus, inboxBody)
	}
	if strings.Contains(inboxBody, `"applied"`) || strings.Contains(inboxBody, `"approved"`) {
		t.Fatalf("GET /api/sync/inbox emitted applied/approved: %s", inboxBody)
	}

	membersStatus, membersBody := getWithGate("/api/projects/members?project_id=" + strconv.FormatInt(projectID, 10))
	if membersStatus != http.StatusOK {
		t.Fatalf("GET /api/projects/members = %d body=%s", membersStatus, membersBody)
	}
	var members []struct {
		UserID int64  `json:"user_id"`
		Access string `json:"access"`
	}
	if err := json.Unmarshal([]byte(membersBody), &members); err != nil {
		t.Fatalf("members json: %v (%s)", err, membersBody)
	}
	var machineMemberListed bool
	for _, m := range members {
		if m.UserID == machineMemberID && (m.Access == "" || m.Access == "rw") {
			machineMemberListed = true
		}
	}
	if !machineMemberListed {
		t.Fatalf("machine member %d not listed with rw access: %s", machineMemberID, membersBody)
	}

	// handlePull `collaborator_changes`; no automatic approval.
	pullPayload, _ := json.Marshal(map[string]interface{}{"project_id": projectID, "since": ""})
	pullReq := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(pullPayload))
	pullReq.Header.Set("Content-Type", "application/json")
	pullReq.Header.Set("Authorization", "Bearer "+persistedToken)
	pullRec := httptest.NewRecorder()
	custMux.ServeHTTP(pullRec, pullReq)
	if pullRec.Code != http.StatusOK {
		t.Fatalf("POST /api/sync/pull = %d body=%s", pullRec.Code, pullRec.Body.String())
	}
	var pullResp struct {
		CollaboratorChanges []map[string]interface{} `json:"collaborator_changes"`
	}
	if err := json.Unmarshal(pullRec.Body.Bytes(), &pullResp); err != nil {
		t.Fatalf("pull json: %v (%s)", err, pullRec.Body.String())
	}
	if len(pullResp.CollaboratorChanges) == 0 {
		t.Fatalf("handlePull collaborator_changes empty; parked change not delivered: %s", pullRec.Body.String())
	}
	for _, c := range pullResp.CollaboratorChanges {
		if c["status"] == "applied" || c["status"] == "approved" || c["action"] == "applied" || c["action"] == "approved" {
			t.Fatalf("collaborator_changes emitted applied/approved: %+v", c)
		}
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='applied'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='approved'`, 0, projectID)

	// `applied` requires `/api/sync/decide` behind authority gate cookie;
	// the signed invitation token can never approve. `approved` is member
	// status only. We verify token rejection, not any self-approval shortcut.
	decidePayload, _ := json.Marshal(map[string]interface{}{
		"id":       pushResp.ChangeIDs[0],
		"decision": "approve",
	})
	decideReq := httptest.NewRequest(http.MethodPost, "/api/sync/decide", bytes.NewReader(decidePayload))
	decideReq.Header.Set("Content-Type", "application/json")
	decideReq.Header.Set("Authorization", "Bearer "+persistedToken)
	decideRec := httptest.NewRecorder()
	custMux.ServeHTTP(decideRec, decideReq)
	if decideRec.Code >= 200 && decideRec.Code < 300 {
		t.Fatalf("invitation token called /api/sync/decide successfully: %d %s", decideRec.Code, decideRec.Body.String())
	}
	if strings.Contains(decideRec.Body.String(), `"applied"`) {
		t.Fatalf("token decision emitted applied: %s", decideRec.Body.String())
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='applied'`, 0, projectID)

	// `handlePushToServer` `change_delta` uses member_did==callerDID +
	// approved member; no self-heal. A verified but non-member caller is not
	// created as `approved` merely by trying. `member_did` spoof is rejected.
	nonmemberDID := "did_ed25519_wave0nonmember"
	if _, err := cust.database.CreateUser(nonmemberDID, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	nonmemberDelegation, err := crypto.CreateDelegation(
		authIdent.UserID,
		crypto.DelegationAudienceForProject(projectID),
		"send,receive",
		time.Hour,
		authIdent.PrivateKey,
	)
	if err != nil {
		t.Fatal(err)
	}
	var parkingTotalBefore int
	if err := cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=?`, projectID).Scan(&parkingTotalBefore); err != nil {
		t.Fatal(err)
	}

	postPushToServer := func(callerDID, callerPassword, memberDID, kind, payload, delegation string) (int, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]interface{}{
			"project_id": projectID,
			"member_did": memberDID,
			"kind":       kind,
			"payload":    payload,
			"delegation": delegation,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/sync/push-to-server", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(callerDID, callerPassword)
		rec := httptest.NewRecorder()
		custMux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	codeNonmember, bodyNonmember := postPushToServer(nonmemberDID, "pass123", nonmemberDID, "change_delta", "{}", nonmemberDelegation)
	if codeNonmember != http.StatusForbidden {
		t.Fatalf("nonmember handlePushToServer = %d, want 403; body=%s", codeNonmember, bodyNonmember)
	}
	if !strings.Contains(bodyNonmember, "not an approved member") {
		t.Fatalf("nonmember handlePushToServer body=%s, want not an approved member", bodyNonmember)
	}
	if strings.Contains(bodyNonmember, "member_did does not match authenticated caller") {
		t.Fatalf("member_did==callerDID rejected before membership: %s", bodyNonmember)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=?`, 0, projectID, nonmemberDID)
	var parkingTotalAfterNonmember int
	if err := cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=?`, projectID).Scan(&parkingTotalAfterNonmember); err != nil {
		t.Fatal(err)
	}
	if parkingTotalAfterNonmember != parkingTotalBefore {
		t.Fatalf("nonmember handlePushToServer created parking: before=%d after=%d", parkingTotalBefore, parkingTotalAfterNonmember)
	}

	codeMismatch, bodyMismatch := postPushToServer(nonmemberDID, "pass123", nonmemberDID+"x", "change_delta", "{}", nonmemberDelegation)
	if codeMismatch != http.StatusForbidden || !strings.Contains(bodyMismatch, "member_did does not match authenticated caller") {
		t.Fatalf("member_did spoof = %d %s, want member_did mismatch 403", codeMismatch, bodyMismatch)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=?`, 0, projectID, nonmemberDID+"x")

	// `member_did==callerDID` matching is normalized + case-insensitive:
	// `did_ed25519_X` <-> `did:ed25519:X`, `strings.EqualFold`, keyed
	// `projectID`, `approved`, no self-heal, no `applied`, no `approved`
	// change-state, no second `project_invite`. `member_did` spoof remains
	// `member_did does not match authenticated caller`. This caller only
	// became `approved` after the no-self-heal checks above, through the
	// existing verified-token member primitive; push-to-server itself created
	// nothing earlier. `project_invite` is exempt (checked below).
	callerDIDNorm := normalizeInviteDID(nonmemberDID)
	callerDIDRest := strings.TrimPrefix(callerDIDNorm, "did:ed25519:")
	registerRedeemedTokenMember(cust.database, projectID, nonmemberDID, "rw")
	matchedMember, err := cust.database.GetRemoteProjectMember(projectID, callerDIDNorm)
	if err != nil || matchedMember == nil {
		t.Fatalf("approved member after registration: %+v err=%v", matchedMember, err)
	}
	if matchedMember.ProjectID != projectID || matchedMember.DID != callerDIDNorm || matchedMember.Status != "approved" || matchedMember.Role != "collaborator" {
		t.Fatalf("member=%+v, want keyed projectID=%d did=%q approved collaborator", matchedMember, projectID, callerDIDNorm)
	}
	memberDIDVariants := []struct {
		name     string
		memberID string
	}{
		{"empty_defaults_to_caller", ""},
		{"caller_underscore", nonmemberDID},
		{"caller_normalized", callerDIDNorm},
		{"underscore", "did_ed25519_" + callerDIDRest},
		{"underscore_equalfold", "did_ed25519_" + strings.ToUpper(callerDIDRest)},
		{"canonical_equalfold", "did:ed25519:" + strings.ToUpper(callerDIDRest)},
	}
	for _, variant := range memberDIDVariants {
		codeMatch, bodyMatch := postPushToServer(nonmemberDID, "pass123", variant.memberID, "change_delta", `{}`, nonmemberDelegation)
		if codeMatch != http.StatusAccepted {
			t.Fatalf("member_did %s %q = %d %s, want accepted parked-only", variant.name, variant.memberID, codeMatch, bodyMatch)
		}
		if strings.Contains(bodyMatch, "member_did does not match authenticated caller") || strings.Contains(bodyMatch, "not an approved member") {
			t.Fatalf("member_did %s rejected despite normalized approved member: %s", variant.name, bodyMatch)
		}
		if strings.Contains(bodyMatch, `"applied"`) || strings.Contains(bodyMatch, `"approved"`) || strings.Contains(bodyMatch, "applied") || strings.Contains(bodyMatch, "approved") {
			t.Fatalf("member_did %s emitted applied/approved instead of parked-only: %s", variant.name, bodyMatch)
		}
	}
	codeSpoofApproved, bodySpoofApproved := postPushToServer(nonmemberDID, "pass123", callerDIDNorm+"x", "change_delta", "{}", nonmemberDelegation)
	if codeSpoofApproved != http.StatusForbidden || !strings.Contains(bodySpoofApproved, "member_did does not match authenticated caller") {
		t.Fatalf("approved member_did spoof = %d %s, want member_did mismatch 403", codeSpoofApproved, bodySpoofApproved)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='applied'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='approved'`, 0, projectID)
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='project_invite'`, 0, projectID)

	// `project_invite` is exempt from `member_did==callerDID`. An invalid
	// invitation still fails verification; it is NOT rejected for `member_did`.
	codeInviteExempt, bodyInviteExempt := postPushToServer(nonmemberDID, "pass123", nonmemberDID+"x", "project_invite", "{}", "")
	if strings.Contains(bodyInviteExempt, "member_did does not match authenticated caller") {
		t.Fatalf("project_invite incorrectly requires member_did==callerDID: %d %s", codeInviteExempt, bodyInviteExempt)
	}
	if codeInviteExempt == http.StatusOK || codeInviteExempt == http.StatusAccepted {
		t.Fatalf("invalid project_invite unexpectedly accepted: %d %s", codeInviteExempt, bodyInviteExempt)
	}
	assertCount(t, cust.database, `SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='project_invite'`, 0, projectID)
}
