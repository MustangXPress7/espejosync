package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// pullByIdResp mirrors the /api/remote-projects/pull response shape.
type pullByIdResp struct {
	Message string `json:"message"`
	Count   int    `json:"count"`
}

// mockOwnerPullServer is a minimal httptest server that impersonates the
// owner's /api/sync/pull endpoint, returning an empty delta so PullChanges
// returns (0, nil) without touching the network or the local tree.
func mockOwnerPullServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"project_name":     "Proyecto Test",
			"manifest":         "{}",
			"ops":              []interface{}{},
			"auto_sync_paths":  []interface{}{},
			"force_push_paths": []interface{}{},
		})
	})
	return httptest.NewServer(mux)
}

// addLocalProject creates a project owned by the given user and returns its id.
func addLocalProject(t *testing.T, d *db.Database, ownerID int64, name string) int64 {
	t.Helper()
	projDir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := d.CreateProject(name, "", projDir, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(p.ID, ownerID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func postPullById(t *testing.T, s *Server, rpID int64) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(rpID, 10), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectPull(rec, req)
	return rec
}

// TestRemoteProjectPullById: POST /api/remote-projects/pull?id=<rp_id>
// returns 200 and triggers PullChanges (forzar sync reuse, zero new backend).
func TestRemoteProjectPullById(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	_, err := d.CreateUser("user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	ownerSrv := mockOwnerPullServer(t)
	t.Cleanup(ownerSrv.Close)
	ownerURL := ownerSrv.URL

	localDir := filepath.Join(t.TempDir(), "pull_proj")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rpID := addRemoteProjectRow(t, d, ownerURL, 42, localDir)
	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	rec := postPullById(t, s, rpID)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull by id: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp pullByIdResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("pull by id: invalid JSON: %v", err)
	}
	if resp.Count != 0 {
		t.Fatalf("pull by id: count = %d, want 0 (empty delta)", resp.Count)
	}
	// 23.19-fix (INV-12): an empty custodian tree must not be reported as a
	// successful update — the honest message names the actual cause.
	if !strings.Contains(resp.Message, "custodio todavía no tiene archivos") {
		t.Fatalf("pull by id: message = %q, want the empty-custodian warning", resp.Message)
	}
}

// 23.19-fix: a manual pull must ignore a stale cached manifest, otherwise a
// custodian whose folder was left empty by a failed initial pull keeps
// answering 304 / count=0 forever (the exact symptom in the owner's test).
func TestRemoteProjectPullForceIgnoresCachedManifest(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if _, err := d.CreateUser("user", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	content := []byte("contenido inicial del custodio")
	sum := sha256.Sum256(content)
	manifest := sync.Manifest{
		"clip.txt": sync.FileMeta{Hash: hex.EncodeToString(sum[:]), Size: int64(len(content))},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		// The real custodian computes the delta server-side; the mock must
		// return the upload that a full pull (since="") would produce.
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest":       manifest.Marshal(),
			"ops":            []sync.Op{{Type: "upload", Path: "clip.txt", Size: int64(len(content))}},
			"write_username": "hosted_1",
			"write_password": "secret",
		})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) { w.Write(content) })
	owner := httptest.NewServer(mux)
	t.Cleanup(owner.Close)

	// A custodian applies the whole tree unattended; without this the pull
	// stages it as "Entrantes" and the visible folder stays empty.
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	localDir := t.TempDir()
	rpID := addRemoteProjectRow(t, d, owner.URL, 42, localDir)
	// Simulate the offline token join: the row has no Basic Auth pair yet.
	if err := d.SetRemoteProjectCredentials(rpID, "", ""); err != nil {
		t.Fatal(err)
	}
	// The cached manifest already equals the owner's tree: without force the
	// ETag fast path returns 0 and the local folder stays empty.
	if err := d.SetRemoteProjectManifests(rpID, manifest.Marshal(), ""); err != nil {
		t.Fatal(err)
	}
	s := &Server{database: d, syncClient: &SyncClient{Database: d}}
	req := httptest.NewRequest("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(rpID, 10)+"&force=1", nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectPull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("forced pull status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp pullByIdResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count == 0 {
		t.Fatalf("forced pull returned 0 ops; the cached manifest was not bypassed: %s", rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(localDir, "clip.txt"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("initial copy not delivered to the custodian folder: %q (%v)", got, err)
	}
	// A token-only join must gain the hosted Basic Auth pair from the pull,
	// otherwise every later write 401s.
	withCreds, err := d.GetRemoteProjectByID(rpID)
	if err != nil || withCreds.Username != "hosted_1" || withCreds.Password != "secret" {
		t.Fatalf("hosted write credentials were not stored: %+v (%v)", withCreds, err)
	}
}

// 23.19-fix (owner bug 3): a cached manifest with an empty folder is a broken
// mirror. PullChanges must detect it and fetch the whole tree on its own,
// without waiting for the user to press "Forzar sincronización".
func TestPullHealsCachedManifestWithEmptyFolder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	content := []byte("contenido que falto en el custodio")
	sum := sha256.Sum256(content)
	manifest := sync.Manifest{
		"clip.txt": sync.FileMeta{Hash: hex.EncodeToString(sum[:]), Size: int64(len(content))},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": manifest.Marshal(),
			"ops":      []sync.Op{{Type: "upload", Path: "clip.txt", Size: int64(len(content))}},
			// 23.19-fix: the policy and the hosted write credentials travel
			// with the tree, not just its result.
			"extension_rules": map[string]string{".mp4": "persistent", ".prproj": "project"},
			"write_username":  "hosted_1",
			"write_password":  "secret",
		})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) { w.Write(content) })
	owner := httptest.NewServer(mux)
	t.Cleanup(owner.Close)

	localDir := t.TempDir()
	rpID := addRemoteProjectRow(t, d, owner.URL, 42, localDir)
	if err := d.SetRemoteProjectManifests(rpID, manifest.Marshal(), ""); err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}
	// The repair belongs to the custodian's auto-sync loop; a direct manual
	// PullChanges must keep its ETag contract untouched.
	c.autoSyncOne(context.Background(), rpID)
	// Las reglas de extensiÃ³n vienen ahora sÃ³lo de settings.global (no se
	// espejan mÃ¡s en pull). Verificar que la clave global estÃ¡ presente.
	raw, err := d.GetSetting(extensionRulesSettingKey)
	if err != nil {
		t.Fatal(err)
	}
	var globalRules map[string]string
	if err := json.Unmarshal([]byte(raw), &globalRules); err != nil {
		t.Fatal(err)
	}
	if globalRules[".mp4"] != "persistent" || globalRules[".prproj"] != db.ExtensionRuleInclude {
		t.Fatalf("autoridad rules no configuradas en settings: %#v", globalRules)
	}
	got, err := os.ReadFile(filepath.Join(localDir, "clip.txt"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("missing tree was not restored: %q (%v)", got, err)
	}
}

