package server

// qt5 Task 2: the public remote-project revoke is fenced by
// global_project_id + the sync Basic credentials stored on the matched row +
// pathguard, and revoke-local keeps the operator gate with the same gid
// match. All tests go through the real mux (registerRoutes) with real auth
// (Basic credentials / gate cookie) over httptest.NewServer — never direct
// handler calls.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const qt5RevokeTestGID = "22222222-3333-4444-5555-666666666666"

// qt5RevokeServer boots a real server+mux, pins the data root to a fresh temp
// dir, and seeds one remote row (creds collab/pass, gid qt5RevokeTestGID)
// whose LocalPath is localPath (must be under dataRoot for the happy path).
func qt5RevokeServer(t *testing.T, localPath string) (srv *Server, baseURL, cookie string, rpID int64, dataRoot string) {
	t.Helper()
	srv = autostartTestServer(t)
	dataRoot = t.TempDir()
	if err := srv.database.SetSetting("server_data_dir", dataRoot); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProject("http://owner:9091", "Proyecto Qt5", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProject("http://owner:9091", 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetRemoteProjectGlobalID(int64(rp.ID), qt5RevokeTestGID); err != nil {
		t.Fatal(err)
	}
	if localPath != "" {
		if err := srv.database.UpdateRemoteProjectLocalPath(int64(rp.ID), localPath); err != nil {
			t.Fatal(err)
		}
	}
	rpID = int64(rp.ID)

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	cookie, err = srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return srv, ts.URL, cookie, rpID, dataRoot
}

func qt5RevokePost(t *testing.T, url, body, user, pass, cookie string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func qt5MakeHostedDir(t *testing.T, parent string) string {
	t.Helper()
	dir := filepath.Join(parent, "hosted_proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "masters.mov"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func qt5RowRevoked(t *testing.T, srv *Server, rpID int64) bool {
	t.Helper()
	rp, err := srv.database.GetRemoteProjectByID(rpID)
	if err != nil {
		t.Fatal(err)
	}
	return rp.RevokedAt != nil
}

func TestQt5RevokeNoCreds401(t *testing.T) {
	// LocalPath under a temp parent; the handler's data root is pinned after
	// seeding via the Dir(localPath) convention of qt5RevokeServer callers:
	// here we seed with a path, then re-pin the root to its parent.
	probeRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, probeRoot)
	srv, baseURL, _, rpID, _ := qt5RevokeServer(t, localDir)
	if err := srv.database.SetSetting("server_data_dir", probeRoot); err != nil {
		t.Fatal(err)
	}

	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"global_project_id":"`+qt5RevokeTestGID+`"}`, "", "", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("no creds: status = %d, want 401 (body: %s)", code, body)
	}
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("no creds must delete nothing, dir gone: %v", err)
	}
	if qt5RowRevoked(t, srv, rpID) {
		t.Fatal("no creds must not mark the row revoked")
	}
}

func TestQt5RevokeIntOnly400(t *testing.T) {
	probeRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, probeRoot)
	srv, baseURL, _, rpID, _ := qt5RevokeServer(t, localDir)
	if err := srv.database.SetSetting("server_data_dir", probeRoot); err != nil {
		t.Fatal(err)
	}

	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"project_id":42,"owner_url":"http://owner:9091"}`, "collab", "pass", "")
	if code != http.StatusBadRequest {
		t.Fatalf("int-only body: status = %d, want 400 (body: %s)", code, body)
	}
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("int-only body must delete nothing, dir gone: %v", err)
	}
	if qt5RowRevoked(t, srv, rpID) {
		t.Fatal("int-only body must not mark the row revoked")
	}
}

