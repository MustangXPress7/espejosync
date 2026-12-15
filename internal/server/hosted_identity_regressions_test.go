package server

// Regressions from the post-24.15-14 UAT round:
//   - the custodian could not mint the hosted pair for a global-keyed
//     project (hosted_<uuid> failed username validation), so the accept
//     emitted an empty pair and "En servidor" never confirmed;
//   - LAN healing resolved the OWNER's DID and persisted its address into
//     hosted rows that point at the custodian, stranding pulls on the
//     (possibly off) authority;
//   - the custodian's own hosting accept parked a self-referential
//     "Se ha unido un miembro" notice that could never be delivered.

import (
	"fmt"
	"testing"
	"time"

	"espejosync/internal/db"
)

// TestEnsureHostedSyncCredentialsWithGlobalID: minting with the signed
// global identity must succeed, name the user hosted_<gid>, and store both
// halves under the global keys so the global-preferring readers find them.
func TestEnsureHostedSyncCredentialsWithGlobalID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const gid = "123e4567-e89b-12d3-a456-426614174000"
	user, pass, err := ensureHostedSyncCredentials(d, 42, gid)
	if err != nil {
		t.Fatalf("ensureHostedSyncCredentials with global id: %v", err)
	}
	if user != "hosted_"+gid {
		t.Fatalf("hosted user = %q, want hosted_<gid>", user)
	}
	if pass == "" {
		t.Fatal("hosted pass empty")
	}
	if got, _ := d.GetSetting(hostedSyncUserKeyGlobal(gid)); got != user {
		t.Fatalf("global user setting = %q, want %q", got, user)
	}
	if got, _ := d.GetSetting(hostedSyncPassKeyGlobal(gid)); got != pass {
		t.Fatalf("global pass setting = %q, want stored pass", got)
	}
	// Idempotent: a second accept reuses the same pair.
	againUser, againPass, err := ensureHostedSyncCredentials(d, 42, gid)
	if err != nil || againUser != user || againPass != pass {
		t.Fatalf("hosted pair not stable: %q/%q err=%v", againUser, againPass, err)
	}
}

// TestDidResolvedAddrSkipsHostedCustodianRow: a row whose stored URL is the
// custodian's (different origin from the owner's join-time contact URL)
// must never receive the owner's DID-resolved address — neither raced nor
// persisted. A plain row (stored URL is the owner's) still heals.
func TestDidResolvedAddrSkipsHostedCustodianRow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	op, err := d.CreateUser("heal-operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprint(op.ID)); err != nil {
		t.Fatal(err)
	}
	const projectID int64 = 43
	const ownerDID = "did:ed25519:owner-heal-gate"
	const ownerJoinURL = "http://192.0.2.99:9595" // owner's address at join time
	if _, err := d.UpsertContactByDID(op.ID, ownerDID, "Owner", "", ownerJoinURL); err != nil {
		t.Fatal(err)
	}
	if err := d.SetHostedProjectOwnerDID(projectID, ownerDID); err != nil {
		t.Fatal(err)
	}

	discovery := NewDiscoveryManager(9595)
	discovery.peers["fresh-owner"] = &DiscoveredPeer{
		DID:      ownerDID,
		IP:       "127.0.0.1",
		Port:     9595,
		LastSeen: time.Now(),
	}
	c := &SyncClient{Database: d, Discovery: discovery}

	// Hosted row: stored URL is the custodian's origin, not the owner's.
	hosted := &db.RemoteProject{ProjectID: projectID, ServerURL: "http://192.0.2.10:9595"}
	if got := c.didResolvedAddr(hosted, "192.0.2.10:9595"); got != "" {
		t.Fatalf("hosted custodian row healed to owner address %q, want no alt (custodian origin must be kept)", got)
	}
	if c.rowServesAwayFromOwner(hosted, ownerDID) != true {
		t.Fatal("rowServesAwayFromOwner(hosted) = false, want true")
	}

	// Plain row: stored URL is the owner's join-time origin (stale) — the
	// DID-resolved fresh address still applies.
	plain := &db.RemoteProject{ProjectID: projectID, ServerURL: ownerJoinURL}
	if c.rowServesAwayFromOwner(plain, ownerDID) != false {
		t.Fatal("rowServesAwayFromOwner(plain) = true, want false")
	}
	if got := c.didResolvedAddr(plain, "192.0.2.99:9595"); got == "" {
		t.Fatal("plain owner row lost its DID heal, want the fresh owner address")
	}
}

// TestEnqueueMemberAddedSkipsOwnDID: the hosting custodian registering
// itself must not park a member_added notice about itself; a real member
// (different DID) still parks exactly one idempotent row.
func TestEnqueueMemberAddedSkipsOwnDID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("member-owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("member-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const ownDID = "did:ed25519:this-custodian-node"
	if err := d.SetSetting("identity_user_id", ownDID); err != nil {
		t.Fatal(err)
	}
	countMemberAdded := func() int {
		var n int
		if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND kind = 'member_added'`, project.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	enqueueMemberAdded(d, project.ID, ownDID, ownDID)
	if got := countMemberAdded(); got != 0 {
		t.Fatalf("self member_added parked %d rows, want 0", got)
	}

	const otherDID = "did:ed25519:real-collaborator"
	enqueueMemberAdded(d, project.ID, otherDID, otherDID)
	if got := countMemberAdded(); got != 1 {
		t.Fatalf("member_added for a real member parked %d rows, want 1", got)
	}
	// Idempotent per (project, member).
	enqueueMemberAdded(d, project.ID, otherDID, otherDID)
	if got := countMemberAdded(); got != 1 {
		t.Fatalf("duplicate member_added parked %d rows total, want 1", got)
	}
}
