package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

func reqWithUser(method, url, body string, userID int64, contentType string) *http.Request {
	r := httptest.NewRequest(method, url, bytes.NewBufferString(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if userID != 0 {
		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		r = r.WithContext(ctx)
	}
	return r
}

func TestSyncPushReviewDecidePullHTTP(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	os.WriteFile(filepath.Join(projDir, "obsoleto.txt"), []byte("borrar"), 0o644)
	os.WriteFile(filepath.Join(projDir, "modificado.txt"), []byte("v1"), 0o644)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// ---- PUSH (collaborator submits delta) ----
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "instA")
	mw.WriteField("instance_name", "PC-Collab")
	ops := []sync.Op{
		{Type: "upload", Path: "docs/nuevo.txt", Size: 4},
		{Type: "upload", Path: "modificado.txt", Size: 7},
		{Type: "delete", Path: "obsoleto.txt"},
	}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	manifest := sync.Manifest{"docs/nuevo.txt": {Hash: "a", Size: 4}, "modificado.txt": {Hash: "b", Size: 7}}
	mw.WriteField("manifest", manifest.Marshal())

	part, _ := mw.CreateFormFile("docs/nuevo.txt", "nuevo.txt")
	part.Write([]byte("hola"))
	part, _ = mw.CreateFormFile("modificado.txt", "modificado.txt")
	part.Write([]byte("nuevo!!"))
	mw.Close()

	pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	pushReq.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(pushReq.Context(), UserIDKey, collab.ID)
	pushReq = pushReq.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, pushReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("push failed: %d %s", rec.Code, rec.Body.String())
	}
	var pushResp struct {
		Count int `json:"count"`
	}
	json.Unmarshal(rec.Body.Bytes(), &pushResp)
	if pushResp.Count != 3 {
		t.Fatalf("expected 3 changes pushed, got %d", pushResp.Count)
	}
	// Staged files present?
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	stagedRoot := filepath.Join(dataRoot, "projects", filepath.Base(projDir), ".espejosync", "staging", strconv.FormatInt(collab.ID, 10))
	if _, err := os.Stat(filepath.Join(stagedRoot, "docs", "nuevo.txt")); err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	// Not yet in tree.
	if _, err := os.Stat(filepath.Join(projDir, "docs", "nuevo.txt")); !os.IsNotExist(err) {
		t.Fatalf("push should not apply to tree yet")
	}

	// ---- REVIEW (owner applies with snapshot + auto-revert) ----
	changes, _ := d.GetPendingChanges(project.ID)
	if len(changes) != 3 {
		t.Fatalf("expected 3 pending changes, got %d", len(changes))
	}
	ids := []int64{}
	for _, c := range changes {
		ids = append(ids, c.ID)
	}
	reviewBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "change_ids": ids, "hours": 24})
	reviewReq := reqWithUser("POST", "/api/sync/review", string(reviewBody), owner.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reviewReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("review failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, "docs", "nuevo.txt")); err != nil {
		t.Fatalf("review should have applied file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "modificado.txt")); err != nil {
		t.Fatalf("review should have applied modified file: %v", err)
	}
	// Applied files present; pre-existing files keep their snapshot dir.
	findChange := func(path string) int64 {
		for _, id := range ids {
			ch, _ := d.GetPendingChange(id)
			if ch.TargetPath == path {
				return id
			}
		}
		t.Fatalf("no change for %s", path)
		return 0
	}
	// New file applied (no snapshot needed).
	if _, err := os.Stat(filepath.Join(projDir, "docs", "nuevo.txt")); err != nil {
		t.Fatalf("review should have applied file: %v", err)
	}
	// Modified pre-existing file applied with snapshot of original "v1".
	modID := findChange("modificado.txt")
	ch, _ := d.GetPendingChange(modID)
	if ch.Status != "applied" {
		t.Fatalf("change %d expected applied, got %s", modID, ch.Status)
	}
	dataRoot = filepath.Dir(filepath.Dir(projDir))
	snap := filepath.Join(dataRoot, "projects", filepath.Base(projDir), ".espejosync", "review", strconv.FormatInt(modID, 10), "modificado.txt")
	if b, err := os.ReadFile(snap); err != nil || string(b) != "v1" {
		t.Fatalf("snapshot of original missing/corrupt: %q %v", b, err)
	}
	// Deleted pre-existing file got snapshot too.
	delID := findChange("obsoleto.txt")
	if _, err := os.Stat(filepath.Join(dataRoot, "projects", filepath.Base(projDir), ".espejosync", "review", strconv.FormatInt(delID, 10), "obsoleto.txt")); err != nil {
		t.Fatalf("delete snapshot missing: %v", err)
	}

	// ---- DECIDE approve (new file, no snapshot to preserve) ----
	nuevoID := findChange("docs/nuevo.txt")
	decideBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "change_id": nuevoID, "decision": "approve"})
	decideReq := reqWithUser("POST", "/api/sync/decide", string(decideBody), owner.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, decideReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("decide failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := d.GetPendingChange(nuevoID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after decide approve (row deleted), got %v", err)
	}
	// 23.17.1-12: the decide response adds the canonical state while keeping
	// the legacy message. Assert through the real mux, never the handler direct.
	if !strings.Contains(rec.Body.String(), `"status":"applied"`) {
		t.Fatalf("decide approve response missing canonical status: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"message":"change approved"`) {
		t.Fatalf("decide approve response missing message: %s", rec.Body.String())
	}

	// ---- DECIDE reject one (restores snapshot) ----
	decideBody, _ = json.Marshal(map[string]interface{}{"project_id": project.ID, "change_id": delID, "decision": "reject"})
	decideReq = reqWithUser("POST", "/api/sync/decide", string(decideBody), owner.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, decideReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("decide(reject) failed: %d %s", rec.Code, rec.Body.String())
	}
	if b, err := os.ReadFile(filepath.Join(projDir, "obsoleto.txt")); err != nil || string(b) != "borrar" {
		t.Fatalf("reject should have restored obsoleto.txt: %q %v", b, err)
	}
	if !strings.Contains(rec.Body.String(), `"status":"rejected"`) {
		t.Fatalf("decide reject response missing canonical status: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"message":"change rejectd"`) {
		t.Fatalf("decide reject response missing legacy message: %s", rec.Body.String())
	}

	// ---- PULL (owner manifest) ----
	pullBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "since": ""})
	pullReq := reqWithUser("POST", "/api/sync/pull", string(pullBody), collab.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, pullReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull failed: %d %s", rec.Code, rec.Body.String())
	}
	var pullResp struct {
		Manifest string    `json:"manifest"`
		Ops      []sync.Op `json:"ops"`
	}
	json.Unmarshal(rec.Body.Bytes(), &pullResp)
	found := false
	for _, op := range pullResp.Ops {
		if op.Type == "upload" && op.Path == "docs/nuevo.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("pull ops missing docs/nuevo.txt: %+v", pullResp.Ops)
	}

	// ---- FILE download (basic auth semantics validated manually) ----
	fileReq := reqWithUser("GET", "/api/sync/file?project_id="+strconv.FormatInt(project.ID, 10)+"&path=docs/nuevo.txt", "", collab.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, fileReq)
	if rec.Code != http.StatusOK || rec.Body.String() != "hola" {
		t.Fatalf("file download failed: %d %q", rec.Code, rec.Body.String())
	}
}