// 23.19-fix: dropping the only credential on a 401 is what made a forced
// pull "disconnect" the project (no authentication afterwards, no presence).
func TestRejectedTokenIsKeptWhenItIsTheOnlyCredential(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.AddRemoteProject("http://owner:9091", "p", 42, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:9091", 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectInviteToken(int64(rp.ID), "signed-grant"); err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}
	if c.clearRejectedReadToken(rp) {
		t.Fatal("must not clear the token when no Basic credentials can take over")
	}
	kept, _ := d.GetRemoteProjectInviteToken(int64(rp.ID))
	if kept != "signed-grant" {
		t.Fatalf("only credential was deleted: %q", kept)
	}
	rp.Username = "hosted_user"
	rp.Password = "secret"
	if !c.clearRejectedReadToken(rp) {
		t.Fatal("token must be cleared when Basic credentials are available")
	}
	cleared, _ := d.GetRemoteProjectInviteToken(int64(rp.ID))
	if cleared != "" {
		t.Fatalf("stale token was not cleared: %q", cleared)
	}
}

// TestRemoteProjectPullByIdNotFound: unknown id returns 404.
func TestRemoteProjectPullByIdNotFound(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	_, err := d.CreateUser("user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	rec := postPullById(t, s, 999999)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pull by id unknown: status = %d, want 404 (body: %s)", rec.Code, rec.Body.String())
	}
}

