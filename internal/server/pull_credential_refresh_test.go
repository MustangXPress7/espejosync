package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// TestPullRefreshesStaleHostedCredentials pins the self-heal the user asked
// for instead of "re-invite to heal": handlePull hands the custodio's already
// issued hosted write pair to a token-authenticated reader. PullChanges used
// to store it only when the row had NO credentials, so a stale pair was kept
// forever and every bridge forward POST /api/sync/push 401'd — the owner never
// received the change. A differing pair from the authoritative owner must
// replace the stale one and clear the bridge auth backoff.
func TestPullRefreshesStaleHostedCredentials(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest":       sync.Manifest{}.Marshal(),
			"ops":            []sync.Op{},
			"write_username": "fresh_user",
			"write_password": "fresh_pass",
		})
	})
	owner := httptest.NewServer(mux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "stale_user", "stale_pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectInviteToken(int64(rp.ID), "signed-token"); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, user.ID); err != nil {
		t.Fatal(err)
	}
	rp2, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if rp2.Username != "fresh_user" || rp2.Password != "fresh_pass" {
		t.Fatalf("stale credentials survived the pull: user=%q pass=%q", rp2.Username, rp2.Password)
	}
}

// TestPullChangesOwnRegisterDeferredOnlyPull pins G-24.15-4E end-to-end
// (24.15-09 Task 2): the OWNER's own-register tracking row (server_url set,
// ProjectID set, NO local_path, useless ServerName username) must complete
// a deferred-only pull against the real custodian mux — no "no local
// folder" abort, no tree files written anywhere local — and that pull is
// the one that serves + acks member_added custodian-side via the Task 1
// resolver (principal: invite token addressed to the bound owner DID).
func TestPullChangesOwnRegisterDeferredOnlyPull(t *testing.T) {
	// Custodian with ONLY a remote row for the hosted project (synthetic).
	cust := newTestServerWithWiring(t)
	cd := cust.database
	cmux := http.NewServeMux()
	if err := cust.registerRoutes(cmux); err != nil {
		t.Fatal(err)
	}
	const hostedProjectID int64 = 9202
	ownerIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ownerDID := ownerIdent.UserID
	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("hosted-tree"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cd.AddRemoteProject("http://custodio.test", "hosted-proj", hostedProjectID, "/", "rw", "hosted_9202", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	crp, err := cd.GetRemoteProjectByProjectID(hostedProjectID)
	if err != nil || crp == nil {
		t.Fatalf("custodian remote row missing: %v", err)
	}
	if err := cd.UpdateRemoteProjectLocalPath(int64(crp.ID), tree); err != nil {
		t.Fatal(err)
	}
	if err := cd.SetHostedProjectOwnerDID(hostedProjectID, ownerDID); err != nil {
		t.Fatal(err)
	}
	if err := cd.AddRemoteProjectMember(hostedProjectID, nil, ownerDID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	if _, err := cd.CreateUser("hosted_9202", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	enqueueMemberAdded(cd, hostedProjectID, "did:ed25519:ownreg-subject", "Subject")
	var noticeID int64
	custEntries, err := cd.GetInboxForProject(hostedProjectID)
	if err != nil {
		t.Fatalf("custodian inbox: %v", err)
	}
	for _, e := range custEntries {
		if e.Kind == "member_added" {
			noticeID = e.ID
		}
	}
	if noticeID == 0 {
		t.Fatal("member_added notice was not parked on the custodian")
	}
	ts := httptest.NewServer(cmux)
	defer ts.Close()

	// Owner node: own-register tracking row exactly as
	// handleRemoteProjectOwnRegister writes it (username = server name,
	// empty password, no local_path) + the invite token for the owner DID.
	od := newTestDB(t)
	defer od.Close()
	ownerUser, err := od.CreateUser("ownerop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := od.AddRemoteProject(ts.URL, "hosted-proj", hostedProjectID, "/", "rw", "servidofeo", "", "", 0); err != nil {
		t.Fatal(err)
	}
	orp, err := od.GetRemoteProject(ts.URL, hostedProjectID)
	if err != nil || orp == nil {
		t.Fatalf("owner tracking row missing: %v", err)
	}
	if orp.LocalPath != "" {
		t.Fatalf("precondition: own-register row must have no local_path, got %q", orp.LocalPath)
	}
	token := mintReadToken(t, ownerIdent, hostedProjectID, ownerDID, ts.URL)
	if err := od.SetRemoteProjectInviteToken(int64(orp.ID), token); err != nil {
		t.Fatal(err)
	}
	orp2, err := od.GetRemoteProject(ts.URL, hostedProjectID)
	if err != nil {
		t.Fatal(err)
	}

	ownerDir := t.TempDir()
	c := &SyncClient{Database: od}
	if _, err := c.PullChanges(orp2, ownerUser.ID); err != nil {
		t.Fatalf("own-register PullChanges: %v", err)
	}

	// Custodian-side ack (Task 1 resolver reached through the real pull).
	inbox, err := cd.GetInboxForProject(hostedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	delivered := false
	for _, e := range inbox {
		if e.ID == noticeID && e.Status == "delivered" {
			delivered = true
		}
	}
	if !delivered {
		t.Fatalf("member_added %d not acked delivered after own-register pull: %+v", noticeID, inbox)
	}
	// Deferred-only: no tree file may be written on the owner node.
	if _, err := os.Stat(filepath.Join(ownerDir, "clip.mov")); !os.IsNotExist(err) {
		t.Fatalf("deferred-only pull wrote a tree file (stat err=%v)", err)
	}
	entries, err := filepath.Glob(filepath.Join(ownerDir, "*"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("deferred-only pull created local files: %v (err %v)", entries, err)
	}

	// Negative fence: a joined row with a complete sync pair but NO local
	// folder is not the own-register shape and keeps aborting.
	joinedNoFolder := &db.RemoteProject{
		ID: 99, ServerURL: ts.URL, ProjectID: hostedProjectID,
		Username: "collab_user", Password: "collab_pass",
	}
	if _, err := c.PullChanges(joinedNoFolder, ownerUser.ID); err == nil {
		t.Fatal("joined row without local folder must keep aborting, got nil error")
	}
}

// TestPullChangesOwnRegisterSetReadAuthFallback pins the credential order
// (24.15-09 Task 2 Test 3): token → row pair → settings hosted pair. An
// own-register row carries the useless server-name username with an empty
// password; without a stored token, setReadAuth must fall back to the
// hosted pair persisted in THIS node's settings. A stored token still wins.
func TestPullChangesOwnRegisterSetReadAuthFallback(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.SetSetting(hostedSyncUserKey(9202), "hosted_9202"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting(hostedSyncPassKey(9202), "settings-pass"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://custodio.test", "hosted-proj", 9202, "/", "rw", "servidofeo", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByProjectID(9202)
	if err != nil || rp == nil {
		t.Fatalf("own-register row missing: %v", err)
	}
	c := &SyncClient{Database: d}

	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", nil)
	c.setReadAuth(req, rp)
	user, pass, ok := req.BasicAuth()
	if !ok || user != "hosted_9202" || pass != "settings-pass" {
		t.Fatalf("settings fallback: BasicAuth = %q/%q ok=%v, want hosted pair from settings", user, pass, ok)
	}

	if err := d.SetRemoteProjectInviteToken(int64(rp.ID), "stored-token"); err != nil {
		t.Fatal(err)
	}
	req2 := httptest.NewRequest(http.MethodPost, "/api/sync/pull", nil)
	c.setReadAuth(req2, rp)
	if got := req2.Header.Get("Authorization"); got != "Bearer stored-token" {
		t.Fatalf("token must keep winning over settings pair, got %q", got)
	}
}

