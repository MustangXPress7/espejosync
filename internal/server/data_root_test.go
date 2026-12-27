package server

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"espejosync/internal/db"
)

// TestResolveDataRootBesideExe: no flag/setting → data_root is folder beside exe
func TestResolveDataRootBesideExe(t *testing.T) {
	exeDir := t.TempDir()
	root, err := ResolveDataRoot("", nil, exeDir)
	if err != nil {
		t.Fatalf("resolveDataRoot: %v", err)
	}
	if root != exeDir {
		t.Fatalf("resolveDataRoot = %q, want %q (folder beside exe)", root, exeDir)
	}
}

// TestResolveDataRootCLIFlag: --data-root X → all derived paths under X
func TestResolveDataRootCLIFlag(t *testing.T) {
	customRoot := filepath.Join(t.TempDir(), "custom-data")
	root, err := ResolveDataRoot(customRoot, nil, "")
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

// TestResolveDataRootSettings: server_data_dir setting → used as data_root
func TestResolveDataRootSettings(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	settingsDir := filepath.Join(t.TempDir(), "settings-data")
	if err := d.SetSetting("server_data_dir", settingsDir); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	root, err := ResolveDataRoot("", d, "")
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

// TestResolveDataRootInvocationStylesSameRoot pins G-24.15-4B: boot derives
// exeDir once from os.Executable(), so the three invocation styles —
// double-click/full path, ".\espejosync.exe" in console, bare name via PATH —
// all hand the resolver the same absolute exeDir and must land on the same
// root, never on a cwd-relative ./data.
func TestResolveDataRootInvocationStylesSameRoot(t *testing.T) {
	exeDir, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	styles := []string{".\\espejosync.exe", "espejosync.exe", filepath.Join(exeDir, "espejosync.exe")}
	for _, style := range styles {
		// Boot passes filepath.Dir(os.Executable()) for every style: the
		// resolver sees the identical absolute exeDir each time.
		root, err := ResolveDataRoot("", nil, exeDir)
		if err != nil {
			t.Fatalf("style %q: %v", style, err)
		}
		if root != exeDir {
			t.Fatalf("style %q: root = %q, want exeDir %q", style, root, exeDir)
		}
	}
}

// TestResolveDataRootFromRealExeDirDB pins the settings source: server_data_dir
// is read from the real database beside the exe (<exeDir>/database/
// espejosync.db), the CLI flag still wins over it, and a DB without the
// setting falls back to exeDir.
func TestResolveDataRootFromRealExeDirDB(t *testing.T) {
	exeDir := t.TempDir()
	dbDir := filepath.Join(exeDir, "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realDB, err := db.New(filepath.Join(dbDir, "espejosync.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer realDB.Close()

	root, err := ResolveDataRoot("", realDB, exeDir)
	if err != nil {
		t.Fatal(err)
	}
	if root != exeDir {
		t.Fatalf("no setting: root = %q, want exeDir %q", root, exeDir)
	}

	custom := filepath.Join(t.TempDir(), "moved-data")
	if err := realDB.SetSetting("server_data_dir", custom); err != nil {
		t.Fatal(err)
	}
	root, err = ResolveDataRoot("", realDB, exeDir)
	if err != nil {
		t.Fatal(err)
	}
	if root != custom {
		t.Fatalf("setting in real exeDir DB: root = %q, want %q", root, custom)
	}

	flagRoot := filepath.Join(t.TempDir(), "flag-data")
	root, err = ResolveDataRoot(flagRoot, realDB, exeDir)
	if err != nil {
		t.Fatal(err)
	}
	if root != flagRoot {
		t.Fatalf("CLI flag must win: root = %q, want %q", root, flagRoot)
	}
}

// TestPlatformDefaultRootDarwinBundle: exeDir inside a .app bundle
// (Contents/MacOS) resolves to ~/Library/Application Support/EspejoSync,
// never beside the executable inside the signed bundle (D-24.16-03).
func TestPlatformDefaultRootDarwinBundle(t *testing.T) {
	home := t.TempDir()
	exeDir := filepath.Join(t.TempDir(), "EspejoSync.app", "Contents", "MacOS")
	got := platformDefaultRoot("darwin", exeDir, "", home, "")
	want := filepath.Join(home, "Library", "Application Support", "EspejoSync")
	if got != want {
		t.Fatalf("platformDefaultRoot(bundle) = %q, want %q", got, want)
	}
}

// TestPlatformDefaultRootAppImage: $APPIMAGE set resolves under
// $XDG_DATA_HOME when present, otherwise ~/.local/share (D-24.16-03).
func TestPlatformDefaultRootAppImage(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg")
	exeDir := filepath.Join(t.TempDir(), "squashfs-root", "usr", "bin")

	got := platformDefaultRoot("linux", exeDir, "/opt/EspejoSync.AppImage", home, xdg)
	want := filepath.Join(xdg, "espejosync")
	if got != want {
		t.Fatalf("platformDefaultRoot(AppImage, XDG) = %q, want %q", got, want)
	}

	got = platformDefaultRoot("linux", exeDir, "/opt/EspejoSync.AppImage", home, "")
	want = filepath.Join(home, ".local", "share", "espejosync")
	if got != want {
		t.Fatalf("platformDefaultRoot(AppImage, no XDG) = %q, want %q", got, want)
	}
}

// TestPlatformDefaultRootPlainExeDir: a flat binary (tar.gz strip / Windows)
// with no packaging env keeps the historical beside-exe behaviour: "".
func TestPlatformDefaultRootPlainExeDir(t *testing.T) {
	home := t.TempDir()
	exeDir := filepath.Join(t.TempDir(), "bin")
	if got := platformDefaultRoot("linux", exeDir, "", home, ""); got != "" {
		t.Fatalf("platformDefaultRoot(plain) = %q, want empty (beside-exe)", got)
	}
}

// TestPlatformDefaultRootGOOSGate pins WR-02 (24.16 review): the bundle
// branch is darwin-only and the AppImage/XDG branch linux-only, so a Linux
// binary under an `.app`-shaped path never resolves to the macOS
// ~/Library root, darwin never emits an XDG root, and Windows never emits
// either packaged root.
func TestPlatformDefaultRootGOOSGate(t *testing.T) {
	home := t.TempDir()
	bundleExeDir := filepath.Join(t.TempDir(), "EspejoSync.app", "Contents", "MacOS")
	plainExeDir := filepath.Join(t.TempDir(), "squashfs-root", "usr", "bin")

	cases := []struct {
		name string
		goos string
		exe  string
		app  string
	}{
		{"linux bundle path yields no macOS root", "linux", bundleExeDir, ""},
		{"windows bundle path yields no macOS root", "windows", bundleExeDir, ""},
		{"darwin stray APPIMAGE yields no XDG root", "darwin", plainExeDir, "/opt/EspejoSync.AppImage"},
		{"windows stray APPIMAGE yields nothing", "windows", plainExeDir, "/opt/EspejoSync.AppImage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := platformDefaultRoot(tc.goos, tc.exe, tc.app, home, ""); got != "" {
				t.Errorf("platformDefaultRoot(%q, %q, %q) = %q, want empty", tc.goos, tc.exe, tc.app, got)
			}
		})
	}
}

// TestPlatformDefaultRootEmptyHomeGuards pins WR-01 (24.16 review): an
// empty or relative home must never yield a cwd-relative root — the pure
// core returns "" when the branch needs a home it does not have, and a
// relative XDG_DATA_HOME is ignored per the XDG spec.
func TestPlatformDefaultRootEmptyHomeGuards(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg")
	bundleExeDir := filepath.Join(t.TempDir(), "EspejoSync.app", "Contents", "MacOS")
	plainExeDir := filepath.Join(t.TempDir(), "squashfs-root", "usr", "bin")
	const appImage = "/opt/EspejoSync.AppImage"

	cases := []struct {
		name string
		goos string
		exe  string
		app  string
		home string
		xdg  string
		want string
	}{
		{"appimage empty home empty xdg", "linux", plainExeDir, appImage, "", "", ""},
		{"appimage empty home absolute xdg", "linux", plainExeDir, appImage, "", xdg, filepath.Join(xdg, "espejosync")},
		{"appimage home absolute relative xdg falls back to home", "linux", plainExeDir, appImage, home, "relative/xdg", filepath.Join(home, ".local", "share", "espejosync")},
		{"appimage empty home relative xdg", "linux", plainExeDir, appImage, "", "relative/xdg", ""},
		{"appimage relative home empty xdg", "linux", plainExeDir, appImage, "relativehome", "", ""},
		{"bundle empty home", "darwin", bundleExeDir, "", "", "", ""},
		{"bundle relative home", "darwin", bundleExeDir, "", "relativehome", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := platformDefaultRoot(tc.goos, tc.exe, tc.app, tc.home, tc.xdg); got != tc.want {
				t.Errorf("platformDefaultRoot(%q, app=%q, home=%q, xdg=%q) = %q, want %q",
					tc.goos, tc.app, tc.home, tc.xdg, got, tc.want)
			}
			// A non-empty result must always be absolute, never cwd-relative.
			if got := platformDefaultRoot(tc.goos, tc.exe, tc.app, tc.home, tc.xdg); got != "" && !filepath.IsAbs(got) && !strings.HasPrefix(got, "/") {
				t.Errorf("platformDefaultRoot(%q) = %q is not absolute", tc.name, got)
			}
		})
	}
}

