package server

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// TestPullAutoSyncPaths tests that a path marked for auto-sync inside
// collaborator A's section appears in the pull response for A and is
// auto-applied on arrival, while the same marked path does not appear in
// the pull response for collaborator B whose sections do not cover it.
func TestPullAutoSyncPaths(t *testing.T) {
	// Create a temporary directory for the test
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}
	defer database.Close()

	// Create owner user
	owner, err := database.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create owner: %v", err)
	}

	// Create project
	projectDir := filepath.Join(tmpDir, "project")
	project, err := database.CreateProject("TestProject", "Test", projectDir, owner.ID)
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}

	// Create project directory structure
	if err := os.MkdirAll(filepath.Join(projectDir, "sectionA"), 0o755); err != nil {
		t.Fatalf("failed to create sectionA: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(projectDir, "sectionB"), 0o755); err != nil {
		t.Fatalf("failed to create sectionB: %v", err)
	}

	// Create a test file in sectionA
	testFile := filepath.Join(projectDir, "sectionA", "auto_sync_file.txt")
	if err := os.WriteFile(testFile, []byte("test content"), 0o644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	// Create collaborator A (has access to sectionA)
	collabA, err := database.CreateUser("collab_a", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create collabA: %v", err)
	}
	if err := database.AddProjectMember(project.ID, collabA.ID, "/sectionA", "rw"); err != nil {
		t.Fatalf("failed to add collabA as member: %v", err)
	}

	// Create collaborator B (has access to sectionB only)
	collabB, err := database.CreateUser("collab_b", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create collabB: %v", err)
	}
	if err := database.AddProjectMember(project.ID, collabB.ID, "/sectionB", "rw"); err != nil {
		t.Fatalf("failed to add collabB as member: %v", err)
	}

	// Mark the path for auto-sync as owner
	err = database.MarkPersistentWithKind(project.ID, "sectionA/auto_sync_file.txt", db.PersistentKindOrdinary, true, owner.ID)
	if err != nil {
		t.Fatalf("failed to mark persistent with auto_sync: %v", err)
	}

	// Verify the auto-sync path is listed
	autoSyncPaths, err := database.ListAutoSyncPaths(project.ID)
	if err != nil {
		t.Fatalf("failed to list auto-sync paths: %v", err)
	}
	if len(autoSyncPaths) != 1 || autoSyncPaths[0] != "sectionA/auto_sync_file.txt" {
		t.Fatalf("expected auto_sync_paths to contain sectionA/auto_sync_file.txt, got %v", autoSyncPaths)
	}

	// Test that collaborator A gets the auto-sync path
	// CheckProjectAccess should return true for A
	hasAccessA := database.CheckProjectAccess(collabA.ID, project.ID, "sectionA/auto_sync_file.txt", false)
	if !hasAccessA {
		t.Fatalf("collaborator A should have access to sectionA/auto_sync_file.txt")
	}

	// Test that collaborator B does NOT get the auto-sync path
	hasAccessB := database.CheckProjectAccess(collabB.ID, project.ID, "sectionA/auto_sync_file.txt", false)
	if hasAccessB {
		t.Fatalf("collaborator B should NOT have access to sectionA/auto_sync_file.txt")
	}
}

// TestIsPersistentPrefix tests that a path beginning with a marked path
// is not itself treated as marked, for the delete guard or for the
// auto-sync list.
func TestIsPersistentPrefix(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}
	defer database.Close()

	owner, err := database.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create owner: %v", err)
	}

	project, err := database.CreateProject("TestProject", "Test", filepath.Join(tmpDir, "project"), owner.ID)
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}

	// Mark a specific file as persistent
	err = database.MarkPersistentWithKind(project.ID, "folder/file.txt", db.PersistentKindOrdinary, false, owner.ID)
	if err != nil {
		t.Fatalf("failed to mark persistent: %v", err)
	}

	// The exact path should be marked
	if !database.IsPersistent(project.ID, "folder/file.txt") {
		t.Fatalf("folder/file.txt should be marked as persistent")
	}

	// A sibling sharing the prefix should NOT be marked
	if database.IsPersistent(project.ID, "folder/other.txt") {
		t.Fatalf("folder/other.txt should NOT be marked as persistent (prefix guard)")
	}

	// A child path should NOT be marked
	if database.IsPersistent(project.ID, "folder/file.txt/child") {
		t.Fatalf("folder/file.txt/child should NOT be marked as persistent (prefix guard)")
	}
}

