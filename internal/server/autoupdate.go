package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Asset describes one downloadable artifact in the published manifest.
type Asset struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// ReleaseManifest is the public manifest format frozen by D-24-11 (one-way):
// a JSON asset published alongside the release with a version and one entry
// per supported os/arch, each carrying its own SHA-256.
type ReleaseManifest struct {
	Version string  `json:"version"`
	Assets  []Asset `json:"assets"`
}

// UpdateInfo is the result of Check for the current platform.
type UpdateInfo struct {
	Version string
	URL     string
	SHA256  string
	OS      string
	Arch    string
}

// dataRootFn resolves the data root used by Apply for the temp download dir.
// Tests may override it.
var dataRootFn = func() string {
	exe, err := os.Executable()
	dir := ""
	if err == nil {
		dir = filepath.Dir(exe)
	}
	root, _ := ResolveDataRoot("", nil, dir)
	if strings.TrimSpace(root) == "" {
		root = "./data"
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return root
}

// exePathFn resolves the executable path to replace. Tests may override it.
var exePathFn = func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

// packagedGuidance is the pure core of the packaged-install updater gate
// (24.16-03, D-24.16-06). It reports, in Spanish for the tray's showAbout
// channel, how a packaged install must be updated — or "" when the binary
// is a flat install (tar.gz, Windows) that the internal updater may
// replace as today:
//
//   - Inside a .app bundle (Contents/MacOS scan shared with the Wave 1
//     data-root core, inAppBundleMacOS) or under a Homebrew Caskroom
//     (belt and braces: after `brew install` the exe lives in
//     /Applications/EspejoSync.app/…, and the Caskroom marker covers the
//     staging layout under both /opt/homebrew and /usr/local) → guide to
//     `brew upgrade --cask espejosync`. Replacing the exe inside a signed
//     .app would break its ad-hoc seal and kill the app on Apple Silicon.
//   - Running from an AppImage ($APPIMAGE set; the exe path is the
//     ephemeral /tmp/.mount… mount, never a replacement target — the env
//     var is the signal) → guide to downloading the new AppImage.
//
// The brew branch is darwin-only and the AppImage branch linux-only
// (WR-02, 24.16 review): on Windows/Linux an `.app`-shaped path must never
// yield Homebrew guidance for a package manager that does not exist there,
// and a stray $APPIMAGE on darwin must not yield AppImage guidance. The
// packagedInstall seam injects runtime.GOOS; tests pass it explicitly.
//
// Separators are normalised to "/" before scanning, like the data-root
// core, so the tests also run on the Windows dev machine.
func packagedGuidance(goos, exePath, appImageEnv string) string {
	normalized := strings.ReplaceAll(exePath, "\\", "/")
	if goos == "darwin" && (inAppBundleMacOS(normalized) || strings.Contains(normalized, "Caskroom/espejosync/")) {
		return "Esta instalación se actualiza con Homebrew: brew upgrade --cask espejosync"
	}
	if goos == "linux" && appImageEnv != "" {
		return "Descarga la nueva versión del AppImage y sustituye el fichero anterior"
	}
	return ""
}

// packagedInstall reports whether the running install is packaged (bundle,
// Caskroom or AppImage) and, if so, the guidance to surface instead of
// replacing the binary. Fed by os.Executable() and $APPIMAGE, following
// the dataRootFn/exePathFn seam pattern so tests can override it.
var packagedInstall = func() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	guidance := packagedGuidance(runtime.GOOS, exe, os.Getenv("APPIMAGE"))
	return guidance != "", guidance
}

// Check queries the published manifest at manifestURL and returns the update
// available for the current os/arch. When no asset matches the current
// platform, it returns a zero UpdateInfo (no update) without error.
// It uses DoWithRetry so a 429 with Retry-After is retried with a bounded wait.
func Check(ctx context.Context, client *http.Client, manifestURL string) (UpdateInfo, error) {
	manifest, err := fetchReleaseManifest(ctx, client, manifestURL)
	if err != nil {
		return UpdateInfo{}, err
	}
	return selectPlatformAsset(manifest, ""), nil
}

