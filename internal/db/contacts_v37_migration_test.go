package db

// v37 DID migration tests (22.10-02, D-01/D-02, owner verdict
// "merge-now (with backup)"): column plus index convergence, one-way merge
// keeping the newest address per transport (T-22.10-04), empty-DID survival,
// UpsertContactByDID round-trip, and opportunistic BindContactDID.

import (
	"database/sql"
	"path/filepath"
	"testing"
)

const testOwnerDID = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func contactsV37Columns(t *testing.T, conn *sql.DB) map[string]bool {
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

func contactsV37IndexExists(t *testing.T, conn *sql.DB, name string) bool {
	t.Helper()
	var found string
	err := conn.QueryRow(
		`SELECT name FROM sqlite_master WHERE type = 'index' AND name = ?`, name,
	).Scan(&found)
	return err == nil && found == name
}

func TestContactsV37_FreshDBConverges(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "v37fresh.db"))
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	// Pinned via GetMigrationsForTest: the DID step is the last one — it
	// follows the v36-labelled step in comment versioning (D-01). NOTE: the
	// mechanical user_version follows the slice position, NOT the vNN
	// comment labels (see SchemaVersionAutoSyncRebuild), so a fresh DB lands
	// on len(migrations), not on a literal 37 — plan deviation documented in
	// SUMMARY. (22.11-01: v38 appended one step after this test was written,
	// so the pin moved from 25 to 26; the DID step is no longer last.
	// 22.11-02: v39 appended after v38, pin 26 to 27, DID step third-last.
	// 22.12 review BL-01: v40 (owner-side lock column) appended, pin 27 to
	// 28, DID step fourth-last.)
	// 23.14 parking-2-0: v52..v56 appended, pin 28 to 32, DID step
	// eighth-to-last.
	steps := GetMigrationsForTest()
	// v43..v50 appended after v42; v51 appended after v50; v52..v56 appended; v37 is now the
	// fourteenth-to-last step.
	// 23.15 appends the v57 unified-queue step, so the slice grows to 45.
	// Pin the floor instead of an exact count so future migrations do not
	// invalidate this DID-step regression test.
	if len(steps) < 44 {
		t.Fatalf("migrations = %d steps, want at least 44 (v37 DID step missing or misplaced)", len(steps))
	}
	if v := d.SchemaVersion(); v != len(steps) {
		t.Fatalf("schema version = %d, want %d", v, len(steps))
	}

	cols := contactsV37Columns(t, d.conn)
	if !cols["did"] {
		t.Fatal("contacts table is missing the did column after v37")
	}
	if !contactsV37IndexExists(t, d.conn, "idx_contacts_did") {
		t.Error("idx_contacts_did missing after v37")
	}
	if !contactsV37IndexExists(t, d.conn, "idx_contacts_local_did") {
		t.Error("idx_contacts_local_did (partial unique) missing after v37")
	}
}

