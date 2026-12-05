package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"espejosync/internal/db"
)

// forceSyncServer builds the owner-side Server used by handleProjectForceSync.
// The fixture already has owner, collaborator, project and on-disk tree.
func (f *forcePushFixture) server() *Server {
	return &Server{
		database: f.database,
		sync:     f.handler,
	}
}

func (f *forcePushFixture) postForceSync(t *testing.T) (int, map[string]interface{}) {
	t.Helper()
	body, _ := json.Marshal(map[string]int64{"project_id": f.project.ID})
	req := httptest.NewRequest("POST", "/api/projects/force-sync", bytes.NewReader(body))
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.server().handleProjectForceSync(rec, req)
	var out map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func ownerPushEntries(t *testing.T, d *db.Database, projectID int64) []db.OwnerPushEntry {
	t.Helper()
	entries, err := d.ListOwnerPushEntries(projectID)
	if err != nil {
		t.Fatalf("ListOwnerPushEntries: %v", err)
	}
	return entries
}

// TestForceSyncCreatesOwnerPushMarkerAndIntent: the missing writer from
// 23.14-03. "Enviar" must leave a visible marker and a real content intent.
func TestForceSyncCreatesOwnerPushMarkerAndIntent(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "clip/a.mp4", "bytes")

	code, out := f.postForceSync(t)
	if code != http.StatusOK {
		t.Fatalf("force-sync status = %d", code)
	}
	if n, _ := out["enqueued"].(float64); n != 1 {
		t.Fatalf("enqueued = %v, want 1", out["enqueued"])
	}

	pending, err := f.database.HasForcePushIntent(f.project.ID, f.collabID)
	if err != nil || !pending {
		t.Fatalf("force-push intent missing (err=%v, pending=%v)", err, pending)
	}

	markers := ownerPushEntries(t, f.database, f.project.ID)
	if len(markers) != 1 {
		t.Fatalf("owner_push markers = %d, want 1", len(markers))
	}
	m := markers[0]
	if m.State != "parked" || m.MemberID != f.collabID {
		t.Fatalf("marker state/member = %q/%d, want parked/%d", m.State, m.MemberID, f.collabID)
	}
	if m.Recipient != fmt.Sprintf("user:%d", f.collabID) {
		t.Fatalf("recipient = %q", m.Recipient)
	}

	// The Pendientes window reads /api/parking?view=pending through
	// parkingForProject; the marker must be part of that projection.
	var found bool
	for _, e := range parkingForProject(f.database, f.project) {
		if e.Source == "owner_push" {
			found = true
			if e.State != "parked" || e.RawID != m.ID || e.Direction != "to_collaborator" {
				t.Fatalf("unexpected owner_push projection: %+v", e)
			}
			if e.Origin != "collab" {
				t.Fatalf("origin = %q, want collaborator display name", e.Origin)
			}
		}
	}
	if !found {
		t.Fatal("owner_push marker not visible in parkingForProject")
	}
}

// TestCollaboratorPullAcksOwnerPushMarker: the acknowledgment must happen on
// the owner's DB (server-side pull), not on the collaborator's machine.
func TestCollaboratorPullAcksOwnerPushMarker(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "clip/a.mp4", "bytes")
	if code, _ := f.postForceSync(t); code != http.StatusOK {
		t.Fatalf("force-sync status = %d", code)
	}
	if len(ownerPushEntries(t, f.database, f.project.ID)) != 1 {
		t.Fatal("marker not created")
	}

	body, _ := json.Marshal(map[string]interface{}{"project_id": f.project.ID})
	req := httptest.NewRequest("POST", "/api/sync/pull", bytes.NewReader(body))
	req = withUserID(req, f.collabID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d (%s)", rec.Code, rec.Body.String())
	}

	if n := len(ownerPushEntries(t, f.database, f.project.ID)); n != 0 {
		t.Fatalf("owner_push markers after pull = %d, want 0", n)
	}
	if pending, err := f.database.HasForcePushIntent(f.project.ID, f.collabID); err != nil || pending {
		t.Fatalf("force-push intent after pull: pending=%v err=%v, want drained", pending, err)
	}
}

// TestParkingCancelOwnerPushDeletesIntent: cancelling the marker must cancel
// the real delivery too, otherwise the content lands after the row vanished.
func TestParkingCancelOwnerPushDeletesIntent(t *testing.T) {
	f := newForcePushFixture(t)
	writeForceFile(t, f.projDir, "clip/a.mp4", "bytes")
	if code, _ := f.postForceSync(t); code != http.StatusOK {
		t.Fatalf("force-sync status = %d", code)
	}
	markers := ownerPushEntries(t, f.database, f.project.ID)
	if len(markers) != 1 {
		t.Fatalf("markers = %d, want 1", len(markers))
	}

	body, _ := json.Marshal(map[string]interface{}{"id": markers[0].ID, "source": "owner_push"})
	req := httptest.NewRequest("POST", "/api/parking/cancel", bytes.NewReader(body))
	req = withUserID(req, f.ownerID)
	rec := httptest.NewRecorder()
	f.server().handleParkingCancel(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel status = %d (%s)", rec.Code, rec.Body.String())
	}

	if n := len(ownerPushEntries(t, f.database, f.project.ID)); n != 0 {
		t.Fatalf("markers after cancel = %d, want 0", n)
	}
	if pending, err := f.database.HasForcePushIntent(f.project.ID, f.collabID); err != nil || pending {
		t.Fatalf("force-push intent after cancel: pending=%v err=%v, want deleted", pending, err)
	}
}
