package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
	"golang.org/x/crypto/bcrypt"
)

// Coverage for the tracer slice of 22.6-B1: a project that arrives via invite
// or share link transfers itself, with no user action anywhere in the path.
//
// The bug this pins had three independent causes, and each one is a separate
// assertion below:
//  1. /api/sync/* authenticates with Basic Auth only, so a remote project
//     created with blank credentials could never pull a byte.
//  2. Nothing pulled a newly accepted project on its own; the browser had to
//     press "Actualizar".
//  3. The browser tried to identify which remote project it had just created
//     by matching server_url+project_id, and a miss was silent.

// TestAutoSyncLoopPullsWithoutUserAction is the tracer: a real owner with real
// files on disk, a real remote project row, and the real loop. Nothing calls
// the pull endpoint. The files must arrive anyway.
func TestAutoSyncLoopPullsWithoutUserAction(t *testing.T) {
	o := newMoveLargeOwner(t)

	// The owner already has content. This is the whole point: the first
	// transfer is the one that must not need a button.
	ownerTree := map[string][]byte{
		"clip.mp4":       []byte("contenido del propietario"),
		"nested/seq.abc": bytes.Repeat([]byte("S"), 4096),
		"nested/b/t.abc": []byte("hijo"),
	}
	for rel, content := range ownerTree {
		full := filepath.Join(o.projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.markAutoSync(t, "clip.mp4", "nested/seq.abc", "nested/b/t.abc")
	o.addCollaboratorClient(t, localDir, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &SyncClient{Database: o.database}
	go client.AutoSyncLoop(ctx, 10*time.Millisecond)

	waitForFiles(t, localDir, ownerTree, 20*time.Second)
}

// TestAutoSyncEligibility pins the eligibility rules. A revoked share, a
// bridge (owned by the other loop) and a credential-less row must all be left
// alone — an unattended loop that overwrites a revoked folder, or retries a 401
// every minute, is worse than the bug it replaced.
//
// Note what is NOT in this table any more: the per-project "Auto-aplicar"
// toggle. It is retired (22.6), so a project with AutoApply=false is now
// eligible, exactly like one with AutoApply=true. How much of the pull lands
// unattended is decided per resource by the owner's marking, inside
// PullChanges, not by the loop's eligibility.
func TestAutoSyncEligibility(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name     string
		rp       *db.RemoteProject
		hasToken bool
		want     bool
	}{
		{"configured share with credentials", &db.RemoteProject{
			ID: 1, ServerURL: "http://owner:8080", ProjectID: 1, LocalPath: "C:\\x",
			Username: "u", Password: "p",
		}, false, true},
		{"retired toggle set to false is still eligible", &db.RemoteProject{
			ID: 2, ServerURL: "http://owner:8080", ProjectID: 2, LocalPath: "C:\\x",
			AutoApply: false, Username: "u", Password: "p",
		}, false, true},
		{"revoked share", &db.RemoteProject{
			ID: 3, ServerURL: "http://owner:8080", ProjectID: 3, LocalPath: "C:\\x",
			Username: "u", Password: "p", RevokedAt: &now,
		}, false, false},
		{"bridge owned by the other loop", &db.RemoteProject{
			ID: 4, ServerURL: "http://owner:8080", ProjectID: 4, LocalPath: "C:\\x",
			Username: "u", Password: "p", IsBridge: true,
		}, false, false},
		{"no credentials cannot authenticate", &db.RemoteProject{
			ID: 5, ServerURL: "http://owner:8080", ProjectID: 5, LocalPath: "C:\\x",
		}, false, false},
		{"token-only share with stored invite token is eligible", &db.RemoteProject{
			ID: 8, ServerURL: "http://owner:8080", ProjectID: 8, LocalPath: "C:\\x",
		}, true, true},
		{"no local folder", &db.RemoteProject{
			ID: 6, ServerURL: "http://owner:8080", ProjectID: 6,
			Username: "u", Password: "p",
		}, false, false},
		{"no server url", &db.RemoteProject{
			ID: 7, ProjectID: 7, LocalPath: "C:\\x",
			Username: "u", Password: "p",
		}, false, false},
	}
	for _, tc := range cases {
		if got := autoSyncEligible(tc.rp, tc.hasToken, false); got != tc.want {
			t.Errorf("%s: autoSyncEligible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAutoSyncEligibleOwnRegisterShape pins 24.15-09 Task 2 Test 1: the
// owner's own-register tracking row (server_url present, LocalPath empty,
// not revoked, not bridge, useless server-name username) is eligible for
// a deferred-only pull when a stored token OR the settings hosted pair
// is usable — and never without any credential, when revoked, or when
// bridge. A joined row (complete pair, no folder) stays ineligible.
func TestAutoSyncEligibleOwnRegisterShape(t *testing.T) {
	now := time.Now()
	ownRegister := func() *db.RemoteProject {
		return &db.RemoteProject{
			ID: 21, ServerURL: "http://custodio:9595", ProjectID: 21,
			Username: "servidofeo", // server display name, empty password
		}
	}
	cases := []struct {
		name      string
		mutate    func(rp *db.RemoteProject)
		hasToken  bool
		hasHosted bool
		want      bool
	}{
		{"own-register with hosted settings pair", func(rp *db.RemoteProject) {}, false, true, true},
		{"own-register with stored token", func(rp *db.RemoteProject) {}, true, false, true},
		{"own-register without any credential", func(rp *db.RemoteProject) {}, false, false, false},
		{"own-register revoked", func(rp *db.RemoteProject) { rp.RevokedAt = &now }, false, true, false},
		{"own-register bridge", func(rp *db.RemoteProject) { rp.IsBridge = true }, false, true, false},
		{"joined complete pair without folder", func(rp *db.RemoteProject) {
			rp.Username, rp.Password = "collab_user", "collab_pass"
		}, false, true, false},
	}
	for _, tc := range cases {
		rp := ownRegister()
		tc.mutate(rp)
		if got := autoSyncEligible(rp, tc.hasToken, tc.hasHosted); got != tc.want {
			t.Errorf("%s: autoSyncEligible = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestPullChangesRefusesConcurrentPull pins the in-flight guard. The auto-sync
// loop and a user pressing "Actualizar" both reach PullChanges; two applies
// over one folder is how a first sync ends up split across .espejosync/inbox
// and .espejosync/download with neither copy complete.
func TestPullChangesRefusesConcurrentPull(t *testing.T) {
	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, rp := o.addCollaboratorClient(t, localDir, nil)
	client := &SyncClient{Database: o.database}

	if !client.beginPull(int64(rp.ID)) {
		t.Fatal("first pull must be allowed")
	}
	if client.beginPull(int64(rp.ID)) {
		t.Fatal("a second concurrent pull of the same project must be refused")
	}
	client.endPull(int64(rp.ID))
	if !client.beginPull(int64(rp.ID)) {
		t.Fatal("pull must be allowed again once the first one finished")
	}
	client.endPull(int64(rp.ID))
}

// TestEnsureSyncCredentialNeverTouchesARealLogin is the safety pin for the
// same-server invite path. The obvious implementation — reuse
// EnsureCollaboratorUser — matches an existing member on (project, folder,
// access) and ROTATES that user's password. If the accepting user were already
// a member of that exact tuple, accepting an invitation would lock them out of
// EspejoSync entirely. This test fails loudly if that ever comes back.
func TestEnsureSyncCredentialNeverTouchesARealLogin(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, ownerID, collabID, _ := setupProject(t, d)

	// The accepting user is already a member of / with rw — the exact tuple
	// EnsureCollaboratorUser would adopt and re-password.
	if err := d.AddProjectMember(projectID, collabID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	before, err := d.GetUserByID(collabID)
	if err != nil {
		t.Fatal(err)
	}

	creds, err := d.EnsureSyncCredential(projectID, "/")
	if err != nil {
		t.Fatal(err)
	}
	if creds.UserID == collabID || creds.UserID == ownerID {
		t.Fatalf("sync credential adopted a real account (user %d)", creds.UserID)
	}

	after, err := d.GetUserByID(collabID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash != before.PasswordHash {
		t.Fatal("accepting an invite changed the real user's password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(after.PasswordHash), []byte("pass")); err != nil {
		t.Fatalf("the real user's original password no longer works: %v", err)
	}

	// The minted secret must actually authenticate: it is what the sync
	// client will present to /api/sync/*.
	minted, err := d.GetUser(creds.Username)
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(minted.PasswordHash), []byte(creds.Password)); err != nil {
		t.Fatalf("the minted credential does not match its stored hash: %v", err)
	}
}

// TestEnsureSyncCredentialIsStable pins the reuse rule: the same project+folder
// must not accumulate a new account on every re-accept, and the secret must be
// STABLE so a copy already stored in a remote_projects row stays valid across
// re-mints. Rotating on every mint desynchronised the bridge credentials and
// produced 401 "invalid credentials" (D-23.5-8'). Different folders still get
// different accounts.
func TestEnsureSyncCredentialIsStable(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, _, _, _ := setupProject(t, d)

	first, err := d.EnsureSyncCredential(projectID, "/footage")
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.EnsureSyncCredential(projectID, "/footage")
	if err != nil {
		t.Fatal(err)
	}
	if first.UserID != second.UserID {
		t.Fatalf("re-accepting created a second account: %d then %d", first.UserID, second.UserID)
	}
	if first.Password != second.Password {
		t.Fatal("the sync secret must be stable across re-mints (no rotation)")
	}
	// The minted secret must actually authenticate.
	minted, err := d.GetUser(second.Username)
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(minted.PasswordHash), []byte(second.Password)); err != nil {
		t.Fatalf("the minted credential does not match its stored hash: %v", err)
	}
	other, err := d.EnsureSyncCredential(projectID, "/audio")
	if err != nil {
		t.Fatal(err)
	}
	if other.UserID == first.UserID {
		t.Fatal("different folders must not share one sync account")
	}
}

// TestSyncCredentialHiddenFromMemberRoster: the machine account is plumbing.
// Listing it as a collaborator the user cannot remove, rename or explain is
// noise, and it would be counted as a member against any quota.
func TestSyncCredentialHiddenFromMemberRoster(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projectID, ownerID, collabID, _ := setupProject(t, d)
	creds, err := d.EnsureSyncCredential(projectID, "/")
	if err != nil {
		t.Fatal(err)
	}
	// The sync account really is a member — it must be, or the pull is denied.
	if err := d.AddProjectMember(projectID, creds.UserID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	members, err := d.GetProjectMembers(projectID, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.UserID == creds.UserID {
			t.Fatalf("sync account %q must not appear in the member roster", m.Username)
		}
	}
	var sawRealUser bool
	for _, m := range members {
		if m.UserID == collabID {
			sawRealUser = true
		}
	}
	if !sawRealUser {
		t.Fatal("hiding the sync account must not hide real members")
	}
}

func waitForFiles(t *testing.T, dir string, want map[string][]byte, budget time.Duration) {
	t.Helper()
	deadline := time.Now().Add(budget)
	for {
		missing := ""
		for rel, content := range want {
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				missing = rel + " (ausente)"
				break
			}
			if !bytes.Equal(got, content) {
				missing = rel + " (contenido distinto)"
				break
			}
		}
		if missing == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("auto-sync no escribió los archivos en %s: %s", budget, missing)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestAutoSyncLoopDetectsLocalChanges (24.19-01-02): el mismo bucle que hace
// pull detecta el delta local y lo deja como draft. La peticion pasa por el mux
// real (registerRoutes) con la cookie de gate real; sin cookie debe dar 401.
// El punto cronologico del test: NINGUN cambio entra en parking sin el boton
// Enviar (INV-04).
func TestAutoSyncLoopDetectsLocalChanges(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	localDir := t.TempDir()
	projectID := int64(99001)

	if err := database.AddRemoteProject("http://owner:9091", "media", projectID,
		localDir, "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, err := database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rp *db.RemoteProject
	for i := range rps {
		if rps[i].ProjectID == projectID {
			rp = &rps[i]
			break
		}
	}
	if rp == nil {
		t.Fatal("remote project de prueba no encontrado")
	}
	if err := database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir
	base := sync.Manifest{"clip.mov": sync.FileMeta{Hash: "hash-base", Size: 3, MTime: 1}}
	if err := database.SetRemoteProjectManifests(int64(rp.ID), "", base.Marshal()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mov"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	// La instantanea inicial se toma de forma sincronica para que el test no
	// dependa de si el tick del bucle llego antes o despues del cambio.
	rpID := int64(rp.ID)
	srv.syncClient.scanWorkspace(rp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.syncClient.AutoSyncLoop(ctx, 10*time.Millisecond)

	clip := filepath.Join(localDir, "clip.mov")
	later := time.Unix(1_700_000_200, 0)
	if err := os.Chtimes(clip, later, later); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clip, []byte("abc-cambio-local"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if n, ok := srv.syncClient.WorkspaceDraftCount(rpID); ok && n >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("AutoSyncLoop no detecto el cambio local del espacio de trabajo")
		}
		time.Sleep(10 * time.Millisecond)
	}

	pending, err := database.GetPendingChanges(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("detectar un cambio local no debe enviarlo: %d filas en parking", len(pending))
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	url := ts.URL + fmt.Sprintf("/api/remote-projects/%d/local-changes", rp.ID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /local-changes con gate real: status=%d", resp.StatusCode)
	}
	var body struct {
		Count   int `json:"count"`
		Changes []struct {
			Path string `json:"path"`
		} `json:"changes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Count < 1 || len(body.Changes) == 0 {
		t.Fatalf("el contador de cambios sin enviar debe ser >=1: %+v", body)
	}

	unauth, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sin cookie de gate se esperaba 401, got %d", unauth.StatusCode)
	}
}

func TestAutoSyncIntervalHotApply(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	op, err := database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetSetting("operator_user_id", fmt.Sprintf("%d", op.ID)); err != nil {
		t.Fatal(err)
	}

	localDir := t.TempDir()
	projectID := int64(99101)
	if err := database.AddRemoteProject("http://owner:9091", "media", projectID, localDir, "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, err := database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rp *db.RemoteProject
	for i := range rps {
		if rps[i].ProjectID == projectID {
			rp = &rps[i]
			break
		}
	}
	if rp == nil {
		t.Fatal("remote project not found")
	}
	if err := database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir
	base := sync.Manifest{"clip.mov": sync.FileMeta{Hash: "hash-base", Size: 3, MTime: 1}}
	if err := database.SetRemoteProjectManifests(int64(rp.ID), "", base.Marshal()); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(localDir, "clip.mov")
	if err := os.WriteFile(clip, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Initialize watcher baseline synchronously so the test does not depend on
	// whether the loop's first tick races the local mutation.
	srv.syncClient.scanWorkspace(rp)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Long boot interval: without hot-apply the sweep ticker would not fire again for 1h.
	go srv.syncClient.AutoSyncLoop(ctx, 1*time.Hour)

	// Make a local change after the initial sweep established baseline.
	later := time.Unix(1_700_000_200, 0)
	if err := os.Chtimes(clip, later, later); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clip, []byte("abc-cambio-local"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Capture sweep timestamp recorded by the initial sweep.
	deadlineInit := time.Now().Add(2 * time.Second)
	for {
		if ts, _ := srv.syncClient.SweepSnapshot(); !ts.IsZero() {
			break
		}
		if time.Now().After(deadlineInit) {
			t.Fatal("initial sweep did not record timestamp")
		}
		time.Sleep(10 * time.Millisecond)
	}
	before, _ := srv.syncClient.SweepSnapshot()

	// Hot-apply through the real mux with operator gate cookie (no loop/process restart).
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	body := bytes.NewBufferString(`{"seconds":1}`)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/settings/autosync-interval", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST autosync-interval: got %d want 200", resp.StatusCode)
	}

	// Observe new cadence: a full sweep must happen within the new cadence (no restart).
	deadline := time.Now().Add(8 * time.Second)
	for {
		after, _ := srv.syncClient.SweepSnapshot()
		if after.After(before) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("autosync interval hot-apply did not trigger a sweep at the new cadence")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestAutoSyncIntervalValidation(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	op, err := database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetSetting("operator_user_id", fmt.Sprintf("%d", op.ID)); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	for _, sec := range []int{0, 3601} {
		body := bytes.NewBufferString(fmt.Sprintf(`{"seconds":%d}`, sec))
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/settings/autosync-interval", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("seconds=%d: got %d want 400", sec, resp.StatusCode)
		}
	}

	// non-operator: valid gate cookie but user is not operator (seam pattern).
	nonOp, err := database.CreateUser("intruso", "pass2", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	guardMux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, nonOp.ID))
		})
	}
	guardMux.Handle("/api/settings/autosync-interval", guard(http.HandlerFunc(srv.handleAutoSyncIntervalEndpoint)))
	ts2 := httptest.NewServer(guardMux)
	defer ts2.Close()

	for _, method := range []string{http.MethodPost, http.MethodGet} {
		var body *bytes.Buffer
		if method == http.MethodPost {
			body = bytes.NewBufferString(`{"seconds":30}`)
		} else {
			body = bytes.NewBufferString("")
		}
		req, err := http.NewRequest(method, ts2.URL+"/api/settings/autosync-interval", body)
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
		}
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s non-operator: got %d want 403", method, resp.StatusCode)
		}
	}
}

func TestAutoSyncIntervalMeasurement(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	op, err := database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetSetting("operator_user_id", fmt.Sprintf("%d", op.ID)); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.syncClient.AutoSyncLoop(ctx, 10*time.Millisecond)

	deadline := time.Now().Add(2 * time.Second)
	for {
		if ts, _ := srv.syncClient.SweepSnapshot(); !ts.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sweep did not run")
		}
		time.Sleep(10 * time.Millisecond)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	tsrv := httptest.NewServer(mux)
	defer tsrv.Close()
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodGet, tsrv.URL+"/api/settings/autosync-interval", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d want 200", resp.StatusCode)
	}
	var body map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if v, ok := body["autosync_interval_seconds"].(float64); !ok || int(v) != 30 {
		t.Fatalf("autosync_interval_seconds=%v want 30", body["autosync_interval_seconds"])
	}
	ago, okAgo := body["last_sweep_ago_seconds"].(float64)
	next, okNext := body["next_sweep_in_seconds"].(float64)
	if !okAgo || !okNext {
		t.Fatalf("missing measurement fields: %+v", body)
	}
	if int(ago) < 0 {
		t.Fatalf("last_sweep_ago_seconds negative: %v", ago)
	}
	if int(next) < 0 {
		t.Fatalf("next_sweep_in_seconds negative: %v", next)
	}
	if int(next) > 30 {
		t.Fatalf("next_sweep_in_seconds too large: %v", next)
	}
}

func TestAutoSyncImmediatePullWakesLoop(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	localDir := t.TempDir()
	projectID := int64(99102)
	if err := database.AddRemoteProject("http://owner:9091", "media", projectID, localDir, "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, err := database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rp *db.RemoteProject
	for i := range rps {
		if rps[i].ProjectID == projectID {
			rp = &rps[i]
			break
		}
	}
	if rp == nil {
		t.Fatal("remote project not found")
	}
	if err := database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir
	base := sync.Manifest{"clip.mov": sync.FileMeta{Hash: "hash-base", Size: 3, MTime: 1}}
	if err := database.SetRemoteProjectManifests(int64(rp.ID), "", base.Marshal()); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(localDir, "clip.mov")
	if err := os.WriteFile(clip, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv.syncClient.scanWorkspace(rp) // baseline
	later := time.Unix(1_700_000_300, 0)
	if err := os.Chtimes(clip, later, later); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clip, []byte("abc-cambio-local"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.syncClient.AutoSyncLoop(ctx, 1*time.Hour)
	time.Sleep(50 * time.Millisecond)

	srv.syncClient.RequestImmediatePull(int64(rp.ID))

	deadline := time.Now().Add(5 * time.Second)
	for {
		if n, ok := srv.syncClient.WorkspaceDraftCount(int64(rp.ID)); ok && n >= 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("RequestImmediatePull did not wake autoSyncOne promptly")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func TestRequestImmediatePullForProjectMatchesGlobalID(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	d, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := d.CreateProject("p1", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := d.CreateProject("p2", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Row A: tracks p1 by global id (correct match). project_id == p1.ID.
	if err := d.AddRemoteProject("http://owner:9091", "p1-remote", p1.ID, t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	// Row B: tracks p2 (different global) with its own project_id.
	if err := d.AddRemoteProject("http://owner:9091", "p2-remote", p2.ID, t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}

	// Row C: colliding numeric namespace case - remote project_id equals p1.ID
	// but global_project_id belongs to p2. Old code would wrongly wake this row.
	// Different server_url avoids the (server_url, project_id) unique constraint
	// while preserving the numeric ProjectID collision.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`INSERT INTO remote_projects (server_url, project_id, global_project_id, project_name, folder_path, access, username, password, tailcat_addr, tailcat_port) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"http://other-owner:9091", p1.ID, p2.GlobalID, "collision", t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}

	rps, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rowAID, rowBID, rowCID int64
	for i := range rps {
		switch rps[i].ProjectName {
		case "p1-remote":
			rowAID = int64(rps[i].ID)
		case "p2-remote":
			rowBID = int64(rps[i].ID)
		case "collision":
			rowCID = int64(rps[i].ID)
		}
	}
	if rowAID == 0 || rowBID == 0 || rowCID == 0 {
		t.Fatalf("missing rows: A=%d B=%d C=%d", rowAID, rowBID, rowCID)
	}

	c := &SyncClient{Database: d, pullNow: make(chan int64, 8)}
	c.RequestImmediatePullForProject(p1.ID)

	var got []int64
drain:
	for {
		select {
		case id := <-c.pullNow:
			got = append(got, id)
		default:
			break drain
		}
	}
	if len(got) != 1 || got[0] != rowAID {
		t.Fatalf("expected only row A (%d) enqueued, got %v (B=%d C=%d)", rowAID, got, rowBID, rowCID)
	}
}

func TestRequestImmediatePullForProjectNoGlobalIDNoFallback(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	d, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := d.CreateProject("p1", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Add a remote row that collides numerically with p1.
	if err := d.AddRemoteProject("http://owner:9091", "collider", p1.ID, t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}

	// Remove global_id from the local project to force the no-fallback path.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`UPDATE projects SET global_id = '' WHERE id = ?`, p1.ID); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d, pullNow: make(chan int64, 8)}
	c.RequestImmediatePullForProject(p1.ID)

	select {
	case id := <-c.pullNow:
		t.Fatalf("expected no wakeup without global_id, got rp=%d", id)
	default:
	}
}

// TestRequestImmediatePullForGlobalProjectHostedRow (WR-02, 25.5 review):
// hosted-shaped regression. A hosted push resolves the hosted project's gid,
// which DIFFERS from the same-int local canonical-copy project's gid. The
// numeric-project wake (RequestImmediatePullForProject) resolves the local
// row's gid and therefore wakes the local-tracking row, never the hosted
// row; waking by the resolved gid must wake the hosted row and no other.
func TestRequestImmediatePullForGlobalProjectHostedRow(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	d, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Local canonical-copy project (its own gid) and the hosted project
	// (a different gid) that shares the same numeric id namespace.
	p1, err := d.CreateProject("p1", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := d.CreateProject("hosted", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	hostedGID := p2.GlobalID
	if hostedGID == "" || hostedGID == p1.GlobalID {
		t.Fatalf("test setup needs distinct gids: p1=%q hosted=%q", p1.GlobalID, hostedGID)
	}

	// Hosted row: project_id collides numerically with p1, but its global
	// identity is the hosted project's gid (signed invite binding).
	if err := d.AddRemoteProject("http://custodian:9091", "hosted-row", p1.ID, t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	// Local-tracking row: tracks p1 by p1's own gid.
	if err := d.AddRemoteProject("http://owner:9091", "local-tracking", p1.ID, t.TempDir(), "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var hostedRowID, localRowID int64
	for i := range rps {
		switch rps[i].ProjectName {
		case "hosted-row":
			hostedRowID = int64(rps[i].ID)
		case "local-tracking":
			localRowID = int64(rps[i].ID)
		}
	}
	if hostedRowID == 0 || localRowID == 0 {
		t.Fatalf("missing rows: hosted=%d local=%d", hostedRowID, localRowID)
	}
	if err := d.SetRemoteProjectGlobalID(hostedRowID, hostedGID); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d, pullNow: make(chan int64, 8)}
	drain := func() []int64 {
		var got []int64
	drain:
		for {
			select {
			case id := <-c.pullNow:
				got = append(got, id)
			default:
				break drain
			}
		}
		return got
	}

	// The numeric-project wake resolves p1's gid: it must wake ONLY the
	// local-tracking row — pinning the hosted gap WR-02 closes below.
	c.RequestImmediatePullForProject(p1.ID)
	if got := drain(); len(got) != 1 || got[0] != localRowID {
		t.Fatalf("numeric wake: expected only local-tracking (%d), got %v (hosted=%d)", localRowID, got, hostedRowID)
	}

	// The identity-resolved wake (what handlePush now passes for a hosted
	// push) must wake ONLY the hosted row.
	c.RequestImmediatePullForGlobalProject(hostedGID)
	if got := drain(); len(got) != 1 || got[0] != hostedRowID {
		t.Fatalf("gid wake: expected only hosted row (%d), got %v (local=%d)", hostedRowID, got, localRowID)
	}

	// Empty/blank gid is a no-op (fail-closed, no numeric fallback).
	c.RequestImmediatePullForGlobalProject("")
	c.RequestImmediatePullForGlobalProject("   ")
	if got := drain(); len(got) != 0 {
		t.Fatalf("blank gid must wake nothing, got %v", got)
	}
}
