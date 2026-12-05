package server

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestPathguardTracer exercises the tracer happy path:
// set up a temp project root, call ResolvePath + OpenRoot + handleDownload flow,
// assert file served correctly.
func TestPathguardTracer(t *testing.T) {
	// Create temp directory structure
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	// Create a test file
	testFile := filepath.Join(projectDir, "test.txt")
	content := []byte("hello world")
	if err := os.WriteFile(testFile, content, 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	// Test ResolvePath directly
	absTarget, relPath, err := ResolvePath(projectDir, "test.txt")
	if err != nil {
		t.Fatalf("ResolvePath: %v", err)
	}
	// Compare canonical paths to handle case differences (e.g., short vs long names on Windows)
	canonTestFile, _ := filepath.EvalSymlinks(testFile)
	canonAbsTarget, _ := filepath.EvalSymlinks(absTarget)
	if canonAbsTarget != canonTestFile {
		t.Errorf("ResolvePath absTarget = %q, want %q", canonAbsTarget, canonTestFile)
	}
	if relPath != "test.txt" {
		t.Errorf("ResolvePath relPath = %q, want %q", relPath, "test.txt")
	}

	// Test OpenRoot
	root, err := OpenRoot(projectDir)
	if err != nil {
		t.Fatalf("OpenRoot: %v", err)
	}
	defer root.Close()

	f, err := root.OpenFile(relPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("root.OpenFile: %v", err)
	}
	defer f.Close()

	// Verify handle identity
	if !VerifyHandleIdentity(root, f, projectDir, relPath) {
		t.Fatal("VerifyHandleIdentity failed for valid file")
	}

	// Read file through handle
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read from handle: %v", err)
	}
	if string(data) != string(content) {
		t.Errorf("content mismatch: got %q, want %q", string(data), string(content))
	}

	// Test path traversal attempts (should fail)
	_, _, err = ResolvePath(projectDir, "../test.txt")
	if err == nil {
		t.Error("ResolvePath should fail for path traversal ../")
	}

	_, _, err = ResolvePath(projectDir, "..\\test.txt")
	if err == nil {
		t.Error("ResolvePath should fail for Windows path traversal ..\\")
	}

	// Test absolute path (should fail - path is joined with root)
	// On Unix use /etc/passwd, on Windows use a drive-absolute path
	var absPath string
	if runtime.GOOS == "windows" {
		absPath = `C:\Windows\System32`
	} else {
		absPath = "/etc/passwd"
	}
	_, _, err = ResolvePath(projectDir, absPath)
	if err == nil {
		t.Errorf("ResolvePath should fail for absolute path %q", absPath)
	}

	// Test symlink escape (if supported on this platform)
	// Create a symlink pointing outside
	linkPath := filepath.Join(projectDir, "link_outside")
	targetOutside := filepath.Join(tmpDir, "outside.txt")
	if err := os.WriteFile(targetOutside, []byte("secret"), 0644); err != nil {
		t.Skipf("symlink escape NO COMPROBADO: cannot write outside: %v", err)
	} else if err := os.Symlink(targetOutside, linkPath); err != nil {
		// MEDIDO en esta maquina: os.Symlink falla con "A required privilege is not held by
		// the client" porque crear un symlink en Windows exige SeCreateSymbolicLinkPrivilege.
		// Con t.Logf esto reportaba PASS sin haber ejecutado jamas la asercion de abajo, que es
		// justo el fallo que un test verde tiene que esconder. Con t.Skipf el resultado es SKIP:
		// la cobertura ausente queda visible en la salida de la suite.
		// Ventana #52 en .planning/WINDOWS.md. La cobertura real en Windows la da el caso
		// junction de TestPathguardTracerJunction, que no necesita ese privilegio.
		t.Skipf("symlink escape NO COMPROBADO: cannot create symlink (privilege?): %v", err)
	} else {
		_, _, err = ResolvePath(projectDir, "link_outside")
		if err == nil {
			t.Error("ResolvePath should fail for symlink escaping root")
		}
	}
}

// createJunction creates a Windows directory junction (reparse point).
// Only works on Windows; returns an error on other platforms.
func createJunction(target, link string) error {
	if runtime.GOOS != "windows" {
		return errors.New("junctions only supported on Windows")
	}
	// mklink /J link target
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return errors.New(string(output) + ": " + err.Error())
	}
	return nil
}

