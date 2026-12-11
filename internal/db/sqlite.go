package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"espejosync/internal/sync"
)

type Database struct {
	conn *sql.DB
	path string
}




func New(dbPath string) (*Database, error) {
	conn, err := sql.Open("sqlite", dbPath+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}

	db := &Database{conn: conn, path: dbPath}
	if err := db.migrate(); err != nil {
		return nil, err
	}

	return db, nil
}

func (db *Database) Close() error {
	return db.conn.Close()
}

// Ping verifies the database connection is alive (health endpoint).
func (db *Database) Ping() error {
	return db.conn.Ping()
}

// Path returns the database file path.
func (db *Database) Path() string {
	return db.path
}

// BackupTo creates a consistent SQLite backup of the database at dest using
// VACUUM INTO. dest's parent directory must exist. Returns an error on failure.
func (db *Database) BackupTo(dest string) error {
	_, err := db.conn.Exec("VACUUM INTO ?", dest)
	return err
}

// exec runs a write query on the connection, or on the given transaction when
// one is supplied. Pass nil to use the pool directly.
func (db *Database) exec(tx *sql.Tx, query string, args ...interface{}) (sql.Result, error) {
	if tx != nil {
		return tx.Exec(query, args...)
	}
	return db.conn.Exec(query, args...)
}

// execLastID runs a write query and returns the last inserted row id.
func (db *Database) execLastID(tx *sql.Tx, query string, args ...interface{}) (int64, error) {
	result, err := db.exec(tx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// firstTx returns the first non-nil transaction from a variadic list, or nil
// when the caller wants autocommit on the pool.
func firstTx(txs []*sql.Tx) *sql.Tx {
	if len(txs) > 0 && txs[0] != nil {
		return txs[0]
	}
	return nil
}

// BeginTx starts a write transaction. The DSN _txlock=immediate makes this
// BEGIN IMMEDIATE, so the write lock is held from the start (one writer in WAL).
func (db *Database) BeginTx() (*sql.Tx, error) {
	return db.conn.BeginTx(context.Background(), nil)
}

// CommitTx commits an open transaction.
func (db *Database) CommitTx(tx *sql.Tx) error {
	return tx.Commit()
}

// RollbackTx rolls back an open transaction. Safe to call after a failed commit.
func (db *Database) RollbackTx(tx *sql.Tx) error {
	return tx.Rollback()
}

// WithTx runs fn inside a single transaction, rolling back on error or panic
// and committing on success. Use it for units that span multiple writes.
func (db *Database) WithTx(fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx()
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = db.RollbackTx(tx)
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = db.RollbackTx(tx)
		return err
	}
	if err := db.CommitTx(tx); err != nil {
		_ = db.RollbackTx(tx)
		return err
	}
	return nil
}

// migrations are applied in order; index+1 is the schema version each step
// brings the database to, tracked via PRAGMA user_version. Append new steps
// at the end only â€” never edit or reorder existing ones.

// SchemaVersionAutoSyncRebuild identifica el paso de migraciÃ³n que reconstruye
// persistent_resources con auto_sync NOT NULL DEFAULT 1 (el que rellena a 1 las
// filas heredadas de antes de 22-14). Su nÃºmero NO es su posiciÃ³n en el slice:
// las etiquetas "vNN" de los comentarios cuentan un versioning distinto. Se
// fija aquÃ­ para que los tests puedan rebobinar exactamente a ese paso:
// atarse a len(migrations)-1 dejÃ³ de funcionar en cuanto se aÃ±adiÃ³ v33 (Ã­ndice
// sobre activity_log), que no toca persistent_resources.
// Si algÃºn dÃ­a el rebuild se mueve, hay que actualizar este nÃºmero: el test
// que lo usa falla ruidosamente si deja de re-ejecutarlo.
const SchemaVersionAutoSyncRebuild = 20

func (db *Database) migrate() error {
	var version int
	if err := db.conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("reading user_version: %w", err)
	}
	for i, step := range migrations {
		target := i + 1
		if target <= version {
			continue
		}
		if err := step(db); err != nil {
			return fmt.Errorf("migration %d: %w", target, err)
		}
		if _, err := db.conn.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, target)); err != nil {
			return fmt.Errorf("setting user_version %d: %w", target, err)
		}
	}
	return nil
}

// SchemaVersion returns the applied schema version (len(migrations) when the
// database is fully migrated). Useful for diagnostics.
func (db *Database) SchemaVersion() int {
	var v int
	db.conn.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v
}

// GetMigrationsForTest returns the migrations slice for testing purposes.
func GetMigrationsForTest() []func(*Database) error {
	return migrations
}

// --- Incoming LAN shares ---

type RemoteProject struct {
	ID               int    `json:"id"`
	ServerURL        string `json:"server_url"`
	ProjectID        int64  `json:"project_id"`
	ProjectName      string `json:"project_name"`
	FolderPath       string `json:"folder_path"`
	Access           string `json:"access"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	LocalPath        string `json:"local_path,omitempty"`
	LastManifest     string `json:"last_manifest,omitempty"`
	OutgoingManifest string `json:"outgoing_manifest,omitempty"`
	// AutoApply is a retired column, still selected so the scan order below
	// stays stable. Nothing reads it (22.6).
	AutoApply        bool       `json:"-"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	JoinedAt         string     `json:"joined_at"`
	IsBridge         bool       `json:"is_bridge,omitempty"`
	BridgeInstanceID string     `json:"bridge_instance_id,omitempty"`
	TailcatAddr      string     `json:"tailcat_addr,omitempty"`
	// TailcatPort is the exact TCP service port the owner's embedded tailcat
	// server serves (the owner's HTTP port). Distinct from any port in
	// ServerURL, which is the public tunnel vhost port. Only meaningful when
	// TailcatAddr is set.
	TailcatPort int `json:"tailcat_port,omitempty"`
	// LastSeenAt is the time of the last real sync exchange with this peer
	// (D-19). Stamped locally by transfer activity only; nil = never synced.
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
	// LockedUntilSynced: when true, the collaborator is locked from making
	// local changes until they pull and apply the owner's latest state.
	// Set by owner via POST /api/remote-projects/lock; cleared automatically
	// after a successful pull.
	LockedUntilSynced bool `json:"locked_until_synced,omitempty"`
	// IncomingCount is the number of pending incoming changes for this share,
	// scoped to this remote_projects row (revoked_at IS NULL). Populated by
	// ListRemoteProjects; collaborators use it for the incoming-changes badge.
	IncomingCount int `json:"incoming_count,omitempty"`
}

// IncomingChange is a change received from the owner that awaits local
// acceptance before it is applied to the real project folder (the inverse of
// PendingChange). Only upload/move ops are staged; deletes apply immediately.
type IncomingChange struct {
	ID              int64     `json:"id"`
	RemoteProjectID int64     `json:"remote_project_id"`
	Action          string    `json:"action"`
	Path            string    `json:"path"`
	TargetPath      string    `json:"target_path,omitempty"`
	Size            int64     `json:"size,omitempty"`
	MTime           int64     `json:"mtime,omitempty"` // owner's mtime (unix)
	Hash            string    `json:"hash,omitempty"`  // owner's SHA-256 (for 'proyecto' category)
	Status          string    `json:"status"`
	ReceivedAt      time.Time `json:"received_at"`
}