func TestQt5RevokeUnknownGID404(t *testing.T) {
	probeRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, probeRoot)
	srv, baseURL, _, rpID, _ := qt5RevokeServer(t, localDir)
	if err := srv.database.SetSetting("server_data_dir", probeRoot); err != nil {
		t.Fatal(err)
	}

	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"global_project_id":"99999999-0000-0000-0000-000000000000"}`, "collab", "pass", "")
	if code != http.StatusNotFound {
		t.Fatalf("unknown gid: status = %d, want 404 (body: %s)", code, body)
	}
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("unknown gid must delete nothing, dir gone: %v", err)
	}
	if qt5RowRevoked(t, srv, rpID) {
		t.Fatal("unknown gid must not mark the row revoked")
	}
}

func TestQt5RevokeValidGIDCredsRevokes(t *testing.T) {
	probeRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, probeRoot)
	srv, baseURL, _, rpID, _ := qt5RevokeServer(t, localDir)
	if err := srv.database.SetSetting("server_data_dir", probeRoot); err != nil {
		t.Fatal(err)
	}

	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"global_project_id":"`+qt5RevokeTestGID+`","owner_url":"http://owner:9091"}`, "collab", "pass", "")
	if code != http.StatusOK {
		t.Fatalf("valid gid+creds: status = %d, want 200 (body: %s)", code, body)
	}
	var resp struct {
		Revoked        int  `json:"revoked"`
		AlreadyRevoked bool `json:"already_revoked"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("valid gid+creds: invalid JSON %q: %v", body, err)
	}
	if resp.Revoked != 1 {
		t.Fatalf("valid gid+creds: revoked = %d, want exactly 1 (body: %s)", resp.Revoked, body)
	}
	if _, err := os.Stat(localDir); !os.IsNotExist(err) {
		t.Fatalf("valid gid+creds: hosted dir must be removed (stat err: %v)", err)
	}
	if !qt5RowRevoked(t, srv, rpID) {
		t.Fatal("valid gid+creds: row must be marked revoked")
	}

	// Idempotent repeat: same gid again -> 200, revoked=0, already_revoked.
	code, body = qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"global_project_id":"`+qt5RevokeTestGID+`"}`, "collab", "pass", "")
	if code != http.StatusOK {
		t.Fatalf("idempotent repeat: status = %d, want 200 (body: %s)", code, body)
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Revoked != 0 || !resp.AlreadyRevoked {
		t.Fatalf("idempotent repeat: revoked=%d already_revoked=%v, want 0/true (body: %s)", resp.Revoked, resp.AlreadyRevoked, body)
	}
}

func TestQt5RevokeOutsideDataRootRefused(t *testing.T) {
	// LocalPath lives under a DIFFERENT temp root than the pinned data root:
	// valid gid+creds must still refuse and delete nothing (INV-16).
	outsideRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, outsideRoot)
	srv, baseURL, _, rpID, dataRoot := qt5RevokeServer(t, localDir)
	// server_data_dir stays qt5RevokeServer's dataRoot (not outsideRoot).

	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke",
		`{"global_project_id":"`+qt5RevokeTestGID+`"}`, "collab", "pass", "")
	if code != http.StatusBadRequest {
		t.Fatalf("outside data root (%s): status = %d, want 400 (body: %s)", dataRoot, code, body)
	}
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("outside-root path must stay intact, dir gone: %v", err)
	}
	if qt5RowRevoked(t, srv, rpID) {
		t.Fatal("outside-root refusal must not mark the row revoked")
	}
}

func TestQt5RevokeLocalOperatorGateGID(t *testing.T) {
	probeRoot := t.TempDir()
	localDir := qt5MakeHostedDir(t, probeRoot)
	srv, baseURL, cookie, rpID, _ := qt5RevokeServer(t, localDir)
	if err := srv.database.SetSetting("server_data_dir", probeRoot); err != nil {
		t.Fatal(err)
	}
	// Stub the best-effort peer notice: no fake owner is reachable in tests.
	originalNotify := ownerNotifyDo
	defer func() { ownerNotifyDo = originalNotify }()
	ownerNotifyDo = func(revokeNotify) error { return nil }

	// Without the gate cookie the real gateMW must refuse (401).
	code, body := qt5RevokePost(t, baseURL+"/api/remote-projects/revoke-local",
		`{"global_project_id":"`+qt5RevokeTestGID+`"}`, "", "", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("revoke-local without cookie: status = %d, want 401 (body: %s)", code, body)
	}
	if qt5RowRevoked(t, srv, rpID) {
		t.Fatal("revoke-local without cookie must not revoke")
	}

	code, body = qt5RevokePost(t, baseURL+"/api/remote-projects/revoke-local",
		`{"global_project_id":"`+qt5RevokeTestGID+`"}`, "", "", cookie)
	if code != http.StatusOK {
		t.Fatalf("revoke-local with operator cookie: status = %d, want 200 (body: %s)", code, body)
	}
	var resp struct {
		Revoked        int      `json:"revoked"`
		AlreadyRevoked bool     `json:"already_revoked"`
		ServerURLs     []string `json:"server_urls"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("revoke-local: invalid JSON %q: %v", body, err)
	}
	if resp.Revoked != 1 {
		t.Fatalf("revoke-local: revoked = %d, want 1 (body: %s)", resp.Revoked, body)
	}
	if !qt5RowRevoked(t, srv, rpID) {
		t.Fatal("revoke-local: row must be marked revoked")
	}
	if _, err := os.Stat(localDir); !os.IsNotExist(err) {
		t.Fatalf("revoke-local: hosted dir must be removed (stat err: %v)", err)
	}
}
