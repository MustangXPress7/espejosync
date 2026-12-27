package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// preV57DB applies every migration except the last one (v57), so the legacy
// tables can be seeded before exercising the backfill + DROP step in isolation.
func preV57DB(t *testing.T) (*Database, func(*Database) error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pre-v57.db")
	conn, err := sql.Open("sqlite", path+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	d := &Database{conn: conn, path: path}
	t.Cleanup(func() { _ = d.Close() })
	steps := GetMigrationsForTest()

	// v57 is no longer the LAST migration (v59 added project_extension_rules).
	// Locate it by the step that drops the legacy pending_inbox table instead
	// of assuming the slice's tail, then apply only the steps before it.
	hasPendingInbox := func(db *Database) bool {
		var name string
		return db.conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='pending_inbox'`).Scan(&name) == nil
	}
	probePath := filepath.Join(t.TempDir(), "pre-v57-probe.db")
	probeConn, err := sql.Open("sqlite", probePath+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	probe := &Database{conn: probeConn, path: probePath}
	t.Cleanup(func() { _ = probe.Close() })
	v57Index := -1
	before := false
	for i, step := range steps {
		if err := step(probe); err != nil {
			t.Fatalf("probe migration %d: %v", i+1, err)
		}
		after := hasPendingInbox(probe)
		if before && !after {
			v57Index = i
			break
		}
		before = after
	}
	if v57Index < 0 {
		t.Fatal("could not locate the v57 backfill+drop migration")
	}
	for i, step := range steps[:v57Index] {
		if err := step(d); err != nil {
			t.Fatalf("migration %d before v57: %v", i+1, err)
		}
	}
	return d, steps[v57Index]
}

func TestRemoteProjectMembersAndInboxTablesExist(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	// Tables must exist after migration. Legacy queues were dropped in v57.
	for _, tbl := range []string{"remote_project_members", "parking"} {
		var name string
		err := d.conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name)
		if err != nil || name != tbl {
			t.Fatalf("table %s missing: %v", tbl, err)
		}
	}

	// Enqueue + dequeue round-trip.
	id, err := d.EnqueueInbox(1, "did:ed25519:abc", "change_delta", `{"x":1}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if id == 0 {
		t.Fatal("enqueue returned 0 id")
	}
	entries, err := d.GetQueuedInbox(10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("get queued: %v len=%d", err, len(entries))
	}
	if err := d.MarkInboxDelivered(id); err != nil {
		t.Fatalf("mark delivered: %v", err)
	}
	entries2, _ := d.GetQueuedInbox(10)
	if len(entries2) != 0 {
		t.Fatalf("expected 0 queued after deliver, got %d", len(entries2))
	}

	// Dead-letter + expired paths.
	id2, _ := d.EnqueueInbox(2, "did:ed25519:def", "contact_request", `{}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	if err := d.MarkInboxDead(id2); err != nil {
		t.Fatalf("mark dead: %v", err)
	}
	id3, _ := d.EnqueueInbox(3, "did:ed25519:ghi", "force_sync", `{}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	if err := d.MarkInboxExpired(id3); err != nil {
		t.Fatalf("mark expired: %v", err)
	}

	// Writer unification: all three enqueues landed in parking, not in the
	// legacy pending_inbox table.
	var parked int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'pending_inbox'`).Scan(&parked); err != nil {
		t.Fatalf("count parking: %v", err)
	}
	if parked != 3 {
		t.Fatalf("parking rows = %d, want 3", parked)
	}

	// project_members round-trip.
	if err := d.AddRemoteProjectMember(7, nil, "did:ed25519:owner", "owner", "approved"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	members, err := d.GetRemoteProjectMembers(7)
	if err != nil || len(members) != 1 {
		t.Fatalf("get members: %v len=%d", err, len(members))
	}
	if members[0].DID != "did:ed25519:owner" {
		t.Fatalf("wrong did: %s", members[0].DID)
	}
	if err := d.MarkRemoteProjectMemberVerified(7, "did:ed25519:owner"); err != nil {
		t.Fatalf("mark verified: %v", err)
	}
	m, err := d.GetRemoteProjectMember(7, "did:ed25519:owner")
	if err != nil || m.VerifiedAt == "" {
		t.Fatalf("verified_at not set: %v %s", err, m.VerifiedAt)
	}
}

func TestGetRemoteProjectMemberNormalizedDID(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	const projectID int64 = 7
	const storedDID = "did:ed25519:X"
	if err := d.AddRemoteProjectMember(projectID, nil, storedDID, "collaborator", "approved"); err != nil {
		t.Fatalf("add member: %v", err)
	}

	for _, queryDID := range []string{
		storedDID,
		"did_ed25519_X",
		"did_ed25519_x",
		"did:ed25519:x",
		"DID:ED25519:X",
		" did_ed25519_X ",
	} {
		m, err := d.GetRemoteProjectMember(projectID, queryDID)
		if err != nil {
			t.Fatalf("GetRemoteProjectMember(%q): %v", queryDID, err)
		}
		if m.ProjectID != projectID || m.DID != storedDID || m.Status != "approved" {
			t.Fatalf("member=%+v, want keyed projectID=%d did=%q", m, projectID, storedDID)
		}
		if _, err := d.GetRemoteProjectMember(projectID+1, queryDID); err != sql.ErrNoRows {
			t.Fatalf("GetRemoteProjectMember other projectID err=%v, want sql.ErrNoRows", err)
		}
		if m.ID == projectID {
			t.Fatalf("test cannot distinguish member row id from projectID: %+v", m)
		}
		if _, err := d.GetRemoteProjectMember(m.ID, queryDID); err != sql.ErrNoRows {
			t.Fatalf("GetRemoteProjectMember keyed by member row id err=%v, want sql.ErrNoRows", err)
		}
	}

	const storedUnderscoreProjectID int64 = projectID + 2
	const storedUnderscoreDID = "did_ed25519_X"
	if err := d.AddRemoteProjectMember(storedUnderscoreProjectID, nil, storedUnderscoreDID, "collaborator", "approved"); err != nil {
		t.Fatalf("add member with underscore DID: %v", err)
	}
	for _, queryDID := range []string{
		storedDID,
		"did_ed25519_X",
		"did_ed25519_x",
		"did:ed25519:x",
		"DID:ED25519:X",
	} {
		m, err := d.GetRemoteProjectMember(storedUnderscoreProjectID, queryDID)
		if err != nil {
			t.Fatalf("GetRemoteProjectMember stored underscore query %q: %v", queryDID, err)
		}
		if m.ProjectID != storedUnderscoreProjectID || m.DID != storedUnderscoreDID || m.Status != "approved" {
			t.Fatalf("member=%+v, want keyed projectID=%d stored did=%q", m, storedUnderscoreProjectID, storedUnderscoreDID)
		}
	}
}

// TestParkingBackfillPendingOnly verifies D-20: only in-transit legacy rows
// migrate to the unified queue, with a fixed project+DID address and actor;
// resolved rows are archived/discarded.
func TestParkingBackfillPendingOnly(t *testing.T) {
	d, v57 := preV57DB(t)
	stamp := time.Now().UTC().Format("2006-01-02 15:04:05")
	future := time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02 15:04:05")

	seed := func(query string, args ...interface{}) int64 {
		t.Helper()
		res, err := d.conn.Exec(query, args...)
		if err != nil {
			t.Fatalf("seed legacy row: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	piQueued := seed(`INSERT INTO pending_inbox (project_id, member_did, kind, payload, attempts, next_retry_at, expires_at, status, created_at)
		VALUES (1, 'did:ed25519:member', 'change_delta', '{}', 0, ?, ?, 'queued', ?)`, stamp, future, stamp)
	piDone := seed(`INSERT INTO pending_inbox (project_id, member_did, kind, payload, attempts, next_retry_at, expires_at, status, created_at)
		VALUES (1, 'did:ed25519:member', 'change_delta', '{}', 0, ?, ?, 'done', ?)`, stamp, future, stamp)
	bqForwarded := seed(`INSERT INTO bridge_queues (project_id, source_instance_id, target_instance_id, direction, payload, status, attempts, created_at)
		VALUES (1, 'did:ed25519:src', 'did:ed25519:dst', 'down', '{}', 'forwarded', 0, ?)`, stamp)
	pcPending := seed(`INSERT INTO pending_changes (project_id, user_id, action, source_path, target_path, status, created_at)
		VALUES (1, 2, 'upload', 'a.mov', 'a.mov', 'pending', ?)`, stamp)
	icPending := seed(`INSERT INTO incoming_changes (remote_project_id, action, path, status, received_at)
		VALUES (5, 'upload', 'b.mov', 'pending', ?)`, stamp)

	if err := v57(d); err != nil {
		t.Fatalf("v57 migration: %v", err)
	}

	assertMigrated := func(id int64, source, wantState, wantDest string) {
		t.Helper()
		var state, dest, origin, actor string
		var ack sql.NullString
		err := d.conn.QueryRow(`SELECT state, dest_did, origin_did, actor, ack_at FROM parking WHERE legacy_source = ? AND legacy_id = ?`, source, id).
			Scan(&state, &dest, &origin, &actor, &ack)
		if err != nil {
			t.Fatalf("migrated row %s/%d missing: %v", source, id, err)
		}
		if state != wantState {
			t.Fatalf("%s/%d state = %q, want %q", source, id, state, wantState)
		}
		if dest == "" || origin == "" || actor == "" {
			t.Fatalf("%s/%d address incomplete: dest=%q origin=%q actor=%q", source, id, dest, origin, actor)
		}
		if wantDest != "" && dest != wantDest {
			t.Fatalf("%s/%d dest_did = %q, want %q", source, id, dest, wantDest)
		}
		if ack.Valid {
			t.Fatalf("%s/%d ack_at set before recipient confirmation", source, id)
		}
	}
	assertMigrated(piQueued, "pending_inbox", "parked", "")
	assertMigrated(bqForwarded, "bridge_queues", "delivered", "did:ed25519:dst")
	assertMigrated(pcPending, "pending_changes", "parked", "")
	assertMigrated(icPending, "incoming_changes", "delivered", "")

	for _, tc := range []struct {
		id     int64
		source string
	}{
		{piDone, "pending_inbox"},
		{pcPending + 1, "pending_changes"},
	} {
		var count int
		if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE legacy_source = ? AND legacy_id = ?`, tc.source, tc.id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("resolved legacy row %s/%d was migrated (count=%d)", tc.source, tc.id, count)
		}
	}
}

// TestLegacyTablesDropped verifies D-21: the four legacy tables disappear in
// the same v57 step, and a fresh database lands on the last migration version.
func TestLegacyTablesDropped(t *testing.T) {
	d, v57 := preV57DB(t)
	if err := v57(d); err != nil {
		t.Fatalf("v57 migration: %v", err)
	}
	for _, tbl := range []string{"pending_inbox", "bridge_queues", "pending_changes", "incoming_changes"} {
		var name string
		err := d.conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name = ?`, tbl).Scan(&name)
		if err != sql.ErrNoRows {
			t.Fatalf("legacy table %s still present after v57 (err=%v)", tbl, err)
		}
	}

	fresh := testDB(t)
	defer fresh.Close()
	if got, want := fresh.SchemaVersion(), len(GetMigrationsForTest()); got != want {
		t.Fatalf("fresh DB schema version = %d, want %d", got, want)
	}
}
