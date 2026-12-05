package db

// Hosting rows created before the hosted_owner_did setting was written (or
// whose accept response carried no owner DID) still carry the same trusted
// binding: the approved owner row written by the join/accept handshake.
// ReadTokenAuth needs it to corroborate a self-verifiable invite token.

import (
	"strings"
	"testing"
)

func TestGetHostedProjectOwnerDIDFallsBackToApprovedOwnerMember(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	if _, err := d.GetHostedProjectOwnerDID(42); err == nil {
		t.Fatal("an unbound project must fail closed")
	}

	if _, err := d.conn.Exec(`INSERT INTO remote_project_members
		(project_id, did, role, status, created_at)
		VALUES (?, ?, 'owner', 'approved', CURRENT_TIMESTAMP)`,
		42, "did:ed25519:authority"); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetHostedProjectOwnerDID(42)
	if err != nil || !strings.EqualFold(got, "did:ed25519:authority") {
		t.Fatalf("owner DID = %q, err = %v; want approved member DID", got, err)
	}

	// An explicit setting remains authoritative (it can name a different,
	// corroborated owner after a transfer) — never silently overwritten.
	if err := d.SetHostedProjectOwnerDID(42, "did:ed25519:transferred"); err != nil {
		t.Fatal(err)
	}
	got, err = d.GetHostedProjectOwnerDID(42)
	if err != nil || got != "did:ed25519:transferred" {
		t.Fatalf("explicit setting must win: got %q, err %v", got, err)
	}
}

func TestGetHostedProjectOwnerDIDRejectsUnapprovedMember(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	for _, status := range []string{"pending", "rejected"} {
		projectID := int64(43)
		if status == "rejected" {
			projectID = 44
		}
		if _, err := d.conn.Exec(`INSERT INTO remote_project_members
			(project_id, did, role, status, created_at)
			VALUES (?, ?, 'owner', ?, CURRENT_TIMESTAMP)`,
			projectID, "did:ed25519:untrusted", status); err != nil {
			t.Fatal(err)
		}
		if got, err := d.GetHostedProjectOwnerDID(projectID); err == nil {
			t.Errorf("status %q must not bind an owner, got %q", status, got)
		}
	}
}