// TestResolveDataRootPlatformSequence exercises the first/second execution
// sequence from a bundle: the settings DB is created in the platform root
// (pure core), an empty setting falls back to that platform root, and a
// persisted server_data_dir in that DB wins over the platform default on the
// next boot (D-24.16-03 priority: flag → setting → platform default).
func TestResolveDataRootPlatformSequence(t *testing.T) {
	home := t.TempDir()
	bundleExeDir := filepath.Join(t.TempDir(), "EspejoSync.app", "Contents", "MacOS")
	platformRoot := platformDefaultRoot("darwin", bundleExeDir, "", home, "")
	wantPlatform := filepath.Join(home, "Library", "Application Support", "EspejoSync")
	if platformRoot != wantPlatform {
		t.Fatalf("platform root = %q, want %q", platformRoot, wantPlatform)
	}
	if platformRoot == bundleExeDir || strings.HasPrefix(platformRoot, bundleExeDir) {
		t.Fatalf("platform root %q must never be inside the bundle %q", platformRoot, bundleExeDir)
	}

	// First execution from the bundle: boot opens (and creates) the settings
	// DB under the platform root, not inside Contents/MacOS.
	dbDir := filepath.Join(platformRoot, "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settingsDB, err := db.New(filepath.Join(dbDir, "espejosync.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer settingsDB.Close()

	// No setting yet: the pure-core platform fallback is the root (on darwin
	// the PlatformDataRoot wrapper hands exactly this value to
	// ResolveDataRoot's exeDir branch). On non-darwin hosts the wrapper
	// intentionally returns "" so beside-exe stays untouched.
	if v, err := settingsDB.GetSetting("server_data_dir"); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("first execution: GetSetting err=%v, want only no-rows", err)
	} else if strings.TrimSpace(v) != "" {
		t.Fatalf("first execution: server_data_dir = %q, want empty", v)
	}
	root, err := ResolveDataRoot("", settingsDB, bundleExeDir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" && root != platformRoot {
		t.Fatalf("no setting on darwin: root = %q, want platform root %q", root, platformRoot)
	}

	// Boot persists the resolved root; second execution: setting wins over
	// the platform default everywhere.
	custom := filepath.Join(t.TempDir(), "chosen-data")
	if err := settingsDB.SetSetting("server_data_dir", custom); err != nil {
		t.Fatal(err)
	}
	root, err = ResolveDataRoot("", settingsDB, bundleExeDir)
	if err != nil {
		t.Fatal(err)
	}
	if root != custom {
		t.Fatalf("setting wins: root = %q, want %q", root, custom)
	}
}

