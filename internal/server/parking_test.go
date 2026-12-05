package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParkingStateMapping(t *testing.T) {
	cases := []struct {
		name string
		fn   func(string) string
		in   string
		want string
	}{
		{"pending pending", parkingStateFromPending, "pending", "parked"},
		{"pending applied", parkingStateFromPending, "applied", "applied"},
		{"pending accepted", parkingStateFromPending, "accepted", "applied"},
		{"pending rejected", parkingStateFromPending, "rejected", "rejected"},
		{"pending reverted", parkingStateFromPending, "reverted", "expired"},
		{"inbox queued", parkingStateFromInbox, "queued", "parked"},
		{"inbox delivered", parkingStateFromInbox, "delivered", "delivered"},
		{"inbox dead", parkingStateFromInbox, "dead", "rejected"},
		{"inbox expired", parkingStateFromInbox, "expired", "expired"},
		{"bridge queued", parkingStateFromBridge, "queued", "parked"},
		{"bridge forwarded", parkingStateFromBridge, "forwarded", "delivered"},
		{"bridge acked", parkingStateFromBridge, "acked", "applied"},
		{"bridge failed", parkingStateFromBridge, "failed", "rejected"},
	}
	for _, tc := range cases {
		if got := tc.fn(tc.in); got != tc.want {
			t.Errorf("%s: %q -> %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestParkingAggregatesTheThreeQueues(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	user, err := d.CreateUser("parking-owner", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Parking project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	if _, err := d.CreatePendingChangeFull(project.ID, user.ID, "upload", "src/a.mov", "dst/a.mov", "", "instance-a", "Camera", ""); err != nil {
		t.Fatalf("create pending: %v", err)
	}
	if _, err := d.EnqueueInbox(project.ID, "did:ed25519:abc", "change_delta", `{"changes":[{"path":"a.mov"}]}`, time.Now().Add(time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatalf("enqueue inbox: %v", err)
	}
	if err := d.EnqueueBridgePush(project.ID, "instance-a", "instance-b", `{"ops":[]}`, 1); err != nil {
		t.Fatalf("enqueue bridge: %v", err)
	}

	entries := parkingForProject(d, project)
	if len(entries) != 3 {
		t.Fatalf("parking entries = %d, want 3: %+v", len(entries), entries)
	}
	bySource := map[string]ParkingEntry{}
	for _, e := range entries {
		bySource[e.Source] = e
	}
	for _, source := range []string{"pending_changes", "pending_inbox", "bridge_queues"} {
		e, ok := bySource[source]
		if !ok {
			t.Errorf("missing source %q in %+v", source, entries)
			continue
		}
		if e.State != "parked" {
			t.Errorf("%s state = %q, want parked", source, e.State)
		}
		if e.RawID <= 0 {
			t.Errorf("%s raw_id = %d, want > 0", source, e.RawID)
		}
		if e.ProjectID != project.ID || e.ProjectName != "Parking project" {
			t.Errorf("%s project = %d/%q, want %d/%q", source, e.ProjectID, e.ProjectName, project.ID, "Parking project")
		}
	}
}

func TestParkingIncomingProjection(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	if err := d.AddRemoteProject("http://owner:9090", "Remote project", 1, "", "rw", "owner", "pass", "", 0); err != nil {
		t.Fatalf("add remote project: %v", err)
	}
	rp, err := d.GetRemoteProject("http://owner:9090", 1)
	if err != nil {
		t.Fatalf("get remote project: %v", err)
	}
	id, err := d.CreateIncomingChange(int64(rp.ID), "upload", "clip.mov", "clip.mov", 42, 0, "hash-clip")
	if err != nil {
		t.Fatalf("create incoming change: %v", err)
	}

	entries := parkingForRemoteProject(d, rp)
	if len(entries) != 1 {
		t.Fatalf("incoming parking entries = %d, want 1: %+v", len(entries), entries)
	}
	e := entries[0]
	if e.Source != "incoming_changes" || e.Direction != "to_collaborator" {
		t.Errorf("source/direction = %q/%q, want incoming_changes/to_collaborator", e.Source, e.Direction)
	}
	if e.State != "delivered" || e.RawStatus != "pending" {
		t.Errorf("state/raw = %q/%q, want delivered/pending", e.State, e.RawStatus)
	}
	if e.RawID != id || e.RemoteProjectID != int64(rp.ID) {
		t.Errorf("raw_id/remote = %d/%d, want %d/%d", e.RawID, e.RemoteProjectID, id, rp.ID)
	}
	if e.ProjectName != "Remote project" || e.Path != "clip.mov" {
		t.Errorf("project/path = %q/%q", e.ProjectName, e.Path)
	}
}

func TestParkingSplitViewParkingVsAlerts(t *testing.T) {
	// Build a hand-crafted slice covering all possible states.
	allStates := []struct {
		state string
		wantParking bool
		wantAlerts  bool
	}{
		{"parked", true, false},
		{"delivered", true, false},
		{"applied", false, true},
		{"rejected", false, true},
		{"expired", false, true},
		{"unknown", false, true},
	}

	parkingFilter := parkingViewFilter("parking")
	alertsFilter := parkingViewFilter("alerts")
	defaultFilter := parkingViewFilter("")

	// Default (no view) must equal parking view.
	for _, tc := range allStates {
		e := ParkingEntry{State: tc.state}
		if defaultFilter(e) != tc.wantParking {
			t.Errorf("default filter for state %q: got %v, want %v", tc.state, defaultFilter(e), tc.wantParking)
		}
		if parkingFilter(e) != tc.wantParking {
			t.Errorf("parking filter for state %q: got %v, want %v", tc.state, parkingFilter(e), tc.wantParking)
		}
		if alertsFilter(e) != tc.wantAlerts {
			t.Errorf("alerts filter for state %q: got %v, want %v", tc.state, alertsFilter(e), tc.wantAlerts)
		}
		// The two filters must be disjoint: no state passes both.
		if parkingFilter(e) && alertsFilter(e) {
			t.Errorf("state %q passes both parking and alerts filters", tc.state)
		}
	}
}

func TestParkingPendingDeliveryView(t *testing.T) {
	// Table of source/direction/state combinations covering the pending-delivery
	// truth: true only for bridge_queues + to_collaborator + parked.
	all := []struct {
		source      string
		direction   string
		state       string
		wantPending bool
		wantParking bool
		wantAlerts  bool
	}{
		// The exact pending-delivery combination.
		{"bridge_queues", "to_collaborator", "parked", true, false, false},
		// Parked, but wrong direction/source: not pending-delivery; still in-transit.
		{"bridge_queues", "to_authority", "parked", false, true, false},
		{"pending_changes", "to_authority", "parked", false, true, false},
		// Resolved / other states: not pending-delivery.
		{"bridge_queues", "to_collaborator", "delivered", false, true, false},
		{"bridge_queues", "to_collaborator", "applied", false, false, true},
		{"bridge_queues", "to_collaborator", "rejected", false, false, true},
		{"bridge_queues", "to_collaborator", "expired", false, false, true},
		{"bridge_queues", "to_collaborator", "unknown", false, false, true},
	}

	pendingFilter := parkingViewFilter("pending-delivery")
	parkingFilter := parkingViewFilter("parking")
	alertsFilter := parkingViewFilter("alerts")

	for _, tc := range all {
		e := ParkingEntry{Source: tc.source, Direction: tc.direction, State: tc.state}
		if got := pendingFilter(e); got != tc.wantPending {
			t.Errorf("pending-delivery filter source=%q direction=%q state=%q: got %v, want %v", tc.source, tc.direction, tc.state, got, tc.wantPending)
		}
		if got := parkingFilter(e); got != tc.wantParking {
			t.Errorf("parking filter source=%q direction=%q state=%q: got %v, want %v", tc.source, tc.direction, tc.state, got, tc.wantParking)
		}
		if got := alertsFilter(e); got != tc.wantAlerts {
			t.Errorf("alerts filter source=%q direction=%q state=%q: got %v, want %v", tc.source, tc.direction, tc.state, got, tc.wantAlerts)
		}
		// The three views must be disjoint: no entry passes more than one filter.
		n := 0
		if pendingFilter(e) {
			n++
		}
		if parkingFilter(e) {
			n++
		}
		if alertsFilter(e) {
			n++
		}
		if n > 1 {
			t.Errorf("source=%q direction=%q state=%q passes %d filters, want at most 1", tc.source, tc.direction, tc.state, n)
		}
	}
}

func TestParkingPendingViewIncludesAllInTransit(t *testing.T) {
	// 23.19-10 (Task 5): the Pendientes window asks for view=pending and shows
	// only rows still awaiting delivery. A delivered row is fulfilled for its
	// sender and stops accumulating; the DB row and its ack trail stay intact.
	all := []struct {
		source    string
		direction string
		state     string
		want      bool
	}{
		{"pending_changes", "to_authority", "parked", true},
		{"pending_inbox", "to_authority", "parked", true},
		{"bridge_queues", "to_authority", "delivered", true},
		{"bridge_queues", "to_collaborator", "parked", true},
		{"bridge_queues", "to_collaborator", "delivered", false},
		{"incoming_changes", "to_collaborator", "delivered", false},
		{"pending_changes", "to_authority", "applied", false},
		{"pending_changes", "to_authority", "rejected", false},
		{"pending_inbox", "to_authority", "expired", false},
		{"bridge_queues", "to_collaborator", "rejected", false},
	}

	pending := parkingViewFilter("pending")
	for _, tc := range all {
		e := ParkingEntry{Source: tc.source, Direction: tc.direction, State: tc.state}
		if got := pending(e); got != tc.want {
			t.Errorf("pending filter source=%q direction=%q state=%q: got %v, want %v", tc.source, tc.direction, tc.state, got, tc.want)
		}
	}
}

// TestExpiredInboxRowSurfacesInAlertsView pins the 23.18 (D-05) projection:
// a TTL-expired parked row is admitted by view=alerts of the EXISTING parking
// endpoint, and stays out of the in-transit views. No new endpoint or view.
func TestExpiredInboxRowSurfacesInAlertsView(t *testing.T) {
	srv, opID, _, _ := capacityTestServer(t)
	project, err := srv.database.CreateProject("alerts-expired", "", t.TempDir(), opID)
	if err != nil {
		t.Fatal(err)
	}
	id, err := srv.database.EnqueueInbox(project.ID, "did:ed25519:collab", "project_invite", `{"token":"expired-invite"}`, time.Now().Add(-time.Hour).Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.MarkParkingExpired(id, "pending_inbox"); err != nil {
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
	fetch := func(view string) []ParkingEntry {
		t.Helper()
		url := "/api/parking?project_id=" + fmt.Sprintf("%d", project.ID) + "&view=" + view
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200: %s", url, rec.Code, rec.Body.String())
		}
		var out struct {
			Entries []ParkingEntry `json:"entries"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
		return out.Entries
	}

	alerts := fetch("alerts")
	found := false
	for _, e := range alerts {
		if e.Source == "pending_inbox" && e.Kind == "project_invite" && e.State == "expired" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expired row missing from view=alerts: %+v", alerts)
	}
	for _, view := range []string{"parking", "pending", "pending-delivery"} {
		for _, e := range fetch(view) {
			if e.Source == "pending_inbox" && e.Kind == "project_invite" {
				t.Errorf("expired row leaked into view=%s: %+v", view, e)
			}
		}
	}
}

func TestParkingProjectionBridgeToCollaborator(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	user, err := d.CreateUser("parking-owner", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	collab, err := d.CreateUser("collab", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create collab: %v", err)
	}
	project, err := d.CreateProject("Bridge collab test", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	// Enable bridge on project
	bridgeUser, _ := d.CreateUser("bridge", "pw", "user", 0)
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	// Enqueue a bridge_queues/to_collaborator entry
	paths := []string{"file1.txt", "dir/file2.txt"}
	manifest := `{"file1.txt":{"hash":"abc","size":10},"dir/file2.txt":{"hash":"def","size":20}}`
	opsJSON := `[{"type":"upload","path":"file1.txt","size":10},{"type":"upload","path":"dir/file2.txt","size":20}]`
	if err := d.EnqueueBridgeToCollaborator(project.ID, collab.ID, paths, manifest, opsJSON); err != nil {
		t.Fatalf("EnqueueBridgeToCollaborator: %v", err)
	}

	// Get parking projection
	entries := parkingForProject(d, project)

	// Find the bridge_collab entry
	var bridgeEntry *ParkingEntry
	for i := range entries {
		if entries[i].Source == "bridge_queues" && entries[i].Direction == "to_collaborator" {
			bridgeEntry = &entries[i]
			break
		}
	}
	if bridgeEntry == nil {
		t.Fatal("bridge_queues/to_collaborator entry not found in parking projection")
	}

	// Verify label/badge fields (via state mapping)
	if bridgeEntry.State != "parked" {
		t.Errorf("state = %q, want parked", bridgeEntry.State)
	}
	if bridgeEntry.RawStatus != "queued" {
		t.Errorf("raw_status = %q, want queued", bridgeEntry.RawStatus)
	}
	if bridgeEntry.Source != "bridge_queues" {
		t.Errorf("source = %q, want bridge_queues", bridgeEntry.Source)
	}
	if bridgeEntry.Direction != "to_collaborator" {
		t.Errorf("direction = %q, want to_collaborator", bridgeEntry.Direction)
	}

	// Verify timestamps are RFC3339
	if bridgeEntry.ExpiresAt == "" {
		t.Fatal("ExpiresAt is empty")
	}
	if bridgeEntry.NextRetryAt == "" {
		t.Fatal("NextRetryAt is empty")
	}
	if _, err := time.Parse(time.RFC3339, bridgeEntry.ExpiresAt); err != nil {
		t.Errorf("ExpiresAt not RFC3339: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, bridgeEntry.NextRetryAt); err != nil {
		t.Errorf("NextRetryAt not RFC3339: %v", err)
	}

	// Verify origin shows collaborator name
	if bridgeEntry.Origin != "collab" {
		t.Errorf("origin = %q, want collab", bridgeEntry.Origin)
	}

	// Verify RawID is set
	if bridgeEntry.RawID <= 0 {
		t.Errorf("raw_id = %d, want > 0", bridgeEntry.RawID)
	}
}

// TestParkingProjectionCollabPipeline tests the parking projection for
// the collaborator's push pipeline: server_pending, bridge_queues/to_authority,
// and incoming_changes with review status mapping.
func TestParkingProjectionCollabPipeline(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pw", "admin", 0)
	bridgeUser, _ := d.CreateUser("bridge", "pw", "user", 0)
	collab, _ := d.CreateUser("collab", "pw", "user", 0)

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("Collab Pipeline Test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	d.SetProjectBridgeNode(project.ID, bridgeUser.ID)

	// Add remote project for collaborator
	d.AddRemoteProject("http://owner:8080", "Owner Project", project.ID, "/", "rw", "owner", "pass", "", 0)
	rp, _ := d.GetRemoteProject("http://owner:8080", project.ID)

	// 1. Insert server_pending entry (collaborator local)
	serverPayload := `{"paths":["file1.txt"],"bridge_queue_id":42}`
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		VALUES (?, 'server_pending', 'to_authority', 'change', 'parked', 'queued', 'bridge', ?, ?, ?, 0, datetime('now'), datetime('now', '+2 hours'), 'server_pending', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		project.ID, fmt.Sprintf("remote:%d", rp.ID), "file1.txt", serverPayload, rp.ID)

	// 2. Insert bridge_queues/to_authority entry (on bridge)
	bridgePayload := `{"paths":["file1.txt"],"manifest":"{}","ops":"[]"}`
	d.Exec(`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, forwarded_change_id)
		VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', ?, ?, ?, 0, datetime('now'), datetime('now', '+7 days'), 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 0)`,
		project.ID, fmt.Sprintf("%d", collab.ID), "file1.txt", bridgePayload, collab.ID)

	// 3. Insert incoming_changes entries with different statuses (simulating review_status from pull)
	// pending -> "Preparado para revisión"
	d.Exec(`INSERT INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		VALUES (?, ?, 'incoming_changes', 'to_collaborator', 'upload', 'upload', 'delivered', 'pending', 'collaborator', 'owner', ?, ?, '{}', 0, datetime('now'), datetime('now', '+30 days'), 'incoming_changes', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 100, 0, 'hash1')`,
		0, rp.ID, "file2.txt", "file2.txt")

	// accepted -> "Aprobado"
	d.Exec(`INSERT INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		VALUES (?, ?, 'incoming_changes', 'to_collaborator', 'upload', 'upload', 'applied', 'accepted', 'collaborator', 'owner', ?, ?, '{}', 0, datetime('now'), datetime('now', '+30 days'), 'incoming_changes', 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 100, 0, 'hash2')`,
		0, rp.ID, "file3.txt", "file3.txt")

	// rejected -> "Rechazado"
	d.Exec(`INSERT INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		VALUES (?, ?, 'incoming_changes', 'to_collaborator', 'upload', 'upload', 'rejected', 'rejected', 'collaborator', 'owner', ?, ?, '{}', 0, datetime('now'), datetime('now', '+30 days'), 'incoming_changes', 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 100, 0, 'hash3')`,
		0, rp.ID, "file4.txt", "file4.txt")

	// Get collaborator's parking projection
	entries := parkingForRemoteProject(d, rp)
	// Also add push pipeline
	entries = append(entries, parkingForCollaboratorPushPipeline(d, rp, collab.ID)...)

	// Verify we have all 4 pipeline stages
	sources := map[string]bool{}
	states := map[string]bool{}
	labels := map[string]string{}
	for _, e := range entries {
		sources[e.Source] = true
		states[e.State] = true
		key := e.Source + ":" + e.Direction + ":" + e.State
		labels[key] = e.Path
	}

	// Check server_pending
	if !sources["server_pending"] {
		t.Fatal("missing server_pending source")
	}
	if !states["parked"] {
		t.Fatal("missing parked state for server_pending")
	}

	// Check bridge_queues/to_authority
	if !sources["bridge_queues"] {
		t.Fatal("missing bridge_queues source")
	}
	// Should have to_authority direction
	foundBridgeToAuthority := false
	for _, e := range entries {
		if e.Source == "bridge_queues" && e.Direction == "to_authority" {
			foundBridgeToAuthority = true
			if e.State != "parked" {
				t.Errorf("bridge_queues/to_authority state = %q, want parked", e.State)
			}
		}
	}
	if !foundBridgeToAuthority {
		t.Fatal("missing bridge_queues/to_authority entry")
	}

	// Check incoming_changes with different statuses
	if !sources["incoming_changes"] {
		t.Fatal("missing incoming_changes source")
	}
	// pending -> delivered
	foundIncomingPending := false
	for _, e := range entries {
		if e.Source == "incoming_changes" && e.RawStatus == "pending" {
			foundIncomingPending = true
			if e.State != "delivered" {
				t.Errorf("incoming_changes pending state = %q, want delivered", e.State)
			}
		}
	}
	if !foundIncomingPending {
		t.Fatal("missing incoming_changes with pending status")
	}

	// accepted -> applied
	foundIncomingAccepted := false
	for _, e := range entries {
		if e.Source == "incoming_changes" && e.RawStatus == "accepted" {
			foundIncomingAccepted = true
			if e.State != "applied" {
				t.Errorf("incoming_changes accepted state = %q, want applied", e.State)
			}
		}
	}
	if !foundIncomingAccepted {
		t.Fatal("missing incoming_changes with accepted status")
	}

	// rejected -> rejected
	foundIncomingRejected := false
	for _, e := range entries {
		if e.Source == "incoming_changes" && e.RawStatus == "rejected" {
			foundIncomingRejected = true
			if e.State != "rejected" {
				t.Errorf("incoming_changes rejected state = %q, want rejected", e.State)
			}
		}
	}
	if !foundIncomingRejected {
		t.Fatal("missing incoming_changes with rejected status")
	}

	// Verify timestamps are RFC3339
	for _, e := range entries {
		if e.ExpiresAt != "" {
			if _, err := time.Parse(time.RFC3339, e.ExpiresAt); err != nil {
				t.Errorf("entry %s ExpiresAt not RFC3339: %v", e.ID, err)
			}
		}
		if e.NextRetryAt != "" {
			if _, err := time.Parse(time.RFC3339, e.NextRetryAt); err != nil {
				t.Errorf("entry %s NextRetryAt not RFC3339: %v", e.ID, err)
			}
		}
		if e.CreatedAt != "" {
			if _, err := time.Parse(time.RFC3339, e.CreatedAt); err != nil {
				t.Errorf("entry %s CreatedAt not RFC3339: %v", e.ID, err)
			}
		}
	}
}
