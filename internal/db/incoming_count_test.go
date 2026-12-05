package db

import (
	"testing"
)

// incomingCountFor returns the incoming_count of the remote_projects row
// with the given id, or -1 if absent.
func incomingCountFor(projs []RemoteProject, rpID int) int {
	for _, p := range projs {
		if p.ID == rpID {
			return p.IncomingCount
		}
	}
	return -1
}

// TestIncomingCount pins incoming_count parity (G-22.12-2-3): an active
// remote share reports the number of pending incoming rows scoped to its
// own remote_projects row; a revoked row reports 0.
func TestIncomingCount(t *testing.T) {
	d := newTrashDB(t)

	if err := d.AddRemoteProject("http://owner:9091", "Mi Proyecto", 7, "/", "rw", "sync_abc", "secret", "", 0); err != nil {
		t.Fatalf("AddRemoteProject: %v", err)
	}
	rp, err := d.GetRemoteProjectByProjectID(7)
	if err != nil {
		t.Fatalf("GetRemoteProjectByProjectID: %v", err)
	}

	// Three pending incoming rows on the active share.
	for i := 1; i <= 3; i++ {
		path := "clip" + itoa(i) + ".mp4"
		if _, err := d.CreateIncomingChange(int64(rp.ID), "upload", path, path, 1000, 1700000000+int64(i), "hash"); err != nil {
			t.Fatalf("CreateIncomingChange: %v", err)
		}
	}

	projs, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatalf("ListRemoteProjects: %v", err)
	}
	if got := incomingCountFor(projs, rp.ID); got != 3 {
		t.Fatalf("incoming_count = %d, want 3", got)
	}

	// Revoking the share drops entitlement: incoming_count reads 0.
	if err := d.MarkRemoteProjectRevoked(int64(rp.ID)); err != nil {
		t.Fatalf("MarkRemoteProjectRevoked: %v", err)
	}
	projs, err = d.ListRemoteProjects()
	if err != nil {
		t.Fatalf("ListRemoteProjects after revoke: %v", err)
	}
	if got := incomingCountFor(projs, rp.ID); got != 0 {
		t.Fatalf("incoming_count after revoke = %d, want 0", got)
	}
}

// TestPingStatus pins GetProjectPingStatus for shares (G-22.12-2-4): no 500,
// no never-matching username predicate, real pending count.
func TestPingStatus(t *testing.T) {
	d := newTrashDB(t)

	if err := d.AddRemoteProject("http://owner:9091", "Mi Proyecto", 7, "/", "rw", "sync_abc", "secret", "", 0); err != nil {
		t.Fatalf("AddRemoteProject: %v", err)
	}
	rp, err := d.GetRemoteProjectByProjectID(7)
	if err != nil {
		t.Fatalf("GetRemoteProjectByProjectID: %v", err)
	}
	for i := 1; i <= 2; i++ {
		path := "clip" + itoa(i) + ".mp4"
		if _, err := d.CreateIncomingChange(int64(rp.ID), "upload", path, path, 1000, 1700000000+int64(i), "hash"); err != nil {
			t.Fatalf("CreateIncomingChange: %v", err)
		}
	}

	// Active share: ping status resolves with the pending count, no error.
	status, err := d.GetProjectPingStatus(1, 7)
	if err != nil {
		t.Fatalf("GetProjectPingStatus active share: %v", err)
	}
	if status.NotifiedCount != 2 {
		t.Fatalf("notified_count = %d, want 2", status.NotifiedCount)
	}

	// Revoked share: count drops to 0, still no error.
	if err := d.MarkRemoteProjectRevoked(int64(rp.ID)); err != nil {
		t.Fatalf("MarkRemoteProjectRevoked: %v", err)
	}
	status, err = d.GetProjectPingStatus(1, 7)
	if err != nil {
		t.Fatalf("GetProjectPingStatus revoked share: %v", err)
	}
	if status.NotifiedCount != 0 {
		t.Fatalf("notified_count after revoke = %d, want 0", status.NotifiedCount)
	}
}