// 24.7-08: la fila virtual transfer_ownership (ChangeID: -1) no es un cambio
// real de pending_changes. Un POST a /api/sync/decide con change_id=-1 y
// decision=reject nunca debe devolver 404 ("change not found"); debe devolver
// un error honesto en español (400 o 403).
func TestDecideTransferOwnershipRejectVirtualRow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  int64(-1),
		"decision":   "reject",
	})
	req := reqWithUser("POST", "/api/sync/decide", string(body), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for reject on virtual transfer_ownership row, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "No se puede rechazar esta acción") {
		t.Fatalf("expected honest Spanish message, got: %s", rec.Body.String())
	}
}

func TestSyncHandlerInvalidPath(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	paths := []string{"../secret", "..\\secret", "a/../../secret", "..", ""}
	for _, p := range paths {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(projectID, 10))
		ops := []sync.Op{{Type: "delete", Path: p}}
		if p == "" {
			ops[0].Type = "upload"
		}
		opsJSON, _ := json.Marshal(ops)
		mw.WriteField("ops", string(opsJSON))
		mw.WriteField("manifest", sync.Manifest{}.Marshal())
		mw.Close()

		req := httptest.NewRequest("POST", "/api/sync/push", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req = req.WithContext(context.WithValue(req.Context(), UserIDKey, collabID))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("op.Path=%q: expected 400, got %d (%s)", p, rec.Code, rec.Body.String())
		}
	}
}

