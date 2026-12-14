package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

// Coverage for 22.6-B2 at the server layer: the on-disk half of removing a
// remote project, and the endpoint that drives it.
//
// The database half is covered in internal/db/remote_purge_test.go. What lives
// here is the judgement call — what "quitar proyecto remoto" is allowed to
// destroy — because that is the part the user gets wrong if it is wrong.

// residueFS is a remote project's local folder as it looks after a real sync:
// the internal staging trees the user complained about, plus their own work.
type residueFS struct {
	t   *testing.T
	d   *db.Database
	rp  *db.RemoteProject
	dir string
}

func newResidueFS(t *testing.T) *residueFS {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, _, _, _ := setupProject(t, d)
	dir := filepath.Join(t.TempDir(), "Proyento Remoto")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner:8080", "Proyento", projectID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", projectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), dir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = dir

	f := &residueFS{t: t, d: d, rp: rp, dir: dir}
	f.seed()
	return f
}

// seed writes the exact leftovers the user described: half-downloaded files in
// the staging area, staged incoming changes, conflict copies, and the project
// media they actually came for.
func (f *residueFS) seed() {
	f.t.Helper()
	for _, rel := range []string{
		".espejosync/inbox/entrada.mp4",
		".espejosync/download/medio.mp4.part",
		".espejosync/conflicts/viejo.mp4",
		".espejosync/backup/copia.mp4",
		".espejosync/backups/20260101-000000/viejo.mp4",
		".espejosync/trash/borrado.mp4",
		".pending/1/pendiente.mp4",
	} {
		f.write(rel, "residuo")
	}
	f.write("clip-final.mp4", "mi trabajo")
	// A nested project folder: deleting the workspace must not reach into it.
	f.write("sub/carpeta/nested.mp4", "anidado")
}

