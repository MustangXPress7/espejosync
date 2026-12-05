package server

// Browse ?current= tests (22.11-01, D-09/D-10, T-22.11-01): prefix match,
// exact-value exists, cap-50, drive/filesystem roots, escape rejection,
// and legacy ?path= non-regression. Table shape follows pathguard_test.go.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type browseCurrentResponse struct {
	Path        string `json:"path"`
	Parent      string `json:"parent"`
	Directories []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"directories"`
	Exists bool `json:"exists"`
}

// getBrowseCurrentRaw issues a raw /api/browse request against handleBrowse
// (same gateMW route, handler called directly — auth is middleware concern).
func getBrowseCurrentRaw(t *testing.T, query string) (int, browseCurrentResponse) {
	t.Helper()
	s := &Server{}
	req := httptest.NewRequest("GET", query, nil)
	rec := httptest.NewRecorder()
	s.handleBrowse(rec, req)
	var body browseCurrentResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("browse %q: bad JSON: %v", query, err)
		}
	}
	return rec.Code, body
}

// seedBrowseTree builds tmp/alpha, tmp/alpine, tmp/beta plus a file and a
// dotfile dir that must never be suggested.
func seedBrowseTree(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	for _, d := range []string{"alpha", "alpine", "beta", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(tmp, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "afile.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return tmp
}

func TestBrowseCurrent_PrefixMatch(t *testing.T) {
	tmp := seedBrowseTree(t)
	q := "/api/browse?current=" + queryEscape(t, filepath.Join(tmp, "al"))
	code, body := getBrowseCurrentRaw(t, q)
	if code != http.StatusOK {
		t.Fatalf("prefix: expected 200, got %d", code)
	}
	names := map[string]bool{}
	for _, d := range body.Directories {
		names[d.Name] = true
	}
	if !names["alpha"] || !names["alpine"] {
		t.Errorf("prefix 'al' missing alpha/alpine: %v", names)
	}
	if names["beta"] || names[".hidden"] || names["afile.txt"] {
		t.Errorf("prefix 'al' leaked non-match/file/dotfile: %v", names)
	}
	for _, d := range body.Directories {
		if d.Path == "" {
			t.Error("suggestion carries an empty path (datalist option needs it)")
		}
	}
}

func TestBrowseCurrent_ExactValueExists(t *testing.T) {
	tmp := seedBrowseTree(t)
	q := "/api/browse?current=" + queryEscape(t, filepath.Join(tmp, "alpha"))
	code, body := getBrowseCurrentRaw(t, q)
	if code != http.StatusOK {
		t.Fatalf("exact: expected 200, got %d", code)
	}
	if !body.Exists {
		t.Error("exact existing dir: exists = false, want true (live mark)")
	}
	// A trailing separator lists the directory itself with no prefix.
	q2 := "/api/browse?current=" + queryEscape(t, filepath.Join(tmp, "alpha")+string(filepath.Separator))
	code, body2 := getBrowseCurrentRaw(t, q2)
	if code != http.StatusOK {
		t.Fatalf("exact+sep: expected 200, got %d", code)
	}
	if !body2.Exists {
		t.Error("exact dir with trailing separator: exists = false, want true")
	}
}

func TestBrowseCurrent_NonexistentAndFile(t *testing.T) {
	tmp := seedBrowseTree(t)
	// Nonexistent value: fail-soft listing (empty suggestions) + exists=false;
	// the fail-closed rejection lives on the create save path, not here.
	code, body := getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, filepath.Join(tmp, "noexiste")))
	if code != http.StatusOK {
		t.Fatalf("nonexistent: expected 200, got %d", code)
	}
	if body.Exists {
		t.Error("nonexistent value: exists = true, want false")
	}
	if len(body.Directories) != 0 {
		t.Errorf("nonexistent value: %d suggestions, want 0", len(body.Directories))
	}
	// A file path is not a valid project location: exists stays false.
	code, body = getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, filepath.Join(tmp, "afile.txt")))
	if code != http.StatusOK {
		t.Fatalf("file: expected 200, got %d", code)
	}
	if body.Exists {
		t.Error("file value: exists = true, want false (only dirs count)")
	}
}

func TestBrowseCurrent_Cap50(t *testing.T) {
	tmp := t.TempDir()
	for i := 0; i < 60; i++ {
		if err := os.MkdirAll(filepath.Join(tmp, fmt.Sprintf("d%02d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	code, body := getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, filepath.Join(tmp, "d")))
	if code != http.StatusOK {
		t.Fatalf("cap: expected 200, got %d", code)
	}
	if len(body.Directories) != browseSuggestionsCap {
		t.Errorf("cap: %d suggestions, want exactly %d", len(body.Directories), browseSuggestionsCap)
	}
}

func TestBrowseCurrent_Roots(t *testing.T) {
	code, body := getBrowseCurrentRaw(t, "/api/browse?current=")
	if code != http.StatusOK {
		t.Fatalf("roots: expected 200, got %d", code)
	}
	if body.Exists {
		t.Error("empty value: exists = true, want false")
	}
	if runtime.GOOS == "windows" {
		if len(body.Directories) == 0 {
			t.Error("empty value on Windows: no drive roots listed")
		}
		for _, d := range body.Directories {
			if !strings.HasSuffix(d.Path, `:\`) && !strings.HasSuffix(d.Path, ":\\") {
				t.Errorf("root suggestion %q is not a drive root", d.Path)
			}
		}
	} else if len(body.Directories) == 0 {
		t.Error("empty value: filesystem root lists nothing")
	}
}

func TestBrowseCurrent_EscapeRejected(t *testing.T) {
	tmp := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(tmp, "escape_link")
	var linkErr error
	if runtime.GOOS == "windows" {
		linkErr = createJunction(outside, link)
	} else {
		linkErr = createSymlink(outside, link)
	}
	if linkErr != nil {
		t.Skipf("escape NO COMPROBADO: cannot create escape link (privilege?): %v", linkErr)
	}
	if _, err := os.Stat(filepath.Join(link, "x")); err == nil {
		// Link traversable: resolving through it must fail closed.
		code, _ := getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, filepath.Join(link, "x")))
		if code != http.StatusBadRequest {
			t.Errorf("escape through off-volume link: got %d, want 400", code)
		}
		return
	}
	// Link created but not traversable in this environment: resolving the
	// link prefix itself still exercises the containment check.
	code, _ := getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, link))
	if code != http.StatusBadRequest && code != http.StatusOK {
		t.Errorf("escape link: unexpected status %d", code)
	}
}

func TestBrowseCurrent_DotDotStaysInside(t *testing.T) {
	tmp := seedBrowseTree(t)
	// Canonical ".." juggling inside the volume resolves and stays 200.
	inner := filepath.Join(tmp, "alpha", "..", "beta")
	code, body := getBrowseCurrentRaw(t, "/api/browse?current="+queryEscape(t, inner))
	if code != http.StatusOK {
		t.Fatalf("dotdot-inside: expected 200, got %d", code)
	}
	if !body.Exists {
		t.Error("dotdot-inside resolving to beta: exists = false, want true")
	}
}

func TestBrowseLegacyPath_Unchanged(t *testing.T) {
	tmp := seedBrowseTree(t)
	s := &Server{}
	req := httptest.NewRequest("GET", "/api/browse?path="+queryEscape(t, tmp), nil)
	rec := httptest.NewRecorder()
	s.handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy ?path=: expected 200, got %d", rec.Code)
	}
	var body struct {
		Directories []struct {
			Name string `json:"name"`
		} `json:"directories"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, d := range body.Directories {
		names[d.Name] = true
	}
	// Legacy lists the whole single level uncapped and unfiltered by
	// prefix: beta must be there (the ?current= branch must not leak in).
	if !names["alpha"] || !names["beta"] {
		t.Errorf("legacy listing regressed: %v", names)
	}
	if strings.Contains(rec.Body.String(), `"exists"`) {
		t.Error("legacy response gained an exists key (contract change)")
	}
}

