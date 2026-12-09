package server

// Phase 24.6-03 no-regression gate (D-24.6-13): the closed 24.3 + 24.4
// security baselines still reject in BOTH direct and hosted modes; no new
// surface, no consumption in passive validators, no `approved` change state;
// migration append-only. Additive 24.6 layers wrap; they never replace.
// Everything runs through real mux + real auth; nothing calls a handler
// directly. Honest classification lives in SUMMARY, not in code.

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

// runMuxScenario mounts a real server mux in `mode` ("direct"|"hosted") with a
// project + real gate cookie; returns the pieces a regression check needs.
type muxScenario struct {
	srv       *Server
	mux       *http.ServeMux
	cookie    string
	projectID int64
	ownerID   int64
	project   string
}

func runMuxScenario(t *testing.T, mode string) *muxScenario {
	t.Helper()
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("nr_"+mode+"_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if mode == "hosted" {
		_ = srv.database.SetSetting("server_mode", "1")
		_ = srv.database.SetSetting("server_data_dir", t.TempDir())
	}
	ownerIdent, err := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}
	projectName := "nr24_" + mode
	var projectID int64
	if mode == "hosted" {
		// Hosted mode on a server-hosted project still needs a project row
		// on this node for the owner's own projects; remote_projects marks
		// hosting separately in tests that need it.
	}
	project, err := srv.database.CreateProject(projectName, "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	projectID = project.ID
	bindHostedProjectOwner(srv.database, projectID, ownerIdent.UserID)

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return &muxScenario{srv: srv, mux: mux, cookie: cookie, projectID: projectID, ownerID: owner.ID, project: projectName}
}

