package server

// E19: a custodian hosts projects as remote_projects rows, with no local
// projects row. A push received for such a project lands in pending_changes /
// bridge_queues keyed by project id, so the owner-only parking projection never
// saw it. These tests drive the real mux + real gate cookie and assert that the
// single read-only parking view shows rows from both directions.

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/sync"
)

type custodianParkingFixture struct {
	srv        *Server
	mux        *http.ServeMux
	cookie     string
	projectID  int64
	collabDID  string
	delegation string
}

func newCustodianParkingFixture(t *testing.T) *custodianParkingFixture {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("parking_operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	parkingCollab, err := srv.database.CreateUser("parking_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	const projectID int64 = 77001
	// Hosting creates only a remote_projects row. No projects row exists for
	// this id, which is exactly what made the owner-side projection skip it.
	if err := srv.database.AddRemoteProject("http://owner.example", "Custodiado", projectID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	// D-05 (INV-16): `remote_projects` is NOT a grant. The hosted sync push
	// caller (`parking_collab`) must hold an `rw` `project_members` grant (or
	// `approved` `remote_project_members`) or the membership gate rejects it.
	if err := srv.database.AddProjectMember(projectID, parkingCollab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Direction "push-to-server": the authority's DID is bound at join time and
	// a delegation token authorises a received change in the unified parking.
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(srv.database, projectID, owner.UserID)
	// Basic Auth username must equal member_did (the handler binds them), and
	// the DB user validator only accepts [a-zA-Z0-9_-], so use that DID shape.
	collabDID := "did_ed25519_parking_collab"
	if _, err := srv.database.CreateUser(collabDID, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(projectID, nil, collabDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	delegation, err := crypto.CreateDelegation(owner.UserID,
		crypto.DelegationAudienceForProject(projectID), "send,receive", 15*time.Minute, owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return &custodianParkingFixture{
		srv: srv, mux: mux, cookie: cookie,
		projectID: projectID, collabDID: collabDID, delegation: delegation,
	}
}

func (f *custodianParkingFixture) pushIncomingChange(t *testing.T) {
	t.Helper()
	body, err := json.Marshal(map[string]interface{}{
		"project_id": f.projectID,
		"member_did": f.collabDID,
		"kind":       "change_delta",
		"delegation": f.delegation,
		"from_name":  "Colaborador",
		"changes":    []map[string]interface{}{{"type": "upload", "path": "recibido.mp4", "size": 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push-to-server", bytes.NewReader(body))
	req.SetBasicAuth(f.collabDID, "pass123")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("push-to-server status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	// The inbox worker marks a handed-off row delivered; it must stay visible
	// until the authority decides, and GetQueuedInbox no longer returns it.
	// Use MarkInboxDelivered (sets delivered, keeps the row) — MarkParkingDelivered
	// removes the row, which would hide it from the custodian projection.
	inbox, err := f.srv.database.GetInboxForProject(f.projectID)
	if err != nil || len(inbox) == 0 {
		t.Fatalf("received inbox row missing: entries=%d err=%v", len(inbox), err)
	}
	if err := f.srv.database.MarkInboxDelivered(inbox[len(inbox)-1].ID); err != nil {
		t.Fatal(err)
	}
}

func (f *custodianParkingFixture) pushHostedChange(t *testing.T) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(f.projectID, 10))
	mw.WriteField("instance_id", "instParking")
	mw.WriteField("instance_name", "Colaborador")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: "enviado.mp4", Size: 5}})
	mw.WriteField("ops", string(ops))
	mw.WriteField("manifest", sync.Manifest{"enviado.mp4": {Hash: "abc", Size: 5}}.Marshal())
	part, err := mw.CreateFormFile("enviado.mp4", "enviado.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hola!")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth("parking_collab", "pass")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sync/push status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func (f *custodianParkingFixture) parkingEntries(t *testing.T, view string) ([]ParkingEntry, string) {
	t.Helper()
	url := "/api/parking?view=" + view
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: f.cookie})
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200: %s", url, rec.Code, rec.Body.String())
	}
	var payload struct {
		Entries []ParkingEntry `json:"entries"`
		Counts  map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid parking JSON: %v (%s)", err, rec.Body.String())
	}
	return payload.Entries, rec.Body.String()
}

func findParkingEntry(entries []ParkingEntry, source string) (ParkingEntry, bool) {
	for _, e := range entries {
		if e.Source == source {
			return e, true
		}
	}
	return ParkingEntry{}, false
}

func TestCustodianParkingShowsHostedRowsFromBothDirections(t *testing.T) {
	f := newCustodianParkingFixture(t)
	f.pushIncomingChange(t) // collaborator -> authority via push-to-server
	f.pushHostedChange(t)   // collaborator -> authority via hosted sync push

	entries, raw := f.parkingEntries(t, "pending")

	pending, ok := findParkingEntry(entries, "pending_changes")
	if !ok {
		t.Fatalf("custodian cannot see the hosted pending_changes row: %s", raw)
	}
	if pending.ProjectID != f.projectID || pending.State != "parked" {
		t.Errorf("pending_changes = project %d state %q, want %d/parked", pending.ProjectID, pending.State, f.projectID)
	}

	bridge, ok := findParkingEntry(entries, "bridge_queues")
	if !ok || bridge.Direction != "to_authority" {
		t.Fatalf("custodian cannot see the hosted to_authority bridge row: %s", raw)
	}

	inbox, ok := findParkingEntry(entries, "pending_inbox")
	if !ok {
		t.Fatalf("custodian cannot see the received pending_inbox row: %s", raw)
	}
	if inbox.State != "delivered" {
		t.Errorf("received inbox state = %q, want delivered (awaiting authority decision)", inbox.State)
	}

	// The same change must not appear twice when the two projections overlap.
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.ID] {
			t.Errorf("duplicate parking entry %q in the custodian view", e.ID)
		}
		seen[e.ID] = true
	}
}

func TestCustodianParkingHasNoDecisionSurface(t *testing.T) {
	f := newCustodianParkingFixture(t)
	f.pushIncomingChange(t)
	f.pushHostedChange(t)

	_, raw := f.parkingEntries(t, "pending")
	for _, token := range []string{`"can_`, `"approve"`, `"reject"`, `"decide"`, `"decision"`} {
		if strings.Contains(raw, token) {
			t.Errorf("read-only parking payload contains decision token %s: %s", token, raw)
		}
	}

	// No custodian-side decision endpoint is registered. The existing
	// authority-only /api/sync/decide route is intentionally not in this list.
	for _, path := range []string{
		"/api/parking/decide", "/api/parking/approve", "/api/parking/reject",
		"/api/sync/custodian/decide", "/api/sync/inbox/decide",
	} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte(`{}`)))
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: f.cookie})
		rec := httptest.NewRecorder()
		f.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s status = %d, want 404 (no custodian decision route)", path, rec.Code)
		}
	}
}
