package server

import "testing"

// TestParkingPanelShowsHostedBridgeRow locks the "Pendientes" symptom: a
// to_authority bridge row parked on the custodio must be visible in the
// collaborator's push pipeline projection. EnqueueBridgePush stores the user
// id in `recipient`, not `origin`, so matching the origin hid the row.
func TestParkingPanelShowsHostedBridgeRow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	if err := d.AddRemoteProject("http://192.168.1.36:9595", "Proyyyy", 1, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://192.168.1.36:9595", 1)
	if err != nil {
		t.Fatal(err)
	}
	const collaboratorUserID = int64(42)
	if err := d.EnqueueBridgePush(1, "instance-abc", "42", `{"ops":"[]"}`, collaboratorUserID); err != nil {
		t.Fatal(err)
	}

	entries := parkingForCollaboratorPushPipeline(d, rp, collaboratorUserID)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1 (bridge row not projected)", len(entries))
	}
	e := entries[0]
	if e.Source != "bridge_queues" || e.Direction != "to_authority" {
		t.Fatalf("entry = %s/%s, want bridge_queues/to_authority", e.Source, e.Direction)
	}
	if e.State != "parked" {
		t.Fatalf("entry state = %q, want parked", e.State)
	}
}