// LocalBackup records a backup created during conflict resolution.
type LocalBackup struct {
	ID               int64      `json:"id"`
	ProjectID        int64      `json:"project_id"`
	OriginalPath     string     `json:"original_path"`
	BackupPath       string     `json:"backup_path"`
	Category         string     `json:"category"` // 'proyecto' | 'recurso'
	Size             int64      `json:"size"`
	Decision         string     `json:"decision"` // 'overwrite' | 'keep_both' | 'cancel'
	IncomingChangeID *int64     `json:"incoming_change_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	RestoredAt       *time.Time `json:"restored_at,omitempty"`
}


// CreateIncomingChange records a received owner change awaiting local
// acceptance. If a pending change for the same path already exists it is
// replaced, so re-downloads keep a single entry.
//
// mtime and hash carry the owner's fingerprint for conflict detection
// (RP-05): compare against the local file at decision time to surface a
// conflict instead of blind overwrite.
func (db *Database) CreateIncomingChange(remoteProjectID int64, action, path, targetPath string, size, mtime int64, hash string, txs ...*sql.Tx) (int64, error) {
	var existing int64
	exec := db.exec
	queryRow := func(q string, args ...interface{}) *sql.Row {
		if tx := firstTx(txs); tx != nil {
			return tx.QueryRow(q, args...)
		}
		return db.conn.QueryRow(q, args...)
	}
	err := queryRow(
		`SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ? AND path = ? AND raw_status = 'pending'`,
		remoteProjectID, path,
	).Scan(&existing)
	if err == nil {
		if _, err := exec(firstTx(txs),
			`UPDATE parking SET action = ?, target_path = ?, size = ?, mtime = ?, hash = ?, state = 'delivered', raw_status = 'pending', updated_at = CURRENT_TIMESTAMP
			 WHERE id = ? AND source = 'incoming_changes'`,
			action, targetPath, size, mtime, hash, existing,
		); err != nil {
			return 0, err
		}
		return existing, nil
	}
	result, err := exec(firstTx(txs),
		`INSERT INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		 VALUES (0, ?, 'incoming_changes', 'to_collaborator', ?, ?, 'delivered', 'pending', 'collaborator', 'owner', ?, ?, '{}', 0, CURRENT_TIMESTAMP, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?, ?, ?)`,
		remoteProjectID, action, action, path, targetPath, db.parkingExpiry().Format(time.RFC3339), size, mtime, hash,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// SettleIncomingChangeForPath marks any pending incoming change for path as
// 'superseded' and returns how many rows it touched.
//
// Needed because the review decision can change between pulls (22.6): a file
// staged for review stays pending until the user decides, but the owner may
// later mark that same path for unattended delivery. The next pull then applies
// it directly, and the stale pending row must not keep offering the user an
// accept for content that is already on disk.
func (db *Database) SettleIncomingChangeForPath(remoteProjectID int64, path string) (int64, error) {
	res, err := db.conn.Exec(
		`UPDATE parking SET state = 'applied', raw_status = 'superseded', updated_at = CURRENT_TIMESTAMP
		 WHERE source = 'incoming_changes' AND remote_project_id = ? AND path = ? AND raw_status = 'pending'`,
		remoteProjectID, path,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *Database) ListIncomingChanges(remoteProjectID int64) ([]IncomingChange, error) {
	rows, err := db.conn.Query(
		`SELECT id, remote_project_id, action, path, target_path, size, mtime, hash, raw_status, created_at
		 FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ? ORDER BY created_at DESC`,
		remoteProjectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var changes []IncomingChange
	for rows.Next() {
		var c IncomingChange
		if err := rows.Scan(&c.ID, &c.RemoteProjectID, &c.Action, &c.Path, &c.TargetPath, &c.Size, &c.MTime, &c.Hash, &c.Status, &c.ReceivedAt); err != nil {
			continue
		}
		changes = append(changes, c)
	}
	if changes == nil {
		changes = []IncomingChange{}
	}
	return changes, nil
}

func (db *Database) GetIncomingChange(id int64) (*IncomingChange, error) {
	row := db.conn.QueryRow(
		`SELECT id, remote_project_id, action, path, target_path, size, mtime, hash, raw_status, created_at
		 FROM parking WHERE id = ? AND source = 'incoming_changes'`,
		id,
	)
	var c IncomingChange
	if err := row.Scan(&c.ID, &c.RemoteProjectID, &c.Action, &c.Path, &c.TargetPath, &c.Size, &c.MTime, &c.Hash, &c.Status, &c.ReceivedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (db *Database) SetIncomingChangeStatus(id int64, status string, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = ?, raw_status = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'incoming_changes'`,
		incomingParkingState(status), status, id,
	)
	if err != nil {
		return err
	}
	_, err = db.exec(tx,
		`DELETE FROM parking WHERE id = ? AND source = 'incoming_changes'`,
		id,
	)
	return err
}

func incomingParkingState(status string) string {
	switch status {
	case "pending", "downloading":
		return "delivered"
	case "accepted", "superseded":
		return "applied"
	case "rejected":
		return "rejected"
	default:
		return status
	}
}

// CreateLocalBackup records a backup of a file that would be overwritten during
// conflict resolution. category is used to decide fingerprinting comparison.
func (db *Database) CreateLocalBackup(projectID int64, originalPath, backupPath, category string, decision string, size int64, incomingChangeID *int64) (int64, error) {
	if decision == "" {
		decision = "overwrite"
	}
	result, err := db.conn.Exec(
		`INSERT INTO local_backups (project_id, original_path, backup_path, category, size, decision, incoming_change_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		projectID, originalPath, backupPath, category, size, decision, incomingChangeID,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// ListLocalBackups returns all backups for a project, ordered by creation time.
func (db *Database) ListLocalBackups(projectID int64) ([]LocalBackup, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, original_path, backup_path, category, size, decision, incoming_change_id, created_at, restored_at
		 FROM local_backups WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var backups []LocalBackup
	for rows.Next() {
		var b LocalBackup
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.OriginalPath, &b.BackupPath, &b.Category, &b.Size, &b.Decision, &b.IncomingChangeID, &b.CreatedAt, &b.RestoredAt); err != nil {
			continue
		}
		backups = append(backups, b)
	}
	if backups == nil {
		backups = []LocalBackup{}
	}
	return backups, nil
}

// GetLocalBackup retrieves a backup by ID.
func (db *Database) GetLocalBackup(id int64) (*LocalBackup, error) {
	row := db.conn.QueryRow(
		`SELECT id, project_id, original_path, backup_path, category, size, decision, incoming_change_id, created_at, restored_at
		 FROM local_backups WHERE id = ?`,
		id,
	)
	var b LocalBackup
	if err := row.Scan(&b.ID, &b.ProjectID, &b.OriginalPath, &b.BackupPath, &b.Category, &b.Size, &b.Decision, &b.IncomingChangeID, &b.CreatedAt, &b.RestoredAt); err != nil {
		return nil, err
	}
	return &b, nil
}

// MarkLocalBackupRestored marks a backup as restored (moves from backup location to final destination).
func (db *Database) MarkLocalBackupRestored(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE local_backups SET decision = 'restored', restored_at = CURRENT_TIMESTAMP WHERE id = ?`,
		id,
	)
	return err
}

// DeleteLocalBackup removes a backup record (called after file is moved back or discarded).
func (db *Database) DeleteLocalBackup(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM local_backups WHERE id = ?`, id)
	return err
}

// DeleteLocalBackupsByPath removes all local backup records (and their files on
// disk) for a given project and original path. Used to ensure only the most
// recent keep_both backup is kept when the user re-applies save_copy.
func (db *Database) DeleteLocalBackupsByPath(projectID int64, originalPath string, storageRoot string) error {
	rows, err := db.conn.Query(
		`SELECT id, backup_path FROM local_backups WHERE project_id = ? AND original_path = ?`,
		projectID, originalPath,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	var paths []string
	for rows.Next() {
		var id int64
		var bp string
		if err := rows.Scan(&id, &bp); err != nil {
			continue
		}
		ids = append(ids, id)
		paths = append(paths, bp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Delete files from disk
	for _, bp := range paths {
		if bp != "" {
			fullPath := filepath.Join(storageRoot, bp)
			os.Remove(fullPath)
		}
	}
	// Delete DB records
	for _, id := range ids {
		db.conn.Exec(`DELETE FROM local_backups WHERE id = ?`, id)
	}
	return nil
}

// PruneLocalBackups removes old backups based on the configured retention policy.
// It deletes backups where created_at is older than maxAgeDays from now.
func (db *Database) PruneLocalBackups(maxAgeDays int) error {
	cutoff := time.Now().AddDate(0, 0, -maxAgeDays)
	_, err := db.conn.Exec(`DELETE FROM local_backups WHERE created_at < ?`, cutoff)
	return err
}

// TrashItem is one file an owner delete parked in a collaborator's project
// trash. Purge after 7 days (R22-08).
type TrashItem struct {
	ID              int64      `json:"id"`
	ProjectID       int64      `json:"project_id"`
	UserID          int64      `json:"user_id"`
	RemoteProjectID int64      `json:"remote_project_id"`
	OriginalPath    string     `json:"original_path"`
	TrashPath       string     `json:"-"`
	OriginalHash    string     `json:"original_hash"`
	Size            int64      `json:"size"`
	TrashedAt       time.Time  `json:"trashed_at"`
	RestoredAt      *time.Time `json:"restored_at,omitempty"`
	PurgedAt        *time.Time `json:"purged_at,omitempty"`
}

// trashPathGuard rejects any stored path that does not live inside a project
// trash. The purge job unlinks whatever a row points at, so a corrupted or
// tampered row must not be able to turn it into an arbitrary-file deleter.
func trashPathGuard(absPath string) bool {
	return strings.Contains(filepath.ToSlash(absPath), "/.espejosync/trash/")
}

// PurgeExpiredTrash drops the files whose retention window closed more than
// maxAgeDays ago and closes their rows. A file that is already gone is still a
// successful purge: the row must not survive a missing file, or the job would
// retry it forever. Returns the number of entries purged.
func (db *Database) PurgeExpiredTrash(maxAgeDays int) (int, error) {
	items, err := db.ExpiredTrashItems(maxAgeDays)
	if err != nil {
		return 0, err
	}
	purged := 0
	for _, it := range items {
		if it.TrashPath != "" && trashPathGuard(it.TrashPath) {
			if err := os.Remove(it.TrashPath); err != nil && !os.IsNotExist(err) {
				slog.Warn("trash/purge: could not remove file", "id", it.ID, "path", it.TrashPath, "error", err)
				continue
			}
		}
		if err := db.MarkTrashItemPurged(it.ID); err != nil {
			return purged, err
		}
		purged++
	}
	return purged, nil
}


// RevokeRemoteProjectsByServerURL revokes all active remote_projects rows
// matching the given server_url. This is used for mutual
// contact deletion (D-6.1): when a contact with a server_url is deleted, all
// remote projects associated with that server_url are revoked.
// Returns the count of revoked rows.
// RevokeRemoteProject marks a single remote_projects row as revoked.
func (db *Database) RevokeRemoteProject(id int64) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE id = ? AND revoked_at IS NULL`, id)
	return err
}