// DefaultUpdateManifestURL is the published manifest used by the in-app update
// check (parity with tray default). It can be overridden via env for tests.
const DefaultUpdateManifestURL = "https://github.com/MustangXPress7/espejosync/releases/latest/download/manifest.json"

// handleUpdateCheck is a check-only update endpoint (no download/apply). It
// reuses the same CheckForUpdate + packaged-install guidance logic as tray.
func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "solo el operador"})
		return
	}

	manifestURL := strings.TrimSpace(os.Getenv("ESPEJOSYNC_UPDATE_MANIFEST_URL"))
	if manifestURL == "" {
		manifestURL = DefaultUpdateManifestURL
	}
	info, checkErr := CheckForUpdate(r.Context(), &http.Client{Timeout: 15 * time.Second}, manifestURL, Version)
	packaged, guidance := packagedInstall()

	if checkErr != nil {
		// A failed check must never look like "up to date" (INV-12): answer
		// 502 with the Spanish error contract and no "available" claim.
		// The raw upstream error stays server-side (log), never in the payload.
		slog.Warn("update check failed", "error", checkErr)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"current_version": Version,
			"packaged":        packaged,
			"guidance":        guidance,
			"error":           "No se pudo comprobar las actualizaciones",
		})
		return
	}

	resp := map[string]interface{}{
		"current_version": Version,
		"available":       info.URL != "",
		"version":         info.Version,
		"packaged":        packaged,
		"guidance":        guidance,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// CheckForUpdate is Check plus a version gate: an asset for this platform is
// returned only when manifest.version is strictly newer than currentVersion.
// Same, older, or unparseable versions are reported as "no update available";
// a malformed/unreadable manifest remains an error. currentVersion=="" disables
// the version gate (equivalent to Check).
func CheckForUpdate(ctx context.Context, client *http.Client, manifestURL, currentVersion string) (UpdateInfo, error) {
	manifest, err := fetchReleaseManifest(ctx, client, manifestURL)
	if err != nil {
		return UpdateInfo{}, err
	}
	return selectPlatformAsset(manifest, currentVersion), nil
}

func fetchReleaseManifest(ctx context.Context, client *http.Client, manifestURL string) (ReleaseManifest, error) {
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := DoWithRetry(ctx, client, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		return req, nil
	}, DefaultRetryConfig())
	if err != nil {
		return ReleaseManifest{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ReleaseManifest{}, fmt.Errorf("manifest request failed: %s", resp.Status)
	}

	var manifest ReleaseManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return ReleaseManifest{}, fmt.Errorf("invalid manifest: %w", err)
	}
	return manifest, nil
}

func selectPlatformAsset(manifest ReleaseManifest, currentVersion string) UpdateInfo {
	for _, a := range manifest.Assets {
		if a.OS != runtime.GOOS || a.Arch != runtime.GOARCH {
			continue
		}
		if currentVersion != "" && !IsNewerVersion(manifest.Version, currentVersion) {
			return UpdateInfo{}
		}
		return UpdateInfo{
			Version: manifest.Version,
			URL:     a.URL,
			SHA256:  a.SHA256,
			OS:      a.OS,
			Arch:    a.Arch,
		}
	}
	// No asset for this platform: no update available.
	return UpdateInfo{}
}

// versionNumberRe extracts the first numeric X.Y(.Z) triple from a version
// string. Release versions in this project look like "beta 0.2.0" or "v1.2.3".
var versionNumberRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

