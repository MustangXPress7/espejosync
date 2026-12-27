package server

// Writer pins for 24.15-05 Task 1 (G-24.15-3b). These tests exercise the REAL
// activity writers against a real DB / real mux — JS fixtures with an already
// correct path do not substitute them, because they cannot catch the writer
// regressing to a file path (sync_completed) or vanishing (sync_push_completed).

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
	espsync "espejosync/internal/sync"
)

// TestLogPullSyncEventsSyncCompletedPathIsProjectName pins logPullSyncEvents:
// the sync_completed row must carry path == project name so the panel's
// per-project activity filter keeps it, while changes_published keeps the
// first changed file as its path (activity feed).
func TestLogPullSyncEventsSyncCompletedPathIsProjectName(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	user, err := d.CreateUser("pull-writer", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	rp := &db.RemoteProject{ProjectName: "media", Username: user.Username}
	client := &SyncClient{Database: d}
	client.logPullSyncEvents(rp, user.ID, []string{"clip.mp4"}, 0)

	activities, err := d.GetActivity(user.ID, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	var completed, published *db.Activity
	for i := range activities {
		switch activities[i].Action {
		case "sync_completed":
			completed = &activities[i]
		case "changes_published":
			published = &activities[i]
		}
	}
	if completed == nil {
		t.Fatalf("no sync_completed row written; activity=%+v", activities)
	}
	if completed.Path != "media" {
		t.Errorf("sync_completed path=%q, want project name %q", completed.Path, "media")
	}
	if published == nil {
		t.Fatalf("no changes_published row written; activity=%+v", activities)
	}
	if published.Path != "clip.mp4" {
		t.Errorf("changes_published path=%q, want first file %q", published.Path, "clip.mp4")
	}
}

// TestRemoteProjectPushLogsSyncPushCompleted pins the emitter side: a real
// POST /api/remote-projects/push through the real mux + gate cookie must leave
// a durable sync_push_completed row (path == project name) attributed to the
// gate operator. The queued-202 path must NOT log success (enqueued != done).
func TestRemoteProjectPushLogsSyncPushCompleted(t *testing.T) {
	owner := newMoveLargeOwner(t)
	collab := newTestServerWithWiring(t)

	// The gate middleware attributes activity to the operator user; create a
	// real operator row and point the setting at it, mirroring gate setup.
	operator, err := collab.database.CreateUser("gate-operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetSetting("operator_user_id", fmt.Sprint(operator.ID)); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := collab.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	initial := espsync.Manifest{}

	if err := collab.database.AddRemoteProject(owner.server.URL, "media", owner.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetRemoteProjectOutgoingManifest(1, initial.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := collab.database.GetRemoteProject(owner.server.URL, owner.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", fmt.Sprintf("/api/remote-projects/push?id=%d", rp.ID), nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push: %d %s", rec.Code, rec.Body.String())
	}

	activities, err := collab.database.GetActivity(operator.ID, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	var completed *db.Activity
	for i := range activities {
		if activities[i].Action == "sync_push_completed" {
			completed = &activities[i]
		}
	}
	if completed == nil {
		t.Fatalf("no sync_push_completed row after successful push; activity=%+v", activities)
	}
	if completed.Path != rp.ProjectName {
		t.Errorf("sync_push_completed path=%q, want project name %q", completed.Path, rp.ProjectName)
	}
}
