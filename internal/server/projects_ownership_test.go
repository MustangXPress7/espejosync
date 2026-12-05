package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"espejosync/internal/db"
)

func newOwnershipFixture(t *testing.T) (*db.Database, *ProjectsHandler, int64, int64, int64, int64) {
	t.Helper()
	d := newTestDB(t)

	alice, err := d.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := d.CreateUser("bob", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	carol, err := d.CreateUser("carol", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	projDir := t.TempDir()
	proj, err := d.CreateProject("testproj", "desc", projDir, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, bob.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	h := &ProjectsHandler{Database: d}
	return d, h, alice.ID, bob.ID, proj.ID, carol.ID
}

func TestTransferOwnershipValid(t *testing.T) {
	d, h, alice, bob, proj, _ := newOwnershipFixture(t)
	defer d.Close()

	body := map[string]interface{}{
		"project_id":        proj,
		"new_owner_local_id": bob,
	}
	b, _ := json.Marshal(body)
	req := reqWithUser("POST", "/api/projects/transfer-ownership", string(b), alice, "")
	rec := httptest.NewRecorder()
	h.handleTransferOwnership(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	p, err := d.GetProjectByID(proj)
	if err != nil {
		t.Fatal(err)
	}
	if p.OwnerID != bob {
		t.Fatalf("expected bob as owner, got %d", p.OwnerID)
	}
}

func TestTransferOwnershipNonOwnerRejected(t *testing.T) {
	d, h, _, bob, proj, _ := newOwnershipFixture(t)
	defer d.Close()

	body := map[string]interface{}{
		"project_id":        proj,
		"new_owner_local_id": bob,
	}
	b, _ := json.Marshal(body)
	req := reqWithUser("POST", "/api/projects/transfer-ownership", string(b), bob, "")
	rec := httptest.NewRecorder()
	h.handleTransferOwnership(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransferOwnershipReadOnlyRejected(t *testing.T) {
	d, h, alice, _, proj, carol := newOwnershipFixture(t)
	defer d.Close()
	if err := d.AddProjectMember(proj, carol, "/", "ro"); err != nil {
		t.Fatal(err)
	}

	body := map[string]interface{}{
		"project_id":        proj,
		"new_owner_local_id": carol,
	}
	b, _ := json.Marshal(body)
	req := reqWithUser("POST", "/api/projects/transfer-ownership", string(b), alice, "")
	rec := httptest.NewRecorder()
	h.handleTransferOwnership(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