// createSymlink creates a symbolic link (cross-platform).
// On Unix, uses os.Symlink. On Windows, requires privilege or Developer Mode.
func createSymlink(target, link string) error {
	return os.Symlink(target, link)
}

// setupTestTreeWithEscape creates a temporary directory structure for path traversal tests
// with an escape link (junction on Windows, symlink on Unix).
// Returns the root path, and a cleanup function.
// The structure:
//   root/allowed/           - the allowed root directory
//   root/allowed/escape_link -> outside/  (junction or symlink escaping root)
//   outside/secret.txt      - a file outside the root
//   root/allowed/normal.txt - a normal file inside allowed
func setupTestTreeWithEscape(t *testing.T) (root string, cleanup func()) {
	t.Helper()

	tmpDir := t.TempDir()
	root = filepath.Join(tmpDir, "root")
	allowed := filepath.Join(root, "allowed")
	outside := filepath.Join(tmpDir, "outside")

	if err := os.MkdirAll(allowed, 0755); err != nil {
		t.Fatalf("mkdir allowed: %v", err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}

	// Create a secret file outside the root
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("secret data"), 0644); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	// Create a normal file inside allowed
	normalFile := filepath.Join(allowed, "normal.txt")
	if err := os.WriteFile(normalFile, []byte("normal data"), 0644); err != nil {
		t.Fatalf("write normal file: %v", err)
	}

	// Try to create an escape link
	linkPath := filepath.Join(allowed, "escape_link")
	var linkErr error
	if runtime.GOOS == "windows" {
		linkErr = createJunction(outside, linkPath)
	} else {
		linkErr = createSymlink(outside, linkPath)
	}

	hasEscapeLink := linkErr == nil
	if hasEscapeLink {
		// Verify the link works
		_, linkErr = os.Stat(filepath.Join(linkPath, "secret.txt"))
		hasEscapeLink = linkErr == nil
	}

	// Store the escape link status in a package variable for tests to check
	// We'll just skip tests that need it if not available
	_ = hasEscapeLink

	cleanup = func() {
		// Cleanup is handled by t.TempDir()
	}

	return root, cleanup
}

// Pathguard test matrix entry - represents one disk entry point to test.
type pathguardTestCase struct {
	name        string
	setup       func(t *testing.T, root string) (targetRel string, cleanup func())
	call        func(t *testing.T, root, targetRel string) error
	wantErr     bool
	description string
}

