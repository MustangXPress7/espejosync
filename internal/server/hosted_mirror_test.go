package server

// 24.15-15 (G-24.15-5B): the custodian serves a mirror of authority-approved
// state only. Unapproved collaborator changes stay parked and never alter
// the served tree; an approved delete lands in the existing project trash
// (recoverable, excluded from the manifest); authority-signed deferred
// orders are delivered through the single parking queue without the
// custodian approving content or minting credentials (INV-01/02/03/18).

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/sync"
)

// TestHostedMirror_UnapprovedPushStaysParked: with the authority offline, a
// collaborator push is parked towards the authority; the custodian's tree
// and the manifest it serves still show the previously approved file.
func TestHostedMirror_UnapprovedPushStaysParked(t *testing.T) {
	s := bootReadinessServer(t)
	d := s.database
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("mirror_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localPath := filepath.Join(t.TempDir(), "mirror")
	if err := os.MkdirAll(localPath, 0o755); err != nil {
		t.Fatal(err)
	}
	approvedPath := filepath.Join(localPath, "clip.txt")
	if err := os.WriteFile(approvedPath, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	approvedHash, err := sync.HashFile(approvedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner.example", "MirrorProj", 1, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner.example", 1)
	if err != nil || rp == nil {
		t.Fatalf("remote project setup: %v", err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), localPath); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(1, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// Collaborator pushes a replacement clip while the owner is away.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", "1")
	_ = mw.WriteField("instance_id", "instMirror")
	_ = mw.WriteField("instance_name", "Colaborador")
	opsJSON, _ := json.Marshal([]sync.Op{{Type: "upload", Path: "clip.txt", Size: 5}})
	_ = mw.WriteField("ops", string(opsJSON))
	_ = mw.WriteField("manifest", sync.Manifest{"clip.txt": {Hash: "nuevo-hash", Size: 5}}.Marshal())
	part, _ := mw.CreateFormFile("clip.txt", "clip.txt")
	_, _ = part.Write([]byte("nuevo"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth("mirror_collab", "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("hosted push status = %d (body: %s)", rec.Code, rec.Body.String())
	}

	// The change is parked towards the authority, not applied.
	found := false
	for _, item := range d.GetDueBridge() {
		if item.ProjectID == 1 && item.Direction == "to_authority" {
			found = true
		}
	}
	if !found {
		t.Fatal("unapproved push was not parked towards the authority")
	}
	got, err := os.ReadFile(approvedPath)
	if err != nil || string(got) != "original" {
		t.Fatalf("mirror tree changed before authority decision: %q (%v)", got, err)
	}

	// The served manifest still describes the approved bytes.
	req = httptest.NewRequest(http.MethodGet, "/api/sync/manifest?project_id=1", nil)
	req.SetBasicAuth("mirror_collab", "pass")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	var served struct {
		Manifest string `json:"manifest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &served); err != nil {
		t.Fatal(err)
	}
	man, err := sync.LoadManifest(served.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	meta, ok := man["clip.txt"]
	if !ok {
		t.Fatalf("served manifest lost clip.txt: %s", served.Manifest)
	}
	if meta.Hash != approvedHash {
		t.Fatalf("served manifest hash = %q, want approved %q (unapproved push leaked into the mirror)", meta.Hash, approvedHash)
	}
}

// TestTrash_ApprovedDeleteRestorableAfterPull: the owner deletes a file;
// the collaborator's pull applies the approved delete into the existing
// trash, the manifest no longer lists the file, a live trash entry is
// registered for the pulling principal, and RestoreFromTrash brings the
// bytes back.
func TestTrash_ApprovedDeleteRestorableAfterPull(t *testing.T) {
	o := newMoveLargeOwner(t)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "obsoleto.txt"), []byte("contenido"), 0o644); err != nil {
		t.Fatal(err)
	}
	known := &sync.Manifest{"obsoleto.txt": {Hash: "hash-conocido", Size: 9}}
	client, rp := o.addCollaboratorClient(t, localDir, known)
	if err := o.database.SetRemoteProjectManifests(int64(rp.ID), known.Marshal(), known.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localDir, "obsoleto.txt")); !os.IsNotExist(err) {
		t.Fatal("approved delete was not applied by the pull")
	}

	// Bytes survive in the existing trash; the manifest excludes them.
	trashed := stagedFiles(t, filepath.Join(localDir, ".espejosync", "trash"))
	found := false
	for _, rel := range trashed {
		if filepath.Base(rel) == "obsoleto.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("deleted file was not parked in the trash: %v", trashed)
	}
	man, err := sync.ComputeManifestCached(localDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := man["obsoleto.txt"]; ok {
		t.Fatal("manifest still lists the trashed (or restored-out) file after the delete pull")
	}

	// The pull registers the trashed entry under the pulling principal and
	// this remote project (the owner-scoped /api/trash list is for entries
	// the owner node itself trashed; the collaborator scope is the DB list
	// the purge/restore jobs read).
	items, err := o.database.ListTrashItems(o.collabID, int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	var trashID int64
	var trashPath string
	for _, item := range items {
		if item.OriginalPath == "obsoleto.txt" {
			trashID = item.ID
			trashPath = item.TrashPath
		}
	}
	if trashID == 0 {
		t.Fatalf("no live trash entry for obsoleto.txt in collaborator scope: %+v", items)
	}

	// RestoreFromTrash returns the bytes to their original path.
	trashRel, err := filepath.Rel(localDir, trashPath)
	if err != nil {
		t.Fatal(err)
	}
	restoredRel, err := sync.RestoreFromTrash(localDir, filepath.ToSlash(trashRel), "obsoleto.txt")
	if err != nil {
		t.Fatalf("RestoreFromTrash: %v", err)
	}
	if restoredRel != "obsoleto.txt" {
		t.Fatalf("restored to %q, want obsoleto.txt", restoredRel)
	}
	if err := o.database.MarkTrashItemRestored(trashID); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(localDir, "obsoleto.txt"))
	if err != nil || string(got) != "contenido" {
		t.Fatalf("restored file = %q (%v), want the original bytes", got, err)
	}
}

// TestDeferredOrder_SignedInviteDeliveredInPull: an authority-signed invite
// parked in the custodian is delivered verbatim in the recipient's pull. The
// custodian serves the opaque signed order; it mints no credential (no new
// user appears) and the token still verifies against the authority key.
func TestDeferredOrder_SignedInviteDeliveredInPull(t *testing.T) {
	s := bootReadinessServer(t)
	d := s.database

	owner, err := d.CreateUser("mirror_order_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("mirror-order", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const recipientUser = "did_ed25519_mirror_recipient"
	const recipientDID = "did:ed25519:mirror_recipient"
	recipient, err := d.CreateUser(recipientUser, "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, recipient.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	globalID, err := d.GlobalIDForProject(proj.ID)
	if err != nil || globalID == "" {
		t.Fatalf("global id for project: %q (%v)", globalID, err)
	}
	token, err := crypto.CreateInvitationToken(identity.UserID, recipientDID, int(proj.ID), "mirror-order", "rw", "/", 1, identity.PrivateKey, globalID)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{"token": token})
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := d.EnqueueInboxReceived(proj.ID, recipientUser, "project_invite", string(payload), expires); err != nil {
		t.Fatal(err)
	}

	var usersBefore int
	if err := d.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&usersBefore); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+strconv.FormatInt(proj.ID, 10)+`}`))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(recipientUser, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	var out struct {
		DeferredInbox []struct {
			Kind    string `json:"kind"`
			Payload string `json:"payload"`
		} `json:"deferred_inbox"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range out.DeferredInbox {
		if e.Kind != "project_invite" {
			continue
		}
		found = true
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(e.Payload), &fields); err != nil {
			t.Fatalf("decode delivered payload: %v", err)
		}
		delivered, _ := fields["token"].(string)
		if delivered != token {
			t.Fatal("custodian altered the signed order in transit")
		}
		claims, err := crypto.VerifyJWT(delivered, identity.PublicKey)
		if err != nil {
			t.Fatalf("delivered order does not verify against the authority key: %v", err)
		}
		if claims.ProjectID != int(proj.ID) || claims.GlobalProjectID != globalID {
			t.Fatalf("delivered claims = project %d global %q, want %d/%q", claims.ProjectID, claims.GlobalProjectID, proj.ID, globalID)
		}
	}
	if !found {
		t.Fatalf("pull did not deliver the parked signed invite: %s", rec.Body.String())
	}

	var usersAfter int
	if err := d.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&usersAfter); err != nil {
		t.Fatal(err)
	}
	if usersAfter != usersBefore {
		t.Fatalf("custodian minted credentials while serving a deferred order: users %d -> %d", usersBefore, usersAfter)
	}
}