func numericVersionParts(version string) ([3]int, bool) {
	var out [3]int
	match := versionNumberRe.FindString(strings.TrimSpace(version))
	if match == "" {
		return out, false
	}
	raw := strings.Split(match, ".")
	for i, s := range raw {
		if i > 2 {
			break
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// IsNewerVersion reports whether candidate names a strictly newer version than
// current. Both accept a project prefix/suffix ("beta 0.2.0", "v1.2.3",
// "1.0.0-rc1") around a numeric X.Y(.Z). Unparseable or empty input returns
// false: we never offer an update we cannot prove is newer, and never invent a
// downgrade. Version comparison is numeric per segment, never lexicographic.
func IsNewerVersion(candidate, current string) bool {
	cand, okCandidate := numericVersionParts(candidate)
	if !okCandidate {
		return false
	}
	cur, okCurrent := numericVersionParts(current)
	if !okCurrent {
		return false
	}
	for i := 0; i < 3; i++ {
		if cand[i] != cur[i] {
			return cand[i] > cur[i]
		}
	}
	return false
}

// Verify computes the SHA-256 of the file at path and compares it in constant
// time with publishedSHA256. It never mutates the file.
func Verify(path, publishedSHA256 string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	return secureEqual(actual, publishedSHA256), nil
}

func secureEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// Apply downloads the artifact described by info into <data-root>/temp/,
// verifies its SHA-256 (fail-closed), and only when confirmed is true replaces
// the running executable and restarts. It never runs from the startup path.
func Apply(ctx context.Context, info UpdateInfo, confirmed bool) error {
	if !confirmed {
		return fmt.Errorf("confirmación requerida para aplicar la actualización")
	}
	if strings.TrimSpace(info.URL) == "" {
		return fmt.Errorf("sin actualización disponible")
	}

	// Packaged-install gate (24.16-03, D-24.16-06): refuse BEFORE any
	// download, temp dir or exe handling when the running binary lives
	// inside a .app/Caskroom/AppImage package. The tray surfaces this
	// error verbatim via showAbout, so no new dialog or endpoint exists
	// (INV-18). Flat installs (Windows, tar.gz) fall through untouched.
	if packaged, guidance := packagedInstall(); packaged {
		return fmt.Errorf("%s", guidance)
	}

	dataRoot := dataRootFn()
	_, _, _, tempDir := resolveDataPaths(dataRoot)
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return fmt.Errorf("no se pudo preparar la carpeta temporal: %w", err)
	}

	// Download to a temp file under <data-root>/temp/.
	downloaded := filepath.Join(tempDir, "espejosync-update.bin")
	// Clean any stale partial download first.
	_ = os.Remove(downloaded)

	if err := downloadArtifact(ctx, info.URL, downloaded); err != nil {
		_ = os.Remove(downloaded)
		return err
	}

	// Fail-closed verification BEFORE replacing the exe.
	ok, err := Verify(downloaded, info.SHA256)
	if err != nil || !ok {
		_ = os.Remove(downloaded)
		return fmt.Errorf("verificación SHA-256 fallida: el artefacto no coincide")
	}

	currentExe := exePathFn()
	if strings.TrimSpace(currentExe) == "" {
		_ = os.Remove(downloaded)
		return fmt.Errorf("no se pudo resolver la ruta del ejecutable")
	}

	backup := currentExe + ".old"
	_ = os.Remove(backup)
	if err := os.Rename(currentExe, backup); err != nil {
		_ = os.Remove(downloaded)
		return fmt.Errorf("no se pudo preparar el reemplazo del ejecutable: %w", err)
	}
	if err := os.Rename(downloaded, currentExe); err != nil {
		// Restore the original on failure.
		_ = os.Rename(backup, currentExe)
		return fmt.Errorf("no se pudo reemplazar el ejecutable: %w", err)
	}

	// Restart after a short delay so the response can flush.
	go func() {
		time.Sleep(appCloseDelay)
		appExit(0)
	}()
	return nil
}

func downloadArtifact(ctx context.Context, url, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("descarga fallida: %s", resp.Status)
	}

	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return nil
			}
			return rerr
		}
	}
}
