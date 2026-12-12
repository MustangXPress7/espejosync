package db

import (
	"path/filepath"
	"testing"
)

// TestCreateProjectListContract pins the read path the create-project client
// reconciles against (D-24.9-06/26): CreateProject persists name and
// storage_path verbatim, AddProjectMember makes the row visible to its owner,
// and both ListProjects(userID) and GetProjectByID(id) return those exact
// values. No new endpoint or column is needed for reconciliation.
func TestCreateProjectListContract(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("create_contract_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	storagePath := t.TempDir()
	created, err := d.CreateProject("Proyecto A", "desc", storagePath, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(created.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	byID, err := d.GetProjectByID(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if byID.ID != created.ID || byID.Name != "Proyecto A" || byID.StoragePath != storagePath || byID.OwnerID != owner.ID {
		t.Errorf("GetProjectByID = %+v, want id=%d name=%q storage=%q owner=%d", byID, created.ID, "Proyecto A", storagePath, owner.ID)
	}

	listed, err := d.ListProjects(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	matches := 0
	for _, p := range listed {
		if p.ID == created.ID {
			matches++
			if p.Name != "Proyecto A" || p.StoragePath != storagePath {
				t.Errorf("ListProjects row = %+v, want name and storage_path preserved", p)
			}
			if p.MemberCount != 1 {
				t.Errorf("MemberCount = %d, want 1", p.MemberCount)
			}
		}
	}
	if matches != 1 {
		t.Errorf("ListProjects returned %d rows for the created id, want exactly 1", matches)
	}
}
