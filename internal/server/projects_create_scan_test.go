package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	stdsync "sync"
	"testing"
	"time"

	"espejosync/internal/sync"
)

// withProjectManifestFn swaps the project-tree scan seam for the duration of a
// test and restores it on cleanup. Production code is untouched; handleCreate
// keeps calling scanProjectTree byte-for-byte (D-24.9-26/27).
func withProjectManifestFn(t *testing.T, fn func(string, sync.Manifest) (sync.Manifest, error)) {
	t.Helper()
	previous := computeManifestFn
	computeManifestFn = fn
	t.Cleanup(func() { computeManifestFn = previous })
}

// TestHandleCreateProjectCreatedWhenScanFails pins the fail-soft contract:
// a scan error is logged, never propagated into a rollback or a non-201. The
// project row and its owner membership exist before the scan starts, so a
// client that gives up on a slow scan still has a created project to reconcile.
func TestHandleCreateProjectCreatedWhenScanFails(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("scan_fail_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	withProjectManifestFn(t, func(string, sync.Manifest) (sync.Manifest, error) {
		return nil, errors.New("simulated manifest scan failure")
	})

	h := &ProjectsHandler{Database: d, StorageRoot: t.TempDir()}
	body := `{"name":"scan-fail","description":"","storage_path":""}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/projects", body, owner.ID, "application/json"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("scan failure must not block 201: got %d (%s)", rec.Code, rec.Body.String())
	}

	var created struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		StoragePath string `json:"storage_path"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("invalid create response %q: %v", rec.Body.String(), err)
	}
	if created.ID == 0 || created.Name != "scan-fail" {
		t.Fatalf("unexpected create response: %+v", created)
	}

	got, err := d.GetProject(created.ID)
	if err != nil {
		t.Fatalf("project row must survive a failed scan: %v", err)
	}
	if got.OwnerID != owner.ID || got.Name != "scan-fail" {
		t.Errorf("persisted project = %+v, want owner %d name scan-fail", got, owner.ID)
	}
	if got.MemberCount != 1 {
		t.Errorf("AddProjectMember must run before the scan; member_count = %d, want 1", got.MemberCount)
	}
}

