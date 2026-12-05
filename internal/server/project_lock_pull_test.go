package server

// C12/D12 (D-14/BL-01): locked_until_synced is an explicit owner decision.
// A collaborator pull serves content but must never clear the flag, and the
// change proposed while blocked stays parked in the single parking until the
// owner calls POST /api/projects/unlock. Everything below goes through the
// real mux: gate cookie for lock/unlock, Basic Auth for sync/pull.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestProjectLockPersistsAfterCollaboratorPull(t *testing.T) {
	srv, _, proj, mux, cookieVal := bootDIDFirstServer(t)

	// Real collaborator credentials + rw membership so syncAuth and memberFor
	// both resolve the pulling principal.
	collab, err := srv.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Owner locks through the real route (gate cookie required).
	rec := postMuxJSON(t, mux, "/api/projects/lock", map[string]interface{}{"project_id": proj.ID}, cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("mux lock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if locked, err := srv.database.IsProjectLocked(proj.ID); err != nil || !locked {
		t.Fatalf("project must be locked after owner lock: locked=%v err=%v", locked, err)
	}

	// The collaborator's change is queued in the single parking while the
	// project is locked. Simulate the 423 backoff slot so the requeue on
	// explicit unlock is observable.
	if err := srv.database.EnqueueBridgePush(proj.ID, "instA", strconv.FormatInt(collab.ID, 10), `{"op":"upload"}`, collab.ID); err != nil {
		t.Fatalf("enqueue collaborator change: %v", err)
	}
	items, err := srv.database.ListBridgeQueueForProject(proj.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("queued changes = %d (err=%v), want 1", len(items), err)
	}
	itemID := items[0].ID
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if err := srv.database.IncrementParkingAttempt(itemID, "bridge_queues", future); err != nil {
		t.Fatalf("simulate locked backoff: %v", err)
	}
	for _, e := range srv.database.GetDueBridge() {
		if e.ID == itemID {
			t.Fatalf("change %d was due before unlock — backoff fixture invalid", itemID)
		}
	}

	// Collaborator pulls through the real sync route with Basic Auth. This is
	// the path that used to auto-unlock the owner's project behind their back.
	body, _ := json.Marshal(map[string]interface{}{"project_id": proj.ID})
	req := httptest.NewRequest("POST", "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("collab", "pass")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("collaborator pull: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	locked, err := srv.database.IsProjectLocked(proj.ID)
	if err != nil || !locked {
		t.Fatalf("pull must not unlock the project: locked=%v err=%v", locked, err)
	}
	after, err := srv.database.ListBridgeQueueForProject(proj.ID)
	if err != nil || len(after) != 1 || after[0].ID != itemID {
		t.Fatalf("queued change vanished on pull: items=%d err=%v", len(after), err)
	}
	for _, e := range srv.database.GetDueBridge() {
		if e.ID == itemID {
			t.Fatalf("change %d became due without an explicit owner unlock", itemID)
		}
	}

	// Only the explicit owner unlock clears the flag and makes the queued
	// change immediately due again.
	rec = postMuxJSON(t, mux, "/api/projects/unlock", map[string]interface{}{"project_id": proj.ID}, cookieVal)
	if rec.Code != http.StatusOK {
		t.Fatalf("mux unlock: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	locked, err = srv.database.IsProjectLocked(proj.ID)
	if err != nil || locked {
		t.Fatalf("explicit unlock must clear the flag: locked=%v err=%v", locked, err)
	}
	due := false
	for _, e := range srv.database.GetDueBridge() {
		if e.ID == itemID {
			due = true
			break
		}
	}
	if !due {
		t.Fatalf("change %d still not due after explicit unlock", itemID)
	}
}
