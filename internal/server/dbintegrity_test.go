package server

import (
	"path/filepath"
	"testing"

	"espejosync/internal/db"
)

// TestDBIntegrity tests that the integrity check detects orphans.
func TestDBIntegrity(t *testing.T) {
	// Create a test database
	d, err := db.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Create an owner and project
	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.CreateProject("test-project", "", filepath.Join(t.TempDir(), "proj"), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Create a remote project with an inexistent project_id
	if err := d.AddRemoteProject("http://example.com:8080", "orphan-project", 99999, "/", "rw", "user", "pass", "", 0); err != nil {
		t.Fatal(err)
	}

	// Run integrity check
	rep := d.RunIntegrityCheck()

	// Should find the orphan
	if len(rep.Findings) == 0 {
		t.Error("expected to find orphan findings, got none")
	}

	// Check that we have a remote_projects orphan finding
	foundOrphan := false
	for _, f := range rep.Findings {
		if f.Table == "remote_projects" && f.Kind == "orphan_remote_project" {
			foundOrphan = true
			break
		}
	}
	if !foundOrphan {
		t.Errorf("expected to find remote_projects orphan finding, got: %+v", rep.Findings)
	}
}

// TestDBIntegrityNoFindings tests that a clean database produces no findings.
func TestDBIntegrityNoFindings(t *testing.T) {
	// Create a test database
	d, err := db.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Create an owner and project (proper setup)
	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.CreateProject("test-project", "", filepath.Join(t.TempDir(), "proj"), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Run integrity check
	rep := d.RunIntegrityCheck()

	// Should have no findings
	if len(rep.Findings) > 0 {
		t.Errorf("expected no findings for clean database, got %d: %+v", len(rep.Findings), rep.Findings)
	}

	if rep.HasFindings() {
		t.Error("expected HasFindings() to be false for clean database")
	}
}