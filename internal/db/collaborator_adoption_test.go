package db

// Adoption-exclusion tests (22.10 gaps): EnsureCollaboratorUser must never
// adopt the project owner's (or instance operator's) membership row. The
// owner's row (folder "/" + access "rw" by default) matches every
// first-time join; adopting it hands the operator identity to the remote
// machine, rotates the operator login password, and leaves no distinct
// collaborator member behind.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureCollaboratorUserNeverAdoptsOwner(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "adopt.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("adopt", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Owner membership row as left by a pre-guard self-accept.
	if err := d.AddProjectMember(proj.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	before, err := d.GetUserByID(owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	creds, err := d.EnsureCollaboratorUser(proj.ID, "/", "rw")
	if err != nil {
		t.Fatalf("EnsureCollaboratorUser: %v", err)
	}
	if creds.UserID == owner.ID {
		t.Fatal("adopted the project owner instead of minting a collaborator")
	}
	if !strings.HasPrefix(creds.Username, "collab_") {
		t.Errorf("expected a fresh collab_ account, got %q", creds.Username)
	}

	after, err := d.GetUserByID(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash != before.PasswordHash {
		t.Error("owner login password was rotated by a remote join")
	}

	// Re-join by the same collaborator reuses its account and its persisted
	// secret (idempotent mint, D-06/24.2-06): rotating on every re-join left
	// custodians holding an earlier hosted pair with a stale secret. Mirrors
	// the handler, which records membership right after ensuring the user.
	if err := d.AddProjectMember(proj.ID, creds.UserID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	creds2, err := d.EnsureCollaboratorUser(proj.ID, "/", "rw")
	if err != nil {
		t.Fatalf("re-join EnsureCollaboratorUser: %v", err)
	}
	if creds2.UserID != creds.UserID {
		t.Error("re-join did not reuse the collaborator account")
	}
	if creds2.Password != creds.Password {
		t.Error("re-join rotated the collaborator password; re-mint must be idempotent")
	}
}