// TestRemoteProjectForceSyncOwnerOnlyRejected: a caller that is not the
// project owner is rejected (403). On the server there is no local project
// row for a remote_projects project_id, so GetProjectByID fails first → 404,
// which is the D-23.5-04 boundary (force-sync is an owner-only action).
func TestRemoteProjectForceSyncOwnerOnlyRejected(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	nonOwner, err := d.CreateUser("nonowner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Local project owned by `owner`.
	projectID := addLocalProject(t, d, owner.ID, "Proyecto Local")

	// Remote project row referencing the local project id.
	addRemoteProjectRow(t, d, "http://owner:9091", projectID, "")
	// A second remote project whose project_id has NO local row (true server
	// scenario: the server is a joiner, not the authority).
	rpIDNoLocal := addRemoteProjectRow(t, d, "http://owner:9091", 999, "")
	s := &Server{database: d}

	body := func(pid int64) []byte {
		b, _ := json.Marshal(map[string]interface{}{"remote_project_id": pid})
		return b
	}

	// Case 1: non-owner caller → 403 "only the owner can force sync".
	req := httptest.NewRequest("POST", "/api/remote-projects/force-sync", bytes.NewReader(body(projectID)))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, nonOwner.ID))
	rec := httptest.NewRecorder()
	s.handleRemoteProjectForceSync(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("force-sync non-owner: status = %d, want 403 (body: %s)", rec.Code, rec.Body.String())
	}

	// Case 2: any caller on the server for a project_id with no local row →
	// GetProjectByID fails first → 404 "project not found".
	req2 := httptest.NewRequest("POST", "/api/remote-projects/force-sync", bytes.NewReader(body(rpIDNoLocal)))
	req2.Header.Set("Content-Type", "application/json")
	req2 = req2.WithContext(context.WithValue(req2.Context(), UserIDKey, owner.ID))
	rec2 := httptest.NewRecorder()
	s.handleRemoteProjectForceSync(rec2, req2)
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("force-sync no local project: status = %d, want 404 (body: %s)", rec2.Code, rec2.Body.String())
	}
}

// TestRemoteProjectPullReportsRealBytesNotOpCount is the CR-01 regression: a
// pull delivering upload ops of different sizes must report the sum of manifest
// file sizes as bytes, not the op count. Only upload/move ops contribute.
func TestRemoteProjectPullReportsRealBytesNotOpCount(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if _, err := d.CreateUser("user", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	sizes := map[string]int64{"alpha.bin": 100, "beta.bin": 200, "gamma.bin": 300}
	manifest := sync.Manifest{}
	var ops []sync.Op
	contents := map[string][]byte{}
	for path, size := range sizes {
		sum := sha256.Sum256(bytes.Repeat([]byte("A"), int(size)))
		manifest[path] = sync.FileMeta{Hash: hex.EncodeToString(sum[:]), Size: size}
		ops = append(ops, sync.Op{Type: "upload", Path: path, Size: size})
		contents[path] = bytes.Repeat([]byte("A"), int(size))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": manifest.Marshal(),
			"ops":      ops,
		})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		w.Write(contents[r.URL.Query().Get("path")])
	})
	owner := httptest.NewServer(mux)
	t.Cleanup(owner.Close)

	localDir := t.TempDir()
	rpID := addRemoteProjectRow(t, d, owner.URL, 42, localDir)
	// Empty outgoing manifest: nothing synced yet, so every delivered file is a
	// new upload op and counts toward the pulled byte total.
	if err := d.SetRemoteProjectOutgoingManifest(rpID, "{}"); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	var captured TransferState
	testHookReportTransferDetailed = func(st TransferState) { captured = st }
	defer func() { testHookReportTransferDetailed = nil }()

	req := httptest.NewRequest("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(rpID, 10), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectPull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	if captured.Phase != "pull" {
		t.Errorf("phase = %q, want pull", captured.Phase)
	}
	if captured.Direction != "pull" {
		t.Errorf("direction = %q, want pull", captured.Direction)
	}
	if captured.Source != "remote_projects" {
		t.Errorf("source = %q, want remote_projects", captured.Source)
	}
	if captured.Bytes != 600 {
		t.Errorf("bytes = %d, want 600 (100+200+300, not op count 3)", captured.Bytes)
	}
	if captured.Total != 600 {
		t.Errorf("total = %d, want 600", captured.Total)
	}
	if captured.RealAck {
		t.Errorf("real_ack = %v, want false", captured.RealAck)
	}
	if captured.ID != strconv.FormatInt(int64(rpID), 10) {
		t.Errorf("id = %q, want %q", captured.ID, strconv.FormatInt(int64(rpID), 10))
	}
	// Files were really delivered to the custodian tree.
	if _, err := os.Stat(filepath.Join(localDir, "alpha.bin")); err != nil {
		t.Errorf("alpha.bin not delivered to custodian tree: %v", err)
	}
}

