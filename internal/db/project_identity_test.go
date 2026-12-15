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
