package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

// 22.6-B3 — "mystery remote project": the user saw a card in the dashboard
// with nothing on its title line but a server IP. A remote-project row is
// created from whatever the join handshake happened to carry, and any hop of
// that handshake can lose the name. Once lost, nothing ever put it back, so the
// card stayed nameless for good.
//
// Two independent fixes, tested separately:
//   - the sync responses now carry the owner's name and the client adopts it
//     (TestRepairRemoteProjectName*);
//   - a row that holds nothing at all is swept away instead (TestOrphan*).

// ownerFile writes a file into the owner's project tree.
func ownerFile(t *testing.T, o *moveLargeOwner, rel, content string) {
	t.Helper()
	full := filepath.Join(o.projDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newUnnamedRemoteProject registers a remote project against the owner server
// with NO name — exactly the state a broken join leaves behind — and returns
// the loaded row plus its collaborator folder.
func (o *moveLargeOwner) newUnnamedRemoteProject(t *testing.T) (*SyncClient, *db.RemoteProject, string) {
	t.Helper()
	localDir := t.TempDir()
	if err := o.database.AddRemoteProject(o.server.URL, "", o.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir
	return &SyncClient{Database: o.database}, rp, localDir
}

// The end-to-end tracer for the bug: a project joined with its name lost
// recovers the real name on its very first sync, with no user action. The
// automatic first transfer (22.6-B1) is what makes this happen at all — before
// it, the row sat nameless until the user happened to press "Actualizar".
func TestRepairRemoteProjectNameOnFirstPull(t *testing.T) {
	o := newMoveLargeOwner(t)
	ownerFile(t, o, "escena.mp4", "contenido")

	client, rp, localDir := o.newUnnamedRemoteProject(t)
	if rp.ProjectName != "" {
		t.Fatalf("precondition: the row must start nameless, got %q", rp.ProjectName)
	}
	o.markAutoSync(t, "escena.mp4")

	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull: %v", err)
	}

	// The in-memory row the caller holds is corrected too, so a UI rendering
	// from it does not show the old blank name until the next reload.
	if rp.ProjectName != "media" {
		t.Errorf("in-memory name = %q, want %q", rp.ProjectName, "media")
	}
	stored, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if stored.ProjectName != "media" {
		t.Errorf("stored name = %q, want the owner's name %q", stored.ProjectName, "media")
	}
	if _, err := os.Stat(filepath.Join(localDir, "escena.mp4")); err != nil {
		t.Errorf("the transfer itself must still happen: %v", err)
	}
}

// The fast path matters more than it looks: once a project is up to date, every
// later pull answers 304 with no body at all, so the manifest response is the
// only place left where the owner can still state its name. Without decoding it
// there, a row that went nameless after its first sync would stay nameless
// forever, since nothing else changes to trigger a full pull.
func TestRepairRemoteProjectNameOnUnchangedPull(t *testing.T) {
	o := newMoveLargeOwner(t)
	ownerFile(t, o, "escena.mp4", "contenido")

	client, rp, localDir := o.newUnnamedRemoteProject(t)
	o.markAutoSync(t, "escena.mp4")
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("first pull: %v", err)
	}

	// Now reproduce the real complaint on an ALREADY-SYNCED project: the row is
	// recreated nameless (a re-join whose handshake carried no name) and holds
	// a manifest, so the next pull goes down the ETag fast path. The manifest
	// is stale on purpose, because a 304 carries no body and nothing could be
	// read from it.
	oldID := int64(rp.ID)
	if err := o.database.DeleteRemoteProject(oldID); err != nil {
		t.Fatal(err)
	}
	if err := o.database.AddRemoteProject(o.server.URL, "", o.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	if err := o.database.SetRemoteProjectManifests(int64(rp.ID), "manifiesto-obsoleto", ""); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir

	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("second pull: %v", err)
	}
	stored, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if stored.ProjectName != "media" {
		t.Errorf("stored name = %q, want it repaired from the manifest response", stored.ProjectName)
	}
}

// The owner's side of the contract, pinned on its own: the manifest response
// must lead with the project name, because that is what lets a client fill a
// blank in without buffering the whole manifest to find it.
func TestOwnerManifestResponseLeadsWithProjectName(t *testing.T) {
	o := newMoveLargeOwner(t)
	ownerFile(t, o, "escena.mp4", "contenido")

	req := httptest.NewRequest("GET", "/api/sync/manifest?project_id="+
		strconv.FormatInt(o.project.ID, 10), nil)
	rec := httptest.NewRecorder()
	o.handler.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), UserIDKey, o.collabID)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		ProjectName string `json:"project_name"`
		Manifest    string `json:"manifest"`
		ETag        string `json:"etag"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ProjectName != "media" {
		t.Errorf("project_name = %q, want %q", body.ProjectName, "media")
	}
	if body.Manifest == "" || body.ETag == "" {
		t.Error("the manifest and etag must still be served")
	}
}

// A row that already has a name must never be renamed by this path, or a stale
// response could rename the user's project behind their back.
func TestRepairRemoteProjectNameLeavesNamedRowsAlone(t *testing.T) {
	o := newMoveLargeOwner(t)
	ownerFile(t, o, "escena.mp4", "contenido")

	client, rp, _ := o.newUnnamedRemoteProject(t)
	o.markAutoSync(t, "escena.mp4")
	if err := o.database.UpdateRemoteProjectConnection(int64(rp.ID), o.server.URL, "Nombre Del Usuario", "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp.ProjectName = "Nombre Del Usuario"

	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull: %v", err)
	}
	stored, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if stored.ProjectName != "Nombre Del Usuario" {
		t.Errorf("stored name = %q, want the user's own name left alone", stored.ProjectName)
	}
}

// The sweep's whole contract: a nameless leftover with nothing behind it goes
// away, and it goes away through the same transaction the "Quitar" button uses,
// so no inbox/download/bridge residue of its own survives either.
func TestOrphanPurgeRemovesInertLeftover(t *testing.T) {
	o := newMoveLargeOwner(t)
	client, rp, _ := o.newUnnamedRemoteProject(t)
	// No local path, no manifest: nothing was ever downloaded for this row.
	if err := o.database.UpdateRemoteProjectLocalPath(int64(rp.ID), ""); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: o.database, syncClient: client}
	s.runOrphanPurge()

	if _, err := o.database.GetRemoteProjectByID(int64(rp.ID)); err == nil {
		t.Error("the inert leftover should have been swept")
	}
	remaining, err := o.database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range remaining {
		if p.ID == rp.ID {
			t.Error("the leftover is still listed in the dashboard")
		}
	}
}

// The sweep must never touch a project that has content, however nameless. It
// is not a cleanup button — it is a janitor for leftovers.
func TestOrphanPurgeLeavesRealProjectsAlone(t *testing.T) {
	o := newMoveLargeOwner(t)
	ownerFile(t, o, "escena.mp4", "contenido")
	client, rp, localDir := o.newUnnamedRemoteProject(t)
	o.markAutoSync(t, "escena.mp4")
	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull: %v", err)
	}

	// Blank the name again to simulate the real complaint reaching the sweep.
	if err := o.database.UpdateRemoteProjectConnection(int64(rp.ID), o.server.URL, "", "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: o.database, syncClient: client}
	s.runOrphanPurge()

	stored, err := o.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatalf("a synced project must survive the sweep: %v", err)
	}
	if stored.ProjectName != "media" {
		t.Errorf("stored name = %q, want the owner's name", stored.ProjectName)
	}
	if _, err := os.Stat(filepath.Join(localDir, "escena.mp4")); err != nil {
		t.Errorf("the downloaded file must survive: %v", err)
	}
}

// A pull that is landing right now would re-create everything the sweep is
// about to delete. Same guard as the DELETE endpoint.
func TestOrphanPurgeSkipsProjectWithPullInFlight(t *testing.T) {
	o := newMoveLargeOwner(t)
	client, rp, _ := o.newUnnamedRemoteProject(t)
	if err := o.database.UpdateRemoteProjectLocalPath(int64(rp.ID), ""); err != nil {
		t.Fatal(err)
	}

	if !client.beginPull(int64(rp.ID)) {
		t.Fatal("could not claim the pull")
	}
	defer client.endPull(int64(rp.ID))

	s := &Server{database: o.database, syncClient: client}
	s.runOrphanPurge()

	if _, err := o.database.GetRemoteProjectByID(int64(rp.ID)); err != nil {
		t.Errorf("a project being downloaded must be left for the next sweep: %v", err)
	}
}


