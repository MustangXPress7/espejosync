package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestParkingCancelRemoteProjectIsUserScoped locks WR-02/INV-16: when a parking
// row belongs to a hosted (remote) project with no local project row, the cancel
// handler must scope the lookup to the authenticated caller. A global
// project_id match let any user cancel another user's parked shipment.
func TestParkingCancelRemoteProjectIsUserScoped(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	victim, err := d.CreateUser("victim_sync", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := d.CreateUser("attacker_sync", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Hosted project: a remote_projects row with no local projects row. The sync
	// credential belongs to the victim; the attacker can still name project_id.
	const hostedProjectID = int64(93001)
	if err := d.AddRemoteProject("http://hub.test", "Hosted", hostedProjectID, "/", "rw", victim.Username, "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.EnqueueServerPending(hostedProjectID, victim.ID, `{"changes":[]}`); err != nil {
		t.Fatal(err)
	}
	pending, err := d.ListServerPending(hostedProjectID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListServerPending = %v, %v; want 1 row", pending, err)
	}
	rowID := pending[0].ID

	s := &Server{database: d}
	cancel := func(userID int64) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"id":%d,"source":"server_pending"}`, rowID)
		req := reqWithUser(http.MethodPost, "/api/parking/cancel", body, userID, "application/json")
		rec := httptest.NewRecorder()
		s.handleParkingCancel(rec, req)
		return rec
	}

	// Attacker knows the project_id but does not own the remote project's sync
	// credential: 403 and the row survives.
	rec := cancel(attacker.ID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("attacker cancel status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	var remaining int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ? AND source = 'server_pending'`, rowID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("attacker cancel deleted the victim's row: %d left", remaining)
	}

	// The victim owns the row's remote project: cancel succeeds.
	rec = cancel(victim.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("victim cancel status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var ok struct {
		Ok bool `json:"ok"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ok); err != nil || !ok.Ok {
		t.Fatalf("victim cancel body = %s, err = %v", rec.Body.String(), err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ? AND source = 'server_pending'`, rowID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("victim cancel left %d rows, want 0", remaining)
	}
}
