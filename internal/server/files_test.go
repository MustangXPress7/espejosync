package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

// filesFixture is the owner side of the bulk-edit feature: an owner, a
// collaborator with rw access, a project on disk and the FilesHandler.
type filesFixture struct {
	database *db.Database
	handler  *FilesHandler
	project  *db.Project
	ownerID  int64
	collabID int64
	projDir  string
}

func newFilesFixture(t *testing.T) *filesFixture {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("media", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	return &filesFixture{
		database: d,
		handler:  &FilesHandler{StorageRoot: filepath.Dir(projDir), Database: d},
		project:  project,
		ownerID:  owner.ID,
		collabID: collab.ID,
		projDir:  projDir,
	}
}

// writeFile drops a real file in the project dir so root.Stat finds it.
func (f *filesFixture) writeFile(t *testing.T, rel string) {
	t.Helper()
	full := filepath.Join(f.projDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("contenido"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bulk posts one /api/files bulk request as userID and returns the status and
// decoded body. project_id and action travel in the query string because that
// is where FilesHandler.ServeHTTP reads them from; the JSON body carries the
// paths and the kind.
func (f *filesFixture) bulk(t *testing.T, userID int64, body map[string]interface{}) (int, BulkResponse) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/files?action=bulk&project_id=" + strconv.FormatInt(f.project.ID, 10)
	req := httptest.NewRequest("POST", url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, userID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)

	var resp BulkResponse
	// A refusal carries {"error":...} instead of the bulk shape; the caller
	// only asserts on the status in that case.
	json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

// markedKind reads back the kind stored for one path, or "" when unmarked.
func (f *filesFixture) markedKind(t *testing.T, path string) string {
	t.Helper()
	resources, err := f.database.ListPersistent(f.project.ID)
	if err != nil {
		t.Fatalf("failed to list persistent resources: %v", err)
	}
	for _, r := range resources {
		if r.ResourcePath == path {
			return r.Kind
		}
	}
	return ""
}

// TestBulkEditPersistent checks the ordinary kind: existing paths are stamped
// persistent and come back in succeeded.
func TestBulkEditPersistent(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "cancion.mp3")
	f.writeFile(t, "letra.txt")

	code, resp := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"cancion.mp3", "letra.txt"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(resp.Failed) != 0 {
		t.Fatalf("expected no failures, got %v", resp.Failed)
	}
	if len(resp.Succeeded) != 2 {
		t.Fatalf("expected 2 succeeded paths, got %v", resp.Succeeded)
	}
	for _, p := range []string{"cancion.mp3", "letra.txt"} {
		if !f.database.IsPersistent(f.project.ID, p) {
			t.Fatalf("%s should be marked persistent", p)
		}
		if kind := f.markedKind(t, p); kind != db.PersistentKindOrdinary {
			t.Fatalf("%s should have kind %q, got %q", p, db.PersistentKindOrdinary, kind)
		}
	}
}

// TestBulkEditProjectFile checks the second owner kind lands with kind
// project_file (and auto_sync=1, implied by MarkPersistentWithKind).
func TestBulkEditProjectFile(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "peckaboo.m4a")

	code, resp := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindProjectFile,
		"paths":      []string{"peckaboo.m4a"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(resp.Failed) != 0 || len(resp.Succeeded) != 1 {
		t.Fatalf("unexpected bulk result: succeeded=%v failed=%v", resp.Succeeded, resp.Failed)
	}
	if kind := f.markedKind(t, "peckaboo.m4a"); kind != db.PersistentKindProjectFile {
		t.Fatalf("expected kind %q, got %q", db.PersistentKindProjectFile, kind)
	}

	paths, err := f.database.ListAutoSyncPaths(f.project.ID)
	if err != nil {
		t.Fatalf("failed to list auto-sync paths: %v", err)
	}
	if len(paths) != 1 || paths[0] != "peckaboo.m4a" {
		t.Fatalf("expected auto_sync=1 for the edited path, got %v", paths)
	}
}

// TestBulkEditMissingPath checks the not-found branch: the path is reported in
// failed with reason "not found" and no persistent row is written for it.
func TestBulkEditMissingPath(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "existe.txt")

	code, resp := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"existe.txt", "fantasma.txt"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(resp.Succeeded) != 1 || resp.Succeeded[0] != "existe.txt" {
		t.Fatalf("expected only existe.txt to succeed, got %v", resp.Succeeded)
	}
	if len(resp.Failed) != 1 {
		t.Fatalf("expected 1 failure, got %v", resp.Failed)
	}
	if resp.Failed[0].Path != "fantasma.txt" || resp.Failed[0].Reason != "not found" {
		t.Fatalf("unexpected failure entry: %+v", resp.Failed[0])
	}
	if f.database.IsPersistent(f.project.ID, "fantasma.txt") {
		t.Fatal("a missing path must not leave a persistent row behind")
	}
}

// TestBulkEditKindChange checks re-editing a path flips the stored kind, which
// is the whole point of routing the two marks through one "edit" action.
func TestBulkEditKindChange(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "borrador.docx")

	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"borrador.docx"},
	}); code != http.StatusOK {
		t.Fatalf("first edit failed with %d", code)
	}
	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindProjectFile,
		"paths":      []string{"borrador.docx"},
	}); code != http.StatusOK {
		t.Fatalf("second edit failed with %d", code)
	}
	if kind := f.markedKind(t, "borrador.docx"); kind != db.PersistentKindProjectFile {
		t.Fatalf("expected kind to be overwritten to %q, got %q", db.PersistentKindProjectFile, kind)
	}
}