// RevokeRemoteProjectsByProjectID marks all non-revoked remote_projects rows for
// a given owner project_id as revoked. Returns the number of rows affected.
func (db *Database) RevokeRemoteProjectsByProjectID(projectID int64) (int, error) {
	res, err := db.conn.Exec(`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE project_id = ? AND revoked_at IS NULL`, projectID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (db *Database) RevokeRemoteProjectsByServerURL(userID int64, serverURL string, txs ...*sql.Tx) (int, error) {
	if serverURL == "" {
		return 0, nil
	}
	res, err := db.exec(firstTx(txs),
		`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE server_url = ? AND revoked_at IS NULL`,
		serverURL,
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func generateToken() string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand.Read failed: " + err.Error())
	}
	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}

func generateRandomPassword() string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%"
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand.Read failed: " + err.Error())
	}
	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}


// GetDecisionMatrix generates the decision matrix for a project from the perspective of a user.
// Returns the list of changes with allowed actions based on role and conflict status.
func (db *Database) GetDecisionMatrix(projectID, userID int64, role string) ([]ChangeRow, error) {
	var changes []ChangeRow

	// Get project info for owner display name.
	// A collaborator DB holds no local projects row for a remote share (the
	// owner mints member rows only on its own DB), so the collaborator path
	// resolves display info from its own remote_projects row instead of
	// requiring a local projects row (G-22.12-1-1). Owner path untouched.
	var ownerID int64
	var ownerName string
	var projectStoragePath string
	err := db.conn.QueryRow(
		`SELECT p.owner_id, COALESCE(u.display_name, u.username), p.storage_path 
		 FROM projects p JOIN users u ON p.owner_id = u.id 
		 WHERE p.id = ?`, projectID).Scan(&ownerID, &ownerName, &projectStoragePath)
	if err != nil {
		if role != "collaborator" {
			return nil, err
		}
		var projectName string
		if rerr := db.conn.QueryRow(
			`SELECT project_name FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL LIMIT 1`,
			projectID).Scan(&projectName); rerr != nil {
			return nil, err
		}
		ownerName = projectName
	}
	project := &Project{ID: projectID, OwnerID: ownerID, OwnerName: ownerName, StoragePath: projectStoragePath}

	// Get requester's display name
	var requesterName string
	err = db.conn.QueryRow(
		`SELECT COALESCE(display_name, username) FROM users WHERE id = ?`, userID).Scan(&requesterName)
	if err != nil {
		requesterName = "Unknown"
	}

	// Get pending changes (from collaborator to owner)
	pendingRows, err := db.conn.Query(
		`SELECT pc.id, pc.action, pc.target_path, pc.details, pc.raw_status, pc.state, pc.content_hash,
			pc.source_instance, pc.instance_name, u.username, COALESCE(u.display_name, u.username),
			pc.user_id, COALESCE(pc.author_did,''), COALESCE(pc.rejection_reason,'')
		 FROM parking pc
		 JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.project_id = ? AND pc.raw_status IN ('pending','rejected')
		 ORDER BY pc.created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer pendingRows.Close()

	for pendingRows.Next() {
		var change ChangeRow
		var action, targetPath, details, status, state, contentHash, sourceInstance, instanceName, username, displayName, rejectionReason string
		var authorID int64
		var authorDID string
		if err := pendingRows.Scan(&change.ChangeID, &action, &targetPath, &details, &status, &state, &contentHash,
			&sourceInstance, &instanceName, &username, &displayName, &authorID, &authorDID, &rejectionReason); err != nil {
			continue
		}

		change.Type = action // upload, delete, modify
		change.Path = targetPath
		change.Status = status
		change.State = state
		change.RejectionReason = rejectionReason
		change.OwnerDisplayName = ownerName
		change.CollaboratorDisplayName = displayName
		change.AuthorDID = strings.TrimSpace(authorDID)
		// 24.6-01: real-author attribution. A change sent through a custodian
		// must show the real collaborator DID, not the transport credential.
		// 24.7-01: also publish author_display_name — contact name for this DID,
		// falling back to the collaborator's own account name
		// (COALESCE(display_name, username) from users). Never the raw DID:
		// an unknown author resolves to "" so the frontend shows "Colaborador".
		if change.AuthorDID != "" {
			resolvedName := ""
			if opID, opErr := db.GetOperatorUserID(); opErr == nil && opID > 0 {
				if c, cerr := db.GetContactByDID(opID, change.AuthorDID); cerr == nil && c != nil {
					resolvedName = strings.TrimSpace(c.DisplayName)
				}
			}
			if resolvedName == "" {
				resolvedName = strings.TrimSpace(displayName) // users table: COALESCE(display_name, username)
			}
			change.AuthorDisplayName = resolvedName
			change.CollaboratorDisplayName = resolvedName
			if change.CollaboratorDisplayName == "" {
				change.CollaboratorDisplayName = change.AuthorDID
			}
		}
		// 22.8-04 (R9): el autor de la fila frente al solicitante. La subida del
		// propio owner tambien cae en pending_changes (y el owner la decide en su
		// cola), asi que esta marca es la unica forma honesta de partir el modal
		// en "entrantes" vs "tus cambios" sin adivinar por nombres.
		change.IsMine = authorID == userID
		// 22.12-11 (D-11): filas locales de pending_changes viven en el espacio
		// de ids del owner; el frontend las enruta a /sync/review+/sync/decide.
		change.Source = "pending"

		// Check for conflict (owner has modified the file since collaborator pushed)
		// This is computed live, similar to Server.hasConflict
		change.Conflict = false
		if project.StoragePath != "" && targetPath != "" && contentHash != "" {
			// Compute local fingerprint at owner's storage path
			fullPath := filepath.Join(project.StoragePath, filepath.FromSlash(targetPath))
			if _, err := os.Stat(fullPath); err == nil {
				category := sync.CategorizeExtension(targetPath, db.GetDefaultFingerprintCategory())
				switch category {
				case sync.CategoryProyecto:
					// For project files, compare hashes (SHA-256)
					hash, err := sync.HashFile(fullPath)
					if err == nil && hash != contentHash {
						change.Conflict = true
					}
				default:
					// For resource files, compare size + mtime
					// content_hash from pending change might not be hash; but spec says "project_file category changes (SHA-256 comparison)"
					// Still follow server logic - if hash differs or size/mtime differ? server compares hash for proyecto; size/mtime for others
					hash, err := sync.HashFile(fullPath)
					if err == nil && hash != contentHash && contentHash != "" {
						// If we have content hash and it differs, treat as conflict? Or also check size/mtime
						// Follow server logic more closely: server passes change.Hash (from incoming); here contentHash is from pending
						change.Conflict = true
					}
				}
			}
		}

		// Determine allowed actions based on role
		if role == "owner" {
			// El owner solo ve Aceptar/Rechazar sobre cada fila de archivo.
			// En conflicto: accept -> /sync/resolve resolution=theirs (aplica
			// la version del colaborador + backup de seguridad); reject ->
			// resolution=mine (mantiene la version local, conserva la del
			// colaborador como backup). Sin conflicto: accept/reject van a
			// /sync/review + /sync/decide (applyChange crea safety backup si
			// el contenido local difiere).
			if status == "rejected" {
				change.AllowedActions = []string{}
				change.DefaultAction = ""
			} else {
				change.AllowedActions = []string{"accept", "reject"}
				change.DefaultAction = "accept"
			}
			change.OwnerAction = action
		} else {
			// Collaborator view - solo ve sus propias filas (pending) o
			// filas entrantes del owner (incoming).
			if change.Source == "incoming" {
				// Incoming_changes: apply (overwrite) o save_copy (keep_both).
				// Nunca reject: el colaborador no puede descartar un cambio
				// del owner.
				if status == "pending" {
					change.AllowedActions = []string{"apply", "save_copy"}
					change.DefaultAction = "apply"
				} else {
					change.AllowedActions = []string{}
					change.DefaultAction = ""
				}
			} else {
				// pending_changes propias: solo puede cancelar (retirar).
				if status == "rejected" {
					change.AllowedActions = []string{}
					change.DefaultAction = ""
				} else if change.Conflict {
					change.AllowedActions = []string{"cancel"}
					change.DefaultAction = "cancel"
				} else {
					change.AllowedActions = []string{"cancel"}
					change.DefaultAction = "cancel"
				}
			}
		}

		changes = append(changes, change)
	}

	// Get incoming changes (from owner to collaborator) - for collaborator view.
	// The remote row is matched on project_id plus revoked_at IS NULL only:
	// accept stores machine credentials (syncuser/syncpass), never the human
	// username, so any username predicate can never match (G-22.12-1-1/1-4).
	// A query error here propagates to the caller (500 + slog + activity row
	// at the HTTP layer) — the branch is never silently dropped (G-22.12-1-4).
	if role == "collaborator" {
		// Find the remote_project_id for this share (no username join).
		var remoteProjectID int64
		if err := db.conn.QueryRow(
			`SELECT id FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL LIMIT 1`,
			projectID).Scan(&remoteProjectID); err != nil {
			if err == sql.ErrNoRows {
				return nil, fmt.Errorf("no active remote share for project %d", projectID)
			}
			return nil, err
		}
		incomingRows, err := db.conn.Query(
			`SELECT ic.id, ic.action, ic.path, ic.raw_status, ic.hash, ic.size
			 FROM parking ic
			 WHERE ic.source = 'incoming_changes' AND ic.remote_project_id = ? AND ic.raw_status IN ('pending', 'downloading')
			 ORDER BY ic.created_at ASC`,
			remoteProjectID,
		)
		if err != nil {
			return nil, err
		}
		defer incomingRows.Close()
		for incomingRows.Next() {
			var change ChangeRow
			var action, path, status string
			var contentHash sql.NullString
			var size sql.NullInt64
			if err := incomingRows.Scan(&change.ChangeID, &action, &path, &status, &contentHash, &size); err != nil {
				continue
			}

			change.Type = action
			change.Path = path
			change.Status = status
			change.Size = size.Int64
			change.OwnerDisplayName = ownerName
			change.CollaboratorDisplayName = requesterName
			change.Conflict = false // Incoming changes don't conflict from collaborator perspective
			change.IsMine = false   // Las envio el owner: para el colaborador son "entrantes"
			// 22.12-11 (D-11): filas entrantes de incoming_changes viven en el
			// espacio de ids del colaborador (disjunto del owner); el frontend
			// las enruta a /api/remote-projects/incoming/decide.
			change.Source = "incoming"

			// Collaborator actions — incoming_changes. Nunca reject:
			// el colaborador no puede descartar un cambio entrante del owner.
			// 23.19-10 (owner): «Guardar copia» solo para archivos de PROYECTO.
			// Los recursos persistentes/vídeo y los archivos sin categoría se
			// aplican sin copia; su versión local no es una versión del proyecto.
			if status == "pending" {
				actions := []string{"apply"}
				marked, _ := db.IsProjectFileMarked(remoteProjectID, path)
				if marked || sync.CategorizeExtension(path, "") == sync.CategoryProyecto {
					actions = append(actions, "save_copy")
				}
				change.AllowedActions = actions
				change.DefaultAction = "apply"
			} else {
				change.AllowedActions = []string{}
				change.DefaultAction = ""
			}

			changes = append(changes, change)
		}
		if err := incomingRows.Err(); err != nil {
			return nil, err
		}
	}

	// Check for transfer ownership offer - add virtual crown row for owners with rw collaborators
	if role == "owner" {
		// Get rw collaborators (excluding owner)
		rwRows, err := db.conn.Query(
			`SELECT pm.user_id, COALESCE(u.display_name, u.username) as display_name, u.username
			 FROM project_members pm
			 JOIN users u ON pm.user_id = u.id
			 WHERE pm.project_id = ? AND pm.access = 'rw' AND pm.user_id != ?`,
			projectID, ownerID,
		)
		if err == nil {
			defer rwRows.Close()
			hasRwCollaborators := false
			var firstRwUserID int64
			var firstRwDisplayName string
			for rwRows.Next() {
				var userID int64
				var displayName, username string
				if err := rwRows.Scan(&userID, &displayName, &username); err != nil {
					continue
				}
				if !hasRwCollaborators {
					hasRwCollaborators = true
					firstRwUserID = userID
					firstRwDisplayName = displayName
				}
			}
			if hasRwCollaborators {
				// Add virtual crown transfer row at the top
				crownChange := ChangeRow{
					ChangeID:                -1, // Virtual ID
					Type:                    "transfer_ownership",
					Path:                    "Transferir propiedad del proyecto",
					Status:                  "offered",
					Conflict:                false,
					AllowedActions:          []string{"accept"},
					DefaultAction:           "accept",
					OwnerDisplayName:        ownerName,
					CollaboratorDisplayName: firstRwDisplayName,
					NewOwnerUserID:          strconv.FormatInt(firstRwUserID, 10),
					NewOwnerDisplayName:     firstRwDisplayName,
					IsMine:                  false, // Se la proponen al owner: cae en "entrantes"
					Source:                  "pending",
				}
				// Prepend to changes so it appears first
				changes = append([]ChangeRow{crownChange}, changes...)
			}
		}
	}

	if changes == nil {
		changes = []ChangeRow{}
	}
	return changes, nil
}

// GetProjectMembers lists the human-visible roster of a project. Machine sync
// accounts (SyncCredentialUsernamePrefix) are excluded: they exist only to
// authenticate the sync client and showing them as collaborators would be
// noise the user cannot act on.

func (db *Database) CreateProjectInvite(projectID, createdBy int64, targetUserID *int64, folderPath, access string, expiresAt time.Time) (*ProjectInvite, error) {
	token := generateToken()

	result, err := db.conn.Exec(
		`INSERT INTO project_invites (project_id, token, created_by, target_user_id, folder_path, access, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		projectID, token, createdBy, targetUserID, folderPath, access, expiresAt,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &ProjectInvite{
		ID:           id,
		ProjectID:    projectID,
		Token:        token,
		CreatedBy:    createdBy,
		TargetUserID: targetUserID,
		FolderPath:   folderPath,
		Access:       access,
		ExpiresAt:    expiresAt,
	}, nil
}

// AddShareInvite persists an invitation generated by the current share-link
// flow (HMAC-signed join token) so the owner's members modal can list it as
// Pendiente/Vencida/Usada. serverURL lets the UI rebuild the full
// "server_url/join?join_token=..." link. The legacy invite system (targeted
// user invites) keeps using CreateProjectInvite.
func (db *Database) AddShareInvite(token string, projectID, createdBy int64, folderPath, access string, expiresAt time.Time, serverURL string) error {
	_, err := db.conn.Exec(
		`INSERT OR REPLACE INTO project_invites (project_id, token, created_by, target_user_id, folder_path, access, expires_at, used, server_url)
		 VALUES (?, ?, ?, NULL, ?, ?, ?, 0, ?)`,
		projectID, token, createdBy, folderPath, access, expiresAt, serverURL,
	)
	return err
}

func (db *Database) ValidateProjectInvite(token string) (*ProjectInvite, error) {
	pi := &ProjectInvite{}
	err := db.conn.QueryRow(
		`SELECT id, project_id, token, created_by, target_user_id, folder_path, access, expires_at, used, used_by, used_at FROM project_invites WHERE token = ? AND used = 0 AND expires_at > datetime('now')`,
		token,
	).Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.UsedBy, &pi.UsedAt)
	if err != nil {
		return nil, err
	}
	return pi, nil
}

// MarkProjectInviteUsed records that userID consumed the invite (accepted or
// rejected it): used=1 plus who used it and when. The used=0 guard makes the
// write idempotent â€” a second consumer of the same token cannot clobber the
// audit trail of the first.
func (db *Database) MarkProjectInviteUsed(token string, userID int64) error {
	_, err := db.conn.Exec(`UPDATE project_invites SET used = 1, used_by = ?, used_at = datetime('now') WHERE token = ? AND used = 0`, userID, token)
	return err
}

// GetProjectInvite fetches one invite by id scoped to its project. A foreign
// (project_id, invite_id) pair answers not-found exactly like a missing row,
// so callers can't probe ids across projects.
func (db *Database) GetProjectInvite(projectID, inviteID int64) (*ProjectInvite, error) {
	pi := &ProjectInvite{}
	err := db.conn.QueryRow(
		`SELECT id, project_id, token, created_by, target_user_id, folder_path, access, expires_at, used, server_url, used_by, used_at
		 FROM project_invites WHERE id = ? AND project_id = ?`,
		inviteID, projectID,
	).Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.ServerURL, &pi.UsedBy, &pi.UsedAt)
	if err != nil {
		return nil, err
	}
	return pi, nil
}

