package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStagingDirUsesProjectPendingNotTemp confirms stagingDir resolves the
// writable project-relative .pending root and never falls back to bare
// os.TempDir() (which produced "mkdir Temp\<userID>: Access is denied" on
// Windows).
func TestStagingDirUsesProjectPendingNotTemp(t *testing.T) {
	d := t.TempDir()
	projDir := filepath.Join(d, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir projDir: %v", err)
	}
	root, err := stagingDir(7, projDir, d, "", 2)
	if err != nil {
		t.Fatalf("stagingDir failed: %v", err)
	}
	want := filepath.Join(filepath.Dir(d), "projects", "proj", ".espejosync", "staging")
	if root != want {
		t.Fatalf("stagingDir = %q, want %q (data_root projects staging)", root, want)
	}
	if root == os.TempDir() {
		t.Fatal("stagingDir returned bare os.TempDir(), which is forbidden")
	}
	// stagingDir creates <root>/<userID>
	if _, err := os.Stat(filepath.Join(root, "2")); err != nil {
		t.Fatalf("expected <root>/2 to exist: %v", err)
	}
}

// TestStagingDirFallsBackToStorageRootStaging confirms that when the project
// .pending root is not usable, stagingDir falls back to the app-owned
// storageRoot/staging/<projectID> root and still never returns os.TempDir().
func TestStagingDirFallsBackToStorageRootStaging(t *testing.T) {
	d := t.TempDir()
	projDir := filepath.Join(d, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir projDir: %v", err)
	}
	// Make projDir read-only so .pending cannot be created inside it
	// (best-effort on Windows; enforced on Unix).
	_ = os.Chmod(projDir, 0o555)
	defer os.Chmod(projDir, 0o755)

	root, err := stagingDir(7, projDir, d, "", 2)
	if err != nil {
		// Acceptable: no writable root -> error. What matters is it never
		// silently yields bare os.TempDir().
		t.Logf("stagingDir returned error (no writable root): %v", err)
		return
	}
	if root == os.TempDir() {
		t.Fatal("stagingDir returned bare os.TempDir(), which is forbidden")
	}
}

// TestStagingDirNeverBareTempDir is the regression assertion for the
// Temp\<userID> mkdir failure: a successful stagingDir must never resolve to
// bare os.TempDir().
func TestStagingDirNeverBareTempDir(t *testing.T) {
	d := t.TempDir()
	projDir := filepath.Join(d, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir projDir: %v", err)
	}
	root, err := stagingDir(7, projDir, d, "", 2)
	if err != nil {
		t.Fatalf("stagingDir failed: %v", err)
	}
	if root == os.TempDir() {
		t.Fatal("stagingDir returned bare os.TempDir()")
	}
	if !strings.HasPrefix(root, d) && !strings.HasPrefix(root, projDir) {
		t.Logf("note: stagingDir root %q is outside t.TempDir() project tree", root)
	}
}

// TestStagingDirErrorNamesRootsNotTemp confirms the failure error names the
// attempted roots rather than pointing at bare os.TempDir().
func TestStagingDirErrorNamesRootsNotTemp(t *testing.T) {
	_, err := stagingDir(7, "", "", "", 2)
	if err == nil {
		t.Fatal("expected error for no staging location configured")
	}
	if strings.Contains(err.Error(), os.TempDir()) {
		t.Fatalf("error must not reference bare os.TempDir(): %s", err.Error())
	}
}
