package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestVerifyValidSHA256(t *testing.T) {
	content := []byte("hello espejosync artifact")
	h := sha256.Sum256(content)
	path := filepath.Join(t.TempDir(), "artifact.bin")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err := Verify(path, hex.EncodeToString(h[:]))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected verify to return true for a valid SHA-256")
	}
}

func TestVerifyRejectsMismatch(t *testing.T) {
	content := []byte("hello espejosync artifact")
	path := filepath.Join(t.TempDir(), "artifact.bin")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	// Witness exe that must never be mutated.
	exePath := filepath.Join(t.TempDir(), "exe-witness")
	if err := os.WriteFile(exePath, []byte("ORIGINAL-EXE-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(exePath)

	ok, err := Verify(path, strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected verify to return false for a mismatched SHA-256")
	}
	after, _ := os.ReadFile(exePath)
	if string(after) != string(before) {
		t.Fatalf("witness exe was mutated: before=%q after=%q", before, after)
	}
}

func TestCheckSelectsAssetForPlatform(t *testing.T) {
	manifest := fmt.Sprintf(`{"version":"beta 0.2.0","assets":[
		{"os":"windows","arch":"amd64","url":"http://example.com/win.exe","sha256":"abc"},
		{"os":"linux","arch":"amd64","url":"http://example.com/linux","sha256":"def"},
		{"os":"darwin","arch":"arm64","url":"http://example.com/mac","sha256":"ghi"}
	]}`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifest))
	}))
	defer srv.Close()

	info, err := Check(context.Background(), http.DefaultClient, srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Version != "beta 0.2.0" {
		t.Fatalf("expected version beta 0.2.0, got %q", info.Version)
	}
	if info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		t.Fatalf("expected platform %s/%s, got %s/%s", runtime.GOOS, runtime.GOARCH, info.OS, info.Arch)
	}

	// Manifest without an asset for the current platform -> no update.
	manifestNoPlatform := `{"version":"beta 0.2.0","assets":[
		{"os":"linux","arch":"amd64","url":"http://example.com/linux","sha256":"def"}
	]}`
	// Ensure the current platform is not linux/amd64 for this assertion to be meaningful.
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		manifestNoPlatform = `{"version":"beta 0.2.0","assets":[
			{"os":"windows","arch":"amd64","url":"http://example.com/win.exe","sha256":"abc"}
		]}`
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifestNoPlatform))
	}))
	defer srv2.Close()

	info2, err := Check(context.Background(), http.DefaultClient, srv2.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info2.URL != "" || info2.Version != "" {
		t.Fatalf("expected 'sin actualización' (empty info), got %+v", info2)
	}
}