func (f *residueFS) write(rel, content string) {
	f.t.Helper()
	full := filepath.Join(f.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *residueFS) server() *Server {
	return &Server{database: f.d, syncClient: &SyncClient{Database: f.d}}
}

func (f *residueFS) mustNotExist(rel string) {
	f.t.Helper()
	if _, err := os.Stat(filepath.Join(f.dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		f.t.Errorf("%s should be gone, stat err = %v", rel, err)
	}
}

func (f *residueFS) mustExist(rel string) {
	f.t.Helper()
	if _, err := os.Stat(filepath.Join(f.dir, filepath.FromSlash(rel))); err != nil {
		f.t.Errorf("%s should have survived: %v", rel, err)
	}
}

// TestPurgeWorkspaceScopeClearsStagingAndKeepsWork is the tracer for the user's
// complaint. Workspace scope (the default) must wipe the inbox, the
// half-downloaded staging area, the conflict copies and the bridge staging —
// and must not touch a single byte of the project itself.
func TestPurgeWorkspaceScopeClearsStagingAndKeepsWork(t *testing.T) {
	f := newResidueFS(t)

	purge, err := f.server().purgeRemoteProject(f.rp, PurgeScopeWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	if purge.QuarantinedTo != "" {
		t.Errorf("workspace scope must not move the folder, got %q", purge.QuarantinedTo)
	}
	if len(purge.WorkspaceRemoved) != len(remoteWorkspaceDirs) {
		t.Errorf("expected %v removed, got %v", remoteWorkspaceDirs, purge.WorkspaceRemoved)
	}

	for _, rel := range []string{
		".espejosync/inbox/entrada.mp4",
		".espejosync/download/medio.mp4.part",
		".espejosync/conflicts/viejo.mp4",
		".espejosync/backup/copia.mp4",
		".espejosync/backups/20260101-000000/viejo.mp4",
		".espejosync/trash/borrado.mp4",
		".pending/1/pendiente.mp4",
	} {
		f.mustNotExist(rel)
	}
	f.mustExist("clip-final.mp4")
	f.mustExist("sub/carpeta/nested.mp4")

	// The whole .espejosync tree goes, not just the subdirs we happened to list.
	f.mustNotExist(".espejosync")
	f.mustNotExist(".pending")
}

// TestPurgeEverythingScopeQuarantinesFolder: the destructive option must not be
// a silent delete. Everything moves aside, every byte survives, and the caller
// is told the new name so the UI can show it.
func TestPurgeEverythingScopeQuarantinesFolder(t *testing.T) {
	f := newResidueFS(t)

	purge, err := f.server().purgeRemoteProject(f.rp, PurgeScopeEverything)
	if err != nil {
		t.Fatal(err)
	}
	if purge.QuarantinedTo == "" {
		t.Fatal("everything scope must report where the folder went")
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Errorf("the original folder should be gone, stat err = %v", err)
	}

	// Nothing was destroyed: the work, the nested folder and even the staging
	// trees are all one rename away.
	for _, rel := range []string{
		"clip-final.mp4",
		"sub/carpeta/nested.mp4",
		".espejosync/inbox/entrada.mp4",
		".pending/1/pendiente.mp4",
	} {
		full := filepath.Join(purge.QuarantinedTo, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			t.Errorf("quarantine is missing %s: %v", rel, err)
		}
	}
	content, err := os.ReadFile(filepath.Join(purge.QuarantinedTo, "clip-final.mp4"))
	if err != nil || string(content) != "mi trabajo" {
		t.Errorf("quarantined file content = %q, err = %v", content, err)
	}
	// And the quarantine sits next to the original, not inside a temp dir the
	// OS will eventually clear.
	if filepath.Dir(purge.QuarantinedTo) != filepath.Dir(f.dir) {
		t.Errorf("quarantine %q is not a sibling of %q", purge.QuarantinedTo, f.dir)
	}
}

// TestPurgeRefusesToDeleteStorageRoot: a remote project with a bad local_path
// must not be able to take the whole instance's storage down with it. The rows
// still go — the user asked for the project to be gone — but the disk is left
// alone, and the operation does not fail.
func TestPurgeRefusesToDeleteStorageRoot(t *testing.T) {
	storageRoot := t.TempDir()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	projectID, _, _, _ := setupProject(t, d)

	if err := d.AddRemoteProject("http://owner:8080", "Proyento", projectID, "/", "rw", "c", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", projectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), storageRoot); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = storageRoot

	var cfg Config
	cfg.Storage.RootPath = storageRoot
	s := &Server{database: d, syncClient: &SyncClient{Database: d}, config: cfg}

	purge, err := s.purgeRemoteProject(rp, PurgeScopeEverything)
	if err != nil {
		t.Fatalf("purge should degrade to rows-only, not fail: %v", err)
	}
	if purge.QuarantinedTo != "" {
		t.Errorf("nothing should have been quarantined, got %q", purge.QuarantinedTo)
	}
	if _, err := os.Stat(storageRoot); err != nil {
		t.Fatalf("the storage root was removed: %v", err)
	}
	if _, err := d.GetRemoteProjectByID(int64(rp.ID)); err == nil {
		t.Error("the remote project row should still have been purged")
	}
}

// TestPurgeRefusesFilesystemRoot covers the other guard: a local_path that
// somehow resolved to a drive root must never reach RemoveAll or Rename.
func TestPurgeRefusesFilesystemRoot(t *testing.T) {
	f := newResidueFS(t)
	vol := filepath.VolumeName(f.dir)
	if vol == "" {
		t.Skip("no volume on this platform")
	}
	root := filepath.Clean(vol + string(os.PathSeparator))

	s := f.server()
	if err := s.assertSafeRemoteFolder(root); err == nil {
		t.Errorf("%q must be rejected as a filesystem root", root)
	}
	// The ordinary folder is still accepted, or the guard would be useless.
	if err := s.assertSafeRemoteFolder(f.dir); err != nil {
		t.Errorf("a normal project folder must be accepted: %v", err)
	}
}

// TestPurgeRefusesWhilePullInFlight: a pull landing after the purge would
// recreate every row and file just removed, leaving the user with a project
// they cannot get rid of no matter how many times they click. The endpoint
// reports the conflict instead.
func TestPurgeRefusesWhilePullInFlight(t *testing.T) {
	f := newResidueFS(t)
	client := &SyncClient{Database: f.d}
	s := &Server{database: f.d, syncClient: client}

	if !client.beginPull(int64(f.rp.ID)) {
		t.Fatal("could not claim the pull")
	}
	defer client.endPull(int64(f.rp.ID))

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE",
		"/api/remote-projects?id="+strconv.Itoa(f.rp.ID), "", 1, ""))

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 while a pull is in flight, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.dir, ".espejosync", "inbox", "entrada.mp4")); err != nil {
		t.Fatal("a refused purge must not have touched the disk")
	}
	if _, err := f.d.GetRemoteProjectByID(int64(f.rp.ID)); err != nil {
		t.Fatal("a refused purge must not have removed the project")
	}
}

