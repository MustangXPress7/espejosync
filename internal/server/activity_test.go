package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Activity contract coverage for plan 22-03 (R22-01): the activity list is the
// notification widget's single source — it carries the CALLING principal's
// unread count, and its pagination bounds are locked here so they cannot
// regress unnoticed.

type activityResp struct {
	Activities []db.Activity `json:"activities"`
	Unread     int           `json:"unread"`
}

func newActivityFixture(t *testing.T) (*db.Database, *ActivityHandler, int64, int64) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	alice, err := d.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := d.CreateUser("bob", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	return d, &ActivityHandler{Database: d}, alice.ID, bob.ID
}

// logActivities writes n activity rows inside one transaction so large
// fixtures stay fast; SQLite's CURRENT_TIMESTAMP has second resolution, so
// the tests below never rely on tie-breaking inside one fixture.
func logActivities(t *testing.T, d *db.Database, userID int64, n int) {
	t.Helper()
	if err := d.WithTx(func(tx *sql.Tx) error {
		for i := 0; i < n; i++ {
			if err := d.LogActivity(userID, "test_event",
				fmt.Sprintf("p%04d.txt", i), fmt.Sprintf("row %d", i), tx); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func fetchActivity(t *testing.T, h *ActivityHandler, userID int64, query string) activityResp {
	t.Helper()
	req := reqWithUser("GET", "/api/activity"+query, "", userID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/activity%s failed: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp activityResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid activity JSON: %v (%s)", err, rec.Body.String())
	}
	return resp
}

// TestActivityBadgeRouteRemoved proves the badge has exactly one source: the
// count-only route is gone and the count travels on the activity list
// response, computed for the calling principal.
func TestActivityBadgeRouteRemoved(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/api/activity/unread", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("the count-only badge route must be gone; got %d (%s)", rec.Code, rec.Body.String())
	}

	// The list endpoint carries the calling user's own unread count.
	req2 := httptest.NewRequest("GET", "/api/activity", nil)
	req2.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("activity list failed: %d %s", rec2.Code, rec2.Body.String())
	}
	var resp activityResp
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid activity JSON: %v (%s)", err, rec2.Body.String())
	}
	if resp.Unread != 0 {
		t.Fatalf("expected unread 0 for a fresh user, got %d", resp.Unread)
	}
}

// TestActivityDefaultPageSize locks the default page when no limit is given.
func TestActivityDefaultPageSize(t *testing.T) {
	d, h, alice, _ := newActivityFixture(t)
	logActivities(t, d, alice, 60)

	resp := fetchActivity(t, h, alice, "")
	if len(resp.Activities) != 50 {
		t.Fatalf("default page size must be 50, got %d", len(resp.Activities))
	}
	if resp.Unread != 60 {
		t.Fatalf("fresh user's unread must count every row, got %d", resp.Unread)
	}
}

// TestActivityLimitClamped locks the clamp: a limit above the accepted
// maximum is not honoured — the default page applies — while the exact
// maximum and every value under it are honoured.
func TestActivityLimitClamped(t *testing.T) {
	d, h, alice, _ := newActivityFixture(t)
	logActivities(t, d, alice, 250)

	for _, tc := range []struct {
		limit string
		want  int
	}{
		{"500", 50},  // above the accepted maximum: clamped, not honoured
		{"999", 50},  // absurd values must never widen the page
		{"200", 200}, // the accepted maximum itself is honoured
		{"25", 25},   // an in-range value is honoured
		{"0", 50},    // zero is out of range: default applies
		{"-3", 50},   // negative is out of range: default applies
	} {
		resp := fetchActivity(t, h, alice, "?limit="+tc.limit)
		if len(resp.Activities) != tc.want {
			t.Fatalf("limit=%s: expected %d rows, got %d", tc.limit, tc.want, len(resp.Activities))
		}
	}
}

// TestActivityNegativeOffsetFirstPage locks that a negative offset yields the
// first page, byte-identical in row composition to offset=0.
func TestActivityNegativeOffsetFirstPage(t *testing.T) {
	d, h, alice, _ := newActivityFixture(t)
	logActivities(t, d, alice, 30)

	first := fetchActivity(t, h, alice, "?limit=10&offset=0")
	negative := fetchActivity(t, h, alice, "?limit=10&offset=-5")
	if len(first.Activities) != 10 || len(negative.Activities) != 10 {
		t.Fatalf("expected 10 rows per page, got %d and %d", len(first.Activities), len(negative.Activities))
	}
	for i := range first.Activities {
		if first.Activities[i].ID != negative.Activities[i].ID {
			t.Fatalf("negative offset must yield the first page: row %d differs (%d vs %d)",
				i, first.Activities[i].ID, negative.Activities[i].ID)
		}
	}
}

// TestActivityEmptyListEmptyArray locks the encoding: a user with no activity
// receives an empty array, never null.
func TestActivityEmptyListEmptyArray(t *testing.T) {
	_, h, alice, _ := newActivityFixture(t)

	req := reqWithUser("GET", "/api/activity", "", alice, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("activity list failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !json.Valid([]byte(body)) {
		t.Fatalf("invalid JSON: %s", body)
	}
	if _, ok := func() (struct{}, bool) {
		var probe struct {
			Activities []db.Activity `json:"activities"`
		}
		if err := json.Unmarshal([]byte(body), &probe); err != nil {
			t.Fatalf("invalid activity JSON: %v (%s)", err, body)
		}
		if probe.Activities == nil {
			return struct{}{}, false
		}
		return struct{}{}, true
	}(); !ok {
		t.Fatalf("empty activity list must serialize as [], got null: %s", body)
	}
}

// TestActivityUnreadCallingPrincipal locks the scoping: the unread count
// served to a caller is that caller's own unseen-row count and never another
// principal's — one user marking rows seen does not change anyone else's
// badge.
func TestActivityUnreadCallingPrincipal(t *testing.T) {
	d, h, alice, bob := newActivityFixture(t)
	logActivities(t, d, alice, 5)
	logActivities(t, d, bob, 3)

	// Nobody has seen anything: both callers count every row.
	if resp := fetchActivity(t, h, alice, ""); resp.Unread != 8 {
		t.Fatalf("alice's unread must be 8, got %d", resp.Unread)
	}
	if resp := fetchActivity(t, h, bob, ""); resp.Unread != 8 {
		t.Fatalf("bob's unread must be 8, got %d", resp.Unread)
	}

	// Alice marks everything seen: her count drops, bob's does not move.
	if err := d.MarkAllAsSeen(alice); err != nil {
		t.Fatal(err)
	}
	if resp := fetchActivity(t, h, alice, ""); resp.Unread != 0 {
		t.Fatalf("alice's unread after mark-all-seen must be 0, got %d", resp.Unread)
	}
	if resp := fetchActivity(t, h, bob, ""); resp.Unread != 8 {
		t.Fatalf("bob's unread must be unaffected by alice's seen marks, got %d", resp.Unread)
	}
}

// TestActivityPagesDisjointExhaustive locks pagination: a limit-plus-offset
// pair returns disjoint pages that together cover the whole set.
func TestActivityPagesDisjointExhaustive(t *testing.T) {
	d, h, alice, _ := newActivityFixture(t)
	logActivities(t, d, alice, 30)

	page1 := fetchActivity(t, h, alice, "?limit=20&offset=0")
	page2 := fetchActivity(t, h, alice, "?limit=20&offset=20")
	if len(page1.Activities) != 20 || len(page2.Activities) != 10 {
		t.Fatalf("expected pages of 20 and 10 rows, got %d and %d", len(page1.Activities), len(page2.Activities))
	}

	seen := map[int64]bool{}
	for _, a := range page1.Activities {
		if seen[a.ID] {
			t.Fatalf("row %d appears twice across pages", a.ID)
		}
		seen[a.ID] = true
	}
	for _, a := range page2.Activities {
		if seen[a.ID] {
			t.Fatalf("pages overlap on row %d", a.ID)
		}
		seen[a.ID] = true
	}
	if len(seen) != 30 {
		t.Fatalf("pages must cover all 30 rows exactly once, covered %d", len(seen))
	}
}

// TestUnreadCountMatchesActivityList verifies the unread badge equals the
// total number of rows the activity list returns for the same user across
// all pages. This is the parity test for GAP 3: the count query must apply
// the same users join as the list query so rows with no matching user
// (user_id = 0) are neither listed nor counted.
func TestUnreadCountMatchesActivityList(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Create test users
	alice, err := d.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := d.CreateUser("bob", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Seed activity rows covering all disagreement cases:
	// 1. Row attributed to alice (should be listed and counted for alice)
	// 2. Row attributed to bob (should be listed and counted for alice)
	// 3. Row attributed to user_id = 0 (should be NEITHER listed NOR counted for anyone)
	// 4. Row attributed to alice but already seen by alice (should not be counted for alice)
	// 5. Row attributed to alice but seen by bob (should be counted for alice)
	if err := d.WithTx(func(tx *sql.Tx) error {
		if err := d.LogActivity(alice.ID, "test_event", "alice1.txt", "row 1", tx); err != nil {
			return err
		}
		if err := d.LogActivity(bob.ID, "test_event", "bob1.txt", "row 2", tx); err != nil {
			return err
		}
		if err := d.LogActivity(0, "test_event", "ghost.txt", "ghost row", tx); err != nil {
			return err
		}
		if err := d.LogActivity(alice.ID, "test_event", "alice2.txt", "row 4", tx); err != nil {
			return err
		}
		if err := d.LogActivity(alice.ID, "test_event", "alice3.txt", "row 5", tx); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Fetch all activities to get their IDs for marking as seen
	allActivities, err := d.GetActivity(alice.ID, 100, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}

	// Map path to activity ID for marking seen
	idByPath := make(map[string]int64)
	for _, a := range allActivities {
		idByPath[a.Path] = a.ID
	}

	// Row 4 (alice2.txt): mark as seen by alice
	if id, ok := idByPath["alice2.txt"]; ok {
		if err := d.MarkAsSeen(alice.ID, []int64{id}); err != nil {
			t.Fatalf("MarkAsSeen failed: %v", err)
		}
	} else {
		t.Fatal("alice2.txt not found in activities")
	}

	// Row 5 (alice3.txt): mark as seen by bob
	if id, ok := idByPath["alice3.txt"]; ok {
		if err := d.MarkAsSeen(bob.ID, []int64{id}); err != nil {
			t.Fatalf("MarkAsSeen failed: %v", err)
		}
	} else {
		t.Fatal("alice3.txt not found in activities")
	}

	h := &ActivityHandler{Database: d}

	// Use a limit large enough that no seeded set can be truncated.
	// We seeded 5 rows; limit=100 ensures all pages are covered in one request.
	const largeLimit = 100

	// Get the total list for alice across all pages (single request with large limit)
	listResp := fetchActivity(t, h, alice.ID, fmt.Sprintf("?limit=%d", largeLimit))

	// Count unseen rows in the list (IsNew == true)
	unseenInList := 0
	for _, a := range listResp.Activities {
		if a.IsNew {
			unseenInList++
		}
	}
	listTotal := len(listResp.Activities)

	// Get the unread count for alice
	count, err := d.GetUnreadCount(alice.ID)
	if err != nil {
		t.Fatalf("GetUnreadCount failed: %v", err)
	}

	// The unread count must equal the number of unseen rows in the list
	if count != unseenInList {
		t.Fatalf("unread count (%d) != unseen in list (%d) for alice; list total=%d", count, unseenInList, listTotal)
	}

	// Verify the composition: list should have 4 rows (all except ghost.txt/user_id=0)
	// Of those, 3 should be unseen (alice1, bob1, alice3) and 1 seen (alice2)
	if listTotal != 4 {
		t.Fatalf("expected 4 visible rows in list (ghost excluded by join), got %d", listTotal)
	}
	if unseenInList != 3 {
		t.Fatalf("expected 3 unseen rows in list, got %d", unseenInList)
	}

	// Also verify bob's count matches his unseen list
	listRespBob := fetchActivity(t, h, bob.ID, fmt.Sprintf("?limit=%d", largeLimit))
	unseenInListBob := 0
	for _, a := range listRespBob.Activities {
		if a.IsNew {
			unseenInListBob++
		}
	}
	listTotalBob := len(listRespBob.Activities)
	countBob, err := d.GetUnreadCount(bob.ID)
	if err != nil {
		t.Fatalf("GetUnreadCount for bob failed: %v", err)
	}
	if countBob != unseenInListBob {
		t.Fatalf("unread count (%d) != unseen in list (%d) for bob; list total=%d", countBob, unseenInListBob, listTotalBob)
	}
}

// TestUnattributedRowsStayOutOfListAndCount is the regression test for the
// three zero-actor activity sites that must remain unattributed (Task 3):
// - server.go:946 backup_restored
// - server.go:1019 backup_deleted
// - network.go:321 tunnel_hostname_expired
//
// These rows are written with user_id=0 and must stay out of both the
// activity list and the unread count. This test asserts that.
func TestUnattributedRowsStayOutOfListAndCount(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	alice, err := d.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	h := &ActivityHandler{Database: d}

	// Insert the three zero-actor rows directly (simulating what the handlers do)
	if err := d.WithTx(func(tx *sql.Tx) error {
		if err := d.LogActivity(0, "backup_restored", "test.txt", "Restored backup 1", tx); err != nil {
			return err
		}
		if err := d.LogActivity(0, "backup_deleted", "test.txt", "Deleted backup 1", tx); err != nil {
			return err
		}
		if err := d.LogActivity(0, "tunnel_hostname_expired", "example.test", "Subdominio example.test expirado", tx); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Verify none of the three rows appear in the activity list for any user
	listResp := fetchActivity(t, h, alice.ID, "?limit=100")
	for _, a := range listResp.Activities {
		if a.Action == "backup_restored" || a.Action == "backup_deleted" || a.Action == "tunnel_hostname_expired" {
			t.Fatalf("zero-actor row with action %q appeared in list: %+v", a.Action, a)
		}
	}

	// Verify the unread count doesn't change when these rows are added
	// (count before and after would be ideal, but we only have after here)
	// Instead, verify the count equals the unseen list rows (which excludes zero-actor rows)
	unseenInList := 0
	for _, a := range listResp.Activities {
		if a.IsNew {
			unseenInList++
		}
	}
	count, err := d.GetUnreadCount(alice.ID)
	if err != nil {
		t.Fatalf("GetUnreadCount failed: %v", err)
	}
	if count != unseenInList {
		t.Fatalf("unread count (%d) != unseen in list (%d) after zero-actor rows", count, unseenInList)
	}

	// Also verify the specific actions are not present in the list at all
	for _, action := range []string{"backup_restored", "backup_deleted", "tunnel_hostname_expired"} {
		found := false
		for _, a := range listResp.Activities {
			if a.Action == action {
				found = true
				break
			}
		}
		if found {
			t.Fatalf("action %q should not appear in list but was found", action)
		}
	}
}

// TestActivityCategoryFilter (22.8-05 R3): `type=<category>` narrows the list
// server-side to that category's action set. "other" is the complement of the
// four explicit categories, so an attributed action that lives in no explicit
// set (snapshot, trash_*, exclusion_*, backup_*) is still reachable there and
// never disappears from the filtered views. Unknown keys act as "no filter".
// The unread count must NOT change: the global badge belongs to the whole log.
func TestActivityCategoryFilter(t *testing.T) {
	d, h, alice, _ := newActivityFixture(t)

	seed := []string{
		"join",                    // invitation
		"upload",                  // sync
		"sync_push",               // sync
		"conflict_resolved_mine",  // conflict
		"tunnel_hostname_expired", // connection (attributed site network.go:448)
		"snapshot",                // other (no explicit set)
		"trash_purged",            // other
	}
	if err := d.WithTx(func(tx *sql.Tx) error {
		for i, action := range seed {
			if err := d.LogActivity(alice, action, fmt.Sprintf("row%02d", i), "", tx); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	sorted := func(xs []string) []string {
		out := append([]string(nil), xs...)
		sort.Strings(out)
		return out
	}

	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"?type=invitation", []string{"join"}},
		{"?type=sync", []string{"upload", "sync_push"}},
		{"?type=conflict", []string{"conflict_resolved_mine"}},
		{"?type=connection", []string{"tunnel_hostname_expired"}},
		{"?type=other", []string{"snapshot", "trash_purged"}},
		{"", append([]string{}, seed...)},                  // no filter: everything
		{"?type=unknown_key", append([]string{}, seed...)}, // unknown key: everything
	} {
		resp := fetchActivity(t, h, alice, tc.query)
		got := make([]string, 0, len(resp.Activities))
		for _, a := range resp.Activities {
			got = append(got, a.Action)
		}
		want := sorted(tc.want)
		if !equalStrings(sorted(got), want) {
			t.Fatalf("%s: got actions %v, want %v", tc.query, got, want)
		}
		if resp.Unread != len(seed) {
			t.Fatalf("%s: filter must not change the global unread count: got %d, want %d", tc.query, resp.Unread, len(seed))
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// --- 22.10-05 Task 1: background-pull operator attribution plus explicit
// collaborator events (F-18/D-16) ---

// autoSyncOwnerMux serves the minimal owner surface a background pull needs:
// the pull endpoint answering one auto-sync file, plus the file bytes.
func autoSyncOwnerMux(ownerTree map[string]string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		m := sync.Manifest{}
		var ops []sync.Op
		var autoPaths []string
		for path, content := range ownerTree {
			m[path] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
			ops = append(ops, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
			autoPaths = append(autoPaths, path)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"manifest": m.Marshal(), "ops": ops, "auto_sync_paths": autoPaths})
	})
	mux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	return mux
}

// addAutoSyncRemote registers the collaborator-side remote row the sweep
// picks up: credentials present, local path set, non-bridge, auto-eligible.
func addAutoSyncRemote(t *testing.T, d *db.Database, ownerURL, localDir string) {
	t.Helper()
	if err := d.AddRemoteProject(ownerURL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkPersistentWithKind(42, "auto.txt", "auto_sync", true, 1); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}
}

// TestBackgroundPullResolvesOperator drives a real autoSyncSweep with the
// operator identity set and asserts the pull attributes to the operator with
// explicit collaborator-visible rows — changes_published plus sync_completed
// alongside the existing auto_sync_applied — and never to an invented
// principal.
func TestBackgroundPullResolvesOperator(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	owner := httptest.NewServer(autoSyncOwnerMux(map[string]string{"auto.txt": "auto content"}))
	defer owner.Close()
	addAutoSyncRemote(t, d, owner.URL, localDir)

	c := &SyncClient{Database: d}
	c.autoSyncSweep(context.Background())

	if b, err := os.ReadFile(filepath.Join(localDir, "auto.txt")); err != nil || string(b) != "auto content" {
		t.Fatalf("auto-sync file not applied correctly: %q %v", b, err)
	}

	rows, err := d.GetActivity(oper.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	byAction := map[string]db.Activity{}
	for _, a := range rows {
		if _, ok := byAction[a.Action]; !ok {
			byAction[a.Action] = a
		}
		if a.Action == "changes_published" || a.Action == "sync_completed" || a.Action == "auto_sync_applied" {
			if a.UserID != oper.ID {
				t.Fatalf("action %q attributed to user %d, want the operator %d — invented principals are forbidden", a.Action, a.UserID, oper.ID)
			}
		}
	}
	pub, ok := byAction["changes_published"]
	if !ok {
		t.Fatal("changes_published row missing after background pull with operator principal")
	}
	if !strings.Contains(pub.Details, "Publicado por el propietario") {
		t.Fatalf("changes_published details missing Spanish copy: %q", pub.Details)
	}
	done, ok := byAction["sync_completed"]
	if !ok {
		t.Fatal("sync_completed row missing after background pull with operator principal")
	}
	if !strings.Contains(done.Details, "Sincronizacion completada") {
		t.Fatalf("sync_completed details missing Spanish copy: %q", done.Details)
	}
	if _, ok := byAction["auto_sync_applied"]; !ok {
		t.Fatal("auto_sync_applied row missing after background pull with operator principal")
	}
}

// TestAutoSyncSweepFailureWritesSyncPullFailed is the loop-driven failure
// case for the periodic sweep (24.15-02): with a real operator seeded and
// the only eligible remote pointing at an already-closed server, a real
// autoSyncSweep must leave exactly one sync_pull_failed row attributed to
// the operator, Path = the remote's project name, Details with the Spanish
// handler prefix. Before 24.15-02 the sweep only backed off and continued,
// so no row existed and the failure resolved to the generic cause.
func TestAutoSyncSweepFailureWritesSyncPullFailed(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Capture a URL and close the server BEFORE registering the remote, so
	// the sweep's PullChanges fails with connection refused.
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	addAutoSyncRemote(t, d, deadURL, localDir)

	c := &SyncClient{Database: d}
	c.autoSyncSweep(context.Background())

	if !c.autoSyncBackingOff(1) {
		t.Fatal("autoSyncSweep failure must keep the auto-sync backoff applied for rp 1")
	}

	rows, err := d.GetActivity(oper.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	var failed []db.Activity
	for _, a := range rows {
		if a.Action == "sync_pull_failed" {
			failed = append(failed, a)
		}
	}
	if len(failed) != 1 {
		t.Fatalf("expected exactly 1 sync_pull_failed row after autoSyncSweep failure, got %d: %+v", len(failed), failed)
	}
	row := failed[0]
	if row.UserID != oper.ID {
		t.Fatalf("sync_pull_failed attributed to user %d, want the operator %d (eventPrincipal)", row.UserID, oper.ID)
	}
	if row.Path != "proj" {
		t.Fatalf("sync_pull_failed path = %q, want %q", row.Path, "proj")
	}
	if !strings.Contains(row.Details, "Descarga de cambios fallida: ") {
		t.Fatalf("sync_pull_failed details missing Spanish prefix: %q", row.Details)
	}
}

// TestBridgeMirrorFailureDedupesSyncPullFailed (WR-04): two consecutive
// pullBridgeMirrors failures against a dead owner must leave exactly one
// durable sync_pull_failed row. The bridge loop has no backoff of its own
// (60 s cadence), so the write itself is deduped inside the window.
func TestBridgeMirrorFailureDedupesSyncPullFailed(t *testing.T) {
	// ---- Owner (O) ----
	od := newTestDB(t)
	t.Cleanup(func() { od.Close() })
	owner, _ := od.CreateUser("owner", "pw", "admin", 0)
	bridgeu, _ := od.CreateUser("bridgeu", "pw", "user", 0)
	ownDir := filepath.Join(t.TempDir(), "owner-proj")
	if err := os.MkdirAll(ownDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj, _ := od.CreateProject("proj", "", ownDir, owner.ID)
	od.AddProjectMember(proj.ID, bridgeu.ID, "/", "rw")
	od.SetProjectBridgeNode(proj.ID, bridgeu.ID)
	if err := os.WriteFile(filepath.Join(ownDir, "auto.txt"), []byte("owner auto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := od.MarkPersistentWithKind(proj.ID, "auto.txt", "auto_sync", true, owner.ID); err != nil {
		t.Fatalf("mark auto_sync failed: %v", err)
	}
	osrv := &Server{
		database: od,
		sync:     &SyncHandler{Database: od, StorageRoot: filepath.Dir(ownDir)},
	}
	omux := http.NewServeMux()
	auth := AuthMiddleware(od)
	omux.Handle("/api/sync/", auth(osrv.sync))
	oHTTP := httptest.NewServer(omux)
	t.Cleanup(oHTTP.Close)

	// ---- Bridge (B) ----
	bd := newTestDB(t)
	t.Cleanup(func() { bd.Close() })
	badmin, _ := bd.CreateUser("bridgeadmin", "pw", "admin", 0)
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	if err := os.MkdirAll(mirrorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mirror, _ := bd.CreateProject("mirror", "", mirrorDir, badmin.ID)
	bridgeUser, _ := bd.CreateUser("bridgeu", "pw", "user", 0)
	bd.AddProjectMember(mirror.ID, bridgeUser.ID, "/", "rw")
	bd.SetProjectBridgeNode(mirror.ID, badmin.ID)

	if err := bd.AddRemoteProject(oHTTP.URL, "proj", proj.ID, "/", "rw", "bridgeu", "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, _ := bd.ListRemoteProjects()
	if len(rps) == 0 {
		t.Fatal("no remote project on bridge")
	}
	cB := &SyncClient{Database: bd}
	if err := cB.RegisterBridgeMirror(int64(rps[0].ID), mirror.ID); err != nil {
		t.Fatalf("register mirror: %v", err)
	}
	if err := bd.UpdateRemoteProjectLocalPath(int64(rps[0].ID), mirrorDir); err != nil {
		t.Fatalf("set mirror local path: %v", err)
	}

	// Owner unreachable: two consecutive loop failures against the dead owner.
	oHTTP.Close()
	cB.pullBridgeMirrors()
	cB.pullBridgeMirrors()

	rows, err := bd.GetActivity(badmin.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	failed := 0
	for _, a := range rows {
		if a.Action == "sync_pull_failed" {
			failed++
		}
	}
	if failed != 1 {
		t.Fatalf("expected exactly 1 deduped sync_pull_failed row after two bridge failures, got %d", failed)
	}
}

// TestBackgroundPullFailedZeroPrincipalSkipped (WR-01): a sweep with no
// resolvable operator and a share username matching no local account must
// write NO user-0 activity row — such rows are excluded from every feed by
// the users JOIN (the ghost-row pattern in
// TestUnreadCountMatchesActivityList), so the durable row would be
// invisible to the panel it exists for. The limitation is pinned honestly:
// no row at all, and a Warn in the log instead.
func TestBackgroundPullFailedZeroPrincipalSkipped(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// A real local user exists, but is neither the operator (no
	// operator_user_id setting) nor the share's credential owner.
	if _, err := d.CreateUser("someone", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	if err := d.AddRemoteProject(deadURL, "proj", 42, "/", "rw", "ghost-unknown", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	c.autoSyncSweep(context.Background())

	var ghostRows int
	if err := d.QueryRow("SELECT COUNT(*) FROM activity_log WHERE user_id = 0 AND action = 'sync_pull_failed'").Scan(&ghostRows); err != nil {
		t.Fatalf("raw ghost-row count failed: %v", err)
	}
	if ghostRows != 0 {
		t.Fatalf("expected no user-0 sync_pull_failed rows from a background sweep, got %d", ghostRows)
	}
}

// TestAutoSyncSweepCancelledContextSkipsPulls (IN-01): a cancelled sweep
// context abandons the sweep between projects instead of pulling (and
// writing) against a closing DB; a nil context must not panic.
func TestAutoSyncSweepCancelledContextSkipsPulls(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	addAutoSyncRemote(t, d, deadURL, localDir)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &SyncClient{Database: d}
	c.autoSyncSweep(ctx)

	if c.autoSyncBackingOff(1) {
		t.Fatal("cancelled sweep must not attempt pulls (no backoff applied)")
	}
	rows, err := d.GetActivity(oper.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	for _, a := range rows {
		if a.Action == "sync_pull_failed" {
			t.Fatalf("cancelled sweep wrote a sync_pull_failed row: %+v", a)
		}
	}

	empty := newTestDB(t)
	defer empty.Close()
	(&SyncClient{Database: empty}).autoSyncSweep(nil) // must not panic
}

// TestZeroPrincipalWritesExplicitEvent asserts the genuine zero-principal
// occurrence still leaves explicit event rows instead of silence: the
// auto_sync_applied guard keeps its shape (no row), while sync_completed
// plus changes_published record the occurrence attributed to the share's own
// credential owner — a real local user, never an invented principal.
func TestZeroPrincipalWritesExplicitEvent(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// No operator_user_id setting: resolution genuinely fails.
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	owner := httptest.NewServer(autoSyncOwnerMux(map[string]string{"auto.txt": "auto content"}))
	defer owner.Close()
	addAutoSyncRemote(t, d, owner.URL, localDir)

	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, 0); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	rows, err := d.GetActivity(collab.ID, 50, 0)
	if err != nil {
		t.Fatalf("GetActivity failed: %v", err)
	}
	for _, a := range rows {
		if a.Action == "auto_sync_applied" {
			t.Fatal("auto_sync_applied must still be skipped for a true zero principal")
		}
	}
	var published, completed bool
	for _, a := range rows {
		switch a.Action {
		case "changes_published":
			published = true
			if a.UserID != collab.ID {
				t.Fatalf("changes_published attributed to user %d, want the share owner %d", a.UserID, collab.ID)
			}
			if !strings.Contains(a.Details, "Publicado por el propietario") {
				t.Fatalf("changes_published details missing Spanish copy: %q", a.Details)
			}
		case "sync_completed":
			completed = true
			if a.UserID != collab.ID {
				t.Fatalf("sync_completed attributed to user %d, want the share owner %d", a.UserID, collab.ID)
			}
		}
	}
	if !published {
		t.Fatal("changes_published occurrence row missing for zero-principal pull")
	}
	if !completed {
		t.Fatal("sync_completed occurrence row missing for zero-principal pull")
	}
}