// TestBulkEditDefaultsKind checks an omitted kind keeps the ordinary mark, so
// a client that sends only {action,paths} does not silently label files as
// project files.
func TestBulkEditDefaultsKind(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "notas.txt")

	code, resp := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"paths":      []string{"notas.txt"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(resp.Failed) != 0 {
		t.Fatalf("unexpected failures: %v", resp.Failed)
	}
	if kind := f.markedKind(t, "notas.txt"); kind != db.PersistentKindOrdinary {
		t.Fatalf("expected default kind %q, got %q", db.PersistentKindOrdinary, kind)
	}
}

// TestBulkEditInvalidKind checks an unknown kind is refused whole: no path is
// marked, so a typo cannot half-apply the request.
func TestBulkEditInvalidKind(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "a.txt")
	f.writeFile(t, "b.txt")

	code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       "archivado",
		"paths":      []string{"a.txt", "b.txt"},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unknown kind, got %d", code)
	}
	if f.database.IsPersistent(f.project.ID, "a.txt") || f.database.IsPersistent(f.project.ID, "b.txt") {
		t.Fatal("a rejected request must not mark any path")
	}
}

// TestBulkEditNonOwnerForbidden checks the owner gate: marking is an owner
// decision, so a collaborator cannot reach it through the bulk route either.
func TestBulkEditNonOwnerForbidden(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "compartido.txt")

	code, _ := f.bulk(t, f.collabID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"compartido.txt"},
	})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for a non-owner, got %d", code)
	}
	if f.database.IsPersistent(f.project.ID, "compartido.txt") {
		t.Fatal("a forbidden request must not mark the path")
	}
}

