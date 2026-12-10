package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrationsFreshDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	if v := d.SchemaVersion(); v != len(migrations) {
		t.Fatalf("schema version = %d, want %d", v, len(migrations))
	}

	// Tablas núcleo presentes.
	// v57 dropped the four legacy queues (pending_changes, incoming_changes,
	// bridge_queues, pending_inbox); parking is the only queue left.
	for _, table := range []string{"users", "projects", "project_members",
		"project_invites", "persistent_resources",
		"activity_log", "activity_seen", "remote_projects", "settings",
		"project_manifest_cache", "incoming_shares", "local_backups",
		"project_exclusions", "bridge_state", "trash_items", "parking"} {
		var name string
		err := d.conn.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %s missing: %v", table, err)
		}
	}

	// Settings operativos de inmediato.
	if err := d.SetSetting("k", "v"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if got, _ := d.GetSetting("k"); got != "v" {
		t.Fatalf("GetSetting = %q", got)
	}
}

func TestMigrationsIdempotentReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.db")
	d, err := New(path)
	if err != nil {
		t.Fatal(err)
	}

	// Simula una DB pre-versionado: todo el esquema existe pero
	// user_version está a 0; reabrir debe re-ejecutar todos los pasos sin
	// fallar y dejar la versión correcta.
	if _, err := d.conn.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	d.Close()

	d2, err := New(path)
	if err != nil {
		t.Fatalf("reopen with replayed migrations: %v", err)
	}
	defer d2.Close()

	if v := d2.SchemaVersion(); v != len(migrations) {
		t.Fatalf("schema version after replay = %d, want %d", v, len(migrations))
	}
}

func TestMigrationV6(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v6.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	if v := d.SchemaVersion(); v < 6 {
		t.Fatalf("schema version = %d, want >= 6", v)
	}

	var hasMtime, hasHash bool
	// v6 added the fingerprint columns to incoming_changes; v57 folded that
	// queue into parking, which carries the same mtime/hash footprint.
	rows, err := d.conn.Query(`PRAGMA table_info(parking)`)
	if err != nil {
		t.Fatalf("failed to query table_info: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, dtype string
		var notnull int
		var dflt, pk sql.NullString
		if err := rows.Scan(&cid, &name, &dtype, &notnull, &dflt, &pk); err != nil {
			continue
		}
		if name == "mtime" {
			hasMtime = true
		}
		if name == "hash" {
			hasHash = true
		}
	}
	if !hasMtime {
		t.Error("parking missing mtime column")
	}
	if !hasHash {
		t.Error("parking missing hash column")
	}

	var numBackups int
	err = d.conn.QueryRow(`SELECT COUNT(*) FROM local_backups`).Scan(&numBackups)
	if err != nil {
		t.Fatalf("failed to check local_backups table: %v", err)
	}
	if numBackups != 0 {
		t.Errorf("expected 0 backups initially, got %d", numBackups)
	}
}

func TestLocalBackupsCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "localbackups.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	projID := proj.ID
	backupID, err := d.CreateLocalBackup(projID, "test.mp4", ".espejosync/backup/20260101-120000/test.mp4", "recurso", "overwrite", 1024, nil)
	if err != nil {
		t.Fatalf("CreateLocalBackup failed: %v", err)
	}

	backups, err := d.ListLocalBackups(projID)
	if err != nil {
		t.Fatalf("ListLocalBackups failed: %v", err)
	}
	if len(backups) != 1 {
		t.Fatalf("expected 1 backup, got %d", len(backups))
	}

	backup, err := d.GetLocalBackup(backupID)
	if err != nil {
		t.Fatalf("GetLocalBackup failed: %v", err)
	}
	if backup.OriginalPath != "test.mp4" {
		t.Errorf("expected OriginalPath 'test.mp4', got %q", backup.OriginalPath)
	}

	if err := d.MarkLocalBackupRestored(backupID); err != nil {
		t.Fatalf("MarkLocalBackupRestored failed: %v", err)
	}

	if err := d.DeleteLocalBackup(backupID); err != nil {
		t.Fatalf("DeleteLocalBackup failed: %v", err)
	}

	backups, err = d.ListLocalBackups(projID)
	if err != nil {
		t.Fatalf("ListLocalBackups after delete failed: %v", err)
	}
	if len(backups) != 0 {
		t.Errorf("expected 0 backups after delete, got %d", len(backups))
	}
}

