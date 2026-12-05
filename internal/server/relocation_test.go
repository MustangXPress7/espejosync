package server

// 22.11-05 (D-10 rollout, D-11): fail-closed save-path validation for every
// handler persisting a hand-typed location, plus the D-11 relocate mode and
// the guarded app-close endpoint.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// mustAcceptDir creates a real directory for accept/join save paths: the
// handlers are fail-closed since 22.11-05, so tests bring their own folder
// like the picker guarantees in production.
func mustAcceptDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func relocateTestServer(t *testing.T) (*Server, int64) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	user, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(user.ID, 10)); err != nil {
		t.Fatal(err)
	}
	return &Server{database: d}, user.ID
}

func TestProjectLocation_RelocateMode(t *testing.T) {
	s, userID := relocateTestServer(t)
	proj, err := s.database.CreateProject("reloc", "", "", userID)
	if err != nil {
		t.Fatal(err)
	}
	put := func(body map[string]interface{}) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		s.handleProjectLocation(rec, reqWithUser("PUT", "/api/projects/location", string(b), userID, "application/json"))
		return rec
	}

	// Plain save of a missing leaf fails closed with the UI-SPEC copy.
	missing := filepath.Join(t.TempDir(), "no-existe")
	rec := put(map[string]interface{}{"project_id": proj.ID, "location": missing})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing leaf without relocate: expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("no existe en el servidor")) {
		t.Fatalf("missing leaf must carry the UI-SPEC copy, got %s", rec.Body.String())
	}

	// Relocate mode stores the same missing leaf: the user creates it by
	// hand after the app closes.
	rec = put(map[string]interface{}{"project_id": proj.ID, "location": missing, "relocate": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("missing leaf with relocate: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	stored, err := s.database.GetProjectByID(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	absMissing, _ := filepath.Abs(missing)
	// The stored path is canonicalized (ResolvePath resolves the existing
	// ancestors, e.g. 8.3 short names on Windows) — resolve the existing
	// parent the same way for the comparison.
	parentCanon, _ := filepath.EvalSymlinks(filepath.Dir(absMissing))
	wantMissing := filepath.Join(parentCanon, filepath.Base(absMissing))
	if stored.StoragePath != wantMissing {
		t.Fatalf("storage_path = %q, want %q", stored.StoragePath, wantMissing)
	}

	// Plain save of an existing dir still works.
	existing := mustAcceptDir(t, "existe")
	rec = put(map[string]interface{}{"project_id": proj.ID, "location": existing})
	if rec.Code != http.StatusOK {
		t.Fatalf("existing dir: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRemoteProjectsPUT_LocationValidation(t *testing.T) {
	s, userID := relocateTestServer(t)
	if err := s.database.AddRemoteProject("http://owner:9091", "venus", 2, "/", "rw", "collab", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := s.database.GetRemoteProject("http://owner:9091", 2)
	if err != nil {
		t.Fatal(err)
	}
	put := func(body map[string]interface{}) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		s.handleRemoteProjects(rec, reqWithUser("PUT", "/api/remote-projects", string(b), userID, "application/json"))
		return rec
	}

	missing := filepath.Join(t.TempDir(), "no-existe")
	if rec := put(map[string]interface{}{"id": rp.ID, "local_path": missing}); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing leaf without relocate: expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := put(map[string]interface{}{"id": rp.ID, "local_path": missing, "relocate": true}); rec.Code != http.StatusOK {
		t.Fatalf("missing leaf with relocate: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	existing := mustAcceptDir(t, "existe")
	if rec := put(map[string]interface{}{"id": rp.ID, "local_path": existing}); rec.Code != http.StatusOK {
		t.Fatalf("existing dir: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRemoteProjectsPOST_JoinRejectsMissing(t *testing.T) {
	s, userID := relocateTestServer(t)
	body, _ := json.Marshal(map[string]interface{}{
		"server_url":   "http://owner:9091",
		"project_id":   3,
		"project_name": "marte",
		"folder_path":  "/",
		"access":       "rw",
		"username":     "collab",
		"password":     "p",
		"local_path":   filepath.Join(t.TempDir(), "no-existe"),
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("POST", "/api/remote-projects", string(body), userID, "application/json"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("join with missing folder: expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("no existe en el servidor")) {
		t.Fatalf("join rejection must carry the UI-SPEC copy, got %s", rec.Body.String())
	}
}

func TestAcceptShare_RejectsMissingFolder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, err := d.CreateUser("op", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	share, err := d.CreateIncomingShare("tok", "PC-A", "http://owner:9091", 9, "venus", "/", "rw", time.Now().Add(30*time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": filepath.Join(t.TempDir(), "no-existe"),
	})
	rec := httptest.NewRecorder()
	(&NetworkHandler{database: d}).handleAcceptShare(rec, httptest.NewRequest("POST", "/api/network/shares/accept", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("accept with missing folder: expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("no existe en el servidor")) {
		t.Fatalf("accept rejection must carry the UI-SPEC copy, got %s", rec.Body.String())
	}
}

func TestCleanShareFolderPath(t *testing.T) {
	cases := []struct {
		in    string
		want  string
		valid bool
	}{
		{"/", "/", true},
		{"/footage", "/footage", true},
		{"/footage/", "/footage", true},
		{"/a//b", "/a/b", true},
		{"", "", false},
		{"footage", "", false},
		{"/../evil", "", false},
		{"/a/../../evil", "", false},
		{"/a/./b", "/a/b", true},
	}
	for _, c := range cases {
		got, ok := cleanShareFolderPath(c.in)
		if ok != c.valid || (ok && got != c.want) {
			t.Errorf("cleanShareFolderPath(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.valid)
		}
	}
}

func TestShareRequest_RejectsEscapingFolder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("venus", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{
		"peer_ip":     "192.168.1.50",
		"peer_port":   9091,
		"project_id":  proj.ID,
		"folder_path": "/../evil",
		"access":      "rw",
	})
	rec := httptest.NewRecorder()
	(&NetworkHandler{database: d}).handleShare(rec, reqWithUser("POST", "/api/network/share-request", string(body), owner.ID, "application/json"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("escaping folder: expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAppClose_Contract(t *testing.T) {
	s, userID := relocateTestServer(t)

	// Wrong method fails.
	rec := httptest.NewRecorder()
	s.handleAppClose(rec, reqWithUser("GET", "/api/app/close", "", userID, ""))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: expected 405, got %d", rec.Code)
	}

	// Non-operator fails, and the process survives.
	other, err := s.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	s.handleAppClose(rec, reqWithUser("POST", "/api/app/close", "{}", other.ID, "application/json"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-operator POST: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	// Operator POST answers 200 and schedules the exit (stubbed here).
	oldExit, oldDelay := appExit, appCloseDelay
	var exited atomic.Int32
	appExit = func(int) { exited.Add(1) }
	appCloseDelay = 5 * time.Millisecond
	defer func() { appExit, appCloseDelay = oldExit, oldDelay }()
	rec = httptest.NewRecorder()
	s.handleAppClose(rec, reqWithUser("POST", "/api/app/close", "{}", userID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("operator POST: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for exited.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if exited.Load() != 1 {
		t.Fatal("operator POST must schedule exactly one process exit")
	}
}