// TestRemoteProjectPullDownloadDeleteReportZeroBytes: CR-01 coverage. A pull
// whose ops are only download/delete reports 0 bytes — no transfer report is
// emitted because no upload/move bytes were served.
func TestRemoteProjectPullDownloadDeleteReportZeroBytes(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if _, err := d.CreateUser("user", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	ops := []sync.Op{
		{Type: "download", Path: "ignore.txt", Size: 50},
		{Type: "delete", Path: "old.txt"},
	}
	manifest := sync.Manifest{"old.txt": sync.FileMeta{Hash: "deadbeef", Size: 10}}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": manifest.Marshal(),
			"ops":      ops,
		})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {})
	owner := httptest.NewServer(mux)
	t.Cleanup(owner.Close)

	localDir := t.TempDir()
	rpID := addRemoteProjectRow(t, d, owner.URL, 42, localDir)
	if err := d.SetRemoteProjectOutgoingManifest(rpID, "{}"); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	called := false
	testHookReportTransferDetailed = func(st TransferState) { called = true }
	defer func() { testHookReportTransferDetailed = nil }()

	req := httptest.NewRequest("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(rpID, 10), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectPull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d, want 200", rec.Code)
	}
	if called {
		t.Errorf("ReportTransferDetailed called, want no report (0 upload/move bytes served)")
	}
}

// TestRemoteProjectPullMixedOpsCountsOnlyUploadMove: CR-01 coverage. A pull
// with mixed op types reports only the upload/move sizes as bytes.
func TestRemoteProjectPullMixedOpsCountsOnlyUploadMove(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if _, err := d.CreateUser("user", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(bytes.Repeat([]byte("B"), 500))
	ops := []sync.Op{
		{Type: "upload", Path: "big.bin", Size: 500},
		{Type: "delete", Path: "old.txt"},
		{Type: "download", Path: "ignore.txt"},
	}
	manifest := sync.Manifest{
		"big.bin":  sync.FileMeta{Hash: hex.EncodeToString(sum[:]), Size: 500},
		"old.txt":  sync.FileMeta{Hash: "deadbeef", Size: 10},
		"ignore.txt": sync.FileMeta{Hash: "cafebabe", Size: 7},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest": manifest.Marshal(),
			"ops":      ops,
		})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("B"), 500))
	})
	owner := httptest.NewServer(mux)
	t.Cleanup(owner.Close)

	localDir := t.TempDir()
	rpID := addRemoteProjectRow(t, d, owner.URL, 42, localDir)
	if err := d.SetRemoteProjectOutgoingManifest(rpID, "{}"); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	var captured TransferState
	testHookReportTransferDetailed = func(st TransferState) { captured = st }
	defer func() { testHookReportTransferDetailed = nil }()

	req := httptest.NewRequest("POST", "/api/remote-projects/pull?id="+strconv.FormatInt(rpID, 10), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectPull(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d, want 200", rec.Code)
	}

	if captured.Bytes != 500 {
		t.Errorf("bytes = %d, want 500 (only the 500-byte upload counted)", captured.Bytes)
	}
	if captured.Total != 500 {
		t.Errorf("total = %d, want 500", captured.Total)
	}
	if captured.Phase != "pull" {
		t.Errorf("phase = %q, want pull", captured.Phase)
	}
}
