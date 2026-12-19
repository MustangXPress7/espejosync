package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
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
	GlobalProjectID  string `json:"global_project_id,omitempty"`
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
	ContentHash      string     `json:"content_hash,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	RestoredAt       *time.Time `json:"restored_at,omitempty"`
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











// GetProjectMembers lists the human-visible roster of a project. Machine sync
// accounts (SyncCredentialUsernamePrefix) are excluded: they exist only to
// authenticate the sync client and showing them as collaborators would be
// noise the user cannot act on.













// ProjectPingStatus represents the ping status of a project for a collaborator.
type ProjectPingStatus struct {
	LastPingAt    *time.Time `json:"last_ping_at"`
	NotifiedCount int        `json:"notified_count"`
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





