func TestSettingsHelpers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	cat := d.GetDefaultFingerprintCategory()
	if cat != "proyecto" {
		t.Errorf("expected default category 'proyecto', got %q", cat)
	}

	if err := d.SetDefaultFingerprintCategory("recurso"); err != nil {
		t.Fatalf("SetDefaultFingerprintCategory failed: %v", err)
	}
	cat = d.GetDefaultFingerprintCategory()
	if cat != "recurso" {
		t.Errorf("expected category 'recurso', got %q", cat)
	}

	diffBytes := int64(2097152)
	if err := d.SetConflictDiffMaxBytes(diffBytes); err != nil {
		t.Fatalf("SetConflictDiffMaxBytes failed: %v", err)
	}
	got := d.GetConflictDiffMaxBytes()
	if got != diffBytes {
		t.Errorf("expected diff_max_bytes %d, got %d", diffBytes, got)
	}

	if err := d.SetBackupMaxAgeDays(30); err != nil {
		t.Fatalf("SetBackupMaxAgeDays failed: %v", err)
	}
	gotDays := d.GetBackupMaxAgeDays()
	if gotDays != 30 {
		t.Errorf("expected backup_max_age_days 30, got %d", gotDays)
	}

	if err := d.SetBackupMaxPerPath(5); err != nil {
		t.Fatalf("SetBackupMaxPerPath failed: %v", err)
	}
	gotPerPath := d.GetBackupMaxPerPath()
	if gotPerPath != 5 {
		t.Errorf("expected backup_max_per_path 5, got %d", gotPerPath)
	}
}

// TestPersistentAutoSyncMigrationForced covers the v32 step (22-14/R22-04):
// auto_sync becomes NOT NULL DEFAULT 1, re-opening an old database backfills
// every existing row to auto_sync=1, and a NULL auto_sync is refused.
func TestPersistentAutoSyncMigrationForced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "autosync.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	owner, err := d.CreateUser("owner", "password", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	project, err := d.CreateProject("Autosync", "Test", filepath.Join(t.TempDir(), "project"), owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// A legacy mark with the pre-22-14 auto_sync=0 semantics, plus a row
	// inserted without the auto_sync column at all (the old two-column shape).
	if _, err := d.conn.Exec(
		`INSERT INTO persistent_resources (project_id, resource_path, created_by, kind, auto_sync) VALUES (?, ?, ?, 'persistent', 0)`,
		project.ID, "legacy.txt", owner.ID,
	); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	if _, err := d.conn.Exec(
		`INSERT INTO persistent_resources (project_id, resource_path, created_by) VALUES (?, ?, ?)`,
		project.ID, "minimal.txt", owner.ID,
	); err != nil {
		t.Fatalf("insert minimal row: %v", err)
	}

	// Rewind to the step before the auto_sync rebuild and reopen: only that
	// migration re-runs, which must backfill all existing rows to auto_sync=1.
	// The target is the rebuild's own schema version, NOT len(migrations)-1 —
	// later migrations (e.g. the activity_log index) don't touch this table and
	// would silently make the rewind a no-op.
	if _, err := d.conn.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, SchemaVersionAutoSyncRebuild-1)); err != nil {
		t.Fatalf("rewind schema version: %v", err)
	}
	d.Close()

	d2, err := New(path)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer d2.Close()

	resources, err := d2.ListPersistent(project.ID)
	if err != nil {
		t.Fatalf("ListPersistent failed: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 persistent resources, got %d", len(resources))
	}
	for _, r := range resources {
		if !r.AutoSync {
			t.Fatalf("expected auto_sync=true for %s after backfill", r.ResourcePath)
		}
		if r.Kind != PersistentKindOrdinary {
			t.Fatalf("expected kind=%s for %s, got %s", PersistentKindOrdinary, r.ResourcePath, r.Kind)
		}
	}

	// NOT NULL: storing a NULL auto_sync must be refused by the schema.
	if _, err := d2.conn.Exec(
		`INSERT INTO persistent_resources (project_id, resource_path, created_by, kind, auto_sync) VALUES (?, ?, ?, 'persistent', NULL)`,
		project.ID, "null.txt", owner.ID,
	); err == nil {
		t.Fatal("expected NOT NULL violation when auto_sync is NULL")
	}
}

func TestApproveAppliedChangeDeletesRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approve-delete.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	changeID, err := d.CreatePendingChangeFull(proj.ID, user.ID, "update", "/path/file", "/path/file", "details", "", "", "")
	if err != nil {
		t.Fatalf("CreatePendingChangeFull failed: %v", err)
	}

	if err := d.MarkPendingChangeApplied(changeID, ""); err != nil {
		t.Fatalf("MarkPendingChangeApplied failed: %v", err)
	}

	if err := d.ApproveAppliedChange(changeID, user.ID); err != nil {
		t.Fatalf("ApproveAppliedChange failed: %v", err)
	}

	if _, err := d.GetPendingChange(changeID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after approve, got %v", err)
	}

	var count int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, changeID).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows after approve, got %d", count)
	}
}

