package server

import (
	"path/filepath"
	"testing"
	"time"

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

// TestDBIntegrityHostedBoundRowsAreNotOrphans replicates the exact server
// shape from the 13/12 + 14/12 runtime evidence (proyecserver/proyeserverrr):
// a custodian whose remote/member/share rows reference the OWNER's project
// id while NO local projects row exists (the synthetic hosted model —
// handlePull synthesizes OwnerID=0 precisely because there is no local row).
// Those rows are hosted-namespace rows bound by the owner DID, NOT orphans:
// the check must stay silent for the bound project while still flagging a
// genuinely unbound orphan (TestDBIntegrity above).
func TestDBIntegrityHostedBoundRowsAreNotOrphans(t *testing.T) {
	d, err := db.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	const hostedProjectID int64 = 4242
	if err := d.AddRemoteProject("http://192.168.1.40:9595", "proyeserverrr", hostedProjectID, "/", "rw", "hosted_4242", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(hostedProjectID, oper.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(hostedProjectID, nil, "did:ed25519:owner-bound", "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetHostedProjectOwnerDID(hostedProjectID, "did:ed25519:owner-bound"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateIncomingShare("token", "Owner", "http://192.168.1.40:9595", hostedProjectID, "proyeserverrr", "/", "rw", time.Now().Add(time.Hour), "", 0, "did:ed25519:owner-bound"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO bridge_state (project_id, remote_project_id, bridge_instance_id) VALUES (?, ?, 'inst-test')`, hostedProjectID, 1); err != nil {
		t.Logf("bridge_state seed skipped: %v", err)
	}

	rep := d.RunIntegrityCheck()
	for _, f := range rep.Findings {
		t.Errorf("hosted-bound row reported as orphan: %+v", f)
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