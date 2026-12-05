package server

import (
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// The rule this file pins (22.6): the per-project "Auto-aplicar" toggle is
// gone. What arrives unattended is decided per resource, by the owner:
//
//	recurso persistente marcado  -> baja y sustituye a la versión anterior
//	archivo de proyecto          -> revisión (Entrantes)
//	archivo sin categoría        -> revisión (Entrantes)
//	borrado del propietario      -> papelera, inmediato
//
// And the property that made retiring the toggle safe in the first place: a
// project file is never overwritten unattended, so it is never lost.

// autoSyncPullOwner wires an owner that advertises approved as auto_sync_paths
// for the whole of its tree, and returns the collaborator side.
func autoSyncPullOwner(t *testing.T, ownerTree map[string]string, approved ...string) *moveLargeOwner {
	t.Helper()
	o := newMoveLargeOwner(t)
	for rel, content := range ownerTree {
		p := filepath.Join(o.projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o.markAutoSync(t, approved...)
	return o
}

// TestProjectFileIsNeverAppliedUnattended is the regression pin for the data
// loss this change closes.
//
// The retired auto-apply branch applied every delivered op straight into the
// tree. checkAndHandleConflict deliberately declined to handle project files
// ("let the modal handle it"), but a pull has no modal, and copyStaged opens
// the destination O_TRUNC. With the frontend forcing auto_apply=true on every
// project, a .drp the collaborator had edited locally was truncated with the
// owner's version and no backup anywhere.
func TestProjectFileIsNeverAppliedUnattended(t *testing.T) {
	const (
		ownerVersion = "corte del propietario"
		localVersion = "mi corte"
	)
	o := autoSyncPullOwner(t, map[string]string{"corte.drp": ownerVersion}, "corte.drp")

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "corte.drp"), []byte(localVersion), 0o644); err != nil {
		t.Fatal(err)
	}

	client, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	if b, err := os.ReadFile(filepath.Join(localDir, "corte.drp")); err != nil || string(b) != localVersion {
		t.Fatalf("the local edit was overwritten unattended: %q (%v)", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "corte.drp")); err != nil || string(b) != ownerVersion {
		t.Fatalf("the owner's version should be waiting for review: %q (%v)", b, err)
	}
	}

// TestOwnerApprovedProjectFileIsStillReviewed closes the other direction: the
// owner marking a project file for unattended delivery must not defeat the
// rule. handlePull already strips project_file paths from auto_sync_paths, but
// the client re-checks, because "the server said so" is exactly the kind of
// trust that silently erodes.
func TestOwnerApprovedProjectFileIsStillReviewed(t *testing.T) {
	const ownerVersion = "escena nueva"
	o := newMoveLargeOwner(t)

	p := filepath.Join(o.projDir, "escena.prproj")
	if err := os.WriteFile(p, []byte(ownerVersion), 0o644); err != nil {
		t.Fatal(err)
	}
	// Owner registers it as project_file AND marks it auto-sync. The first
	// means "this is my work in progress"; the second is ignored for it.
	if err := o.database.MarkPersistentWithKind(o.project.ID, "escena.prproj", db.PersistentKindProjectFile, true, o.ownerID); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "escena.prproj"), []byte("mi escena"), 0o644); err != nil {
		t.Fatal(err)
	}

	client, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	if b, err := os.ReadFile(filepath.Join(localDir, "escena.prproj")); err != nil || string(b) != "mi escena" {
		t.Fatalf("a project_file was overwritten unattended: %q (%v)", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "escena.prproj")); err != nil || string(b) != ownerVersion {
		t.Fatalf("a project_file should await review: %q (%v)", b, err)
	}
}

// TestUncategorisedFileAwaitsReview pins the "archivo sin categoría" case: an
// extension in neither the project list nor the resource list must not be
// treated as safe-to-replace just because it is unrecognised. This is the
// client's half of the rule; handlePull's half is that only owner-marked paths
// reach auto_sync_paths at all.
func TestUncategorisedFileAwaitsReview(t *testing.T) {
	const content = "sin categoria"
	o := newMoveLargeOwner(t)

	// .mystery is in no list. The owner never marked it.
	if err := os.WriteFile(filepath.Join(o.projDir, "notas.mystery"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	client, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(localDir, "notas.mystery")); !os.IsNotExist(err) {
		t.Fatal("an uncategorised file must not land unattended")
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "notas.mystery")); err != nil || string(b) != content {
		t.Fatalf("an uncategorised file should await review: %q (%v)", b, err)
	}
}

