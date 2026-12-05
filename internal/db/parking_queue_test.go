package db

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func testDB(t *testing.T) *Database {
	t.Helper()
	d, err := New(filepath.Join(t.TempDir(), "parking.db"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func insertParkingRaw(t *testing.T, d *Database, source, state string, nextRetry, expires string, originLocal int) int64 {
	t.Helper()
	res, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, origin_local)
		 VALUES (1, ?, 'to_authority', 'change_delta', ?, ?, 'owner', 'peer', '{}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`,
		source, state, state, nextRetry, expires, originLocal,
	)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// TestParkingQueueUnifiedV57 proves the v57 schema carries the fixed
// project+DID address, origin/destination/actor and the recipient ack column,
// and that the single writer populates them for one row per recipient.
func TestParkingQueueUnifiedV57(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	// The "v57" label follows the codebase's comment numbering, which has gaps;
	// PRAGMA user_version is the slice length, not the label. Assert both: the
	// new step is the last one and its columns are present (checked below).
	wantVersion := len(GetMigrationsForTest())
	if got := d.SchemaVersion(); got != wantVersion {
		t.Fatalf("SchemaVersion = %d, want %d (len(migrations))", got, wantVersion)
	}

	wantColumns := map[string]bool{"dest_did": false, "origin_did": false, "actor": false, "ack_at": false}
	rows, err := d.conn.Query(`PRAGMA table_info(parking)`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if _, ok := wantColumns[name]; ok {
			wantColumns[name] = true
		}
	}
	_ = rows.Close()
	for col, found := range wantColumns {
		if !found {
			t.Fatalf("parking.%s missing after v57", col)
		}
	}

	originDID := "did:ed25519:origin"
	destDID := "did:ed25519:recipient"
	actor := "hub"
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueChange(7, originDID, destDID, actor, "change_delta", `{"project_id":7,"changes":[]}`, expiresAt)
	if err != nil {
		t.Fatalf("EnqueueChange: %v", err)
	}

	var projectID int64
	var gotOrigin, gotDest, gotActor, originColumn, recipient string
	var state string
	var attempts int
	var ack sql.NullString
	err = d.conn.QueryRow(`SELECT project_id, origin_did, dest_did, actor, origin, recipient, state, attempts, ack_at FROM parking WHERE id = ?`, id).
		Scan(&projectID, &gotOrigin, &gotDest, &gotActor, &originColumn, &recipient, &state, &attempts, &ack)
	if err != nil {
		t.Fatalf("query enqueued row: %v", err)
	}
	if projectID != 7 || gotOrigin != originDID || gotDest != destDID || gotActor != actor {
		t.Fatalf("address mismatch: project=%d origin=%q dest=%q actor=%q", projectID, gotOrigin, gotDest, gotActor)
	}
	if originColumn != originDID || recipient != destDID {
		t.Fatalf("legacy columns not aligned with new address: origin=%q recipient=%q", originColumn, recipient)
	}
	if state != "parked" || attempts != 0 {
		t.Fatalf("state/attempts = %q/%d, want parked/0", state, attempts)
	}
	if ack.Valid {
		t.Fatalf("ack_at set before recipient confirmation: %q", ack.String)
	}
}

// TestEnqueueInboxDelegatesToEnqueueChange proves the legacy writers no longer
// hand-write recipient='owner' in SQL: they delegate to the unified writer.
func TestEnqueueInboxDelegatesToEnqueueChange(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueInbox(1, "did:ed25519:member", "change_delta", `{}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var dest, origin, actor, source string
	if err := d.conn.QueryRow(`SELECT dest_did, origin_did, actor, source FROM parking WHERE id = ?`, id).
		Scan(&dest, &origin, &actor, &source); err != nil {
		t.Fatal(err)
	}
	if dest != "owner" || origin != "did:ed25519:member" || actor != "hub" || source != "pending_inbox" {
		t.Fatalf("delegated row = dest:%q origin:%q actor:%q source:%q", dest, origin, actor, source)
	}
}

func TestGetDueInbox(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02 15:04:05")
	future := time.Now().Add(time.Hour).UTC().Format("2006-01-02 15:04:05")

	// due + local + not expired -> returned
	idDue := insertParkingRaw(t, d, "pending_inbox", "parked", past, future, 1)
	// due + local + delivered -> NOT returned: it awaits the recipient's ack
	// (D-07/WR-01) and must not be handed to the worker on every tick.
	idDelivered := insertParkingRaw(t, d, "pending_inbox", "delivered", past, future, 1)
	// next_retry in the future -> not due
	_ = insertParkingRaw(t, d, "pending_inbox", "parked", future, future, 1)
	// expired -> not returned
	_ = insertParkingRaw(t, d, "pending_inbox", "parked", past, past, 1)
	// applied state -> not returned
	_ = insertParkingRaw(t, d, "pending_inbox", "applied", past, future, 1)
	// origin_local = 0 -> not returned
	_ = insertParkingRaw(t, d, "pending_inbox", "parked", past, future, 0)
	// bridge_queues source -> not returned (source filter)
	_ = insertParkingRaw(t, d, "bridge_queues", "parked", past, future, 1)

	got := d.GetDueInbox(10)
	ids := map[int64]bool{}
	for _, e := range got {
		ids[e.ID] = true
	}
	if !ids[idDue] {
		t.Fatalf("GetDueInbox: expected due row %d not returned, got %d rows", idDue, len(got))
	}
	if ids[idDelivered] {
		t.Fatalf("GetDueInbox: delivered row %d must wait for recipient ack, not be re-delivered", idDelivered)
	}
	if len(got) != 1 {
		t.Fatalf("GetDueInbox: expected 1 row, got %d", len(got))
	}
}

func TestGetDueInboxLimit(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02 15:04:05")
	future := time.Now().Add(time.Hour).UTC().Format("2006-01-02 15:04:05")
	for i := 0; i < 5; i++ {
		insertParkingRaw(t, d, "pending_inbox", "parked", past, future, 1)
	}
	if got := d.GetDueInbox(2); len(got) != 2 {
		t.Fatalf("GetDueInbox(2): expected 2 rows, got %d", len(got))
	}
}

func TestExpireParkingShipments(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02 15:04:05")
	future := time.Now().Add(time.Hour).UTC().Format("2006-01-02 15:04:05")

	// pending_inbox parked, expired -> expires
	id1 := insertParkingRaw(t, d, "pending_inbox", "parked", past, past, 1)
	// bridge_queues delivered, expired -> expires
	id2 := insertParkingRaw(t, d, "bridge_queues", "delivered", past, past, 1)
	// owner_push parked, expired -> expires
	id3 := insertParkingRaw(t, d, "owner_push", "parked", past, past, 1)
	// pending_inbox parked, not expired -> stays
	idKeep := insertParkingRaw(t, d, "pending_inbox", "parked", past, future, 1)
	// applied state, expired -> NOT expired (state not in parked/delivered)
	_ = insertParkingRaw(t, d, "pending_inbox", "applied", past, past, 1)
	// pending_changes source (review queue), expired -> NOT expired (source allow-list)
	_ = insertParkingRaw(t, d, "pending_changes", "parked", past, past, 1)

	n, err := d.ExpireParkingShipments()
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("ExpireParkingShipments: expected 3 rows expired, got %d", n)
	}
	// verify the kept row is still parked
	row := d.conn.QueryRow(`SELECT state FROM parking WHERE id = ?`, idKeep)
	var state string
	if err := row.Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "parked" {
		t.Fatalf("ExpireParkingShipments: non-expired row became %s, want parked", state)
	}
	// verify the 3 expired rows are now expired
	for _, id := range []int64{id1, id2, id3} {
		row := d.conn.QueryRow(`SELECT state FROM parking WHERE id = ?`, id)
		var state string
		if err := row.Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "expired" {
			t.Fatalf("ExpireParkingShipments: row %d state=%s, want expired", id, state)
		}
	}
}

func TestBridgeToCollabEnqueue(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	paths := []string{"file1.txt", "dir/file2.txt"}
	manifest := `{"file1.txt":{"hash":"abc","size":10},"dir/file2.txt":{"hash":"def","size":20}}`
	opsJSON := `[{"type":"upload","path":"file1.txt","size":10},{"type":"upload","path":"dir/file2.txt","size":20}]`

	// Enqueue first time
	if err := d.EnqueueBridgeToCollaborator(1, 42, paths, manifest, opsJSON); err != nil {
		t.Fatalf("EnqueueBridgeToCollaborator first: %v", err)
	}

	// Verify row exists with correct fields
	var id int64
	var direction, state, rawStatus, recipient, payload string
	var attempts int
	row := d.conn.QueryRow(`SELECT id, direction, state, raw_status, recipient, payload, attempts FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = 1`)
	if err := row.Scan(&id, &direction, &state, &rawStatus, &recipient, &payload, &attempts); err != nil {
		t.Fatalf("query row: %v", err)
	}
	if direction != "to_collaborator" {
		t.Fatalf("direction = %q, want to_collaborator", direction)
	}
	if state != "parked" {
		t.Fatalf("state = %q, want parked", state)
	}
	if rawStatus != "queued" {
		t.Fatalf("raw_status = %q, want queued", rawStatus)
	}
	if recipient != "user:42" {
		t.Fatalf("recipient = %q, want user:42", recipient)
	}
	if attempts != 0 {
		t.Fatalf("attempts = %d, want 0", attempts)
	}
	var p struct {
		Paths    []string `json:"paths"`
		Manifest string   `json:"manifest"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if len(p.Paths) != 2 || p.Paths[0] != "file1.txt" || p.Paths[1] != "dir/file2.txt" {
		t.Fatalf("paths = %v, want [file1.txt dir/file2.txt]", p.Paths)
	}
	if p.Manifest != manifest {
		t.Fatalf("manifest mismatch")
	}

	// Enqueue again with different paths - should replace (unique constraint on project_id + legacy_id)
	newPaths := []string{"new.txt"}
	newManifest := `{"new.txt":{"hash":"xyz","size":5}}`
	newOpsJSON := `[{"type":"upload","path":"new.txt","size":5}]`
	if err := d.EnqueueBridgeToCollaborator(1, 42, newPaths, newManifest, newOpsJSON); err != nil {
		t.Fatalf("EnqueueBridgeToCollaborator second: %v", err)
	}

	// Should still be only one row
	var count int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count query: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 row after re-enqueue, got %d", count)
	}

	// Verify the new payload replaced the old
	row = d.conn.QueryRow(`SELECT payload FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = 1`)
	if err := row.Scan(&payload); err != nil {
		t.Fatalf("query row after replace: %v", err)
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatalf("unmarshal new payload: %v", err)
	}
	if len(p.Paths) != 1 || p.Paths[0] != "new.txt" {
		t.Fatalf("new paths = %v, want [new.txt]", p.Paths)
	}
	if p.Manifest != newManifest {
		t.Fatalf("new manifest mismatch")
	}

	// Different memberUserID should create separate row
	opsJSON2 := `[{"type":"upload","path":"file1.txt","size":10},{"type":"upload","path":"dir/file2.txt","size":20}]`
	if err := d.EnqueueBridgeToCollaborator(1, 99, paths, manifest, opsJSON2); err != nil {
		t.Fatalf("EnqueueBridgeToCollaborator different user: %v", err)
	}
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count query: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 rows for different memberUserID, got %d", count)
	}
}

func TestListBridgeToCollaborator(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	paths1 := []string{"a.txt"}
	manifest1 := `{"a.txt":{"hash":"1","size":1}}`
	opsJSON1 := `[{"type":"upload","path":"a.txt","size":1}]`
	paths2 := []string{"b.txt", "c.txt"}
	manifest2 := `{"b.txt":{"hash":"2","size":2},"c.txt":{"hash":"3","size":3}}`
	opsJSON2 := `[{"type":"upload","path":"b.txt","size":2},{"type":"upload","path":"c.txt","size":3}]`

	if err := d.EnqueueBridgeToCollaborator(1, 10, paths1, manifest1, opsJSON1); err != nil {
		t.Fatalf("enqueue 1: %v", err)
	}
	if err := d.EnqueueBridgeToCollaborator(1, 20, paths2, manifest2, opsJSON2); err != nil {
		t.Fatalf("enqueue 2: %v", err)
	}

	// List for project 1
	entries, err := d.ListBridgeToCollaborator(1)
	if err != nil {
		t.Fatalf("ListBridgeToCollaborator: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// Check first entry (most recent first = memberUserID=20)
	if entries[0].MemberUserID != 20 {
		t.Fatalf("first entry memberUserID = %d, want 20", entries[0].MemberUserID)
	}
	if len(entries[0].Paths) != 2 || entries[0].Paths[0] != "b.txt" {
		t.Fatalf("first entry paths = %v", entries[0].Paths)
	}
	if entries[0].Manifest != manifest2 {
		t.Fatalf("first entry manifest mismatch")
	}
	if entries[0].State != "parked" {
		t.Fatalf("first entry state = %q, want parked", entries[0].State)
	}
	if entries[0].RawStatus != "queued" {
		t.Fatalf("first entry raw_status = %q, want queued", entries[0].RawStatus)
	}
	if entries[0].NextRetryAt == "" {
		t.Fatal("first entry NextRetryAt empty")
	}
	if entries[0].ExpiresAt == "" {
		t.Fatal("first entry ExpiresAt empty")
	}

	// Check second entry
	if entries[1].MemberUserID != 10 {
		t.Fatalf("second entry memberUserID = %d, want 10", entries[1].MemberUserID)
	}
	if len(entries[1].Paths) != 1 || entries[1].Paths[0] != "a.txt" {
		t.Fatalf("second entry paths = %v", entries[1].Paths)
	}
	if entries[1].Manifest != manifest1 {
		t.Fatalf("second entry manifest mismatch")
	}

	// List for non-existent project returns empty
	entries, err = d.ListBridgeToCollaborator(999)
	if err != nil {
		t.Fatalf("ListBridgeToCollaborator non-existent: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries for non-existent project, got %d", len(entries))
	}
}

func TestServerPendingTTL(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	// Default TTL 7 days -> 168 hours, clamped to 72h max
	now := time.Now().UTC()
	expiry := d.ServerPendingExpiry(now)
	exp, err := time.Parse(time.RFC3339, expiry)
	if err != nil {
		t.Fatalf("parse expiry: %v", err)
	}
	diff := exp.Sub(now)
	if diff < 2*time.Hour || diff > 72*time.Hour {
		t.Fatalf("default ServerPendingExpiry = %v, want between 2h and 72h", diff)
	}

	// Set TTL to 1 day -> 24h, within clamp
	if err := d.SetParkingTTLDays(1); err != nil {
		t.Fatalf("SetParkingTTLDays(1): %v", err)
	}
	expiry = d.ServerPendingExpiry(now)
	exp, err = time.Parse(time.RFC3339, expiry)
	if err != nil {
		t.Fatalf("parse expiry: %v", err)
	}
	diff = exp.Sub(now)
	if diff < 2*time.Hour || diff > 24*time.Hour {
		t.Fatalf("TTL=1d ServerPendingExpiry = %v, want between 2h and 24h", diff)
	}

	// Set TTL to 10 days -> 240h, clamped to 72h max
	if err := d.SetParkingTTLDays(10); err != nil {
		t.Fatalf("SetParkingTTLDays(10): %v", err)
	}
	expiry = d.ServerPendingExpiry(now)
	exp, err = time.Parse(time.RFC3339, expiry)
	if err != nil {
		t.Fatalf("parse expiry: %v", err)
	}
	diff = exp.Sub(now)
	// Allow small tolerance for time parsing/rounding
	if diff < 71*time.Hour+50*time.Minute || diff > 72*time.Hour+time.Minute {
		t.Fatalf("TTL=10d ServerPendingExpiry = %v, want ~72h (clamped)", diff)
	}
}
