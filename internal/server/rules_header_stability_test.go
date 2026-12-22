package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"espejosync/internal/db"
)

// rulesPullFixture is a real owner (SyncHandler behind AuthMiddleware on a
// mux) plus a real collaborator remote-project row, so the ETag contract is
// exercised through the same auth and routing production uses.
type rulesPullFixture struct {
	d         *db.Database
	projectID int64
	ownerURL  string
	collabID  int64
	pullCalls *atomic.Int32
}

func newRulesPullFixture(t *testing.T, extRule string) rulesPullFixture {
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
	if err := os.WriteFile(filepath.Join(projDir, "clip.txt"), []byte("contenido"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("media", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// An extension rule makes handlePull derive project_file_paths from the
	// manifest while handleManifestGet reads persistent marks — the real
	// topology that exposed mismatched headers.
	if err := d.SetSetting(extensionRulesSettingKey, `{".txt":"`+extRule+`"}`); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	pullCalls := &atomic.Int32{}
	counting := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/pull" && r.Method == http.MethodPost {
			pullCalls.Add(1)
		}
		h.ServeHTTP(w, r)
	})
	srv := httptest.NewServer(AuthMiddleware(d)(counting))
	t.Cleanup(srv.Close)

	if err := d.AddRemoteProject(srv.URL, "media", project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return rulesPullFixture{d: d, projectID: project.ID, ownerURL: srv.URL, collabID: collab.ID, pullCalls: pullCalls}
}

func (f rulesPullFixture) pull(t *testing.T, c *SyncClient) {
	t.Helper()
	rp, err := f.d.GetRemoteProject(f.ownerURL, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PullChanges(rp, f.collabID); err != nil {
		t.Fatal(err)
	}
}

func (f rulesPullFixture) receivedRows(t *testing.T) int {
	t.Helper()
	rows, err := f.d.GetActivity(f.collabID, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range rows {
		if a.Action == "sync_pull_received" {
			n++
		}
	}
	return n
}

// TestUnchangedTreeReachesETag304ThroughRealHandlers pins BUG X at its source.
// The two real endpoints used to emit DIFFERENT X-EspejoSync-Rules snapshots
// (row ids/timestamps rewritten by SyncProjectFilePaths, plus caller-specific
// filtering), so the client saw a permanent "classification changed" and
// forced a full POST every 30s — one sync_pull_received ("sirvió cambios de")
// alert per project per cycle, exactly what the user reported.
func TestUnchangedTreeReachesETag304ThroughRealHandlers(t *testing.T) {
	f := newRulesPullFixture(t, db.ExtensionRulePersistent)
	c := &SyncClient{Database: f.d}

	// First pull seeds the manifest; the second stores the stable fingerprint.
	f.pull(t, c)
	f.pull(t, c)

	beforePulls := f.pullCalls.Load()
	beforeRows := f.receivedRows(t)
	f.pull(t, c)
	if got := f.pullCalls.Load(); got != beforePulls {
		t.Fatalf("unchanged tree still forced a full pull: POSTs before=%d after=%d", beforePulls, got)
	}
	if got := f.receivedRows(t); got != beforeRows {
		t.Fatalf("unchanged tree wrote a new sync_pull_received alert: before=%d after=%d", beforeRows, got)
	}
}

// TestRealRuleChangeStillForcesFullPull is the boundary neighbor: the stable
// fingerprint must not hide a genuine policy change. Changing the extension
// rule without touching the tree must still force a full pull.
func TestRealRuleChangeStillForcesFullPull(t *testing.T) {
	f := newRulesPullFixture(t, db.ExtensionRulePersistent)
	c := &SyncClient{Database: f.d}
	f.pull(t, c)
	f.pull(t, c)

	before := f.pullCalls.Load()
	if err := f.d.SetSetting(extensionRulesSettingKey, `{".txt":"include"}`); err != nil {
		t.Fatal(err)
	}
	f.pull(t, c)
	if got := f.pullCalls.Load(); got != before+1 {
		t.Fatalf("real rule change did not force exactly one full pull: before=%d after=%d", before, got)
	}
}