func TestContactsV37_MigrationMergesDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v37pre.db")
	conn, err := sql.Open("sqlite", path+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Pre-DID shape: v35 contacts DDL verbatim, version one step behind the
	// DID step (mechanical user_version = slice position, not the vNN label).
	if _, err := conn.Exec(`CREATE TABLE contacts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		local_user_id INTEGER NOT NULL,
		remote_user_id INTEGER NOT NULL,
		display_name TEXT,
		tailcat_addr TEXT,
		last_seen DATETIME,
		added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(local_user_id, remote_user_id)
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA user_version = 24`); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO contacts (local_user_id, remote_user_id, display_name, tailcat_addr, last_seen, added_at)
		VALUES (?, ?, ?, ?, ?, ?)`
	// Duplicate pair sharing one DID: older row carries the stale address,
	// newer row the fresh one; merge must keep the newest address (T-22.10-04).
	if _, err := conn.Exec(insert, 1, 10, "Viejo", "100.64.0.1:41641", "2026-01-01 10:00:00", "2026-01-01 10:00:00"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(insert, 1, 11, "Nuevo", "100.64.0.2:41641", "2026-02-01 10:00:00", "2026-02-01 10:00:00"); err != nil {
		t.Fatal(err)
	}
	// Empty-DID row: DID unknowable offline, must survive untouched.
	if _, err := conn.Exec(insert, 1, 12, "Pendiente", "", nil, "2026-03-01 10:00:00"); err != nil {
		t.Fatal(err)
	}
	// Same DID under a different local user: a different owner's view, must
	// NOT fold into the local=1 group.
	if _, err := conn.Exec(insert, 2, 10, "Otro", "100.64.0.3:41641", "2026-02-15 10:00:00", "2026-02-15 10:00:00"); err != nil {
		t.Fatal(err)
	}
	// Backfill the did values a pre-v37 DB would carry after the ALTER
	// default (''), then set the known DIDs as a live handshake would have.
	if _, err := conn.Exec(`ALTER TABLE contacts ADD COLUMN did TEXT DEFAULT ''`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`UPDATE contacts SET did = ? WHERE local_user_id = 1 AND remote_user_id IN (10, 11)`, testOwnerDID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`UPDATE contacts SET did = ? WHERE local_user_id = 2`, testOwnerDID); err != nil {
		t.Fatal(err)
	}

	// Run the DID step pinned by position (D-02 merge-now): it is the
	// fifteenth-to-last step since 22.11-01 appended v38, 22.11-02 v39,
	// 22.12-review v40 (owner-side lock column), v41 (admin flag), v42 (incoming_shares tc_addr/tc_port)
	// and v43..v50 after it; v51 after v50; v52..v56 after v51.
	steps := GetMigrationsForTest()
	// 23.15 appended the v57 step at the end; the pinned index below is unchanged.
	if len(steps) < 45 {
		t.Fatalf("migrations = %d steps, want at least 45", len(steps))
	}
	wrapped := &Database{conn: conn, path: path}
	if err := steps[24](wrapped); err != nil {
		t.Fatalf("v37 step failed: %v", err)
	}

	// Local user 1: merged DID row plus the untouched pending row.
	var local1 int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM contacts WHERE local_user_id = 1`).Scan(&local1); err != nil {
		t.Fatal(err)
	}
	if local1 != 2 {
		t.Fatalf("local_user_id=1 has %d rows, want 2 (merged DID row + pending empty-DID row)", local1)
	}
	var merged struct {
		did         string
		displayName sql.NullString
		addr        sql.NullString
		lastSeen    sql.NullString
		addedAt     sql.NullString
	}
	if err := conn.QueryRow(
		`SELECT did, display_name, tailcat_addr, last_seen, added_at
		 FROM contacts WHERE local_user_id = 1 AND did = ?`, testOwnerDID,
	).Scan(&merged.did, &merged.displayName, &merged.addr, &merged.lastSeen, &merged.addedAt); err != nil {
		t.Fatalf("merged DID row missing: %v", err)
	}
	if merged.addr.String != "100.64.0.2:41641" {
		t.Errorf("merge kept tailcat_addr %q, want the newest 100.64.0.2:41641 (T-22.10-04)", merged.addr.String)
	}
	if merged.displayName.String != "Nuevo" {
		t.Errorf("merge kept display_name %q, want most-recent non-empty %q", merged.displayName.String, "Nuevo")
	}
	if merged.lastSeen.String != "2026-02-01 10:00:00" && merged.lastSeen.String != "2026-02-01T10:00:00Z" {
		t.Errorf("merge kept last_seen %q, want max 2026-02-01 10:00:00", merged.lastSeen.String)
	}
	if merged.addedAt.String != "2026-01-01 10:00:00" && merged.addedAt.String != "2026-01-01T10:00:00Z" {
		t.Errorf("merge kept added_at %q, want earliest 2026-01-01 10:00:00", merged.addedAt.String)
	}

	// Empty-DID row survives migration untouched (never blocks on
	// unknowable DIDs).
	var pendingName sql.NullString
	var pendingDID sql.NullString
	if err := conn.QueryRow(
		`SELECT display_name, did FROM contacts WHERE local_user_id = 1 AND remote_user_id = 12`,
	).Scan(&pendingName, &pendingDID); err != nil {
		t.Fatalf("empty-DID row did not survive migration: %v", err)
	}
	if pendingName.String != "Pendiente" || pendingDID.String != "" {
		t.Errorf("empty-DID row altered: name=%q did=%q", pendingName.String, pendingDID.String)
	}

	// Other local user's row untouched (merge is scoped per local user).
	var otherCount int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM contacts WHERE local_user_id = 2`).Scan(&otherCount); err != nil {
		t.Fatal(err)
	}
	if otherCount != 1 {
		t.Errorf("local_user_id=2 has %d rows, want 1 (no cross-owner folding)", otherCount)
	}
}

func TestUpsertContactByDID_RoundTrip(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "bydid.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	const didA = "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	const didB = "did:ed25519:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"

	id1, err := d.UpsertContactByDID(1, didA, "Alice", "100.64.0.9:41641", "")
	if err != nil {
		t.Fatalf("first UpsertContactByDID: %v", err)
	}
	if id1 == 0 {
		t.Fatal("UpsertContactByDID returned id 0")
	}
	// Idempotent second call: same row, name refreshes, empty address keeps
	// the stored one (same ON CONFLICT shape as UpsertContact).
	id1b, err := d.UpsertContactByDID(1, didA, "Alice Nueva", "", "")
	if err != nil {
		t.Fatalf("second UpsertContactByDID: %v", err)
	}
	if id1b != id1 {
		t.Errorf("DID upsert not idempotent: %d then %d", id1, id1b)
	}
	// A second DID for the same local user coexists (negative placeholder
	// remote ids never collide with real user ids).
	id2, err := d.UpsertContactByDID(1, didB, "Bob", "100.64.0.10:41641", "")
	if err != nil {
		t.Fatalf("second-DID UpsertContactByDID: %v", err)
	}
	if id2 == id1 {
		t.Error("two DIDs collapsed into one row")
	}
	// Empty DID is rejected: unkeyed rows stay on the integer-pair path.
	if _, err := d.UpsertContactByDID(1, "", "Nadie", "", ""); err == nil {
		t.Error("UpsertContactByDID with empty DID should fail")
	}

	contacts, err := d.GetContacts(1)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	byDID := map[string]Contact{}
	for _, c := range contacts {
		byDID[c.DID] = c
	}
	a, ok := byDID[didA]
	if !ok {
		t.Fatalf("GetContacts missing didA row (got %d rows)", len(contacts))
	}
	if a.DisplayName != "Alice Nueva" || a.TailcatAddr != "100.64.0.9:41641" {
		t.Errorf("didA row = name %q addr %q, want refreshed name with preserved addr", a.DisplayName, a.TailcatAddr)
	}
	if _, ok := byDID[didB]; !ok {
		t.Error("GetContacts missing didB row")
	}

	// Integer-pair rows with empty DID never collide with each other (they
	// are excluded from the partial unique index).
	if _, err := d.UpsertContact(1, 97, "Int97", "", ""); err != nil {
		t.Fatalf("UpsertContact 97: %v", err)
	}
	if _, err := d.UpsertContact(1, 98, "Int98", "", ""); err != nil {
		t.Fatalf("UpsertContact 98: %v", err)
	}

	// Opportunistic bind: empty-DID row binds once to a newly learned DID,
	// never re-points, never blanks on empty input. (Binds a fresh DID —
	// didA/didB already key rows for this local user.)
	const didC = "did:ed25519:DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	if _, err := d.UpsertContact(1, 99, "Int99", "", ""); err != nil {
		t.Fatalf("UpsertContact 99: %v", err)
	}
	if err := d.BindContactDID(1, 99, didC); err != nil {
		t.Fatalf("BindContactDID: %v", err)
	}
	if err := d.BindContactDID(1, 99, didB); err != nil {
		t.Fatalf("second BindContactDID: %v", err)
	}
	if err := d.BindContactDID(1, 99, ""); err != nil {
		t.Fatalf("empty BindContactDID: %v", err)
	}
	contacts, err = d.GetContacts(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.RemoteUserID == 99 && c.DID != didC {
			t.Errorf("bound row re-pointed or blanked: did=%q want %q", c.DID, didC)
		}
	}
}
