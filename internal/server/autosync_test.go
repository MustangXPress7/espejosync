package server

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"espejosync/internal/db"
	"golang.org/x/crypto/bcrypt"
)

// Coverage for the tracer slice of 22.6-B1: a project that arrives via invite
// or share link transfers itself, with no user action anywhere in the path.
//
// The bug this pins had three independent causes, and each one is a separate
// assertion below:
//  1. /api/sync/* authenticates with Basic Auth only, so a remote project
//     created with blank credentials could never pull a byte.
//  2. Nothing pulled a newly accepted project on its own; the browser had to
//     press "Actualizar".
//  3. The browser tried to identify which remote project it had just created
//     by matching server_url+project_id, and a miss was silent.

// TestAutoSyncLoopPullsWithoutUserAction is the tracer: a real owner with real
// files on disk, a real remote project row, and the real loop. Nothing calls
// the pull endpoint. The files must arrive anyway.
func TestAutoSyncLoopPullsWithoutUserAction(t *testing.T) {
	o := newMoveLargeOwner(t)

	// The owner already has content. This is the whole point: the first
	// transfer is the one that must not need a button.
	ownerTree := map[string][]byte{
		"clip.mp4":       []byte("contenido del propietario"),
		"nested/seq.abc": bytes.Repeat([]byte("S"), 4096),
		"nested/b/t.abc": []byte("hijo"),
	}
	for rel, content := range ownerTree {
		full := filepath.Join(o.projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.markAutoSync(t, "clip.mp4", "nested/seq.abc", "nested/b/t.abc")
	o.addCollaboratorClient(t, localDir, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &SyncClient{Database: o.database}
	go client.AutoSyncLoop(ctx, 10*time.Millisecond)

	waitForFiles(t, localDir, ownerTree, 20*time.Second)
}

// TestAutoSyncEligibility pins the eligibility rules. A revoked share, a
// bridge (owned by the other loop) and a credential-less row must all be left
// alone — an unattended loop that overwrites a revoked folder, or retries a 401
// every minute, is worse than the bug it replaced.
//
// Note what is NOT in this table any more: the per-project "Auto-aplicar"
// toggle. It is retired (22.6), so a project with AutoApply=false is now
// eligible, exactly like one with AutoApply=true. How much of the pull lands
// unattended is decided per resource by the owner's marking, inside
// PullChanges, not by the loop's eligibility.
func TestAutoSyncEligibility(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name     string
		rp       *db.RemoteProject
		hasToken bool
		want     bool
	}{
		{"configured share with credentials", &db.RemoteProject{
			ID: 1, ServerURL: "http://owner:8080", ProjectID: 1, LocalPath: "C:\\x",
			Username: "u", Password: "p",
		}, false, true},
		{"retired toggle set to false is still eligible", &db.RemoteProject{
			ID: 2, ServerURL: "http://owner:8080", ProjectID: 2, LocalPath: "C:\\x",
			AutoApply: false, Username: "u", Password: "p",
		}, false, true},
		{"revoked share", &db.RemoteProject{
			ID: 3, ServerURL: "http://owner:8080", ProjectID: 3, LocalPath: "C:\\x",
			Username: "u", Password: "p", RevokedAt: &now,
		}, false, false},
		{"bridge owned by the other loop", &db.RemoteProject{
			ID: 4, ServerURL: "http://owner:8080", ProjectID: 4, LocalPath: "C:\\x",
			Username: "u", Password: "p", IsBridge: true,
		}, false, false},
		{"no credentials cannot authenticate", &db.RemoteProject{
			ID: 5, ServerURL: "http://owner:8080", ProjectID: 5, LocalPath: "C:\\x",
		}, false, false},
		{"token-only share with stored invite token is eligible", &db.RemoteProject{
			ID: 8, ServerURL: "http://owner:8080", ProjectID: 8, LocalPath: "C:\\x",
		}, true, true},
		{"no local folder", &db.RemoteProject{
			ID: 6, ServerURL: "http://owner:8080", ProjectID: 6,
			Username: "u", Password: "p",
		}, false, false},
		{"no server url", &db.RemoteProject{
			ID: 7, ProjectID: 7, LocalPath: "C:\\x",
			Username: "u", Password: "p",
		}, false, false},
	}
	for _, tc := range cases {
		if got := autoSyncEligible(tc.rp, tc.hasToken, false); got != tc.want {
			t.Errorf("%s: autoSyncEligible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAutoSyncEligibleOwnRegisterShape pins 24.15-09 Task 2 Test 1: the
// owner's own-register tracking row (server_url present, LocalPath empty,
// not revoked, not bridge, useless server-name username) is eligible for
// a deferred-only pull when a stored token OR the settings hosted pair
// is usable — and never without any credential, when revoked, or when
// bridge. A joined row (complete pair, no folder) stays ineligible.
func TestAutoSyncEligibleOwnRegisterShape(t *testing.T) {
	now := time.Now()
	ownRegister := func() *db.RemoteProject {
		return &db.RemoteProject{
			ID: 21, ServerURL: "http://custodio:9595", ProjectID: 21,
			Username: "servidofeo", // server display name, empty password
		}
	}
	cases := []struct {
		name       string
		mutate     func(rp *db.RemoteProject)
		hasToken   bool
		hasHosted  bool
		want       bool
	}{
		{"own-register with hosted settings pair", func(rp *db.RemoteProject) {}, false, true, true},
		{"own-register with stored token", func(rp *db.RemoteProject) {}, true, false, true},
		{"own-register without any credential", func(rp *db.RemoteProject) {}, false, false, false},
		{"own-register revoked", func(rp *db.RemoteProject) { rp.RevokedAt = &now }, false, true, false},
		{"own-register bridge", func(rp *db.RemoteProject) { rp.IsBridge = true }, false, true, false},
		{"joined complete pair without folder", func(rp *db.RemoteProject) {
			rp.Username, rp.Password = "collab_user", "collab_pass"
		}, false, true, false},
	}
	for _, tc := range cases {
		rp := ownRegister()
		tc.mutate(rp)
		if got := autoSyncEligible(rp, tc.hasToken, tc.hasHosted); got != tc.want {
			t.Errorf("%s: autoSyncEligible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestPullChangesRefusesConcurrentPull pins the in-flight guard. The auto-sync
// loop and a user pressing "Actualizar" both reach PullChanges; two applies
// over one folder is how a first sync ends up split across .espejosync/inbox
// and .espejosync/download with neither copy complete.
func TestPullChangesRefusesConcurrentPull(t *testing.T) {
	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)
	client := &SyncClient{Database: o.database}

	if !client.beginPull(int64(rp.ID)) {
		t.Fatal("first pull must be allowed")
	}
	if client.beginPull(int64(rp.ID)) {
		t.Fatal("a second concurrent pull of the same project must be refused")
	}
	client.endPull(int64(rp.ID))
	if !client.beginPull(int64(rp.ID)) {
		t.Fatal("pull must be allowed again once the first one finished")
	}
	client.endPull(int64(rp.ID))
}

// TestEnsureSyncCredentialNeverTouchesARealLogin is the safety pin for the
// same-server invite path. The obvious implementation — reuse
// EnsureCollaboratorUser — matches an existing member on (project, folder,
// access) and ROTATES that user's password. If the accepting user were already
// a member of that exact tuple, accepting an invitation would lock them out of
// EspejoSync entirely. This test fails loudly if that ever comes back.
func TestEnsureSyncCredentialNeverTouchesARealLogin(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, ownerID, collabID, _ := setupProject(t, d)

	// The accepting user is already a member of / with rw — the exact tuple
	// EnsureCollaboratorUser would adopt and re-password.
	if err := d.AddProjectMember(projectID, collabID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	before, err := d.GetUserByID(collabID)
	if err != nil {
		t.Fatal(err)
	}

	creds, err := d.EnsureSyncCredential(projectID, "/")
	if err != nil {
		t.Fatal(err)
	}
	if creds.UserID == collabID || creds.UserID == ownerID {
		t.Fatalf("sync credential adopted a real account (user %d)", creds.UserID)
	}

	after, err := d.GetUserByID(collabID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash != before.PasswordHash {
		t.Fatal("accepting an invite changed the real user's password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(after.PasswordHash), []byte("pass")); err != nil {
		t.Fatalf("the real user's original password no longer works: %v", err)
	}

	// The minted secret must actually authenticate: it is what the sync
	// client will present to /api/sync/*.
	minted, err := d.GetUser(creds.Username)
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(minted.PasswordHash), []byte(creds.Password)); err != nil {
		t.Fatalf("the minted credential does not match its stored hash: %v", err)
	}
}

// TestEnsureSyncCredentialIsStable pins the reuse rule: the same project+folder
// must not accumulate a new account on every re-accept, and the secret must be
// STABLE so a copy already stored in a remote_projects row stays valid across
// re-mints. Rotating on every mint desynchronised the bridge credentials and
// produced 401 "invalid credentials" (D-23.5-8'). Different folders still get
// different accounts.
func TestEnsureSyncCredentialIsStable(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, _, _, _ := setupProject(t, d)

	first, err := d.EnsureSyncCredential(projectID, "/footage")
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.EnsureSyncCredential(projectID, "/footage")
	if err != nil {
		t.Fatal(err)
	}
	if first.UserID != second.UserID {
		t.Fatalf("re-accepting created a second account: %d then %d", first.UserID, second.UserID)
	}
	if first.Password != second.Password {
		t.Fatal("the sync secret must be stable across re-mints (no rotation)")
	}
	// The minted secret must actually authenticate.
	minted, err := d.GetUser(second.Username)
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(minted.PasswordHash), []byte(second.Password)); err != nil {
		t.Fatalf("the minted credential does not match its stored hash: %v", err)
	}
	other, err := d.EnsureSyncCredential(projectID, "/audio")
	if err != nil {
		t.Fatal(err)
	}
	if other.UserID == first.UserID {
		t.Fatal("different folders must not share one sync account")
	}
}

// TestSyncCredentialHiddenFromMemberRoster: the machine account is plumbing.
// Listing it as a collaborator the user cannot remove, rename or explain is
// noise, and it would be counted as a member against any quota.
func TestSyncCredentialHiddenFromMemberRoster(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, ownerID, collabID, _ := setupProject(t, d)
	creds, err := d.EnsureSyncCredential(projectID, "/")
	if err != nil {
		t.Fatal(err)
	}
	// The sync account really is a member — it must be, or the pull is denied.
	if err := d.AddProjectMember(projectID, creds.UserID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	members, err := d.GetProjectMembers(projectID, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.UserID == creds.UserID {
			t.Fatalf("sync account %q must not appear in the member roster", m.Username)
		}
	}
	var sawRealUser bool
	for _, m := range members {
		if m.UserID == collabID {
			sawRealUser = true
		}
	}
	if !sawRealUser {
		t.Fatal("hiding the sync account must not hide real members")
	}
}

func waitForFiles(t *testing.T, dir string, want map[string][]byte, budget time.Duration) {
	t.Helper()
	deadline := time.Now().Add(budget)
	for {
		missing := ""
		for rel, content := range want {
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				missing = rel + " (ausente)"
				break
			}
			if !bytes.Equal(got, content) {
				missing = rel + " (contenido distinto)"
				break
			}
		}
		if missing == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("auto-sync no escribió los archivos en %s: %s", budget, missing)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
