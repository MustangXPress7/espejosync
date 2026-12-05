package db

import (
	"path/filepath"
	"strings"
	"testing"
)

// Coverage for 22.6-B2 at the database layer: removing a remote project must
// remove every row that only existed to serve it.
//
// The old DeleteRemoteProject deleted incoming_changes and the row itself, and
// left five kinds of residue behind. Each residue here is one a user can hit:
// an unreadable inbox after re-joining, a backup row they can neither restore
// nor delete, a manifest that makes a re-joined project look already-current.
//
// 22.11-02 (F-04 row scope): the fixture separates the id spaces the old one
// conflated. The remote row points at owner project P, but the serving rows
// live under the row's own keys: inbox rows under the remote row id, queue
// and cache rows under the local mirror project M linked through the
// remote-scoped bridge state. The purge must take exactly those and nothing
// else — in particular not the pending review rows of local project P or of
// unrelated project Q, which share nothing with the share but their number.

// purgeFixture is a remote project with one row of every dependent table.
type purgeFixture struct {
	d        *Database
	rp       *RemoteProject
	mirrorID int64
	changeID int64
	backupID int64
}

func newPurgeFixture(t *testing.T) *purgeFixture {
	t.Helper()
	d, err := New(filepath.Join(t.TempDir(), "purge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })

	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("owner-side", "", "", user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner:8080", "owner-side", proj.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The row's local mirror project: queue and cache rows served for this
	// share live under THIS id, reached through the remote-scoped state.
	mirror, err := d.CreateProject("mirror-local", "", "", user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetBridgeStateRemote(&BridgeState{
		ProjectID:        proj.ID,
		RemoteProjectID:  int64(rp.ID),
		BridgeInstanceID: "bridge-1",
		LocalProjectID:   mirror.ID,
	}); err != nil {
		t.Fatal(err)
	}

	changeID, err := d.CreateIncomingChange(int64(rp.ID), "upload", "a.mp4", "a.mp4", 10, 0, "hash-a")
	if err != nil {
		t.Fatal(err)
	}
	// local_backups hangs off incoming_change_id with no ON DELETE: this is the
	// orphan the old delete left behind, pointing at a change that no longer
	// exists and naming a .espejosync copy nothing can reach any more.
	backupID, err := d.CreateLocalBackup(proj.ID, "a.mp4", ".espejosync/backup/x/a.mp4", "recurso", "overwrite", 10, &changeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddTrashItem(TrashItem{
		ProjectID: proj.ID, UserID: user.ID, RemoteProjectID: int64(rp.ID),
		OriginalPath: "b.mp4", TrashPath: ".espejosync/trash/b.mp4", Size: 20,
	}); err != nil {
		t.Fatal(err)
	}
	// Pending review rows belong to LOCAL projects (owner-side review queue
	// from handlePush/handleUpload on this node). Neither the share's owner
	// number nor the purge may claim them: the local project's own row and
	// an unrelated project's row both survive the purge below.
	if err := d.CreatePendingChange(proj.ID, user.ID, "upload", "c.mp4", "c.mp4", ""); err != nil {
		t.Fatal(err)
	}
	unrelated, err := d.CreateProject("unrelated-local", "", "", user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CreatePendingChange(unrelated.ID, user.ID, "upload", "q.mp4", "q.mp4", ""); err != nil {
		t.Fatal(err)
	}
	if err := d.EnqueueBridgePush(mirror.ID, "inst-a", "inst-b", `{"path":"d.mp4"}`, 1); err != nil {
		t.Fatal(err)
	}
	// A queue row for the unrelated project proves the purge scopes to the
	// mirror instead of sweeping the table.
	if err := d.EnqueueBridgePush(unrelated.ID, "inst-a", "inst-b", `{"path":"q.mp4"}`, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectManifestCache(mirror.ID, `{"a.mp4":"hash-a"}`); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectManifestCache(unrelated.ID, `{"q.mp4":"hash-q"}`); err != nil {
		t.Fatal(err)
	}

	return &purgeFixture{d: d, rp: rp, mirrorID: mirror.ID, changeID: changeID, backupID: backupID}
}

// rowCounts is the independent check: it does not go through
// CountRemoteProjectResidue, so a bug in the preview cannot hide a bug in the
// purge.
func (f *purgeFixture) rowCounts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range []string{
		"incoming_changes", "local_backups", "trash_items",
		"pending_changes", "bridge_queues", "project_manifest_cache", "bridge_state", "remote_projects",
	} {
		var n int
		query := "SELECT COUNT(*) FROM " + table
		if table == "bridge_queues" {
			// The bridge writer now lives in parking; the legacy table stays
			// empty. Keep the report key so the fixture expectations read the
			// same, but count the canonical rows.
			query = "SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues'"
		} else if table == "pending_changes" {
			// Same for the owner review queue.
			query = "SELECT COUNT(*) FROM parking WHERE source = 'pending_changes'"
		} else if table == "incoming_changes" {
			// Same for the collaborator incoming queue.
			query = "SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes'"
		}
		if err := f.d.conn.QueryRow(query).Scan(&n); err != nil {
			// A table the test itself dropped reads as absent, not as a
			// failure. Report it as 0 so callers can skip it.
			if strings.Contains(err.Error(), "no such table") {
				continue
			}
			t.Fatalf("count %s: %v", table, err)
		}
		if n == 0 {
			continue
		}
		out[table] = n
	}
	return out
}

// seedCounts is the exact seeded inventory: separated id spaces mean the
// tables no longer hold one row each.
func (f *purgeFixture) seedCounts() map[string]int {
	return map[string]int{
		"incoming_changes":       1,
		"local_backups":          1,
		"trash_items":            1,
		"pending_changes":        2,
		"bridge_queues":          2,
		"project_manifest_cache": 2,
		"bridge_state":           1,
		"remote_projects":        1,
	}
}

func (f *purgeFixture) seedCheck(t *testing.T) {
	t.Helper()
	counts := f.rowCounts(t)
	want := f.seedCounts()
	if len(counts) != len(want) {
		t.Fatalf("fixture incomplete, expected %v, got %v", want, counts)
	}
	for table, n := range want {
		if counts[table] != n {
			t.Fatalf("fixture incomplete, expected %v, got %v", want, counts)
		}
	}
}

// TestPurgeRemoteProjectClearsEveryDependentRow is the tracer. One purge, every
// residue gone. If any of these rows survives, the user re-joins the same
// project later and meets a stale inbox, an unrestorable backup, or a manifest
// that says the folder is already up to date. The local pending queues and the
// unrelated project's rows are not residues: they survive.
func TestPurgeRemoteProjectClearsEveryDependentRow(t *testing.T) {
	f := newPurgeFixture(t)
	f.seedCheck(t)

	report, err := f.d.PurgeRemoteProject(f.rp)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total() != 7 {
		t.Fatalf("purge reported %d rows, want 7: %+v", report.Total(), report)
	}
	if report.PendingChanges != 0 {
		t.Fatalf("purge must not take local pending rows: %+v", report)
	}
	if report.BridgeState != 1 {
		t.Fatalf("purge must take the row's bridge_state registration: %+v", report)
	}

	left := f.rowCounts(t)
	wantLeft := map[string]int{"pending_changes": 2, "bridge_queues": 1, "project_manifest_cache": 1}
	if len(left) != len(wantLeft) {
		t.Fatalf("purge left wrong rows behind: got %v, want %v", left, wantLeft)
	}
	for table, n := range wantLeft {
		if left[table] != n {
			t.Fatalf("purge left wrong rows behind: got %v, want %v", left, wantLeft)
		}
	}
	// The surviving queue/cache rows are the unrelated project's, not the mirror's.
	queued, err := f.d.GetQueuedBridgeItems(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0].Payload != `{"path":"q.mp4"}` {
		t.Fatalf("expected only the unrelated queue row to survive, got %+v", queued)
	}
	if _, err := f.d.GetProjectManifestCache(f.mirrorID); err == nil {
		t.Fatal("the purged mirror's cache must be gone")
	}
	// F-06: the row's own bridge_state registration goes with the row — no
	// orphan left for a later re-join to trip over.
	if _, err := f.d.GetBridgeStateByRemote(int64(f.rp.ID)); err == nil {
		t.Fatal("the purged row's bridge_state must be gone")
	}
}

// TestPurgeRemoteProjectIsTransactional: a purge that half-completes is worse
// than one that fails, because the project looks removed but still has an inbox
// nobody can reach. Everything runs in one transaction, so a failure anywhere
// leaves it fully intact.
func TestPurgeRemoteProjectIsTransactional(t *testing.T) {
	f := newPurgeFixture(t)
	f.seedCheck(t)

	// Force a mid-sequence failure with an ABORT trigger on one of the parking
	// deletes the purge performs. The earlier deletes must roll back with it.
	if _, err := f.d.conn.Exec(`CREATE TRIGGER fail_bridge_purge BEFORE DELETE ON parking
		WHEN OLD.source = 'bridge_queues'
		BEGIN SELECT RAISE(ABORT, 'forced purge failure'); END`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.d.conn.Exec(`DROP TRIGGER IF EXISTS fail_bridge_purge`) })
	if _, err := f.d.PurgeRemoteProject(f.rp); err == nil {
		t.Fatal("purge must fail when a dependent delete is aborted")
	}

	want := f.seedCounts()
	for table, n := range f.rowCounts(t) {
		if want[table] != n {
			t.Errorf("failed purge left the database half-cleaned: %s has %d rows, want %d", table, n, want[table])
		}
	}
	if _, err := f.d.GetRemoteProjectByID(int64(f.rp.ID)); err != nil {
		t.Errorf("a failed purge must leave the remote project in place: %v", err)
	}
}

// TestCountRemoteProjectResidueMatchesPurge: the numbers the confirm dialog
// shows must be the numbers the purge removes. A preview that undercounts turns
// the dialog into a lie the user discovers afterwards.
func TestCountRemoteProjectResidueMatchesPurge(t *testing.T) {
	f := newPurgeFixture(t)

	counted, err := f.d.CountRemoteProjectResidue(f.rp)
	if err != nil {
		t.Fatal(err)
	}
	if counted.Total() != 7 {
		t.Fatalf("preview counted %d rows, want 7: %+v", counted.Total(), counted)
	}
	report, err := f.d.PurgeRemoteProject(f.rp)
	if err != nil {
		t.Fatal(err)
	}
	if counted != report {
		t.Fatalf("preview %+v disagrees with what the purge removed %+v", counted, report)
	}
}

// TestPurgeRemoteProjectKeepsOtherProjectsData: the purge is scoped to one
// remote project. Two instances can hold remote projects for the same owner
// project on different folders, and a purge must not take the neighbour's
// state with it.
func TestPurgeRemoteProjectKeepsOtherProjectsData(t *testing.T) {
	f := newPurgeFixture(t)

	// A second remote project for the same owner project, plus a second
	// incoming change and backup that belong to it.
	if err := f.d.AddRemoteProject("http://otro:9090", "otro", f.rp.ProjectID, "/sub", "r", "otro", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	other, err := f.d.GetRemoteProject("http://otro:9090", f.rp.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	otherChange, err := f.d.CreateIncomingChange(int64(other.ID), "upload", "z.mp4", "z.mp4", 10, 0, "hash-z")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.CreateLocalBackup(f.rp.ProjectID, "z.mp4", ".espejosync/backup/x/z.mp4", "recurso", "overwrite", 10, &otherChange); err != nil {
		t.Fatal(err)
	}
	// The neighbour is a mirror too: its own bridge_state registration must
	// survive the purge of the first row (F-06 keys to the removed row only).
	otherUser, err := f.d.CreateUser("otro-user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	otherMirror, err := f.d.CreateProject("otro-mirror", "", "", otherUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.d.SetBridgeStateRemote(&BridgeState{
		ProjectID:        f.rp.ProjectID,
		RemoteProjectID:  int64(other.ID),
		BridgeInstanceID: "bridge-otro",
		LocalProjectID:   otherMirror.ID,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.d.PurgeRemoteProject(f.rp); err != nil {
		t.Fatal(err)
	}

	survivors, err := f.d.ListIncomingChanges(int64(other.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(survivors) != 1 {
		t.Errorf("purging one remote project took the other's incoming changes: %d left", len(survivors))
	}
	if _, err := f.d.GetRemoteProjectByID(int64(other.ID)); err != nil {
		t.Errorf("purging one remote project removed the other: %v", err)
	}
	backups, err := f.d.ListLocalBackups(f.rp.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 || backups[0].IncomingChangeID == nil || *backups[0].IncomingChangeID != otherChange {
		t.Errorf("expected only the other project's backup to survive, got %+v", backups)
	}
	if _, err := f.d.GetBridgeStateByRemote(int64(other.ID)); err != nil {
		t.Errorf("purging one remote project removed the other's bridge_state: %v", err)
	}
}

// TestPurgeRemoteProjectWithoutLocalPath: a remote project that never got a
// local folder (the user rejected the picker, or the creation failed) still
// purges its rows instead of erroring out and leaving a ghost in the list.
func TestPurgeRemoteProjectWithoutLocalPath(t *testing.T) {
	f := newPurgeFixture(t)
	rp := *f.rp
	rp.LocalPath = ""

	report, err := f.d.PurgeRemoteProject(&rp)
	if err != nil {
		t.Fatalf("purge must not require a local path: %v", err)
	}
	if report.RemoteProject != 1 {
		t.Errorf("remote project row was not purged: %+v", report)
	}
}

// TestPurgeRemoteProjectTwiceIsIdempotent: the frontend reloads the list right
// after purging, and a double-click or a retried request must not 500 on a row
// that is already gone.
func TestPurgeRemoteProjectTwiceIsIdempotent(t *testing.T) {
	f := newPurgeFixture(t)

	if _, err := f.d.PurgeRemoteProject(f.rp); err != nil {
		t.Fatal(err)
	}
	report, err := f.d.PurgeRemoteProject(f.rp)
	if err != nil {
		t.Fatalf("purging an already-removed project must not error: %v", err)
	}
	if report.Total() != 0 {
		t.Errorf("second purge reported %d rows removed, want 0: %+v", report.Total(), report)
	}
}