func TestSetParkingStateApproved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parking-approved.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	changeID, err := d.CreatePendingChangeFull(proj.ID, user.ID, "update", "/path/file", "/path/file", "details", "", "", "")
	if err != nil {
		t.Fatalf("CreatePendingChangeFull failed: %v", err)
	}

	if err := d.SetParkingStateApproved(changeID); err != nil {
		t.Fatalf("SetParkingStateApproved failed: %v", err)
	}

	// state debe persistirse como 'approved' y ser legible de vuelta.
	var state string
	if err := d.conn.QueryRow(`SELECT state FROM parking WHERE id = ?`, changeID).Scan(&state); err != nil {
		t.Fatalf("query state failed: %v", err)
	}
	if state != "approved" {
		t.Fatalf("expected state=approved, got %q", state)
	}
}

func TestRejectPendingChangePersistsReason(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reject-reason.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	changeID, err := d.CreatePendingChangeFull(proj.ID, user.ID, "update", "/path/file", "/path/file", "details", "", "", "")
	if err != nil {
		t.Fatalf("CreatePendingChangeFull failed: %v", err)
	}

	if err := d.MarkPendingChangeApplied(changeID, ""); err != nil {
		t.Fatalf("MarkPendingChangeApplied failed: %v", err)
	}

	const reason = "no encaja en el alcance del proyecto"
	if err := d.RejectPendingChange(changeID, user.ID, reason); err != nil {
		t.Fatalf("RejectPendingChange failed: %v", err)
	}

	// La fila se conserva con estado 'rejected' y el motivo de rechazo.
	ch, err := d.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("expected row to persist after reject, got %v", err)
	}
	if ch.State != "rejected" {
		t.Fatalf("expected state=rejected after reject, got %q", ch.State)
	}
	if ch.RejectionReason != reason {
		t.Fatalf("expected rejection_reason=%q, got %q", reason, ch.RejectionReason)
	}
}

func TestAcceptPendingChangeDeletesRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accept-delete.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	changeID, err := d.CreatePendingChangeFull(proj.ID, user.ID, "update", "/path/file", "/path/file", "details", "", "", "")
	if err != nil {
		t.Fatalf("CreatePendingChangeFull failed: %v", err)
	}

	if err := d.MarkPendingChangeApplied(changeID, ""); err != nil {
		t.Fatalf("MarkPendingChangeApplied failed: %v", err)
	}

	if err := d.AcceptPendingChange(changeID, user.ID); err != nil {
		t.Fatalf("AcceptPendingChange failed: %v", err)
	}

	if _, err := d.GetPendingChange(changeID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after accept, got %v", err)
	}

	var count int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, changeID).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows after accept, got %d", count)
	}
}

func TestSetIncomingChangeStatusDeletesRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incoming-delete.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create a remote project to associate the incoming change with.
	if err := d.AddRemoteProject("http://localhost:7000", "remote-proj", 1, "/tmp/rp", "owner", "user", "pass", "", 0); err != nil {
		t.Fatalf("AddRemoteProject failed: %v", err)
	}

	changeID, err := d.CreateIncomingChange(1, "update", "/path/file", "/path/file", 1024, 0, "hash")
	if err != nil {
		t.Fatalf("CreateIncomingChange failed: %v", err)
	}

	if err := d.SetIncomingChangeStatus(changeID, "accepted"); err != nil {
		t.Fatalf("SetIncomingChangeStatus accepted failed: %v", err)
	}

	if _, err := d.GetIncomingChange(changeID); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after accepted, got %v", err)
	}

	var count int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, changeID).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows after accepted, got %d", count)
	}

	// Also test rejected status.
	changeID2, err := d.CreateIncomingChange(1, "update", "/path/file2", "/path/file2", 2048, 0, "hash2")
	if err != nil {
		t.Fatalf("CreateIncomingChange failed: %v", err)
	}

	if err := d.SetIncomingChangeStatus(changeID2, "rejected"); err != nil {
		t.Fatalf("SetIncomingChangeStatus rejected failed: %v", err)
	}

	if _, err := d.GetIncomingChange(changeID2); err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows after rejected, got %v", err)
	}

	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, changeID2).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows after rejected, got %d", count)
	}
}