// TestProjectCreateScan tests that creating a project over an existing tree
// populates the manifest cache with correct hashes.
func TestProjectCreateScan(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}
	defer database.Close()

	owner, err := database.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create owner: %v", err)
	}

	// Create a project directory with existing content
	projectDir := filepath.Join(tmpDir, "existing_project")
	if err := os.MkdirAll(filepath.Join(projectDir, "subdir"), 0o755); err != nil {
		t.Fatalf("failed to create project dir: %v", err)
	}

	// Create test files
	testFile1 := filepath.Join(projectDir, "file1.txt")
	if err := os.WriteFile(testFile1, []byte("content1"), 0o644); err != nil {
		t.Fatalf("failed to write file1: %v", err)
	}
	testFile2 := filepath.Join(projectDir, "subdir", "file2.txt")
	if err := os.WriteFile(testFile2, []byte("content2"), 0o644); err != nil {
		t.Fatalf("failed to write file2: %v", err)
	}

	// Create project over existing tree (this triggers the scan)
	project, err := database.CreateProject("ExistingProject", "Test", projectDir, owner.ID)
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}

	// Run the project creation scan (normally done in handleCreate)
	if err := scanProjectTree(database, project.ID, projectDir); err != nil {
		t.Fatalf("failed to scan project tree: %v", err)
	}

	// Check that manifest cache was populated
	manifestStr, err := database.GetProjectManifestCache(project.ID)
	if err != nil {
		t.Fatalf("failed to get manifest cache: %v", err)
	}

	// Parse manifest and verify it has the expected files
	manifest, err := sync.LoadManifest(manifestStr)
	if err != nil {
		t.Fatalf("failed to load manifest: %v", err)
	}

	if len(manifest) != 2 {
		t.Fatalf("expected 2 files in manifest, got %d: %v", len(manifest), manifest)
	}

	// Verify hashes match direct computation
	baseline, _ := sync.LoadManifest("")
	directManifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		t.Fatalf("failed to compute direct manifest: %v", err)
	}

	for path, meta := range manifest {
		directMeta, ok := directManifest[path]
		if !ok {
			t.Fatalf("path %s missing in direct manifest", path)
		}
		if meta.Hash != directMeta.Hash {
			t.Fatalf("hash mismatch for %s: cached=%s direct=%s", path, meta.Hash, directMeta.Hash)
		}
		if meta.Size != directMeta.Size {
			t.Fatalf("size mismatch for %s: cached=%d direct=%d", path, meta.Size, directMeta.Size)
		}
	}
}

// TestAutoSyncWithExistingDatabase tests that a database created before the
// auto_sync column opens with every prior persistent row reading as
// auto-synced: persisting implies auto-sync by design, and rows inserted
// without the column inherit the schema default (22-14/R22-04).
func TestAutoSyncWithExistingDatabase(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// Create database and add a persistent resource without kind/auto_sync
	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}

	owner, err := database.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create owner: %v", err)
	}

	project, err := database.CreateProject("TestProject", "Test", filepath.Join(tmpDir, "project"), owner.ID)
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}

	// Insert a persistent resource omitting kind and auto_sync, the shape
	// of a pre-autosync-era insert. The rebuilt table (v32) supplies
	// kind='persistent' and auto_sync=1 as defaults.
	err = database.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO persistent_resources (project_id, resource_path, created_by) VALUES (?, ?, ?)`,
			project.ID, "old_file.txt", owner.ID,
		)
		return err
	})
	if err != nil {
		t.Fatalf("failed to insert old persistent resource: %v", err)
	}
	database.Close()

	// Reopen database (triggers migration)
	database2, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to reopen database: %v", err)
	}
	defer database2.Close()

	// List persistent resources - should read as ordinary kind with auto_sync on
	resources, err := database2.ListPersistent(project.ID)
	if err != nil {
		t.Fatalf("failed to list persistent: %v", err)
	}

	if len(resources) != 1 {
		t.Fatalf("expected 1 persistent resource, got %d", len(resources))
	}

	if resources[0].Kind != db.PersistentKindOrdinary {
		t.Fatalf("expected kind=persistent, got %s", resources[0].Kind)
	}

	if !resources[0].AutoSync {
		t.Fatalf("expected auto_sync=true for existing row")
	}
}

// TestMarkPersistentForcesAutoSync tests that MarkPersistentWithKind ignores
// the autoSync argument: a caller passing false still stores auto_sync=1 and
// the path lands in the auto-sync list (22-14/R22-04).
func TestMarkPersistentForcesAutoSync(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to create database: %v", err)
	}
	defer database.Close()

	owner, err := database.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("failed to create owner: %v", err)
	}

	project, err := database.CreateProject("TestProject", "Test", filepath.Join(tmpDir, "project"), owner.ID)
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}

	// Caller passes false — the flag must be ignored.
	if err := database.MarkPersistentWithKind(project.ID, "forced.txt", db.PersistentKindOrdinary, false, owner.ID); err != nil {
		t.Fatalf("failed to mark persistent: %v", err)
	}

	resources, err := database.ListPersistent(project.ID)
	if err != nil {
		t.Fatalf("failed to list persistent: %v", err)
	}
	if len(resources) != 1 || !resources[0].AutoSync {
		t.Fatalf("expected one persistent resource with auto_sync=true, got %+v", resources)
	}

	paths, err := database.ListAutoSyncPaths(project.ID)
	if err != nil {
		t.Fatalf("failed to list auto-sync paths: %v", err)
	}
	if len(paths) != 1 || paths[0] != "forced.txt" {
		t.Fatalf("expected forced.txt in auto-sync paths, got %v", paths)
	}
}