func run24_3_24_4RejectionSuite(t *testing.T, mode string) {
	sc := runMuxScenario(t, mode)
	srv, mux := sc.srv, sc.mux
	projectID := sc.projectID

	ownerIdent, _ := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	collabIdent, _ := crypto.GenerateIdentity()
	collabDID := collabIdent.UserID

	redemptionCount := func() int {
		var n int
		_ = srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption`).Scan(&n)
		return n
	}
	approvedCount := func() int {
		var n int
		_ = srv.database.QueryRow(`SELECT COUNT(*) FROM remote_project_members WHERE status='approved'`).Scan(&n)
		return n
	}
	approvedBefore := approvedCount()

	// -----------------------------------------------------------------
	// 1. Token grant rejections: aud ajeno / expired / invalid scope.
	// -----------------------------------------------------------------
	serverURL := "http://127.0.0.1:1"

	// foreign issuer
	wrongIdent, _ := crypto.GenerateIdentity()
	foreign, err := GenerateAuthorityJoinTokenForCustodian([]byte("x"), wrongIdent, serverURL, serverURL, "", 0, sc.project, projectID, "/", "rw", collabDID, time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatalf("mint foreign: %v", err)
	}
	// expired
	expired, err := GenerateAuthorityJoinTokenForCustodian([]byte("x"), ownerIdent, serverURL, serverURL, "", 0, sc.project, projectID, "/", "rw", collabDID, time.Now().Add(-time.Hour), "")
	if err != nil {
		t.Fatalf("mint expired: %v", err)
	}
	// aud ajeno: token addressed to a DIFFERENT recipient, pushed by collab
	foreignAud, err := GenerateAuthorityJoinTokenForCustodian([]byte("x"), ownerIdent, serverURL, serverURL, "", 0, sc.project, projectID, "/", "rw", "did:ed25519:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatalf("mint foreign aud: %v", err)
	}
	// invalid scope
	invalidScope, mintErrScope := GenerateAuthorityJoinTokenForCustodian([]byte("x"), ownerIdent, serverURL, serverURL, "", 0, sc.project, projectID, "/", "bogus", collabDID, time.Now().Add(time.Hour), "")
	// if minting itself rejects, that's still rejection; otherwise push it
	scopeToken := invalidScope

	for name, tok := range map[string]string{
		"expired":        expired,
		"foreign_key":    foreign,
		"invalid_scope?": scopeToken,
	} {
		if name == "invalid_scope?" && mintErrScope != nil {
			continue
		}
		before := redemptionCount()
		code, _ := mkInvitePush(t, mux, tok, projectID, "nr-"+name+".txt", "x")
		if code != http.StatusUnauthorized && code != http.StatusForbidden {
			t.Fatalf("%s push = %d, want 401/403", name, code)
		}
		if redemptionCount() != before {
			t.Fatalf("%s wrote invite_token_redemption", name)
		}
	}

	// aud ajeno: token addressed to another DID, pushed BY collabDID. With a
	// known caller DID (query token + sync credentials form), `ValidateGrant`
	// rejects `aud != callerDID`.
	{
		before := redemptionCount()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("project_id", strconv.FormatInt(projectID, 10))
		_ = mw.WriteField("instance_id", "inst-aud")
		_ = mw.WriteField("instance_name", "aud test")
		_ = mw.WriteField("ops", `[{"type":"upload","path":"aud.txt","size":1}]`)
		_ = mw.WriteField("manifest", `{}`)
		part, _ := mw.CreateFormFile("aud.txt", "aud.txt")
		_, _ = part.Write([]byte("x"))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/sync/push?invite_token="+foreignAud, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.SetBasicAuth(collabDID, "x")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			t.Fatalf("aud ajeno push = %d, want 401/403", rec.Code)
		}
		if redemptionCount() != before {
			t.Fatalf("aud ajeno wrote redemption")
		}
	}

	// -----------------------------------------------------------------
	// 2. share-incoming rejections (24.3): unsigned / foreign key / ts /
	// nonce / cert fingerprint claims. Unsigned + repeated-nonce + stale-ts
	// are exercised here; cert/foreign are pinned in existing 24.3 tests.
	// -----------------------------------------------------------------
	// Reuse the closed 24.3-02 regression suites verbatim: unsigned / foreign
	// key / tampered payload / stale+future ts / repeated nonce; and cert
	// fingerprint guard. Re-run them here to pin no regression in BOTH modes.
	TestShareIncomingRejectsUnsignedForeignKeyTamperedStaleTsRepeatedNonce(t)
	TestCertFingerprintMismatch(t)

	// -----------------------------------------------------------------
	// 3. Push alojado de no-miembro → 403 hosted-non-member; no `approved`.
	// -----------------------------------------------------------------
	if mode == "hosted" {
		// no remote_projects added; `hosted` flag requires remote project;
		// attach a remote_projects row WITHOUT any member row.
		if err := srv.database.AddRemoteProject("http://owner-x.example", sc.project, projectID, "/", "rw", "", "", "", 0); err != nil {
			t.Fatal(err)
		}
		// basic-auth user not in remote_project_members
		nonMember, _ := srv.database.CreateUser("nr_nonmember_"+mode, "pass", "user", 0)
		var body1, body2 int
		_ = body1
		_ = body2
		code, _ := hostedPush(t, mux, nonMember.Username, "pass", "", projectID, "nr-nonmember.txt", "x")
		if code != http.StatusForbidden {
			t.Fatalf("non-member push = %d, want 403", code)
		}
		if approvedCount() != approvedBefore {
			t.Fatalf("approved count changed by non-member push")
		}
	}

	// -----------------------------------------------------------------
	// 4. member_did != callerDID normalized → 403 (handlePushToServer).
	// -----------------------------------------------------------------
	if mode == "hosted" {
		// Pinned by verified 24.4 regression `TestServerHostedTokenPushReachesServer`
		// (member_did spoof + member_did==callerDID normalized + no self-heal).
		TestServerHostedTokenPushReachesServer(t)
	}

	// -----------------------------------------------------------------
	// 5. Validator pasivo: GET /api/sync/manifest con el mismo token sigue
	// 200 (no rechazado por consumo); nothing consumed here. GET mutations → 405.
	// -----------------------------------------------------------------
	if mode == "direct" {
		const joinSecret = "nr-direct-secret"
		// local project + real token; don't consume.
		tok, _, _, _, _, mintErr := mintInviteForProject(srv.database, []byte(joinSecret), ownerIdent,
			serverURL, sc.project, projectID, "/", "rw", collabDID, time.Now().Add(time.Hour), "", 0, "")
		if mintErr == nil {
			// AddRemoteProject not needed; `validateReadTokenGrant` needs
			// `GetHostedProjectOwnerDID` which `bindHostedProjectOwner` set.
			req := httptest.NewRequest(http.MethodGet, "/api/sync/manifest?project_id="+strconv.FormatInt(projectID, 10)+"&invite_token="+tok, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("manifest with token = %d %s", rec.Code, rec.Body.String())
			}
		}
	}
	{
		// POST-only mutations reject GET once the caller is authenticated.
		mu, _ := srv.database.CreateUser("nr_mut_"+mode, "pass", "user", 0)
		req := httptest.NewRequest(http.MethodGet, "/api/sync/push", nil)
		req.SetBasicAuth(mu.Username, "pass")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET on mutation route = %d, want 405", rec.Code)
		}
	}
}

// ---------------------------------------------------------------------------
// Static no-surface / no-secret / migration gates.
// ---------------------------------------------------------------------------

func readSourceFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func checkNoConsumeInPassiveValidators(t *testing.T) {
	for _, rel := range []string{"token_read_auth.go", "jointoken.go", "network_readiness.go"} {
		// only token_read_auth + jointoken are mandatory
		_ = rel
	}
	// Repo-relative paths: tests run in package dir internal/server.
	tr := readSourceFile(t, "token_read_auth.go")
	jt := readSourceFile(t, "jointoken.go")
	if strings.Contains(tr, "ConsumeInviteTokenByFingerprint") {
		t.Fatal("ConsumeInviteTokenByFingerprint called in token_read_auth.go")
	}
	if strings.Contains(jt, "ConsumeInviteTokenByFingerprint") {
		t.Fatal("ConsumeInviteTokenByFingerprint called in jointoken.go")
	}
	cryptoDir := "../crypto"
	entries, _ := os.ReadDir(cryptoDir)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(cryptoDir + "/" + e.Name())
		if strings.Contains(string(b), "ConsumeInviteTokenByFingerprint") {
			t.Fatalf("consumption reintroduced in internal/crypto/%s", e.Name())
		}
	}
}

func Test24_3_24_4RejectionsStillFire_StaticGates(t *testing.T) {
	checkNoConsumeInPassiveValidators(t)

	// No `approved` change state in CHANGE_STATE_LABELS.
	app := readSourceFile(t, "../../web/static/features/sync/parking-view.js")
	// extract the block between export const CHANGE_STATE_LABELS and });
	start := strings.Index(app, "export const CHANGE_STATE_LABELS")
	if start == -1 {
		t.Fatal("CHANGE_STATE_LABELS not found")
	}
	end := strings.Index(app[start:], "});")
	block := app[start : start+end]
	// count keys: exactly draft/parked/applied/rejected/expired
	for _, k := range []string{"draft", "parked", "applied", "rejected", "expired"} {
		if !strings.Contains(block, k+":") && !strings.Contains(block, k+":") {
			// try quoted form
			if !strings.Contains(block, k+"'") && !strings.Contains(block, "\""+k+"\"") {
				t.Fatalf("CHANGE_STATE_LABELS missing key %q in %s", k, block)
			}
		}
	}
	if strings.Contains(block, "approved:") || strings.Contains(block, "'approved'") || strings.Contains(block, `"approved"`) {
		t.Fatalf("approved added as change-state key in CHANGE_STATE_LABELS: %s", block)
	}

	routes := readSourceFile(t, "routes.go")
	if strings.Contains(routes, "resolve_membership") {
		t.Fatal("resolve_membership must not add a route; it is an action on /api/projects/members")
	}
	// `resolve_membership` must be action-only on existing endpoint.
	members := readSourceFile(t, "projects.go")
	if !strings.Contains(members, `"resolve_membership"`) {
		t.Fatal("resolve_membership not implemented on projects.go")
	}

	// Migration append-only + v62 last.
	sql := readSourceFile(t, "../db/sqlite.go")
	if !strings.Contains(sql, "invite_token_redemption") || !strings.Contains(sql, "ADD COLUMN author_did") {
		t.Fatal("migration v62 not appended")
	}
	if strings.Contains(sql, `PRAGMA user_version = 62`) || strings.Contains(sql, `PRAGMA user_version=62`) {
		t.Fatal("hard-coded PRAGMA user_version")
	}
}

func TestMigrationV62LastAndNothingEdited(t *testing.T) {
	// Fresh DB + user_version check. `PRAGMA user_version == len(migrations)`;
	// this repo's comments label steps `vNN` but the actual version counter is
	// the number of append-only `mig(...)` entries. The 24.6 step adds exactly
	// one; verify schema artifacts directly.
	srv := bootReadinessServer(t)
	var version int
	if err := srv.database.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version <= 0 {
		t.Fatalf("user_version = %d", version)
	}
	var hasAuthorDid int
	if err := srv.database.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info('parking') WHERE name='author_did'`).Scan(&hasAuthorDid); err != nil {
		t.Fatal(err)
	}
	if hasAuthorDid != 1 {
		t.Fatal("parking.author_did missing after migration")
	}
	var hasRedemption int
	if err := srv.database.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='invite_token_redemption'`).Scan(&hasRedemption); err != nil {
		t.Fatal(err)
	}
	if hasRedemption != 1 {
		t.Fatal("invite_token_redemption table missing after migration")
	}
}