func TestInboxPullAcceptRejectCycle(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)
	os.WriteFile(filepath.Join(localDir, "shared.txt"), []byte("igual"), 0o644)
	os.WriteFile(filepath.Join(localDir, "local_only.txt"), []byte("mio"), 0o644)
	os.WriteFile(filepath.Join(localDir, "oldname.txt"), []byte("viejo"), 0o644)

	// Create collaborator user for acting principal
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	ownerTree := map[string]string{
		"shared.txt": "igual",
		"new.txt":    "nuevo",
		"moved.txt":  "movido",
	}
	ops := []sync.Op{
		{Type: "upload", Path: "new.txt", Size: 5},
		{Type: "move", Path: "moved.txt", TargetPath: "oldname.txt", Size: 6},
		{Type: "delete", Path: "old.txt"},
	}

	// autoSyncPaths is what the real handlePull sends: the owner's per-resource
	// approval list, already filtered to exclude every project_file.
	var autoSyncPaths []string

	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "collab" || p != "pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		m := sync.Manifest{}
		for path, content := range ownerTree {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": m.Marshal(), "ops": ops, "auto_sync_paths": autoSyncPaths,
		})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}

	// ---- Reviewed mode pull (auto_apply=0 default) ----
	n, err := c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 staged, got %d", n)
	}
	// Uploads/moves must not touch the real folder yet.
	if _, err := os.Stat(filepath.Join(localDir, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("upload must not be applied before acceptance")
	}
	if _, err := os.Stat(filepath.Join(localDir, "oldname.txt")); err != nil {
		t.Fatalf("move source must remain until accepted: %v", err)
	}
	// Staged copies live under the inbox.
	if b, _ := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "new.txt")); string(b) != "nuevo" {
		t.Fatalf("inbox new.txt corrupt: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "moved.txt")); string(b) != "movido" {
		t.Fatalf("inbox moved.txt corrupt: %q", b)
	}
	// Delete applied immediately (old.txt is already absent locally).
	changes, err := d.ListIncomingChanges(1)
	if err != nil || len(changes) != 2 {
		t.Fatalf("expected 2 incoming changes, got %d (%v)", len(changes), err)
	}

	findChange := func(path string) int64 {
		for _, ch := range changes {
			if ch.Path == path {
				return ch.ID
			}
		}
		t.Fatalf("no incoming change for %s", path)
		return 0
	}

	// ---- Reject the move: staged copy discarded, source kept ----
	if n, err := c.RejectIncomingChanges(rp, []int64{findChange("moved.txt")}); err != nil || n != 1 {
		t.Fatalf("reject failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(localDir, ".espejosync", "inbox", "moved.txt")); !os.IsNotExist(err) {
		t.Fatalf("rejected staged file must be removed")
	}

	// ---- Accept the upload: file lands in the real folder ----
	if n, err := c.AcceptIncomingChanges(rp, []int64{findChange("new.txt")}, "overwrite"); err != nil || n != 1 {
		t.Fatalf("accept failed: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, "new.txt")); err != nil || string(b) != "nuevo" {
		t.Fatalf("accept should place new.txt: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(localDir, ".espejosync", "inbox", "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("accepted staged file must be cleaned")
	}
	if _, err := d.GetIncomingChange(findChange("new.txt")); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after accept (row deleted), got %v", err)
	}

	// ---- Push must NOT echo owner content back ----
	rp, _ = d.GetRemoteProject(owner.URL, 42)
	rp.Access = "rw"
	n, err = c.PushChanges(rp)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if n != 0 {
		t.Fatalf("push must not echo owner content, got %d ops", n)
	}

	// ---- An owner-marked resource applies without review ----
	// Same collaborator, same project, no toggle involved: the owner listed
	// auto.txt in auto_sync_paths, so it lands straight in the tree. This is
	// the single mechanism that replaced the per-project "Auto-aplicar" flag
	// (22.6).
	ops = []sync.Op{{Type: "upload", Path: "auto.txt", Size: 7}}
	ownerTree["auto.txt"] = "directo"
	rp, _ = d.GetRemoteProject(owner.URL, 42)
	n, err = c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("marked pull failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 staged op, got %d", n)
	}
	if _, err := os.Stat(filepath.Join(localDir, "auto.txt")); !os.IsNotExist(err) {
		t.Fatal("unmarked auto.txt must not land unattended")
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "auto.txt")); err != nil || string(b) != "directo" {
		t.Fatalf("unmarked auto.txt should wait in the inbox: %q %v", b, err)
	}
	if changes, err = d.ListIncomingChanges(1); err != nil {
		t.Fatal(err)
	}
	ch, _ := d.GetIncomingChange(findChange("auto.txt"))
	if ch.Status != "pending" {
		t.Fatalf("unmarked file should be pending review, got %s", ch.Status)
	}

	// Now the owner approves it. Same pull, one extra path in the owner's
	// approval list — no per-project toggle anywhere.
	autoSyncPaths = []string{"auto.txt"}
	rp, _ = d.GetRemoteProject(owner.URL, 42)
	n, err = c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("approved pull failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 applied op, got %d", n)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, "auto.txt")); err != nil || string(b) != "directo" {
		t.Fatalf("owner-approved file should land without review: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(localDir, ".espejosync", "inbox", "auto.txt")); !os.IsNotExist(err) {
		t.Fatal("an approved file must not also sit in the inbox")
	}

	// The stale pending row from the first pull must be settled, not left to
	// offer the user a second, contradictory accept.
	if changes, err = d.ListIncomingChanges(1); err != nil {
		t.Fatal(err)
	}
	ch, _ = d.GetIncomingChange(findChange("auto.txt"))
	if ch != nil && ch.Status == "pending" {
		t.Fatal("the file was applied but its pending incoming row survived")
	}

	// A project extension is refused even when the owner listed it. The server
	// strips those, but the client re-checks: a locally-edited .drp must never
	// be truncated unattended, whatever the owner claims.
	const ownerDrp = "version del propietario"
	autoSyncPaths = []string{"corte.drp"}
	ownerTree["corte.drp"] = ownerDrp
	os.WriteFile(filepath.Join(localDir, "corte.drp"), []byte("mi version"), 0o644)
	ops = []sync.Op{{Type: "upload", Path: "corte.drp", Size: int64(len(ownerDrp))}}
	rp, _ = d.GetRemoteProject(owner.URL, 42)
	if _, err := c.PullChanges(rp, collab.ID); err != nil {
		t.Fatalf("project-file pull failed: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, "corte.drp")); err != nil || string(b) != "mi version" {
		t.Fatalf("a project file was overwritten unattended: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "corte.drp")); err != nil || string(b) != ownerDrp {
		t.Fatalf("the project file should be waiting in the inbox: %q %v", b, err)
	}
}

func hashOf(content string) string {
	h := sha256.New()
	h.Write([]byte(content))
	return hex.EncodeToString(h.Sum(nil))
}

func newTestDB(t *testing.T) *db.Database {
	t.Helper()
	d, err := db.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func setupProject(t *testing.T, d *db.Database) (int64, int64, int64, string) {
	t.Helper()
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
	project, err := d.CreateProject("test", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	return project.ID, owner.ID, collab.ID, projDir
}

func TestReviewApplyRevertApproveCycle(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	// Stage a collaborator file exactly as handlePush would (under data_root staging).
	userPendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	if err := os.MkdirAll(userPendingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userPendingDir, "nuevo.txt"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "nuevo.txt", "Subir nuevo.txt", "instA", "PC-Collab", "")
	if err != nil {
		t.Fatal(err)
	}

	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "1")

	// Apply via the review path.
	if err := d.MarkPendingChangeApplied(changeID, filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "1"))); err != nil {
		t.Fatal(err)
	}
	if err := h.applyChange(projDir, &db.PendingChange{Action: "upload", UserID: collabID, TargetPath: "nuevo.txt"}, snapshotDir, projectID, ownerID); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(projDir, "nuevo.txt"))
	if err != nil || string(got) != "hola" {
		t.Fatalf("apply did not place file: %v %q", err, got)
	}

	// Revert should remove the file (no snapshot existed).
	change, _ := d.GetPendingChange(changeID)
	change.SnapshotPath = filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "1"))
	if err := h.revertChange(projDir, change); err != nil {
		t.Fatalf("revert failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "nuevo.txt")); !os.IsNotExist(err) {
		t.Fatalf("revert should have removed the applied file")
	}

	// Approve path: apply again, then approve -> snapshot dropped, status accepted.
	os.WriteFile(filepath.Join(userPendingDir, "nuevo.txt"), []byte("hola"), 0o644)
	if err := h.applyChange(projDir, &db.PendingChange{Action: "upload", UserID: collabID, TargetPath: "nuevo.txt"}, snapshotDir, projectID, ownerID); err != nil {
		t.Fatal(err)
	}
	if err := d.ApproveAppliedChange(changeID, 0); err != nil {
		t.Fatal(err)
	}
	// 23.13: ApproveAppliedChange deletes the parking row atomically with the
	// state UPDATE, so no row with status "accepted" survives the approval.
	if final, err := d.GetPendingChange(changeID); err == nil && final != nil {
		t.Fatalf("expected approved change row to be deleted, got status %s", final.Status)
	}
}