// GetInviteByID fetches an invite by ID without project scoping, but verifies
// the target_user_id matches the given userID (or is nil for share-link invites).
// This allows accepting an already-used invite (e.g. after a manual join) when
// the invite belongs to the same user.
func (db *Database) GetInviteByID(inviteID, userID int64) (*ProjectInvite, error) {
	pi := &ProjectInvite{}
	err := db.conn.QueryRow(
		`SELECT id, project_id, token, created_by, target_user_id, folder_path, access, expires_at, used, server_url, used_by, used_at
		 FROM project_invites WHERE id = ? AND (target_user_id = ? OR target_user_id IS NULL)`,
		inviteID, userID,
	).Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.ServerURL, &pi.UsedBy, &pi.UsedAt)
	if err != nil {
		return nil, err
	}
	return pi, nil
}

// DeleteProjectInvite removes a pending invitation (used = 0). The number of
// rows deleted lets the API tell success from a race where the collaborator
// accepted between lookup and delete (T-22-12-01: status=pending check).
func (db *Database) DeleteProjectInvite(projectID, inviteID int64) (int64, error) {
	res, err := db.conn.Exec(
		`DELETE FROM project_invites WHERE id = ? AND project_id = ? AND used = 0`,
		inviteID, projectID,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *Database) ListProjectInvites(projectID int64) ([]ProjectInvite, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, token, created_by, target_user_id, folder_path, access, expires_at, used, server_url, used_by, used_at
		 FROM project_invites WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invites []ProjectInvite
	for rows.Next() {
		var pi ProjectInvite
		if err := rows.Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.ServerURL, &pi.UsedBy, &pi.UsedAt); err != nil {
			continue
		}
		invites = append(invites, pi)
	}
	return invites, nil
}

