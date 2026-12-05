package server

// Phase 24.2 D-04/D-05 (INV-16): a `remote_projects` row is NOT a grant.
// `syncAuth` validates a local user, not project membership, and `memberFor`
// was previously skipped when `hosted`, letting any authenticated non-member
// park changes + `EnqueueBridgePush` on a hosted custodian (IDOR).
//
// These tests drive the REAL `registerRoutes` mux + real `syncAuth` Basic Auth
// + `readTokenAuth`, never `handlePush` directly. Two projects + two users.
// `approved` is a member status (`remote_project_members.status`), NOT a change
// state; `parked`≠`applied`; canonical tree unchanged until authority approves
// (INV-01/04); `applied` not emitted; no `approved` change-state; no self-heal;
// no new credential; no Bearer mandate; `/api/sync/push-to-server` untouched.

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/sync"
)

const (
	hostedPushUserA     = "user_a"
	hostedPushUserAPass = "pass_a"
	hostedPushUserB     = "user_b"
	hostedPushUserBPass = "pass_b"
)

type hostedPushRig struct {
	srv       *Server
	mux       *http.ServeMux
	userAID   int64
	userBID   int64
	projA     int64
	projB     int64
	projAPath string
	projBPath string
	identity  *crypto.Identity
}

func bootHostedPushRig(t *testing.T) *hostedPushRig {
	t.Helper()
	srv := bootReadinessServer(t)

	userA, err := srv.database.CreateUser(hostedPushUserA, hostedPushUserAPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	userB, err := srv.database.CreateUser(hostedPushUserB, hostedPushUserBPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	const projA int64 = 51001
	const projB int64 = 51002
	projAPath := t.TempDir()
	projBPath := t.TempDir()
	// Two projects. The hosted custodian fallback uses a remote_projects row
	// when no local projects row exists; `remote_projects` itself is NOT a grant.
	if err := srv.database.AddRemoteProject("http://owner-a.example", "ProjA", projA, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProject("http://owner-b.example", "ProjB", projB, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(projA, projAPath); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(projB, projBPath); err != nil {
		t.Fatal(err)
	}

	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDID(projA, identity.UserID); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDID(projB, identity.UserID); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return &hostedPushRig{
		srv: srv, mux: mux,
		userAID: userA.ID, userBID: userB.ID,
		projA: projA, projB: projB,
		projAPath: projAPath, projBPath: projBPath,
		identity: identity,
	}
}

// hostedPush performs a real multipart POST /api/sync/push through the mux.
func hostedPush(t *testing.T, mux *http.ServeMux, user, pass, bearer string, projectID int64, path, content string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", strconv.FormatInt(projectID, 10))
	_ = mw.WriteField("instance_id", "inst-hosted-test")
	_ = mw.WriteField("instance_name", "Test")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: path, Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(ops))
	_ = mw.WriteField("manifest", sync.Manifest{path: {Hash: "hostedhash", Size: int64(len(content)), MTime: 1}}.Marshal())
	part, err := mw.CreateFormFile(path, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	} else if user != "" {
		req.SetBasicAuth(user, pass)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	data, _ := io.ReadAll(rec.Body)
	return rec.Code, string(data)
}

func rigCount(t *testing.T, rig *hostedPushRig, query string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := rig.srv.database.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return n
}

func parkedChangeCount(t *testing.T, rig *hostedPushRig, projectID int64) int {
	t.Helper()
	return rigCount(t, rig, `SELECT COUNT(*) FROM parking WHERE source='pending_changes' AND project_id=? AND state='parked'`, projectID)
}

func appliedChangeCount(t *testing.T, rig *hostedPushRig, projectID int64) int {
	t.Helper()
	return rigCount(t, rig, `SELECT COUNT(*) FROM parking WHERE source='pending_changes' AND project_id=? AND state='applied'`, projectID)
}

func approvedChangeStateCount(t *testing.T, rig *hostedPushRig, projectID int64) int {
	t.Helper()
	return rigCount(t, rig, `SELECT COUNT(*) FROM parking WHERE project_id=? AND state='approved'`, projectID)
}

func bridgeQueueCount(t *testing.T, rig *hostedPushRig, projectID int64) int {
	t.Helper()
	return rigCount(t, rig, `SELECT COUNT(*) FROM parking WHERE source='bridge_queues' AND project_id=?`, projectID)
}

func canonicalHasFile(t *testing.T, root, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, rel))
	return err == nil
}

// TestHostedPushMembershipRepro is the D-04 real-mux + real-Basic-Auth IDOR
// reproduction, asserting the post-patch contract (D-05): a valid local
// non-member is rejected 403, creates no `parked` row, and triggers no
// `EnqueueBridgePush`. `remote_projects` alone is not membership.
func TestHostedPushMembershipRepro(t *testing.T) {
	rig := bootHostedPushRig(t)

	// user_b has no membership on projA; projA exists ONLY as a hosted
	// remote_projects row. Suspected IDOR: non-member -> 200 parked + bridge.
	status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "escape.txt", "no")
	if status != http.StatusForbidden {
		t.Fatalf("non-member hosted push status = %d, want 403: %s", status, body)
	}
	if !json.Valid([]byte(body)) {
		t.Fatalf("error body is not JSON: %s", body)
	}
	if parkedChangeCount(t, rig, rig.projA) != 0 {
		t.Fatalf("non-member created parked rows on hosted projA")
	}
	if appliedChangeCount(t, rig, rig.projA) != 0 {
		t.Fatalf("non-member created applied rows on hosted projA")
	}
	if approvedChangeStateCount(t, rig, rig.projA) != 0 {
		t.Fatalf("non-member created approved change-state rows on hosted projA")
	}
	if bridgeQueueCount(t, rig, rig.projA) != 0 {
		t.Fatalf("non-member triggered EnqueueBridgePush on hosted projA")
	}
	if rigCount(t, rig, `SELECT COUNT(*) FROM project_members WHERE project_id=?`, rig.projA) != 0 {
		t.Fatalf("non-member push created a project_members row (self-heal)")
	}
	if rigCount(t, rig, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=?`, rig.projA) != 0 {
		t.Fatalf("non-member push created a remote_project_members row (self-heal)")
	}
	// Cross-project: user_b cannot push into projB either.
	if status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projB, "escape.txt", "no"); status != http.StatusForbidden {
		t.Fatalf("non-member cross-project hosted push status = %d, want 403: %s", status, body)
	}
	if canonicalHasFile(t, rig.projAPath, "escape.txt") {
		t.Fatalf("canonical tree modified pre-approval (INV-04)")
	}
}

// TestHostedPushMembershipMatrix is the D-04/D-05 regression matrix on real
// mux + real auth: non-member / project_members rw / remote_project_members
// approved / scoped rw token / scoped ro token / cross-project token / unknown
// user / revoked hosted row. `parked` not `applied`; no `approved`
// change-state; no self-heal; canonical unchanged.
func TestHostedPushMembershipMatrix(t *testing.T) {
	t.Run("a_non_member_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusForbidden {
			t.Fatalf("non-member = %d, want 403: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projA) != 0 || bridgeQueueCount(t, rig, rig.projA) != 0 {
			t.Fatalf("non-member created parking/bridge rows")
		}
		if rigCount(t, rig, `SELECT COUNT(*) FROM project_members WHERE project_id=?`, rig.projA) != 0 ||
			rigCount(t, rig, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=?`, rig.projA) != 0 {
			t.Fatalf("non-member created membership rows (self-heal)")
		}
	})

	t.Run("b_project_members_rw_200_parked", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		if err := rig.srv.database.AddProjectMember(rig.projA, rig.userBID, "/", "rw"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusOK {
			t.Fatalf("project_members rw member = %d, want 200: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projA) != 1 {
			t.Fatalf("member did not create exactly one parked change")
		}
		if appliedChangeCount(t, rig, rig.projA) != 0 || approvedChangeStateCount(t, rig, rig.projA) != 0 {
			t.Fatalf("member push emitted applied/approved change-state (INV-01/04)")
		}
		if bridgeQueueCount(t, rig, rig.projA) != 1 {
			t.Fatalf("member push did not enqueue exactly one bridge row")
		}
		if canonicalHasFile(t, rig.projAPath, "x.txt") {
			t.Fatalf("canonical tree modified pre-approval (INV-04)")
		}
	})

	t.Run("b_project_members_ro_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		if err := rig.srv.database.AddProjectMember(rig.projA, rig.userBID, "/", "ro"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusForbidden {
			t.Fatalf("project_members ro member = %d, want 403: %s", status, body)
		}
	})

	t.Run("c_remote_project_members_approved_200_parked", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		if err := rig.srv.database.AddRemoteProjectMember(rig.projA, nil, hostedPushUserB, "collaborator", "approved"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusOK {
			t.Fatalf("remote_project_members approved = %d, want 200: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projA) != 1 || appliedChangeCount(t, rig, rig.projA) != 0 {
			t.Fatalf("approved member push not parked-only")
		}
	})

	t.Run("c_remote_project_members_not_approved_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		// `approved` is reserved member status; any other status / role is not a grant.
		if err := rig.srv.database.AddRemoteProjectMember(rig.projA, nil, hostedPushUserB, "collaborator", "pending"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusForbidden {
			t.Fatalf("remote_project_members not approved = %d, want 403: %s", status, body)
		}
		// No self-heal flipping the member to approved.
		if rigCount(t, rig, `SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=? AND status='approved'`, rig.projA, hostedPushUserB) != 0 {
			t.Fatalf("push self-healed approved member status")
		}
	})

	t.Run("c_remote_project_members_role_not_approved_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		// role is not the grant; status must be `approved`.
		if err := rig.srv.database.AddRemoteProjectMember(rig.projA, nil, hostedPushUserB, "owner", "pending"); err != nil {
			t.Fatal(err)
		}
		if status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x"); status != http.StatusForbidden {
			t.Fatalf("role!=approved-status = %d, want 403: %s", status, body)
		}
	})

	t.Run("d_scoped_rw_token_200", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		token, err := GenerateAuthorityJoinToken([]byte("hosted-push-test-secret"), rig.identity,
			"http://owner.example", "http://owner.example", "ProjA", rig.projA, "/", "rw", hostedPushUserB, time.Now().Add(time.Hour), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		// No Basic Auth; token-only. No membership pre-seeded; B+C registers
		// invitee with granted scope. tokenProject==projectID; access=='rw'; iss==ownerDID.
		status, body := hostedPush(t, rig.mux, "", "", token, rig.projA, "x.txt", "x")
		if status != http.StatusOK {
			t.Fatalf("scoped rw token = %d, want 200: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projA) != 1 || appliedChangeCount(t, rig, rig.projA) != 0 {
			t.Fatalf("scoped token push not parked-only")
		}
	})

	t.Run("d_scoped_ro_token_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		token, err := GenerateAuthorityJoinToken([]byte("hosted-push-test-secret"), rig.identity,
			"http://owner.example", "http://owner.example", "ProjA", rig.projA, "/", "ro", hostedPushUserB, time.Now().Add(time.Hour), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, "", "", token, rig.projA, "x.txt", "x")
		if status != http.StatusForbidden {
			t.Fatalf("scoped ro token = %d, want 403: %s", status, body)
		}
	})

	t.Run("d_cross_project_token_403", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		token, err := GenerateAuthorityJoinToken([]byte("hosted-push-test-secret"), rig.identity,
			"http://owner.example", "http://owner.example", "ProjA", rig.projA, "/", "rw", hostedPushUserB, time.Now().Add(time.Hour), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		// Token scoped to projA, push targets projB.
		status, body := hostedPush(t, rig.mux, "", "", token, rig.projB, "x.txt", "x")
		if status != http.StatusForbidden {
			t.Fatalf("cross-project token = %d, want 403: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projB) != 0 {
			t.Fatalf("cross-project token created parking on projB")
		}
	})

	t.Run("e_unknown_user_401", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		status, body := hostedPush(t, rig.mux, "no_such_user", "whatever", "", rig.projA, "x.txt", "x")
		if status != http.StatusUnauthorized {
			t.Fatalf("unknown principal = %d, want 401: %s", status, body)
		}
		if parkedChangeCount(t, rig, rig.projA) != 0 || bridgeQueueCount(t, rig, rig.projA) != 0 {
			t.Fatalf("unknown user created parking/bridge rows")
		}
	})

	t.Run("f_revoked_hosted_row_404", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		// Revoke the hosted remote_projects row; even a valid member cannot push.
		if _, err := rig.srv.database.RevokeRemoteProjectsByProjectID(rig.projA); err != nil {
			t.Fatal(err)
		}
		if err := rig.srv.database.AddProjectMember(rig.projA, rig.userBID, "/", "rw"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusNotFound {
			t.Fatalf("revoked hosted row = %d, want 404: %s", status, body)
		}
	})

	t.Run("tokenless_basic_hosted_with_membership_allowed", func(t *testing.T) {
		rig := bootHostedPushRig(t)
		// No Bearer token; Basic Auth + valid membership. D-05: no Bearer mandate.
		if err := rig.srv.database.AddRemoteProjectMember(rig.projA, nil, hostedPushUserB, "collaborator", "approved"); err != nil {
			t.Fatal(err)
		}
		status, body := hostedPush(t, rig.mux, hostedPushUserB, hostedPushUserBPass, "", rig.projA, "x.txt", "x")
		if status != http.StatusOK {
			t.Fatalf("token-less Basic hosted push with membership = %d, want 200: %s", status, body)
		}
	})
}
