package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/sync"
)

// TestHostedPushQueuesAuthorityForward locks the E2E step-11 gap: a push
// received by a custodio must also produce a to_authority bridge row, otherwise
// the forwarder sees items=0 forever and the owner never receives the change.
func TestHostedPushQueuesAuthorityForward(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	user, err := d.CreateUser("hosted_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localPath := t.TempDir()
	// Hosted projects live only in remote_projects: no local projects row.
	if err := d.AddRemoteProject("http://192.168.1.44:9595", "Proyecto", 1, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localPath); err != nil {
		t.Fatal(err)
	}
	// D-05 (INV-16): `remote_projects` is NOT a grant. The hosted push caller
	// must hold an `rw` `project_members` grant (or `approved`
	// `remote_project_members`) or the membership gate rejects it.
	if err := d.AddProjectMember(1, user.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(localPath), Database: d}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", "1")
	mw.WriteField("instance_id", "instCollab")
	mw.WriteField("instance_name", "Colaborador")
	ops := []sync.Op{{Type: "upload", Path: "clip.txt", Size: 5}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", sync.Manifest{"clip.txt": {Hash: "abc", Size: 5}}.Marshal())
	part, _ := mw.CreateFormFile("clip.txt", "clip.txt")
	part.Write([]byte("hola!"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, user.ID))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push status = %d (body: %s)", rec.Code, rec.Body.String())
	}

	if _, err := os.Stat(filepath.Join(localPath, "clip.txt")); !os.IsNotExist(err) {
		t.Fatalf("hosted push must not apply directly to the canonical tree: %v", err)
	}

	items := d.GetDueBridge()
	if len(items) == 0 {
		t.Fatal("hosted push did not enqueue a to_authority bridge row")
	}
	found := false
	for _, item := range items {
		if item.ProjectID == 1 && item.Direction == "to_authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no to_authority item for project 1: %+v", items)
	}
	_ = strconv.FormatInt(user.ID, 10) // keep the explicit id reference for clarity
}
