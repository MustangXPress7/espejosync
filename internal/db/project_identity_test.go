package db

// G-24.15-5A: the local project_id is not a global identity. Two owners may
// each have a project 1 on the same custodian, so the identity that travels in
// tokens, settings and remote rows must be a stable global id. These tests are
// the executable specification written RED before any production change.

import (
	"strings"
	"testing"
)

func TestProjectIdentityBackfill(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	owner, err := d.CreateUser("identity_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.CreateProject("identity-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// A freshly created project must carry a non-empty, stable global identity.
	// RED: projects.global_id does not exist yet — the local integer is the only
	// key today, which is the collision this plan closes.
	var gid string
	if err := d.QueryRow(`SELECT global_id FROM projects WHERE id = ?`, p.ID).Scan(&gid); err != nil {
		t.Fatalf("projects.global_id missing (local id used as global identity): %v", err)
	}
	if strings.TrimSpace(gid) == "" {
		t.Fatal("projects.global_id must be non-empty")
	}

	// Reading twice must yield the same value (idempotent backfill / creation).
	var again string
	if err := d.QueryRow(`SELECT global_id FROM projects WHERE id = ?`, p.ID).Scan(&again); err != nil || again != gid {
		t.Fatalf("projects.global_id not stable: %q vs %q, err=%v", gid, again, err)
	}

	// A remote row for that local project backfills from the project's global id.
	if err := d.AddRemoteProject("http://127.0.0.1:9595", "identity-project", p.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	var remoteGlobal string
	if err := d.QueryRow(`SELECT global_project_id FROM remote_projects WHERE project_id = ?`, p.ID).Scan(&remoteGlobal); err != nil {
		t.Fatalf("remote_projects.global_project_id missing: %v", err)
	}
	if remoteGlobal != gid {
		t.Fatalf("remote global id %q != project global id %q", remoteGlobal, gid)
	}

	// An orphan row (no matching local project) must stay empty — no invented id.
	if err := d.AddRemoteProject("http://127.0.0.1:9596", "orphan", 987654, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	var orphanGlobal string
	if err := d.QueryRow(`SELECT global_project_id FROM remote_projects WHERE project_id = ?`, 987654).Scan(&orphanGlobal); err != nil {
		t.Fatal(err)
	}
	if orphanGlobal != "" {
		t.Fatalf("orphan remote row must keep an empty global id, got %q", orphanGlobal)
	}

	// The mechanical schema version still tracks the slice length.
	if v := d.SchemaVersion(); v != len(migrations) {
		t.Fatalf("SchemaVersion = %d, want len(migrations) = %d", v, len(migrations))
	}
}

// Regression (hosted indicator dead after v64): the list/single loaders did
// not select global_project_id, so every reader that keys the hosted pair by
// the row's global identity silently fell back to the legacy local key —
// which v64 deleted — and hosted_confirmed never read true.
func TestRemoteProjectLoadersCarryGlobalID(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	owner, err := d.CreateUser("loader_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.CreateProject("loader-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	gid, err := d.GlobalIDForProject(p.ID)
	if err != nil || strings.TrimSpace(gid) == "" {
		t.Fatalf("project global id = %q err=%v", gid, err)
	}
	if err := d.AddRemoteProject("http://127.0.0.1:9595", "loader-project", p.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}

	check := func(name string, rows []RemoteProject, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(rows) != 1 {
			t.Fatalf("%s: got %d rows, want 1", name, len(rows))
		}
		if rows[0].GlobalProjectID != gid {
			t.Fatalf("%s: GlobalProjectID = %q, want %q", name, rows[0].GlobalProjectID, gid)
		}
	}

	list, err := d.ListRemoteProjects()
	check("ListRemoteProjects", list, err)
	byOwner, err := d.ListRemoteProjectsByOwner(owner.ID, -1)
	check("ListRemoteProjectsByOwner", byOwner, err)
	collab, err := d.ListCollaboratorRemoteProjects()
	check("ListCollaboratorRemoteProjects", collab, err)

	one, err := d.GetRemoteProject("http://127.0.0.1:9595", p.ID)
	if err != nil || one.GlobalProjectID != gid {
		t.Fatalf("GetRemoteProject GlobalProjectID = %q err=%v, want %q", one.GlobalProjectID, err, gid)
	}
	byID, err := d.GetRemoteProjectByID(int64(one.ID))
	if err != nil || byID.GlobalProjectID != gid {
		t.Fatalf("GetRemoteProjectByID GlobalProjectID = %q err=%v, want %q", byID.GlobalProjectID, err, gid)
	}
}

// Regression: SetRemoteProjectGlobalID refused to overwrite the id that
// AddRemoteProject prefilled from a LOCAL project row. On a node whose local
// id collides with the authority's project id, that prefill names a
// different project, so the authority-signed identity never landed and
// reconnect/pulls keyed by it missed the row. The signed identity wins.
func TestSetRemoteProjectGlobalIDOverwritesPrefill(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	owner, err := d.CreateUser("overwrite_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.CreateProject("overwrite-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const localGid = "local-colliding-gid"
	if _, err := d.conn.Exec(`UPDATE projects SET global_id = ? WHERE id = ?`, localGid, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://127.0.0.1:9595", "overwrite-project", p.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://127.0.0.1:9595", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.GlobalProjectID != localGid {
		t.Fatalf("prefill = %q, want %q", rp.GlobalProjectID, localGid)
	}
	const authorityGid = "authority-signed-gid"
	if err := d.SetRemoteProjectGlobalID(int64(rp.ID), authorityGid); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if got.GlobalProjectID != authorityGid {
		t.Fatalf("after signed bind GlobalProjectID = %q, want %q", got.GlobalProjectID, authorityGid)
	}
}

// Regression: on a custodian whose local project id collides with the hosted
// project's id on the authority, GetHostedProjectOwnerDID resolved only the
// custodian's OWN global identity, missed its (absent) binding, and never
// tried the remote row's signed identity — so owner-scoped serving
// (member_added delivery) stayed closed. The remote row is the next
// candidate before legacy keys.
func TestHostedOwnerDIDResolvesViaRemoteRowGlobalOnCollision(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	owner, err := d.CreateUser("collision_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.CreateProject("collision-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const localGid = "custodian-own-gid"
	if _, err := d.conn.Exec(`UPDATE projects SET global_id = ? WHERE id = ?`, localGid, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://127.0.0.1:9595", "collision-project", p.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://127.0.0.1:9595", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	const authorityGid = "authority-gid"
	if err := d.SetRemoteProjectGlobalID(int64(rp.ID), authorityGid); err != nil {
		t.Fatal(err)
	}
	const ownerDID = "did:ed25519:authority-owner-collision"
	if err := d.SetHostedProjectOwnerDIDGlobal(authorityGid, ownerDID); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetHostedProjectOwnerDID(p.ID)
	if err != nil {
		t.Fatalf("GetHostedProjectOwnerDID: %v", err)
	}
	if got != ownerDID {
		t.Fatalf("owner DID = %q, want %q (remote row candidate)", got, ownerDID)
	}
}

// Regression (Break A): custodian-minted hosted users are named
// hosted_<global id> — 43 chars for a UUID — but username validation capped
// every name at 32, so creating the pair failed and the accept emitted an
// empty pair. The hosted_ namespace is admitted at its full length; generic
// over-long names stay rejected.
func TestHostedPrefixedUsernameAccepted(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	const gid = "123e4567-e89b-12d3-a456-426614174000"
	hosted := "hosted_" + gid
	if len(hosted) <= 32 {
		t.Fatalf("fixture hosted username %q must exceed the generic bound", hosted)
	}
	if _, err := d.CreateUser(hosted, "pass", "user", 0); err != nil {
		t.Fatalf("hosted_<uuid> user rejected: %v", err)
	}
	if _, err := d.CreateUser(strings.Repeat("a", 33), "pass", "user", 0); err == nil {
		t.Fatal("generic 33-char username accepted, want rejection")
	}
}
