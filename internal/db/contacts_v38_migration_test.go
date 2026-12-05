package db

// v38 reachable-tunnel migration tests (22.11-01, D-15, owner verdict
// "one-way"): column plus index convergence, backfill-writes-nothing,
// server_url merge order, upsert fill with COALESCE preservation, and
// verified_at staying empty until the first authenticated peer exchange.
// Shape follows contacts_v37_migration_test.go (PRAGMA table_info helper,
// index-exists helper, fresh-DB converge, pre-DB merge, pinned step count).

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func contactsV38Columns(t *testing.T, conn *sql.DB) map[string]bool {
	t.Helper()
	rows, err := conn.Query(`PRAGMA table_info(contacts)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(contacts): %v", err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols[name] = true
	}
	return cols
}

func contactsV38IndexExists(t *testing.T, conn *sql.DB, name string) bool {
	t.Helper()
	var found string
	err := conn.QueryRow(
		`SELECT name FROM sqlite_master WHERE type = 'index' AND name = ?`, name,
	).Scan(&found)
	return err == nil && found == name
}

func TestContactsV38_FreshDBConverges(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "v38fresh.db"))
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	// Pinned via GetMigrationsForTest: a fresh DB lands on len(migrations)
	// (22.11-02 v39 appended after v38; 22.12-review v40 after v39).
	// 23.14 parking-2-0: v52..v56 appended, v38 is now the eighth-to-last step.
	steps := GetMigrationsForTest()
	// v43..v50 appended after v42; v51 appended after v50; v52..v56 appended; v38 is now the
	// fourteenth-to-last step.
	// 23.15 appends the v57 unified-queue step, so the slice grows to 45.
	// Pin the floor instead of an exact count so future migrations do not
	// invalidate this tunnel-address-step regression test.
	if len(steps) < 44 {
		t.Fatalf("migrations = %d steps, want at least 44 (v38 tunnel-address step missing or misplaced)", len(steps))
	}
	if v := d.SchemaVersion(); v != len(steps) {
		t.Fatalf("schema version = %d, want %d", v, len(steps))
	}

	cols := contactsV38Columns(t, d.conn)
	for _, col := range []string{"server_url", "tailcat_addr", "verified_at", "did"} {
		if !cols[col] {
			t.Errorf("contacts table is missing the %s column after v38", col)
		}
	}
	if !contactsV38IndexExists(t, d.conn, "idx_contacts_server_url") {
		t.Error("idx_contacts_server_url missing after v38")
	}
	if !contactsV38IndexExists(t, d.conn, "idx_contacts_local_did") {
		t.Error("idx_contacts_local_did (partial unique) missing after v38")
	}
}

func TestContactsV38_MigrationMergesDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v38pre.db")
	conn, err := sql.Open("sqlite", path+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Post-v37 shape verbatim (v35 DDL + did column, no v38 columns yet),
	// version one step behind the v38 step (mechanical user_version = slice
	// position: v37 converged the DB at 25).
	if _, err := conn.Exec(`CREATE TABLE contacts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		local_user_id INTEGER NOT NULL,
		remote_user_id INTEGER NOT NULL,
		display_name TEXT,
		tailcat_addr TEXT,
		did TEXT DEFAULT '',
		last_seen DATETIME,
		added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(local_user_id, remote_user_id)
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA user_version = 25`); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO contacts (local_user_id, remote_user_id, display_name, tailcat_addr, did, last_seen, added_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`
	// Duplicate pair sharing one DID: older row carries the stale reachable
	// address, newer row the fresh one; merge must keep the newest (D-15).
	if _, err := conn.Exec(insert, 1, 10, "Viejo", "100.64.0.1:41641", testOwnerDID, "2026-01-01 10:00:00", "2026-01-01 10:00:00"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(insert, 1, 11, "Nuevo", "100.64.0.2:41641", testOwnerDID, "2026-02-01 10:00:00", "2026-02-01 10:00:00"); err != nil {
		t.Fatal(err)
	}
	// Empty-DID row: must survive untouched with empty tunnel columns.
	if _, err := conn.Exec(insert, 1, 12, "Pendiente", "", "", nil, "2026-03-01 10:00:00"); err != nil {
		t.Fatal(err)
	}

	// Run ONLY the v38 step, pinned via GetMigrationsForTest (thirteenth-to-last
	// since 22.11-02 appended v39, 22.12-review v40, v41 (admin flag), v42 (incoming_shares tc_addr/tc_port)
	// and v43..v50 after it; v51 after v50; v52..v56 after v51.
	steps := GetMigrationsForTest()
	// 23.15 appended the v57 step at the end; the pinned index below is unchanged.
	if len(steps) < 45 {
		t.Fatalf("migrations = %d steps, want at least 45", len(steps))
	}
	wrapped := &Database{conn: conn, path: path}
	if err := steps[25](wrapped); err != nil {
		t.Fatalf("v38 step failed: %v", err)
	}

	cols := contactsV38Columns(t, conn)
	for _, col := range []string{"server_url", "verified_at"} {
		if !cols[col] {
			t.Fatalf("v38 step did not add the %s column", col)
		}
	}

	// Backfill writes nothing: the merged row keeps empty server_url and
	// verified_at (never invented), newest tailcat_addr wins.
	var merged struct {
		addr       sql.NullString
		serverURL  sql.NullString
		verifiedAt sql.NullString
	}
	if err := conn.QueryRow(
		`SELECT tailcat_addr, server_url, verified_at FROM contacts WHERE local_user_id = 1 AND did = ?`, testOwnerDID,
	).Scan(&merged.addr, &merged.serverURL, &merged.verifiedAt); err != nil {
		t.Fatalf("merged DID row missing: %v", err)
	}
	if merged.addr.String != "100.64.0.2:41641" {
		t.Errorf("merge kept tailcat_addr %q, want newest 100.64.0.2:41641", merged.addr.String)
	}
	if merged.serverURL.String != "" {
		t.Errorf("backfill invented server_url %q, want empty", merged.serverURL.String)
	}
	if merged.verifiedAt.String != "" {
		t.Errorf("backfill invented verified_at %q, want empty (sin verificar)", merged.verifiedAt.String)
	}

	// Empty-DID row survives with empty tunnel columns.
	var pendingURL, pendingVerified sql.NullString
	if err := conn.QueryRow(
		`SELECT server_url, verified_at FROM contacts WHERE local_user_id = 1 AND remote_user_id = 12`,
	).Scan(&pendingURL, &pendingVerified); err != nil {
		t.Fatalf("empty-DID row did not survive migration: %v", err)
	}
	if pendingURL.String != "" || pendingVerified.String != "" {
		t.Errorf("empty-DID row altered: server_url=%q verified_at=%q", pendingURL.String, pendingVerified.String)
	}
}

func TestContactsV38_UpsertFillAndVerify(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "v38fill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	const didA = "did:ed25519:EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"

	// Both-accepts fill shape: tunnel pair persisted on first write...
	id1, err := d.UpsertContactByDID(1, didA, "Alice", "100.64.0.9:41641", "http://alice:9091")
	if err != nil {
		t.Fatalf("UpsertContactByDID with tunnel pair: %v", err)
	}
	// ...empty values never clobber stored ones (COALESCE NULLIF pattern)...
	id1b, err := d.UpsertContactByDID(1, didA, "", "", "")
	if err != nil {
		t.Fatalf("UpsertContactByDID empty refresh: %v", err)
	}
	if id1b != id1 {
		t.Errorf("DID upsert not idempotent: %d then %d", id1, id1b)
	}
	// ...and the integer-pair path persists server_url the same way.
	if _, err := d.UpsertContact(1, 42, "Bob", "100.64.0.10:41641", "http://bob:9091"); err != nil {
		t.Fatalf("UpsertContact with tunnel pair: %v", err)
	}
	if _, err := d.UpsertContact(1, 42, "", "", ""); err != nil {
		t.Fatalf("UpsertContact empty refresh: %v", err)
	}

	contacts, err := d.GetContacts(1)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	byKey := map[string]Contact{}
	for _, c := range contacts {
		if c.DID != "" {
			byKey[c.DID] = c
		} else {
			byKey["int"] = c
		}
	}
	a, ok := byKey[didA]
	if !ok {
		t.Fatalf("GetContacts missing didA row (got %d rows)", len(contacts))
	}
	if a.TailcatAddr != "100.64.0.9:41641" || a.ServerURL != "http://alice:9091" {
		t.Errorf("didA row lost tunnel pair: addr=%q url=%q", a.TailcatAddr, a.ServerURL)
	}
	if a.VerifiedAt != "" {
		t.Errorf("accept fill verified the contact (verified_at=%q): fills never verify", a.VerifiedAt)
	}
	b, ok := byKey["int"]
	if !ok {
		t.Fatal("GetContacts missing integer-pair row")
	}
	if b.TailcatAddr != "100.64.0.10:41641" || b.ServerURL != "http://bob:9091" {
		t.Errorf("int row lost tunnel pair: addr=%q url=%q", b.TailcatAddr, b.ServerURL)
	}

	// verified_at completes solely on the first authenticated peer
	// exchange: first mark stamps, later marks never re-stamp.
	if err := d.MarkContactVerified(1, didA); err != nil {
		t.Fatalf("MarkContactVerified: %v", err)
	}
	first := contactVerifiedAt(t, d, didA)
	if first == "" {
		t.Fatal("MarkContactVerified left verified_at empty")
	}
	if err := d.MarkContactVerified(1, didA); err != nil {
		t.Fatalf("second MarkContactVerified: %v", err)
	}
	if second := contactVerifiedAt(t, d, didA); second != first {
		t.Errorf("second mark re-stamped verified_at: %q then %q", first, second)
	}
	// Empty DID never verifies anything.
	if err := d.MarkContactVerified(1, ""); err != nil {
		t.Fatalf("empty-DID MarkContactVerified: %v", err)
	}
}

func contactVerifiedAt(t *testing.T, d *Database, did string) string {
	t.Helper()
	contacts, err := d.GetContacts(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.DID == did {
			return c.VerifiedAt
		}
	}
	t.Fatalf("contact %s not found", did)
	return ""
}