// TestPurgeEndpointDefaultScopeIsWorkspace: a caller that forgets ?scope= gets
// the safe scope. The destructive option has to be asked for by name.
func TestPurgeEndpointDefaultScopeIsWorkspace(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE",
		"/api/remote-projects?id="+strconv.Itoa(f.rp.ID), "", 1, ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("purge failed: %d %s", rec.Code, rec.Body.String())
	}
	f.mustExist("clip-final.mp4")
	f.mustNotExist(".espejosync")

	if _, err := f.d.GetRemoteProjectByID(int64(f.rp.ID)); err == nil {
		t.Error("the remote project should have been removed")
	}
}

// TestPurgeEndpointEverythingScopeReportsDestination: the response has to carry
// the quarantine path, because it is the only place the user learns where their
// files went.
func TestPurgeEndpointEverythingScopeReportsDestination(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE",
		"/api/remote-projects?id="+strconv.Itoa(f.rp.ID)+"&scope=everything", "", 1, ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("purge failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Scope         string `json:"scope"`
		QuarantinedTo string `json:"quarantined_to"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Scope != string(PurgeScopeEverything) {
		t.Errorf("scope = %q, want %q", resp.Scope, PurgeScopeEverything)
	}
	if resp.QuarantinedTo == "" {
		t.Fatal("the response must tell the user where the folder went")
	}
	if _, err := os.Stat(filepath.Join(resp.QuarantinedTo, "clip-final.mp4")); err != nil {
		t.Errorf("the reported destination does not hold the user's files: %v", err)
	}
}

// TestPurgeEndpointInspectPreviewsTheRows: the confirm dialog shows real counts,
// so the preview has to describe the same thing the purge deletes.
func TestPurgeEndpointInspectPreviewsTheRows(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()

	changeID, err := f.d.CreateIncomingChange(int64(f.rp.ID), "upload", "a.mp4", "a.mp4", 1, 0, "h")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.CreateLocalBackup(f.rp.ProjectID, "a.mp4", ".espejosync/backup/a.mp4", "recurso", "overwrite", 1, &changeID); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("GET",
		"/api/remote-projects?inspect="+strconv.Itoa(f.rp.ID), "", 1, ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("inspect failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		ProjectName string `json:"project_name"`
		LocalPath   string `json:"local_path"`
		Rows        struct {
			IncomingChanges int `json:"incoming_changes"`
			LocalBackups    int `json:"local_backups"`
			RemoteProject   int `json:"remote_project"`
		} `json:"rows"`
		WorkspaceDirs []string `json:"workspace_dirs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ProjectName != "Proyento" {
		t.Errorf("project_name = %q", resp.ProjectName)
	}
	if resp.LocalPath != f.dir {
		t.Errorf("local_path = %q, want %q", resp.LocalPath, f.dir)
	}
	if resp.Rows.IncomingChanges != 1 || resp.Rows.LocalBackups != 1 {
		t.Errorf("preview counts = %+v, want 1 incoming and 1 backup", resp.Rows)
	}
	if len(resp.WorkspaceDirs) == 0 {
		t.Error("the preview must tell the UI which folders will be deleted")
	}
	// Inspecting must not delete anything.
	f.mustExist(".espejosync/inbox/entrada.mp4")
	f.mustExist("clip-final.mp4")
	if _, err := f.d.GetRemoteProjectByID(int64(f.rp.ID)); err != nil {
		t.Error("inspecting must not remove the project")
	}
}

// TestPurgeEndpointUnknownIDIs404: a stale row id in a stale tab must not read
// as a server error.
func TestPurgeEndpointUnknownIDIs404(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE", "/api/remote-projects?id=9999", "", 1, ""))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for an unknown id, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestPurgeEndpointWithoutASyncClient: the in-flight guard is a convenience, not
// a licence to panic. An instance with no sync client still has to be able to
// remove a project.
func TestPurgeEndpointWithoutASyncClient(t *testing.T) {
	f := newResidueFS(t)
	s := &Server{database: f.d} // syncClient deliberately nil

	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE",
		"/api/remote-projects?id="+strconv.Itoa(f.rp.ID), "", 1, ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("purge without a sync client failed: %d %s", rec.Code, rec.Body.String())
	}
	f.mustNotExist(".espejosync")
	f.mustExist("clip-final.mp4")
}

