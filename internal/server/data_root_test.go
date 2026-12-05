package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"espejosync/internal/db"
)

// TestDataRootDefaultBesideExe: no flag/setting → data_root is folder beside exe
func TestDataRootDefaultBesideExe(t *testing.T) {
	exeDir := t.TempDir()
	root, err := resolveDataRoot("", nil, exeDir)
	if err != nil {
		t.Fatalf("resolveDataRoot: %v", err)
	}
	if root != exeDir {
		t.Fatalf("resolveDataRoot = %q, want %q (folder beside exe)", root, exeDir)
	}
}

// TestDataRootFromCLIFlag: --data-root X → all derived paths under X
func TestDataRootFromCLIFlag(t *testing.T) {
	customRoot := filepath.Join(t.TempDir(), "custom-data")
	root, err := resolveDataRoot(customRoot, nil, "")
	if err != nil {
		t.Fatalf("resolveDataRoot: %v", err)
	}
	if root != customRoot {
		t.Fatalf("resolveDataRoot = %q, want %q (CLI flag)", root, customRoot)
	}

	// All derived paths must live under the custom root
	dbPath, storageRoot, logDir, tempDir := resolveDataPaths(root)
	for _, p := range []string{dbPath, storageRoot, logDir, tempDir} {
		if !strings.HasPrefix(p, customRoot) {
			t.Fatalf("derived path %q is not under custom root %q", p, customRoot)
		}
	}
}

// TestDataRootFromSettings: server_data_dir setting → used as data_root
func TestDataRootFromSettings(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	settingsDir := filepath.Join(t.TempDir(), "settings-data")
	if err := d.SetSetting("server_data_dir", settingsDir); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	root, err := resolveDataRoot("", d, "")
	if err != nil {
		t.Fatalf("resolveDataRoot: %v", err)
	}
	if root != settingsDir {
		t.Fatalf("resolveDataRoot = %q, want %q (settings KV)", root, settingsDir)
	}
}

// TestDBPathUnderDataRoot: DB opened at <data-root>/database/espejosync.db
func TestDBPathUnderDataRoot(t *testing.T) {
	dataRoot := t.TempDir()
	dbPath, _, _, _ := resolveDataPaths(dataRoot)
	want := filepath.Join(dataRoot, "database", "espejosync.db")
	if dbPath != want {
		t.Fatalf("dbPath = %q, want %q", dbPath, want)
	}
}

// TestLogPathUnderDataRoot: slog writes to <data-root>/logs/espejosync.log
func TestLogPathUnderDataRoot(t *testing.T) {
	dataRoot := t.TempDir()
	_, _, logDir, _ := resolveDataPaths(dataRoot)
	want := filepath.Join(dataRoot, "logs")
	if logDir != want {
		t.Fatalf("logDir = %q, want %q", logDir, want)
	}
}

// TestStagingDirUsesDataRootTemp: stagingDir fallback root is
// <data-root>/temp/espejosync-staging/<projectID>, never os.TempDir()
func TestStagingDirUsesDataRootTemp(t *testing.T) {
	tempDir := filepath.Join(t.TempDir(), "temp")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	root, err := stagingDir(7, "", "", tempDir, 2)
	if err != nil {
		t.Fatalf("stagingDir: %v", err)
	}
	want := filepath.Join(tempDir, "espejosync-staging", "7")
	if root != want {
		t.Fatalf("stagingDir = %q, want %q", root, want)
	}
	if root == os.TempDir() {
		t.Fatal("stagingDir returned bare os.TempDir(), which is forbidden")
	}
	// stagingDir creates <root>/<userID>
	if _, err := os.Stat(filepath.Join(root, "2")); err != nil {
		t.Fatalf("expected <root>/2 to exist: %v", err)
	}
}

// TestDefaultStorageRoot: project without StoragePath → <data-root>/storage/<proyecto>/
func TestDefaultStorageRoot(t *testing.T) {
	dataRoot := t.TempDir()
	storageRoot := filepath.Join(dataRoot, "storage")
	project := &db.Project{Name: "mi-proyecto"}

	got := projectDirFor(project, storageRoot)
	want := filepath.Join(storageRoot, "projects", "mi-proyecto")
	if got != want {
		t.Fatalf("projectDirFor = %q, want %q", got, want)
	}
}

// TestAbsoluteStoragePathUnchanged: project with absolute StoragePath keeps its path (D-07/D-12)
func TestAbsoluteStoragePathUnchanged(t *testing.T) {
	absPath := `H:\Proyectos Software\EspejoSync\user-project`
	project := &db.Project{Name: "otro", StoragePath: absPath}

	got := projectDirFor(project, filepath.Join(t.TempDir(), "storage"))
	if got != absPath {
		t.Fatalf("projectDirFor = %q, want %q (absolute StoragePath unchanged)", got, absPath)
	}
}

// TestAllDerivedPathsPassResolvePath: every derived path is canonicalized and stays under data_root
func TestAllDerivedPathsPassResolvePath(t *testing.T) {
	dataRoot := t.TempDir()
	dbPath, storageRoot, logDir, tempDir := resolveDataPaths(dataRoot)

	// Each derived path must resolve under dataRoot via ResolvePath
	for _, rel := range []string{
		filepath.Join("database", "espejosync.db"),
		filepath.Join("storage"),
		filepath.Join("logs"),
		filepath.Join("temp"),
	} {
		absTarget, relPath, err := ResolvePath(dataRoot, rel)
		if err != nil {
			t.Fatalf("ResolvePath(%q, %q) failed: %v", dataRoot, rel, err)
		}
		if relPath == ".." || strings.HasPrefix(relPath, ".."+string(filepath.Separator)) {
			t.Fatalf("ResolvePath(%q, %q) escapes data_root: absTarget=%q", dataRoot, rel, absTarget)
		}
	}

	// Verify the concrete derived paths match resolveDataPaths output
	expectedDB := filepath.Join(dataRoot, "database", "espejosync.db")
	if dbPath != expectedDB {
		t.Fatalf("dbPath = %q, want %q", dbPath, expectedDB)
	}
	expectedStorage := filepath.Join(dataRoot, "storage")
	if storageRoot != expectedStorage {
		t.Fatalf("storageRoot = %q, want %q", storageRoot, expectedStorage)
	}
	expectedLog := filepath.Join(dataRoot, "logs")
	if logDir != expectedLog {
		t.Fatalf("logDir = %q, want %q", logDir, expectedLog)
	}
	expectedTemp := filepath.Join(dataRoot, "temp")
	if tempDir != expectedTemp {
		t.Fatalf("tempDir = %q, want %q", tempDir, expectedTemp)
	}
}