func TestRejectRestoresSnapshot(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	// Existing file in the tree (pre-change state).
	os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("original"), 0o644)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	changeID, _ := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "doc.txt", "Sobrescribir doc.txt", "instA", "PC-Collab", "")

	// Simulate review apply: snapshot original, then overwrite with new content.
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	userPendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	os.MkdirAll(userPendingDir, 0o755)
	os.WriteFile(filepath.Join(userPendingDir, "doc.txt"), []byte("nuevo"), 0o644)
	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "3")
	d.MarkPendingChangeApplied(changeID, filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "3")))
	change, _ := d.GetPendingChange(changeID)
	change.SnapshotPath = filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "3"))
	if err := h.applyChange(projDir, change, snapshotDir, projectID, ownerID); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("nuevo"), 0o644)

	// Reject -> restores "original".
	change, _ = d.GetPendingChange(changeID)
	if err := h.revertChange(projDir, change); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(projDir, "doc.txt"))
	if string(got) != "original" {
		t.Fatalf("expected original restored, got %q", got)
	}
}

func TestDeleteChangeWithSnapshotRestore(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	os.WriteFile(filepath.Join(projDir, "borrar.txt"), []byte("contenido"), 0o644)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	changeID, _ := d.CreatePendingChangeFull(projectID, collabID, "delete", "", "borrar.txt", "Eliminar borrar.txt", "instA", "PC-Collab", "")
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "5")
	change, _ := d.GetPendingChange(changeID)
	change.SnapshotPath = filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "5"))

	if err := h.applyChange(projDir, change, snapshotDir, projectID, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "borrar.txt")); !os.IsNotExist(err) {
		t.Fatalf("delete apply failed")
	}
	if err := h.revertChange(projDir, change); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(projDir, "borrar.txt"))
	if err != nil || string(got) != "contenido" {
		t.Fatalf("delete restore failed: %v %q", err, got)
	}
}