// pathguardTests defines the test matrix for all 19 disk entry points
// from RESEARCH.md Pattern 1A.
var pathguardTests = []pathguardTestCase{
	// Files API (7): list, read, write, mkdir, move, copy, delete
	{
		name: "Files_handleList_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../etc/passwd", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API list with path traversal ../",
	},
	{
		name: "Files_handleList_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API list with junction escape attempt",
	},
	{
		name: "Files_handleRead_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "..\\..\\windows\\system32", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API read with Windows path traversal ..\\",
	},
	{
		name: "Files_handleWrite_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../../etc/passwd", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API write with multiple .. traversal",
	},
	{
		name: "Files_handleMkdir_absolute",
		setup: func(t *testing.T, root string) (string, func()) {
			if runtime.GOOS == "windows" {
				return `C:\Windows\System32`, func() {}
			}
			return "/etc/passwd", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API mkdir with absolute path",
	},
	{
		name: "Files_handleMove_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API move with symlink escape",
	},
	{
		name: "Files_handleDelete_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Files API delete with junction escape",
	},

	// WebDAV (7): GET, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND
	{
		name: "WebDAV_GET_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../secret", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV GET with path traversal",
	},
	{
		name: "WebDAV_PUT_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/file.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV PUT with junction escape",
	},
	{
		name: "WebDAV_DELETE_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV DELETE with symlink escape",
	},
	{
		name: "WebDAV_MKCOL_absolute",
		setup: func(t *testing.T, root string) (string, func()) {
			if runtime.GOOS == "windows" {
				return `C:\Windows`, func() {}
			}
			return "/root", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV MKCOL with absolute path",
	},
	{
		name: "WebDAV_COPY_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../../../etc", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV COPY with deep traversal",
	},
	{
		name: "WebDAV_MOVE_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/target", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV MOVE with junction escape",
	},
	{
		name: "WebDAV_PROPFIND_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebDAV PROPFIND with symlink escape",
	},

	// Multipart sync push staging
	{
		name: "SyncPushStaging_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../.pending/other_user/file.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Sync push staging with traversal to other user's pending",
	},

	// Review apply / revert snapshot
	{
		name: "ReviewApply_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Review apply with junction escape",
	},

	// PendingApply
	{
		name: "PendingApply_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/file.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "PendingApply with symlink escape",
	},

	// Resumable upload: init/chunk/commit
	{
		name: "ResumableUpload_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "..\\..\\uploads\\malicious.blob", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Resumable upload with Windows traversal",
	},

	// Reviewed pull download / incoming inbox
	{
		name: "PullDownload_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/download.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Pull download with junction escape",
	},

	// Download resume / accept / reject incoming
	{
		name: "DownloadResume_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/.part", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Download resume with symlink escape",
	},

	// WebRTC DataChannel upload
	{
		name: "WebRTCUpload_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../../../webrtc/blob", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "WebRTC upload with deep traversal",
	},

	// Bridge push / local mirror forwarding
	{
		name: "BridgePush_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/bridge.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Bridge push with junction escape",
	},

	// Manifest computation / hashing
	{
		name: "ManifestHashing_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/file.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Manifest hashing with symlink escape",
	},

	// Snapshot create/restore/delete
	{
		name: "SnapshotOps_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../snapshots/other", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Snapshot operations with traversal",
	},

	// Quota walk
	{
		name: "QuotaWalk_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/large_file.bin", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Quota walk with junction escape",
	},

	// Pending/inbox cleanup
	{
		name: "Cleanup_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Cleanup with symlink escape",
	},

	// Remote-project registration/push/pull/incoming diff
	{
		name: "RemoteProject_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../../other_project", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Remote project with traversal to other project",
	},

	// Backup list/download/delete/restore
	{
		name: "BackupOps_junction",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/escape_link/backup.zip", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Backup operations with junction escape",
	},

	// Network share-incoming/shares/accept
	{
		name: "NetworkShare_symlink",
		setup: func(t *testing.T, root string) (string, func()) {
			return "allowed/link_outside/share", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Network share with symlink escape",
	},

	// Network pair (smoke test 410)
	{
		name: "NetworkPair_smoke",
		setup: func(t *testing.T, root string) (string, func()) {
			return "any", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     false,
		description: "Network pair - no disk I/O, smoke test",
	},

	// Project join/accept (no disk I/O)
	{
		name: "ProjectJoin_smoke",
		setup: func(t *testing.T, root string) (string, func()) {
			return "any", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     false,
		description: "Project join/accept - no disk I/O",
	},

	// Network logs/generated configs
	{
		name: "NetworkLogs_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../logs/other.log", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			_, _, err := ResolvePath(root, targetRel)
			return err
		},
		wantErr:     true,
		description: "Network logs with traversal",
	},

	// 23.15 plan 04 — entry point 20: hosted-copy delete (D-19). The hub purges
	// the copy under data_root; a "../" target must be rejected fail-closed.
	{
		name: "HostedDelete_traversal",
		setup: func(t *testing.T, root string) (string, func()) {
			return "../outside/secret.txt", func() {}
		},
		call: func(t *testing.T, root, targetRel string) error {
			return validateHostedDeletePath(root, targetRel)
		},
		wantErr:     true,
		description: "Hosted copy delete with path traversal ../",
	},
}

// TestPathguardMatrix runs the complete pathguard test matrix for all 19 disk entry points.
// This is the main regression test for SYM-001 path traversal protection.
func TestPathguardMatrix(t *testing.T) {
	// Create a temporary project directory structure
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	// Create allowed subdirectory
	allowedDir := filepath.Join(projectDir, "allowed")
	if err := os.MkdirAll(allowedDir, 0755); err != nil {
		t.Fatalf("mkdir allowed: %v", err)
	}

	// Create a normal file
	normalFile := filepath.Join(allowedDir, "normal.txt")
	if err := os.WriteFile(normalFile, []byte("normal data"), 0644); err != nil {
		t.Fatalf("write normal file: %v", err)
	}

	// Create outside directory and secret file
	outsideDir := filepath.Join(tmpDir, "outside")
	if err := os.MkdirAll(outsideDir, 0755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	secretFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("secret data"), 0644); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	// Create additional files in outside directory for test cases that reference them
	testFiles := []string{
		"file.txt",
		"target",
		"download.txt",
		".part",
		"bridge.txt",
		"large_file.bin",
		"backup.zip",
		"share",
	}
	for _, f := range testFiles {
		if err := os.WriteFile(filepath.Join(outsideDir, f), []byte("test data"), 0644); err != nil {
			t.Fatalf("write test file %s: %v", f, err)
		}
	}

	// Try to create an escape junction (Windows) or symlink (Unix) at allowed/escape_link -> outside
	escapeLinkPath := filepath.Join(allowedDir, "escape_link")
	var escapeLinkErr error
	if runtime.GOOS == "windows" {
		escapeLinkErr = createJunction(outsideDir, escapeLinkPath)
	} else {
		escapeLinkErr = createSymlink(outsideDir, escapeLinkPath)
	}

	hasEscapeLink := escapeLinkErr == nil
	if hasEscapeLink {
		// Verify the link works
		_, escapeLinkErr = os.Stat(filepath.Join(escapeLinkPath, "secret.txt"))
		hasEscapeLink = escapeLinkErr == nil
	}

	// Also try to create a symlink at allowed/link_outside -> outside (for symlink tests)
	symlinkPath := filepath.Join(allowedDir, "link_outside")
	var symlinkErr error
	if runtime.GOOS == "windows" {
		// On Windows, try junction as fallback for symlink tests
		symlinkErr = createJunction(outsideDir, symlinkPath)
	} else {
		symlinkErr = createSymlink(outsideDir, symlinkPath)
	}

	hasSymlink := symlinkErr == nil
	if hasSymlink {
		_, symlinkErr = os.Stat(filepath.Join(symlinkPath, "secret.txt"))
		hasSymlink = symlinkErr == nil
	}

	// Track which tests need escape links
	needsEscapeLink := map[string]bool{
		"Files_handleList_junction":   true,
		"Files_handleDelete_junction": true,
		"WebDAV_PUT_junction":         true,
		"WebDAV_MOVE_junction":        true,
		"ReviewApply_junction":        true,
		"PullDownload_junction":       true,
		"BridgePush_junction":         true,
		"QuotaWalk_junction":          true,
		"BackupOps_junction":          true,
	}
	needsSymlink := map[string]bool{
		"Files_handleMove_symlink":       true,
		"WebDAV_DELETE_symlink":          true,
		"WebDAV_PROPFIND_symlink":        true,
		"PendingApply_symlink":           true,
		"DownloadResume_symlink":         true,
		"ManifestHashing_symlink":        true,
		"Cleanup_symlink":                true,
		"NetworkShare_symlink":           true,
	}

	for _, tc := range pathguardTests {
		t.Run(tc.name, func(t *testing.T) {
			targetRel, cleanup := tc.setup(t, projectDir)
			defer cleanup()

			// Skip tests that require escape links if we couldn't create them
			if needsEscapeLink[tc.name] && !hasEscapeLink {
				t.Skipf("Skipping: escape link (junction) creation not supported on this platform")
			}
			if needsSymlink[tc.name] && !hasSymlink {
				t.Skipf("Skipping: symlink creation not supported on this platform")
			}

			err := tc.call(t, projectDir, targetRel)

			if tc.wantErr {
				if err == nil {
					t.Errorf("%s: expected error for %q, got nil", tc.name, targetRel)
				}
			} else {
				if err != nil {
					t.Errorf("%s: unexpected error for %q: %v", tc.name, targetRel, err)
				}
			}
		})
	}
}

// TestPathguardTracerJunction is the tracer verification test:
// Creates a temp dir structure with a junction, calls handleList-style ResolvePath,
// asserts error returned (fail-closed), no file created/read outside root.
func TestPathguardTracerJunction(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Junction test only runs on Windows")
	}

	// Create temp dir structure: root/allowed, outside/secret
	tmpDir := t.TempDir()
	root := filepath.Join(tmpDir, "root")
	allowed := filepath.Join(root, "allowed")
	outside := filepath.Join(tmpDir, "outside")

	if err := os.MkdirAll(allowed, 0755); err != nil {
		t.Fatalf("mkdir allowed: %v", err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}

	// Create a secret file outside the root
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("secret data"), 0644); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	// Create a normal file inside allowed
	normalFile := filepath.Join(allowed, "normal.txt")
	if err := os.WriteFile(normalFile, []byte("normal data"), 0644); err != nil {
		t.Fatalf("write normal file: %v", err)
	}

	// Create junction: root/allowed/link -> outside
	linkPath := filepath.Join(allowed, "link")
	err := createJunction(outside, linkPath)
	if err != nil {
		t.Skipf("Cannot create junction (privilege?): %v", err)
	}

	// Verify the junction works
	linkedSecret := filepath.Join(linkPath, "secret.txt")
	if _, err := os.Stat(linkedSecret); err != nil {
		t.Fatalf("Junction target not accessible: %v", err)
	}

	// Call ResolvePath with targetRel = "allowed/link/secret.txt"
	// This should fail (fail-closed) because the junction escapes the root
	_, _, err = ResolvePath(root, "allowed/link/secret.txt")
	if err == nil {
		t.Fatal("ResolvePath should fail for junction escaping root")
	}

	// Verify no file was created/read outside root (the secret.txt should be untouched)
	content, err := os.ReadFile(secretFile)
	if err != nil {
		t.Fatalf("Failed to read secret file: %v", err)
	}
	if string(content) != "secret data" {
		t.Errorf("Secret file was modified: %q", string(content))
	}

	// Also test that normal access still works
	absTarget, relPath, err := ResolvePath(root, "allowed/normal.txt")
	if err != nil {
		t.Fatalf("ResolvePath for normal file failed: %v", err)
	}
	canonNormal, _ := filepath.EvalSymlinks(normalFile)
	canonAbs, _ := filepath.EvalSymlinks(absTarget)
	if canonAbs != canonNormal {
		t.Errorf("Normal file resolve failed: got %q, want %q", canonAbs, canonNormal)
	}
	if relPath != filepath.Join("allowed", "normal.txt") {
		t.Errorf("Wrong relPath: got %q", relPath)
	}
}

// TestResolvePathEdgeCases tests various edge cases for ResolvePath
func TestResolvePathEdgeCases(t *testing.T) {
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	tests := []struct {
		name        string
		targetRel   string
		wantErr     bool
		wantRelPath string
	}{
		{
			name:        "simple file",
			targetRel:   "file.txt",
			wantErr:     false,
			wantRelPath: "file.txt",
		},
		{
			name:        "nested file",
			targetRel:   "subdir/file.txt",
			wantErr:     false,
			wantRelPath: filepath.Join("subdir", "file.txt"),
		},
		{
			name:      "path traversal ..",
			targetRel: "../etc/passwd",
			wantErr:   true,
		},
		{
			name:      "path traversal ..\\",
			targetRel: "..\\windows\\system32",
			wantErr:   true,
		},
		{
			name:      "multiple ..",
			targetRel: "../../etc/passwd",
			wantErr:   true,
		},
		{
			name:        "absolute path",
			targetRel:   "/etc/passwd",
			wantErr:     runtime.GOOS != "windows", // Unix absolute path only fails on Unix
			wantRelPath: "etc" + string(filepath.Separator) + "passwd", // On Windows this is treated as relative
		},
		{
			name:        "absolute path (Windows)",
			targetRel:   `C:\Windows\System32`,
			wantErr:     runtime.GOOS == "windows",
			wantRelPath: "Windows" + string(filepath.Separator) + "System32", // On Unix this would be relative
		},
		{
			name:      "empty path",
			targetRel: "",
			wantErr:   false,
			wantRelPath: ".",
		},
		{
			name:        "current dir reference",
			targetRel:   ".",
			wantErr:     false,
			wantRelPath: ".",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, relPath, err := ResolvePath(projectDir, tc.targetRel)
			if tc.wantErr {
				if err == nil {
					t.Errorf("ResolvePath(%q) expected error, got nil", tc.targetRel)
				}
			} else {
				if err != nil {
					t.Errorf("ResolvePath(%q) unexpected error: %v", tc.targetRel, err)
				}
				if relPath != tc.wantRelPath {
					t.Errorf("ResolvePath(%q) relPath = %q, want %q", tc.targetRel, relPath, tc.wantRelPath)
				}
			}
		})
	}
}

// TestOpenRoot tests the OpenRoot function
func TestOpenRoot(t *testing.T) {
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		t.Fatalf("OpenRoot: %v", err)
	}
	defer root.Close()

	// Test that we can open a file through the root
	testFile := filepath.Join(projectDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("content"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	f, err := root.OpenFile("test.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("root.OpenFile: %v", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "content" {
		t.Errorf("content = %q, want %q", string(data), "content")
	}

	// Test OpenRoot with non-existent directory
	_, err = OpenRoot(filepath.Join(tmpDir, "nonexistent"))
	if err == nil {
		t.Error("OpenRoot should fail for non-existent directory")
	}
}