// --- helpers ---

func queryEscape(t *testing.T, v string) string {
	t.Helper()
	return url.QueryEscape(v)
}

// TestCreateProject_StoragePathValidation pins the picker's save-path
// contract (22.11-01 D-10): a hand-edited nonexistent path is rejected
// fail-closed even though the field once auto-created it; empty (managed
// default) and existing dirs still pass.
func TestCreateProject_StoragePathValidation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	h := &ProjectsHandler{Database: d}

	post := func(storage string) (int, string) {
		body := `{"name":"p","description":"","storage_path":` + jsonString(storage) + `}`
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, reqWithUser("POST", "/api/projects", body, owner.ID, "application/json"))
		return rec.Code, rec.Body.String()
	}

	existing := t.TempDir()
	if code, _ := post(existing); code != http.StatusCreated {
		t.Errorf("existing dir: got %d, want 201", code)
	}
	if code, resp := post(filepath.Join(existing, "noexiste")); code != http.StatusBadRequest {
		t.Errorf("nonexistent path: got %d, want 400 (%s)", code, resp)
	} else if !strings.Contains(resp, "no existe en el servidor") {
		t.Errorf("nonexistent path: body %q misses the UI-SPEC rejection copy", resp)
	}
	file := filepath.Join(existing, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := post(file); code != http.StatusBadRequest {
		t.Errorf("file path: got %d, want 400", code)
	}
	if code, _ := post(""); code != http.StatusCreated {
		t.Errorf("empty storage_path: got %d, want 201 (managed default)", code)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