func (db *Database) ListAllProjectInvites() ([]ProjectInvite, error) {
	rows, err := db.conn.Query(
		`SELECT pi.id, pi.project_id, pi.token, pi.created_by, pi.target_user_id, pi.folder_path, pi.access, pi.expires_at, pi.used, pi.server_url, pi.used_by, pi.used_at
		 FROM project_invites pi`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invites []ProjectInvite
	for rows.Next() {
		var pi ProjectInvite
		if err := rows.Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.ServerURL, &pi.UsedBy, &pi.UsedAt); err != nil {
			continue
		}
		invites = append(invites, pi)
	}
	return invites, nil
}

func (db *Database) GetUserPendingInvites(userID int64) ([]ProjectInvite, error) {
	rows, err := db.conn.Query(
		`SELECT pi.id, pi.project_id, pi.token, pi.created_by, pi.target_user_id, pi.folder_path, pi.access, pi.expires_at, pi.used, pi.server_url, pi.used_by, pi.used_at
		 FROM project_invites pi
		 WHERE pi.target_user_id = ? AND pi.used = 0 AND pi.expires_at > datetime('now')
		 ORDER BY pi.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invites []ProjectInvite
	for rows.Next() {
		var pi ProjectInvite
		if err := rows.Scan(&pi.ID, &pi.ProjectID, &pi.Token, &pi.CreatedBy, &pi.TargetUserID, &pi.FolderPath, &pi.Access, &pi.ExpiresAt, &pi.Used, &pi.ServerURL, &pi.UsedBy, &pi.UsedAt); err != nil {
			continue
		}
		invites = append(invites, pi)
	}
	return invites, nil
}

func (db *Database) GetProjectByID(id int64) (*Project, error) {
	p := &Project{}
	var quota sql.NullInt64
	var lastPingAt sql.NullTime
	var locked int
	err := db.conn.QueryRow(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.bridge_node_id, p.quota_bytes, p.storage_mode, p.created_at, p.last_ping_at, COALESCE(p.locked_until_synced, 0)
		 FROM projects p JOIN users u ON p.owner_id = u.id WHERE p.id = ?`,
		id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &p.BridgeNodeID, &quota, &p.StorageMode, &p.CreatedAt, &lastPingAt, &locked)
	if err != nil {
		return nil, err
	}
	p.LockedUntilSynced = locked != 0
	if quota.Valid {
		q := quota.Int64
		p.QuotaBytes = &q
	}
	if lastPingAt.Valid {
		p.LastPingAt = &lastPingAt.Time
	}
	return p, nil
}

