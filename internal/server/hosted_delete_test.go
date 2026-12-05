package server

// Phase 23.15 plan 04 — owner-issued hosted-copy deletion executed by the hub
// with pathguard (D-09/D-19). The command travels as one more change in the
// queue; the hub cancels in-flight changes, purges DB, files and staging.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func timeFuture() string {
	return time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
}

// mustHostedProject builds a hosted copy: a project row, a remote_projects row
// pointing at real bytes under data_root, and a staging dir for the project.
func mustHostedProject(t *testing.T, d *db.Database, ownerID int64, dataRoot, name string) *db.Project {
	t.Helper()
	dir := filepath.Join(dataRoot, "storage", "projects", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clip.txt"), []byte("master"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject(name, "", dir, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	const serverURL = "http://owner.example"
	if err := d.AddRemoteProject(serverURL, name, proj.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, proj.ID)
	if err != nil || rp == nil {
		t.Fatalf("remote project setup: %v", err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), dir); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(dataRoot, "temp", "espejosync-staging", strconv.FormatInt(proj.ID, 10))
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "part.tmp"), []byte("bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj.StoragePath = dir
	return proj
}

// TestHostedDelete enqueues the owner-issued delete command and runs the hub
// executor: DB rows, files under data_root and staging are gone.
func TestHostedDelete(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	project := mustHostedProject(t, srv.database, opID, dataRoot, "hosted-copy")

	// An in-flight change of the project must be cancelled by the delete.
	if _, err := srv.database.EnqueueChange(project.ID, "did:ed25519:owner", "owner", "hub", "change_delta", `{"x":1}`, timeFuture()); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"owner_id":   opID,
	})
	id, err := srv.database.EnqueueChange(project.ID, "did:ed25519:owner", "hub", "owner", "delete_hosted_copy", string(payload), timeFuture())
	if err != nil {
		t.Fatal(err)
	}

	// The queue row carries the owner->hub command contract (WR-03).
	entry := db.InboxEntry{ID: id, ProjectID: project.ID, Kind: "delete_hosted_copy", Payload: string(payload), DestDID: "hub", Actor: "owner"}
	if !drainHostedDelete(srv.database, entry) {
		t.Fatal("hub executor refused a valid delete_hosted_copy command")
	}

	// In-flight change cancelled.
	var parkingLeft int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ?`, project.ID).Scan(&parkingLeft); err != nil {
		t.Fatal(err)
	}
	if parkingLeft != 0 {
		t.Fatalf("in-flight parking rows after hosted delete = %d, want 0", parkingLeft)
	}
	// Remote project row gone.
	if rp, _ := srv.database.GetRemoteProjectByProjectID(project.ID); rp != nil {
		t.Fatalf("remote project row still present after hosted delete: %+v", rp)
	}
	// Files and staging gone.
	if _, err := os.Stat(project.StoragePath); !os.IsNotExist(err) {
		t.Fatalf("hosted project dir still present: %v", err)
	}
	staging := filepath.Join(dataRoot, "temp", "espejosync-staging", strconv.FormatInt(project.ID, 10))
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging still present: %v", err)
	}
}

// TestHostedDeleteIDOR proves the ownership guard (projects.go:197-200): a
// non-owner cannot delete another project's hosted copy, and the victim's disk
// is untouched. The owner request succeeds through the real mux + gate cookie.
func TestHostedDeleteIDOR(t *testing.T) {
	srv, ownerID, attackerID, dataRoot := capacityTestServer(t)
	ownerProject := mustHostedProject(t, srv.database, ownerID, dataRoot, "owner-project")
	_ = mustHostedProject(t, srv.database, attackerID, dataRoot, "attacker-project")

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/projects?action=delete_hosted_copy&id=" + strconv.FormatInt(ownerProject.ID, 10)

	// Attacker: valid gate cookie, non-owner user -> 403, disk untouched.
	attackerMux := capacityGateMux(t, srv, attackerID)
	req := httptest.NewRequest("DELETE", url, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	attackerMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner hosted delete: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(ownerProject.StoragePath); err != nil {
		t.Fatalf("victim project dir must be untouched after 403: %v", err)
	}
	if strings.Contains(rec.Body.String(), dataRoot) {
		t.Fatalf("response leaked an absolute path: %s", rec.Body.String())
	}

	// Owner: 200 and a delete_hosted_copy command is enqueued (no absolute path).
	ownerMux := capacityGateMux(t, srv, ownerID)
	req = httptest.NewRequest("DELETE", url, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	ownerMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner hosted delete: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), dataRoot) {
		t.Fatalf("response leaked an absolute path: %s", rec.Body.String())
	}
	var queued int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ? AND kind = 'delete_hosted_copy'`, ownerProject.ID).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 {
		t.Fatalf("delete_hosted_copy commands enqueued = %d, want 1", queued)
	}
}

// TestHostedDeleteFailsClosedOnCommandContract locks WR-03: the destructive
// hub executor trusts the queue command, so a mismatched owner_id (or a command
// not addressed owner->hub) must be refused before any data is purged.
func TestHostedDeleteFailsClosedOnCommandContract(t *testing.T) {
	srv, opID, attackerID, dataRoot := capacityTestServer(t)

	cases := []struct {
		name      string
		payload   map[string]interface{}
		destDID  string
		actor     string
	}{
		{
			name:    "owner_id mismatch",
			payload: map[string]interface{}{"project_id": 0, "owner_id": attackerID},
			destDID: "hub",
			actor:   "owner",
		},
		{
			name:    "missing owner_id",
			payload: map[string]interface{}{"project_id": 0},
			destDID: "hub",
			actor:   "owner",
		},
		{
			name:    "wrong destination",
			payload: map[string]interface{}{"project_id": 0, "owner_id": opID},
			destDID: "attacker",
			actor:   "owner",
		},
		{
			name:    "wrong actor",
			payload: map[string]interface{}{"project_id": 0, "owner_id": opID},
			destDID: "hub",
			actor:   "collaborator",
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := mustHostedProject(t, srv.database, opID, dataRoot, fmt.Sprintf("contract-%d", i))
			tc.payload["project_id"] = project.ID
			payload, _ := json.Marshal(tc.payload)
			entry := db.InboxEntry{
				ID:        int64(i + 1),
				ProjectID: project.ID,
				Kind:      "delete_hosted_copy",
				Payload:   string(payload),
				DestDID:   tc.destDID,
				Actor:     tc.actor,
			}
			if drainHostedDelete(srv.database, entry) {
				t.Fatal("executor accepted a command that violates the owner->hub contract")
			}
			// Nothing was purged: project row and its files survive.
			if got, err := srv.database.GetProjectByID(project.ID); err != nil || got == nil {
				t.Fatalf("project row was purged: %v", err)
			}
			if _, err := os.Stat(project.StoragePath); err != nil {
				t.Fatalf("project dir was purged: %v", err)
			}
			if rp, _ := srv.database.GetRemoteProjectByProjectID(project.ID); rp == nil {
				t.Fatal("remote project row was purged")
			}
		})
	}
}
