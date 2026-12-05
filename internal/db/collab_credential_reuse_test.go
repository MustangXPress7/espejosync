package db

import "testing"

// TestEnsureCollaboratorUserReusesPassword pins the credential-drift source
// behind "owner rejected stored credentials — re-invite to heal": every join
// used to rotate the adopted collaborator's password, so a custodian holding
// the pair minted by an earlier join was left with a stale secret and every
// bridge pull/failed forward 401'd. Idempotent minting keeps the stored
// remote_projects pair valid without a second invitation.
func TestEnsureCollaboratorUserReusesPassword(t *testing.T) {
	d, err := New(t.TempDir() + "/creds.db")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	first, err := d.EnsureCollaboratorUser(77, "/", "rw")
	if err != nil {
		t.Fatal(err)
	}
	// The real join/accept path persists the membership right after minting;
	// a second join then takes the adoption branch.
	if err := d.AddProjectMember(77, first.UserID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	second, err := d.EnsureCollaboratorUser(77, "/", "rw")
	if err != nil {
		t.Fatal(err)
	}
	if first.UserID != second.UserID {
		t.Fatalf("user id changed on re-mint: %d -> %d", first.UserID, second.UserID)
	}
	if first.Password != second.Password {
		t.Fatalf("password rotated on re-mint: %q -> %q", first.Password, second.Password)
	}
}
