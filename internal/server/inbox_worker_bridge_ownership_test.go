package server

import (
	"testing"
	"time"

	"espejosync/internal/db"
)

// TestInboxWorkerLeavesBridgeRowsForForwarder locks the E2E paso 11 race: the
// inbox worker used to consume bridge_queues/to_authority rows and mark them
// delivered through the default deliverer branch, so BridgeForwardLoop saw
// items=0 forever and the owner never received the collaborator's change.
func TestInboxWorkerLeavesBridgeRowsForForwarder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	now := time.Now().UTC()
	past := now.Add(-time.Minute).Format(time.RFC3339)
	future := now.Add(24 * time.Hour).Format(time.RFC3339)
	_, err := d.Exec(`INSERT INTO parking
		(project_id, source, direction, kind, state, raw_status, recipient, origin, payload,
		 attempts, next_retry_at, expires_at, legacy_source, legacy_id, origin_local, created_at, updated_at)
		VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'inst',
		        '{"ops":"[]"}', 0, ?, ?, '', 0, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, past, future)
	if err != nil {
		t.Fatal(err)
	}

	w := NewInboxWorker(d, func(db.InboxEntry) bool { return true })
	w.tick()

	items := d.GetDueBridge()
	if len(items) != 1 {
		t.Fatalf("bridge row was consumed by the inbox worker: %d due rows", len(items))
	}
	var state string
	if err := d.QueryRow(`SELECT state FROM parking WHERE source = 'bridge_queues'`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "parked" {
		t.Fatalf("bridge row state = %q, want parked (forwarder must own it)", state)
	}
}