// TestQuarantineNameNeverCollides: two purges of the same folder inside one
// second must not land on top of each other, or the second silently overwrites
// the first user's decision.
func TestQuarantineNameNeverCollides(t *testing.T) {
	dir := t.TempDir()
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		src := filepath.Join(dir, "proj", strconv.Itoa(i))
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "f.mp4"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		dest, err := quarantineRemoteFolder(src)
		if err != nil {
			t.Fatal(err)
		}
		if dest == "" {
			t.Fatal("quarantine returned no destination")
		}
		if seen[dest] {
			t.Fatalf("quarantine destination %q was reused", dest)
		}
		seen[dest] = true
		if _, err := os.Stat(filepath.Join(dest, "f.mp4")); err != nil {
			t.Errorf("quarantined folder %q lost its content: %v", dest, err)
		}
	}
}

// TestPurgeRemovesBridgeStateRowInBothScopes (22.11-03/F-06): deleting a
// remote project removes its bridge_state registration along with everything
// the purge already removed — under the workspace scope and under the
// everything scope alike. Preview counts and quarantine behavior are untouched
// (pinned by the neighbouring tests); this only asserts the row goes with the
// remote row in both disk scopes.
func TestPurgeRemovesBridgeStateRowInBothScopes(t *testing.T) {
	for _, scope := range []PurgeScope{PurgeScopeWorkspace, PurgeScopeEverything} {
		t.Run(string(scope), func(t *testing.T) {
			f := newResidueFS(t)
			s := f.server()
			rpID := int64(f.rp.ID)
			if err := f.d.SetBridgeStateRemote(&db.BridgeState{
				ProjectID:        f.rp.ProjectID,
				RemoteProjectID:  rpID,
				BridgeInstanceID: "bridge-1",
				LocalProjectID:   7,
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.purgeRemoteProject(f.rp, scope); err != nil {
				t.Fatal(err)
			}
			if _, err := f.d.GetBridgeStateByRemote(rpID); err == nil {
				t.Fatalf("scope %q left the bridge_state row behind", scope)
			}
			if _, err := f.d.GetRemoteProjectByID(rpID); err == nil {
				t.Fatalf("scope %q left the remote row behind", scope)
			}
		})
	}
}

// TestPurgeClearsTheTransferIndicator: the pill showed a live transfer for the
// project being removed. Leaving it spinning forever would look like a hang.
func TestPurgeClearsTheTransferIndicator(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()
	rpID := int64(f.rp.ID)

	ReportTransfer(rpID, "descargando", "http", 50, 100)
	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("DELETE",
		"/api/remote-projects?id="+strconv.Itoa(f.rp.ID), "", 1, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("purge failed: %d %s", rec.Code, rec.Body.String())
	}

	statusRec := httptest.NewRecorder()
	s.handleTransferStatus(statusRec, reqWithUser("GET",
		"/api/remote-projects/push/status?id="+strconv.Itoa(f.rp.ID), "", 1, ""))
	var status struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Active {
		t.Error("the transfer indicator should be cleared after the purge, it still reads active")
	}
}

// TestPurgedProjectStopsBeingAutoSynced: the unattended loop must not pick up a
// project the user just removed, or the next sweep would recreate the folder
// they just deleted.
func TestPurgedProjectStopsBeingAutoSynced(t *testing.T) {
	f := newResidueFS(t)
	s := f.server()
	if _, err := s.purgeRemoteProject(f.rp, PurgeScopeEverything); err != nil {
		t.Fatal(err)
	}

	rps, err := f.d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	for _, rp := range rps {
		hasToken := rp.Username != "" && rp.Password != ""
		if !hasToken {
			if tok, err := f.d.GetRemoteProjectInviteToken(int64(rp.ID)); err == nil && tok != "" {
				hasToken = true
			}
		}
		if autoSyncEligible(&rp, hasToken, false) {
			t.Errorf("a purged project is still eligible for auto-sync: %+v", rp)
		}
	}
}


