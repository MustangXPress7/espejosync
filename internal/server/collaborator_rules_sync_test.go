package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

func TestPushRejectedByCollaboratorRule(t *testing.T) {
	srv := bootReadinessServer(t)

	owner, err := srv.database.CreateUser("owner_rules", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("collab_rules", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("p_rules", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetCollaboratorRule(project.ID, collab.ID, db.CollaboratorRuleDenyExt, ".prproj"); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{Database: srv.database, StorageRoot: t.TempDir(), TempDir: t.TempDir()}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: "edit.prproj", Size: 10}})
	_ = mw.WriteField("ops", string(ops))
	_ = mw.WriteField("manifest", sync.Manifest{"edit.prproj": {Hash: "h", Size: 10, MTime: 1}}.Marshal())
	part, _ := mw.CreateFormFile("edit.prproj", "edit.prproj")
	_, _ = part.Write([]byte("0123456789"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, collab.ID))
	rec := httptest.NewRecorder()
	h.handlePush(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["error"] == "" || !bytes.Contains(rec.Body.Bytes(), []byte("restringida")) {
		t.Fatalf("expected readable restriction reason, got: %s", rec.Body.String())
	}

	// No change should have been created (stays draft on client side).
	var count int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND source = 'pending_changes'`, project.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected no parked changes, got %d", count)
	}
}
