package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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
	SHA256 string
	OS     string
	Arch   string
}

// dataRootFn resolves the data root used by Apply for the temp download dir.
// Tests may override it.
var dataRootFn = func() string {
	exe, err := os.Executable()
	dir := ""
	if err == nil {
		dir = filepath.Dir(exe)
	}
	root, _ := resolveDataRoot("", nil, dir)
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

// Check queries the published manifest at manifestURL and returns the update
// available for the current os/arch. When no asset matches the current
// platform, it returns a zero UpdateInfo (no update) without error.
// It uses DoWithRetry so a 429 with Retry-After is retried with a bounded wait.
func Check(ctx context.Context, client *http.Client, manifestURL string) (UpdateInfo, error) {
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
		return UpdateInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("manifest request failed: %s", resp.Status)
	}

	var manifest ReleaseManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return UpdateInfo{}, fmt.Errorf("invalid manifest: %w", err)
	}

	for _, a := range manifest.Assets {
		if a.OS == runtime.GOOS && a.Arch == runtime.GOARCH {
			return UpdateInfo{
				Version: manifest.Version,
				URL:     a.URL,
				SHA256:  a.SHA256,
				OS:      a.OS,
				Arch:    a.Arch,
			}, nil
		}
	}
	// No asset for this platform: no update available.
	return UpdateInfo{}, nil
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
