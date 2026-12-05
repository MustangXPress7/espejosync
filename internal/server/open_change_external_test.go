package server

// D-05/D-06: the authority opens a pending change's file with the OS default
// app. Every assertion that matters goes through registerRoutes (F-UAT-14
// lesson: handler-direct tests stay green while production 404s). The launch
// seam is captured instead of spawning a real GUI application.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
)

// captureExternalLaunch replaces the one launch seam so tests can assert the
// exact argument handed to exec.Command without opening a real application.
func captureExternalLaunch(t *testing.T) *[]string {
	t.Helper()
	prev := startExternalCommand
	var captured []string
	startExternalCommand = func(cmd *exec.Cmd) error {
		captured = append(captured, cmd.Args...)
		return nil
	}
	t.Cleanup(func() { startExternalCommand = prev })
	return &captured
}

type openExternalFixture struct {
	srv      *Server
	proj     *db.Project
	mux      http.Handler
	cookie   string
	ownerID  int64
	collabID int64
}

func newOpenExternalFixture(t *testing.T) *openExternalFixture {
	t.Helper()
	srv, owner, proj, mux, cookie := bootDIDFirstServer(t)
	collab, err := srv.database.CreateUser("openext_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Keep both staging roots inside t.TempDir so the tests leave no files
	// behind in the parent of the OS temp folder.
	storage := filepath.Join(srv.sync.StorageRoot, "storage")
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	srv.sync.StorageRoot = storage
	srv.sync.TempDir = filepath.Join(filepath.Dir(storage), "temp")
	if err := os.MkdirAll(srv.sync.TempDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return &openExternalFixture{
		srv: srv, proj: proj, mux: mux, cookie: cookie,
		ownerID: owner.ID, collabID: collab.ID,
	}
}

// stage writes the incoming bytes under staging root rootIndex (0 = parking
// staging, 1 = temp/token staging) the same way a push does.
func (f *openExternalFixture) stage(t *testing.T, rootIndex int, userID int64, rel string, content []byte) string {
	t.Helper()
	projectDir := projectDirFor(f.proj, f.srv.sync.StorageRoot)
	roots := stagingRoots(f.proj.ID, projectDir, f.srv.sync.StorageRoot, f.srv.sync.TempDir)
	if rootIndex >= len(roots) {
		t.Fatalf("staging root %d missing (have %d)", rootIndex, len(roots))
	}
	stagedRel := filepath.Join(strconv.FormatInt(userID, 10), filepath.FromSlash(rel))
	full := filepath.Join(roots[rootIndex], stagedRel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func (f *openExternalFixture) addChange(t *testing.T, projectID, userID int64, rel string) int64 {
	t.Helper()
	id, err := f.srv.database.CreatePendingChangeFull(projectID, userID, "upload", "", rel,
		"Subir "+rel, "inst", "PC-Collab", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func postOpenExternal(t *testing.T, mux http.Handler, changeID int64, cookie string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/sync/open-external?change_id=" + strconv.FormatInt(changeID, 10)
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertLaunchedTarget(t *testing.T, captured *[]string, want string) {
	t.Helper()
	if len(*captured) == 0 {
		t.Fatal("external app was never launched")
	}
	// pathguard canonicalises with EvalSymlinks; on Windows t.TempDir() may
	// hand back an 8.3 short name, so compare canonical forms.
	canonical, err := filepath.EvalSymlinks(want)
	if err != nil {
		t.Fatal(err)
	}
	got := (*captured)[len(*captured)-1]
	if filepath.Clean(got) != filepath.Clean(canonical) {
		t.Fatalf("launcher received %q, want %q (args: %v)", got, canonical, *captured)
	}
}

func TestOpenChangeExternalStagedParkingRouteMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "clip/scene.prproj"
	staged := f.stage(t, 0, f.collabID, rel, []byte("binario prproj"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := postOpenExternal(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("open-external staged parking: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, staged)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("response must acknowledge the launch, got %s", rec.Body.String())
	}
	// INV-16: the canonical absolute path is never exposed to the browser.
	if strings.Contains(rec.Body.String(), staged) || strings.Contains(rec.Body.String(), f.srv.sync.StorageRoot) {
		t.Fatalf("absolute path leaked to the frontend: %s", rec.Body.String())
	}
}

func TestOpenChangeExternalStagedTempRouteMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "clip/toma.mov"
	staged := f.stage(t, 1, f.collabID, rel, []byte("video staged en temp"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := postOpenExternal(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("open-external staged temp: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, staged)
}

func TestOpenChangeExternalLocalFallbackMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "notas.txt"
	projectDir := projectDirFor(f.proj, f.srv.sync.StorageRoot)
	local := filepath.Join(projectDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("version del propietario"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := postOpenExternal(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("open-external local fallback: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, local)
}

func TestOpenChangeExternalRejectsIDORViaMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	// A project owned by somebody else: the gate cookie is the operator, so the
	// ownership guard must refuse even a perfectly valid staged file.
	foreign, err := f.srv.database.CreateProject("ajeno", "", "", f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	rel := "secreto.prproj"
	projectDir := projectDirFor(foreign, f.srv.sync.StorageRoot)
	roots := stagingRoots(foreign.ID, projectDir, f.srv.sync.StorageRoot, f.srv.sync.TempDir)
	stagedRel := filepath.Join(strconv.FormatInt(f.collabID, 10), filepath.FromSlash(rel))
	full := filepath.Join(roots[0], stagedRel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("privado"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := f.addChange(t, foreign.ID, f.collabID, rel)

	rec := postOpenExternal(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("IDOR open-external: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("a foreign change must never launch an app, got %v", *captured)
	}
}

func TestOpenChangeExternalRejectsPathTraversalViaMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	id := f.addChange(t, f.proj.ID, f.collabID, "../secrets/llave.txt")

	rec := postOpenExternal(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("path traversal open-external: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("path traversal must never launch an app, got %v", *captured)
	}
}

func TestOpenChangeExternalRequiresGateCookieViaMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "clip/scene.prproj"
	f.stage(t, 0, f.collabID, rel, []byte("binario"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := postOpenExternal(t, f.mux, id, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("open-external without cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("unauthenticated request must never launch an app, got %v", *captured)
	}
}

func TestOpenChangeExternalRejectsInvalidChangeIDViaMux(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)

	req := httptest.NewRequest(http.MethodPost, "/api/sync/open-external?change_id=no-es-un-id", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: f.cookie})
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid change_id: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("invalid change_id must never launch an app, got %v", *captured)
	}
}

func TestOpenChangeExternalRejectsDirectOwnerCheckWithoutCookie(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "clip/scene.prproj"
	f.stage(t, 0, f.collabID, rel, []byte("binario"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	// Even if the gate context were bypassed, the handler's own ownership guard
	// must refuse a non-owner principal (defence in depth, INV-01/16).
	req := httptest.NewRequest(http.MethodPost,
		"/api/sync/open-external?change_id="+strconv.FormatInt(id, 10), nil)
	rec := httptest.NewRecorder()
	f.srv.handleOpenChangeExternal(rec, withUserID(req, f.collabID))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("handler direct non-owner: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("non-owner must never launch an app, got %v", *captured)
	}
}