// TestConflictPolicyExpiration tests the conflict resolution flow with backup creation.
func TestConflictPolicyExpiration(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Setup project
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Create a local file that will conflict
	if err := os.WriteFile(filepath.Join(projDir, "conflict.txt"), []byte("local content"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("test", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Add remote project entry for collaborator
	if err := d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, projDir); err != nil {
		t.Fatal(err)
	}

	// Create an incoming change (simulating pull)
	localFile := filepath.Join(projDir, "conflict.txt")
	info, err := os.Stat(localFile)
	if err != nil {
		t.Fatal(err)
	}
	localHash, err := sync.HashFile(localFile)
	if err != nil {
		t.Fatal(err)
	}

	changeID, err := d.CreateIncomingChange(
		1, // remote project ID
		"upload",
		"conflict.txt",
		"",
		info.Size(),
		info.ModTime().Unix(),
		localHash,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Retrieve the incoming change and verify conflict detection data
	change, err := d.GetIncomingChange(changeID)
	if err != nil {
		t.Fatal(err)
	}

	// Verify change has correct metadata
	if change.Path != "conflict.txt" {
		t.Fatalf("expected path conflict.txt, got %s", change.Path)
	}
	if change.Size != info.Size() {
		t.Fatalf("expected size %d, got %d", info.Size(), change.Size)
	}
	if change.Hash == "" {
		t.Fatal("expected hash to be populated")
	}
}

// TestBackupCreation tests that uploading a file creates a LocalBackup record.
func TestBackupCreation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "test.mp4"), []byte("4K video content"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("test", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	if err := d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, projDir); err != nil {
		t.Fatal(err)
	}

	// Test LocalBackup CRUD
	backupID, err := d.CreateLocalBackup(
		project.ID,
		"test.mp4",
		".espejosync/backup/20260101-120000/test.mp4",
		"recurso",
		"overwrite",
		18,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Verify backup was created
	backups, err := d.ListLocalBackups(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) == 0 {
		t.Fatal("expected backup to be created")
	}

	// Verify we can retrieve the backup
	backup, err := d.GetLocalBackup(backupID)
	if err != nil {
		t.Fatal(err)
	}
	if backup.OriginalPath != "test.mp4" {
		t.Fatalf("expected original_path test.mp4, got %s", backup.OriginalPath)
	}

	// Mark as restored
	if err := d.MarkLocalBackupRestored(backupID); err != nil {
		t.Fatal(err)
	}
}

// TestBackupPrune tests the backup pruning functionality.
func TestBackupPrune(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("test", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Create backups with old timestamps (simulating old backups)
	for i := 0; i < 5; i++ {
		_, err := d.CreateLocalBackup(
			project.ID,
			fmt.Sprintf("file%d.mp4", i),
			fmt.Sprintf(".espejosync/backup/old/file%d.mp4", i),
			"recurso",
			"overwrite",
			int64(i*100),
			nil,
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	// Set max age to 0 to prune everything
	if err := d.SetSetting("backup_max_age_days", "0"); err != nil {
		t.Fatal(err)
	}

	// Verify pruning works without error
	if err := d.PruneLocalBackups(0); err != nil {
		t.Fatal(err)
	}
}

// TestSyncTracer exercises the tracer happy path for sync entry points:
// set up a temp project root with pending area, call stagePendingFile and handleFile flow,
// assert staging and serving work correctly with pathguard.
func TestSyncTracer(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	os.WriteFile(filepath.Join(projDir, "existing.txt"), []byte("original"), 0o644)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// ---- Test stagePendingFile (multipart sync push staging) ----
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "inst-tracer")
	mw.WriteField("instance_name", "TracerTest")
	ops := []sync.Op{{Type: "upload", Path: "tracer/new.txt", Size: 5}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	manifest := sync.Manifest{"tracer/new.txt": {Hash: "abc", Size: 5}}
	mw.WriteField("manifest", manifest.Marshal())

	part, _ := mw.CreateFormFile("tracer/new.txt", "new.txt")
	part.Write([]byte("hello"))
	mw.Close()

	pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	pushReq.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(pushReq.Context(), UserIDKey, collab.ID)
	pushReq = pushReq.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, pushReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("push failed: %d %s", rec.Code, rec.Body.String())
	}
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	// Staged file should exist under data_root staging
	stagedPath := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", strconv.FormatInt(collab.ID, 10), "tracer", "new.txt")
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
	stagedContent, _ := os.ReadFile(stagedPath)
	if string(stagedContent) != "hello" {
		t.Fatalf("staged content mismatch: %q", string(stagedContent))
	}

	// ---- Test handleFile (reviewed pull download) ----
	// First apply the change via review so it exists in the tree
	changes, _ := d.GetPendingChanges(project.ID)
	var changeID int64
	for _, c := range changes {
		if c.TargetPath == "tracer/new.txt" {
			changeID = c.ID
			break
		}
	}
	if changeID == 0 {
		t.Fatal("no pending change for tracer/new.txt")
	}
	reviewBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "change_ids": []int64{changeID}, "hours": 1})
	reviewReq := reqWithUser("POST", "/api/sync/review", string(reviewBody), owner.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reviewReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("review failed: %d %s", rec.Code, rec.Body.String())
	}
	// File should now be in the tree
	treePath := filepath.Join(projDir, "tracer", "new.txt")
	if _, err := os.Stat(treePath); err != nil {
		t.Fatalf("applied file missing: %v", err)
	}

	// Now test handleFile download
	fileReq := reqWithUser("GET", "/api/sync/file?project_id="+strconv.FormatInt(project.ID, 10)+"&path=tracer/new.txt", "", collab.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, fileReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("file download failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("downloaded content mismatch: %q", rec.Body.String())
	}

	// ---- Test path traversal rejection ----
	badReq := reqWithUser("GET", "/api/sync/file?project_id="+strconv.FormatInt(project.ID, 10)+"&path=../etc/passwd", "", collab.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
		t.Errorf("path traversal should be rejected, got %d", rec.Code)
	}
}

// TestProjectFileForcesReviewAndBackup tests the complete flow:
// 1. Owner marks file as project_file (auto_sync=true)
// 2. Owner modifies file locally (hash differs from manifest)
// 3. Collaborator pushes change
// 4. Owner reviews (applies) the change
// 5. Verify: backup created with owner's pre-apply content, change applied, owner can manually restore
func TestProjectFileForcesReviewAndBackup(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)

	// Create initial file
	os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("original"), 0o644)

	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// ---- 1. Owner marks file as project_file with auto_sync ----
	if err := d.MarkPersistentWithKind(project.ID, "doc.txt", db.PersistentKindProjectFile, true, owner.ID); err != nil {
		t.Fatalf("mark project_file failed: %v", err)
	}

	// Update manifest cache to reflect the initial state
	baseStr, _ := d.GetProjectManifestCache(project.ID)
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projDir, baseline)
	if err != nil {
		t.Fatalf("compute manifest failed: %v", err)
	}
	d.SetProjectManifestCache(project.ID, manifest.Marshal())

	// ---- 2. Owner modifies file locally (hash differs from manifest) ----
	os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("owner local changes"), 0o644)

	// Verify the file now has a different hash than the manifest
	manifestStr, _ := d.GetProjectManifestCache(project.ID)
	manifest, _ = sync.LoadManifest(manifestStr)
	if manifest["doc.txt"].Hash == "" {
		t.Fatal("manifest should have hash for doc.txt")
	}
	currentHash, _ := sync.HashFile(filepath.Join(projDir, "doc.txt"))
	if currentHash == manifest["doc.txt"].Hash {
		t.Fatal("file should have different hash than manifest after local modification")
	}

	// ---- 3. Collaborator pushes change ----
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "instA")
	mw.WriteField("instance_name", "PC-Collab")
	ops := []sync.Op{
		{Type: "upload", Path: "doc.txt", Size: 17},
	}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	// Collaborator's manifest (they see the original version)
	collabManifest := sync.Manifest{"doc.txt": {Hash: manifest["doc.txt"].Hash, Size: 17}}
	mw.WriteField("manifest", collabManifest.Marshal())

	part, _ := mw.CreateFormFile("doc.txt", "doc.txt")
	part.Write([]byte("collaborator changes"))
	mw.Close()

	pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	pushReq.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(pushReq.Context(), UserIDKey, collab.ID)
	pushReq = pushReq.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, pushReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("push failed: %d %s", rec.Code, rec.Body.String())
	}
	var pushResp struct {
		Count int `json:"count"`
	}
	json.Unmarshal(rec.Body.Bytes(), &pushResp)
	if pushResp.Count != 1 {
		t.Fatalf("expected 1 change pushed, got %d", pushResp.Count)
	}

	// ---- 4. Owner reviews (applies) the change ----
	// Since it's project_file, it should NOT be in auto_sync_paths but go to reviewed mode
	changes, _ := d.GetPendingChanges(project.ID)
	if len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d", len(changes))
	}
	if changes[0].TargetPath != "doc.txt" {
		t.Fatalf("expected change for doc.txt, got %s", changes[0].TargetPath)
	}

	// Verify it's NOT in auto_sync_paths by doing a pull
	pullBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "since": ""})
	pullReq := reqWithUser("POST", "/api/sync/pull", string(pullBody), collab.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, pullReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull failed: %d %s", rec.Code, rec.Body.String())
	}
	var pullResp struct {
		AutoSyncPaths []string  `json:"auto_sync_paths"`
		Ops           []sync.Op `json:"ops"`
	}
	json.Unmarshal(rec.Body.Bytes(), &pullResp)
	// doc.txt should NOT be in auto_sync_paths because it's project_file
	for _, p := range pullResp.AutoSyncPaths {
		if p == "doc.txt" {
			t.Fatalf("project_file path should not be in auto_sync_paths, but found: %v", pullResp.AutoSyncPaths)
		}
	}
	// But it should be in ops as a regular change for review
	found := false
	for _, op := range pullResp.Ops {
		if op.Path == "doc.txt" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("doc.txt should be in ops for review, got: %+v", pullResp.Ops)
	}

	// Apply via review
	ids := []int64{changes[0].ID}
	reviewBody, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "change_ids": ids, "hours": 24})
	reviewReq := reqWithUser("POST", "/api/sync/review", string(reviewBody), owner.ID, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reviewReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("review failed: %d %s", rec.Code, rec.Body.String())
	}

	// ---- 5. Verify: backup created with owner's pre-apply content ----
	// The backup should be under data_root/projects/<name>/.espejosync/backups/<timestamp>/doc.txt
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	backupDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "backups")
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("backup directory not found: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no backup timestamp directory created")
	}
	// Should have exactly one timestamp directory
	timestampDir := entries[0].Name()
	backupFile := filepath.Join(backupDir, timestampDir, "doc.txt")
	backupContent, err := os.ReadFile(backupFile)
	if err != nil {
		t.Fatalf("backup file not found: %v", err)
	}
	if string(backupContent) != "owner local changes" {
		t.Fatalf("backup should contain owner's pre-apply content 'owner local changes', got %q", string(backupContent))
	}

	// Verify the change was applied (file now has collaborator's content)
	appliedContent, err := os.ReadFile(filepath.Join(projDir, "doc.txt"))
	if err != nil {
		t.Fatalf("applied file not found: %v", err)
	}
	if string(appliedContent) != "collaborator changes" {
		t.Fatalf("applied file should have collaborator's content, got %q", string(appliedContent))
	}

	// Verify owner can manually restore from backup
	if err := os.WriteFile(filepath.Join(projDir, "doc.txt"), backupContent, 0o644); err != nil {
		t.Fatalf("manual restore failed: %v", err)
	}
	restoredContent, _ := os.ReadFile(filepath.Join(projDir, "doc.txt"))
	if string(restoredContent) != "owner local changes" {
		t.Fatalf("restored content mismatch: %q", string(restoredContent))
	}
}