// GetProjectPingStatus returns the last ping timestamp and the count of
// pending incoming changes for the remote projects that map to this owner
// project. Collaborators have no local projects row for a remote share, so
// last_ping_at falls back to remote_projects.last_seen_at and the count is
// scoped to the caller's own remote_projects row (revoked_at IS NULL) — no
// human-username join, no nonexistent status filter (G-22.12-2-3 / G-22.12-2-4).
func (db *Database) GetProjectPingStatus(userID, projectID int64) (*ProjectPingStatus, error) {
	// last_ping_at from the project; a collaborator's share has no local
	// projects row, so fall back to the remote_projects row's last_seen_at.
	var lastPingAt sql.NullTime
	if err := db.conn.QueryRow(
		`SELECT last_ping_at FROM projects WHERE id = ?`,
		projectID,
	).Scan(&lastPingAt); err != nil {
		if err == sql.ErrNoRows {
			db.conn.QueryRow(
				`SELECT last_seen_at FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL`,
				projectID,
			).Scan(&lastPingAt)
		} else {
			return nil, err
		}
	}

	// Count pending incoming changes scoped to the caller's own remote_projects
	// row (revoked_at IS NULL); real 'pending' status only.
	var notifiedCount int
	if err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM parking ic
		 JOIN remote_projects rp ON ic.remote_project_id = rp.id
		 WHERE ic.source = 'incoming_changes' AND rp.project_id = ? AND rp.revoked_at IS NULL
		 AND ic.raw_status = 'pending'`,
		projectID,
	).Scan(&notifiedCount); err != nil {
		notifiedCount = 0
	}

	return &ProjectPingStatus{
		LastPingAt:    nullTimeToPtr(lastPingAt),
		NotifiedCount: notifiedCount,
	}, nil
}

// ProjectPingStatus represents the ping status of a project for a collaborator.
type ProjectPingStatus struct {
	LastPingAt    *time.Time `json:"last_ping_at"`
	NotifiedCount int        `json:"notified_count"`
}

func nullTimeToPtr(nt sql.NullTime) *time.Time {
	if nt.Valid {
		return &nt.Time
	}
	return nil
}

// UpdateProjectLastPingAt updates the last_ping_at timestamp for a project.
// Called when the owner pushes/modifies the project.
func (db *Database) UpdateProjectLastPingAt(projectID int64) error {
	_, err := db.conn.Exec(
		`UPDATE projects SET last_ping_at = CURRENT_TIMESTAMP WHERE id = ?`,
		projectID,
	)
	return err
}

func (db *Database) SetProjectStoragePath(id int64, storagePath string) error {
	_, err := db.conn.Exec(`UPDATE projects SET storage_path = ? WHERE id = ?`, storagePath, id)
	return err
}

func rewritePathUnderPrefix(path, oldPrefix, newPrefix string) (string, bool) {
	if strings.TrimSpace(path) == "" {
		return path, false
	}
	oldClean := filepath.Clean(oldPrefix)
	newClean := filepath.Clean(newPrefix)
	pClean := filepath.Clean(path)
	rel, err := filepath.Rel(oldClean, pClean)
	if err != nil {
		return path, false
	}
	if rel == "." {
		return filepath.Join(newClean), true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.HasPrefix(rel, "..") {
		return path, false
	}
	newPath := filepath.Join(newClean, rel)
	return newPath, true
}

func rewriteTableColumnPaths(tx *sql.Tx, table, idCol, pathCol, oldPrefix, newPrefix string) error {
	query := fmt.Sprintf("SELECT %s, %s FROM %s", idCol, pathCol, table)
	rows, err := tx.Query(query)
	if err != nil {
		return err
	}
	type upd struct {
		id int64
		p  string
	}
	var updates []upd
	for rows.Next() {
		var id int64
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			return err
		}
		if np, ok := rewritePathUnderPrefix(p, oldPrefix, newPrefix); ok && np != p {
			updates = append(updates, upd{id: id, p: np})
		}
	}
	rows.Close()
	for _, u := range updates {
		updQ := fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = ?", table, pathCol, idCol)
		if _, err := tx.Exec(updQ, u.p, u.id); err != nil {
			return err
		}
	}
	return nil
}

// UpdateProjectStoragePaths rewrites storage paths for projects owned by operatorID
// and also updates remote_projects.local_path, trash_items.trash_path, local_backups.backup_path
// using segment-boundary prefix replacement.
func (db *Database) UpdateProjectStoragePaths(operatorID int64, oldPrefix, newPrefix string) (int64, error) {
	var affected int64
	err := db.WithTx(func(tx *sql.Tx) error {
		// projects
		rows, err := tx.Query(`SELECT id, storage_path FROM projects WHERE owner_id = ?`, operatorID)
		if err != nil {
			return err
		}
		type upd struct {
			id int64
			p  string
		}
		var updates []upd
		for rows.Next() {
			var id int64
			var p string
			if err := rows.Scan(&id, &p); err != nil {
				rows.Close()
				return err
			}
			if np, ok := rewritePathUnderPrefix(p, oldPrefix, newPrefix); ok && np != p {
				updates = append(updates, upd{id: id, p: np})
			}
		}
		rows.Close()
		for _, u := range updates {
			if _, err := tx.Exec(`UPDATE projects SET storage_path = ? WHERE id = ?`, u.p, u.id); err != nil {
				return err
			}
			affected++
		}
		// verify no project of operator still under old prefix
		rows2, err := tx.Query(`SELECT id, storage_path FROM projects WHERE owner_id = ?`, operatorID)
		if err != nil {
			return err
		}
		for rows2.Next() {
			var id int64
			var p string
			if err := rows2.Scan(&id, &p); err != nil {
				rows2.Close()
				return err
			}
			if strings.TrimSpace(p) == "" {
				continue
			}
			oldClean := filepath.Clean(oldPrefix)
			pClean := filepath.Clean(p)
			if rel, err := filepath.Rel(oldClean, pClean); err == nil {
				if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "." && !strings.HasPrefix(rel, "..") {
					// still inside old prefix
					return fmt.Errorf("storage_path not rewritten")
				}
			}
		}
		rows2.Close()

		if err := rewriteTableColumnPaths(tx, "remote_projects", "id", "local_path", oldPrefix, newPrefix); err != nil {
			return err
		}
		if err := rewriteTableColumnPaths(tx, "trash_items", "id", "trash_path", oldPrefix, newPrefix); err != nil {
			return err
		}
		if err := rewriteTableColumnPaths(tx, "local_backups", "id", "backup_path", oldPrefix, newPrefix); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

// DeleteAllRemoteProjects purges every remote project (and its dependent rows)
// reusing PurgeRemoteProject. Returns on first error.
func (db *Database) DeleteAllRemoteProjects() error {
	rps, err := db.ListRemoteProjects()
	if err != nil {
		return err
	}
	for i := range rps {
		rp := rps[i]
		if _, err := db.PurgeRemoteProject(&rp); err != nil {
			return err
		}
	}
	return nil
}

// ClearBridgeState removes all rows from bridge_state.
func (db *Database) ClearBridgeState() error {
	_, err := db.conn.Exec(`DELETE FROM bridge_state`)
	return err
}

// DeleteHostedProjects removes projects (and their members/invites) owned by
// operatorID. Used by instance reset to drop hosted projects.
func (db *Database) DeleteHostedProjects(operatorID int64) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM project_members WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`, operatorID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM project_invites WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`, operatorID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM projects WHERE owner_id = ?`, operatorID); err != nil {
		return err
	}
	return tx.Commit()
}

// deleteServerSettingsTx removes server-mode-related settings inside an open
// transaction (server_mode, server_data_dir, sync_toast_silenced, headless
// mode, log config including log_retention_days). Contacts, identity,
// operator id and any other setting are preserved. Intended to be reused by
// ResetInstanceData within the same transaction.
func deleteServerSettingsTx(tx *sql.Tx) error {
	keys := []string{
		"server_mode", "server_data_dir", "sync_toast_silenced",
		"headless_mode",
		"log_level", "log_format", "log_max_size", "log_max_backups", "log_max_age", "log_retention",
		"log_retention_days",
	}
	for _, k := range keys {
		if _, err := tx.Exec(`DELETE FROM settings WHERE key = ?`, k); err != nil {
			return fmt.Errorf("borrar setting %q: %w", k, err)
		}
	}
	return nil
}

