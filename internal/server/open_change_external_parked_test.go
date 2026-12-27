package server

// 24.3 bug 4 regression: "Abrir" must open the PARKED artifact of a change,
// never the canonical unmodified file; new files must not 404 because they are
// not yet in the project; the id spaces are disjunct so route by `source`.
// Every assertion goes through registerRoutes + real gate auth (F-UAT-14).

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func postOpenExternalSource(t *testing.T, mux http.Handler, changeID int64, source, cookie string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/sync/open-external?change_id=" + strconv.FormatInt(changeID, 10)
	if source != "" {
		path += "&source=" + source
	}
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// stageKeyed writes incoming bytes under the 24.3-05 keyed layout
// (<stagingRoot>/by-key/<key>) exactly as stagePendingFileWithKey does.
func stageKeyed(t *testing.T, f *openExternalFixture, rootIndex int, key, content string) string {
	t.Helper()
	projectDir := projectDirFor(f.proj, f.srv.sync.StorageRoot)
	roots := stagingRoots(f.proj.ID, projectDir, f.srv.sync.StorageRoot, f.srv.sync.TempDir)
	if rootIndex >= len(roots) {
		t.Fatalf("staging root %d missing", rootIndex)
	}
	full := filepath.Join(roots[rootIndex], "by-key", key)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func writeCanonical(t *testing.T, projectDir, rel, content string) string {
	t.Helper()
	full := filepath.Join(projectDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestOpenChangeExternalKeyedStagedPreferredOverCanonical(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "clip/scene.prproj"
	projectDir := projectDirFor(f.proj, f.srv.sync.StorageRoot)

	writeCanonical(t, projectDir, rel, "ORIGINAL sin modificar")
	stagedKeyed := stageKeyed(t, f, 0, "deadbeefcafe1234", "CAMBIO en parking")

	id, err := f.srv.database.CreatePendingChangeFullWithStagedKey(f.proj.ID, f.collabID, "upload", "", rel,
		"Subir "+rel, "inst", "PC-Collab", "hash", "deadbeefcafe1234")
	if err != nil {
		t.Fatal(err)
	}

	rec := postOpenExternalSource(t, f.mux, id, "pending", f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("keyed staged: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, stagedKeyed)
}

func TestOpenChangeExternalKeyedStagedNewFileNotIncluded(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rel := "nuevo/archivo.txt" // nothing canonical; not yet in the project

	stagedKeyed := stageKeyed(t, f, 0, "abc123abc123", "archivo nuevo")

	id, err := f.srv.database.CreatePendingChangeFullWithStagedKey(f.proj.ID, f.collabID, "upload", "", rel,
		"Subir "+rel, "inst", "PC-Collab", "hash", "abc123abc123")
	if err != nil {
		t.Fatal(err)
	}

	rec := postOpenExternalSource(t, f.mux, id, "", f.cookie) // default source=pending
	if rec.Code != http.StatusOK {
		t.Fatalf("new keyed-staged file: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, stagedKeyed)
}

// incomingFixture builds a collaborator node remote share with an inbox.
func incomingFixture(t *testing.T, f *openExternalFixture) (rpID int64, localPath string) {
	t.Helper()
	localPath = filepath.Join(t.TempDir(), "colab")
	if err := os.MkdirAll(localPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.srv.database.AddRemoteProject("http://x", "remote", f.proj.ID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := f.srv.database.GetRemoteProjectByProjectID(f.proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	rpID = int64(rp.ID)
	if err := f.srv.database.UpdateRemoteProjectLocalPath(rpID, localPath); err != nil {
		t.Fatal(err)
	}
	return rpID, localPath
}

func TestOpenChangeExternalIncomingParkedArtifact(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rpID, localPath := incomingFixture(t, f)

	rel := "clip/entrante.txt"
	inboxFile := filepath.Join(localPath, ".espejosync", "inbox", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(inboxFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inboxFile, []byte("CAMBIO del owner"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeCanonical(t, localPath, rel, "local original") // canonical unmodified must NOT win

	id, err := f.srv.database.CreateIncomingChange(rpID, "upload", rel, "", 4, 0, "hash")
	if err != nil {
		t.Fatal(err)
	}

	rec := postOpenExternalSource(t, f.mux, id, "incoming", f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("incoming parked: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, inboxFile)
}

func TestOpenChangeExternalIncomingNewFileNotIncluded(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rpID, localPath := incomingFixture(t, f)

	rel := "nuevo/entrante.txt" // nothing canonical locally
	inboxFile := filepath.Join(localPath, ".espejosync", "inbox", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(inboxFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inboxFile, []byte("archivo nuevo del owner"), 0o644); err != nil {
		t.Fatal(err)
	}

	id, err := f.srv.database.CreateIncomingChange(rpID, "upload", rel, "", 4, 0, "hash")
	if err != nil {
		t.Fatal(err)
	}

	rec := postOpenExternalSource(t, f.mux, id, "incoming", f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("incoming new file: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLaunchedTarget(t, captured, inboxFile)
}

func TestOpenChangeExternalIncomingNotFound(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)

	rec := postOpenExternalSource(t, f.mux, 9999, "incoming", f.cookie)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("incoming unknown id: want 404, got %d", rec.Code)
	}
	if len(*captured) != 0 {
		t.Fatalf("nothing must launch, got %v", *captured)
	}
}

func TestOpenChangeExternalIncomingRejectsPathTraversal(t *testing.T) {
	captured := captureExternalLaunch(t)
	f := newOpenExternalFixture(t)
	rpID, _ := incomingFixture(t, f)

	id, err := f.srv.database.CreateIncomingChange(rpID, "upload", "../secrets/llave.txt", "", 4, 0, "hash")
	if err != nil {
		t.Fatal(err)
	}

	rec := postOpenExternalSource(t, f.mux, id, "incoming", f.cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("incoming traversal: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(*captured) != 0 {
		t.Fatalf("path traversal must never launch an app, got %v", *captured)
	}
}