func TestParkingTTLDays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ttl.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	if got := d.ParkingTTLDays(); got != 7 {
		t.Fatalf("default TTL = %d, want 7", got)
	}

	if err := d.SetParkingTTLDays(1); err != nil {
		t.Fatalf("SetParkingTTLDays(1): %v", err)
	}
	if got := d.ParkingTTLDays(); got != 1 {
		t.Fatalf("TTL after set 1 = %d, want 1", got)
	}

	if err := d.SetParkingTTLDays(30); err != nil {
		t.Fatalf("SetParkingTTLDays(30): %v", err)
	}
	if got := d.ParkingTTLDays(); got != 30 {
		t.Fatalf("TTL after set 30 = %d, want 30", got)
	}

	// clamp: stored 0/31 invalid -> SetParkingTTLDays rejects
	for _, bad := range []int{0, 31, -1, 32} {
		if err := d.SetParkingTTLDays(bad); err == nil {
			t.Fatalf("SetParkingTTLDays(%d) should error", bad)
		}
	}
	// clamp on read: if a bogus value somehow stored, ParkingTTLDays clamps
	if err := d.SetSetting("parking_ttl_days", "0"); err != nil {
		t.Fatalf("SetSetting bogus: %v", err)
	}
	if got := d.ParkingTTLDays(); got != 7 {
		t.Fatalf("clamp 0 -> %d, want default 7", got)
	}
	if err := d.SetSetting("parking_ttl_days", "100"); err != nil {
		t.Fatalf("SetSetting bogus2: %v", err)
	}
	if got := d.ParkingTTLDays(); got != 30 {
		t.Fatalf("clamp 100 -> %d, want 30", got)
	}
	// restore valid
	if err := d.SetParkingTTLDays(7); err != nil {
		t.Fatalf("restore: %v", err)
	}
}

func TestGetParkingRowRef(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ref.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	res, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (42, 'pending_changes', 'to_authority', 'change_delta', 'parked', 'queued', 'owner', 'origin', '/p', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	)
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}

	pid, ok, err := d.GetParkingRowRef(id, "pending_changes")
	if err != nil {
		t.Fatalf("GetParkingRowRef: %v", err)
	}
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if pid != 42 {
		t.Fatalf("project_id = %d, want 42", pid)
	}

	// source mismatch -> ok=false
	_, ok, err = d.GetParkingRowRef(id, "bridge_queues")
	if err != nil {
		t.Fatalf("GetParkingRowRef mismatch: %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false on source mismatch")
	}

	// nonexistent
	_, ok, err = d.GetParkingRowRef(999999, "pending_changes")
	if err != nil {
		t.Fatalf("GetParkingRowRef nonexistent: %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false on nonexistent")
	}
}

func TestDeleteParkingRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "del.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	res, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (7, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'origin', '/p', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	)
	if err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}

	if err := d.DeleteParkingRow(id, "bridge_queues"); err != nil {
		t.Fatalf("DeleteParkingRow: %v", err)
	}
	// verify gone
	var count int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows after delete, got %d", count)
	}

	// idempotent: second call no error
	if err := d.DeleteParkingRow(id, "bridge_queues"); err != nil {
		t.Fatalf("DeleteParkingRow second: %v", err)
	}

	// source-scoped: deleting with wrong source does not delete other row? insert again and delete with mismatched source leaves row
	res2, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (7, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'origin', '/p', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	)
	if err != nil {
		t.Fatalf("seed2: %v", err)
	}
	id2, _ := res2.LastInsertId()
	if err := d.DeleteParkingRow(id2, "pending_changes"); err != nil {
		t.Fatalf("DeleteParkingRow wrong source: %v", err)
	}
	var count2 int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id2).Scan(&count2); err != nil {
		t.Fatalf("count2: %v", err)
	}
	if count2 != 1 {
		t.Fatalf("wrong-source delete removed row, count=%d", count2)
	}
	// cleanup
	_ = d.DeleteParkingRow(id2, "bridge_queues")
}

func TestDeleteResolvedParkingRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delete-resolved-parking.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	proj, err := d.CreateProject("test", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Seed in-transit rows (must survive) and resolved rows (must be deleted):
	// applied + rejected + expired = 3 rows to delete.
	seeded := []struct {
		source string
		raw    string
		state  string
		path   string
	}{
		{source: "pending_changes", raw: "pending", state: "parked", path: "/pending/file.txt"},
		{source: "bridge_queues", raw: "delivered", state: "delivered", path: "/delivered/file.txt"},
		{source: "pending_changes", raw: "applied", state: "applied", path: "/applied/file.txt"},
		{source: "incoming_changes", raw: "rejected", state: "rejected", path: "/rejected/file.txt"},
		{source: "bridge_queues", raw: "expired", state: "expired", path: "/expired/file.txt"},
	}
	for _, s := range seeded {
		if _, err := d.conn.Exec(
			`INSERT INTO parking (project_id, user_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, ?, ?, 'to_authority', 'change_delta', ?, ?, 'owner', 'origin', ?, '{}', 0, datetime('now'), datetime('now', '+30 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			proj.ID, user.ID, s.source, s.state, s.raw, s.path,
		); err != nil {
			t.Fatalf("seed insert (%s/%s) failed: %v", s.source, s.state, err)
		}
	}

	n, err := d.DeleteResolvedParkingRows()
	if err != nil {
		t.Fatalf("DeleteResolvedParkingRows failed: %v", err)
	}
	if n != 3 {
		t.Fatalf("DeleteResolvedParkingRows = %d, want 3 (applied+rejected+expired)", n)
	}

	// Only parked/delivered rows remain visible through their queries.
	pending, err := d.GetPendingChanges(proj.ID)
	if err != nil {
		t.Fatalf("GetPendingChanges failed: %v", err)
	}
	if len(pending) != 1 || pending[0].Status != "pending" {
		t.Fatalf("GetPendingChanges after cleanup = %v, want only the parked row", pending)
	}

	queue, err := d.ListBridgeQueueForProject(proj.ID)
	if err != nil {
		t.Fatalf("ListBridgeQueueForProject failed: %v", err)
	}
	if len(queue) != 1 || queue[0].Status != "delivered" {
		t.Fatalf("ListBridgeQueueForProject after cleanup = %v, want only the delivered row", queue)
	}

	// No resolved rows left anywhere in the table.
	var remaining int
	if err := d.conn.QueryRow(`SELECT COUNT(*) FROM parking WHERE state NOT IN ('parked', 'delivered')`).Scan(&remaining); err != nil {
		t.Fatalf("count resolved rows failed: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("resolved rows remaining after cleanup = %d, want 0", remaining)
	}

	// Idempotent: second call deletes 0.
	n2, err := d.DeleteResolvedParkingRows()
	if err != nil {
		t.Fatalf("second DeleteResolvedParkingRows failed: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("second DeleteResolvedParkingRows = %d, want 0 (idempotent)", n2)
	}
}

func TestClearOwnerPushScopedByProjectAndMember(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clear-owner-push.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("testuser", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	projA, err := d.CreateProject("a", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject a failed: %v", err)
	}
	projB, err := d.CreateProject("b", "", "", user.ID)
	if err != nil {
		t.Fatalf("CreateProject b failed: %v", err)
	}
	const member1, member2 int64 = 10, 20

	// Re-sending replaces the previous marker for the same project+member.
	for i := 0; i < 2; i++ {
		if err := d.EnqueueOwnerPush(projA.ID, member1, `{"paths":1}`); err != nil {
			t.Fatalf("EnqueueOwnerPush a/%d: %v", member1, err)
		}
	}
	if err := d.EnqueueOwnerPush(projA.ID, member2, `{"paths":2}`); err != nil {
		t.Fatalf("EnqueueOwnerPush a/%d: %v", member2, err)
	}
	// Same member id in another project must be an independent marker.
	if err := d.EnqueueOwnerPush(projB.ID, member1, `{"paths":0}`); err != nil {
		t.Fatalf("EnqueueOwnerPush b/%d: %v", member1, err)
	}

	count := func(projectID, memberID int64) int {
		t.Helper()
		var n int
		if err := d.conn.QueryRow(
			`SELECT COUNT(*) FROM parking
			  WHERE source = 'owner_push' AND project_id = ? AND legacy_source = 'owner_push' AND legacy_id = ?`,
			projectID, memberID,
		).Scan(&n); err != nil {
			t.Fatalf("count query: %v", err)
		}
		return n
	}
	if n := count(projA.ID, member1); n != 1 {
		t.Fatalf("re-send must keep 1 marker for a/%d, got %d", member1, n)
	}
	if n := count(projA.ID, member2); n != 1 {
		t.Fatalf("expected 1 marker for a/%d, got %d", member2, n)
	}
	if n := count(projB.ID, member1); n != 1 {
		t.Fatalf("expected 1 marker for b/%d, got %d", member1, n)
	}

	var recipient string
	if err := d.conn.QueryRow(
		`SELECT recipient FROM parking WHERE source = 'owner_push' AND project_id = ? AND legacy_id = ?`,
		projA.ID, member1,
	).Scan(&recipient); err != nil {
		t.Fatalf("recipient query: %v", err)
	}
	if want := fmt.Sprintf("user:%d", member1); recipient != want {
		t.Fatalf("recipient = %q, want %q", recipient, want)
	}

	if err := d.ClearOwnerPush(projA.ID, member1); err != nil {
		t.Fatalf("ClearOwnerPush: %v", err)
	}
	if n := count(projA.ID, member1); n != 0 {
		t.Fatalf("expected 0 markers for a/%d after clear, got %d", member1, n)
	}
	if n := count(projA.ID, member2); n != 1 {
		t.Fatalf("clear must not touch another member of the same project, got %d", n)
	}
	if n := count(projB.ID, member1); n != 1 {
		t.Fatalf("clear must not touch the same member in another project, got %d", n)
	}

	// Idempotent: second call no error.
	if err := d.ClearOwnerPush(projA.ID, member1); err != nil {
		t.Fatalf("ClearOwnerPush second: %v", err)
	}
}

func TestIncrementParkingAttempt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "increment-attempt.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	if _, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (1, 'pending_inbox', 'to_authority', 'change_delta', 'parked', 'queued', 'owner', 'peer', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	); err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	var id int64
	if err := d.conn.QueryRow(`SELECT id FROM parking WHERE source = 'pending_inbox'`).Scan(&id); err != nil {
		t.Fatalf("query id: %v", err)
	}

	nextRetry := time.Now().UTC().Add(30 * time.Second).Format(time.RFC3339)
	if err := d.IncrementParkingAttempt(id, "pending_inbox", nextRetry); err != nil {
		t.Fatalf("IncrementParkingAttempt: %v", err)
	}

	var attempts int
	var storedNext string
	if err := d.conn.QueryRow(`SELECT attempts, next_retry_at FROM parking WHERE id = ?`, id).Scan(&attempts, &storedNext); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected attempts=1, got %d", attempts)
	}
	if storedNext != nextRetry {
		t.Fatalf("expected next_retry_at=%s, got %s", nextRetry, storedNext)
	}
}

func TestMarkParkingExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mark-expired.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	if _, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (1, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'peer', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	); err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	var id int64
	if err := d.conn.QueryRow(`SELECT id FROM parking WHERE source = 'bridge_queues'`).Scan(&id); err != nil {
		t.Fatalf("query id: %v", err)
	}

	if err := d.MarkParkingExpired(id, "bridge_queues"); err != nil {
		t.Fatalf("MarkParkingExpired: %v", err)
	}

	var state, rawStatus string
	if err := d.conn.QueryRow(`SELECT state, raw_status FROM parking WHERE id = ?`, id).Scan(&state, &rawStatus); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if state != "expired" {
		t.Fatalf("expected state=expired, got %q", state)
	}
	if rawStatus != "expired" {
		t.Fatalf("expected raw_status=expired, got %q", rawStatus)
	}

	// Wrong source should not mark expired.
	if _, err := d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (1, 'pending_changes', 'to_authority', 'change_delta', 'parked', 'queued', 'owner', 'peer', '{}', 0, datetime('now'), datetime('now', '+7 days'), '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	); err != nil {
		t.Fatalf("seed insert 2: %v", err)
	}
	var id2 int64
	if err := d.conn.QueryRow(`SELECT id FROM parking WHERE source = 'pending_changes'`).Scan(&id2); err != nil {
		t.Fatalf("query id2: %v", err)
	}
	if err := d.MarkParkingExpired(id2, "bridge_queues"); err != nil {
		t.Fatalf("MarkParkingExpired wrong source: %v", err)
	}
	var state2 string
	if err := d.conn.QueryRow(`SELECT state FROM parking WHERE id = ?`, id2).Scan(&state2); err != nil {
		t.Fatalf("scan 2: %v", err)
	}
	if state2 != "parked" {
		t.Fatalf("expected state=parked (wrong source not expired), got %q", state2)
	}
}

// TestEnqueueCollabServerPending tests the creation of a collaborator's
// server_pending parking entry.
func TestEnqueueCollabServerPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collab-server-pending.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create a project
	user, err := d.CreateUser("collab-user", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Collab Project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Enqueue a server_pending entry for the collaborator
	payload := `{"paths":["file1.txt","file2.txt"]}`
	err = d.EnqueueCollabServerPending(project.ID, 42, payload)
	if err != nil {
		t.Fatalf("EnqueueCollabServerPending: %v", err)
	}

	// Verify the entry was created
	var id int64
	var source, direction, recipient, state, rawStatus, p string
	err = d.conn.QueryRow(
		`SELECT id, source, direction, recipient, state, raw_status, payload
		 FROM parking WHERE source = 'server_pending' AND project_id = ?`,
		project.ID,
	).Scan(&id, &source, &direction, &recipient, &state, &rawStatus, &p)
	if err != nil {
		t.Fatalf("query: %v", err)
	}

	if source != "server_pending" {
		t.Errorf("source = %q, want server_pending", source)
	}
	if direction != "to_authority" {
		t.Errorf("direction = %q, want to_authority", direction)
	}
	if recipient != "bridge" {
		t.Errorf("recipient = %q, want bridge", recipient)
	}
	if state != "parked" {
		t.Errorf("state = %q, want parked", state)
	}
	if rawStatus != "queued" {
		t.Errorf("raw_status = %q, want queued", rawStatus)
	}
	if p != payload {
		t.Errorf("payload = %q, want %q", p, payload)
	}
	if id <= 0 {
		t.Errorf("id = %d, want > 0", id)
	}
}

// TestUpdateCollabServerPendingBridgeQueueID tests updating the payload
// with the bridge_queue_id returned by the bridge.
func TestUpdateCollabServerPendingBridgeQueueID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update-bridge-queue-id.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("collab-user", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Collab Project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Enqueue a server_pending entry
	payload := `{"paths":["file1.txt"]}`
	err = d.EnqueueCollabServerPending(project.ID, 42, payload)
	if err != nil {
		t.Fatalf("EnqueueCollabServerPending: %v", err)
	}

	// Get the ID
	var id int64
	err = d.conn.QueryRow(`SELECT id FROM parking WHERE source = 'server_pending' AND project_id = ?`, project.ID).Scan(&id)
	if err != nil {
		t.Fatalf("query id: %v", err)
	}

	// Update with bridge_queue_id
	err = d.UpdateCollabServerPendingBridgeQueueID(id, 123)
	if err != nil {
		t.Fatalf("UpdateCollabServerPendingBridgeQueueID: %v", err)
	}

	// Verify the payload was updated
	var p string
	err = d.conn.QueryRow(`SELECT payload FROM parking WHERE id = ?`, id).Scan(&p)
	if err != nil {
		t.Fatalf("query payload: %v", err)
	}

	// Check that bridge_queue_id is in the payload
	if !contains(p, "bridge_queue_id") || !contains(p, "123") {
		t.Errorf("payload = %q, expected to contain bridge_queue_id:123", p)
	}
}

// TestBridgeQueueForwardedChangeID tests setting the forwarded_change_id
// on a bridge_queues entry.
func TestBridgeQueueForwardedChangeID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forwarded-change-id.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create project and user
	user, err := d.CreateUser("owner", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Bridge Project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Insert a bridge_queues entry directly
	_, err = d.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'peer', '{}', 0, datetime('now'), datetime('now', '+7 days'), 'bridge_queues', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		project.ID,
	)
	if err != nil {
		t.Fatalf("insert bridge queue: %v", err)
	}

	var queueID int64
	err = d.conn.QueryRow(`SELECT id FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, project.ID).Scan(&queueID)
	if err != nil {
		t.Fatalf("query queue id: %v", err)
	}

	// Set forwarded_change_id
	err = d.SetBridgeQueueForwardedChangeID(queueID, 456)
	if err != nil {
		t.Fatalf("SetBridgeQueueForwardedChangeID: %v", err)
	}

	// Verify
	var fwdID sql.NullInt64
	err = d.conn.QueryRow(`SELECT forwarded_change_id FROM parking WHERE id = ?`, queueID).Scan(&fwdID)
	if err != nil {
		t.Fatalf("scan forwarded_change_id: %v", err)
	}
	if !fwdID.Valid || fwdID.Int64 != 456 {
		t.Errorf("forwarded_change_id = %v, want 456", fwdID)
	}
}

// TestGetBridgeQueuesByPaths tests finding bridge_queues items by exact path.
func TestGetBridgeQueuesByPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bridge-queues-by-paths.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("owner", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Bridge Project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Insert two bridge_queues entries with different paths and legacy_ids
	for i, p := range []string{"file1.txt", "file2.txt"} {
		payload, _ := json.Marshal(map[string]interface{}{
			"paths": []string{p},
			"ops":   []interface{}{},
		})
		_, err = d.conn.Exec(
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', 'owner', 'peer', ?, ?, 0, datetime('now'), datetime('now', '+7 days'), 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			project.ID, p, string(payload), int64(i+1),
		)
		if err != nil {
			t.Fatalf("insert bridge queue for %s: %v", p, err)
		}
	}

	// Query by exact path
	entries, err := d.GetBridgeQueuesByPaths(project.ID, "file1.txt")
	if err != nil {
		t.Fatalf("GetBridgeQueuesByPaths: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected 1 entry for file1.txt, got %d", len(entries))
	}
	if len(entries) > 0 && entries[0].Payload != "" {
		var p map[string]interface{}
		json.Unmarshal([]byte(entries[0].Payload), &p)
		if paths, ok := p["paths"].([]interface{}); !ok || len(paths) != 1 || paths[0] != "file1.txt" {
			t.Errorf("entry payload paths mismatch: %v", p)
		}
	}

	// Query for non-existent path
	entries, err = d.GetBridgeQueuesByPaths(project.ID, "nonexistent.txt")
	if err != nil {
		t.Fatalf("GetBridgeQueuesByPaths nonexistent: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries for nonexistent.txt, got %d", len(entries))
	}
}

// TestGetPendingChangeIDByPath tests finding pending_changes ID by exact path.
func TestGetPendingChangeIDByPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending-change-by-path.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	user, err := d.CreateUser("owner", "pw", "user", 0)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	project, err := d.CreateProject("Pending Project", "", t.TempDir(), user.ID)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Insert a pending_changes entry
	_, err = d.CreatePendingChangeFull(project.ID, user.ID, "upload", "myfile.txt", "myfile.txt", "", "instance-a", "Camera", "")
	if err != nil {
		t.Fatalf("CreatePendingChangeFull: %v", err)
	}

	// Find by path
	id, err := d.GetPendingChangeIDByPath(project.ID, "myfile.txt")
	if err != nil {
		t.Fatalf("GetPendingChangeIDByPath: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected id > 0, got %d", id)
	}

	// Non-existent path
	id, err = d.GetPendingChangeIDByPath(project.ID, "nonexistent.txt")
	if err != nil {
		t.Fatalf("GetPendingChangeIDByPath nonexistent: %v", err)
	}
	if id != 0 {
		t.Errorf("expected id = 0 for nonexistent path, got %d", id)
	}
}

func TestRemoteProjectInviteToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invite-token.db")
	d, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	if v := d.SchemaVersion(); v != len(migrations) {
		t.Fatalf("SchemaVersion = %d, want len(migrations) = %d", v, len(migrations))
	}

	serverURL := "http://127.0.0.1:19091"
	projectID := int64(4242)
	if err := d.AddRemoteProject(serverURL, "invitada", projectID, "/", "rw", "sync", "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, projectID)
	if err != nil || rp == nil {
		t.Fatalf("GetRemoteProject: %v", err)
	}
	id := int64(rp.ID)

	// A freshly accepted remote project carries no token: Basic Auth stays put.
	got, err := d.GetRemoteProjectInviteToken(id)
	if err != nil || got != "" {
		t.Fatalf("empty invite token = %q, %v", got, err)
	}

	const token = "cGF5bG9hZA.hbWFj.ZWRkc2E"
	if err := d.SetRemoteProjectInviteToken(id, token); err != nil {
		t.Fatalf("SetRemoteProjectInviteToken: %v", err)
	}
	got, err = d.GetRemoteProjectInviteToken(id)
	if err != nil || got != token {
		t.Fatalf("round trip = %q, %v; want %q", got, err, token)
	}

	// Retargeting the connection (LAN -> Tailcat) must not drop the grant.
	if err := d.UpdateRemoteProjectConnection(id, "http://127.0.0.1:19092", "invitada", "/", "rw", "sync2", "pw2", "tailcat-addr", 19092); err != nil {
		t.Fatalf("UpdateRemoteProjectConnection: %v", err)
	}
	got, err = d.GetRemoteProjectInviteToken(id)
	if err != nil || got != token {
		t.Fatalf("token after retarget = %q, %v; want %q", got, err, token)
	}

	if _, err := d.GetRemoteProjectInviteToken(id + 999); err == nil {
		t.Fatal("GetRemoteProjectInviteToken on a missing row should return sql.ErrNoRows")
	}
}

func TestRemoteProjectInviteTokenMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invite-token-migration.db")
	d, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.conn.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)-1)); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d, err = New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if v := d.SchemaVersion(); v != len(migrations) {
		t.Fatalf("SchemaVersion after replay = %d, want %d", v, len(migrations))
	}
	rows, err := d.conn.Query(`PRAGMA table_info(remote_projects)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == "invite_token" {
			found = typ == "TEXT" && notnull == 1
		}
	}
	if !found {
		t.Fatal("invite_token TEXT NOT NULL column missing after migration")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
