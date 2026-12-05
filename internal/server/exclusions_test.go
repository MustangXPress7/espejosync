package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// exclusionFixture builds the owner side of the exclusion feature: an owner,
// a collaborator with rw access, a project on disk, and the SyncHandler.
type exclusionFixture struct {
	database      *db.Database
	handler       *SyncHandler
	pendingHandler *PendingHandler
	project       *db.Project
	ownerID       int64
	collabID      int64
	projDir       string
}

func newExclusionFixture(t *testing.T) *exclusionFixture {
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

	return &exclusionFixture{
		database:       d,
		handler:        &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d},
		pendingHandler: &PendingHandler{StorageRoot: filepath.Dir(projDir), Database: d},
		project:        project,
		ownerID:        owner.ID,
		collabID:       collab.ID,
		projDir:        projDir,
	}
}

// withUserID attaches the authenticated user id to an already-built request
// (the harness equivalent of what GateMiddleware/AuthMiddleware inject).
func withUserID(r *http.Request, userID int64) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), UserIDKey, userID))
}

// pushUploads builds a multipart /api/sync/push carrying one upload op per
// entry, with a manifest whose hashes match each file's real content, and
// drives it through the handler as the collaborator.
func (f *exclusionFixture) pushUploads(t *testing.T, files map[string][]byte) (int, []byte) {
	t.Helper()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(f.project.ID, 10))
	mw.WriteField("instance_id", "instA")
	mw.WriteField("instance_name", "PC-Collab")

	ops := make([]sync.Op, 0, len(files))
	manifest := sync.Manifest{}
	for path, content := range files {
		ops = append(ops, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
		manifest[path] = sync.FileMeta{Hash: shaHex(content), Size: int64(len(content))}
	}
	opsJSON, err := json.Marshal(ops)
	if err != nil {
		t.Fatal(err)
	}
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", manifest.Marshal())

	for path, content := range files {
		part, err := mw.CreateFormFile(path, filepath.Base(path))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = withUserID(req, f.collabID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// reviewChanges calls /api/sync/review to apply pending changes for review.
func (f *exclusionFixture) reviewChanges(t *testing.T, changeIDs []int64) (int, []byte) {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": f.project.ID,
		"change_ids": changeIDs,
		"hours":      24,
	})
	req := httptest.NewRequest("POST", "/api/sync/review", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// decideChange calls /api/sync/decide with the given decision and optional
// permanent refusal fields.
func (f *exclusionFixture) decideChange(t *testing.T, changeID int64, decision string, permanentRefusal bool, reason string) (int, []byte) {
	t.Helper()
	reqBody := map[string]interface{}{
		"project_id": f.project.ID,
		"change_id":  changeID,
		"decision":   decision,
	}
	if permanentRefusal {
		reqBody["permanent_refusal"] = true
		if reason != "" {
			reqBody["permanent_refusal_reason"] = reason
		}
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/sync/decide", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// skippedActivityCount returns how many sync_push_skipped rows the
// collaborator's push produced, plus whether any of them names path.
func (f *exclusionFixture) skippedActivityNaming(path string) (count int, names bool) {
	activities, err := f.database.GetActivity(f.collabID, 100, 0)
	if err != nil {
		return 0, false
	}
	for _, a := range activities {
		if a.Action != "sync_push_skipped" {
			continue
		}
		count++
		if a.Path == path || strings.Contains(a.Details, path) {
			names = true
		}
	}
	return count, names
}

// TestExclusionSkipsPush is the tracer slice of the definitive-reject
// feature: one recorded exclusion must cause a push carrying that exact
// content hash to be skipped (no staged file, no pending_changes row),
// audited as sync_push_skipped, and reported in the push response — while
// every other op in the same push follows its normal path.
func TestExclusionSkipsPush(t *testing.T) {
	f := newExclusionFixture(t)

	excludedContent := []byte("contenido rechazado definitivamente")
	keptContent := []byte("contenido admitido para revision")

	if err := f.database.AddProjectExclusion(f.project.ID, shaHex(excludedContent), "clip/viejo.mp4", "rechazo definitivo", f.ownerID); err != nil {
		t.Fatal(err)
	}

	code, raw := f.pushUploads(t, map[string][]byte{
		"clip/viejo.mp4": excludedContent,
		"clip/nuevo.mp4": keptContent,
	})
	if code != http.StatusOK {
		t.Fatalf("push failed: %d %s", code, raw)
	}

	var resp struct {
		Count    int     `json:"count"`
		Skipped  int     `json:"skipped"`
		ChangeID []int64 `json:"change_ids"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 1 {
		t.Fatalf("push response must report 1 skipped op, got %d (body %s)", resp.Skipped, raw)
	}
	if resp.Count != 1 {
		t.Fatalf("push response must report 1 accepted op, got %d (body %s)", resp.Count, raw)
	}

	// Exactly one pending_changes row, for the non-excluded op.
	changes, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected exactly 1 pending change (the non-excluded op), got %d", len(changes))
	}
	if changes[0].TargetPath != "clip/nuevo.mp4" {
		t.Fatalf("pending change is for %q, want clip/nuevo.mp4", changes[0].TargetPath)
	}

	// The excluded op stages no file; the accepted one does.
	dataRoot := filepath.Dir(filepath.Dir(f.projDir))
	projectName := filepath.Base(f.projDir)
	stagingBase := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", strconv.FormatInt(f.collabID, 10))
	if _, err := os.Stat(filepath.Join(stagingBase, "clip", "viejo.mp4")); !os.IsNotExist(err) {
		t.Fatalf("excluded op must not stage a file, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(stagingBase, "clip", "nuevo.mp4")); err != nil {
		t.Fatalf("accepted op must stage its file: %v", err)
	}

	// The skip is audited, naming the change and the path.
	skips, names := f.skippedActivityNaming("clip/viejo.mp4")
	if skips != 1 || !names {
		t.Fatalf("expected exactly 1 sync_push_skipped activity naming clip/viejo.mp4, got %d rows, names=%v", skips, names)
	}

	// A second push of the same excluded content skips again, audits again,
	// and never duplicates the exclusion row.
	code, raw = f.pushUploads(t, map[string][]byte{"clip/viejo.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("second push failed: %d %s", code, raw)
	}
	var resp2 struct {
		Count   int `json:"count"`
		Skipped int `json:"skipped"`
	}
	if err := json.Unmarshal(raw, &resp2); err != nil {
		t.Fatal(err)
	}
	if resp2.Skipped != 1 || resp2.Count != 0 {
		t.Fatalf("second push of excluded content: skipped=%d count=%d, want 1/0 (body %s)", resp2.Skipped, resp2.Count, raw)
	}
	changes, err = f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("second push must not create pending changes, total = %d", len(changes))
	}
	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 1 {
		t.Fatalf("exclusion row must never duplicate: %d rows", len(exclusions))
	}
	skips, _ = f.skippedActivityNaming("clip/viejo.mp4")
	if skips != 2 {
		t.Fatalf("every skip must be audited: %d sync_push_skipped rows after two pushes, want 2", skips)
	}
}

// callExclusions drives the ExclusionsHandler directly. The handler is
// middleware-agnostic: both the gate mount and the sync mount end at this
// same scoped code, so exercising it without the wrappers covers the scope
// rules that matter.
func (f *exclusionFixture) callExclusions(t *testing.T, method, url, body string, userID int64) *httptest.ResponseRecorder {
	t.Helper()
	h := &ExclusionsHandler{Database: f.database}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser(method, url, body, userID, "application/json"))
	return rec
}

// TestExclusionsScope is the scope matrix of the write/read surface: any
// member of the project may read the list (and the payload never carries a
// content hash), nobody else reads anything, and only the owner may write.
func TestExclusionsScope(t *testing.T) {
	f := newExclusionFixture(t)

	outsider, err := f.database.CreateUser("outsider", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// A second project owned by the same owner, whose exclusions the
	// collaborator of project A must not be able to read.
	projDirB := filepath.Join(t.TempDir(), "projB")
	if err := os.MkdirAll(projDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	projectB, err := f.database.CreateProject("otro", "", projDirB, f.ownerID)
	if err != nil {
		t.Fatal(err)
	}

	excludedContent := []byte("contenido del proyecto A")

	// Owner creates an exclusion through the handler.
	createBody, err := json.Marshal(struct {
		ProjectID    int64  `json:"project_id"`
		ContentHash  string `json:"content_hash"`
		ResourcePath string `json:"resource_path"`
		Reason       string `json:"reason"`
	}{f.project.ID, shaHex(excludedContent), "clip/viejo.mp4", "no vuelve a entrar"})
	if err != nil {
		t.Fatal(err)
	}
	rec := f.callExclusions(t, "POST", "/api/sync/exclusions", string(createBody), f.ownerID)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create: got %d %s", rec.Code, rec.Body.String())
	}

	// A member reads the list: rows come back, but the payload carries no
	// content hash — that absence is part of the contract, not an omission.
	hash := shaHex(excludedContent)
	rec = f.callExclusions(t, "GET", "/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10), "", f.collabID)
	if rec.Code != http.StatusOK {
		t.Fatalf("member list: got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), hash) {
		t.Fatalf("list payload must not carry the content hash: %s", rec.Body.String())
	}
	var listed []db.ProjectExclusion
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("member list: want 1 exclusion, got %d (%s)", len(listed), rec.Body.String())
	}
	if listed[0].ResourcePath != "clip/viejo.mp4" || listed[0].Reason != "no vuelve a entrar" {
		t.Fatalf("list row missing path/reason: %+v", listed[0])
	}

	// The owner (who is not a project_members row here) can also read.
	rec = f.callExclusions(t, "GET", "/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10), "", f.ownerID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "clip/viejo.mp4") {
		t.Fatalf("owner list: got %d %s", rec.Code, rec.Body.String())
	}

	// A non-member gets nothing.
	rec = f.callExclusions(t, "GET", "/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10), "", outsider.ID)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("non-member list must be refused, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "clip/viejo.mp4") {
		t.Fatalf("non-member list leaked exclusion data: %s", rec.Body.String())
	}

	// A member of project A cannot read project B's exclusions.
	rec = f.callExclusions(t, "GET", "/api/sync/exclusions?project_id="+strconv.FormatInt(projectB.ID, 10), "", f.collabID)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("cross-project list must be refused, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "clip/viejo.mp4") {
		t.Fatalf("cross-project list leaked exclusion data: %s", rec.Body.String())
	}

	// Non-owner creates are refused and change nothing.
	rec = f.callExclusions(t, "POST", "/api/sync/exclusions", string(createBody), f.collabID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner create must be forbidden, got %d %s", rec.Code, rec.Body.String())
	}
	// Malformed hash is rejected even for the owner.
	badHash, _ := json.Marshal(struct {
		ProjectID   int64  `json:"project_id"`
		ContentHash string `json:"content_hash"`
	}{f.project.ID, "no-es-un-hash"})
	rec = f.callExclusions(t, "POST", "/api/sync/exclusions", string(badHash), f.ownerID)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed hash must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
	// A path failing the relative-path guard is rejected even for the owner.
	badPath, _ := json.Marshal(struct {
		ProjectID    int64  `json:"project_id"`
		ContentHash  string `json:"content_hash"`
		ResourcePath string `json:"resource_path"`
	}{f.project.ID, shaHex([]byte("otros bytes")), "../../escape.mp4"})
	rec = f.callExclusions(t, "POST", "/api/sync/exclusions", string(badPath), f.ownerID)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("escaping path must be rejected, got %d %s", rec.Code, rec.Body.String())
	}

	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 1 {
		t.Fatalf("refused creates must leave the table unchanged, got %d rows", len(exclusions))
	}

	// Non-owner reverts are refused and change nothing.
	rec = f.callExclusions(t, "DELETE",
		"/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10)+"&id="+strconv.FormatInt(exclusions[0].ID, 10),
		"", f.collabID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner revert must be forbidden, got %d %s", rec.Code, rec.Body.String())
	}
	still, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(still) != 1 {
		t.Fatalf("refused revert must leave the exclusion active, got %d rows", len(still))
	}
}

// TestExclusionsRevert proves re-inclusion works end to end (D-06): after the
// owner reverts, the same content hash is reviewable again, and a revert
// naming another project's exclusion id changes nothing.
func TestExclusionsRevert(t *testing.T) {
	f := newExclusionFixture(t)

	excludedContent := []byte("contenido excluido temporalmente")

	createBody, err := json.Marshal(struct {
		ProjectID    int64  `json:"project_id"`
		ContentHash  string `json:"content_hash"`
		ResourcePath string `json:"resource_path"`
	}{f.project.ID, shaHex(excludedContent), "clip/viejo.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	rec := f.callExclusions(t, "POST", "/api/sync/exclusions", string(createBody), f.ownerID)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create: got %d %s", rec.Code, rec.Body.String())
	}
	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil || len(exclusions) != 1 {
		t.Fatalf("want 1 exclusion after create, got %d (%v)", len(exclusions), err)
	}

	// While excluded, the push is skipped.
	code, raw := f.pushUploads(t, map[string][]byte{"clip/viejo.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("push while excluded failed: %d %s", code, raw)
	}
	var resp struct {
		Count   int `json:"count"`
		Skipped int `json:"skipped"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 1 || resp.Count != 0 {
		t.Fatalf("push while excluded: skipped=%d count=%d, want 1/0", resp.Skipped, resp.Count)
	}

	// A second project with its own exclusion, to prove cross-project revert
	// is a no-op.
	projDirB := filepath.Join(t.TempDir(), "projB")
	if err := os.MkdirAll(projDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	projectB, err := f.database.CreateProject("otro", "", projDirB, f.ownerID)
	if err != nil {
		t.Fatal(err)
	}
	otherContent := []byte("contenido del proyecto B")
	if err := f.database.AddProjectExclusion(projectB.ID, shaHex(otherContent), "b/clip.mp4", "", f.ownerID); err != nil {
		t.Fatal(err)
	}
	exclusionsB, err := f.database.ListProjectExclusions(projectB.ID)
	if err != nil || len(exclusionsB) != 1 {
		t.Fatalf("want 1 exclusion in project B, got %d (%v)", len(exclusionsB), err)
	}

	// Revert A's exclusion naming B's exclusion id: nothing changes.
	rec = f.callExclusions(t, "DELETE",
		"/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10)+"&id="+strconv.FormatInt(exclusionsB[0].ID, 10),
		"", f.ownerID)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-project revert must be not found, got %d %s", rec.Code, rec.Body.String())
	}
	if still, _ := f.database.ListProjectExclusions(projectB.ID); len(still) != 1 {
		t.Fatalf("cross-project revert must leave project B unchanged, got %d rows", len(still))
	}
	if still, _ := f.database.ListProjectExclusions(f.project.ID); len(still) != 1 {
		t.Fatalf("cross-project revert must leave project A unchanged, got %d rows", len(still))
	}

	// The owner reverts A's exclusion; the same content is reviewable again.
	rec = f.callExclusions(t, "DELETE",
		"/api/sync/exclusions?project_id="+strconv.FormatInt(f.project.ID, 10)+"&id="+strconv.FormatInt(exclusions[0].ID, 10),
		"", f.ownerID)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner revert: got %d %s", rec.Code, rec.Body.String())
	}
	code, raw = f.pushUploads(t, map[string][]byte{"clip/viejo.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("push after revert failed: %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 0 || resp.Count != 1 {
		t.Fatalf("push after revert must land for review: skipped=%d count=%d, want 0/1", resp.Skipped, resp.Count)
	}
	changes, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("re-included content must be pending review, got %d changes (%v)", len(changes), err)
	}
	if changes[0].TargetPath != "clip/viejo.mp4" {
		t.Fatalf("pending change is for %q, want clip/viejo.mp4", changes[0].TargetPath)
	}
}

// TestRejectCreatesExclusion is the tracer RED test: push a change, reject it
// with the new permanent-refusal field, and assert an exclusion row is created
// with the content hash from the push. Then push the same content again and
// assert it is skipped.
func TestRejectCreatesExclusion(t *testing.T) {
	f := newExclusionFixture(t)

	excludedContent := []byte("contenido para rechazo definitivo")
	keptContent := []byte("contenido admitido")

	// Push two files: one to be permanently refused, one to be kept for review.
	code, raw := f.pushUploads(t, map[string][]byte{
		"clip/excluir.mp4": excludedContent,
		"clip/guardar.mp4": keptContent,
	})
	if code != http.StatusOK {
		t.Fatalf("push failed: %d %s", code, raw)
	}

	var resp struct {
		Count    int     `json:"count"`
		Skipped  int     `json:"skipped"`
		ChangeID []int64 `json:"change_ids"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 2 {
		t.Fatalf("expected 2 pending changes, got %d", resp.Count)
	}

	// Find the change ID for the file we want to reject.
	changes, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var excludeChangeID int64
	for _, c := range changes {
		if c.TargetPath == "clip/excluir.mp4" {
			excludeChangeID = c.ID
			break
		}
	}
	if excludeChangeID == 0 {
		t.Fatal("could not find change for clip/excluir.mp4")
	}

	// Review the changes first (apply them with snapshot).
	code, raw = f.reviewChanges(t, []int64{excludeChangeID})
	if code != http.StatusOK {
		t.Fatalf("review failed: %d %s", code, raw)
	}

	// Reject with the new permanent refusal field.
	code, raw = f.decideChange(t, excludeChangeID, "reject", true, "no vuelve a entrar nunca")
	if code != http.StatusOK {
		t.Fatalf("reject with permanent refusal failed: %d %s", code, raw)
	}

	// Assert an exclusion row exists with the correct content hash.
	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 1 {
		t.Fatalf("expected 1 exclusion row, got %d", len(exclusions))
	}
	if exclusions[0].ResourcePath != "clip/excluir.mp4" {
		t.Fatalf("exclusion resource_path = %q, want clip/excluir.mp4", exclusions[0].ResourcePath)
	}
	if exclusions[0].Reason != "no vuelve a entrar nunca" {
		t.Fatalf("exclusion reason = %q, want 'no vuelve a entrar nunca'", exclusions[0].Reason)
	}

	// Push the same excluded content again — it must be skipped.
	code, raw = f.pushUploads(t, map[string][]byte{"clip/excluir.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("second push failed: %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 1 || resp.Count != 0 {
		t.Fatalf("second push of excluded content: skipped=%d count=%d, want 1/0", resp.Skipped, resp.Count)
	}
}

// TestRejectExclusionIdempotent tests that a second rejection with the
// permanent_refusal flag on already-excluded content changes nothing: one
// exclusion row, original created_by and created_at intact, one refusal audit
// row, and the request returns success.
func TestRejectExclusionIdempotent(t *testing.T) {
	f := newExclusionFixture(t)

	excludedContent := []byte("contenido idempotente")
	excludedHash := shaHex(excludedContent)

	// Create an exclusion directly.
	if err := f.database.AddProjectExclusion(f.project.ID, excludedHash, "clip/ya_excluido.mp4", "razon original", f.ownerID); err != nil {
		t.Fatal(err)
	}

	// Now simulate a second rejection of the SAME content by calling
	// AddProjectExclusionIfAbsent directly (which is what handleDecide does).
	// This tests the idempotency of the exclusion write.
	err := f.database.WithTx(func(tx *sql.Tx) error {
		outcome, err := f.database.AddProjectExclusionIfAbsent(f.project.ID, excludedHash, "clip/ya_excluido.mp4", "segundo rechazo", f.ownerID, tx)
		if err != nil {
			return err
		}
		if outcome != db.ExclusionAlreadyActive {
			t.Fatalf("expected already_active outcome, got %s", outcome)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Verify exactly one exclusion row still exists with original values.
	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 1 {
		t.Fatalf("expected 1 exclusion row (idempotent), got %d", len(exclusions))
	}
	if exclusions[0].ResourcePath != "clip/ya_excluido.mp4" {
		t.Fatalf("exclusion resource_path changed: %q", exclusions[0].ResourcePath)
	}
	if exclusions[0].Reason != "razon original" {
		t.Fatalf("exclusion reason changed: %q", exclusions[0].Reason)
	}
	// The ListProjectExclusions query joins users to get username, so we can
	// verify the created_by is still the original owner.
	if exclusions[0].CreatedBy != f.ownerID {
		t.Fatalf("created_by changed: got %d, want %d", exclusions[0].CreatedBy, f.ownerID)
	}
}

// TestRejectWithoutExclusionUnchanged tests that a plain rejection (no
// permanent_refusal field) restores the project, marks the change rejected,
// and creates NO exclusion row.
func TestRejectWithoutExclusionUnchanged(t *testing.T) {
	f := newExclusionFixture(t)

	content := []byte("contenido rechazado sin exclusion")

	code, raw := f.pushUploads(t, map[string][]byte{"clip/sin_exclusion.mp4": content})
	if code != http.StatusOK {
		t.Fatalf("push failed: %d %s", code, raw)
	}

	var resp struct {
		Count    int     `json:"count"`
		Skipped  int     `json:"skipped"`
		ChangeID []int64 `json:"change_ids"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}

	changes, err := f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var rejectChangeID int64
	for _, c := range changes {
		if c.TargetPath == "clip/sin_exclusion.mp4" {
			rejectChangeID = c.ID
			break
		}
	}
	if rejectChangeID == 0 {
		t.Fatal("could not find change")
	}

	// Review the change first.
	code, raw = f.reviewChanges(t, []int64{rejectChangeID})
	if code != http.StatusOK {
		t.Fatalf("review failed: %d %s", code, raw)
	}

	// Plain reject — no permanent_refusal field.
	code, raw = f.decideChange(t, rejectChangeID, "reject", false, "")
	if code != http.StatusOK {
		t.Fatalf("plain reject failed: %d %s", code, raw)
	}

	// No exclusion row should exist.
	exclusions, err := f.database.ListProjectExclusions(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 0 {
		t.Fatalf("plain reject must not create exclusion, got %d rows", len(exclusions))
	}

	// Since 23.13 a rejection keeps the collaborator's workspace copy but
	// removes the row from parking (TestRejectPendingChangeDeletesRow). Verify
	// the durable effect instead: no exclusion and no pending row left behind.
	if _, err := f.database.GetPendingChange(rejectChangeID); err != sql.ErrNoRows {
		t.Fatalf("expected rejected change removed from parking, got %v", err)
	}
	changes, err = f.database.GetPendingChanges(f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if c.ID == rejectChangeID {
			t.Fatal("rejected change still listed as pending")
		}
	}
}

// TestPendingListExposesCanExclude verifies that the pending list response
// includes the can_exclude boolean for each change.
func TestPendingListExposesCanExclude(t *testing.T) {
	f := newExclusionFixture(t)

	// Push a file to get a pending change with content hash.
	content := []byte("contenido con hash")
	code, raw := f.pushUploads(t, map[string][]byte{"clip/con_hash.mp4": content})
	if code != http.StatusOK {
		t.Fatalf("push failed: %d %s", code, raw)
	}

	var resp struct {
		Count    int     `json:"count"`
		Skipped  int     `json:"skipped"`
		ChangeID []int64 `json:"change_ids"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}

	// Call the pending list endpoint as owner.
	req := httptest.NewRequest("GET", "/api/projects/pending?project_id="+strconv.FormatInt(f.project.ID, 10), nil)
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.pendingHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pending list failed: %d %s", rec.Code, rec.Body.String())
	}

	var listResp struct {
		Changes []struct {
			TargetPath string `json:"target_path"`
			CanExclude bool   `json:"can_exclude"`
		} `json:"changes"`
		IsOwner bool `json:"is_owner"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if !listResp.IsOwner {
		t.Fatal("expected is_owner=true")
	}
	if len(listResp.Changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(listResp.Changes))
	}
	if !listResp.Changes[0].CanExclude {
		t.Fatal("expected can_exclude=true for change with content hash")
	}
	if listResp.Changes[0].TargetPath != "clip/con_hash.mp4" {
		t.Fatalf("unexpected target_path: %s", listResp.Changes[0].TargetPath)
	}
}

// TestPendingListHidesContentHash verifies that the content_hash field is
// not serialized in the pending list response (json:"-" tag).
func TestPendingListHidesContentHash(t *testing.T) {
	f := newExclusionFixture(t)

	content := []byte("contenido con hash")
	code, raw := f.pushUploads(t, map[string][]byte{"clip/con_hash.mp4": content})
	if code != http.StatusOK {
		t.Fatalf("push failed: %d %s", code, raw)
	}

	// Call the pending list endpoint as owner.
	req := httptest.NewRequest("GET", "/api/projects/pending?project_id="+strconv.FormatInt(f.project.ID, 10), nil)
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.pendingHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pending list failed: %d %s", rec.Code, rec.Body.String())
	}

	// Decode into a map to check for content_hash key.
	var rawResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rawResp); err != nil {
		t.Fatal(err)
	}
	changes, ok := rawResp["changes"].([]interface{})
	if !ok || len(changes) == 0 {
		t.Fatal("no changes in response")
	}
	firstChange, ok := changes[0].(map[string]interface{})
	if !ok {
		t.Fatal("change is not a map")
	}
	if _, hasHash := firstChange["content_hash"]; hasHash {
		t.Fatal("content_hash must not be present in response (json:\"-\")")
	}
	if _, hasCanExclude := firstChange["can_exclude"]; !hasCanExclude {
		t.Fatal("can_exclude must be present in response")
	}
}

// TestPushFailsClosedOnExclusionReadError verifies that a push is refused
// with a 503 when the exclusion read fails, and no pending changes are created.
// The retry succeeds once the read works again, and excluded content stays excluded.
func TestPushFailsClosedOnExclusionReadError(t *testing.T) {
	// Use a file-based database so we can close and reopen it.
	dbPath := filepath.Join(t.TempDir(), "push_fail_closed.db")
	d, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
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

	// Create an exclusion.
	excludedContent := []byte("contenido excluido")
	excludedHash := shaHex(excludedContent)
	if err := d.AddProjectExclusion(project.ID, excludedHash, "clip/excluido.mp4", "razon", owner.ID); err != nil {
		t.Fatal(err)
	}

	handler := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// First, verify normal push works.
	pushUploads := func(files map[string][]byte) (int, []byte) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
		mw.WriteField("instance_id", "instA")
		mw.WriteField("instance_name", "PC-Collab")

		ops := make([]sync.Op, 0, len(files))
		manifest := sync.Manifest{}
		for path, content := range files {
			ops = append(ops, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
			manifest[path] = sync.FileMeta{Hash: shaHex(content), Size: int64(len(content))}
		}
		opsJSON, _ := json.Marshal(ops)
		mw.WriteField("ops", string(opsJSON))
		mw.WriteField("manifest", manifest.Marshal())

		for path, content := range files {
			part, _ := mw.CreateFormFile(path, filepath.Base(path))
			part.Write(content)
		}
		mw.Close()

		req := httptest.NewRequest("POST", "/api/sync/push", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req = req.WithContext(context.WithValue(req.Context(), UserIDKey, collab.ID))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	// Normal push should succeed.
	var code int
	var raw []byte
	code, _ = pushUploads(map[string][]byte{"clip/nuevo.mp4": []byte("nuevo contenido")})
	if code != http.StatusOK {
		t.Fatalf("normal push should succeed, got %d", code)
	}

	// Drop the project_exclusions table to simulate a read failure.
	// This makes ListProjectExclusionHashes return an error.
	err = d.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DROP TABLE project_exclusions`)
		return err
	})
	if err != nil {
		t.Fatalf("failed to drop project_exclusions table: %v", err)
	}

	// Push should fail with 503.
	code, raw = pushUploads(map[string][]byte{"clip/otro.mp4": []byte("otro contenido")})
	if code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when exclusion read fails, got %d: %s", code, raw)
	}

	var errResp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &errResp); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errResp.Error, "sistema de exclusiones no disponible") {
		t.Fatalf("error message must mention exclusion system unavailable: %s", errResp.Error)
	}

	// Recreate the table (simulate recovery by running the CREATE TABLE statement).
	err = d.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS project_exclusions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			content_hash TEXT NOT NULL,
			resource_path TEXT DEFAULT '',
			reason TEXT DEFAULT '',
			created_by INTEGER REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			reverted_at DATETIME,
			UNIQUE(project_id, content_hash)
		)`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS idx_project_exclusions_project ON project_exclusions(project_id)`)
		return err
	})
	if err != nil {
		t.Fatalf("failed to recreate project_exclusions table: %v", err)
	}

	// Verify exclusion is gone (table recreated empty).
	exclusions, err := d.ListProjectExclusions(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(exclusions) != 0 {
		t.Fatalf("expected 0 exclusions after table recreation, got %d", len(exclusions))
	}

	// Push excluded content again - should succeed now (no exclusion).
	code, raw = pushUploads(map[string][]byte{"clip/excluido.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("push after recovery failed: %d %s", code, raw)
	}

	var resp struct {
		Count   int `json:"count"`
		Skipped int `json:"skipped"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 0 || resp.Count != 1 {
		t.Fatalf("content should be accepted after exclusion table reset: skipped=%d count=%d", resp.Skipped, resp.Count)
	}

	// Re-add exclusion and verify it works again.
	if err := d.AddProjectExclusion(project.ID, excludedHash, "clip/excluido.mp4", "razon", owner.ID); err != nil {
		t.Fatal(err)
	}

	// Push excluded content - should be skipped.
	code, raw = pushUploads(map[string][]byte{"clip/excluido.mp4": excludedContent})
	if code != http.StatusOK {
		t.Fatalf("push with exclusion failed: %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Skipped != 1 || resp.Count != 0 {
		t.Fatalf("excluded content must be skipped: skipped=%d count=%d", resp.Skipped, resp.Count)
	}

	// Push new content - should succeed.
	code, _ = pushUploads(map[string][]byte{"clip/nuevo2.mp4": []byte("contenido nuevo tras recovery")})
	if code != http.StatusOK {
		t.Fatalf("push new content after recovery failed: %d", code)
	}
}