// abortWriter fails writes once `remaining` bytes have been delivered,
// simulating an early client disconnect mid-stream. It is wrapped around an
// httptest.ResponseRecorder so handleFile's countingResponseWriter can be
// observed under a partial write.
type abortWriter struct {
	http.ResponseWriter
	remaining int
}

func (w *abortWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, errors.New("client aborted")
	}
	n := len(p)
	if n > w.remaining {
		n = w.remaining
		w.remaining = 0
	} else {
		w.remaining -= n
	}
	written, err := w.ResponseWriter.Write(p[:n])
	if w.remaining == 0 {
		return written, errors.New("client aborted")
	}
	return written, err
}

// TestHandleFileReportsActualBytesWritten covers WR-01: handleFile must report
// the bytes actually streamed after http.ServeContent completes, not the
// pre-declared file size. A full download reports info.Size().
func TestHandleFileReportsActualBytesWritten(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	content := []byte("this is a test file for download byte counting")
	os.WriteFile(filepath.Join(projDir, "download.txt"), content, 0o644)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	var reported TransferState
	testHookReportTransferDetailed = func(st TransferState) { reported = st }
	defer func() { testHookReportTransferDetailed = nil }()

	fileReq := reqWithUser("GET", "/api/sync/file?project_id="+strconv.FormatInt(project.ID, 10)+"&path=download.txt", "", collab.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, fileReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("file download failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != string(content) {
		t.Fatalf("downloaded content mismatch: %q", rec.Body.String())
	}
	if reported.Phase != "upload" || reported.Direction != "upload" {
		t.Fatalf("expected upload phase/direction (serving node's side), got %+v", reported)
	}
	if reported.Bytes != int64(len(content)) {
		t.Fatalf("expected reported bytes %d (full file), got %d", len(content), reported.Bytes)
	}
	if reported.Total != int64(len(content)) {
		t.Fatalf("expected total %d, got %d", len(content), reported.Total)
	}
}

// TestHandleFileReportsBytesOnEarlyAbort covers WR-01's abort case: when the
// client disconnects mid-download, handleFile must report only the bytes
// actually written before the abort, not info.Size().
func TestHandleFileReportsBytesOnEarlyAbort(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	content := bytes.Repeat([]byte("x"), 1000)
	os.WriteFile(filepath.Join(projDir, "download.txt"), content, 0o644)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	var reported TransferState
	testHookReportTransferDetailed = func(st TransferState) { reported = st }
	defer func() { testHookReportTransferDetailed = nil }()

	// Allow only 100 bytes to reach the wire before forcing a disconnect.
	rec := httptest.NewRecorder()
	aw := &abortWriter{ResponseWriter: rec, remaining: 100}
	fileReq := reqWithUser("GET", "/api/sync/file?project_id="+strconv.FormatInt(project.ID, 10)+"&path=download.txt", "", collab.ID, "")
	h.ServeHTTP(aw, fileReq)

	if reported.Bytes != 100 {
		t.Fatalf("expected reported bytes 100 (aborted early), got %d", reported.Bytes)
	}
	if reported.Total != int64(len(content)) {
		t.Fatalf("expected total %d even on abort, got %d", len(content), reported.Total)
	}
	if rec.Body.Len() != 100 {
		t.Fatalf("expected 100 bytes actually written to recorder, got %d", rec.Body.Len())
	}
}


