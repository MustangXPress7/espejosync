package db

import (
	"path/filepath"
	"testing"
)

// 23.19-fix: a custodian serving an offline-authority pull reads
// persistent_resources by the owner's project_id, while the decision matrix
// reads it by the local remote_projects.id. One space alone left the
// classification invisible at one end. The mirroring must cover both, and a
// transported mark (created_by=0, no users row) must still be listable.
func TestSyncProjectFilePathsMirrorsBothIDSpaces(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "mirrored-marks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	const ownerProjectID int64 = 77
	if err := d.AddRemoteProject("http://custodian:9091", "media", ownerProjectID, t.TempDir(), "rw", "sync_user", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://custodian:9091", ownerProjectID)
	if err != nil || rp == nil {
		t.Fatalf("GetRemoteProject: %v", err)
	}
	if int64(rp.ID) == ownerProjectID {
		t.Fatal("fixture needs different local and owner ids to exercise the gap")
	}

	paths := []string{"clips/cut.prproj"}
	if err := d.SyncProjectFilePaths(paths, int64(rp.ID), ownerProjectID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{int64(rp.ID), ownerProjectID} {
		marked, err := d.IsProjectFileMarked(id, paths[0])
		if err != nil || !marked {
			t.Fatalf("project_file mark invisible for id %d: marked=%v err=%v", id, marked, err)
		}
	}
	marks, err := d.ListPersistent(ownerProjectID)
	if err != nil || len(marks) != 1 {
		t.Fatalf("ListPersistent(owner id) = %d rows, err=%v; want 1", len(marks), err)
	}
	if marks[0].Kind != PersistentKindProjectFile || marks[0].ResourcePath != paths[0] {
		t.Fatalf("unexpected transported mark: %+v", marks[0])
	}

	// An owner unmark must clear both spaces, not just one.
	if err := d.SyncProjectFilePaths(nil, int64(rp.ID), ownerProjectID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{int64(rp.ID), ownerProjectID} {
		marked, err := d.IsProjectFileMarked(id, paths[0])
		if err != nil || marked {
			t.Fatalf("stale project_file mark for id %d: marked=%v err=%v", id, marked, err)
		}
	}
}
