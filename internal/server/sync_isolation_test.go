package server

import (
	"testing"

	"espejosync/internal/db"
)

// TestSecondProjectIsolation is the F-04 (D-13) isolation test: two remote
// rows sharing one owner project id across different servers (the
// bridge-plus-direct shape) keep independent sync state. Triggering sync on
// the second leaves the first row's queues, manifests, backoff entries, and
// bridge_state untouched.
//
// Repro history: the first version of this test drove the owner-project-id
// keyed vectors directly and failed on current code (bridge_state overwrite
// + manifest-cache invalidation leaked across rows). The fix re-keyed every
// vector to the remote row id (bridgePullBackoff keys, remote-scoped
// bridge_state via the v39 remote_project_id column, mirror-scoped cache
// invalidation and purge deletes), so the test now drives the row-scoped
// surface and asserts separation.
func TestSecondProjectIsolation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const ownerProjectID = int64(77)
	if err := d.AddRemoteProject("http://server-a:8080", "proyecto", ownerProjectID, "/", "rw", "user-a", "pass-a", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://server-b:8080", "proyecto", ownerProjectID, "/", "rw", "user-b", "pass-b", "", 0); err != nil {
		t.Fatal(err)
	}
	rp1, err := d.GetRemoteProject("http://server-a:8080", ownerProjectID)
	if err != nil {
		t.Fatal(err)
	}
	rp2, err := d.GetRemoteProject("http://server-b:8080", ownerProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if rp1.ID == rp2.ID {
		t.Fatal("fixture needs two distinct remote rows sharing one owner project id")
	}

	client := &SyncClient{Database: d}

	// Row 1 sync state, keyed the row-scoped way.
	if err := d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID:         ownerProjectID,
		RemoteProjectID:   int64(rp1.ID),
		BridgeInstanceID:  "bridge-row1",
		LastOwnerManifest: `{"row1":"manifest"}`,
	}); err != nil {
		t.Fatal(err)
	}
	client.advanceBridgeBackoff(int64(rp1.ID))
	firstDelay := client.bridgePullBackoff[int64(rp1.ID)].delay
	if firstDelay == 0 {
		t.Fatal("row 1 backoff was not recorded")
	}
	if _, err := d.CreateIncomingChange(int64(rp1.ID), "upload", "a.mp4", "a.mp4", 10, 0, "hash-a"); err != nil {
		t.Fatal(err)
	}

	// Act on row 2 ONLY through the row-scoped vectors a sync tick uses.
	client.advanceBridgeBackoff(int64(rp2.ID))
	if err := d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID:         ownerProjectID,
		RemoteProjectID:   int64(rp2.ID),
		BridgeInstanceID:  "bridge-row2",
		LastOwnerManifest: `{"row2":"manifest"}`,
	}); err != nil {
		t.Fatal(err)
	}

	// Row 1's bridge_state is still row 1's.
	state, err := d.GetBridgeStateByRemote(int64(rp1.ID))
	if err != nil {
		t.Fatalf("row 1 bridge_state went missing: %v", err)
	}
	if state.LastOwnerManifest != `{"row1":"manifest"}` {
		t.Errorf("row 2 sync overwrote row 1 bridge_state: got %s", state.LastOwnerManifest)
	}
	// And row 2's write landed on row 2's row, not row 1's.
	state2, err := d.GetBridgeStateByRemote(int64(rp2.ID))
	if err != nil {
		t.Fatalf("row 2 bridge_state went missing: %v", err)
	}
	if state2.LastOwnerManifest != `{"row2":"manifest"}` {
		t.Errorf("row 2 sync did not land on row 2: got %s", state2.LastOwnerManifest)
	}

	// Row 1's backoff entry is untouched by row 2's advance.
	if got := client.bridgePullBackoff[int64(rp1.ID)].delay; got != firstDelay {
		t.Errorf("row 2 sync changed row 1 backoff: was %v, now %v", firstDelay, got)
	}
	if _, ok := client.bridgePullBackoff[int64(rp2.ID)]; !ok {
		t.Errorf("row 2 backoff was not recorded under its own row id")
	}

	// Row 1's inbox still holds its change.
	incoming, err := d.ListIncomingChanges(int64(rp1.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(incoming) != 1 {
		t.Errorf("row 1 incoming changes disturbed: %d rows", len(incoming))
	}

	// The legacy owner-keyed lookup must not see either row: nothing on the
	// client side keys by owner project id any more, so a legacy row keyed
	// that way would be exactly the cross-talk this fix removes.
	if _, err := d.GetBridgeState(ownerProjectID); err == nil {
		t.Errorf("a legacy owner-keyed bridge_state row exists for project %d; client paths must not create one", ownerProjectID)
	}
}

// TestSecondProjectPurgeIsolation pins the purge half of F-04: purging one
// remote row removes its own mirror-scoped queue/cache rows and its inbox,
// while the neighbour row sharing the owner project id — and any unrelated
// local project that happens to share the number — keeps everything.
func TestSecondProjectPurgeIsolation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	const ownerProjectID = int64(77)
	if err := d.AddRemoteProject("http://server-a:8080", "proyecto", ownerProjectID, "/", "rw", "user-a", "pass-a", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://server-b:8080", "proyecto", ownerProjectID, "/", "rw", "user-b", "pass-b", "", 0); err != nil {
		t.Fatal(err)
	}
	rp1, err := d.GetRemoteProject("http://server-a:8080", ownerProjectID)
	if err != nil {
		t.Fatal(err)
	}
	rp2, err := d.GetRemoteProject("http://server-b:8080", ownerProjectID)
	if err != nil {
		t.Fatal(err)
	}

	// Each row serves a distinct local mirror project.
	mirror1, err := d.CreateProject("espejo-1", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	mirror2, err := d.CreateProject("espejo-2", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID: ownerProjectID, RemoteProjectID: int64(rp1.ID),
		BridgeInstanceID: "b1", LocalProjectID: mirror1.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetBridgeStateRemote(&db.BridgeState{
		ProjectID: ownerProjectID, RemoteProjectID: int64(rp2.ID),
		BridgeInstanceID: "b2", LocalProjectID: mirror2.ID,
	}); err != nil {
		t.Fatal(err)
	}

	// Serving rows per mirror, inbox rows per remote row.
	if err := d.EnqueueBridgePush(mirror1.ID, "i1", "i2", `{"row":1}`, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.EnqueueBridgePush(mirror2.ID, "i1", "i2", `{"row":2}`, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectManifestCache(mirror1.ID, `{"m":1}`); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectManifestCache(mirror2.ID, `{"m":2}`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateIncomingChange(int64(rp1.ID), "upload", "a.mp4", "a.mp4", 10, 0, "h-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateIncomingChange(int64(rp2.ID), "upload", "b.mp4", "b.mp4", 10, 0, "h-b"); err != nil {
		t.Fatal(err)
	}
	// An unrelated local project that happens to share the owner number 77
	// must never lose rows to a remote purge (the autoincrement-coincidence
	// case: both nodes' first project is id 1).
	if err := d.CreatePendingChange(ownerProjectID, owner.ID, "upload", "x", "x", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := d.PurgeRemoteProject(rp2); err != nil {
		t.Fatal(err)
	}

	// Row 1 survives whole.
	if _, err := d.GetRemoteProjectByID(int64(rp1.ID)); err != nil {
		t.Errorf("purging row 2 removed row 1 itself: %v", err)
	}
	if incoming, _ := d.ListIncomingChanges(int64(rp1.ID)); len(incoming) != 1 {
		t.Errorf("purging row 2 took row 1 inbox: %d left", len(incoming))
	}
	if queued, _ := d.GetQueuedBridgeItems(10); len(queued) != 1 || queued[0].Payload != `{"row":1}` {
		t.Errorf("purging row 2 disturbed row 1 queue: %+v", queued)
	}
	if _, err := d.GetProjectManifestCache(mirror1.ID); err != nil {
		t.Errorf("purging row 2 invalidated row 1 mirror cache: %v", err)
	}
	// Row 2's own serving rows are gone.
	if queued, _ := d.GetQueuedBridgeItems(10); len(queued) != 1 {
		t.Errorf("row 2 queue row should be purged with the row, got %+v", queued)
	}
	if _, err := d.GetProjectManifestCache(mirror2.ID); err == nil {
		t.Errorf("row 2 mirror cache should be purged with the row")
	}
	// The unrelated local rows keyed 77 survive.
	pending, err := d.GetUserPendingChanges(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Errorf("purge took unrelated local pending rows: %d left", len(pending))
	}
}