// TestResolveDataRootBootSourcePin pins main()'s boot block itself: the data
// root must come from os.Executable() via server.ResolveDataRoot, with no
// os.Args[0] derivation, no settings read from a pre-resolution
// db.New(config.Database.Path), and no cwd-relative "./data" fallback in the
// boot resolution block. WR-06 (24.16 review): it also pins the phase's
// central regression — server.PlatformDataRoot/settingsDir resolution must
// precede the db.New(settingsPath) open, and settingsPath must be built
// from settingsDir; deleting the chicken-and-egg block must fail here, not
// only in the post-tag macOS CI smoke.
func TestResolveDataRootBootSourcePin(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	mainPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "main.go")
	data, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)

	if !strings.Contains(src, "os.Executable()") {
		t.Error("main.go boot does not derive exeDir from os.Executable()")
	}
	if !strings.Contains(src, "server.ResolveDataRoot") {
		t.Error("main.go boot does not call server.ResolveDataRoot")
	}
	// WR-06: the packaged-install settingsDir pre-resolution must exist and
	// must run BEFORE the settings DB is opened, with settingsPath built
	// from settingsDir (never from the bundle exeDir).
	if !strings.Contains(src, "server.PlatformDataRoot") {
		t.Error("main.go boot does not call server.PlatformDataRoot (packaged settingsDir pre-resolution missing)")
	}
	if !strings.Contains(src, `filepath.Join(settingsDir, "database", "espejosync.db")`) {
		t.Error("main.go boot does not build settingsPath from settingsDir")
	}
	idxPlatform := strings.Index(src, "server.PlatformDataRoot(exeDir)")
	idxSettingsOpen := strings.Index(src, "db.New(settingsPath)")
	if idxPlatform < 0 {
		t.Error("main.go boot does not resolve server.PlatformDataRoot(exeDir)")
	} else if idxSettingsOpen < 0 {
		t.Error("main.go boot does not open db.New(settingsPath)")
	} else if idxPlatform > idxSettingsOpen {
		t.Errorf("main.go boot opens the settings DB (index %d) before PlatformDataRoot resolution (index %d): the DB would be created inside the .app bundle", idxSettingsOpen, idxPlatform)
	}
	if strings.Contains(src, "os.Args[0]") {
		t.Error("main.go still derives a path from os.Args[0]")
	}

	start := strings.Index(src, "// Resolve data_root")
	if start < 0 {
		start = strings.Index(src, "ResolveDataRoot")
	}
	end := strings.Index(src, "// Create all subdirectories")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("cannot bound boot block (start=%d end=%d)", start, end)
	}
	block := src[start:end]
	for _, banned := range []string{"os.Args[0]", "db.New(config.Database.Path)", `"./data"`} {
		if strings.Contains(block, banned) {
			t.Errorf("boot block still contains %s", banned)
		}
	}
	for _, want := range []string{"server.PlatformDataRoot", "settingsDir", "db.New(settingsPath)"} {
		if !strings.Contains(block, want) {
			t.Errorf("boot block is missing %s (packaged settingsDir pre-resolution must live inside the boot block)", want)
		}
	}
}