// TestOwnerApprovedResourceIsAppliedAndBacksUpConflicts covers the two halves
// of "baja y sustituye a su versión anterior sin problemas": the owner's version
// lands, and the version it replaced is still there afterwards.
func TestOwnerApprovedResourceIsAppliedAndBacksUpConflicts(t *testing.T) {
	o := newMoveLargeOwner(t)

	const ownerVersion = "render final"
	if err := os.WriteFile(filepath.Join(o.projDir, "clip.mp4"), []byte(ownerVersion), 0o644); err != nil {
		t.Fatal(err)
	}
	o.markAutoSync(t, "clip.mp4")

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A local copy that differs from the owner's, so the conflict path runs.
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("borrador anterior"), 0o644); err != nil {
		t.Fatal(err)
	}

	client, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	if b, err := os.ReadFile(filepath.Join(localDir, "clip.mp4")); err != nil || string(b) != ownerVersion {
		t.Fatalf("an owner-approved resource should be applied: %q (%v)", b, err)
	}

	// The replaced version must survive in .espejosync/conflicts. Without this
	// the unattended path would be the one route that destroys local work.
	conflicts := filepath.Join(localDir, ".espejosync", "conflicts")
	entries, err := os.ReadDir(conflicts)
	if err != nil {
		t.Fatalf("the replaced version was not preserved in %s: %v", conflicts, err)
	}
	found := false
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(conflicts, e.Name()))
		if err != nil {
			continue
		}
		if string(b) == "borrador anterior" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no conflict backup holds the previous version; contents: %v", conflictNames(entries))
	}
}

