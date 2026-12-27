package server

// S5 (24.15-13): a hosted project syncs exactly once, then push+pull fail
// permanently with 401. Owner discriminator (fresh server log+DB): one
// sync_completed, then "pull rejected (401): {\"error\":\"invalid
// credentials\"}" forever (401 count=15). Sequence under test: token-joined
// hosted client pulls OK, the invite token is then invalidated server-side,
// and the next pull/push must recover through the credentials already stored
// on the node (row pair or the hosted_sync settings pair persisted at
// host/accept time) — never by inventing credentials (INV-12/13). Wrong
// passwords must still 401.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

type secondSyncCustodian struct {
	srv      *Server
	tsURL    string
	d        *db.Database
	identity *crypto.Identity
}

func bootSecondSyncCustodian(t *testing.T, custodianSettingsPair bool) *secondSyncCustodian {
	t.Helper()
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	d := srv.database
	operator, err := d.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	hosted, err := d.CreateUser("hosted_1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// servidofeo orphan shape: NO projects row 1; remote row id=1/project_id=1
	// "proyeserverrr" with local_path, operator member rw.
	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("second-sync-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://192.168.1.40:9595", "proyeserverrr", 1, "/", "rw", "hosted_1", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	crp, err := d.GetRemoteProjectByProjectID(1)
	if err != nil || crp == nil {
		t.Fatalf("custodian remote fixture missing: %v", err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(crp.ID), tree); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(1, operator.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(1, hosted.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetHostedProjectOwnerDID(1, identity.UserID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(1, nil, identity.UserID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	if custodianSettingsPair {
		if err := d.SetSetting(hostedSyncUserKey(1), "hosted_1"); err != nil {
			t.Fatal(err)
		}
		if err := d.SetSetting(hostedSyncPassKey(1), "pass"); err != nil {
			t.Fatal(err)
		}
	}
	return &secondSyncCustodian{srv: srv, tsURL: ts.URL, d: d, identity: identity}
}

func (r *secondSyncCustodian) invalidateToken(t *testing.T) {
	t.Helper()
	// Token invalidation server-side (superseded/rebound grant): the signed
	// token no longer corroborates against the bound owner DID.
	if err := r.d.SetHostedProjectOwnerDID(1, "did:ed25519:superseding-owner"); err != nil {
		t.Fatal(err)
	}
}

func (r *secondSyncCustodian) clientRow(t *testing.T, od *db.Database, username, password, localDir string) *db.RemoteProject {
	t.Helper()
	if err := od.AddRemoteProject(r.tsURL, "proyeserverrr", 1, "/", "rw", username, password, "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := od.GetRemoteProjectByProjectID(1)
	if err != nil || rp == nil {
		t.Fatalf("client remote fixture missing: %v", err)
	}
	if err := od.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	stored, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func (r *secondSyncCustodian) freshClient(t *testing.T, username, password string) (*db.Database, *SyncClient, *db.RemoteProject, int64) {
	t.Helper()
	od := newTestDB(t)
	t.Cleanup(func() { od.Close() })
	actor, err := od.CreateUser("collabop", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	rp := r.clientRow(t, od, username, password, t.TempDir())
	return od, &SyncClient{Database: od}, rp, actor.ID
}

func setClientSettingsPair(t *testing.T, od *db.Database, user, pass string) {
	t.Helper()
	if err := od.SetSetting(hostedSyncUserKey(1), user); err != nil {
		t.Fatal(err)
	}
	if err := od.SetSetting(hostedSyncPassKey(1), pass); err != nil {
		t.Fatal(err)
	}
}

// TestHostedSecondPullRecoversAfterTokenInvalidation is the S5 sequence:
// token-only row, hosted pair present in this node's settings (evidence:
// hosted_sync keys :1 present), pull#1 OK via token, token invalidated
// server-side, pull#2 must recover via the settings pair.
func TestHostedSecondPullRecoversAfterTokenInvalidation(t *testing.T) {
	// Custodian settings pair intentionally absent: a token-authenticated
	// pull then hands no write pair back, so pull#1 cannot mask the refusal
	// by filling the row pair during reconciliation. The client still holds
	// the pair in its own settings (written at join/host time).
	rig := bootSecondSyncCustodian(t, false)
	od, c, rp, actorID := rig.freshClient(t, "", "")
	setClientSettingsPair(t, od, "hosted_1", "pass")
	token := mintReadToken(t, rig.identity, 1, "did:ed25519:second-sync-collab", rig.tsURL)
	if err := od.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}

	if _, err := c.PullChanges(rp, actorID); err != nil {
		t.Fatalf("pull#1 via token: %v", err)
	}
	afterFirst, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	if afterFirst.Username != "" || afterFirst.Password != "" {
		t.Fatalf("shape precondition broken: row pair = %q/%q, want token-only after pull#1", afterFirst.Username, afterFirst.Password)
	}

	rig.invalidateToken(t)
	rp2, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PullChanges(rp2, actorID); err != nil {
		t.Fatalf("pull#2 after token invalidation must recover via settings pair, got: %v", err)
	}
	storedToken, err := od.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if storedToken != "" {
		t.Fatalf("rejected token must be cleared once a fallback pair took over, still stored")
	}
}

// TestHostedSecondPushRecoversAfterTokenInvalidation pins the push leg of
// the same sequence: push travels token-first and previously had no 401
// recovery at all, so one invalidation wedged push permanently.
func TestHostedSecondPushRecoversAfterTokenInvalidation(t *testing.T) {
	rig := bootSecondSyncCustodian(t, false)
	od, c, rp, actorID := rig.freshClient(t, "", "")
	setClientSettingsPair(t, od, "hosted_1", "pass")
	token := mintReadToken(t, rig.identity, 1, "did:ed25519:second-sync-collab", rig.tsURL)
	if err := od.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PullChanges(rp, actorID); err != nil {
		t.Fatalf("pull#1 via token: %v", err)
	}

	rig.invalidateToken(t)
	if err := os.WriteFile(filepath.Join(rp.LocalPath, "new.txt"), []byte("second-push"), 0o644); err != nil {
		t.Fatal(err)
	}
	rp2, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.PushChanges(rp2)
	if err != nil {
		t.Fatalf("push after token invalidation must recover via settings pair, got: %v", err)
	}
	if n < 1 {
		t.Fatalf("push sent %d changes, want >=1", n)
	}
	pending, err := rig.d.GetPendingChanges(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("custodian pending changes = %d, want 1 parked from recovered push", len(pending))
	}
}

// TestHostedPullRecoversStaleRowPairViaSettingsPair is the owner-log branch
// verbatim: the row carries a complete-but-stale Basic pair, the settings
// pair is the custodian-issued current one, and every pull answers 401
// "invalid credentials" forever because the settings fallback only fired
// for incomplete row pairs.
func TestHostedPullRecoversStaleRowPairViaSettingsPair(t *testing.T) {
	rig := bootSecondSyncCustodian(t, true)
	od, c, rp, actorID := rig.freshClient(t, "hosted_1", "stale-pass")
	setClientSettingsPair(t, od, "hosted_1", "pass")

	if _, err := c.PullChanges(rp, actorID); err != nil {
		t.Fatalf("pull with stale row pair must recover via settings pair, got: %v", err)
	}
	stored, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Username != "hosted_1" || stored.Password != "pass" {
		t.Fatalf("row pair after recovery = %q/%q, want settings pair persisted", stored.Username, stored.Password)
	}
}

// TestHostedPullWrongSettingsPairStill401 is the INV-12 fence: recovery may
// only replay credentials already stored on this node; when the settings
// pair is also wrong the custodian's 401 must surface honestly.
func TestHostedPullWrongSettingsPairStill401(t *testing.T) {
	rig := bootSecondSyncCustodian(t, true)
	_, c, rp, actorID := rig.freshClient(t, "hosted_1", "stale-pass")
	od := c.Database
	setClientSettingsPair(t, od, "hosted_1", "wrong-pass")

	_, err := c.PullChanges(rp, actorID)
	if err == nil {
		t.Fatal("wrong settings password must not produce a fake recovery success")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("wrong-password pull error = %v, want the custodian 401 surfaced", err)
	}
}

// TestHostedPullTokenOnlyNoFallbackPairStill401 pins the preserved refusal:
// a token-only row with NO settings pair keeps its token and surfaces the
// 401 honestly (23.19-fix) instead of dropping its only credential.
func TestHostedPullTokenOnlyNoFallbackPairStill401(t *testing.T) {
	rig := bootSecondSyncCustodian(t, false)
	od, c, rp, actorID := rig.freshClient(t, "", "")
	token := mintReadToken(t, rig.identity, 1, "did:ed25519:second-sync-collab", rig.tsURL)
	if err := od.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PullChanges(rp, actorID); err != nil {
		t.Fatalf("pull#1 via token: %v", err)
	}

	rig.invalidateToken(t)
	rp2, err := od.GetRemoteProjectByProjectID(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PullChanges(rp2, actorID); err == nil {
		t.Fatal("token-only row without any fallback pair must still surface the 401")
	}
	kept, err := od.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if kept != token {
		t.Fatal("only credential must be kept when no fallback pair exists")
	}
}