// DeleteServerSettings removes server-mode-related settings (server_mode,
// server_data_dir, sync_toast_silenced, log config including
// log_retention_days). Contacts, identity and operator id are preserved.
func (db *Database) DeleteServerSettings() error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteServerSettingsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetInstanceData reverts the instance to client mode: it purges remote
// projects and their dependents, bridge state, hosted (operator-owned)
// projects and their members/invites/exclusions/pending changes / persistent
// resources / force push intents, and server settings (including
// log_retention_days), then re-seeds server_mode=0 — all in a single
// transaction so an intermediate failure rolls the whole reset back.
// Contacts, users, operator_user_id and any non-server setting are preserved.
func (db *Database) ResetInstanceData(operatorID int64) error {
	return db.WithTx(func(tx *sql.Tx) error {
		// 1. Dependientes de remotos. local_backups referencia incoming_changes,
		// por eso se borra primero (patrón de PurgeRemoteProject).
		if _, err := tx.Exec(`DELETE FROM local_backups WHERE incoming_change_id IN
			(SELECT id FROM parking WHERE source = 'incoming_changes')`); err != nil {
			return fmt.Errorf("borrar local_backups: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'incoming_changes'`); err != nil {
			return fmt.Errorf("borrar parking incoming_changes: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM trash_items`); err != nil {
			return fmt.Errorf("borrar trash_items: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'bridge_queues'`); err != nil {
			return fmt.Errorf("borrar parking bridge_queues: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_manifest_cache`); err != nil {
			return fmt.Errorf("borrar project_manifest_cache: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM bridge_state`); err != nil {
			return fmt.Errorf("borrar bridge_state: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM remote_projects`); err != nil {
			return fmt.Errorf("borrar remote_projects: %w", err)
		}

		// 2. Dependientes de proyectos alojados del operador.
		ownedProjects := `(SELECT id FROM projects WHERE owner_id = ?)`
		if _, err := tx.Exec(`DELETE FROM project_exclusions WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_exclusions: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'pending_changes' AND project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar parking pending_changes: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM persistent_resources WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar persistent_resources: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM force_push_intents WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar force_push_intents: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_members WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_members: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_invites WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_invites: %w", err)
		}

		// 3. Proyectos alojados del operador.
		if _, err := tx.Exec(`DELETE FROM projects WHERE owner_id = ?`, operatorID); err != nil {
			return fmt.Errorf("borrar projects: %w", err)
		}

		// 4. Settings de servidor (incluye log_retention_days, sin borrar
		// contactos ni operator_user_id).
		if err := deleteServerSettingsTx(tx); err != nil {
			return err
		}

		// 5. Reactivar modo cliente en la misma transacción.
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('server_mode','0')
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
			return fmt.Errorf("reasignar server_mode=0: %w", err)
		}

		return nil
	})
}

// SetProjectBridgeNode assigns a bridge node to a project.
func (db *Database) SetProjectBridgeNode(projectID, bridgeNodeID int64) error {
	_, err := db.conn.Exec(`UPDATE projects SET bridge_node_id = ? WHERE id = ?`, bridgeNodeID, projectID)
	return err
}

// ClearProjectBridgeNode removes the bridge assignment from a project.
func (db *Database) ClearProjectBridgeNode(projectID int64) error {
	_, err := db.conn.Exec(`UPDATE projects SET bridge_node_id = NULL WHERE id = ?`, projectID)
	return err
}

// UpdateProjectQuota sets the quota (bytes) and storage mode for a project.
// Pass nil for quotaBytes to set unlimited quota.
func (db *Database) UpdateProjectQuota(projectID int64, quotaBytes *int64, storageMode string) error {
	_, err := db.conn.Exec(`UPDATE projects SET quota_bytes = ?, storage_mode = ? WHERE id = ?`,
		quotaBytes, storageMode, projectID)
	return err
}

// GetBridgeState returns the OWNER-side bridge state for a project: the row
// with no remote scope (remote_project_id IS NULL). Client sync paths must
// use GetBridgeStateByRemote instead — the owner-keyed row is shared by every
// remote row of the project and reading it from a sync loop is the F-04 leak.
// MarkPersistentWithKind upserts a persistent mark with the owner-chosen kind.
// auto_sync is always on: persisting a resource implies auto-syncing it to the
// collaborators (D-07/R22-04), so the boolean parameter is accepted for caller
// compatibility but unconditionally ignored â€” a caller passing false still
// stores auto_sync=1 (22-14).
func (db *Database) MarkPersistentWithKind(projectID int64, resourcePath, kind string, autoSync bool, userID int64) error {
	_, err := db.conn.Exec(
		`INSERT INTO persistent_resources (project_id, resource_path, created_by, kind, auto_sync)
		 VALUES (?, ?, ?, ?, 1)
		 ON CONFLICT(project_id, resource_path) DO UPDATE SET
			kind = excluded.kind,
			auto_sync = 1,
			created_by = excluded.created_by,
			created_at = CURRENT_TIMESTAMP`,
		projectID, resourcePath, userID, kind,
	)
	return err
}

// IsProjectFileMarked reports whether a path carries the effective
// project_file classification, including marks transported from the owner
// through the bridge (23.19-11). The decision matrix uses it so "Guardar copia"
// follows the real classification instead of the bare extension.
func (db *Database) IsProjectFileMarked(projectID int64, resourcePath string) (bool, error) {
	var count int
	err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM persistent_resources
		 WHERE project_id = ? AND resource_path = ? AND kind = ?`,
		projectID, resourcePath, PersistentKindProjectFile,
	).Scan(&count)
	return count > 0, err
}

func (db *Database) UnmarkPersistent(projectID int64, resourcePath string) error {
	_, err := db.conn.Exec(
		`DELETE FROM persistent_resources WHERE project_id = ? AND resource_path = ?`,
		projectID, resourcePath,
	)
	return err
}

// IsPersistent reports whether exactly this path is marked. Whole paths only:
// a path that merely starts with a marked path is not itself marked. Prefix
// matching here would turn "protect this file" into "protect this tree", and
// combined with auto-sync it would hand a collaborator a whole subtree they
// do not own (T-22-05-02).
func (db *Database) IsPersistent(projectID int64, resourcePath string) bool {
	var count int
	db.conn.QueryRow(
		`SELECT COUNT(*) FROM persistent_resources WHERE project_id = ? AND resource_path = ?`,
		projectID, resourcePath,
	).Scan(&count)
	return count > 0
}

// ListAutoSyncPaths returns the exact stored paths the owner flagged for
// auto-sync in one project, as a plain set. No prefix expansion ever happens
// here: the delivered list is the stored marked paths, nothing inferred
// (T-22-05-03).
func (db *Database) ListAutoSyncPaths(projectID int64) ([]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path FROM persistent_resources
		 WHERE project_id = ? AND auto_sync = 1
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			continue
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// ListPersistentKinds returns every persistent mark of one project as a
// path-to-kind map in a SINGLE query. handleList annotates each listing entry
// from this map instead of calling IsPersistent per row (F-26/D-08: an N+1 on
// every folder open). Keys are the exact stored resource_path spellings;
// callers normalize both sides once (see normalizePersistentPath) because
// IsPersistent-style exact matching would otherwise miss on a leading slash.
func (db *Database) ListPersistentKinds(projectID int64) (map[string]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path, kind FROM persistent_resources
		 WHERE project_id = ?
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var p, k string
		if err := rows.Scan(&p, &k); err != nil {
			continue
		}
		out[p] = k
	}
	return out, rows.Err()
}

// SyncProjectFilePaths replaces the cached set of owner-marked project_file
// paths for one remote share. The collaborator has no access to the owner's
// persistent_resources table, so the owner ships the list on every pull and we
// mirror it here. It is mirrored under BOTH ids used by this codebase: the
// local remote_projects.id (the decision matrix and the explorer consult that
// space) and the owner's project_id (the push path transports marks read by
// that id, and a custodian serves pulls by that same id). Before 23.19-fix only
// the local id was written, so an offline-authority custodian never learned the
// classification and sent an empty project_file_paths list.
func (db *Database) SyncProjectFilePaths(paths []string, projectIDs ...int64) error {
	seen := make(map[int64]bool, len(projectIDs))
	for _, projectID := range projectIDs {
		if projectID <= 0 || seen[projectID] {
			continue
		}
		seen[projectID] = true
		if _, err := db.conn.Exec(
			`DELETE FROM persistent_resources WHERE project_id = ? AND kind = ?`,
			projectID, PersistentKindProjectFile,
		); err != nil {
			return err
		}
		for _, p := range paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if err := db.MarkPersistentWithKind(projectID, p, PersistentKindProjectFile, true, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListPersistentPaths returns the exact stored persistent paths of a project.
// Used to compute the complement (the non-persistent set) for a full
// force-push: a path with any exact persistent_resources row is excluded,
// auto_sync or not, because persistency is what force-push must not bypass
// (T-22-05-02, plan 22-13).
func (db *Database) ListPersistentPaths(projectID int64) ([]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path FROM persistent_resources
		 WHERE project_id = ?
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			continue
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// EnqueueForcePush records the owner's intent to force-deliver a set of
// non-persistent paths to one collaborator. Re-enqueuing for the same
// (project, user) pair REPLACES the prior intent â€” INSERT OR REPLACE on the
// UNIQUE(project_id, user_id) constraint â€” so the latest forced set wins and
// stale intents never accumulate per member.
func (db *Database) EnqueueForcePush(projectID, userID int64, paths []string) error {
	raw, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	_, err = db.conn.Exec(
		`INSERT OR REPLACE INTO force_push_intents (project_id, user_id, paths_json)
		 VALUES (?, ?, ?)`,
		projectID, userID, string(raw),
	)
	return err
}

// TakeForcePushPaths returns and clears the pending force-push intent for one
// collaborator in one project. The read and the DELETE are one function so a
// pull that delivers is idempotent (the intent is gone before the response is
// written) and a pull that fails mid-delivery never re-delivers the same set.
func (db *Database) TakeForcePushPaths(projectID, userID int64) ([]string, error) {
	var raw string
	err := db.conn.QueryRow(
		`SELECT paths_json FROM force_push_intents WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := db.conn.Exec(
		`DELETE FROM force_push_intents WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	); err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// HasForcePushIntent reports whether a collaborator has a pending force-push
// intent in a project. Used by the manifest ETag fast path: a pending intent
// must force a full pull even when the owner's manifest is unchanged, or the
// intent would never be delivered (delivery happens at pull time).
func (db *Database) HasForcePushIntent(projectID, userID int64) (bool, error) {
	var count int
	err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM force_push_intents WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// --- 23.6: remote_project_members + pending_inbox (control plane async) ---

type RemoteProjectMember struct {
	ID         int64
	ProjectID  int64
	ContactID  *int64
	DID        string
	Role       string
	Status     string
	VerifiedAt string
	LastSeenAt string
	CreatedAt  string
}

type InboxEntry struct {
	ID          int64
	ProjectID   int64
	MemberDID   string
	DestDID     string
	OriginDID   string
	Actor       string
	Kind        string
	Payload     string
	Attempts    int
	NextRetryAt string
	ExpiresAt   string
	Status      string
	CreatedAt   string
	DeliveredAt string
}

func (db *Database) AddRemoteProjectMember(projectID int64, contactID *int64, did, role, status string) error {
	did = strings.TrimSpace(did)
	matchDID := normalizeRemoteMemberDID(did)
	rows, err := db.conn.Query(
		`SELECT id, contact_id, did, role, status FROM remote_project_members WHERE project_id=?`,
		projectID,
	)
	if err != nil {
		return err
	}

	var existingID int64
	var existingContact sql.NullInt64
	var existingRole, existingStatus string
	found := false
	for rows.Next() {
		var rowID int64
		var rowContact sql.NullInt64
		var rowDID, rowRole, rowStatus string
		if scanErr := rows.Scan(&rowID, &rowContact, &rowDID, &rowRole, &rowStatus); scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if strings.EqualFold(normalizeRemoteMemberDID(rowDID), matchDID) {
			existingID = rowID
			existingContact = rowContact
			existingRole = rowRole
			existingStatus = rowStatus
			found = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	if !found {
		_, err := db.conn.Exec(
			`INSERT INTO remote_project_members (project_id, contact_id, did, role, status, created_at)
			 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
			projectID, contactID, did, role, status,
		)
		return err
	}

	mergedContactID := contactID
	if mergedContactID == nil && existingContact.Valid {
		value := existingContact.Int64
		mergedContactID = &value
	}
	mergedRole := role
	if mergedRole == "" {
		mergedRole = existingRole
	}
	if existingRole == "owner" {
		mergedRole = "owner"
	}
	mergedStatus := status
	if mergedStatus == "" {
		mergedStatus = existingStatus
	}
	if existingStatus == "approved" && mergedStatus != "approved" {
		mergedStatus = existingStatus
	}
	_, err = db.conn.Exec(
		`UPDATE remote_project_members SET contact_id=?, role=?, status=? WHERE id=?`,
		mergedContactID, mergedRole, mergedStatus, existingID,
	)
	return err
}

func (db *Database) GetRemoteProjectMembers(projectID int64) ([]RemoteProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, contact_id, did, role, status, COALESCE(verified_at,''), COALESCE(last_seen_at,''), created_at
		 FROM remote_project_members WHERE project_id = ? ORDER BY created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RemoteProjectMember
	for rows.Next() {
		var m RemoteProjectMember
		var contactID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProjectID, &contactID, &m.DID, &m.Role, &m.Status, &m.VerifiedAt, &m.LastSeenAt, &m.CreatedAt); err != nil {
			continue
		}
		if contactID.Valid {
			v := contactID.Int64
			m.ContactID = &v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (db *Database) GetRemoteProjectMember(projectID int64, did string) (*RemoteProjectMember, error) {
	wanted := normalizeRemoteMemberDID(did)
	if wanted == "" {
		return nil, sql.ErrNoRows
	}
	rows, err := db.conn.Query(
		`SELECT id, project_id, contact_id, did, role, status, COALESCE(verified_at,''), COALESCE(last_seen_at,''), created_at
		 FROM remote_project_members WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var m RemoteProjectMember
		var contactID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProjectID, &contactID, &m.DID, &m.Role, &m.Status, &m.VerifiedAt, &m.LastSeenAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		if contactID.Valid {
			v := contactID.Int64
			m.ContactID = &v
		}
		if strings.EqualFold(normalizeRemoteMemberDID(m.DID), wanted) {
			return &m, nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return nil, sql.ErrNoRows
}

func normalizeRemoteMemberDID(value string) string {
	value = strings.TrimSpace(value)
	const underscorePrefix = "did_ed25519_"
	const canonicalPrefix = "did:ed25519:"
	if len(value) >= len(underscorePrefix) && strings.EqualFold(value[:len(underscorePrefix)], underscorePrefix) {
		return canonicalPrefix + value[len(underscorePrefix):]
	}
	if len(value) >= len(canonicalPrefix) && strings.EqualFold(value[:len(canonicalPrefix)], canonicalPrefix) {
		return canonicalPrefix + value[len(canonicalPrefix):]
	}
	return value
}

func (db *Database) UpdateRemoteProjectMemberStatus(projectID int64, did, status string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET status = ? WHERE project_id = ? AND did = ?`,
		status, projectID, did,
	)
	return err
}

func (db *Database) MarkRemoteProjectMemberVerified(projectID int64, did string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET verified_at = CURRENT_TIMESTAMP WHERE project_id = ? AND did = ?`,
		projectID, did,
	)
	return err
}

func (db *Database) UpdateRemoteProjectMemberLastSeen(projectID int64, did string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET last_seen_at = CURRENT_TIMESTAMP WHERE project_id = ? AND did = ?`,
		projectID, did,
	)
	return err
}

// EnqueueChange is the single writer of the unified parking queue. It stores
// the fixed project+DID address (project_id + dest_did), the origin DID and the
// physical actor for every row, one row per recipient, each with its own ack
// and TTL. The address is written once when the row is parked and never
// rewritten afterwards (D-01/02/03).
//
// Accepted kinds: change_delta (owner/collaborator file changes) and
// delete_hosted_copy (owner command to the hub, enqueued by a later plan).
// Contact and invitation kinds stay out of this queue in this phase (D-04).
// `source` is preserved for audit only and is never a routing discriminator
// (D-23).
func (db *Database) EnqueueChange(projectID int64, originDID, destDID, actor, kind, payload, expiresAt string) (int64, error) {
	return db.enqueueChange("pending_inbox", "to_authority", 1, projectID, originDID, destDID, actor, kind, payload, expiresAt)
}

// enqueueChange is the shared insert used by EnqueueChange and by the two
// legacy writers. source/direction/originLocal carry the legacy audit values
// so delegated callers keep their exact retry semantics.
func (db *Database) enqueueChange(source, direction string, originLocal int, projectID int64, originDID, destDID, actor, kind, payload, expiresAt string) (int64, error) {
	nextRetry := time.Now().UTC().Format(time.RFC3339)
	res, err := db.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, origin_local, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'parked', 'queued', ?, ?, ?, ?, ?, ?, 0, ?, ?, '', 0, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, source, direction, kind, destDID, originDID, destDID, originDID, actor, payload, nextRetry, expiresAt, originLocal,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EnqueueInbox delegates to the unified writer. The legacy "owner" destination
// marker is kept as the DID value so existing selectors and views keep working;
// the literal is no longer hand-written in SQL.
func (db *Database) EnqueueInbox(projectID int64, memberDID, kind, payload, expiresAt string) (int64, error) {
	return db.EnqueueChange(projectID, memberDID, "owner", "hub", kind, payload, expiresAt)
}

// EnqueueInboxReceived stores a shipment received from a collaborator (peer ->
// authority). Such rows must never be retried by this instance, so origin_local
// is forced to 0. Selectors (GetDue*) already exclude origin_local=0.
func (db *Database) EnqueueInboxReceived(projectID int64, memberDID, kind, payload, expiresAt string) (int64, error) {
	return db.enqueueChange("pending_inbox", "to_authority", 0, projectID, memberDID, "owner", "hub", kind, payload, expiresAt)
}

func (db *Database) GetQueuedInbox(limit int) ([]InboxEntry, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at, expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		 FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND next_retry_at <= ?
		 ORDER BY created_at ASC LIMIT ?`,
		now, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InboxEntry
	for rows.Next() {
		var e InboxEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberDID, &e.Kind, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.Status, &e.CreatedAt, &e.DeliveredAt, &e.DestDID, &e.OriginDID, &e.Actor); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (db *Database) MarkInboxDelivered(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'delivered', raw_status = 'delivered', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) IncrementInboxAttempt(id int64, nextRetry string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		nextRetry, id,
	)
	return err
}

func (db *Database) MarkInboxDead(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'rejected', raw_status = 'dead', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) MarkInboxExpired(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) GetInboxForProject(projectID int64) ([]InboxEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at, expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		 FROM parking WHERE source = 'pending_inbox' AND project_id = ? ORDER BY created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InboxEntry
	for rows.Next() {
		var e InboxEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberDID, &e.Kind, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.Status, &e.CreatedAt, &e.DeliveredAt, &e.DestDID, &e.OriginDID, &e.Actor); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, rows.Err()
}



















