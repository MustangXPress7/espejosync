package db

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// TestAcknowledgeDeferredParkingByToken locks 23.19-10 (Task 5): only a parked
// deferred row whose payload carries the exact redeemed token is acknowledged.
// The worker and the pull ack never touch these rows, so without this call they
// linger in Pendientes until TTL.
func TestAcknowledgeDeferredParkingByToken(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "deferred-ack.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	if _, err := d.Exec(`CREATE TABLE ack_audit (id INTEGER, ack_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`CREATE TRIGGER ack_audit_trg AFTER UPDATE OF ack_at ON parking
		WHEN NEW.ack_at IS NOT NULL AND NEW.ack_at <> ''
		BEGIN INSERT INTO ack_audit(id, ack_at) VALUES(NEW.id, NEW.ack_at); END`); err != nil {
		t.Fatal(err)
	}

	expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	payload := func(token string) string {
		return fmt.Sprintf(`{"token":%q,"to_did":"did:collab"}`, token)
	}

	inviteID, err := d.EnqueueInbox(0, "did:collab", "project_invite", payload("token-redeemed"), expires)
	if err != nil {
		t.Fatal(err)
	}
	otherTokenID, err := d.EnqueueInbox(0, "did:other", "project_invite", payload("token-other"), expires)
	if err != nil {
		t.Fatal(err)
	}
	requestID, err := d.EnqueueInbox(0, "did:collab", "contact_request", payload("token-redeemed"), expires)
	if err != nil {
		t.Fatal(err)
	}
	changeID, err := d.EnqueueInbox(1, "did:collab", "change_delta", payload("token-redeemed"), expires)
	if err != nil {
		t.Fatal(err)
	}

	acked, err := d.AcknowledgeDeferredParkingByToken("project_invite", "token-redeemed")
	if err != nil {
		t.Fatal(err)
	}
	if acked != 1 {
		t.Fatalf("acked = %d, want 1", acked)
	}

	var audit int
	if err := d.QueryRow(`SELECT COUNT(*) FROM ack_audit WHERE id = ? AND ack_at <> ''`, inviteID).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if audit != 1 {
		t.Fatalf("ack_at was not stamped for the redeemed invite %d", inviteID)
	}

	for _, tc := range []struct {
		name string
		id   int64
	}{
		{"different token", otherTokenID},
		{"different kind with same token", requestID},
		{"change_delta with same token", changeID},
	} {
		var remaining int
		if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, tc.id).Scan(&remaining); err != nil {
			t.Fatal(err)
		}
		if remaining != 1 {
			t.Fatalf("%s row %d was removed; it must stay pending", tc.name, tc.id)
		}
	}

	var remaining int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, inviteID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("redeemed invite row survived: %d", remaining)
	}

	// An empty token is a no-op, never a wildcard delete.
	if n, err := d.AcknowledgeDeferredParkingByToken("project_invite", "  "); err != nil || n != 0 {
		t.Fatalf("empty token ack = %d, %v; want 0, nil", n, err)
	}
}