// TestHandleCreateMkdirFailAlsoReturns201 exercises the fail-soft path without
// any seam: a storage root that is a regular file makes scanProjectTree's
// MkdirAll fail. The project row and 201 must still be produced.
func TestHandleCreateMkdirFailAlsoReturns201(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("mkdir_fail_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &ProjectsHandler{Database: d, StorageRoot: blocker}
	body := `{"name":"mkdir-fail","description":"","storage_path":""}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/projects", body, owner.ID, "application/json"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("MkdirAll failure must not block 201: got %d (%s)", rec.Code, rec.Body.String())
	}
	projects, err := d.ListProjects(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range projects {
		if p.Name == "mkdir-fail" {
			found = true
			break
		}
	}
	if !found {
		t.Error("project row missing after a failed MkdirAll in the scan")
	}
}

// TestHandleCreateSlowScanEventual201 proves the row is committed while the
// scan is still blocked, and that a 201 is written even if the client has
// aborted (context cancelled) before the scan completes. This is the backend
// half of the frontend reconciliation contract: a local timeout is not a
// server-side failure.
func TestHandleCreateSlowScanEventual201(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("slow_scan_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var once stdsync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()

	withProjectManifestFn(t, func(string, sync.Manifest) (sync.Manifest, error) {
		close(entered)
		<-release
		return sync.Manifest{}, nil
	})

	h := &ProjectsHandler{Database: d, StorageRoot: t.TempDir()}
	req := reqWithUser("POST", "/api/projects", `{"name":"slow-scan","description":"","storage_path":""}`, owner.ID, "application/json")
	// Derive the cancellable context from the request context so the injected
	// UserIDKey survives — otherwise the handler sees user 0.
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(rec, req)
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("scan seam was never entered")
	}

	// The project row and its membership exist BEFORE the scan finishes.
	projects, err := d.ListProjects(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	for _, p := range projects {
		if p.Name == "slow-scan" {
			id = p.ID
			if p.MemberCount != 1 {
				t.Errorf("member_count = %d while scan is blocked, want 1", p.MemberCount)
			}
			break
		}
	}
	if id == 0 {
		t.Fatal("project row must be present while the scan is still running")
	}

	// Client gives up (local timeout / abort) while the server keeps scanning.
	cancel()
	unblock()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handleCreate did not finish after the scan was released")
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("201 must be written even after client abort: got %d (%s)", rec.Code, rec.Body.String())
	}
	got, err := d.GetProject(id)
	if err != nil {
		t.Fatalf("project must remain after an aborted slow scan: %v", err)
	}
	if got.ID != id || got.Name != "slow-scan" {
		t.Errorf("persisted project = %+v, want id %d", got, id)
	}
}

// TestHandleCreateInvalidInputKeepsNoProject pins the honest-error side:
// malformed JSON, a missing name and an invalid storage path are 400s and
// never create a project row (the frontend must keep the modal open).
func TestHandleCreateInvalidInputKeepsNoProject(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("bad_input_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	h := &ProjectsHandler{Database: d, StorageRoot: t.TempDir()}

	cases := map[string]string{
		"malformed json":   `{"name":`,
		"missing name":     `{"name":"","description":"","storage_path":""}`,
		"nonexistent path": `{"name":"bad","description":"","storage_path":` + jsonString(filepath.Join(t.TempDir(), "nope")) + `}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, reqWithUser("POST", "/api/projects", body, owner.ID, "application/json"))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("got %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
	projects, err := d.ListProjects(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 0 {
		t.Errorf("invalid requests must not create projects; got %d", len(projects))
	}
}

// TestHandleCreateDBFailureReturns500 makes CreateProject fail by closing the
// database, verifying a real server error is a 500 and not a false success.
func TestHandleCreateDBFailureReturns500(t *testing.T) {
	d := newTestDB(t)
	owner, err := d.CreateUser("db_fail_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	h := &ProjectsHandler{Database: d, StorageRoot: t.TempDir()}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/projects", `{"name":"db-fail","description":"","storage_path":""}`, owner.ID, "application/json"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("closed DB: got %d, want 500 (%s)", rec.Code, rec.Body.String())
	}
}

// TestHandleCreateProjectThroughRealMux exercises the route and the real gate
// cookie (not a handler-only call): no cookie is 401, a valid cookie is 201 and
// the created project shows up in GET /api/projects through the same mux. This
// is the same path the reconciling frontend uses.
func TestHandleCreateProjectThroughRealMux(t *testing.T) {
	srv := bootReadinessServer(t)
	d := srv.database
	owner, err := d.CreateUser("mux_create_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"mux-created","description":"via mux","storage_path":""}`

	// No gate cookie → the real GateMiddleware refuses before the handler runs.
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, httptest.NewRequest("POST", "/api/projects", strings.NewReader(body)))
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: got %d, want 401 (%s)", denied.Code, denied.Body.String())
	}

	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	authed := func(method, url, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, url, strings.NewReader(payload))
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	created := authed("POST", "/api/projects", body)
	if created.Code != http.StatusCreated {
		t.Fatalf("with cookie: got %d, want 201 (%s)", created.Code, created.Body.String())
	}
	var project struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	if project.ID == 0 || project.Name != "mux-created" {
		t.Fatalf("unexpected create response: %+v", project)
	}

	// The same GET the frontend calls for reconciliation must see exactly this
	// project, with its name and (empty) storage_path.
	listed := authed("GET", "/api/projects", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list: got %d, want 200 (%s)", listed.Code, listed.Body.String())
	}
	var projects []struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		StoragePath string `json:"storage_path"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &projects); err != nil {
		t.Fatal(err)
	}
	matches := 0
	for _, p := range projects {
		if p.ID == project.ID {
			matches++
			if p.Name != "mux-created" {
				t.Errorf("listed name = %q", p.Name)
			}
		}
	}
	if matches != 1 {
		t.Errorf("GET /api/projects matched %d projects by id, want exactly 1", matches)
	}
}
