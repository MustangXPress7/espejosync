package db

import (
	"path/filepath"
	"testing"
)

// 22.6-B3: the "mystery" remote project — a row the user sees as a card with
// nothing but an IP on it. These tests pin the three database-level rules that
// stop it from being created, from being overwritten blank, and from surviving
// a sweep when it holds nothing.

// seedRemoteProject creates a remote project row and returns its id.
func seedRemoteProject(t *testing.T, d *Database, serverURL, name string, projectID int64) int {
	t.Helper()
	if err := d.AddRemoteProject(serverURL, name, projectID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, projectID)
	if err != nil {
		t.Fatal(err)
	}
	return rp.ID
}

// A name of spaces is blank to a human but not to `name = ''`, so it would slip
// through every emptiness check and still render as an empty card title.
func TestAddRemoteProjectTrimsName(t *testing.T) {
	d := newTrashDB(t)
	id := seedRemoteProject(t, d, "http://10.0.0.5:8080", "   ", 11)

	rp, err := d.GetRemoteProjectByID(int64(id))
	if err != nil {
		t.Fatal(err)
	}
	if rp.ProjectName != "" {
		t.Fatalf("stored name = %q, want it trimmed to empty", rp.ProjectName)
	}
}

// The bug that manufactures the card: every reconnect caller passes a name it
// may not actually have, and the UPDATE used to write whatever it was given —
// so a re-join whose handshake carried no name erased the good one.
func TestUpdateRemoteProjectConnectionKeepsExistingNameWhenBlank(t *testing.T) {
	d := newTrashDB(t)
	id := seedRemoteProject(t, d, "http://10.0.0.5:8080", "Cortaje Final", 11)

	err := d.UpdateRemoteProjectConnection(int64(id), "http://10.0.0.9:8080", "", "/renders", "rw", "u2", "p2", "", 0)
	if err != nil {
		t.Fatal(err)
	}

	rp, err := d.GetRemoteProjectByID(int64(id))
	if err != nil {
		t.Fatal(err)
	}
	if rp.ProjectName != "Cortaje Final" {
		t.Fatalf("name = %q, want the stored name preserved", rp.ProjectName)
	}
	// Everything else in the retarget must still land, or the row would keep
	// pointing at the old owner forever.
	if rp.ServerURL != "http://10.0.0.9:8080" {
		t.Fatalf("server_url = %q, want the new URL", rp.ServerURL)
	}
	if rp.Username != "u2" || rp.Password != "p2" {
		t.Fatalf("credentials = %q/%q, want u2/p2", rp.Username, rp.Password)
	}
}

func TestUpdateRemoteProjectConnectionRenamesWhenGivenAName(t *testing.T) {
	d := newTrashDB(t)
	id := seedRemoteProject(t, d, "http://10.0.0.5:8080", "Nombre Viejo", 11)

	if err := d.UpdateRemoteProjectConnection(int64(id), "http://10.0.0.5:8080", "  Nombre Nuevo  ", "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByID(int64(id))
	if err != nil {
		t.Fatal(err)
	}
	if rp.ProjectName != "Nombre Nuevo" {
		t.Fatalf("name = %q, want %q (trimmed)", rp.ProjectName, "Nombre Nuevo")
	}
}

// The repair is one-way on purpose: the owner's name fills a blank, but a name
// that already exists is never touched. A stale repair must not rename a
// project the user has since re-joined under a new name.
func TestSetRemoteProjectNameOnlyFillsBlank(t *testing.T) {
	d := newTrashDB(t)
	blank := seedRemoteProject(t, d, "http://10.0.0.5:8080", "", 11)
	named := seedRemoteProject(t, d, "http://10.0.0.6:8080", "Ya Tiene Nombre", 12)

	updated, err := d.SetRemoteProjectName(int64(blank), "Media")
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Fatal("blank row was not updated")
	}
	updated, err = d.SetRemoteProjectName(int64(named), "Otro Nombre")
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("named row was overwritten — the repair must only fill a blank")
	}

	rp, _ := d.GetRemoteProjectByID(int64(blank))
	if rp.ProjectName != "Media" {
		t.Fatalf("blank row name = %q, want %q", rp.ProjectName, "Media")
	}
	rp, _ = d.GetRemoteProjectByID(int64(named))
	if rp.ProjectName != "Ya Tiene Nombre" {
		t.Fatalf("named row name = %q, want it untouched", rp.ProjectName)
	}
}

func TestSetRemoteProjectNameIgnoresBlankInput(t *testing.T) {
	d := newTrashDB(t)
	id := seedRemoteProject(t, d, "http://10.0.0.5:8080", "", 11)

	updated, err := d.SetRemoteProjectName(int64(id), "   ")
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("a blank name was written — it would restore the very card this fixes")
	}
}

// Only rows that hold nothing are offered to the sweep. A nameless row with a
// local folder or a manifest is a real project that simply lost its name, and
// the sync-side repair is the right answer for it, not deletion.
func TestListOrphanRemoteProjectsOnlyReturnsInertRows(t *testing.T) {
	d := newTrashDB(t)
	leftover := seedRemoteProject(t, d, "http://10.0.0.5:8080", "", 11)
	withFolder := seedRemoteProject(t, d, "http://10.0.0.6:8080", "", 12)
	synced := seedRemoteProject(t, d, "http://10.0.0.7:8080", "", 13)
	named := seedRemoteProject(t, d, "http://10.0.0.8:8080", "Proyecto Bueno", 14)
	blankSpaces := seedRemoteProject(t, d, "http://10.0.0.9:8080", " ", 15)

	if err := d.UpdateRemoteProjectLocalPath(int64(withFolder), filepath.Join(t.TempDir(), "copia")); err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectManifests(int64(synced), `{"a":1}`, ""); err != nil {
		t.Fatal(err)
	}

	orphans, err := d.ListOrphanRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]bool{}
	for _, o := range orphans {
		got[o.ID] = true
	}
	if !got[leftover] {
		t.Error("the inert leftover was not reported as an orphan")
	}
	if !got[blankSpaces] {
		t.Error("a whitespace-only name is blank on screen and must be treated as one")
	}
	if got[withFolder] {
		t.Error("a nameless row with a local folder was offered for deletion — it has content behind it")
	}
	if got[synced] {
		t.Error("a nameless row that already synced was offered for deletion — it can be renamed from the owner")
	}
	if got[named] {
		t.Error("a properly named project was reported as an orphan")
	}
}


