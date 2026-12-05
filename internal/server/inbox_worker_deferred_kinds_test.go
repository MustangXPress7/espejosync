package server

// Phase 23.18 plan 01 (D-02 / D-07): authority-signed project_invite and
// contact_request rows must be PARKED and SERVED, never pushed to a peer and
// never auto-acked by the custodian. This drives the REAL InboxWorker built by
// New (production deliverer closure) with real enqueued rows, through the real
// mux and sync auth: after several worker ticks the row must still be parked in
// the single queue and still reachable by the recipient's /api/sync/pull.
// If the worker flips it to delivered and it disappears from the serve path,
// that is an implementation bug — do not weaken this assertion.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestDeferredKindsStayParkedThroughWorkerTicks(t *testing.T) {
	for _, kind := range []string{"project_invite", "contact_request"} {
		t.Run(kind, func(t *testing.T) {
			s := newTestServerWithWiring(t)
			mux := http.NewServeMux()
			if err := s.registerRoutes(mux); err != nil {
				t.Fatal(err)
			}

			owner, err := s.database.CreateUser("owner_worker", "pass", "user", 0)
			if err != nil {
				t.Fatal(err)
			}
			proj, err := s.database.CreateProject("deferred-worker", "", t.TempDir(), owner.ID)
			if err != nil {
				t.Fatal(err)
			}
			collab, err := s.database.CreateUser("collab_worker", "pass", "user", 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.database.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
				t.Fatal(err)
			}

			const recipientDID = "did:ed25519:worker-collab"
			const signedToken = "signed-by-authority-23.18-worker"
			payload, _ := json.Marshal(map[string]interface{}{
				"token":    signedToken,
				"did":      recipientDID,
				"from_did": "did:ed25519:authority",
			})
			expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
			id, err := s.database.EnqueueInbox(proj.ID, recipientDID, kind, string(payload), expires)
			if err != nil {
				t.Fatal(err)
			}

			readRow := func() (state string, attempts int, gotPayload string) {
				t.Helper()
				if err := s.database.QueryRow(
					`SELECT state, attempts, payload FROM parking WHERE id = ?`, id,
				).Scan(&state, &attempts, &gotPayload); err != nil {
					t.Fatalf("%s row vanished from the parking queue: %v", kind, err)
				}
				return
			}

			if state, _, _ := readRow(); state != "parked" {
				t.Fatalf("%s pre-tick state = %q, want parked", kind, state)
			}

			// Three real worker ticks with the production deliverer: a pushed or
			// auto-acked row would be deleted, expired, or retried with backoff.
			for i := 0; i < 3; i++ {
				s.inboxWorker.tick()
			}

			state, attempts, gotPayload := readRow()
			if state != "parked" {
				t.Fatalf("%s state after worker ticks = %q, want parked (row flipped/auto-acked instead of staying parked for recipient pull)", kind, state)
			}
			if attempts != 0 {
				t.Fatalf("%s attempts after worker ticks = %d, want 0 (no failed network push / backoff churn)", kind, attempts)
			}
			if gotPayload != string(payload) {
				t.Fatalf("%s payload mutated by the worker: got %s, want %s", kind, gotPayload, payload)
			}
			assertNoContentDecisionState(t, s.database, proj.ID)

			// The parked row must still be served to the dormant recipient
			// through the existing sync pull — no new endpoint, no push.
			body, _ := json.Marshal(map[string]interface{}{"project_id": proj.ID})
			req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.SetBasicAuth("collab_worker", "pass")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s recipient pull = %d, want 200 (body: %s)", kind, rec.Code, rec.Body.String())
			}
			var out struct {
				DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
				t.Fatalf("decode %s pull: %v", kind, err)
			}
			served := false
			for _, e := range out.DeferredInbox {
				if e.ID == id && e.Kind == kind && strings.Contains(e.Payload, signedToken) {
					served = true
				}
			}
			if !served {
				t.Fatalf("%s parked row no longer served to recipient after worker ticks: %+v", kind, out.DeferredInbox)
			}
		})
	}
}