// TestBulkEditTraversalRefused checks the edit branch keeps the existing
// containment guard: a path escaping the project root is refused per-path
// instead of marking something outside it.
func TestBulkEditTraversalRefused(t *testing.T) {
	f := newFilesFixture(t)
	outside := filepath.Join(t.TempDir(), "fuera.txt")
	if err := os.WriteFile(outside, []byte("secreto"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, resp := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"../fuera.txt"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 with a per-path failure, got %d", code)
	}
	if len(resp.Succeeded) != 0 {
		t.Fatalf("a traversing path must not succeed: %v", resp.Succeeded)
	}
	if len(resp.Failed) != 1 || resp.Failed[0].Reason != "access denied" {
		t.Fatalf("expected one access-denied failure, got %v", resp.Failed)
	}
	if f.database.IsPersistent(f.project.ID, "../fuera.txt") {
		t.Fatal("a traversing path must not be marked")
	}
}

// list drives GET /api/files?action=list as userID and returns the status plus
// the decoded FileEntry slice.
func (f *filesFixture) list(t *testing.T, userID int64, path string) (int, []FileEntry) {
	t.Helper()
	url := "/api/files?action=list&project_id=" + strconv.FormatInt(f.project.ID, 10) + "&path=" + url.QueryEscape(path)
	req := httptest.NewRequest("GET", url, nil)
	req = withUserID(req, userID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)

	var files []FileEntry
	json.Unmarshal(rec.Body.Bytes(), &files)
	return rec.Code, files
}

// names returns the entry names of a listing, for order-independent assertions.
func names(files []FileEntry) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

// hasName reports whether a listing contains an entry called name.
func hasName(files []FileEntry, name string) bool {
	for _, f := range files {
		if f.Name == name {
			return true
		}
	}
	return false
}

// stagePendingDir builds the real collaborator staging layout the sync layer
// writes: .pending/<userID>/<path>, plus the .espejosync review tree.
func (f *filesFixture) stagePendingDir(t *testing.T, userID int64) {
	t.Helper()
	pending := filepath.Join(f.projDir, ".pending", strconv.FormatInt(userID, 10))
	if err := os.MkdirAll(pending, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "entrada.txt"), []byte("staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.projDir, ".espejosync", "review", "1"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestListHidesInternalDirs is the 22-29-gap regression: .pending and
// .espejosync are implementation detail and must not reach the explorer JSON.
// Asserted for the owner AND the collaborator, because both read the same
// listing through the same handler.
func TestListHidesInternalDirs(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "cancion.mp3")
	f.writeFile(t, "material/carpeta.txt")
	f.stagePendingDir(t, f.collabID)

	for _, tc := range []struct {
		name   string
		userID int64
	}{
		{"owner", f.ownerID},
		{"collaborator", f.collabID},
	} {
		code, files := f.list(t, tc.userID, "/")
		if code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", tc.name, code)
		}
		if hasName(files, ".pending") {
			t.Errorf("%s: .pending leaked into the explorer listing: %v", tc.name, names(files))
		}
		if hasName(files, ".espejosync") {
			t.Errorf("%s: .espejosync leaked into the explorer listing: %v", tc.name, names(files))
		}
		// The filter must be narrow: real content, including a dot-prefixed
		// name that is NOT internal, still lists.
		if !hasName(files, "cancion.mp3") {
			t.Errorf("%s: expected the real file to survive the filter, got %v", tc.name, names(files))
		}
		if !hasName(files, "material") {
			t.Errorf("%s: expected the real directory to survive the filter, got %v", tc.name, names(files))
		}
	}
}

// TestListKeepsNonInternalDotDirs pins the filter to the two internal names:
// a user directory that merely starts with a dot is project content.
func TestListKeepsNonInternalDotDirs(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, ".git/config")
	f.writeFile(t, ".hidden.txt")

	code, files := f.list(t, f.ownerID, "/")
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if !hasName(files, ".git") {
		t.Errorf("expected .git to survive the internal-dir filter, got %v", names(files))
	}
	if !hasName(files, ".hidden.txt") {
		t.Errorf("expected .hidden.txt to survive the internal-dir filter, got %v", names(files))
	}
}

// TestListHiddenDirsStillReachable guards the other half of the contract: the
// filter is a LISTING filter only. The staging area stays readable through the
// direct path the sync layer uses, so applyChange/pending/bridge keep working.
func TestListHiddenDirsStillReachable(t *testing.T) {
	f := newFilesFixture(t)
	f.stagePendingDir(t, f.collabID)

	code, files := f.list(t, f.ownerID, "/.pending")
	if code != http.StatusOK {
		t.Fatalf("expected 200 listing the staging dir directly, got %d", code)
	}
	if !hasName(files, strconv.FormatInt(f.collabID, 10)) {
		t.Fatalf("staging area must stay listable by direct path, got %v", names(files))
	}
}

// move posts one /api/files?action=move request as userID.
func (f *filesFixture) move(t *testing.T, userID int64, source, target string) (int, string) {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"source": source, "target": target})
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/files?action=move&project_id=" + strconv.FormatInt(f.project.ID, 10)
	req := httptest.NewRequest("POST", url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, userID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestFilesMoveRejectsExistingTarget guards CR-01 from the 25.8 review: a
// rename/move must never overwrite an existing sibling (os.Rename replaces the
// destination on Unix and Windows).
func TestFilesMoveRejectsExistingTarget(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "a.txt")
	f.writeFile(t, "b.txt")

	code, body := f.move(t, f.ownerID, "a.txt", "b.txt")
	if code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d: %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(f.projDir, "a.txt")); err != nil {
		t.Fatalf("source a.txt must survive the rejected move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.projDir, "b.txt")); err != nil {
		t.Fatalf("destination b.txt must survive the rejected move: %v", err)
	}
}

// TestFilesMoveToNewTargetSucceeds keeps the normal rename path working.
func TestFilesMoveToNewTargetSucceeds(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "a.txt")

	code, body := f.move(t, f.ownerID, "a.txt", "c.txt")
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(f.projDir, "c.txt")); err != nil {
		t.Fatalf("renamed c.txt missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.projDir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("old a.txt should be gone, got err=%v", err)
	}
}