// TestMarkingAPathAfterItWasStagedForReview pins the transition. A file staged
// for review stays pending until the user decides; if the owner marks it in the
// meantime, the next pull applies it and the stale pending row must not keep
// offering an accept for content that is already on disk.
func TestMarkingAPathAfterItWasStagedForReview(t *testing.T) {
	const content = "version final"
	o := newMoveLargeOwner(t)

	if err := os.WriteFile(filepath.Join(o.projDir, "extra.bin"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	client, rp := o.addCollaboratorClient(t, localDir, nil)

	// First pull: nothing approved, so it waits.
	if n, err := client.PullChanges(rp, o.collabID); err != nil || n != 1 {
		t.Fatalf("first pull: %d ops, %v", n, err)
	}
	changeID := pendingChangeFor(t, o.database, int64(rp.ID), "extra.bin")
	if _, err := os.Stat(filepath.Join(localDir, "extra.bin")); !os.IsNotExist(err) {
		t.Fatal("an unmarked file must not land unattended")
	}

	// Owner marks it, then the owner restarts so the manifest is re-served.
	o.markAutoSync(t, "extra.bin")
	if err := o.database.SetRemoteProjectManifests(int64(rp.ID), "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("second pull failed: %v", err)
	}

	if b, err := os.ReadFile(filepath.Join(localDir, "extra.bin")); err != nil || string(b) != content {
		t.Fatalf("the now-approved file should land: %q (%v)", b, err)
	}
	if _, err := os.Stat(filepath.Join(localDir, ".espejosync", "inbox", "extra.bin")); !os.IsNotExist(err) {
		t.Fatal("the superseded staged copy must be cleaned up")
	}
	ch, err := o.database.GetIncomingChange(changeID)
	if err != nil {
		t.Fatalf("reload change: %v", err)
	}
	if ch.Status == "pending" {
		t.Fatal("the applied file is still offered as pending review")
	}
}

// TestIsBridgeMirrorDistinguishesMirrorFromCollaborator is why the bridge
// branch keys on bridge_state and not on rp.IsBridge: both rows carry that
// flag, and using it would hand the collaborator the mirror's unconditional
// rule and skip their review entirely.
func TestIsBridgeMirrorDistinguishesMirrorFromCollaborator(t *testing.T) {
	// Two separate databases, because that is the real topology: the bridge
	// node's mirror row and the collaborator's row live on different
	// instances, each with its own bridge_state.
	bdb := newTestDB(t)
	t.Cleanup(func() { bdb.Close() })
	cdb := newTestDB(t)
	t.Cleanup(func() { cdb.Close() })

	bridgeClient := &SyncClient{Database: bdb}
	collabClient := &SyncClient{Database: cdb}

	// The bridge node mirrors the owner's project. RegisterBridgeMirror writes
	// bridge_state with a non-zero LocalProjectID, on this instance.
	if err := bdb.AddRemoteProject("http://owner", "proj", 42, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	mirror, err := bdb.GetRemoteProject("http://owner", 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := bdb.SetRemoteProjectBridge(int64(mirror.ID), true, "inst-bridge"); err != nil {
		t.Fatal(err)
	}
	// Remote-row scoped since 22.11-02 (F-04): the mirror's state lives on
	// its own remote row, never on the shared owner number.
	if err := bdb.SetBridgeStateRemote(&db.BridgeState{
		ProjectID: 42, RemoteProjectID: int64(mirror.ID),
		BridgeInstanceID: "inst-bridge", LocalProjectID: 99,
	}); err != nil {
		t.Fatal(err)
	}
	if mirror, err = bdb.GetRemoteProject("http://owner", 42); err != nil {
		t.Fatal(err)
	}

	// The collaborator shares off the bridge. Same IsBridge flag — "my
	// upstream is a bridge node" — but on their own instance, which never ran
	// RegisterBridgeMirror, so there is no bridge_state at all.
	if err := cdb.AddRemoteProject("http://bridge", "proj", 42, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	collab, err := cdb.GetRemoteProject("http://bridge", 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := cdb.SetRemoteProjectBridge(int64(collab.ID), true, "inst-bridge"); err != nil {
		t.Fatal(err)
	}
	if collab, err = cdb.GetRemoteProject("http://bridge", 42); err != nil {
		t.Fatal(err)
	}

	if !mirror.IsBridge || !collab.IsBridge {
		t.Fatalf("fixture is wrong: both rows must carry IsBridge (mirror=%v collab=%v)", mirror.IsBridge, collab.IsBridge)
	}
	if !bridgeClient.isBridgeMirror(mirror) {
		t.Fatal("the bridge node's own mirror must be recognised as a mirror")
	}
	if collabClient.isBridgeMirror(collab) {
		t.Fatal("a collaborator sharing off a bridge is not a mirror")
	}
	if bridgeClient.isBridgeMirror(nil) {
		t.Fatal("a nil row is not a mirror")
	}
	var nilClient *SyncClient
	if nilClient.isBridgeMirror(mirror) {
		t.Fatal("a nil client has no mirrors")
	}
}

// TestOwnerDeleteGoesToTrashNotReview pins the fourth case in the rule: a
// deletion is recoverable by construction, so it does not wait for a decision.
func TestOwnerDeleteGoesToTrashNotReview(t *testing.T) {
	o := newMoveLargeOwner(t)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "obsoleto.txt"), []byte("contenido"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The collaborator already knew this file, and the owner no longer has it,
	// so the delta is a delete. Seeding the outgoing manifest is what makes the
	// owner's handlePull produce that op instead of nothing at all.
	localPath := filepath.Join(localDir, "obsoleto.txt")
	hash, err := sync.HashFile(localPath)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(localPath)
	if err != nil {
		t.Fatal(err)
	}
	known := &sync.Manifest{"obsoleto.txt": {Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}}

	client, rp := o.addCollaboratorClient(t, localDir, known)

	// The owner computes its delta as ComputeDelta(currentTree, since), where
	// `since` is what the client last saw. Telling the client it had the file
	// is what makes the owner emit a delete.
	if err := o.database.SetRemoteProjectManifests(int64(rp.ID), known.Marshal(), known.Marshal()); err != nil {
		t.Fatal(err)
	}
	if rp, err = o.database.GetRemoteProject(o.server.URL, o.project.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(localDir, "obsoleto.txt")); !os.IsNotExist(err) {
		t.Fatal("an owner delete was not applied")
	}
	trashed := stagedFiles(t, filepath.Join(localDir, ".espejosync", "trash"))
	found := false
	for _, rel := range trashed {
		if filepath.Base(rel) == "obsoleto.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the deleted file was not parked in the trash: %v", trashed)
	}
}

func pendingChangeFor(t *testing.T, d *db.Database, rpID int64, path string) int64 {
	t.Helper()
	rows, err := d.ListIncomingChanges(rpID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range rows {
		if ch.Path == path && ch.Status == "pending" {
			return ch.ID
		}
	}
	t.Fatalf("no pending incoming change for %q", path)
	return 0
}

func conflictNames(entries []os.DirEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// TestReviewedProjectFileIsRecoverable closes the loop. The whole reason
// retiring auto-apply was safe is that review is not a dead end: accepting a
// staged project file MOVES the local version into
// .espejosync/backup/<timestamp>/ before the owner's version lands, records
// the move in local_backups, and rolls it back if the apply fails. A project
// file that always waits for review is therefore never a project file that can
// be lost.
func TestReviewedProjectFileIsRecoverable(t *testing.T) {
	const (
		ownerVersion = "corte definitivo"
		localVersion = "corte que quiero conservar"
	)
	o := newMoveLargeOwner(t)

	if err := os.WriteFile(filepath.Join(o.projDir, "corte.drp"), []byte(ownerVersion), 0o644); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "corte.drp"), []byte(localVersion), 0o644); err != nil {
		t.Fatal(err)
	}

	client, rp := o.addCollaboratorClient(t, localDir, nil)
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	changeID := pendingChangeFor(t, o.database, int64(rp.ID), "corte.drp")
	n, err := client.AcceptIncomingChanges(rp, []int64{changeID}, "overwrite")
	if err != nil {
		t.Fatalf("accept failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("accepted %d changes, want 1", n)
	}

	if b, err := os.ReadFile(filepath.Join(localDir, "corte.drp")); err != nil || string(b) != ownerVersion {
		t.Fatalf("the owner's version did not land: %q (%v)", b, err)
	}

	// The local version must be recoverable from the backup tree.
	var salvaged bool
	backupRoot := filepath.Join(localDir, ".espejosync", "backup")
	err = filepath.Walk(backupRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(path)
		if rerr == nil && string(b) == localVersion {
			salvaged = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk backups: %v", err)
	}
	if !salvaged {
		t.Fatalf("the local version is nowhere in %s — accepting lost it", backupRoot)
	}
}


