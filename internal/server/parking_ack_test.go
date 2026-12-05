package server

import (
	"testing"
	"time"
)

func ackFuture() string {
	return time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
}

// TestAcknowledgeDeliveredParkingForProject locks WR-01/D-07: only a recipient
// ack stamps ack_at and removes a delivered row; parked rows survive, and
// delivered rows are excluded from the worker's due selector.
func TestAcknowledgeDeliveredParkingForProject(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Audit trigger: ack_at is observable even though the row is deleted. Only
	// AcknowledgeParkingRow sets it, so a row here proves the ack ran.
	if _, err := d.Exec(`CREATE TABLE ack_audit (id INTEGER, ack_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`CREATE TRIGGER ack_audit_trg AFTER UPDATE OF ack_at ON parking
		WHEN NEW.ack_at IS NOT NULL AND NEW.ack_at <> ''
		BEGIN INSERT INTO ack_audit(id, ack_at) VALUES(NEW.id, NEW.ack_at); END`); err != nil {
		t.Fatal(err)
	}

	const projectID = int64(94001)
	deliveredID, err := d.EnqueueInbox(projectID, "did:owner", "change_delta", `{}`, ackFuture())
	if err != nil {
		t.Fatal(err)
	}
	parkedID, err := d.EnqueueInbox(projectID, "did:owner", "change_delta", `{}`, ackFuture())
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkParkingDelivered(deliveredID, "pending_inbox"); err != nil {
		t.Fatal(err)
	}

	// The worker no longer sees the delivered row on every tick.
	for _, e := range d.GetDueInbox(100) {
		if e.ID == deliveredID {
			t.Fatalf("delivered row %d still returned by GetDueInbox", deliveredID)
		}
	}

	acked, err := d.AcknowledgeDeliveredParkingForProject(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if acked != 1 {
		t.Fatalf("acked = %d, want 1", acked)
	}
	var audit int
	if err := d.QueryRow(`SELECT COUNT(*) FROM ack_audit WHERE id = ? AND ack_at <> ''`, deliveredID).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if audit != 1 {
		t.Fatalf("ack_at was not stamped for delivered row %d", deliveredID)
	}
	var remaining int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, deliveredID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("acknowledged row survived: %d", remaining)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, parkedID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("parked row was wrongly removed: %d", remaining)
	}
}

// TestPullChangesAcknowledgesDeliveredRows proves the ack is wired into a real
// recipient-side success path, not just called from tests: a successful pull
// confirms the hub's hand-off and removes the delivered parking row.
func TestPullChangesAcknowledgesDeliveredRows(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	localDir := t.TempDir()
	const user = "collab_ack"
	collab, err := d.CreateUser(user, "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	owner := forcePushOwnerServer(t, map[string]string{}, nil, nil, nil, user, "pass")
	const projectID = int64(94002)
	if err := d.AddRemoteProject(owner.URL, "proj", projectID, "/", "rw", user, "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, projectID)
	if err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir

	id, err := d.EnqueueInbox(projectID, "did:owner", "change_delta", `{}`, ackFuture())
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkParkingDelivered(id, "pending_inbox"); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, collab.ID); err != nil {
		t.Fatalf("PullChanges: %v", err)
	}
	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("successful pull did not ack delivered row %d", id)
	}
}
