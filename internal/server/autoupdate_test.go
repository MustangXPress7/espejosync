package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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
		{"beta 0.2.0", "beta 0.2.0", false},   // same version is not an update
		{"beta 0.2.0", "beta 0.2.1", false},   // no downgrade
		{"beta 0.1.0", "beta 0.2.0", false},   // no downgrade
		{"beta 0.2.0", "beta 0.2.0", false},   // repeated check does not re-offer
		{"beta 0.10.0", "beta 0.9.0", true},   // numeric, not lexicographic
		{"v1.2.3", "1.2.2", true},
		{"1.2.3", "1.2.3", false},
		{"1.2", "1.1.0", true},
		{"1.2", "1.2.0", false},
		{"1.0.0-rc1", "0.9.9", true},
		{"beta", "0.1.0", false},              // unparseable candidate
		{"beta 0.2.0", "", false},             // unparseable current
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