func TestCheckRetryOn429(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"version":"v","assets":[{"os":%q,"arch":%q,"url":"u","sha256":"h"}]}`, runtime.GOOS, runtime.GOARCH)
	}))
	defer srv.Close()

	info, err := Check(context.Background(), http.DefaultClient, srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls < 2 {
		t.Fatalf("expected DoWithRetry to retry after 429, got %d calls", calls)
	}
	if info.Version != "v" {
		t.Fatalf("expected version v after retry, got %q", info.Version)
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		candidate string
		current   string
		want      bool
	}{
		{"beta 0.2.0", "beta 0.1.0", true},
		{"beta 0.2.1", "beta 0.2.0", true},
		{"beta 0.2.0", "beta 0.2.0", false}, // same version is not an update
		{"beta 0.2.0", "beta 0.2.1", false}, // no downgrade
		{"beta 0.1.0", "beta 0.2.0", false}, // no downgrade
		{"beta 0.2.0", "beta 0.2.0", false}, // repeated check does not re-offer
		{"beta 0.10.0", "beta 0.9.0", true}, // numeric, not lexicographic
		{"v1.2.3", "1.2.2", true},
		{"1.2.3", "1.2.3", false},
		{"1.2", "1.1.0", true},
		{"1.2", "1.2.0", false},
		{"1.0.0-rc1", "0.9.9", true},
		{"beta", "0.1.0", false},  // unparseable candidate
		{"beta 0.2.0", "", false}, // unparseable current
		{"", "", false},
		{"beta 0.2.0", "beta 0.2.0-extra", false}, // numeric part equal
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.candidate, tc.current); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}

func checkForUpdateServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	manifest := fmt.Sprintf(`{"version":%q,"assets":[{"os":%q,"arch":%q,"url":"http://example.com/dl","sha256":"abc"}]}`,
		version, runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifest))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckForUpdateOnlyOffersStrictlyNewerVersion(t *testing.T) {
	for _, version := range []string{"beta 0.2.1", "beta 0.3.0", "beta 1.0.0", "beta 0.2.0", "beta 0.1.9", "garbage"} {
		srv := checkForUpdateServer(t, version)
		info, err := CheckForUpdate(context.Background(), http.DefaultClient, srv.URL, "beta 0.2.0")
		if err != nil {
			t.Fatalf("version %q: unexpected error: %v", version, err)
		}
		wantUpdate := IsNewerVersion(version, "beta 0.2.0")
		if wantUpdate {
			if info.URL == "" || info.Version != version {
				t.Fatalf("version %q: expected update offered, got %+v", version, info)
			}
		} else if info.URL != "" || info.Version != "" {
			t.Fatalf("version %q: expected no update, got %+v", version, info)
		}
	}
}

func TestCheckForUpdateSameVersionNotReoffered(t *testing.T) {
	srv := checkForUpdateServer(t, "beta 0.2.0")
	info, err := CheckForUpdate(context.Background(), http.DefaultClient, srv.URL, "beta 0.2.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.URL != "" {
		t.Fatalf("same version must not re-offer; got %+v", info)
	}
}

func TestCheckForUpdateUnparseableVersionNotOffered(t *testing.T) {
	srv := checkForUpdateServer(t, "nope")
	info, err := CheckForUpdate(context.Background(), http.DefaultClient, srv.URL, "beta 0.2.0")
	if err != nil {
		t.Fatalf("unparseable version must not error; got error %v", err)
	}
	if info.URL != "" {
		t.Fatalf("unparseable version must not be offered; got %+v", info)
	}
}

func TestCheckForUpdateMalformedManifestStillErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer srv.Close()
	if _, err := CheckForUpdate(context.Background(), http.DefaultClient, srv.URL, "beta 0.2.0"); err == nil {
		t.Fatal("malformed manifest must return an error, not 'no update'")
	}
}

func TestCheckLegacyDoesNotFilterVersion(t *testing.T) {
	// Backwards-compatible Check returns the platform asset regardless of version;
	// the per-OS update checks route through CheckForUpdate for the version gate.
	srv := checkForUpdateServer(t, "beta 0.1.0")
	info, err := Check(context.Background(), http.DefaultClient, srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Version != "beta 0.1.0" {
		t.Fatalf("Check should remain platform-only; got %+v", info)
	}
}

// TestPackagedInstallGuidance covers the pure packaged-install detection
// behind the updater gate (24.16-03, D-24.16-06): a .app bundle or a
// Homebrew Caskroom layout must yield the brew guidance, a running
// AppImage the download guidance, and a flat binary (tar.gz, Windows) no
// guidance. Named TestPackagedInstall* so the plan verify regex runs it.
func TestPackagedInstallGuidance(t *testing.T) {
	const brewGuidance = "Esta instalación se actualiza con Homebrew: brew upgrade --cask espejosync"
	const appImageGuidance = "Descarga la nueva versión del AppImage y sustituye el fichero anterior"
	cases := []struct {
		name     string
		goos     string
		exePath  string
		appImage string
		want     string
	}{
		{"app bundle", "darwin", "/Applications/EspejoSync.app/Contents/MacOS/espejosync", "", brewGuidance},
		{"app bundle backslashes on darwin", "darwin", `C:\Applications\EspejoSync.app\Contents\MacOS\espejosync`, "", brewGuidance},
		{"caskroom homebrew prefix", "darwin", "/opt/homebrew/Caskroom/espejosync/0.2.3/EspejoSync.app/Contents/MacOS/espejosync", "", brewGuidance},
		{"caskroom intel prefix without bundle", "darwin", "/usr/local/Caskroom/espejosync/0.2.3/espejosync", "", brewGuidance},
		{"caskroom homebrew prefix without bundle", "darwin", "/opt/homebrew/Caskroom/espejosync/0.2.3/espejosync", "", brewGuidance},
		{"appimage mount", "linux", "/tmp/.mountEspejoSyncAbC123/espejosync", "/opt/EspejoSync.AppImage", appImageGuidance},
		{"flat tarball binary", "linux", "/home/user/espejosync/espejosync", "", ""},
		{"flat darwin binary", "darwin", "/opt/espejosync/espejosync", "", ""},
		{"windows exe", "windows", `C:\Users\user\espejosync.exe`, "", ""},
		{"empty exe without appimage", "linux", "", "", ""},
		// WR-02 (24.16 review): off-platform shapes must never yield the
		// other platform's guidance.
		{"linux binary under bundle-shaped path", "linux", "/opt/vendor.app/Contents/MacOS/espejosync", "", ""},
		{"windows bundle-shaped path yields no brew guidance", "windows", `C:\Applications\EspejoSync.app\Contents\MacOS\espejosync`, "", ""},
		{"windows caskroom-shaped path yields no brew guidance", "windows", "/opt/homebrew/Caskroom/espejosync/0.2.3/espejosync", "", ""},
		{"darwin stray APPIMAGE yields no AppImage guidance", "darwin", "/opt/espejosync/espejosync", "/opt/EspejoSync.AppImage", ""},
		{"windows stray APPIMAGE yields no AppImage guidance", "windows", `C:\tools\espejosync.exe`, "/opt/EspejoSync.AppImage", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := packagedGuidance(tc.goos, tc.exePath, tc.appImage); got != tc.want {
				t.Errorf("packagedGuidance(%q, %q, %q) = %q, want %q", tc.goos, tc.exePath, tc.appImage, got, tc.want)
			}
		})
	}
}

// TestApplyRefusesPackagedInstall proves the gate in Apply (24.16-03,
// D-24.16-06): with a packaged install, Apply returns the honest guidance
// BEFORE downloading anything, creating the temp download, resolving the
// data root, or touching the running executable.
func TestApplyRefusesPackagedInstall(t *testing.T) {
	const guidance = "Esta instalación se actualiza con Homebrew: brew upgrade --cask espejosync"

	oldPackaged, oldExe, oldDataRoot := packagedInstall, exePathFn, dataRootFn
	defer func() { packagedInstall, exePathFn, dataRootFn = oldPackaged, oldExe, oldDataRoot }()

	sentinel := filepath.Join(t.TempDir(), "espejosync-sentinel")
	if err := os.WriteFile(sentinel, []byte("ORIGINAL-EXE-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()

	exeCalls, dataRootCalls := 0, 0
	packagedInstall = func() (bool, string) { return true, guidance }
	exePathFn = func() string { exeCalls++; return sentinel }
	dataRootFn = func() string { dataRootCalls++; return dataRoot }

	// Deliberately unreachable URL: if Apply tried to download, it would
	// fail with a network error instead of returning the guidance.
	info := UpdateInfo{Version: "beta 0.3.0", URL: "http://127.0.0.1:1/never-downloaded", SHA256: strings.Repeat("0", 64)}
	err := Apply(context.Background(), info, true)
	if err == nil {
		t.Fatal("expected Apply to refuse a packaged install, got nil error")
	}
	if err.Error() != guidance {
		t.Fatalf("expected guidance error %q, got %q", guidance, err.Error())
	}
	if exeCalls != 0 {
		t.Fatalf("exePathFn must not be consulted for a packaged install, got %d calls", exeCalls)
	}
	if dataRootCalls != 0 {
		t.Fatalf("dataRootFn must not be consulted before the packaged gate, got %d calls", dataRootCalls)
	}
	after, readErr := os.ReadFile(sentinel)
	if readErr != nil {
		t.Fatalf("sentinel exe unreadable after refusal: %v", readErr)
	}
	if string(after) != "ORIGINAL-EXE-BYTES" {
		t.Fatalf("sentinel exe was mutated: %q", after)
	}
	// No download temp may have been created under the data root.
	tempDownload := filepath.Join(dataRoot, "temp", "espejosync-update.bin")
	if _, statErr := os.Stat(tempDownload); !os.IsNotExist(statErr) {
		t.Fatalf("no download temp may exist after refusal, stat err = %v", statErr)
	}
}

// TestApplyNonPackagedProceeds proves the unchanged path (24.16-03,
// D-24.16-03): with no packaged install, Apply passes the gate and enters
// the existing download path (here it fails on the unreachable URL instead
// of returning any guidance, and the sentinel exe stays intact).
func TestApplyNonPackagedProceeds(t *testing.T) {
	oldPackaged, oldExe, oldDataRoot := packagedInstall, exePathFn, dataRootFn
	defer func() { packagedInstall, exePathFn, dataRootFn = oldPackaged, oldExe, oldDataRoot }()

	sentinel := filepath.Join(t.TempDir(), "espejosync-sentinel")
	if err := os.WriteFile(sentinel, []byte("ORIGINAL-EXE-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()

	dataRootCalls := 0
	packagedInstall = func() (bool, string) { return false, "" }
	exePathFn = func() string { return sentinel }
	dataRootFn = func() string { dataRootCalls++; return dataRoot }

	info := UpdateInfo{Version: "beta 0.3.0", URL: "http://127.0.0.1:1/never-downloaded", SHA256: strings.Repeat("0", 64)}
	err := Apply(context.Background(), info, true)
	if err == nil {
		t.Fatal("expected the download to fail against the unreachable URL, got nil error")
	}
	if strings.Contains(err.Error(), "brew upgrade") || strings.Contains(err.Error(), "AppImage") {
		t.Fatalf("non-packaged install must not return packaged guidance, got %q", err.Error())
	}
	if dataRootCalls == 0 {
		t.Fatal("non-packaged Apply must proceed past the gate into the download path (dataRootFn never called)")
	}
	after, readErr := os.ReadFile(sentinel)
	if readErr != nil {
		t.Fatalf("sentinel exe unreadable: %v", readErr)
	}
	if string(after) != "ORIGINAL-EXE-BYTES" {
		t.Fatalf("sentinel exe was mutated: %q", after)
	}
}

// TestUpdateCheckRouteGateAndFailureContract (WR-01, 25.5 review): the
// check-only endpoint goes through the real registerRoutes mux with the real
// gate cookie. Operator gets 200 on a stub manifest; unauthenticated gets
// 401 from gateMW; an unreachable manifest must answer 502 with the Spanish
// error contract and NO "available" claim (a failed check is never
// "up to date"), and must not leak the raw upstream error. The non-operator
// case uses the autostart guard-mux seam (validates the real cookie but
// injects the given user) because GateMiddleware always injects the
// operator, so a non-operator principal cannot be expressed through it.
func TestUpdateCheckRouteGateAndFailureContract(t *testing.T) {
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	other, err := srv.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	doGet := func(h http.Handler, withCookie bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/update/check", nil)
		if withCookie {
			req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated: gateMW refuses before the handler.
	if rec := doGet(mux, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without gate cookie: got %d, want 401 (%s)", rec.Code, rec.Body.String())
	}

	// Non-operator with a real cookie: handler's operator check refuses.
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, cerr := r.Cookie(gateCookieName)
			if cerr != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, other.ID))
		})
	}
	guardMux := http.NewServeMux()
	guardMux.Handle("/api/update/check", guard(http.HandlerFunc(srv.handleUpdateCheck)))
	if rec := doGet(guardMux, true); rec.Code != http.StatusForbidden {
		t.Fatalf("non-operator: got %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// Operator on a stub manifest: 200 with the offered update, no error.
	manifestSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"version":"beta 9.9.9","assets":[{"os":%q,"arch":%q,"url":"http://example.com/dl","sha256":"abc"}]}`, runtime.GOOS, runtime.GOARCH)
	}))
	defer manifestSrv.Close()
	t.Setenv("ESPEJOSYNC_UPDATE_MANIFEST_URL", manifestSrv.URL)
	rec := doGet(mux, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("operator on stub manifest: got %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var okBody map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &okBody); err != nil {
		t.Fatalf("operator body not JSON: %v (%s)", err, rec.Body.String())
	}
	if okBody["available"] != true || okBody["version"] != "beta 9.9.9" || okBody["current_version"] != Version {
		t.Fatalf("operator body must offer the stub update, got %v", okBody)
	}
	if _, bad := okBody["error"]; bad {
		t.Fatalf("successful check must not carry an error field, got %v", okBody)
	}

	// Unreachable manifest: 502, Spanish error contract, no available claim,
	// no raw upstream error leaked.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	t.Setenv("ESPEJOSYNC_UPDATE_MANIFEST_URL", deadURL)
	rec = doGet(mux, true)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("unreachable manifest: got %d, want 502 (%s)", rec.Code, rec.Body.String())
	}
	var errBody map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("failure body not JSON: %v (%s)", err, rec.Body.String())
	}
	if errBody["error"] != "No se pudo comprobar las actualizaciones" {
		t.Fatalf("failure body must carry the Spanish error contract, got %v", errBody)
	}
	if _, bad := errBody["available"]; bad {
		t.Fatalf("failed check must not claim availability either way, got %v", errBody)
	}
	if errBody["current_version"] != Version {
		t.Fatalf("failure body must keep current_version, got %v", errBody)
	}
	if strings.Contains(rec.Body.String(), "dial tcp") || strings.Contains(rec.Body.String(), "connection refused") {
		t.Fatalf("raw upstream error leaked to the client: %s", rec.Body.String())
	}
}

func TestNoAutoUpdateOnStartup(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	mainPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "main.go")
	data, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatalf("could not read main.go: %v", err)
	}
	src := string(data)
	if strings.Contains(src, "autoupdate.") {
		t.Fatalf("main.go must not invoke autoupdate.Check or autoupdate.Apply on the startup path")
	}
}
