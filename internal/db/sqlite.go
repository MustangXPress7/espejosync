package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"espejosync/internal/sync"
)

type Database struct {
	conn *sql.DB
	path string
}

type User struct {
	ID           int64          `json:"id"`
	Username     string         `json:"username"`
	DisplayName  sql.NullString `json:"display_name,omitempty"`
	VisibleName  string         `json:"visible_name,omitempty"` // COALESCE(display_name, username)
	PasswordHash string         `json:"-"`
	Role         string         `json:"role"`
	ServerAdmin  bool           `json:"server_admin"`
	Confirmed    bool           `json:"confirmed"`
	QuotaBytes   int64          `json:"quota_bytes"`
	CreatedAt    time.Time      `json:"created_at"`
}

type Project struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	OwnerID      int64  `json:"owner_id"`
	OwnerName    string `json:"owner_name,omitempty"`
	StoragePath  string `json:"storage_path,omitempty"`
	BridgeNodeID *int64 `json:"bridge_node_id,omitempty"`
	QuotaBytes   *int64 `json:"quota_bytes,omitempty"`
	StorageMode  string `json:"storage_mode,omitempty"`
	UsedBytes    int64  `json:"used_bytes,omitempty"`
	// LockedUntilSynced is the D-14 owner-side lock (BL-01): set by
	// handleProjectLock via SetProjectLock, read by pushBlockedByLock. It
	// lives on the owner's own projects row because the owner keeps no
	// remote_projects row for its own projects (22.10-GAP-GHOST-REMOTE).
	LockedUntilSynced bool       `json:"locked_until_synced,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	MemberCount       int        `json:"member_count,omitempty"`
	LastPingAt        *time.Time `json:"last_ping_at,omitempty"`
	PendingCount      int        `json:"pending_count,omitempty"`
}

type BridgeQueue struct {
	ID               int64      `json:"id"`
	ProjectID        int64      `json:"project_id"`
	SourceInstanceID string     `json:"source_instance_id"`
	TargetInstanceID string     `json:"target_instance_id"`
	Direction        string     `json:"direction"` // "up" = push, "down" = pull
	Payload          string     `json:"payload"`
	Status           string     `json:"status"` // queued, forwarded, acked, failed
	Attempts         int        `json:"attempts"`
	CreatedAt        time.Time  `json:"created_at"`
	ForwardedAt      *time.Time `json:"forwarded_at,omitempty"`
	ExpiresAt        string     `json:"expires_at,omitempty"`
	NextRetryAt      string     `json:"next_retry_at,omitempty"`
}

type BridgeState struct {
	ProjectID          int64  `json:"project_id"`
	BridgeInstanceID   string `json:"bridge_instance_id"`
	LastOwnerManifest  string `json:"last_owner_manifest"`
	LastBridgeManifest string `json:"last_bridge_manifest"`
	// LocalProjectID is the id of the bridge's local mirror project that maps
	// to the owner project (bridge-side only; 0 on the owner).
	LocalProjectID int64 `json:"local_project_id,omitempty"`
	// RemoteProjectID is the remote_projects row this state belongs to
	// (22.11-02 v39, F-04 row scope; 0 = owner-side row keyed by project_id).
	RemoteProjectID int64      `json:"remote_project_id,omitempty"`
	LastSyncAt      *time.Time `json:"last_sync_at,omitempty"`
}

type ProjectMember struct {
	ID          int64  `json:"id"`
	ProjectID   int64  `json:"project_id"`
	UserID      int64  `json:"user_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	FolderPath  string `json:"folder_path"`
	Access      string `json:"access"`
}

// RevokeCleanupOptions defines optional cleanup actions when revoking a member.
// All fields default to false for backward compatibility.
type RevokeCleanupOptions struct {
	PendingChanges  bool `json:"pending_changes"`
	IncomingChanges bool `json:"incoming_changes"`
	Exclusions      bool `json:"exclusions"`
}

type ProjectInvite struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	Token        string     `json:"token"`
	CreatedBy    int64      `json:"created_by"`
	TargetUserID *int64     `json:"target_user_id"`
	FolderPath   string     `json:"folder_path"`
	Access       string     `json:"access"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Used         bool       `json:"used"`
	ServerURL    string     `json:"server_url,omitempty"`
	UsedBy       *int64     `json:"used_by,omitempty"`
	UsedAt       *time.Time `json:"used_at,omitempty"`
}

// KnownMember is a quick-invite candidate for the "Conexiones viables" hub
// (R22-07) and the "Mis conexiones" section (22-20): a user of ANOTHER project
// owned by the same owner who is not yet a member of the consulted project.
// ProjectID/ProjectName record the origin project so the UI can say where the
// candidate is known from; LastActivity is the newest activity_log timestamp
// for that user (nil when they have none) and orders the list.
type KnownMember struct {
	UserID       int64      `json:"user_id"`
	Username     string     `json:"username"`
	DisplayName  string     `json:"display_name"`
	ProjectID    int64      `json:"project_id"`
	ProjectName  string     `json:"project_name"`
	LastActivity *time.Time `json:"last_activity,omitempty"`
}

type PendingChange struct {
	ID                int64      `json:"id"`
	ProjectID         int64      `json:"project_id"`
	UserID            int64      `json:"user_id"`
	Username          string     `json:"username,omitempty"`
	Action            string     `json:"action"`
	SourcePath        string     `json:"source_path"`
	TargetPath        string     `json:"target_path"`
	Details           string     `json:"details"`
	Status            string     `json:"status"`
	State             string     `json:"state,omitempty"` // parking state (24.7-05): parked/delivered/applied/rejected/expired/approved
	CreatedAt         time.Time  `json:"created_at"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
	ReviewedBy        int64      `json:"reviewed_by,omitempty"`
	AppliedAt         *time.Time `json:"applied_at,omitempty"`
	AutoRevertAt      *time.Time `json:"auto_revert_at,omitempty"`
	SnapshotPath      string     `json:"snapshot_path,omitempty"`
	SourceInstance    string     `json:"source_instance,omitempty"`
	InstanceName      string     `json:"instance_name,omitempty"`
	ContentHash       string     `json:"-"`                             // not serialised; key for permanent refusal
	StagedKey         string     `json:"staged_key,omitempty"`          // 24.3-05: unique staging key per change
	AuthorDID         string     `json:"author_did,omitempty"`          // real collaborator DID, separate from transport (24.6)
	AuthorDisplayName string     `json:"author_display_name,omitempty"` // resolved contact/account name for author_did (24.7-01)
	CanExclude        bool       `json:"can_exclude"`                   // true when content_hash is non-empty
	// Conflict is NOT a stored column: it is recomputed on every read against
	// the owner's current bytes on disk, exactly like Server.hasConflict does
	// for incoming changes. Storing it would go stale the moment the owner
	// edits the file after the collaborator's push, and a stale "no conflict"
	// is the one answer that loses data. Populated by the owner-facing
	// pending list only; false for a collaborator's view of their own change.
	Conflict bool `json:"conflict"`
}

type PersistentResource struct {
	ID           int64     `json:"id"`
	ProjectID    int64     `json:"project_id"`
	ResourcePath string    `json:"resource_path"`
	Kind         string    `json:"kind"`
	AutoSync     bool      `json:"auto_sync"`
	CreatedBy    int64     `json:"created_by"`
	Username     string    `json:"username,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// The two owner-chosen persistent kinds (D-08). 'persistent' is the ordinary
// delete-protection mark; 'project_file' (archivo de proyecto) is a visible
// label the owner picks so the later decision is a data change rather than a
// migration. Validation lives in Go because SQLite cannot add a CHECK to an
// ALTERed column (22-PATTERNS A6).
const (
	PersistentKindOrdinary    = "persistent"
	PersistentKindProjectFile = "project_file"
)

// ValidPersistentKind reports whether kind belongs to the known set. Unknown
// values are refused by the handler, never stored as arbitrary strings.
func ValidPersistentKind(kind string) bool {
	return kind == PersistentKindOrdinary || kind == PersistentKindProjectFile
}

// ProjectExclusion is a standing rejection of one exact content hash within a
// project (D-03/D-05). Reverting keeps the row and stamps reverted_at so the
// history stays legible. ContentHash never leaves the server: it is the skip
// key, not display data, so it is excluded from JSON encoding on purpose.
type ProjectExclusion struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	ContentHash  string     `json:"-"`
	ResourcePath string     `json:"resource_path"`
	Reason       string     `json:"reason,omitempty"`
	CreatedBy    int64      `json:"created_by"`
	Username     string     `json:"username,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	RevertedAt   *time.Time `json:"reverted_at,omitempty"`
}

// ProjectExtensionRule is a persistent per-extension policy inside a project
// (D-07/D-08). It lives in the Proyecto surface, never in a feature settings
// system (INV-15). Rule is one of ExtensionRuleInclude/Exclude/Persistent.
type ProjectExtensionRule struct {
	ProjectID int64  `json:"project_id"`
	Ext       string `json:"ext"`
	Rule      string `json:"rule"`
	// Source is a read-only response marker: "project" for a stored override,
	// "global" for an application-wide rule folded into the list. It is never
	// written to the table and never accepted from a request.
	Source string `json:"source,omitempty"`
}

const (
	ExtensionRuleInclude    = "include"
	ExtensionRuleExclude    = "exclude"
	ExtensionRulePersistent = "persistent"
)

// ValidExtensionRule reports whether r is one of the three known rules.
func ValidExtensionRule(r string) bool {
	return r == ExtensionRuleInclude || r == ExtensionRuleExclude || r == ExtensionRulePersistent
}

// NormalizeExtensionRuleExt canonicalises an extension for rule storage:
// lowercase, exactly one leading dot, an alphanumeric body of bounded length.
// This is the allow-list shape for T-23.19-08: no arbitrary text reaches the
// rule table or the UI. Invalid input is rejected by the setter.
func NormalizeExtensionRuleExt(ext string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(ext))
	if e == "" || e[0] != '.' {
		e = "." + e
	}
	if len(e) < 2 || len(e) > 16 {
		return "", fmt.Errorf("invalid extension")
	}
	for i := 1; i < len(e); i++ {
		c := e[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return "", fmt.Errorf("invalid extension")
		}
	}
	return e, nil
}

type InviteToken struct {
	ID           int64     `json:"id"`
	Token        string    `json:"token"`
	CreatedBy    int64     `json:"created_by"`
	TargetFolder string    `json:"target_folder"`
	ExpiresAt    time.Time `json:"expires_at"`
	Used         bool      `json:"used"`
}

type IncomingShare struct {
	ID          int64     `json:"id"`
	Token       string    `json:"token"`
	FromName    string    `json:"from_name"`
	FromURL     string    `json:"from_url"`
	FromDID     string    `json:"from_did,omitempty"`
	ProjectID   int64     `json:"project_id"`
	ProjectName string    `json:"project_name"`
	FolderPath  string    `json:"folder_path"`
	Access      string    `json:"access"`
	ExpiresAt   time.Time `json:"expires_at"`
	Status      string    `json:"status"`
	LocalPath   string    `json:"local_path"`
	CreatedAt   time.Time `json:"created_at"`
	TcAddr      string    `json:"tc_addr"`
	TcPort      int       `json:"tc_port"`
	// Direction separates a request this node received ("in", the historical
	// shape) from a contact request this node sent and is waiting on ("out").
	// Outgoing rows live in this same table on purpose: one durable record per
	// handshake, no parallel queue (INV-05/INV-06). The UI never offers
	// Accept/Reject on an "out" row; it renders the waiting state instead.
	Direction string `json:"direction"`
	// ToDID is the intended peer DID on an outgoing contact request. The answer
	// callback must present exactly this DID, so a token leak cannot bind the
	// requester to a different identity.
	ToDID string `json:"to_did,omitempty"`
	// LocalUserID is the address book that owns an outgoing request. Incoming
	// rows keep 0 (the accepting instance resolves its operator).
	LocalUserID int64 `json:"local_user_id,omitempty"`
}

const (
	// ShareDirectionIn is a share/request received from a peer.
	ShareDirectionIn = "in"
	// ShareDirectionOut is a contact request this node sent.
	ShareDirectionOut = "out"
)

// IsContactRequest reports whether the row is a contact handshake rather than
// a project share. The sentinel (project_id=0 + project_name="Contacto") is
// the same one the wire payload uses; keep the vocabulary in one place.
func (s *IncomingShare) IsContactRequest() bool {
	return s != nil && s.ProjectID == 0 && s.ProjectName == "Contacto"
}

type Activity struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name,omitempty"`
	Action      string    `json:"action"`
	Path        string    `json:"path"`
	Details     string    `json:"details"`
	CreatedAt   time.Time `json:"created_at"`
	IsNew       bool      `json:"is_new"`
}

// Contact represents a person the local user has collaborated with.
// local_user_id = user on this instance; remote_user_id = user ID on the owner's server.
// display_name is editable by the user; tailcat_addr/last_seen update on successful connections.
// did is the transport-agnostic identity key (did:ed25519:..., D-01): one row
// per remote user across LAN and Tailcat. Empty until the first handshake
// carrying the peer DID binds it (see BindContactDID); never trust the
// display_name of an empty/unverified-DID row (T-22.10-03, label in plan 03).
type Contact struct {
	ID           int64  `json:"id"`
	LocalUserID  int64  `json:"local_user_id"`
	RemoteUserID int64  `json:"remote_user_id"`
	DID          string `json:"did,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
	TailcatAddr  string `json:"tailcat_addr,omitempty"`
	// Kind separates a person (user) from a hosting node (server). A server is
	// a custodian, not a member: the UI never offers "Invitar" for it, and the
	// server lists the users it accepted as connections it can remove.
	Kind string `json:"kind,omitempty"`
	// ServerURL is the peer's reachable address bound to its DID
	// (22.11-01, D-15): filled on both accepts, empty until then.
	ServerURL string `json:"server_url,omitempty"`
	// VerifiedAt marks the first authenticated peer exchange (22.11-01,
	// D-15): empty = sin verificar. Set only by MarkContactVerified, never
	// by the accept fills or the migration backfill.
	VerifiedAt string     `json:"verified_at,omitempty"`
	LastSeen   *time.Time `json:"last_seen,omitempty"`
	AddedAt    time.Time  `json:"added_at"`
}

const (
	// ContactKindUser is a person: a member/owner of projects.
	ContactKindUser = "user"
	// ContactKindServer is a hosting node (custodian). It can be invited to
	// host a project, never to be a member.
	ContactKindServer = "server"
)

// IsServer reports whether the contact is a hosting node.
func (c *Contact) IsServer() bool {
	return c != nil && c.Kind == ContactKindServer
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
var migrations = []func(db *Database) error{
	// v1 â€” esquema base.
	mig(`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT DEFAULT 'user',
			confirmed BOOLEAN DEFAULT 0,
			quota_bytes INTEGER DEFAULT 107374182400,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS invite_tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token TEXT UNIQUE NOT NULL,
			created_by INTEGER REFERENCES users(id),
			target_folder TEXT DEFAULT '',
			expires_at DATETIME NOT NULL,
			used BOOLEAN DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			owner_id INTEGER REFERENCES users(id),
			storage_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
			folder_path TEXT NOT NULL DEFAULT '/',
			access TEXT DEFAULT 'rw',
			UNIQUE(project_id, user_id, folder_path)
		)`,
		`CREATE TABLE IF NOT EXISTS project_invites (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			token TEXT UNIQUE NOT NULL,
			created_by INTEGER REFERENCES users(id),
			target_user_id INTEGER REFERENCES users(id),
			folder_path TEXT DEFAULT '/',
			access TEXT DEFAULT 'rw',
			expires_at DATETIME NOT NULL,
			used BOOLEAN DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS pending_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id),
			action TEXT NOT NULL,
			source_path TEXT NOT NULL,
			target_path TEXT NOT NULL,
			details TEXT DEFAULT '',
			status TEXT DEFAULT 'pending',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			reviewed_at DATETIME,
			reviewed_by INTEGER REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS persistent_resources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			resource_path TEXT NOT NULL,
			created_by INTEGER REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, resource_path)
		)`,
		`CREATE TABLE IF NOT EXISTS activity_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER REFERENCES users(id),
			action TEXT NOT NULL,
			path TEXT NOT NULL,
			details TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS activity_seen (
			activity_id INTEGER REFERENCES activity_log(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id),
			seen_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (activity_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS remote_projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			server_url TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL,
			folder_path TEXT NOT NULL,
			access TEXT NOT NULL,
			joined_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(server_url, project_id)
		)`),
	// v2 â€” ubicaciÃ³n externa de proyectos, invites con usuario objetivo y
	// credenciales de proyectos remotos + tabla settings.
	mig(`ALTER TABLE projects ADD COLUMN storage_path TEXT DEFAULT ''`,
		`ALTER TABLE project_invites ADD COLUMN target_user_id INTEGER REFERENCES users(id)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT)`,
		`ALTER TABLE remote_projects ADD COLUMN username TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN password TEXT DEFAULT ''`),
	// v3 â€” sync entre instancias: metadatos de revisiÃ³n en pending_changes,
	// estado remoto extendido e inbox de entrantes.
	mig(`ALTER TABLE pending_changes ADD COLUMN applied_at DATETIME`,
		`ALTER TABLE pending_changes ADD COLUMN auto_revert_at DATETIME`,
		`ALTER TABLE pending_changes ADD COLUMN snapshot_path TEXT DEFAULT ''`,
		`ALTER TABLE pending_changes ADD COLUMN source_instance TEXT DEFAULT ''`,
		`ALTER TABLE pending_changes ADD COLUMN source_instance_name TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN local_path TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN last_manifest TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN outgoing_manifest TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN revoked_at DATETIME`,
		`ALTER TABLE remote_projects ADD COLUMN auto_apply INTEGER DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS incoming_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			remote_project_id INTEGER REFERENCES remote_projects(id) ON DELETE CASCADE,
			action TEXT NOT NULL,
			path TEXT NOT NULL,
			target_path TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			status TEXT DEFAULT 'pending',
			received_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`),
	// v4 â€” cachÃ© de manifests por proyecto y comparticiones LAN entrantes.
	mig(`CREATE TABLE IF NOT EXISTS project_manifest_cache (
			project_id INTEGER PRIMARY KEY,
			manifest TEXT DEFAULT '{}',
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS incoming_shares (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token TEXT NOT NULL,
			from_name TEXT DEFAULT '',
			from_url TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL,
			folder_path TEXT DEFAULT '/',
			access TEXT DEFAULT 'rw',
			expires_at DATETIME NOT NULL,
			status TEXT DEFAULT 'pending',
			local_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`),
	// v5 â€” rol puente store-and-forward (FASE 6).
	mig(`ALTER TABLE projects ADD COLUMN bridge_node_id INTEGER REFERENCES users(id)`,
		`CREATE TABLE IF NOT EXISTS bridge_queues (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			source_instance_id TEXT NOT NULL,
			target_instance_id TEXT NOT NULL,
			direction TEXT NOT NULL CHECK(direction IN ('up','down')),
			payload TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','forwarded','acked','failed')),
			attempts INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			forwarded_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bridge_queues_project_status ON bridge_queues(project_id, status)`,
		`CREATE TABLE IF NOT EXISTS bridge_state (
			project_id INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
			bridge_instance_id TEXT NOT NULL,
			last_owner_manifest TEXT DEFAULT '{}',
			last_bridge_manifest TEXT DEFAULT '{}',
			last_sync_at DATETIME
		)`),
	// v6 â€” conflict policy: huella del propietario en incoming_changes + tabla local_backups
	mig(
		// Add columns to incoming_changes for owner fingerprint (size, mtime, hash)
		`ALTER TABLE incoming_changes ADD COLUMN mtime INTEGER DEFAULT 0`,
		`ALTER TABLE incoming_changes ADD COLUMN hash TEXT DEFAULT ''`,
		// New table for local backups (backup + keep_both renamed files)
		`CREATE TABLE IF NOT EXISTS local_backups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			original_path TEXT NOT NULL,
			backup_path TEXT NOT NULL,
			category TEXT NOT NULL CHECK(category IN ('proyecto','recurso')),
			size INTEGER NOT NULL,
			decision TEXT NOT NULL CHECK(decision IN ('overwrite','keep_both','cancel','restored')),
			incoming_change_id INTEGER REFERENCES incoming_changes(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			restored_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_local_backups_project ON local_backups(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_local_backups_incoming ON local_backups(incoming_change_id)`,
	),
	// v19 â€” cuotas por proyecto + modo de almacenamiento (FASE 0.10.0).
	// quota_bytes NULL = sin lÃ­mite; storage_mode: 'hosted' | 'passthrough'.
	mig(
		`ALTER TABLE projects ADD COLUMN quota_bytes INTEGER`,
		`ALTER TABLE projects ADD COLUMN storage_mode TEXT DEFAULT 'hosted'`,
	),
	// v20 â€” rol puente completo (0.9.1): columnas is_bridge en remote_projects y
	// local_project_id en bridge_state (id del proyecto espejo local del bridge).
	mig(
		`ALTER TABLE remote_projects ADD COLUMN is_bridge INTEGER DEFAULT 0`,
		`ALTER TABLE remote_projects ADD COLUMN bridge_instance_id TEXT DEFAULT ''`,
		`ALTER TABLE bridge_state ADD COLUMN local_project_id INTEGER DEFAULT 0`,
	),
	// v21 â€” transporte tailcat embebido (0.10.3): tailcat_addr en remote_projects.
	// DirecciÃ³n `tc...` (capability) del propietario cuando se conecta por el
	// tÃºnel tailcat embebido; vacÃ­o = HTTP directo habitual.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN tailcat_addr TEXT DEFAULT ''`,
	),
	// v22 â€” identidad de usuario: display_name mutable + username inmutable validado.
	mig(
		`ALTER TABLE users ADD COLUMN display_name TEXT`,
	),
	// v23 â€” rechazo definitivo (D-03/D-05/D-20): exclusiones permanentes
	// ancladas al hash de contenido. La ruta es contexto para el humano; la
	// clave de la decisiÃ³n es content_hash. La tabla nace VACÃA (D-20): ningÃºn
	// rechazo histÃ³rico se convierte en exclusiÃ³n.
	mig(
		`CREATE TABLE IF NOT EXISTS project_exclusions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			content_hash TEXT NOT NULL,
			resource_path TEXT DEFAULT '',
			reason TEXT DEFAULT '',
			created_by INTEGER REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			reverted_at DATETIME,
			UNIQUE(project_id, content_hash)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_exclusions_project ON project_exclusions(project_id)`,
	),
	// v24 â€” presencia por actividad (D-14/D-19): Ãºltima vez que este nodo tuvo
	// un intercambio real con el par. La escribe Ãºnicamente la actividad de
	// sync en el lado colaborador; ningÃºn input remoto puede alcanzarla.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN last_seen_at DATETIME`,
	),
	// v25 â€” persistentes configurables (D-07/D-08/R22-04): kind elegido por el
	// owner ('persistent' | 'project_file') y flag auto_sync. Defaults =
	// comportamiento preexistente: toda fila previa lee como kind ordinario
	// con auto_sync apagado. Sin UPDATE: la migraciÃ³n no convierte ninguna
	// fila existente en auto-sincronizada (D-20-style no-backfill).
	mig(
		`ALTER TABLE persistent_resources ADD COLUMN kind TEXT DEFAULT 'persistent'`,
		`ALTER TABLE persistent_resources ADD COLUMN auto_sync INTEGER DEFAULT 0`,
	),
	// v26 â€” content hash on pending_changes for permanent refusal (22-07).
	// Nullable TEXT defaulting to empty; no backfill of historical rows (D-20).
	mig(
		`ALTER TABLE pending_changes ADD COLUMN content_hash TEXT DEFAULT ''`,
	),
	// v27 â€” invitaciones del flujo actual (share links firmados por HMAC):
	// la columna server_url permite reconstruir el enlace de invitaciÃ³n
	// completo en el modal GestiÃ³n de Miembros. Las filas del sistema legacy
	// (token DB + target_user_id) quedan con server_url vacÃ­o.
	mig(
		`ALTER TABLE project_invites ADD COLUMN server_url TEXT DEFAULT ''`,
	),
	// v28 â€” puerto TCP del servicio tailcat del owner. El server_url pÃºblico
	// (frp) lleva el puerto del vhost (80/443/8080â€¦), que NO es el puerto que
	// el servidor tailcat embebido sirve (el puerto HTTP del owner): el dial
	// por tailcat necesita este valor exacto para llegar a la app. Viaja en el
	// token firmado; aquÃ­ se persiste para reconexiones estables.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN tailcat_port INTEGER DEFAULT 0`,
	),
	// v29 â€” papelera: un delete del owner no destruye los bytes del
	// colaborador, los aparca 7 dÃ­as en .espejosync/trash. trash_path es
	// absoluto a propÃ³sito: el purge job corre sin conocer la raÃ­z de cada
	// proyecto y sÃ³lo borra rutas que pasan trashPathGuard. remote_project_id
	// es lo que devuelve la raÃ­z local en un restore. Sin backfill: la tabla
	// nace vacÃ­a (D-20), los borrados previos no se reconstructen.
	mig(
		`CREATE TABLE IF NOT EXISTS trash_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			remote_project_id INTEGER NOT NULL DEFAULT 0,
			original_path TEXT NOT NULL,
			trash_path TEXT NOT NULL DEFAULT '',
			original_hash TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			trashed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			restored_at DATETIME,
			purged_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_trash_items_scope ON trash_items(project_id, user_id, trashed_at)`,
		`CREATE INDEX IF NOT EXISTS idx_trash_items_purge ON trash_items(purged_at, trashed_at)`,
	),
	// v30 â€” auditorÃ­a de invitaciones (22-12/R22-06): used_by/used_at
	// registran quÃ© usuario consumiÃ³ la invitaciÃ³n (al aceptarla o
	// rechazarla) y cuÃ¡ndo, cerrando el loop de auditorÃ­a del owner. Sin
	// backfill (D-20): las invitaciones ya usadas quedan con NULL.
	mig(
		`ALTER TABLE project_invites ADD COLUMN used_by INTEGER REFERENCES users(id)`,
		`ALTER TABLE project_invites ADD COLUMN used_at DATETIME`,
	),
	// v31 â€” fuerza de sincronizaciÃ³n (22-13/R22-04): el owner encola una
	// intenciÃ³n de entregar paths NO persistentes a un colaborador. El owner
	// no puede escribir la DB del colaborador, asÃ­ que la intenciÃ³n se drena
	// en el siguiente /api/sync/pull del target (entrega como ops + campo
	// force_push_paths) y se borra. UNIQUE(project_id, user_id) hace que
	// re-encolar al mismo miembro REEMPLACE la intenciÃ³n previa (INSERT OR
	// REPLACE): gana la fuerza mÃ¡s reciente. Sin backfill (D-20): la tabla
	// nace vacÃ­a.
	mig(
		`CREATE TABLE IF NOT EXISTS force_push_intents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			paths_json TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, user_id)
		)`,
	),
	// v32 â€” persistentes SIEMPRE auto-sincronizados (22-14/R22-04): ser
	// persistente implica auto-sync, sin checkbox. SQLite no puede cambiar el
	// DEFAULT de una columna existente, asÃ­ que la tabla se reconstruye con
	// auto_sync INTEGER NOT NULL DEFAULT 1 y todas las filas existentes se
	// rellenan a 1 â€” la semÃ¡ntica previa "persistente sin auto-sync" deja de
	// existir. id se copia explÃ­citamente para no tocar el autoincremento.
	mig(
		`DROP TABLE IF EXISTS persistent_resources_new`,
		`CREATE TABLE persistent_resources_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			resource_path TEXT NOT NULL,
			created_by INTEGER REFERENCES users(id),
			kind TEXT NOT NULL DEFAULT 'persistent',
			auto_sync INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, resource_path)
		)`,
		`INSERT INTO persistent_resources_new (id, project_id, resource_path, created_by, kind, auto_sync, created_at)
			SELECT id, project_id, resource_path, created_by, COALESCE(kind, 'persistent'), 1, created_at
			FROM persistent_resources`,
		`DROP TABLE persistent_resources`,
		`ALTER TABLE persistent_resources_new RENAME TO persistent_resources`,
	),
	// v33 â€” Ã­ndice (user_id, created_at) en activity_log: el hub de
	// conexiones de 22-20 ordena los candidatos conocidos por su Ãºltima
	// actividad con un subquery correlado; sin Ã­ndice cada candidato
	// recorre la tabla entera.
	mig(
		`CREATE INDEX IF NOT EXISTS idx_activity_log_user_created ON activity_log (user_id, created_at)`,
	),
	// v34 â€” ping de propietario a colaboradores (22-23): last_ping_at
	// registra cuÃ¡ndo el owner hizo push/modificÃ³ el proyecto. El
	// colaborador consulta este timestamp vÃ­a /api/projects/ping-status
	// (gate) y /api/sync/ping-status (Basic Auth dual-mount) para saber
	// si hay cambios nuevos y notificar al usuario.
	mig(
		`ALTER TABLE projects ADD COLUMN last_ping_at DATETIME`,
	),
	// v35 â€” base de datos de contactos (22.5-A1): tabla contacts para
	// rastrear personas con las que el usuario local ha colaborado.
	// local_user_id = usuario de esta instancia; remote_user_id = ID del
	// usuario en el servidor del owner (para correlacionar al re-unirse).
	// display_name editable por el usuario; tailcat_addr/last_seen se
	// actualizan en conexiones exitosas.
	mig(
		`CREATE TABLE IF NOT EXISTS contacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			local_user_id INTEGER NOT NULL,
			remote_user_id INTEGER NOT NULL,
			display_name TEXT,
			tailcat_addr TEXT,
			last_seen DATETIME,
			added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(local_user_id, remote_user_id)
		)`,
	),
	// v36 â€” lock until synced (22.5-I1): locked_until_synced flag on
	// remote_projects. When set by owner via POST /api/remote-projects/lock,
	// the collaborator is forced to pull on next sync and the flag auto-clears.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN locked_until_synced INTEGER DEFAULT 0`,
	),
	// v37 — DID-indexed contact identity (22.10-02, D-01/D-02): did column
	// plus index plus the one-way duplicate merge (owner verdict
	// "merge-now (with backup)"). Empty DIDs stay empty and bind
	// opportunistically on the next connection (see BindContactDID) — the
	// migration never blocks on unknowable DIDs. Order inside the step
	// matters: the partial unique index is created AFTER the merge, because
	// pre-merge duplicate (local_user_id, did) rows would violate it.
	func(db *Database) error {
		if err := execM(db,
			`ALTER TABLE contacts ADD COLUMN did TEXT DEFAULT ''`,
			`CREATE INDEX IF NOT EXISTS idx_contacts_did ON contacts(did)`,
		); err != nil {
			return err
		}
		if err := db.MergeDuplicateContactsByDID(); err != nil {
			return err
		}
		return execM(db,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_contacts_local_did ON contacts(local_user_id, did) WHERE did <> ''`,
		)
	},
	// v38 — reachable tunnel address on contacts (22.11-01, D-15, owner
	// verdict "one-way"): server_url plus verified_at columns (TEXT DEFAULT
	// empty; tailcat_addr re-asserted for convergence — v35 already carries
	// it on fresh DBs, execM tolerates the duplicate), a secondary index,
	// then the merge plus the partial unique index AFTER it (v37
	// merge-then-index shape — the re-asserted partial index is a
	// convergence no-op via IF NOT EXISTS). The backfill writes nothing:
	// existing rows keep empty server_url/verified_at (never invented);
	// addresses bind on the next accept, verification only on the first
	// authenticated peer exchange (MarkContactVerified).
	// Deshacer exige migracion inversa.
	func(db *Database) error {
		if err := execM(db,
			`ALTER TABLE contacts ADD COLUMN server_url TEXT DEFAULT ''`,
			`ALTER TABLE contacts ADD COLUMN tailcat_addr TEXT DEFAULT ''`,
			`ALTER TABLE contacts ADD COLUMN verified_at TEXT DEFAULT ''`,
			`CREATE INDEX IF NOT EXISTS idx_contacts_server_url ON contacts(server_url)`,
		); err != nil {
			return err
		}
		if err := db.MergeDuplicateContactsByDID(); err != nil {
			return err
		}
		return execM(db,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_contacts_local_did ON contacts(local_user_id, did) WHERE did <> ''`,
		)
	},
	// v39 — aislamiento de sync por proyecto (22.11-02, D-13/F-04):
	// bridge_state pierde project_id como PRIMARY KEY. Con la PK vieja dos
	// filas remotas del mismo proyecto del propietario (forma
	// bridge-mas-directo en distintos servidores) no podian tener estado
	// propio: el segundo INSERT/upssert pisaba o violaba la fila del primero.
	// La tabla se reconstruye con id surrogate (estilo v32) mas el scope de
	// fila remota: remote_project_id (NULL en filas de propietario) con
	// indice unico. Los lectores/escritores del lado cliente (SyncClient)
	// usan la variante ByRemote; el lado propietario (bridge.go, por
	// project_id local) sigue funcionando sobre las filas NULL.
	// Backfill conservador durante la copia: solo enlaza filas con registro
	// espejo real (local_project_id != 0) cuando existe EXACTAMENTE una fila
	// remota puente con el mismo project_id; el resto queda NULL y los
	// bucles crean su fila remota al primer tick (la huesped huerfana es
	// inocua: ningun lector del lado cliente la usa ya).
	// Deshacer exige migracion inversa (D-13 costly).
	func(db *Database) error {
		if err := execM(db,
			`DROP TABLE IF EXISTS bridge_state_new`,
			`CREATE TABLE bridge_state_new (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
				bridge_instance_id TEXT NOT NULL,
				last_owner_manifest TEXT DEFAULT '{}',
				last_bridge_manifest TEXT DEFAULT '{}',
				local_project_id INTEGER DEFAULT 0,
				remote_project_id INTEGER REFERENCES remote_projects(id) ON DELETE CASCADE,
				last_sync_at DATETIME
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_bridge_state_remote ON bridge_state_new(remote_project_id)`,
		); err != nil {
			return err
		}
		if _, err := db.conn.Exec(
			`INSERT INTO bridge_state_new (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
			SELECT b.project_id, b.bridge_instance_id, b.last_owner_manifest, b.last_bridge_manifest,
				COALESCE(b.local_project_id, 0),
				CASE WHEN COALESCE(b.local_project_id, 0) != 0
				          AND (SELECT COUNT(*) FROM remote_projects r2
				               WHERE r2.project_id = b.project_id AND r2.is_bridge = 1) = 1
				     THEN (SELECT r.id FROM remote_projects r
				           WHERE r.project_id = b.project_id AND r.is_bridge = 1
				           ORDER BY r.id LIMIT 1)
				     ELSE NULL END,
				b.last_sync_at
			FROM bridge_state b`,
		); err != nil {
			return err
		}
		return execM(db,
			`DROP TABLE bridge_state`,
			`ALTER TABLE bridge_state_new RENAME TO bridge_state`,
		)
	},
	// v40 — owner-side D-14 lock (BL-01, 22.12 review): locked_until_synced
	// on projects. The v36 remote_projects flag is unwritable on the owner
	// (the owner keeps no remote_projects row for its own projects), so the
	// lock gate read/wrote a table that is always empty where it runs.
	// SetProjectLock/IsProjectLocked target this column; the legacy
	// remote_projects write stays as a best-effort no-op for single-DB
	// deployments. Deshacer exige migracion inversa.
	mig(
		`ALTER TABLE projects ADD COLUMN locked_until_synced INTEGER DEFAULT 0`,
	),
	// v41 — admin delegado de servidor (fase 23, D-23-34): flag sobre users.
	mig(
		`ALTER TABLE users ADD COLUMN server_admin INTEGER DEFAULT 0`,
	),
	// v42 — tailcat address y puerto en incoming_shares para fallback
	// de túnel al aceptar invitación. El owner envía su tc_addr/tc_port
	// en el payload de la invitación; el joiner debe guardarlos para
	// construir la URL de fallback correcta (del owner, no del joiner).
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN tc_addr TEXT DEFAULT ''`,
		`ALTER TABLE incoming_shares ADD COLUMN tc_port INTEGER DEFAULT 0`,
	),
	// v43 — control plane async (fase 23.6): registro de miembros por proyecto
	// alojado + inbox persistente de cambios/comandos con retry/backoff/TTL/
	// dead-letter. La tabla project_members existente es para proyectos LOCALES
	// (user_id); la nueva es para proyectos REMOTOS alojados en el servidor
	// (contact_id + did). Migración one-shot: poblar remote_project_members
	// desde los remote_projects ya alojados, derivando el DID del owner.
	mig(
		`CREATE TABLE IF NOT EXISTS remote_project_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			contact_id INTEGER,
			did TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'collaborator',
			status TEXT NOT NULL DEFAULT 'approved',
			verified_at DATETIME,
			last_seen_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, did)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpm_project ON remote_project_members(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rpm_did ON remote_project_members(did)`,
		`CREATE TABLE IF NOT EXISTS pending_inbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL DEFAULT 0,
			member_did TEXT NOT NULL,
			kind TEXT NOT NULL,
			payload TEXT NOT NULL DEFAULT '{}',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			delivered_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_pi_status_retry ON pending_inbox(status, next_retry_at)`,
		`CREATE INDEX IF NOT EXISTS idx_pi_project ON pending_inbox(project_id)`,
		// backfill: un miembro por remote_project ya alojado. El DID del owner
		// no es derivable de remote_projects (sin FK a contacts), asi que se
		// inserta como placeholder vacio y se enlaza oportunamente en el
		// proximo intercambio de contacto (patron v37: "Empty DIDs stay empty
		// and bind opportunistically"). Idempotente por UNIQUE(project_id,did)
		// — pero did='' colisionaria entre proyectos distintos, asi que el
		// UNIQUE permite (project_id, '') una sola vez por proyecto.
		`INSERT OR IGNORE INTO remote_project_members (project_id, contact_id, did, role, status, verified_at, created_at)
		 SELECT rp.id, NULL, '', 'owner', 'approved', NULL, CURRENT_TIMESTAMP
		 FROM remote_projects rp
		 WHERE rp.revoked_at IS NULL`,
	),
	// v44 — parking: una cola única para cambios que esperan decisión o
	// entrega. Primer writer migrado: pending_inbox. Las nuevas escrituras van
	// a parking; pending_inbox se conserva como legado para rollback.
	mig(
		`CREATE TABLE IF NOT EXISTS parking (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL DEFAULT 0,
			source TEXT NOT NULL DEFAULT 'pending_inbox',
			direction TEXT NOT NULL DEFAULT 'to_authority',
			kind TEXT NOT NULL DEFAULT 'change_delta',
			state TEXT NOT NULL DEFAULT 'parked',
			raw_status TEXT NOT NULL DEFAULT 'queued',
			recipient TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '{}',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			delivered_at DATETIME,
			legacy_source TEXT NOT NULL DEFAULT '',
			legacy_id INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_state_retry ON parking(state, next_retry_at)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_project ON parking(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_source ON parking(source, project_id)`,
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
		 SELECT project_id, 'pending_inbox', 'to_authority', kind,
		        CASE status WHEN 'queued' THEN 'parked' WHEN 'delivered' THEN 'delivered' WHEN 'dead' THEN 'rejected' WHEN 'expired' THEN 'expired' ELSE 'parked' END,
		        status, 'owner', member_did, payload, attempts, next_retry_at, expires_at, delivered_at, 'pending_inbox', id, created_at, COALESCE(delivered_at, created_at)
		 FROM pending_inbox`,
	),
	// v45 — parking: segundo writer, bridge_queues. La tabla antigua queda como
	// legado; las nuevas escrituras van a parking con source='bridge_queues'.
	mig(
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
		 SELECT project_id, 'bridge_queues',
		        CASE direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END,
		        'change',
		        CASE status WHEN 'queued' THEN 'parked' WHEN 'forwarded' THEN 'delivered' WHEN 'acked' THEN 'applied' WHEN 'failed' THEN 'rejected' ELSE 'parked' END,
		        status, target_instance_id, source_instance_id, payload, attempts,
		        COALESCE(forwarded_at, created_at), datetime(COALESCE(forwarded_at, created_at), '+30 days'), forwarded_at,
		        'bridge_queues', id, created_at, COALESCE(forwarded_at, created_at)
		 FROM bridge_queues`,
	),
	// v46 — parking: tercer writer, pending_changes (la cola de revisión del
	// propietario). parking gana las columnas específicas de revisión; la tabla
	// pending_changes se conserva como legado para rollback.
	mig(
		`ALTER TABLE parking ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN action TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN source_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN target_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN details TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN reviewed_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN reviewed_by INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN applied_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN auto_revert_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN snapshot_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN source_instance TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN instance_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`,
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path, details, reviewed_at, reviewed_by, applied_at, auto_revert_at, snapshot_path, source_instance, instance_name, content_hash)
		 SELECT project_id, 'pending_changes', 'to_authority', action,
		        CASE status WHEN 'pending' THEN 'parked' WHEN 'applied' THEN 'applied' WHEN 'accepted' THEN 'applied' WHEN 'rejected' THEN 'rejected' WHEN 'reverted' THEN 'expired' ELSE 'parked' END,
		        status, 'authority', source_instance, target_path, '{}', 0, created_at, datetime(created_at, '+30 days'), 'pending_changes', id, created_at, COALESCE(applied_at, reviewed_at, created_at),
		        user_id, action, source_path, target_path, details, reviewed_at, reviewed_by, applied_at, auto_revert_at, snapshot_path, source_instance, source_instance_name, content_hash
		 FROM pending_changes`,
	),
	// v47 — parking: cuarto writer, incoming_changes (la cola del colaborador).
	// parking gana remote_project_id y la huella del owner (size/mtime/hash).
	mig(
		`ALTER TABLE parking ADD COLUMN remote_project_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN size INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN mtime INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN hash TEXT NOT NULL DEFAULT ''`,
		`INSERT OR IGNORE INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		 SELECT 0, remote_project_id, 'incoming_changes', 'to_collaborator', action, action,
		        CASE status WHEN 'pending' THEN 'delivered' WHEN 'downloading' THEN 'delivered' WHEN 'accepted' THEN 'applied' WHEN 'superseded' THEN 'applied' WHEN 'rejected' THEN 'rejected' ELSE 'delivered' END,
		        status, 'collaborator', 'owner', path, target_path, '{}', 0, received_at, datetime(received_at, '+30 days'), 'incoming_changes', id, received_at, COALESCE(received_at, CURRENT_TIMESTAMP),
		        COALESCE(size, 0), COALESCE(mtime, 0), COALESCE(hash, '')
		 FROM incoming_changes`,
	),
	// v48 — contacto unilateral: el DID del solicitante viaja con la share
	// para que el servidor pueda crear el contacto localmente sin llamarle
	// de vuelta (varias personas pueden añadirse al mismo servidor).
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN from_did TEXT NOT NULL DEFAULT ''`,
	),
	// v49 — handshake de contacto completo: la fila deja de ser solo
	// "solicitud recibida". direction distingue la solicitud que envío (out) de
	// la que recibo (in); to_did fija a quién se la envié para que la respuesta
	// solo pueda cerrar esa fila; local_user_id recuerda en qué agenda caerá el
	// contacto al aceptar. Los dos índices son las dos consultas del flujo:
	// buscar por token (respuesta del peer) y listar pendientes por dirección.
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN direction TEXT NOT NULL DEFAULT 'in'`,
		`ALTER TABLE incoming_shares ADD COLUMN to_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE incoming_shares ADD COLUMN local_user_id INTEGER NOT NULL DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_shares_token ON incoming_shares(token)`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_shares_direction_status ON incoming_shares(direction, status)`,
	),
	// v50 — tipo de contacto: 'user' (persona) o 'server' (nodo custodio). El
	// servidor no es un miembro: la UI no le ofrece "Invitar" y el servidor
	// lista a los usuarios que aceptó como conexiones que puede eliminar. Las
	// filas existentes son personas, así que el DEFAULT no inventa nada.
	mig(
		`ALTER TABLE contacts ADD COLUMN kind TEXT NOT NULL DEFAULT 'user'`,
	),
	// v51 — parking: limpieza retroactiva de filas resueltas pre-fix. Borra
	// filas resueltas (applied/rejected/expired) dejadas por decisiones
	// anteriores al delete-on-decision (planes 23.13-01/02) sin tocar filas en
	// tránsito ('parked'/'delivered'). Idempotente: segunda corrida borra 0.
	func(db *Database) error {
		n, err := db.DeleteResolvedParkingRows()
		if err != nil {
			return fmt.Errorf("v51 delete resolved parking rows: %w", err)
		}
		slog.Info("v51 parking cleanup", "resolved_rows_deleted", n)
		return nil
	},
	// v52 — Parking 2.0: normaliza timestamps de parking a UTC (strftime) para
	// que las comparaciones de tiempo sean consistentes entre formatos mezclados
	// (RFC3339 vs 'YYYY-MM-DD HH:MM:SS'). Idempotente. Agrega discriminador
	// origin_local a pending_inbox (default 1 = local).
	mig(
		`UPDATE parking SET expires_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', expires_at), expires_at)`,
		`UPDATE parking SET next_retry_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', next_retry_at), next_retry_at)`,
		`UPDATE parking SET delivered_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', delivered_at), delivered_at)`,
		`ALTER TABLE pending_inbox ADD COLUMN origin_local INTEGER NOT NULL DEFAULT 1`,
	),
	// v53 — Parking 2.0: agrega origin_local a parking (default 1 = fila
	// saliente local) para que los selectores de reintento (GetDue*) puedan
	// discriminar filas que esta instancia debe reintentar. Las filas recibidas
	// de un peer (origin_local=0) solo se muestran y expiran, nunca se
	// reintentan localmente.
	mig(
		`ALTER TABLE parking ADD COLUMN origin_local INTEGER NOT NULL DEFAULT 1`,
	),
	// v54 - Parking 2.0: backfill origin_local=0 for rows this instance
	// received (project_id references a locally-owned project). Outgoing
	// shipments keep origin_local=1.
	mig(
		`UPDATE parking SET origin_local = 0
		 WHERE source = 'pending_inbox' AND project_id > 0
		   AND project_id IN (SELECT id FROM projects)`,
	),
	// v55 — owner_push marker identity: unique per project+member, not global.
	// The old index on (legacy_source, legacy_id) conflicts when the same member
	// is in multiple projects. Replace with (legacy_source, project_id, legacy_id).
	mig(
		`DROP INDEX IF EXISTS idx_parking_legacy`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_parking_legacy ON parking(legacy_source, project_id, legacy_id) WHERE legacy_source <> ''`,
	),
	// v56 — Parking 2.0 collaborator pipeline: add forwarded_change_id to
	// parking for correlating bridge_queues with owner's pending_changes.
	// Index for efficient lookups by path during forward loop correlation.
	mig(
		`ALTER TABLE parking ADD COLUMN forwarded_change_id INTEGER`,
		`CREATE INDEX IF NOT EXISTS idx_parking_forwarded_change ON parking(forwarded_change_id)`,
	),
	// v57 — Unified parking queue: fixed project+DID addressing plus origin,
	// destination and physical actor; transactional backfill of in-transit
	// legacy rows and DROP of the four legacy tables in the same step.
	migrateV57,
	// v58 — 23.18: the authority-signed invitation token is the read-only
	// credential. Store it on the collaborator's existing remote_projects row
	// so read calls can present it as a bearer token; no new table or second
	// credential (INV-10/16). migrate() sets user_version = len(migrations).
	mig(`ALTER TABLE remote_projects ADD COLUMN invite_token TEXT NOT NULL DEFAULT ''`),
	// v59 — 23.19-03: persistent per-extension rules for a project (D-07/D-08).
	// Rules live in the Proyecto surface, never in a feature settings system
	// (INV-15/DELETE.md). One rule per extension per project; migrate() sets
	// user_version = len(migrations).
	mig(
		`CREATE TABLE IF NOT EXISTS project_extension_rules (
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			ext TEXT NOT NULL,
			rule TEXT NOT NULL CHECK (rule IN ('include','exclude','persistent')),
			PRIMARY KEY (project_id, ext)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_extension_rules_project ON project_extension_rules(project_id)`,
	),
	// v60 — 24.3-02 (C-07/D-24.3-01): internal anti-replay table for the
	// signed share-incoming payload. A (nonce, from_did) pair is single-use;
	// rows carry a TTL (expires_at, unix seconds) and are purged once expired.
	// No new credential: replay protection sits beside, not instead of, the
	// Ed25519 signature; migrate() sets user_version = len(migrations).
	mig(
		`CREATE TABLE IF NOT EXISTS share_nonce (
			nonce TEXT NOT NULL,
			from_did TEXT NOT NULL,
			seen_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			PRIMARY KEY (nonce, from_did)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_share_nonce_expires ON share_nonce(expires_at)`,
	),
	// v61 — 24.3-05 (C-05/D-24.3-04): staged_key único por cambio. La ruta de staging
	// depende de esta clave, no solo de usuario+ruta; filas antiguas sin clave se leen
	// por respaldo de lectura. Append-only: no edita pasos anteriores.
	mig(
		`ALTER TABLE parking ADD COLUMN staged_key TEXT NOT NULL DEFAULT ''`,
	),
	// v62 — 24.6: real-author attribution + honest single-use token trace.
	// `author_did` on parking carries the real collaborator DID, never the
	// transport credential. `invite_token_redemption` stores only a SHA-256
	// fingerprint of the token — never the secret — keyed by outcome
	// ('consumido' / 'rechazado_ya_usado'). Append-only; no old step is edited.
	mig(
		`CREATE TABLE IF NOT EXISTS invite_token_redemption (
			token_fp TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			consumer_did TEXT NOT NULL,
			outcome TEXT NOT NULL CHECK (outcome IN ('consumido','rechazado_ya_usado')),
			consumed_at DATETIME NOT NULL,
			PRIMARY KEY (token_fp, outcome)
		)`,
		`ALTER TABLE parking ADD COLUMN author_did TEXT NOT NULL DEFAULT ''`,
	),
}

// mig converts a list of SQL statements into a versioned migration step.
func mig(stmts ...string) func(*Database) error {
	return func(db *Database) error { return execM(db, stmts...) }
}

// execM runs migration statements. "duplicate column"/"already exists"
// errors are tolerated so databases created before versioning converge with
// fresh ones; any other error aborts startup (the old code silently
// swallowed every error).
func execM(db *Database, stmts ...string) error {
	for _, s := range stmts {
		if _, err := db.conn.Exec(s); err != nil {
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists") || strings.Contains(msg, "no such table") {
				continue
			}
			return fmt.Errorf("migration statement failed: %w", err)
		}
	}
	return nil
}

// migrateV57 is the unified-queue migration step. It adds the address columns,
// backfills ONLY in-transit legacy rows into parking, verifies the migrated
// count, and drops the four legacy tables inside ONE transaction (D-20/D-21,
// Open Q8). execM tolerates "duplicate column"; the row count and sqlite_master
// checks are what actually prove the step succeeded (Pitfall 6).
func migrateV57(db *Database) error {
	if err := execM(db,
		`ALTER TABLE parking ADD COLUMN dest_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN origin_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN actor TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN ack_at DATETIME`,
		`CREATE INDEX IF NOT EXISTS idx_parking_dest ON parking(project_id, dest_did)`,
	); err != nil {
		return err
	}

	inTransit := map[string]string{
		"pending_inbox":    "status IN ('queued','delivered')",
		"bridge_queues":    "status IN ('queued','forwarded')",
		"pending_changes":  "status IN ('pending')",
		"incoming_changes": "status IN ('pending','downloading')",
	}
	// Only tables that exist are migrated/dropped. A retry after a partially
	// applied step sees fewer tables and is still safe.
	var present []string
	for _, table := range []string{"pending_inbox", "bridge_queues", "pending_changes", "incoming_changes"} {
		var name string
		err := db.conn.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		present = append(present, table)
	}
	if len(present) == 0 {
		return nil
	}

	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// Count the rows that must survive the migration, before touching anything.
	expected := 0
	for _, table := range present {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE ` + inTransit[table]).Scan(&n); err != nil {
			return err
		}
		expected += n
	}

	// Fill address fields on rows already copied by v44-v47, then insert the
	// ones added after those migrations. INSERT OR IGNORE respects the unique
	// (legacy_source, project_id, legacy_id) index from v55.
	for _, stmt := range v57BackfillStatements(present) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("v57 backfill: %w", err)
		}
	}

	migrated := 0
	for _, table := range present {
		var n int
		query := `SELECT COUNT(*) FROM parking p WHERE p.legacy_source = ?
		          AND p.legacy_id IN (SELECT id FROM ` + table + ` WHERE ` + inTransit[table] + `)`
		if err := tx.QueryRow(query, table).Scan(&n); err != nil {
			return err
		}
		migrated += n
	}
	if migrated != expected {
		return fmt.Errorf("v57 backfill count mismatch: expected %d, migrated %d", expected, migrated)
	}

	for _, table := range present {
		if _, err := tx.Exec(`DROP TABLE ` + table); err != nil {
			return fmt.Errorf("v57 drop %s: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// v57BackfillStatements returns the per-table UPDATE + INSERT statements that
// map legacy status values to the in-transit states parked/delivered and fill
// dest_did, origin_did and actor. Resolved legacy states are never selected.
func v57BackfillStatements(present []string) []string {
	all := map[string][]string{
		"pending_inbox": {
			`UPDATE parking SET
			   state = CASE pi.status WHEN 'queued' THEN 'parked' WHEN 'delivered' THEN 'delivered' ELSE state END,
			   raw_status = pi.status, recipient = 'owner', origin = pi.member_did,
			   dest_did = 'owner', origin_did = pi.member_did, actor = 'pending_inbox',
			   delivered_at = COALESCE(parking.delivered_at, pi.delivered_at), updated_at = CURRENT_TIMESTAMP
			 FROM pending_inbox pi
			 WHERE parking.legacy_source = 'pending_inbox' AND parking.legacy_id = pi.id
			   AND pi.status IN ('queued','delivered')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
			 SELECT project_id, 'pending_inbox', 'to_authority', kind,
			   CASE status WHEN 'queued' THEN 'parked' ELSE 'delivered' END,
			   status, 'owner', member_did, 'owner', member_did, 'pending_inbox',
			   payload, attempts, next_retry_at, expires_at, delivered_at, 'pending_inbox', id, created_at, COALESCE(delivered_at, created_at)
			 FROM pending_inbox WHERE status IN ('queued','delivered')`,
		},
		"bridge_queues": {
			`UPDATE parking SET
			   state = CASE bq.status WHEN 'queued' THEN 'parked' WHEN 'forwarded' THEN 'delivered' ELSE state END,
			   raw_status = bq.status,
			   direction = CASE bq.direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END,
			   recipient = bq.target_instance_id, origin = bq.source_instance_id,
			   dest_did = bq.target_instance_id, origin_did = bq.source_instance_id, actor = 'bridge_queues',
			   delivered_at = COALESCE(delivered_at, bq.forwarded_at), updated_at = CURRENT_TIMESTAMP
			 FROM bridge_queues bq
			 WHERE parking.legacy_source = 'bridge_queues' AND parking.legacy_id = bq.id
			   AND bq.status IN ('queued','forwarded')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
			 SELECT project_id, 'bridge_queues',
			   CASE direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END, 'change',
			   CASE status WHEN 'queued' THEN 'parked' ELSE 'delivered' END,
			   status, target_instance_id, source_instance_id, target_instance_id, source_instance_id, 'bridge_queues',
			   payload, attempts, COALESCE(forwarded_at, created_at), datetime(COALESCE(forwarded_at, created_at), '+30 days'), forwarded_at,
			   'bridge_queues', id, created_at, COALESCE(forwarded_at, created_at)
			 FROM bridge_queues WHERE status IN ('queued','forwarded')`,
		},
		"pending_changes": {
			`UPDATE parking SET
			   state = 'parked', raw_status = pc.status, recipient = 'authority', origin = pc.source_instance,
			   dest_did = 'authority', origin_did = COALESCE(NULLIF(pc.source_instance, ''), 'owner'),
			   actor = 'pending_changes', updated_at = CURRENT_TIMESTAMP
			 FROM pending_changes pc
			 WHERE parking.legacy_source = 'pending_changes' AND parking.legacy_id = pc.id
			   AND pc.status IN ('pending')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path, details, source_instance, content_hash)
			 SELECT project_id, 'pending_changes', 'to_authority', action, 'parked', status, 'authority', source_instance,
			   'authority', COALESCE(NULLIF(source_instance, ''), 'owner'), 'pending_changes',
			   target_path, '{}', 0, created_at, datetime(created_at, '+30 days'), 'pending_changes', id, created_at, COALESCE(applied_at, reviewed_at, created_at),
			   user_id, action, source_path, target_path, details, source_instance, content_hash
			 FROM pending_changes WHERE status IN ('pending')`,
		},
		"incoming_changes": {
			`UPDATE parking SET
			   state = 'delivered', raw_status = ic.status, recipient = 'collaborator', origin = 'owner',
			   dest_did = 'collaborator', origin_did = 'owner', actor = 'incoming_changes', updated_at = CURRENT_TIMESTAMP
			 FROM incoming_changes ic
			 WHERE parking.legacy_source = 'incoming_changes' AND parking.legacy_id = ic.id
			   AND ic.status IN ('pending','downloading')`,
			`INSERT OR IGNORE INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, dest_did, origin_did, actor, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
			 SELECT 0, remote_project_id, 'incoming_changes', 'to_collaborator', action, action, 'delivered', status, 'collaborator', 'owner',
			   'collaborator', 'owner', 'incoming_changes', path, target_path, '{}', 0, received_at, datetime(received_at, '+30 days'),
			   'incoming_changes', id, received_at, COALESCE(received_at, CURRENT_TIMESTAMP),
			   COALESCE(size, 0), COALESCE(mtime, 0), COALESCE(hash, '')
			 FROM incoming_changes WHERE status IN ('pending','downloading')`,
		},
	}
	var out []string
	for _, table := range present {
		out = append(out, all[table]...)
	}
	return out
}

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

// ValidateUsernameForTest exposes validateUsername for testing.
func ValidateUsernameForTest(username string) error {
	return validateUsername(username)
}

// ValidateDisplayNameForTest exposes validateDisplayName for testing.
func ValidateDisplayNameForTest(name string) error {
	return validateDisplayName(name)
}

func (db *Database) GetSetting(key string) (string, error) {
	var value string
	err := db.conn.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return "", err
	}
	return value, nil
}

func (db *Database) SetSetting(key, value string) error {
	_, err := db.conn.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// GetSettingTx reads a settings key inside an open transaction.
func (db *Database) GetSettingTx(tx *sql.Tx, key string) (string, error) {
	var value string
	err := tx.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return "", err
	}
	return value, nil
}

// SetSettingTx writes a settings key inside an open transaction.
func (db *Database) SetSettingTx(tx *sql.Tx, key, value string) error {
	_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// HostedProjectOwnerDIDKey is the settings key that binds a hosted project to
// the DID of the authority that created it. The hub writes this at join/accept
// time and reads it when verifying an owner delegation, so a token's self-issued
// `iss` can never stand in for the project's real owner (CR-01). A keyed settings
// row needs no migration: the settings table already exists since v2.
func HostedProjectOwnerDIDKey(projectID int64) string {
	return "hosted_owner_did:" + strconv.FormatInt(projectID, 10)
}

// SetHostedProjectOwnerDID records the trusted owner DID for a hosted project.
// Empty DIDs are refused so an unverified identity is never bound.
func (db *Database) SetHostedProjectOwnerDID(projectID int64, ownerDID string) error {
	ownerDID = strings.TrimSpace(ownerDID)
	if projectID <= 0 || ownerDID == "" {
		return fmt.Errorf("invalid hosted project owner binding")
	}
	return db.SetSetting(HostedProjectOwnerDIDKey(projectID), ownerDID)
}

// GetHostedProjectOwnerDID returns the owner DID recorded at join/accept time.
// An empty result means no authority is bound and callers MUST fail closed.
func (db *Database) GetHostedProjectOwnerDID(projectID int64) (string, error) {
	if projectID <= 0 {
		return "", fmt.Errorf("invalid project id")
	}
	did, settingErr := db.GetSetting(HostedProjectOwnerDIDKey(projectID))
	if settingErr == nil && strings.TrimSpace(did) != "" {
		return did, nil
	}
	// Hosting rows created before the binding was written (or whose accept
	// response carried no owner DID) still have the SAME trusted source: the
	// approved owner member row written by the join/accept handshake. Fall
	// back to it read-only so a self-verifiable invite token can be
	// corroborated without hand-seeding a setting or mutating the database.
	var memberDID string
	err := db.QueryRow(`SELECT did FROM remote_project_members
		WHERE project_id = ? AND role = 'owner' AND status = 'approved'
		  AND did IS NOT NULL AND did != ''
		ORDER BY created_at LIMIT 1`, projectID).Scan(&memberDID)
	if err == nil && strings.TrimSpace(memberDID) != "" {
		return memberDID, nil
	}
	if settingErr != nil {
		return "", fmt.Errorf("no owner binding for hosted project %d: %w", projectID, settingErr)
	}
	return "", fmt.Errorf("no owner binding for hosted project %d", projectID)
}

// Query exposes the underlying connection for read-only queries used by
// cross-package services (e.g. DB integrity check in internal/server).
func (db *Database) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return db.conn.Query(query, args...)
}

// QueryRow exposes the underlying connection for single-row reads.
func (db *Database) QueryRow(query string, args ...interface{}) *sql.Row {
	return db.conn.QueryRow(query, args...)
}

// Exec executes a query without returning rows. Exposed for cross-package use.
func (db *Database) Exec(query string, args ...interface{}) (sql.Result, error) {
	return db.conn.Exec(query, args...)
}

func (db *Database) GetMasterPassword() (string, error) {
	val, err := db.GetSetting("master_password_hash")
	if err != nil {
		return "", err
	}
	return val, nil
}

func (db *Database) SetMasterPassword(password string) error {
	return db.WithTx(func(tx *sql.Tx) error {
		return db.SetMasterPasswordTx(tx, password)
	})
}

// SetMasterPasswordTx hashes and stores the master password inside an open
// transaction so it can share one atomic unit with other writes (e.g. operator
// creation at initial setup).
func (db *Database) SetMasterPasswordTx(tx *sql.Tx, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return db.SetSettingTx(tx, "master_password_hash", string(hash))
}

func (db *Database) GetOperatorUserID() (int64, error) {
	val, err := db.GetSetting("operator_user_id")
	if err != nil {
		return 0, err
	}
	var id int64
	_, err = fmt.Sscanf(val, "%d", &id)
	return id, err
}

// IsServerAdmin reports whether userID is a server admin. The operator
// (settings.operator_user_id) is implicitly an admin; otherwise the
// users.server_admin column decides.
func (db *Database) IsServerAdmin(userID int64) bool {
	if opID, err := db.GetOperatorUserID(); err == nil && opID != 0 && opID == userID {
		return true
	}
	var v int
	if err := db.conn.QueryRow(`SELECT COALESCE(server_admin,0) FROM users WHERE id = ?`, userID).Scan(&v); err != nil {
		return false
	}
	return v == 1
}

// GrantServerAdmin grants server_admin to targetID. Only the operator may
// call this; returns a "forbidden" error otherwise.
func (db *Database) GrantServerAdmin(operatorID, targetID int64) error {
	op, err := db.GetOperatorUserID()
	if err != nil || op != operatorID || op == 0 {
		return fmt.Errorf("forbidden")
	}
	_, err = db.conn.Exec(`UPDATE users SET server_admin = 1 WHERE id = ?`, targetID)
	return err
}

// RevokeServerAdmin revokes server_admin from targetID. Only the operator may
// call this; the operator cannot revoke themselves.
func (db *Database) RevokeServerAdmin(operatorID, targetID int64) error {
	op, err := db.GetOperatorUserID()
	if err != nil || op != operatorID || op == 0 {
		return fmt.Errorf("forbidden")
	}
	if targetID == op {
		return fmt.Errorf("cannot revoke operator")
	}
	_, err = db.conn.Exec(`UPDATE users SET server_admin = 0 WHERE id = ?`, targetID)
	return err
}

func (db *Database) UpdateUsername(id int64, username string) error {
	// Deprecated: use UpdateDisplayName for profile changes; username is immutable
	_, err := db.conn.Exec(`UPDATE users SET username = ? WHERE id = ?`, username, id)
	return err
}

// UpdateDisplayName updates the user's display name (mutable visible name).
// Username remains immutable (used for login, WebDAV root, sync keys).
func (db *Database) UpdateDisplayName(id int64, displayName string) error {
	if err := validateDisplayName(displayName); err != nil {
		return err
	}
	result, err := db.conn.Exec(`UPDATE users SET display_name = ? WHERE id = ?`, displayName, id)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// ErrInvalidUsername is returned when a username doesn't match the required pattern.
var ErrInvalidUsername = fmt.Errorf("invalid username: must match ^[a-zA-Z0-9_-]{1,32}$")

// ErrInvalidDisplayName is returned when a display name doesn't meet requirements.
var ErrInvalidDisplayName = fmt.Errorf("invalid display name: must be 1-64 chars, no path separators or control chars")

// ErrNotProjectOwner is returned when the user is not the project owner.
var ErrNotProjectOwner = fmt.Errorf("user is not the project owner")

// ErrNotCollaborator is returned when the user is not a collaborator with rw access.
var ErrNotCollaborator = fmt.Errorf("user is not a collaborator with read-write access")

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)

// validateUsername checks that the username matches the required pattern.
func validateUsername(username string) error {
	if !usernamePattern.MatchString(username) {
		return ErrInvalidUsername
	}
	return nil
}

// validateDisplayName checks that the display name meets requirements:
// trimmed, non-empty, max 64 runes, no path separators (/ \ \x00), no control chars.
func validateDisplayName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return ErrInvalidDisplayName
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return ErrInvalidDisplayName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return ErrInvalidDisplayName
		}
	}
	return nil
}

func (db *Database) CheckMasterPassword(password string) bool {
	val, err := db.GetMasterPassword()
	if err != nil {
		return false
	}
	err = bcrypt.CompareHashAndPassword([]byte(val), []byte(password))
	return err == nil
}

func (db *Database) GetSecret(key string) ([]byte, error) {
	val, err := db.GetSetting(key)
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(val)
}

func (db *Database) SetSecret(key string, secret []byte) error {
	return db.SetSetting(key, base64.StdEncoding.EncodeToString(secret))
}

// GetOrCreateInstanceID returns the persistent identity of this instance,
// generating and storing one the first time it's requested.
func (db *Database) GetOrCreateInstanceID() (string, error) {
	if v, err := db.GetSetting("instance_id"); err == nil && v != "" {
		return v, nil
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	if err := db.SetSetting("instance_id", id); err != nil {
		return "", err
	}
	return id, nil
}

func (db *Database) GetInstanceName() string {
	if v, err := db.GetSetting("instance_name"); err == nil && v != "" {
		return v
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "EspejoSync"
}

func (db *Database) SetInstanceName(name string) error {
	return db.SetSetting("instance_name", name)
}

// GetReviewRevertHours returns how long a reviewed change stays revertible
// before being auto-reverted (default 24h).
func (db *Database) GetReviewRevertHours() int {
	v, err := db.GetSetting("review_revert_hours")
	if err != nil {
		return 24
	}
	n, perr := strconv.Atoi(strings.TrimSpace(v))
	if perr != nil || n <= 0 {
		return 24
	}
	return n
}

func (db *Database) SetReviewRevertHours(h int) error {
	if h <= 0 {
		h = 24
	}
	return db.SetSetting("review_revert_hours", strconv.Itoa(h))
}

// DefaultFingerprintCategory returns the default category for unknown extensions.
func (db *Database) GetDefaultFingerprintCategory() string {
	v, err := db.GetSetting("default_fingerprint_category")
	if err != nil || v == "" {
		return "proyecto" // conservative default
	}
	return v
}

func (db *Database) SetDefaultFingerprintCategory(cat string) error {
	if cat != "proyecto" && cat != "recurso" {
		cat = "proyecto"
	}
	return db.SetSetting("default_fingerprint_category", cat)
}

// ConflictDiffMaxBytes returns the max file size for textual diff (default 1 MB).
func (db *Database) GetConflictDiffMaxBytes() int64 {
	v, err := db.GetSetting("conflict_diff_max_bytes")
	if err != nil {
		return 1048576 // 1 MB
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	if n <= 0 {
		return 1048576
	}
	return n
}

func (db *Database) SetConflictDiffMaxBytes(bytes int64) error {
	if bytes <= 0 {
		bytes = 1048576
	}
	return db.SetSetting("conflict_diff_max_bytes", strconv.FormatInt(bytes, 10))
}

// Backup retention settings
func (db *Database) GetBackupMaxAgeDays() int {
	v, err := db.GetSetting("backup_max_age_days")
	if err != nil {
		return 30
	}
	n, _ := strconv.Atoi(v)
	if n <= 0 {
		return 30
	}
	return n
}

func (db *Database) SetBackupMaxAgeDays(days int) error {
	if days <= 0 {
		days = 30
	}
	return db.SetSetting("backup_max_age_days", strconv.Itoa(days))
}

func (db *Database) GetBackupMaxPerPath() int {
	v, err := db.GetSetting("backup_max_per_path")
	if err != nil {
		return 10
	}
	n, _ := strconv.Atoi(v)
	if n <= 0 {
		return 10
	}
	return n
}

func (db *Database) SetBackupMaxPerPath(n int) error {
	if n <= 0 {
		n = 10
	}
	return db.SetSetting("backup_max_per_path", strconv.Itoa(n))
}

// --- Incoming LAN shares ---

func (db *Database) CreateIncomingShare(token, fromName, fromURL string, projectID int64, projectName, folderPath, access string, expiresAt time.Time, tcAddr string, tcPort int, fromDID ...string) (*IncomingShare, error) {
	did := ""
	if len(fromDID) > 0 {
		did = fromDID[0]
	}
	result, err := db.conn.Exec(
		`INSERT INTO incoming_shares (token, from_name, from_url, project_id, project_name, folder_path, access, expires_at, tc_addr, tc_port, from_did, direction)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'in')`,
		token, fromName, fromURL, projectID, projectName, folderPath, access, expiresAt, tcAddr, tcPort, did,
	)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &IncomingShare{
		ID:          id,
		Token:       token,
		FromName:    fromName,
		FromURL:     fromURL,
		FromDID:     did,
		ProjectID:   projectID,
		ProjectName: projectName,
		FolderPath:  folderPath,
		Access:      access,
		ExpiresAt:   expiresAt,
		Status:      "pending",
		TcAddr:      tcAddr,
		TcPort:      tcPort,
		Direction:   ShareDirectionIn,
	}, nil
}

// CreateOutgoingContactRequest records a contact request this node sent and is
// waiting to see accepted. The token is the capability the peer presents when
// it answers; toDID pins the peer identity so a leaked token cannot bind this
// row to a different person. The row lives in incoming_shares so the existing
// poll, status vocabulary and cleanup keep working (no second queue).
func (db *Database) CreateOutgoingContactRequest(localUserID int64, token, fromDID, toDID, fromName, fromURL, tcAddr string, tcPort int, expiresAt time.Time) (*IncomingShare, error) {
	result, err := db.conn.Exec(
		`INSERT INTO incoming_shares (token, from_name, from_url, project_id, project_name, folder_path, access, expires_at, tc_addr, tc_port, from_did, direction, to_did, local_user_id)
		 VALUES (?, ?, ?, 0, 'Contacto', '/', 'rw', ?, ?, ?, ?, 'out', ?, ?)`,
		token, fromName, fromURL, expiresAt, tcAddr, tcPort, fromDID, toDID, localUserID,
	)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &IncomingShare{
		ID:          id,
		Token:       token,
		FromName:    fromName,
		FromURL:     fromURL,
		FromDID:     fromDID,
		ProjectID:   0,
		ProjectName: "Contacto",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   expiresAt,
		Status:      "pending",
		TcAddr:      tcAddr,
		TcPort:      tcPort,
		Direction:   ShareDirectionOut,
		ToDID:       toDID,
		LocalUserID: localUserID,
	}, nil
}

// GetPendingOutgoingContactRequest returns the still-pending contact request
// this user already sent to toDID, if any. The add-contact dialog is
// idempotent: re-adding the same DID refreshes that request instead of
// minting a second token and a second card on the peer.
func (db *Database) GetPendingOutgoingContactRequest(localUserID int64, toDID string) (*IncomingShare, error) {
	row := db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id
		 FROM incoming_shares
		 WHERE direction = 'out' AND status = 'pending' AND project_id = 0 AND project_name = 'Contacto'
		   AND local_user_id = ? AND to_did = ?
		 ORDER BY id DESC LIMIT 1`,
		localUserID, toDID,
	)
	share, err := scanIncomingShare(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return share, err
}

// GetIncomingShareByToken finds the row a peer's answer refers to. Token
// uniqueness is not enforced by the schema (old rows may collide), so the
// query returns the newest row and callers still verify direction and status.
func (db *Database) GetIncomingShareByToken(token string) (*IncomingShare, error) {
	row := db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id
		 FROM incoming_shares WHERE token = ? ORDER BY id DESC LIMIT 1`,
		token,
	)
	return scanIncomingShare(row)
}

// UpsertIncomingContactRequest stores a contact request received from a peer,
// collapsing repeats from the same DID into one pending row. Re-sending the
// same request (retry, second click) must never paint a second card or leave
// two capabilities pointing at the same handshake.
func (db *Database) UpsertIncomingContactRequest(token, fromName, fromURL, tcAddr string, tcPort int, fromDID string, expiresAt time.Time) (*IncomingShare, error) {
	if fromDID != "" {
		var id int64
		err := db.conn.QueryRow(
			`SELECT id FROM incoming_shares
			 WHERE direction = 'in' AND status = 'pending' AND project_id = 0 AND project_name = 'Contacto' AND from_did = ?
			 ORDER BY id DESC LIMIT 1`,
			fromDID,
		).Scan(&id)
		if err == nil {
			if _, uerr := db.conn.Exec(
				`UPDATE incoming_shares SET token = ?, from_name = ?, from_url = ?, tc_addr = ?, tc_port = ?, expires_at = ? WHERE id = ?`,
				token, fromName, fromURL, tcAddr, tcPort, expiresAt, id,
			); uerr != nil {
				return nil, uerr
			}
			return db.GetIncomingShare(id)
		}
	}
	return db.CreateIncomingShare(token, fromName, fromURL, 0, "Contacto", "/", "rw", expiresAt, tcAddr, tcPort, fromDID)
}

// scanIncomingShare scans one row in the column order shared by every reader
// below. Kept next to the readers so adding a column cannot silently drift.
func scanIncomingShare(row *sql.Row) (*IncomingShare, error) {
	s := &IncomingShare{}
	err := row.Scan(&s.ID, &s.Token, &s.FromName, &s.FromURL, &s.FromDID, &s.ProjectID, &s.ProjectName,
		&s.FolderPath, &s.Access, &s.ExpiresAt, &s.Status, &s.LocalPath, &s.CreatedAt,
		&s.TcAddr, &s.TcPort, &s.Direction, &s.ToDID, &s.LocalUserID)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (db *Database) ListIncomingShares() ([]IncomingShare, error) {
	rows, err := db.conn.Query(`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id FROM incoming_shares ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shares []IncomingShare
	for rows.Next() {
		var s IncomingShare
		if err := rows.Scan(&s.ID, &s.Token, &s.FromName, &s.FromURL, &s.FromDID, &s.ProjectID, &s.ProjectName, &s.FolderPath, &s.Access, &s.ExpiresAt, &s.Status, &s.LocalPath, &s.CreatedAt, &s.TcAddr, &s.TcPort, &s.Direction, &s.ToDID, &s.LocalUserID); err != nil {
			continue
		}
		shares = append(shares, s)
	}
	if shares == nil {
		shares = []IncomingShare{}
	}
	return shares, nil
}

func (db *Database) GetIncomingShare(id int64) (*IncomingShare, error) {
	return scanIncomingShare(db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id FROM incoming_shares WHERE id = ?`,
		id,
	))
}

func (db *Database) UpdateIncomingShare(id int64, status, localPath string) error {
	_, err := db.conn.Exec(`UPDATE incoming_shares SET status = ?, local_path = ? WHERE id = ?`, status, localPath, id)
	return err
}

func (db *Database) DeleteIncomingShare(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM incoming_shares WHERE id = ?`, id)
	return err
}

func (db *Database) CreateUser(username, password, role string, quotaBytes int64) (*User, error) {
	var user *User
	err := db.WithTx(func(tx *sql.Tx) error {
		var err error
		user, err = db.CreateUserTx(tx, username, password, role, quotaBytes)
		return err
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

// CreateUserTx creates a user inside an open transaction.
func (db *Database) CreateUserTx(tx *sql.Tx, username, password, role string, quotaBytes int64) (*User, error) {
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	if role == "" {
		role = "user"
	}
	if quotaBytes == 0 {
		quotaBytes = 107374182400
	}

	result, err := tx.Exec(
		`INSERT INTO users (username, password_hash, role, quota_bytes, confirmed) VALUES (?, ?, ?, ?, 1)`,
		username, string(hash), role, quotaBytes,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &User{
		ID:          id,
		Username:    username,
		VisibleName: username,
		Role:        role,
		QuotaBytes:  quotaBytes,
		Confirmed:   true,
	}, nil
}

// CreateUserWithDisplayName creates a user with both username and display_name.
func (db *Database) CreateUserWithDisplayName(username, displayName, password, role string, quotaBytes int64) (*User, error) {
	var user *User
	err := db.WithTx(func(tx *sql.Tx) error {
		var err error
		user, err = db.CreateUserWithDisplayNameTx(tx, username, displayName, password, role, quotaBytes)
		return err
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

// CreateUserWithDisplayNameTx creates a user inside an open transaction.
func (db *Database) CreateUserWithDisplayNameTx(tx *sql.Tx, username, displayName, password, role string, quotaBytes int64) (*User, error) {
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := validateDisplayName(displayName); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	if role == "" {
		role = "user"
	}
	if quotaBytes == 0 {
		quotaBytes = 107374182400
	}

	result, err := tx.Exec(
		`INSERT INTO users (username, display_name, password_hash, role, quota_bytes, confirmed) VALUES (?, ?, ?, ?, ?, 1)`,
		username, displayName, string(hash), role, quotaBytes,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &User{
		ID:          id,
		Username:    username,
		DisplayName: sql.NullString{String: displayName, Valid: displayName != ""},
		VisibleName: displayName,
		Role:        role,
		QuotaBytes:  quotaBytes,
		Confirmed:   true,
	}, nil
}

type CollaboratorCredentials struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (db *Database) EnsureCollaboratorUser(projectID int64, folderPath, access string) (*CollaboratorCredentials, error) {
	// Adopt the existing non-human member for this project/folder/access,
	// if any. Local human accounts (owner/operator) never qualify — see
	// isLocalHumanAccount — so the scan continues past them instead of
	// stopping at the first row.
	rows, err := db.conn.Query(
		`SELECT pm.user_id, u.username FROM project_members pm
		 JOIN users u ON pm.user_id = u.id
		 WHERE pm.project_id = ? AND pm.folder_path = ? AND pm.access = ? ORDER BY pm.user_id`,
		projectID, folderPath, access,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var userID int64
			var username string
			if err := rows.Scan(&userID, &username); err != nil {
				continue
			}
			if db.isLocalHumanAccount(projectID, userID) {
				continue
			}
			// Re-minting must be idempotent: rotating the password on every
			// join left a custodian holding an earlier hosted pair with a
			// stale secret (bridge pull / forward -> 401). Reuse the persisted
			// plaintext secret when it still matches the stored hash; only
			// rotate when there is no reusable secret (legacy row / mismatch).
			pwKey := fmt.Sprintf("collab_cred_pw:%d", userID)
			if stored, perr := db.GetSetting(pwKey); perr == nil && stored != "" {
				var hash string
				if herr := db.conn.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); herr == nil {
					if verr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(stored)); verr == nil {
						return &CollaboratorCredentials{UserID: userID, Username: username, Password: stored}, nil
					}
				}
			}
			newPassword := generateRandomPassword()
			if err := db.UpdateUser(userID, newPassword, "", 0); err != nil {
				return nil, err
			}
			_ = db.SetSetting(pwKey, newPassword)
			return &CollaboratorCredentials{UserID: userID, Username: username, Password: newPassword}, nil
		}
		rows.Close()
	}

	// Create a new collaborator user with generated name
	// Ensure it matches the regex (lowercase, underscores, alphanumeric)
	// If collision, retry with new timestamp
	var user *User
	var username string
	var password string
	for i := 0; i < 3; i++ {
		username = fmt.Sprintf("collab_%d_%d", projectID, time.Now().UnixNano())
		if err := validateUsername(username); err != nil {
			// Should not happen with our pattern, but be safe
			time.Sleep(time.Millisecond)
			continue
		}
		password = generateRandomPassword()
		quotaBytes := int64(107374182400)

		user, err = db.CreateUser(username, password, "user", quotaBytes)
		if err == nil {
			break
		}
		// If username collision (UNIQUE constraint), retry with new timestamp
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			time.Sleep(time.Millisecond)
			continue
		}
		return nil, err
	}
	if user == nil {
		return nil, fmt.Errorf("failed to create collaborator user after retries")
	}
	_ = db.SetSetting(fmt.Sprintf("collab_cred_pw:%d", user.ID), password)
	return &CollaboratorCredentials{UserID: user.ID, Username: username, Password: password}, nil
}

// isLocalHumanAccount reports whether userID is the project owner or the
// instance operator: local human accounts a remote joiner must never adopt.
// The owner's own membership row (folder "/" + access "rw" by default)
// matches every first-time join, and adopting it would hand the operator's
// identity - and rotate the operator's login password - to the remote
// machine, while leaving no distinct collaborator member behind.
func (db *Database) isLocalHumanAccount(projectID, userID int64) bool {
	if db.IsProjectOwner(projectID, userID) {
		return true
	}
	if opID, err := db.GetOperatorUserID(); err == nil && opID == userID {
		return true
	}
	return false
}

// SyncCredentialUsernamePrefix marks machine-to-machine sync accounts. These
// exist only so the sync client can authenticate to /api/sync/* over Basic
// Auth; they are filtered out of every human-facing member list.
const SyncCredentialUsernamePrefix = "sync_"

// HostedCredentialUsernamePrefix marks the machine account a custodio issues
// for a hosted project (see ensureHostedSyncCredentials). Like sync_ accounts
// it authenticates a transport, not a person, and must never appear in a
// human roster or invite list.
const HostedCredentialUsernamePrefix = "hosted_"

// IsMachineUsername reports whether a username belongs to a transport account
// rather than a human collaborator. Single source for every roster filter so
// a new machine prefix cannot be missed in one of them.
func IsMachineUsername(username string) bool {
	return strings.HasPrefix(username, SyncCredentialUsernamePrefix) ||
		strings.HasPrefix(username, HostedCredentialUsernamePrefix)
}

// syncCredentialSlug turns a folder path into a short, username-safe suffix so
// re-accepting the same invite reuses the same account instead of piling up a
// new user on every accept.
func syncCredentialSlug(folderPath string) string {
	sum := sha256.Sum256([]byte(folderPath))
	return hex.EncodeToString(sum[:4])
}

// EnsureSyncCredential returns a Basic-Auth account the sync client can use to
// pull a project that lives on this same instance (the same-server formal
// invite path). Unlike EnsureCollaboratorUser it never adopts â€” and therefore
// never rotates the password of â€” an existing member account, so accepting an
// invitation can never lock a real user out of their own login. The caller is
// responsible for adding the returned user to the project as a member.
func (db *Database) EnsureSyncCredential(projectID int64, folderPath string) (*CollaboratorCredentials, error) {
	username := fmt.Sprintf("%s%d_%s", SyncCredentialUsernamePrefix, projectID, syncCredentialSlug(folderPath))
	pwKey := "sync_cred_pw:" + username

	if existing, err := db.GetUser(username); err == nil {
		// Reuse the account AND the secret: rotating on every mint desynchronises
		// the stored remote_projects credentials (D-23.5-8' / bridge drift) and
		// leaves the peer holding a stale password -> 401 "invalid credentials".
		// The plaintext is persisted in settings (same trust level as the
		// remote_projects sync password) so re-minting returns an identical
		// secret. Legacy rows without a stored secret fall back to a one-shot
		// rotation that also persists the new value.
		if pw, perr := db.GetSetting(pwKey); perr == nil && pw != "" {
			if verr := bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(pw)); verr == nil {
				return &CollaboratorCredentials{UserID: existing.ID, Username: username, Password: pw}, nil
			}
		}
		password := generateRandomPassword()
		if err := db.UpdateUser(existing.ID, password, "", 0); err != nil {
			return nil, err
		}
		_ = db.SetSetting(pwKey, password)
		return &CollaboratorCredentials{UserID: existing.ID, Username: username, Password: password}, nil
	}

	password := generateRandomPassword()
	user, err := db.CreateUser(username, password, "user", int64(107374182400))
	if err != nil {
		return nil, err
	}
	_ = db.SetSetting(pwKey, password)
	return &CollaboratorCredentials{UserID: user.ID, Username: username, Password: password}, nil
}

func (db *Database) GetUser(username string) (*User, error) {
	u := &User{}
	err := db.conn.QueryRow(
		`SELECT id, username, display_name, password_hash, role, confirmed, quota_bytes, created_at, COALESCE(display_name, username) AS visible_name FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.Confirmed, &u.QuotaBytes, &u.CreatedAt, &u.VisibleName)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (db *Database) GetUserByID(id int64) (*User, error) {
	u := &User{}
	err := db.conn.QueryRow(
		`SELECT id, username, display_name, password_hash, role, confirmed, quota_bytes, created_at, COALESCE(display_name, username) AS visible_name FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.Confirmed, &u.QuotaBytes, &u.CreatedAt, &u.VisibleName)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (db *Database) ListUsers() ([]User, error) {
	rows, err := db.conn.Query(`SELECT id, username, display_name, role, confirmed, quota_bytes, created_at, COALESCE(display_name, username) AS visible_name, COALESCE(server_admin,0) FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		var serverAdminInt int
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Confirmed, &u.QuotaBytes, &u.CreatedAt, &u.VisibleName, &serverAdminInt); err != nil {
			continue
		}
		u.ServerAdmin = serverAdminInt == 1
		users = append(users, u)
	}
	return users, nil
}

func (db *Database) UpdateUser(id int64, password, role string, quotaBytes int64) error {
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := db.conn.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, string(hash), id); err != nil {
			return err
		}
	}
	if role != "" {
		if _, err := db.conn.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id); err != nil {
			return err
		}
	}
	if quotaBytes > 0 {
		if _, err := db.conn.Exec(`UPDATE users SET quota_bytes = ? WHERE id = ?`, quotaBytes, id); err != nil {
			return err
		}
	}
	return nil
}

func (db *Database) ConfirmUser(id int64) error {
	_, err := db.conn.Exec(`UPDATE users SET confirmed = 1 WHERE id = ?`, id)
	return err
}

func (db *Database) DeleteUser(id int64) error {
	if _, err := db.conn.Exec(`DELETE FROM project_invites WHERE target_user_id = ?`, id); err != nil {
		return err
	}
	if _, err := db.conn.Exec(`DELETE FROM project_members WHERE user_id = ?`, id); err != nil {
		return err
	}
	if _, err := db.conn.Exec(`UPDATE projects SET owner_id = NULL WHERE owner_id = ?`, id); err != nil {
		return err
	}
	_, err := db.conn.Exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

func (db *Database) CreateInviteToken(createdBy int64, targetFolder string, expiresAt time.Time) (*InviteToken, error) {
	token := generateToken()

	result, err := db.conn.Exec(
		`INSERT INTO invite_tokens (token, created_by, target_folder, expires_at) VALUES (?, ?, ?, ?)`,
		token, createdBy, targetFolder, expiresAt,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &InviteToken{
		ID:           id,
		Token:        token,
		CreatedBy:    createdBy,
		TargetFolder: targetFolder,
		ExpiresAt:    expiresAt,
	}, nil
}

func (db *Database) ValidateInviteToken(token string) (*InviteToken, error) {
	it := &InviteToken{}
	err := db.conn.QueryRow(
		`SELECT id, token, created_by, target_folder, expires_at, used FROM invite_tokens WHERE token = ?`,
		token,
	).Scan(&it.ID, &it.Token, &it.CreatedBy, &it.TargetFolder, &it.ExpiresAt, &it.Used)
	if err != nil {
		return nil, err
	}
	return it, nil
}

func (db *Database) MarkInviteUsed(token string) error {
	_, err := db.conn.Exec(`UPDATE invite_tokens SET used = 1 WHERE token = ?`, token)
	return err
}

func (db *Database) ListInviteTokens() ([]InviteToken, error) {
	rows, err := db.conn.Query(`SELECT id, token, created_by, target_folder, expires_at, used FROM invite_tokens`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []InviteToken
	for rows.Next() {
		var it InviteToken
		if err := rows.Scan(&it.ID, &it.Token, &it.CreatedBy, &it.TargetFolder, &it.ExpiresAt, &it.Used); err != nil {
			continue
		}
		tokens = append(tokens, it)
	}
	return tokens, nil
}

func (db *Database) LogActivity(userID int64, action, path, details string, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`INSERT INTO activity_log (user_id, action, path, details) VALUES (?, ?, ?, ?)`,
		userID, action, path, details,
	)
	return err
}

func (db *Database) GetActivity(userID int64, limit, offset int) ([]Activity, error) {
	return db.GetActivityCategory(userID, limit, offset, "")
}

// GetActivityCategory returns activity rows with an optional UI category
// filter (see ActivityFilterFor). An empty category means no filter, so the
// three-argument GetActivity keeps its old behaviour exactly.
func (db *Database) GetActivityCategory(userID int64, limit, offset int, category string) ([]Activity, error) {
	filter := ActivityFilterFor(category)

	var cond string
	var filterArgs []interface{}
	switch {
	case len(filter.Include) > 0:
		// The base query has no WHERE clause (its two placeholders live in the
		// JOIN...ON conditions), so the filter must open its own WHERE.
		cond = " WHERE a.action IN (" + inClause(len(filter.Include)) + ")"
		for _, a := range filter.Include {
			filterArgs = append(filterArgs, a)
		}
	case len(filter.Exclude) > 0:
		cond = " WHERE a.action NOT IN (" + inClause(len(filter.Exclude)) + ")"
		for _, a := range filter.Exclude {
			filterArgs = append(filterArgs, a)
		}
	}

	// Placeholder consumption order in the SQL below is: userID (contacts),
	// userID (activity_seen), [filter actions], limit, offset.
	args := []interface{}{userID, userID}
	args = append(args, filterArgs...)
	args = append(args, limit, offset)

	rows, err := db.conn.Query(
		`SELECT a.id, a.user_id, u.username,
			COALESCE(c.display_name, u.display_name, u.username) as display_name,
			a.action, a.path, a.details, a.created_at,
			CASE WHEN s.activity_id IS NOT NULL THEN 0 ELSE 1 END as is_new
		 FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = a.user_id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?`+cond+`
		 ORDER BY a.created_at DESC
		 LIMIT ? OFFSET ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var activities []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.DisplayName, &a.Action, &a.Path, &a.Details, &a.CreatedAt, &a.IsNew); err != nil {
			continue
		}
		activities = append(activities, a)
	}
	return activities, nil
}

// GetActivityCategoryFor is like GetActivityCategory but additionally filters
// by collaborator user_id and/or project path. The two extra predicates are
// appended AFTER the action filter (cond) and BEFORE LIMIT/OFFSET, preserving
// the placeholder consumption order:
//
//	userID (contacts), userID (activity_seen), [filter actions],
//	actorUserID (? = 0 sentinel), actorUserID (a.user_id = ?),
//	pathFilter (? = '' sentinel), pathFilter (a.path = ?), limit, offset.
//
// A zero actorUserID or empty pathFilter acts as a no-op filter via the
// sentinel comparison (? = 0 / ? = ”), so existing callers that pass 0 / ""
// see identical results.
func (db *Database) GetActivityCategoryFor(userID, actorUserID int64, pathFilter string, limit, offset int, category string) ([]Activity, error) {
	filter := ActivityFilterFor(category)

	var cond string
	var filterArgs []interface{}
	switch {
	case len(filter.Include) > 0:
		cond = " WHERE a.action IN (" + inClause(len(filter.Include)) + ")"
		for _, a := range filter.Include {
			filterArgs = append(filterArgs, a)
		}
	case len(filter.Exclude) > 0:
		cond = " WHERE a.action NOT IN (" + inClause(len(filter.Exclude)) + ")"
		for _, a := range filter.Exclude {
			filterArgs = append(filterArgs, a)
		}
	}

	// Collaborator filters appended AFTER the action filter, BEFORE LIMIT/OFFSET.
	// Each predicate uses a sentinel comparison so a zero/empty value means "no filter":
	// (? = 0 OR a.user_id = ?) is always true when actorUserID == 0;
	// (? = '' OR a.path = ?) is always true when pathFilter == "".
	// When no action filter was added, cond is empty, so we must open a WHERE
	// clause instead of appending AND to the trailing JOIN...ON condition.
	if cond == "" {
		cond = " WHERE (? = 0 OR a.user_id = ?)"
	} else {
		cond += " AND (? = 0 OR a.user_id = ?)"
	}
	filterArgs = append(filterArgs, actorUserID, actorUserID)
	if cond == "" {
		cond = " WHERE (? = '' OR a.path = ?)"
	} else {
		cond += " AND (? = '' OR a.path = ?)"
	}
	filterArgs = append(filterArgs, pathFilter, pathFilter)

	// Placeholder consumption order: userID (contacts), userID (activity_seen),
	// [filter actions], actorUserID (sentinel), actorUserID (value), pathFilter (sentinel),
	// pathFilter (value), limit, offset.
	args := []interface{}{userID, userID}
	args = append(args, filterArgs...)
	args = append(args, limit, offset)

	rows, err := db.conn.Query(
		`SELECT a.id, a.user_id, u.username,
			COALESCE(c.display_name, u.display_name, u.username) as display_name,
			a.action, a.path, a.details, a.created_at,
			CASE WHEN s.activity_id IS NOT NULL THEN 0 ELSE 1 END as is_new
		 FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = a.user_id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?`+cond+`
		 ORDER BY a.created_at DESC
		 LIMIT ? OFFSET ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var activities []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.DisplayName, &a.Action, &a.Path, &a.Details, &a.CreatedAt, &a.IsNew); err != nil {
			continue
		}
		activities = append(activities, a)
	}
	return activities, nil
}

func (db *Database) GetUnreadCount(userID int64) (int, error) {
	var count int
	err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?
		 WHERE s.activity_id IS NULL`,
		userID,
	).Scan(&count)
	return count, err
}

func (db *Database) MarkAsSeen(userID int64, activityIDs []int64) error {
	for _, id := range activityIDs {
		_, err := db.conn.Exec(
			`INSERT OR IGNORE INTO activity_seen (activity_id, user_id) VALUES (?, ?)`,
			id, userID,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (db *Database) MarkAllAsSeen(userID int64) error {
	_, err := db.conn.Exec(
		`INSERT OR IGNORE INTO activity_seen (activity_id, user_id)
		 SELECT id, ? FROM activity_log
		 WHERE id NOT IN (SELECT activity_id FROM activity_seen WHERE user_id = ?)`,
		userID, userID,
	)
	return err
}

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

func (db *Database) AddRemoteProject(serverURL, projectName string, projectID int64, folderPath, access, username, password, tailcatAddr string, tailcatPort int) error {
	// 22.6-B3: a name of " " looks blank on screen but is not equal to "", so
	// it survives every "is the name empty?" check downstream and leaves a card
	// with nothing on its title line. Trim on the way in.
	_, err := db.conn.Exec(
		`INSERT OR REPLACE INTO remote_projects (server_url, project_id, project_name, folder_path, access, username, password, tailcat_addr, tailcat_port) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		serverURL, projectID, strings.TrimSpace(projectName), folderPath, access, username, password, tailcatAddr, tailcatPort,
	)
	return err
}

// SetRemoteProjectInviteToken persists the authority-signed invitation token
// on a collaborator's remote project. The same token is the read-only grant:
// no second credential is minted or stored (INV-10/16).
func (db *Database) SetRemoteProjectInviteToken(id int64, token string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET invite_token = ? WHERE id = ?`, token, id)
	return err
}

// GetRemoteProjectInviteToken returns the stored read token, or an empty
// string when the row has none. A missing row returns sql.ErrNoRows.
func (db *Database) GetRemoteProjectInviteToken(id int64) (string, error) {
	var token string
	err := db.conn.QueryRow(`SELECT invite_token FROM remote_projects WHERE id = ?`, id).Scan(&token)
	return token, err
}

// SetRemoteProjectName fills in the project name of a remote project whose name
// is currently blank (22.6-B3). It is deliberately NOT an unconditional UPDATE:
// the owner's name is the authoritative one and this method only ever repairs a
// row that is missing it, so a later rename on the owner side can still be
// picked up through UpdateRemoteProjectConnection.
func (db *Database) SetRemoteProjectName(id int64, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return false, nil
	}
	res, err := db.conn.Exec(
		`UPDATE remote_projects SET project_name = ? WHERE id = ? AND TRIM(project_name) = ''`,
		name, id,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListOrphanRemoteProjects returns the remote-project rows that can never
// become anything useful (22.6-B3): no name, no local folder to sync into, and
// no manifest ever received â€” leftovers of a join that never completed.
//
// A blank name alone is NOT enough on purpose. A row that already has a local
// path or a manifest is a real project whose name simply failed to come
// through at creation; those are repaired from the owner on the next sync
// (SyncClient.repairRemoteProjectName) and, failing that, are left for the
// user to remove â€” silently deleting a project with files behind it would be
// the exact data loss this phase exists to prevent.
func (db *Database) ListOrphanRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE TRIM(project_name) = ''
		   AND TRIM(COALESCE(local_path, '')) = ''
		   AND TRIM(COALESCE(last_manifest, '')) = ''`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridge int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridge != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		out = append(out, p)
	}
	return out, err
}

func (db *Database) DeleteRemoteProject(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, id)
	if err != nil {
		return err
	}
	_, err = db.conn.Exec(`DELETE FROM remote_projects WHERE id = ?`, id)
	return err
}

// RemoteProjectPurgeReport lists what a purge actually removed, so the UI can
// tell the user instead of silently leaving a half-cleaned project behind
// (22.6-B2).
type RemoteProjectPurgeReport struct {
	IncomingChanges int `json:"incoming_changes"`
	LocalBackups    int `json:"local_backups"`
	TrashItems      int `json:"trash_items"`
	PendingChanges  int `json:"pending_changes"`
	BridgeQueues    int `json:"bridge_queues"`
	ManifestCache   int `json:"manifest_cache"`
	BridgeState     int `json:"bridge_state"`
	RemoteProject   int `json:"remote_project"`
}

// Total is the number of database rows the purge deleted.
func (r RemoteProjectPurgeReport) Total() int {
	return r.IncomingChanges + r.LocalBackups + r.TrashItems + r.PendingChanges +
		r.BridgeQueues + r.ManifestCache + r.BridgeState + r.RemoteProject
}

// CountRemoteProjectResidue reports how many rows a purge WOULD delete, without
// deleting anything. The confirm dialog uses it to show real numbers instead of
// a generic "are you sure". Scoped exactly like the purge: mirror-space rows
// resolve through the remote-scoped bridge state, and pending_changes always
// reads 0 (no pending row belongs to a remote share — see PurgeRemoteProject).
func (db *Database) CountRemoteProjectResidue(rp *RemoteProject) (RemoteProjectPurgeReport, error) {
	var rep RemoteProjectPurgeReport
	counts := []struct {
		query string
		args  []interface{}
		dst   *int
	}{
		{`SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.IncomingChanges},
		{`SELECT COUNT(*) FROM local_backups WHERE incoming_change_id IN
		    (SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?)`,
			[]interface{}{int64(rp.ID)}, &rep.LocalBackups},
		{`SELECT COUNT(*) FROM trash_items WHERE remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.TrashItems},
		{`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, []interface{}{db.LocalMirrorProjectID(int64(rp.ID))}, &rep.BridgeQueues},
		{`SELECT COUNT(*) FROM project_manifest_cache WHERE project_id = ?`, []interface{}{db.LocalMirrorProjectID(int64(rp.ID))}, &rep.ManifestCache},
		{`SELECT COUNT(*) FROM bridge_state WHERE remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.BridgeState},
		{`SELECT COUNT(*) FROM remote_projects WHERE id = ?`, []interface{}{int64(rp.ID)}, &rep.RemoteProject},
	}
	for _, c := range counts {
		if err := db.conn.QueryRow(c.query, c.args...).Scan(c.dst); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// PurgeRemoteProject deletes a remote project AND every row that only existed to
// serve it. DeleteRemoteProject used to remove incoming_changes and the row
// itself, which left five kinds of residue behind (22.6-B2):
//
//   - local_backups keyed to incoming_change_id: the change is gone, the backup
//     row survives pointing at a change that no longer exists, and the .espejosync
//     copies it names are unreferenced.
//   - trash_items: parked deletes that TrashPurgeLoop would later try to purge
//     using a remote project that is no longer there.
//   - bridge_queues and project_manifest_cache of the row's local mirror
//     project (22.11-02/F-04: resolved through the remote-scoped bridge_state,
//     never through the owner's project id — the old project_id deletes hit
//     whatever local project happened to share the number, usually the
//     node's own first project, and missed the mirror's real rows).
//   - project_manifest_cache, a stale manifest that makes a re-joined project
//     believe it is already up to date.
//
// pending_changes are deliberately NOT deleted here: their project_id is
// always a local project (owner-side review rows from handlePush/handleUpload
// on this node), so scoping them to the foreign owner number could only ever
// delete an unrelated local project's review queue on numeric coincidence.
//
// The row's own bridge_state registration (22.11-03/F-06) goes in the same
// transaction, keyed to remote_project_id — the same row scope F-04
// established — so a deleted remote leaves no orphan bridge row behind. A
// direct share never registers, so its delete matches zero rows.
//
// All of it runs in one transaction: a partial purge would leave exactly the
// orphans this exists to remove. The caller is responsible for the on-disk
// workspace (.espejosync, .pending) and must read rp before calling.
func (db *Database) PurgeRemoteProject(rp *RemoteProject) (RemoteProjectPurgeReport, error) {
	var rep RemoteProjectPurgeReport
	tx, err := db.conn.Begin()
	if err != nil {
		return rep, err
	}
	defer tx.Rollback()

	// F-04 row scope: the local mirror project serving THIS remote row.
	// Resolved before any delete. 0 for direct shares (they never enqueue
	// bridge rows and serve no mirror cache), in which case the two
	// mirror-scoped deletes below match zero rows by construction
	// (project ids start at 1).
	mirrorID := db.LocalMirrorProjectID(int64(rp.ID))

	exec := func(query string, args ...interface{}) (int64, error) {
		res, err := tx.Exec(query, args...)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		return int64(n), err
	}

	// local_backups first: it references incoming_changes by id and must be
	// collected before those rows disappear.
	if n, err := exec(`DELETE FROM local_backups WHERE incoming_change_id IN
		(SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?)`,
		int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.LocalBackups = int(n)
	}
	if n, err := exec(`DELETE FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.IncomingChanges = int(n)
	}
	if n, err := exec(`DELETE FROM trash_items WHERE remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.TrashItems = int(n)
	}
	if n, err := exec(`DELETE FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, mirrorID); err != nil {
		return rep, err
	} else {
		rep.BridgeQueues = int(n)
	}
	// Legacy table residue was dropped in v57; parking is the only queue now.
	if n, err := exec(`DELETE FROM project_manifest_cache WHERE project_id = ?`, mirrorID); err != nil {
		return rep, err
	} else {
		rep.ManifestCache = int(n)
	}
	if n, err := exec(`DELETE FROM bridge_state WHERE remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.BridgeState = int(n)
	}
	if n, err := exec(`DELETE FROM remote_projects WHERE id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.RemoteProject = int(n)
	}

	if err := tx.Commit(); err != nil {
		return rep, err
	}
	return rep, nil
}

func (db *Database) ListRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at,
		 (SELECT COUNT(*) FROM parking ic WHERE ic.source = 'incoming_changes' AND ic.remote_project_id = remote_projects.id AND ic.raw_status = 'pending') as incoming_count
		 FROM remote_projects ORDER BY joined_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridge int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt, &p.IncomingCount); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridge != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		// A revoked share carries no entitlement: its incoming count reads 0
		// even if incoming_changes rows still exist for it.
		if p.RevokedAt != nil {
			p.IncomingCount = 0
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}

// ListRemoteProjectsByOwner returns all remote projects for projects owned by
// the given ownerID, optionally filtered by is_bridge. When isBridge is -1,
// no filter is applied (returns both bridge and collaborator rows).
func (db *Database) ListRemoteProjectsByOwner(ownerID int64, isBridge int) ([]RemoteProject, error) {
	query := `SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`
	args := []interface{}{ownerID}
	if isBridge >= 0 {
		query += ` AND is_bridge = ?`
		args = append(args, isBridge)
	}
	query += ` ORDER BY joined_at DESC`
	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridgeVal int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridgeVal, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridgeVal != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}

// ListCollaboratorRemoteProjects returns all collaborator remote projects (is_bridge=0)
// across all projects, regardless of owner. Used for server-global Tailcat propagation
// where the Tailcat tunnel serves the entire server instance.
func (db *Database) ListCollaboratorRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE is_bridge = 0
		 ORDER BY joined_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridgeVal int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridgeVal, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridgeVal != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}

func (db *Database) GetRemoteProject(serverURL string, projectID int64) (*RemoteProject, error) {
	p := &RemoteProject{}
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	err := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects WHERE server_url = ? AND project_id = ?`,
		serverURL, projectID,
	).Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt)
	if err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	return p, nil
}

func (db *Database) GetRemoteProjectByID(id int64) (*RemoteProject, error) {
	p := &RemoteProject{}
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	err := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects WHERE id = ?`,
		id,
	).Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt)
	if err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	return p, nil
}

// GetRemoteProjectByProjectID returns the remote project entry for a project
// (any entry, typically the owner's remote project).
func (db *Database) GetRemoteProjectByProjectID(projectID int64) (*RemoteProject, error) {
	p := &RemoteProject{}
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	err := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects WHERE project_id = ? LIMIT 1`,
		projectID,
	).Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt)
	if err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	return p, nil
}

// HasActiveRemoteProject reports whether this machine holds a live remote
// share for projectID (row exists and revoked_at IS NULL). Collaborator-side
// entitlement check for the sentenciador (G-22.12-1-1): the row is created at
// accept time with machine credentials, so existence plus non-revocation is
// the whole proof — never the local project_members table, never joiner_did
// or any client-sent DID (T-22.12-06-01).
func (db *Database) HasActiveRemoteProject(projectID int64) (bool, error) {
	var one int
	err := db.conn.QueryRow(
		`SELECT 1 FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL LIMIT 1`,
		projectID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// SetRemoteProjectAutoApply is retired (22.6). The auto_apply column is kept
// in the schema so existing databases migrate cleanly, but nothing reads it
// any more: the "Auto-aplicar" toggle was a one-way switch that could be left
// undecided, and the review decision now belongs to the owner per resource
// (persistent_resources.auto_sync / kind). Writing it is accepted and ignored
// so an old frontend posting to the retired endpoint does not error out.
func (db *Database) SetRemoteProjectAutoApply(id int64, value bool) error {
	v := 0
	if value {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET auto_apply = ? WHERE id = ?`, v, id)
	return err
}

// SetRemoteProjectLock sets the locked_until_synced flag on a remote project.
// Collaborator-side single-row mechanism (22.6-D1); the D-14 project gate
// reads the owner's projects row instead (IsProjectLocked). The flag clears
// only through the explicit unlock path (SetProjectLock(false) via
// POST /api/projects/unlock) — there is no pull auto-clear.
func (db *Database) SetRemoteProjectLock(id int64, value bool) error {
	v := 0
	if value {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET locked_until_synced = ? WHERE id = ?`, v, id)
	return err
}

// SetProjectLock sets the locked_until_synced flag for a project (BL-01:
// the authoritative write targets the owner's own projects row, which is
// where IsProjectLocked reads. The legacy remote_projects write stays as a
// best-effort no-op so single-DB deployments keep converging).
func (db *Database) SetProjectLock(projectID int64, value bool) error {
	v := 0
	if value {
		v = 1
	}
	if _, err := db.conn.Exec(`UPDATE projects SET locked_until_synced = ? WHERE id = ?`, v, projectID); err != nil {
		return err
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET locked_until_synced = ? WHERE project_id = ?`, v, projectID)
	return err
}

// IsProjectLocked reports whether the owner's projects row for the project
// carries locked_until_synced (BL-01, 22.12-03 D-14: read side of the
// principal-aware push gate; the write side stays SetProjectLock).
func (db *Database) IsProjectLocked(projectID int64) (bool, error) {
	var n int
	err := db.conn.QueryRow(`SELECT COUNT(*) FROM projects WHERE id = ? AND locked_until_synced = 1`, projectID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// SetRemoteProjectBridge marks (or clears) a remote project as the node's
// bridge mirror towards the owner and stores the bridge instance id.
func (db *Database) SetRemoteProjectBridge(id int64, isBridge bool, instanceID string) error {
	v := 0
	if isBridge {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET is_bridge = ?, bridge_instance_id = ? WHERE id = ?`, v, instanceID, id)
	return err
}

// RegisterBridgeMirror turns remote project rpID into a bridge mirror towards
// its owner, backed by the node's local project localProjectID. It records the
// is_bridge flag (which is what drives unconditional mirroring in
// PullChanges) with the node's instance id, and initializes the bridge_state
// mapping so the forward loop can route queued pushes to the owner. It returns
// the instance id.
func (db *Database) RegisterBridgeMirror(rpID, localProjectID int64) (string, error) {
	rp, err := db.GetRemoteProjectByID(rpID)
	if err != nil {
		return "", fmt.Errorf("remote project not found: %w", err)
	}
	instanceID, _ := db.GetOrCreateInstanceID()
	if err := db.SetRemoteProjectBridge(rpID, true, instanceID); err != nil {
		return "", err
	}
	now := time.Now()
	if err := db.SetBridgeStateRemote(&BridgeState{
		ProjectID:          rp.ProjectID,
		BridgeInstanceID:   instanceID,
		LastOwnerManifest:  "{}",
		LastBridgeManifest: "{}",
		LocalProjectID:     localProjectID,
		RemoteProjectID:    rpID,
		LastSyncAt:         &now,
	}); err != nil {
		return "", err
	}
	return instanceID, nil
}

func (db *Database) UpdateRemoteProjectLocalPath(id int64, localPath string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET local_path = ? WHERE id = ?`, localPath, id)
	return err
}

// UpdateRemoteProjectTailcat stores the owner's current tailcat connection
// info (address + exact TCP service port) on a remote-project row. Called
// after a join/proxy drop or re-join so reconnects dial the tunnel correctly.
func (db *Database) UpdateRemoteProjectTailcat(id int64, tailcatAddr string, tailcatPort int) error {
	result, err := db.conn.Exec(`UPDATE remote_projects SET tailcat_addr = ?, tailcat_port = ? WHERE id = ?`, tailcatAddr, tailcatPort, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("remote project %d not found", id)
	}
	return nil
}

// FindRemoteProjectForReconnect returns the most likely remote-project row
// for the same owner-side project regardless of transport, so a re-join
// under a new server URL (LAN address â†’ Tailcat tunnel) updates the existing
// row in place instead of creating a dead duplicate. Prefers an identical
// project_name, then the most recently joined row. Bridge mirror rows are
// excluded: a bridge participant and a direct collaborator of the same
// project are different roles and must not be merged. Returns
// sql.ErrNoRows when nothing matches.
func (db *Database) FindRemoteProjectForReconnect(projectID int64, projectName string) (*RemoteProject, error) {
	p := &RemoteProject{}
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	err := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE project_id = ? AND is_bridge = 0
		 ORDER BY (project_name = ?) DESC, joined_at DESC
		 LIMIT 1`,
		projectID, projectName,
	).Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt)
	if err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	return p, nil
}

// UpdateRemoteProjectConnection retargets an existing remote-project row to
// a new server URL (e.g. LAN address â†’ Tailcat tunnel URL) with fresh
// credentials. The user-chosen local path and the sync manifests are
// preserved so the next pull reuses the same folder and state; accepting a
// fresh join token also clears any prior revocation.
//
// 22.6-B3: a blank incoming name never overwrites the stored one. Every caller
// passes a name it may not actually have (an accept response from an older
// instance, a proxy join that only relayed ids), and before this the UPDATE
// happily blanked a good name, which is how a remote project ends up rendered
// as a bare server URL with no title.
// SetRemoteProjectCredentials fills the Basic Auth pair of a share that was
// created with only a signed read token (offline token join). The custodio
// hands out the hosted pair it already issued at host time — no new
// credential is minted and no approval happens here (INV-01/10).
func (db *Database) SetRemoteProjectCredentials(id int64, username, password string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET username = ?, password = ? WHERE id = ?`,
		username, password, id)
	return err
}

func (db *Database) UpdateRemoteProjectConnection(id int64, serverURL, projectName, folderPath, access, username, password, tailcatAddr string, tailcatPort int) error {
	name := strings.TrimSpace(projectName)
	_, err := db.conn.Exec(
		`UPDATE remote_projects
		 SET server_url = ?,
		     project_name = CASE WHEN ? = '' THEN project_name ELSE ? END,
		     folder_path = ?, access = ?, username = ?, password = ?,
		     tailcat_addr = ?, tailcat_port = ?, revoked_at = NULL
		 WHERE id = ?`,
		serverURL, name, name, folderPath, access, username, password, tailcatAddr, tailcatPort, id,
	)
	return err
}

func (db *Database) SetRemoteProjectManifests(id int64, last, outgoing string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET last_manifest = ?, outgoing_manifest = ? WHERE id = ?`, last, outgoing, id)
	return err
}

func (db *Database) SetRemoteProjectOutgoingManifest(id int64, outgoing string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET outgoing_manifest = ? WHERE id = ?`, outgoing, id)
	return err
}

// UpdateRemoteProjectServerURLByOwner updates the server_url for all remote projects
// belonging to projects owned by the given ownerID. This is called when the owner's
// network mode changes (LAN â†” internet/Tailcat) so that any local remote-project rows
// (e.g., bridge mirrors) reflect the current reachable endpoint. When tailcatAddr is
// non-empty, tailcat_addr/tailcat_port are also persisted so clientFor's tunnel gate
// (tailcat_addr != "") is satisfied after a mode switch.
func (db *Database) UpdateRemoteProjectServerURLByOwner(ownerID int64, newServerURL string, tailcatAddr string, tailcatPort int) error {
	_, err := db.conn.Exec(
		`UPDATE remote_projects
		 SET server_url = ?,
		     tailcat_addr = ?, tailcat_port = ?
		 WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)
		   AND is_bridge = 1`,
		newServerURL, tailcatAddr, tailcatPort, ownerID,
	)
	return err
}

// TouchRemoteProjectLastSeen stamps the local clock on a remote-project row,
// marking that this node just completed a real exchange with the peer. It
// deliberately takes no time argument: presence is a claim about this node's
// own behaviour and can never be written from a remote-supplied value
// (T-22-03-01). Callers must invoke it only on paths downstream of a
// completed network round trip (D-19: activity-derived, no heartbeat).
func (db *Database) TouchRemoteProjectLastSeen(id int64) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET last_seen_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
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

// AddTrashItem registers a file that was moved into a project trash.
func (db *Database) AddTrashItem(item TrashItem) (int64, error) {
	result, err := db.conn.Exec(
		`INSERT INTO trash_items (project_id, user_id, remote_project_id, original_path, trash_path, original_hash, size)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		item.ProjectID, item.UserID, item.RemoteProjectID, item.OriginalPath, item.TrashPath, item.OriginalHash, item.Size,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

const trashItemColumns = `id, project_id, user_id, remote_project_id, original_path, trash_path, original_hash, size, trashed_at, restored_at, purged_at`

func scanTrashItems(rows *sql.Rows) []TrashItem {
	items := []TrashItem{}
	for rows.Next() {
		var it TrashItem
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
			&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
			continue
		}
		items = append(items, it)
	}
	return items
}

// ListTrashItems returns the live trash entries visible to a user, newest
// first. remoteProjectID scopes to one shared project; pass 0 for all of them.
func (db *Database) ListTrashItems(userID, remoteProjectID int64) ([]TrashItem, error) {
	query := `SELECT ` + trashItemColumns + ` FROM trash_items
		WHERE user_id = ? AND restored_at IS NULL AND purged_at IS NULL`
	args := []interface{}{userID}
	if remoteProjectID > 0 {
		query += ` AND remote_project_id = ?`
		args = append(args, remoteProjectID)
	}
	query += ` ORDER BY trashed_at DESC, id DESC`

	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
}

// GetTrashItem retrieves one entry by id.
func (db *Database) GetTrashItem(id int64) (*TrashItem, error) {
	row := db.conn.QueryRow(`SELECT `+trashItemColumns+` FROM trash_items WHERE id = ?`, id)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// ListTrashItemsForProject returns the live entries one user accumulated in one
// shared project, newest first. The project tab mounts the Papelera per project,
// and the browser only knows the owner's project id â€” which is exactly the
// project_id column, so this is the display filter on top of the user scope
// ListTrashItems already enforces.
func (db *Database) ListTrashItemsForProject(userID, projectID int64) ([]TrashItem, error) {
	rows, err := db.conn.Query(`SELECT `+trashItemColumns+` FROM trash_items
		WHERE user_id = ? AND project_id = ? AND restored_at IS NULL AND purged_at IS NULL
		ORDER BY trashed_at DESC, id DESC`, userID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
}

// GetTrashItemForUser retrieves one live entry, scoped to its owner in the same
// statement. The Papelera exposes ids, so a bare id read would let any signed-in
// user name another user's entry; scoping by (id, user_id) means a foreign id
// matches no row and the caller gets the same not-found answer as a wrong one.
func (db *Database) GetTrashItemForUser(id, userID int64) (*TrashItem, error) {
	row := db.conn.QueryRow(`SELECT `+trashItemColumns+` FROM trash_items
		WHERE id = ? AND user_id = ? AND restored_at IS NULL AND purged_at IS NULL`, id, userID)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// GetTrashItemByID retrieves one live entry by ID only (no user scoping).
// Used by owner-scoped handlers that verify ownership separately.
func (db *Database) GetTrashItemByID(id int64) (*TrashItem, error) {
	row := db.conn.QueryRow(`SELECT `+trashItemColumns+` FROM trash_items
		WHERE id = ? AND restored_at IS NULL AND purged_at IS NULL`, id)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// ListTrashItemsForOwner returns live trash entries for a specific project owned by the owner.
// The trash items have user_id = owner_id (the owner who deleted the file).
func (db *Database) ListTrashItemsForOwner(projectID int64) ([]TrashItem, error) {
	rows, err := db.conn.Query(`SELECT `+trashItemColumns+` FROM trash_items
		WHERE project_id = ? AND user_id = (SELECT owner_id FROM projects WHERE id = ?)
		  AND restored_at IS NULL AND purged_at IS NULL
		ORDER BY trashed_at DESC, id DESC`, projectID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
}

// ListAllTrashForOwner returns all live trash entries across all projects owned by the user.
func (db *Database) ListAllTrashForOwner(ownerID int64) ([]TrashItem, error) {
	rows, err := db.conn.Query(`SELECT `+trashItemColumns+` FROM trash_items
		WHERE user_id = ? AND restored_at IS NULL AND purged_at IS NULL
		ORDER BY trashed_at DESC, id DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
}

// MarkTrashItemRestored closes an entry whose file went back to its original
// location.
func (db *Database) MarkTrashItemRestored(id int64) error {
	_, err := db.conn.Exec(`UPDATE trash_items SET restored_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}

// MarkTrashItemPurged closes an entry whose file is gone from disk for good.
func (db *Database) MarkTrashItemPurged(id int64) error {
	_, err := db.conn.Exec(`UPDATE trash_items SET purged_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}

// ExpiredTrashItems returns the entries whose retention window has closed and
// that were neither restored nor purged yet.
func (db *Database) ExpiredTrashItems(maxAgeDays int) ([]TrashItem, error) {
	cutoff := time.Now().AddDate(0, 0, -maxAgeDays)
	rows, err := db.conn.Query(
		`SELECT `+trashItemColumns+` FROM trash_items
		 WHERE purged_at IS NULL AND restored_at IS NULL AND trashed_at < ? ORDER BY id`,
		cutoff,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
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

// GetProjectManifestCache returns the last computed manifest for a project
// (owner side), used as a baseline for fast incremental hashing.
func (db *Database) GetProjectManifestCache(projectID int64) (string, error) {
	var manifest string
	err := db.conn.QueryRow(`SELECT manifest FROM project_manifest_cache WHERE project_id = ?`, projectID).Scan(&manifest)
	if err != nil {
		return "", err
	}
	return manifest, nil
}

func (db *Database) SetProjectManifestCache(projectID int64, manifest string) error {
	_, err := db.conn.Exec(
		`INSERT INTO project_manifest_cache (project_id, manifest) VALUES (?, ?)
		 ON CONFLICT(project_id) DO UPDATE SET manifest = excluded.manifest, updated_at = CURRENT_TIMESTAMP`,
		projectID, manifest,
	)
	return err
}

// DeleteProjectManifestCache drops the cached manifest so the next preview /
// pull recomputes from disk (needed after out-of-band tree changes such as a
// snapshot restore).
func (db *Database) DeleteProjectManifestCache(projectID int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs), `DELETE FROM project_manifest_cache WHERE project_id = ?`, projectID)
	return err
}

// MarkRemoteProjectRevoked stamps revoked_at on a remote share, ending the
// collaborator-side entitlement every revoked_at-keyed gate reads
// (HasActiveRemoteProject, list/pull/push). Revoke, never purge: audit state
// survives. The variadic tx lets the contact-delete cascade (G-22.12-2-5) run
// it inside the single transaction that also removes memberships and invites.
func (db *Database) MarkRemoteProjectRevoked(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs), `UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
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

func (db *Database) CreateProject(name, description, storagePath string, ownerID int64) (*Project, error) {
	result, err := db.conn.Exec(
		`INSERT INTO projects (name, description, storage_path, owner_id) VALUES (?, ?, ?, ?)`,
		name, description, storagePath, ownerID,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &Project{
		ID:          id,
		Name:        name,
		Description: description,
		StoragePath: storagePath,
		OwnerID:     ownerID,
	}, nil
}

func (db *Database) GetProject(id int64) (*Project, error) {
	p := &Project{}
	var quota sql.NullInt64
	err := db.conn.QueryRow(
		`SELECT p.id, p.name, p.description, p.owner_id, u.username, p.storage_path, p.quota_bytes, p.storage_mode, p.created_at
		 FROM projects p JOIN users u ON p.owner_id = u.id WHERE p.id = ?`,
		id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &quota, &p.StorageMode, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	if quota.Valid {
		q := quota.Int64
		p.QuotaBytes = &q
	}

	db.conn.QueryRow(`SELECT COUNT(*) FROM project_members WHERE project_id = ?`, id).Scan(&p.MemberCount)
	return p, nil
}

func (db *Database) ListAllProjects() ([]Project, error) {
	rows, err := db.conn.Query(`SELECT id, name, description, owner_id, '', storage_path, quota_bytes, storage_mode, created_at, COALESCE(locked_until_synced, 0), 0, 0 FROM projects ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		var quota sql.NullInt64
		var locked int
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &quota, &p.StorageMode, &p.CreatedAt, &locked, &p.MemberCount, &p.PendingCount); err != nil {
			continue
		}
		p.LockedUntilSynced = locked != 0
		if quota.Valid {
			q := quota.Int64
			p.QuotaBytes = &q
		}
		projects = append(projects, p)
	}
	return projects, nil
}

func (db *Database) ListProjects(userID int64) ([]Project, error) {
	rows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at,
		 COALESCE(p.locked_until_synced, 0),
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 WHERE p.owner_id = ? OR p.id IN (SELECT project_id FROM project_members WHERE user_id = ?)
		 ORDER BY p.created_at DESC`,
		userID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []Project
	for rows.Next() {
		var p Project
		var quota sql.NullInt64
		var locked int
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &quota, &p.StorageMode, &p.CreatedAt, &locked, &p.MemberCount, &p.PendingCount); err != nil {
			continue
		}
		p.LockedUntilSynced = locked != 0
		if quota.Valid {
			q := quota.Int64
			p.QuotaBytes = &q
		}
		projects = append(projects, p)
	}
	return projects, nil
}

// CancelProjectParking removes the in-flight parking rows of a project. It is
// the DB half of the hosted-copy delete (D-19): the sender's workspace copy is
// preserved (INV-07), so "returned to sender" means the sender can re-enqueue
// a fresh change from that copy; no parked row survives to be delivered into a
// project that no longer exists.
func (db *Database) CancelProjectParking(projectID int64) (int64, error) {
	res, err := db.conn.Exec(`DELETE FROM parking WHERE project_id = ? AND state IN ('parked','delivered')`, projectID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return n, err
}

func (db *Database) DeleteProject(id int64) error {
	if _, err := db.conn.Exec(`DELETE FROM project_members WHERE project_id = ?`, id); err != nil {
		return err
	}
	if _, err := db.conn.Exec(`DELETE FROM project_invites WHERE project_id = ?`, id); err != nil {
		return err
	}
	// D-19: a deleted project must not leave parked changes behind.
	if _, err := db.CancelProjectParking(id); err != nil {
		return err
	}
	_, err := db.conn.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

func (db *Database) AddProjectMember(projectID, userID int64, folderPath, access string) error {
	_, err := db.conn.Exec(
		`INSERT OR REPLACE INTO project_members (project_id, user_id, folder_path, access) VALUES (?, ?, ?, ?)`,
		projectID, userID, folderPath, access,
	)
	return err
}

func (db *Database) EnsureUserExists(projectID int64, folderPath, access string) (int64, error) {
	var userID int64
	err := db.conn.QueryRow(
		`SELECT user_id FROM project_members WHERE project_id = ? AND folder_path = ? AND access = ? LIMIT 1`,
		projectID, folderPath, access,
	).Scan(&userID)
	if err == nil {
		return userID, nil
	}

	username := fmt.Sprintf("collab_%d_%d", projectID, time.Now().UnixNano())
	password := generateRandomPassword()
	quotaBytes := int64(107374182400)

	user, err := db.CreateUser(username, password, "user", quotaBytes)
	if err != nil {
		return 0, err
	}
	return user.ID, nil
}

// RemoveProjectMember removes a collaborator's membership (the owner-side
// "Revocar" path, 22.10 D-14) with optional per-surface cleanup. The variadic
// tx lets the contact-delete cascade (G-22.12-2-5) execute it inside the same
// transaction as the remote-row revoke and the invite cancel.
func (db *Database) RemoveProjectMember(projectID, userID int64, opts *RevokeCleanupOptions, txs ...*sql.Tx) error {
	// Default to no cleanup if options not provided (backward compatible)
	if opts == nil {
		opts = &RevokeCleanupOptions{}
	}
	tx := firstTx(txs)

	// Perform cleanup actions BEFORE removing the membership
	// This ensures we can still query by user_id for the cleanup

	// 1. Cleanup pending_changes (owner's side): changes submitted by the member
	if opts.PendingChanges {
		if _, err := db.exec(tx,
			`DELETE FROM parking WHERE source = 'pending_changes' AND project_id = ? AND user_id = ?`,
			projectID, userID,
		); err != nil {
			return err
		}
	}

	// 2. Cleanup incoming_changes (collaborator's side): changes received by the member
	if opts.IncomingChanges {
		// Find the remote_project_id for this member in this project.
		// The remote_projects row for a collaborator has username = the
		// collaborator's username.
		subquery := `SELECT id FROM remote_projects
			WHERE project_id = ? AND username = (SELECT username FROM users WHERE id = ?)`
		if _, err := db.exec(tx,
			`DELETE FROM parking WHERE source = 'incoming_changes' AND remote_project_id IN (`+subquery+`)`,
			projectID, userID,
		); err != nil {
			return err
		}
	}

	// 3. Revoke exclusions created by this user
	if opts.Exclusions {
		_, err := db.exec(tx,
			`UPDATE project_exclusions SET reverted_at = CURRENT_TIMESTAMP WHERE project_id = ? AND created_by = ?`,
			projectID, userID,
		)
		if err != nil {
			return err
		}
	}

	// Finally, remove the project membership
	_, err := db.exec(tx,
		`DELETE FROM project_members WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	)
	return err
}

// TransferProjectOwnership atomically transfers project ownership from current owner to a collaborator.
// This runs in a transaction to ensure atomicity.
// It updates the projects.owner_id and the project_members access levels,
// and logs the transfer in activity_log.
func (db *Database) TransferProjectOwnership(projectID, currentOwnerID, newOwnerID int64) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Verify current owner
	var ownerID int64
	err = tx.QueryRow(`SELECT owner_id FROM projects WHERE id = ?`, projectID).Scan(&ownerID)
	if err != nil {
		return err
	}
	if ownerID != currentOwnerID {
		return ErrNotProjectOwner
	}

	// Verify new owner is a collaborator with rw access
	var access string
	err = tx.QueryRow(
		`SELECT access FROM project_members WHERE project_id = ? AND user_id = ?`,
		projectID, newOwnerID,
	).Scan(&access)
	if err != nil {
		return err
	}
	if access != "rw" {
		return ErrNotCollaborator
	}

	// Atomic swap:
	// 1. Demote current owner to rw (add to project_members if not exists, or update)
	_, err = tx.Exec(
		`INSERT INTO project_members (project_id, user_id, folder_path, access)
		 VALUES (?, ?, '/', 'rw')
		 ON CONFLICT(project_id, user_id, folder_path) DO UPDATE SET access = 'rw'`,
		projectID, currentOwnerID,
	)
	if err != nil {
		return err
	}

	// 2. Promote new owner to owner in projects table
	_, err = tx.Exec(
		`UPDATE projects SET owner_id = ? WHERE id = ?`,
		newOwnerID, projectID,
	)
	if err != nil {
		return err
	}

	// 3. Update new owner's access to 'owner' in project_members
	_, err = tx.Exec(
		`UPDATE project_members SET access = 'owner' WHERE project_id = ? AND user_id = ? AND folder_path = '/'`,
		projectID, newOwnerID,
	)
	if err != nil {
		return err
	}

	// 4. Log activity
	_, err = tx.Exec(
		`INSERT INTO activity_log (user_id, action, path, details) VALUES (?, 'ownership_transferred', ?, ?)`,
		currentOwnerID, strconv.FormatInt(projectID, 10),
		"Propiedad transferida a usuario ID "+strconv.FormatInt(newOwnerID, 10),
	)
	if err != nil {
		return err
	}

	return tx.Commit()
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
			pc.user_id, COALESCE(pc.author_did,'')
		 FROM parking pc
		 JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.project_id = ? AND pc.raw_status = 'pending'
		 ORDER BY pc.created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer pendingRows.Close()

	for pendingRows.Next() {
		var change ChangeRow
		var action, targetPath, details, status, state, contentHash, sourceInstance, instanceName, username, displayName string
		var authorID int64
		var authorDID string
		if err := pendingRows.Scan(&change.ChangeID, &action, &targetPath, &details, &status, &state, &contentHash,
			&sourceInstance, &instanceName, &username, &displayName, &authorID, &authorDID); err != nil {
			continue
		}

		change.Type = action // upload, delete, modify
		change.Path = targetPath
		change.Status = status
		change.State = state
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
			change.AllowedActions = []string{"accept", "reject"}
			change.DefaultAction = "accept"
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
				if change.Conflict {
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
func (db *Database) GetProjectMembers(projectID, viewerID int64) ([]ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username,
		        COALESCE(c.display_name, u.display_name, u.username) as display_name,
		        pm.folder_path, pm.access
		 FROM project_members pm
		 JOIN users u ON pm.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = pm.user_id
		 WHERE pm.project_id = ? AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		 UNION
		 SELECT 0, p.id, p.owner_id, u.username,
		        COALESCE(c2.display_name, u.display_name, u.username) as display_name,
		        '/', 'owner'
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 LEFT JOIN contacts c2 ON c2.local_user_id = ? AND c2.remote_user_id = p.owner_id
		 WHERE p.id = ? AND p.owner_id NOT IN (SELECT user_id FROM project_members WHERE project_id = ?)`,
		viewerID, projectID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%", viewerID, projectID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.DisplayName, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		members = append(members, m)
	}
	return members, nil
}

// GetKnownMembers returns the users of the owner's OTHER projects who are
// not yet members of excludeProjectID: the quick-invite candidates for the
// "Conexiones viables" hub (R22-07). Scoped to projects where the caller IS
// the owner (T-22-12-02); the caller himself and every current member of the
// consulted project are excluded. A user present in several of the owner's
// projects appears once, with the first project in name order as origin.
// ProjectRef identifica un proyecto dentro de las conexiones del owner.
type ProjectRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// KnownConnection agrega para el dashboard "Mis conexiones" (22-20) lo que el
// owner ya conoce: los usuarios que colaboran en ALGUNO de sus proyectos,
// // lo resume por usuario. OriginProjects son los proyectos donde ya
// trabaja; Targets son los proyectos del owner donde aÃºn no es miembro y no
// tiene invitaciÃ³n pendiente â€” los Ãºnicos a los que tiene sentido invitarlo.
type KnownConnection struct {
	UserID         int64        `json:"user_id"`
	Username       string       `json:"username"`
	DisplayName    string       `json:"display_name"`
	LastActivity   *time.Time   `json:"last_activity,omitempty"`
	OriginProjects []ProjectRef `json:"origin_projects"`
	Targets        []ProjectRef `json:"targets"`
}

// GetKnownConnections devuelve el agregado cross-proyecto del owner. A
// diferencia de GetKnownMembers (scoped a un proyecto), aquÃ­ no hay un
// "proyecto consultado": se devuelven TODOS los proyectos donde el usuario ya
// es miembro (orÃ­genes) y todos los del owner donde todavÃ­a se le puede
// invitar (destinos, ya filtrando invitaciones pendientes y no-miembros).
func (db *Database) GetKnownConnections(ownerID int64) ([]KnownConnection, error) {
	// Los candidatos salen de las membresÃ­as en proyectos del owner, pero los
	// proyectos donde aÃºn NO es miembro no aparecen en project_members: hace
	// falta el CROSS JOIN contra la lista completa de proyectos del owner, o
	// los destinos saldrÃ­an siempre vacÃ­os.
	rows, err := db.conn.Query(
		`WITH owner_projects AS (
		     SELECT id, name FROM projects WHERE owner_id = ?
		 ),
		 candidates AS (
		     SELECT DISTINCT pm.user_id
		     FROM project_members pm
		     JOIN owner_projects op ON op.id = pm.project_id
		     JOIN users u ON u.id = pm.user_id
		     WHERE pm.user_id != ?
		       AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		 )
		 SELECT c.user_id, u.username, COALESCE(u.display_name, ''), op.id, op.name,
		        EXISTS (SELECT 1 FROM project_members pm2
		                WHERE pm2.project_id = op.id AND pm2.user_id = c.user_id),
		        EXISTS (SELECT 1 FROM project_invites pi
		                WHERE pi.project_id = op.id AND pi.target_user_id = c.user_id
		                  AND pi.used = 0 AND pi.expires_at > datetime('now')),
		        (SELECT a.created_at FROM activity_log a
		         WHERE a.user_id = c.user_id ORDER BY a.created_at DESC LIMIT 1)
		 FROM candidates c
		 JOIN users u ON u.id = c.user_id
		 CROSS JOIN owner_projects op
		 ORDER BY 8 DESC, COALESCE(u.display_name, u.username) COLLATE NOCASE, op.name COLLATE NOCASE`,
		ownerID, ownerID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byUser := map[int64]*KnownConnection{}
	var order []int64
	for rows.Next() {
		var (
			userID      int64
			username    string
			displayName string
			projID      int64
			projName    string
			isMember    bool
			hasPending  bool
			last        *time.Time
		)
		if err := rows.Scan(&userID, &username, &displayName, &projID, &projName, &isMember, &hasPending, &last); err != nil {
			continue
		}
		conn, ok := byUser[userID]
		if !ok {
			conn = &KnownConnection{
				UserID:         userID,
				Username:       username,
				DisplayName:    displayName,
				LastActivity:   last,
				OriginProjects: []ProjectRef{},
				Targets:        []ProjectRef{},
			}
			byUser[userID] = conn
			order = append(order, userID)
		}
		ref := ProjectRef{ID: projID, Name: projName}
		if isMember {
			conn.OriginProjects = append(conn.OriginProjects, ref)
		} else if !hasPending {
			// Invitable: no es miembro todavÃ­a y no tiene una invitaciÃ³n
			// pendiente viva sobre ese proyecto.
			conn.Targets = append(conn.Targets, ref)
		}
	}

	conns := make([]KnownConnection, 0, len(order))
	for _, id := range order {
		conns = append(conns, *byUser[id])
	}
	return conns, nil
}

// LastActivity se resuelve con un subquery correlado sobre activity_log
// (Ã­ndice v33) en vez de MAX(created_at): MAX pierde el tipo declarado
// DATETIME y el driver no lo convierte a time.Time al escanear. NULL
// significa que el usuario todavÃ­a no registrÃ³ actividad.
func (db *Database) GetKnownMembers(ownerID, excludeProjectID int64) ([]KnownMember, error) {
	rows, err := db.conn.Query(
		`SELECT u.id, u.username,
		        COALESCE(c.display_name, u.display_name, u.username) as display_name,
		        p.id, p.name,
		        (SELECT a.created_at FROM activity_log a
		          WHERE a.user_id = u.id ORDER BY a.created_at DESC LIMIT 1)
		 FROM project_members pm
		 JOIN users u ON pm.user_id = u.id
		 JOIN projects p ON p.id = pm.project_id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = u.id
		 WHERE p.owner_id = ?
		   AND pm.user_id != ?
		   AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		   AND pm.user_id NOT IN (SELECT user_id FROM project_members WHERE project_id = ?)
		   AND pm.user_id NOT IN (
		       SELECT pi.target_user_id FROM project_invites pi
		       WHERE pi.project_id = ? AND pi.target_user_id IS NOT NULL
		         AND pi.used = 0 AND pi.expires_at > datetime('now'))
		 ORDER BY 6 DESC, display_name COLLATE NOCASE, p.name COLLATE NOCASE`,
		ownerID, ownerID, ownerID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%", excludeProjectID, excludeProjectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []KnownMember
	seen := map[int64]bool{}
	for rows.Next() {
		var m KnownMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.ProjectID, &m.ProjectName, &m.LastActivity); err != nil {
			continue
		}
		if seen[m.UserID] {
			continue
		}
		seen[m.UserID] = true
		members = append(members, m)
	}
	return members, nil
}

func (db *Database) GetUserProjects(userID int64) ([]ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username, COALESCE(u.display_name, ''), pm.folder_path, pm.access
		 FROM project_members pm JOIN users u ON pm.user_id = u.id
		 WHERE pm.user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.DisplayName, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		members = append(members, m)
	}
	return members, nil
}

func (db *Database) IsProjectOwner(projectID, userID int64) bool {
	var count int
	db.conn.QueryRow(`SELECT COUNT(*) FROM projects WHERE id = ? AND owner_id = ?`, projectID, userID).Scan(&count)
	return count > 0
}

// GetProjectMember returns the member row for a user in a project, or an error
// if the user is not a member (also used to detect revoked members). Cuando el
// usuario tiene varias filas (p.ej. ro en "/" y rw en "/footage") se prefiere
// la fila rw, que es la mas permisiva y la que gates handlePush.
func (db *Database) GetProjectMember(projectID, userID int64) (*ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username, pm.folder_path, pm.access
		 FROM project_members pm JOIN users u ON pm.user_id = u.id
		 WHERE pm.project_id = ? AND pm.user_id = ?`,
		projectID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var best *ProjectMember
	for rows.Next() {
		m := &ProjectMember{}
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		if best == nil || m.Access == "rw" {
			best = m
			if m.Access == "rw" {
				break
			}
		}
	}
	if best == nil {
		return nil, sql.ErrNoRows
	}
	return best, nil
}

func (db *Database) CheckProjectAccess(userID, projectID int64, folderPath string, writeMode bool) bool {
	if db.IsProjectOwner(projectID, userID) {
		return true
	}

	// Normalize folderPath to have leading slash for consistent comparison
	// with project_members.folder_path which always has a leading slash.
	if folderPath != "" && !strings.HasPrefix(folderPath, "/") {
		folderPath = "/" + folderPath
	}

	rows, err := db.conn.Query(
		`SELECT folder_path, access FROM project_members WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	)
	if err != nil {
		return false
	}
	defer rows.Close()

	// Un miembro puede tener varias filas (p.ej. ro sobre "/" y rw sobre
	// "/footage"). El acceso es el mas permisivo: rw gana sobre ro, y una
	// coincidencia en una carpeta mas específica no anula una rw en una
	// carpeta padre. Recorremos todas y solo denegamos si ninguna fila
	// concede acceso.
	granted := false
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.FolderPath, &m.Access); err != nil {
			continue
		}

		match := false
		if folderPath == m.FolderPath || folderPath == "" {
			match = true
		} else {
			// Check if folderPath is inside m.FolderPath (handle root "/" specially)
			if m.FolderPath == "/" {
				match = strings.HasPrefix(folderPath, "/")
			} else if len(folderPath) > len(m.FolderPath) && folderPath[:len(m.FolderPath)] == m.FolderPath && folderPath[len(m.FolderPath)] == '/' {
				match = true
			}
		}
		if !match {
			continue
		}

		if !writeMode || m.Access == "rw" {
			granted = true
			// rw es permisivo total: no hay mas que comprobar.
			if m.Access == "rw" {
				return true
			}
		}
	}

	return granted
}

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
func (db *Database) GetBridgeState(projectID int64) (*BridgeState, error) {
	row := db.conn.QueryRow(`SELECT project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at FROM bridge_state WHERE project_id = ? AND remote_project_id IS NULL ORDER BY id LIMIT 1`, projectID)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// SetBridgeState creates or updates the OWNER-side bridge state for a
// project (the row with no remote scope). UPDATE-first because NULL never
// matches an ON CONFLICT target: at most one unscoped row per project may
// exist, and the ORDER BY id in GetBridgeState keeps the oldest if one ever
// slips through a concurrent double-enable.
func (db *Database) SetBridgeState(state *BridgeState) error {
	res, err := db.conn.Exec(
		`UPDATE bridge_state SET
		 bridge_instance_id = ?,
		 last_owner_manifest = ?,
		 last_bridge_manifest = ?,
		 local_project_id = ?,
		 last_sync_at = ?
		 WHERE project_id = ? AND remote_project_id IS NULL`,
		state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.LastSyncAt,
		state.ProjectID,
	)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		return nil
	}
	_, err = db.conn.Exec(
		`INSERT INTO bridge_state (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
		 VALUES (?, ?, ?, ?, ?, NULL, ?)`,
		state.ProjectID, state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.LastSyncAt,
	)
	return err
}

// GetBridgeStateByRemote returns the bridge state owned by one
// remote_projects row (22.11-02 v39 row scope, F-04). Two rows sharing the
// owner's project id on different servers resolve to different state rows;
// a row with no state yet yields sql.ErrNoRows and the caller creates it.
// No project_id fallback: falling back would re-merge the two rows this
// scope exists to separate.
func (db *Database) GetBridgeStateByRemote(remoteID int64) (*BridgeState, error) {
	row := db.conn.QueryRow(`SELECT project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at FROM bridge_state WHERE remote_project_id = ?`, remoteID)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// GetBridgeStateForServing resolves the state a bridge SERVES to
// collaborators pulling project_id (22.11-02/F-04 follow-through of the row
// scope: handleBridgePull used to read the owner-keyed row, which the pull
// loop no longer maintains). Owner nodes keep serving their own unscoped row
// (written once by handleBridgeEnable); bridge nodes serve the newest live
// mirror registration for the owner project. sql.ErrNoRows when neither
// exists and the caller answers accordingly.
func (db *Database) GetBridgeStateForServing(ownerProjectID int64) (*BridgeState, error) {
	if state, err := db.GetBridgeState(ownerProjectID); err == nil {
		return state, nil
	}
	row := db.conn.QueryRow(
		`SELECT b.project_id, b.bridge_instance_id, b.last_owner_manifest, b.last_bridge_manifest, b.local_project_id, b.remote_project_id, b.last_sync_at
		 FROM bridge_state b JOIN remote_projects r ON r.id = b.remote_project_id
		 WHERE b.project_id = ? AND r.is_bridge = 1 AND r.revoked_at IS NULL
		 ORDER BY b.id DESC LIMIT 1`,
		ownerProjectID,
	)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// SetBridgeStateRemote creates or updates the bridge state of one
// remote_projects row, keyed by remote_project_id (upsert on the v39 unique
// index). project_id keeps carrying the owner's project id so owner-side
// readers (bridge.go, keyed by local project) still see a familiar value;
// client-side readers must use GetBridgeStateByRemote. A zero remote id is
// refused: NULL never matches the conflict target and would pile up
// duplicate unscoped rows.
func (db *Database) SetBridgeStateRemote(state *BridgeState) error {
	if state.RemoteProjectID == 0 {
		return fmt.Errorf("bridge_state: remote scope required (got 0)")
	}
	_, err := db.conn.Exec(
		`INSERT INTO bridge_state (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(remote_project_id) DO UPDATE SET
		 project_id = excluded.project_id,
		 bridge_instance_id = excluded.bridge_instance_id,
		 last_owner_manifest = excluded.last_owner_manifest,
		 last_bridge_manifest = excluded.last_bridge_manifest,
		 local_project_id = excluded.local_project_id,
		 last_sync_at = excluded.last_sync_at`,
		state.ProjectID, state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.RemoteProjectID, state.LastSyncAt,
	)
	return err
}

// LocalMirrorProjectID resolves the local mirror project serving one remote
// row through its remote-scoped bridge state (0 when the row is a direct
// share with no mirror registration). Purge and cache invalidation scope
// their local-space deletes to this id, never to the owner's project id.
func (db *Database) LocalMirrorProjectID(remoteID int64) int64 {
	state, err := db.GetBridgeStateByRemote(remoteID)
	if err != nil || state == nil {
		return 0
	}
	return state.LocalProjectID
}
func (db *Database) EnqueueBridgePush(projectID int64, sourceInstanceID, targetInstanceID string, payload string, legacyID int64, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	_, err := db.exec(firstTx(txs),
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', ?, ?, ?, 0, ?, ?, 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, targetInstanceID, sourceInstanceID, payload,
		now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), legacyID,
	)
	return err
}

// EnqueueOwnerPush registers a pending owner->collaborator shipment marker in
// parking so the UI can show that an "Enviar" is in transit until the
// collaborator pulls. The marker's identity is (project, member user id), not
// the remote_projects row: the owner keeps no remote_projects row for its own
// projects, and pulls from other projects must not acknowledge this marker.
// Re-sending replaces the previous marker instead of accumulating rows.
func (db *Database) EnqueueOwnerPush(projectID, memberUserID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'owner_push' AND project_id = ?
			    AND legacy_source = 'owner_push' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'owner_push', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'owner_push', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), payload,
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ClearOwnerPush removes the pending owner->collaborator marker once the
// collaborator has pulled (received) the project. Scoped by project so a pull
// of a different project cannot clear it, and by legacy_id (member user id) so
// one collaborator never acknowledges another collaborator's marker.
func (db *Database) ClearOwnerPush(projectID, memberUserID int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`DELETE FROM parking
		  WHERE source = 'owner_push' AND project_id = ?
		    AND legacy_source = 'owner_push' AND legacy_id = ?`,
		projectID, memberUserID,
	)
	return err
}

// OwnerPushEntry is a minimal projection of an owner->collaborator shipment
// stored in the parking table (source='owner_push').
type OwnerPushEntry struct {
	ID          int64
	State       string
	RawStatus   string
	CreatedAt   string
	MemberID    int64
	Recipient   string
	Payload     string
	Attempts    int
	NextRetryAt string
	ExpiresAt   string
}

// ListOwnerPushEntries returns the pending owner->collaborator shipments for a
// project so the parking read model can surface them.
func (db *Database) ListOwnerPushEntries(projectID int64) ([]OwnerPushEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, state, raw_status, created_at, legacy_id,
		        COALESCE(recipient,''), COALESCE(payload,''), attempts,
		        COALESCE(next_retry_at,''), COALESCE(expires_at,'')
		 FROM parking WHERE source = 'owner_push' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OwnerPushEntry
	for rows.Next() {
		var e OwnerPushEntry
		if err := rows.Scan(&e.ID, &e.State, &e.RawStatus, &e.CreatedAt, &e.MemberID,
			&e.Recipient, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// BridgeQueueEntry is a minimal projection of a bridge-queue parking row
// (source='bridge_queues') used by the due selector for retry scheduling.
type BridgeQueueEntry struct {
	ID                int64
	ProjectID         int64
	SourceInstanceID  string
	TargetInstanceID  string
	Direction         string
	Payload           string
	State             string
	Attempts          int
	NextRetryAt       string
	ExpiresAt         string
	CreatedAt         string
	ForwardedChangeID int64
}

// GetDueInbox returns pending_inbox parking rows due for retry: in-transit
// state, locally originated (origin_local=1), next_retry_at <= now, and not
// yet expired. Ordered by next_retry_at ascending. Rows already handed off
// (`delivered`) are excluded — they await the recipient's ack (D-07/WR-01) and
// must not be returned to the worker on every tick.
func (db *Database) GetDueInbox(limit int) []InboxEntry {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at,
		        expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		   FROM parking
		  WHERE source = 'pending_inbox' AND origin_local = 1
		    AND state = 'parked'
		    AND datetime(next_retry_at) <= datetime(?)
		    AND datetime(expires_at) > datetime(?)
		  ORDER BY datetime(next_retry_at) ASC
		  LIMIT ?`,
		now, now, limit,
	)
	if err != nil {
		return nil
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
	return out
}

// GetDueBridge returns bridge_queues parking rows due for retry.
// Only returns direction='to_authority' (collaborator -> owner) items;
// direction='to_collaborator' (owner -> collaborator) items are served
// via handleBridgePull and never forwarded.
func (db *Database) GetDueBridge() []BridgeQueueEntry {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, state, attempts, next_retry_at, expires_at, created_at, forwarded_change_id
 		   FROM parking
 		  WHERE source = 'bridge_queues' AND origin_local = 1
 		    AND direction = 'to_authority'
 		    AND state = 'parked'
 		    AND datetime(next_retry_at) <= datetime(?)
 		    AND datetime(expires_at) > datetime(?)
 		  ORDER BY datetime(next_retry_at) ASC`,
		now, now,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []BridgeQueueEntry
	for rows.Next() {
		var e BridgeQueueEntry
		var fwdChangeID sql.NullInt64
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.SourceInstanceID, &e.TargetInstanceID, &e.Direction, &e.Payload, &e.State, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt, &fwdChangeID); err != nil {
			continue
		}
		if fwdChangeID.Valid {
			e.ForwardedChangeID = fwdChangeID.Int64
		}
		out = append(out, e)
	}
	return out
}

// RequeueBridgeForProject makes parked to_authority bridge rows immediately
// due again. A 423 lock rejection sets next_retry_at to a parkingBackoff slot;
// clearing the lock must not leave the queued change waiting up to an hour for
// the next scheduled retry. Only state is changed — attempts are kept so the
// backoff history remains auditable.
func (db *Database) RequeueBridgeForProject(projectID int64) (int, error) {
	res, err := db.conn.Exec(
		`UPDATE parking
		    SET next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		  WHERE source = 'bridge_queues' AND origin_local = 1
		    AND direction = 'to_authority' AND state = 'parked'
		    AND project_id = ?`,
		time.Now().UTC().Format(time.RFC3339), projectID,
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// ExpireParkingShipments marks expired the delivery-queue rows whose TTL has
// passed. Only send sources (pending_inbox, bridge_queues, owner_push,
// server_pending) are touched; review queues (pending_changes,
// incoming_changes) are never expired. server_pending carries a TTL and is
// projected in Pendientes, so an unreachable bridge must not pin it there
// forever.
func (db *Database) ExpireParkingShipments() (int, error) {
	res, err := db.conn.Exec(
		`UPDATE parking
		 SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		   WHERE state IN ('parked', 'delivered')
		     AND source IN ('pending_inbox', 'bridge_queues', 'owner_push', 'server_pending')
		     AND datetime(expires_at) <= datetime('now')`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// IncrementParkingAttempt increments the attempt counter and reschedules the
// next retry for a parking row. Generic across all parking sources.
func (db *Database) IncrementParkingAttempt(id int64, source string, nextRetry string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		nextRetry, id, source,
	)
	return err
}

// MarkParkingExpired marks a parking row expired. Generic across all parking
// sources.
func (db *Database) MarkParkingExpired(id int64, source string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		id, source,
	)
	return err
}

// EnqueueBridgePull adds a pull request to the bridge queue for later forwarding.
func (db *Database) EnqueueBridgePull(projectID int64, sourceInstanceID, targetInstanceID, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	_, err := db.exec(firstTx(txs),
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (?, 'bridge_queues', 'to_collaborator', 'change', 'parked', 'queued', ?, ?, ?, 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, targetInstanceID, sourceInstanceID, payload,
		now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339),
	)
	return err
}

// GetQueuedBridgeItems returns items ready for forwarding (queued, attempts < max, direction=up).
func (db *Database) GetQueuedBridgeItems(maxAttempts int) ([]BridgeQueue, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, payload, raw_status, attempts, created_at, delivered_at
		 FROM parking
		 WHERE source = 'bridge_queues' AND state = 'parked' AND raw_status = 'queued'
		   AND direction = 'to_authority' AND attempts < ?
		 ORDER BY created_at ASC`,
		maxAttempts,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []BridgeQueue
	for rows.Next() {
		var q BridgeQueue
		var fwd sql.NullTime
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.SourceInstanceID, &q.TargetInstanceID, &q.Payload, &q.Status, &q.Attempts, &q.CreatedAt, &fwd); err != nil {
			continue
		}
		q.Direction = "up"
		if fwd.Valid {
			q.ForwardedAt = &fwd.Time
		}
		items = append(items, q)
	}
	return items, nil
}

// ListBridgeQueueForProject returns bridge queue items for one project
// with direction='to_authority' (collaborator -> owner), so the parking
// view can show queued/forwarded/failed. Direction='to_collaborator' items
// (owner -> collaborator force-push) are served via handleBridgePull and
// projected via ListBridgeToCollaborator instead.
func (db *Database) ListBridgeQueueForProject(projectID int64) ([]BridgeQueue, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, raw_status, attempts, created_at, delivered_at, expires_at, next_retry_at
		 FROM parking WHERE source = 'bridge_queues' AND direction = 'to_authority' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeQueue
	for rows.Next() {
		var q BridgeQueue
		var parkingDirection string
		var fwd sql.NullTime
		var expiresAt, nextRetryAt sql.NullString
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.SourceInstanceID, &q.TargetInstanceID, &parkingDirection, &q.Payload, &q.Status, &q.Attempts, &q.CreatedAt, &fwd, &expiresAt, &nextRetryAt); err != nil {
			continue
		}
		q.Direction = "down"
		if parkingDirection == "to_authority" {
			q.Direction = "up"
		}
		if fwd.Valid {
			q.ForwardedAt = &fwd.Time
		}
		if expiresAt.Valid {
			q.ExpiresAt = expiresAt.String
		}
		if nextRetryAt.Valid {
			q.NextRetryAt = nextRetryAt.String
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// MarkBridgeItemForwarded marks a queue item as forwarded.
func (db *Database) MarkBridgeItemForwarded(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'delivered', raw_status = 'forwarded', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// MarkBridgeItemAcked marks a queue item as acknowledged by the owner.
func (db *Database) MarkBridgeItemAcked(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'applied', raw_status = 'acked', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// IncrementBridgeItemAttempt increments the attempt counter for a queue item.
func (db *Database) IncrementBridgeItemAttempt(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// MarkBridgeItemFailed marks a queue item as permanently failed.
func (db *Database) MarkBridgeItemFailed(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'rejected', raw_status = 'failed', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// ResetFailedBridgeItems resets failed items back to 'queued' for retry,
// but only if they haven't exceeded maxAttempts. Called at startup to
// recover items that failed due to transient errors.
func (db *Database) ResetFailedBridgeItems(maxAttempts int) (int64, error) {
	res, err := db.conn.Exec(
		`UPDATE parking SET state = 'parked', raw_status = 'queued', updated_at = CURRENT_TIMESTAMP
		 WHERE source = 'bridge_queues' AND state = 'rejected' AND raw_status = 'failed' AND attempts < ?`,
		maxAttempts,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneBridgeQueues removes items older than TTL days.
func (db *Database) PruneBridgeQueues(ttlDays int) (int64, error) {
	res, err := db.conn.Exec(`DELETE FROM parking WHERE source = 'bridge_queues' AND created_at < datetime('now', ?)`, fmt.Sprintf("-%d days", ttlDays))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GetBridgeQueueStats returns counts by status for a project.
func (db *Database) GetBridgeQueueStats(projectID int64) (map[string]int, error) {
	rows, err := db.conn.Query(
		`SELECT raw_status, COUNT(*) FROM parking WHERE source = 'bridge_queues' AND project_id = ? GROUP BY raw_status`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make(map[string]int)
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			continue
		}
		stats[status] = count
	}
	return stats, nil
}

// BridgeToCollaboratorEntry is a minimal projection of a bridge queue item
// directed to a collaborator (source='bridge_queues', direction='to_collaborator').
type BridgeToCollaboratorEntry struct {
	ID           int64
	ProjectID    int64
	MemberUserID int64
	Paths        []string
	Manifest     string
	OpsJSON      string
	State        string
	RawStatus    string
	Attempts     int
	NextRetryAt  string
	ExpiresAt    string
	CreatedAt    string
}

// EnqueueBridgeToCollaborator inserts a bridge queue item directed to a
// collaborator (owner -> collaborator force push). The row is stored in
// parking with source='bridge_queues', direction='to_collaborator'. A unique
// constraint on (project_id, legacy_source='bridge_queues', legacy_id=memberUserID)
// ensures re-sending replaces the previous entry. Files are staged under
// StorageRoot/projects/<project>/.pending/<memberUserID>/ by the caller.
func (db *Database) EnqueueBridgeToCollaborator(projectID, memberUserID int64, paths []string, manifest string, opsJSON string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	var ops interface{}
	if opsJSON != "" {
		if err := json.Unmarshal([]byte(opsJSON), &ops); err != nil {
			ops = opsJSON // fallback to raw string
		}
	}
	payload, err := json.Marshal(map[string]interface{}{
		"paths":    paths,
		"manifest": manifest,
		"ops":      ops,
	})
	if err != nil {
		return err
	}
	write := func(tx *sql.Tx) error {
		// Unique constraint on (project_id, legacy_source, legacy_id) handles
		// replacement: delete existing first, then insert.
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'bridge_queues' AND project_id = ?
			    AND legacy_source = 'bridge_queues' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'bridge_queues', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), string(payload),
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ListBridgeToCollaborator returns bridge_queues/to_collaborator items for a
// project, for the parking projection. Includes expires_at and next_retry_at.
func (db *Database) ListBridgeToCollaborator(projectID int64) ([]BridgeToCollaboratorEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, legacy_id, payload, state, raw_status, attempts,
		        next_retry_at, expires_at, created_at
		 FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = ? ORDER BY id DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeToCollaboratorEntry
	for rows.Next() {
		var e BridgeToCollaboratorEntry
		var payload string
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberUserID, &payload, &e.State, &e.RawStatus, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt); err != nil {
			continue
		}
		var p struct {
			Paths    []string        `json:"paths"`
			Manifest string          `json:"manifest"`
			Ops      json.RawMessage `json:"ops"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err == nil {
			e.Paths = p.Paths
			e.Manifest = p.Manifest
			if len(p.Ops) > 0 {
				e.OpsJSON = string(p.Ops)
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EnqueueCollabServerPending creates a server_pending parking row on the
// collaborator side when pushing to a bridge. This is the local parking entry
// that tracks the push before it reaches the bridge. Source='server_pending',
// direction='to_authority', recipient='bridge'. Payload includes paths and
// optional bridge_queue_id (filled in after bridge responds).
func (db *Database) EnqueueCollabServerPending(projectID, remoteProjectID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'server_pending', 'to_authority', 'change', 'parked', 'queued', 'bridge', ?, ?, 0, ?, ?, 'server_pending', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("remote:%d", remoteProjectID), payload,
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), remoteProjectID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// UpdateCollabServerPendingBridgeQueueID updates the payload of a collaborator's
// server_pending entry with the bridge_queue_id returned by the bridge.
func (db *Database) UpdateCollabServerPendingBridgeQueueID(id int64, bridgeQueueID int64, txs ...*sql.Tx) error {
	write := func(tx *sql.Tx) error {
		// Read current payload
		var payload string
		err := db.conn.QueryRow(`SELECT payload FROM parking WHERE id = ? AND source = 'server_pending'`, id).Scan(&payload)
		if err != nil {
			return err
		}
		// Update payload with bridge_queue_id
		var p map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			p = make(map[string]interface{})
		}
		p["bridge_queue_id"] = bridgeQueueID
		newPayload, err := json.Marshal(p)
		if err != nil {
			return err
		}
		_, err = db.exec(tx,
			`UPDATE parking SET payload = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND source = 'server_pending'`,
			string(newPayload), id,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// GetBridgeQueuesByPaths returns bridge_queues items with direction='to_authority'
// that match the given path exactly. Used by the forward loop to correlate
// manifest delta with queued bridge items.
func (db *Database) GetBridgeQueuesByPaths(projectID int64, path string) ([]BridgeQueueEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, state, attempts, next_retry_at, expires_at, created_at
		   FROM parking
		  WHERE source = 'bridge_queues' AND direction = 'to_authority'
		    AND project_id = ? AND path = ?
		    AND state IN ('parked', 'delivered')
		  ORDER BY datetime(next_retry_at) ASC`,
		projectID, path,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeQueueEntry
	for rows.Next() {
		var e BridgeQueueEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.SourceInstanceID, &e.TargetInstanceID, &e.Direction, &e.Payload, &e.State, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetPendingChangeIDByPath returns the ID of a pending_changes entry for the
// given project and exact path. Used to correlate bridge_queues with the
// owner's pending_changes during forward loop.
func (db *Database) GetPendingChangeIDByPath(projectID int64, path string) (int64, error) {
	var id int64
	err := db.conn.QueryRow(
		`SELECT id FROM parking
		  WHERE source = 'pending_changes' AND project_id = ? AND path = ?
		  AND state IN ('parked', 'delivered')
		  ORDER BY created_at DESC LIMIT 1`,
		projectID, path,
	).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

// SetBridgeQueueForwardedChangeID sets the forwarded_change_id on a
// bridge_queues parking row, correlating it with the owner's pending_changes.
func (db *Database) SetBridgeQueueForwardedChangeID(queueID, changeID int64, txs ...*sql.Tx) error {
	write := func(tx *sql.Tx) error {
		_, err := db.exec(tx,
			`UPDATE parking SET forwarded_change_id = ?, updated_at = CURRENT_TIMESTAMP
			  WHERE id = ? AND source = 'bridge_queues'`,
			changeID, queueID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ServerPendingExpiry returns the expiry time for server_pending items.
// Uses the configured ParkingTTLDays but clamps to hours with a default of 2h
// for short-lived server-side pending entries. Returns RFC3339 formatted string.
func (db *Database) ServerPendingExpiry(now time.Time) string {
	days := db.ParkingTTLDays()
	hours := days * 24
	if hours < 2 {
		hours = 2
	}
	if hours > 72 {
		hours = 72
	}
	return now.UTC().Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

// EnqueueServerPending creates a server_pending parking row for owner->collaborator
// force-push via bridge. Uses unique constraint on (project_id, legacy_source='server_pending', legacy_id=memberUserID)
// so re-sending replaces the previous entry. Payload includes bridge_queue_id and paths.
func (db *Database) EnqueueServerPending(projectID, memberUserID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		// Unique constraint on (project_id, legacy_source, legacy_id) handles replacement
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'server_pending' AND project_id = ?
			    AND legacy_source = 'server_pending' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'server_pending', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'server_pending', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), payload,
			now.Format(time.RFC3339), db.ServerPendingExpiry(now), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ServerPendingEntry is a minimal projection of a server_pending parking row
// (source='server_pending') used by the parking read model.
type ServerPendingEntry struct {
	ID          int64
	State       string
	RawStatus   string
	CreatedAt   string
	MemberID    int64
	Recipient   string
	Payload     string
	Attempts    int
	NextRetryAt string
	ExpiresAt   string
}

// ListServerPending returns the pending server-side shipments for a project
// so the parking read model can surface them.
func (db *Database) ListServerPending(projectID int64) ([]ServerPendingEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, state, raw_status, created_at, legacy_id,
		        COALESCE(recipient,''), COALESCE(payload,''), attempts,
		        COALESCE(next_retry_at,''), COALESCE(expires_at,'')
		 FROM parking WHERE source = 'server_pending' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ServerPendingEntry
	for rows.Next() {
		var e ServerPendingEntry
		if err := rows.Scan(&e.ID, &e.State, &e.RawStatus, &e.CreatedAt, &e.MemberID,
			&e.Recipient, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// GetContacts returns all contacts for a local user.
func (db *Database) GetContacts(localUserID int64) ([]Contact, error) {
	rows, err := db.conn.Query(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE local_user_id = ? ORDER BY added_at DESC`,
		localUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []Contact
	for rows.Next() {
		var c Contact
		var did sql.NullString
		var serverURL sql.NullString
		var verifiedAt sql.NullString
		var kind sql.NullString
		var lastSeen sql.NullTime
		if err := rows.Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &did, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kind, &lastSeen, &c.AddedAt); err != nil {
			continue
		}
		if did.Valid {
			c.DID = did.String
		}
		if serverURL.Valid {
			c.ServerURL = serverURL.String
		}
		if verifiedAt.Valid {
			c.VerifiedAt = verifiedAt.String
		}
		if kind.Valid {
			c.Kind = kind.String
		}
		if c.Kind == "" {
			c.Kind = ContactKindUser
		}
		if lastSeen.Valid {
			c.LastSeen = &lastSeen.Time
		}
		contacts = append(contacts, c)
	}
	if contacts == nil {
		contacts = []Contact{}
	}
	return contacts, nil
}

// collabUsernameRe matches the machine-minted collaborator usernames
// (EnsureCollaboratorUser: collab_<projectID>_<nanos>) that must never
// overwrite a set display name (22.12-01, D-06, root of F-UAT-24a).
var collabUsernameRe = regexp.MustCompile(`^collab_\d+_\d+$`)

// isUsernameShaped reports whether s is a machine username rather than a
// human display name: exactly "operator" or collab_<digits>_<digits>.
// Exported for the server package (share from_name guards, rename
// validation, direct-add resolution — 22.12-10, G-22.12-1-2): the shape
// vocabulary stays single-sourced here.
func IsUsernameShaped(s string) bool {
	return s == "operator" || collabUsernameRe.MatchString(s)
}

// isUsernameShaped is the package-internal alias kept for the existing
// call sites below.
func isUsernameShaped(s string) bool {
	return IsUsernameShaped(s)
}

// ErrContactNameRejected marks a display-name write carrying a literal DID
// (did:ed25519:...) or a machine username (operator, collab_N_N). Rename
// callers map it to 400 with a fixed Spanish message (22.12-10, T-22.12-10-01);
// warn-only callers keep the stored name.
var ErrContactNameRejected = fmt.Errorf("display name rejected: DID or machine shape")

// RejectsDisplayNameShape reports whether name is one of the shapes a
// contact display name must never take (22.12-10, G-22.12-1-2): a literal
// DID string or a machine username. Single-sourced here so the rename PUT,
// the DID-paste create and the upsert guards all share one vocabulary.
func RejectsDisplayNameShape(name string) bool {
	n := strings.TrimSpace(name)
	return n != "" && (IsDIDShape(n) || IsUsernameShaped(n))
}

// effectiveDisplayName resolves the incoming display name against the stored
// one (22.12-01, D-06 4-cell matrix, tightened by 22.12-10 for G-22.12-1-2):
// a username-shaped incoming value never clobbers a name already set (pass
// "" so COALESCE keeps the stored value); a username- or DID-shaped incoming
// value is ALSO refused onto an empty stored name (keep "" so the neutral
// display fallback renders instead of a machine string — the old "placeholder
// beats blank" rule is what let from_name="operator" land verbatim on first
// accept, and a DID-shaped name must never be stored either); anything else
// keeps the existing incoming-wins behaviour (most-recent-wins, pinned by
// the v37/v38 tests).
func effectiveDisplayName(stored, incoming string) string {
	if incoming == "" {
		return ""
	}
	if isUsernameShaped(incoming) || IsDIDShape(incoming) {
		return ""
	}
	if stored == "" {
		return incoming
	}
	return incoming
}

// guardedDisplayName reads the stored display name for one contact row (by
// integer pair, or by DID when did != "") and resolves the incoming value
// through the D-06 matrix. A missing row counts as empty-stored.
func (db *Database) guardedDisplayName(localUserID, remoteUserID int64, did, incoming string) string {
	var stored sql.NullString
	if did != "" {
		_ = db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&stored)
	} else {
		_ = db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&stored)
	}
	return effectiveDisplayName(stored.String, incoming)
}

// UpsertContact creates or updates a contact by (local_user_id, remote_user_id).
// Returns the contact ID.
func (db *Database) UpsertContact(localUserID, remoteUserID int64, displayName, tailcatAddr, serverURL string) (int64, error) {
	result, err := db.conn.Exec(
		`INSERT INTO contacts (local_user_id, remote_user_id, display_name, tailcat_addr, server_url, last_seen)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(local_user_id, remote_user_id) DO UPDATE SET
		 display_name = COALESCE(NULLIF(excluded.display_name, ''), contacts.display_name),
		 tailcat_addr = COALESCE(NULLIF(excluded.tailcat_addr, ''), contacts.tailcat_addr),
		 server_url = COALESCE(NULLIF(excluded.server_url, ''), contacts.server_url),
		 last_seen = CURRENT_TIMESTAMP`,
		localUserID, remoteUserID, db.guardedDisplayName(localUserID, remoteUserID, "", displayName), tailcatAddr, serverURL,
	)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	// If it was an update, LastInsertId might be 0; fetch the actual ID
	if id == 0 {
		err = db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&id)
	}
	return id, err
}

// UpsertContactByDID creates or updates a contact by (local_user_id, did),
// the transport-agnostic identity key (D-01). Same ON CONFLICT idempotency
// shape as UpsertContact, extended to the did key via the v37 partial unique
// index (empty DIDs are excluded from that index, so they never collide).
// An empty did is rejected: unkeyed rows stay on the integer-pair path.
// The integer remote_user_id is unknowable on this path, so fresh rows take
// a negative placeholder that can never collide with real user ids.
func (db *Database) UpsertContactByDID(localUserID int64, did, displayName, tailcatAddr, serverURL string) (int64, error) {
	if did == "" {
		return 0, fmt.Errorf("UpsertContactByDID requires a non-empty DID")
	}
	var placeholder int64
	if err := db.conn.QueryRow(
		`SELECT COALESCE(MIN(remote_user_id), 0) - 1 FROM contacts WHERE local_user_id = ?`,
		localUserID,
	).Scan(&placeholder); err != nil {
		return 0, err
	}
	result, err := db.conn.Exec(
		`INSERT INTO contacts (local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, last_seen)
		 VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(local_user_id, did) WHERE did <> '' DO UPDATE SET
		 display_name = COALESCE(NULLIF(excluded.display_name, ''), contacts.display_name),
		 tailcat_addr = COALESCE(NULLIF(excluded.tailcat_addr, ''), contacts.tailcat_addr),
		 server_url = COALESCE(NULLIF(excluded.server_url, ''), contacts.server_url),
		 last_seen = CURRENT_TIMESTAMP`,
		localUserID, placeholder, did, db.guardedDisplayName(localUserID, 0, did, displayName), tailcatAddr, serverURL,
	)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	if id == 0 {
		err = db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&id)
	}
	return id, err
}

// IsDIDShape reports whether s carries the did:ed25519: identity shape
// (22.12-01, D-07): a non-empty suffix past the prefix. Callers tolerate a
// false here (absent or malformed DIDs skip the DID-first path) without
// failing the request — the DID is identity-correlation only, never auth
// (T-22.12-01). Full cryptographic validation stays in crypto.VerifyUserID
// on the explicit DID-paste path.
func IsDIDShape(s string) bool {
	const prefix = "did:ed25519:"
	return len(s) > len(prefix) && strings.HasPrefix(s, prefix)
}

// UpsertContactDIDFirst creates or updates a contact matching by
// (local_user_id, did) BEFORE (local_user_id, remote_user_id) (22.12-01,
// D-07): inviting the same DID twice yields exactly one contact row even
// though every project join mints a fresh collab_* user id. When a DID row
// already exists it is refreshed in place (same COALESCE preservation as
// UpsertContact) and adopts the real remote_user_id when it still carries a
// negative placeholder; an already-bound positive id is never re-pointed.
// Without a DID row it falls back to the integer-pair path and binds the DID
// opportunistically. An empty did takes the legacy path untouched. The DID is
// never trusted for access — correlation only (T-22.12-01).
func (db *Database) UpsertContactDIDFirst(localUserID, remoteUserID int64, did, displayName, tailcatAddr, serverURL string) (int64, error) {
	if did != "" {
		var id, storedRemote int64
		var storedName sql.NullString
		err := db.conn.QueryRow(
			`SELECT id, remote_user_id, display_name FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&id, &storedRemote, &storedName)
		if err == nil {
			_, err = db.conn.Exec(
				`UPDATE contacts SET
				 display_name = COALESCE(NULLIF(?, ''), display_name),
				 tailcat_addr = COALESCE(NULLIF(?, ''), tailcat_addr),
				 server_url = COALESCE(NULLIF(?, ''), server_url),
				 remote_user_id = CASE WHEN remote_user_id <= 0 AND ? > 0 THEN ? ELSE remote_user_id END,
				 last_seen = CURRENT_TIMESTAMP
				 WHERE id = ?`,
				effectiveDisplayName(storedName.String, displayName), tailcatAddr, serverURL, remoteUserID, remoteUserID, id,
			)
			if err != nil {
				return 0, err
			}
			return id, nil
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	id, err := db.UpsertContact(localUserID, remoteUserID, displayName, tailcatAddr, serverURL)
	if err != nil {
		return 0, err
	}
	if did != "" {
		if err := db.BindContactDID(localUserID, remoteUserID, did); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// BindContactDID opportunistically binds an empty-DID contact row to a
// now-known DID (22.10-02 backfill rule): rows whose DID was unknowable
// offline keep an empty did through migration and bind here the next time a
// connection carries the peer DID — at the same moment tailcat_addr and
// last_seen already refresh. Only empty-DID rows are touched, so a bound
// identity is never blanked or re-pointed by a later handshake.
func (db *Database) BindContactDID(localUserID, remoteUserID int64, did string) error {
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET did = ? WHERE local_user_id = ? AND remote_user_id = ? AND COALESCE(did, '') = ''`,
		did, localUserID, remoteUserID,
	)
	return err
}

// GetContactByDID returns the contact row keyed by (local_user_id, did),
// or (nil, nil) when no row carries that DID (22.12-10, G-22.12-1-2:
// direct-add resolves the display name from the known contact row before
// falling back to the local users table).
func (db *Database) GetContactByDID(localUserID int64, did string) (*Contact, error) {
	if did == "" {
		return nil, nil
	}
	var c Contact
	var didVal sql.NullString
	var serverURL sql.NullString
	var verifiedAt sql.NullString
	var kindVal sql.NullString
	var lastSeen sql.NullTime
	err := db.conn.QueryRow(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &didVal, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kindVal, &lastSeen, &c.AddedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if didVal.Valid {
		c.DID = didVal.String
	}
	if serverURL.Valid {
		c.ServerURL = serverURL.String
	}
	if verifiedAt.Valid {
		c.VerifiedAt = verifiedAt.String
	}
	if kindVal.Valid && kindVal.String != "" {
		c.Kind = kindVal.String
	} else {
		c.Kind = ContactKindUser
	}
	if lastSeen.Valid {
		c.LastSeen = &lastSeen.Time
	}
	return &c, nil
}

// GetContactByID returns the contact row by its primary key (id) for the given
// local_user_id. Returns sql.ErrNoRows if not found.
func (db *Database) GetContactByID(contactID, localUserID int64) (*Contact, error) {
	var c Contact
	var didVal sql.NullString
	var serverURL sql.NullString
	var verifiedAt sql.NullString
	var kindVal sql.NullString
	var lastSeen sql.NullTime
	err := db.conn.QueryRow(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &didVal, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kindVal, &lastSeen, &c.AddedAt)
	if err == sql.ErrNoRows {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if didVal.Valid {
		c.DID = didVal.String
	}
	if serverURL.Valid {
		c.ServerURL = serverURL.String
	}
	if verifiedAt.Valid {
		c.VerifiedAt = verifiedAt.String
	}
	if kindVal.Valid && kindVal.String != "" {
		c.Kind = kindVal.String
	} else {
		c.Kind = ContactKindUser
	}
	if lastSeen.Valid {
		c.LastSeen = &lastSeen.Time
	}
	return &c, nil
}

// ResolveDIDLiveIdentity resolves the live member identity correlated to a
// pasted DID using ONLY the caller's own local rows (22.12-14, G-22.12-2-2;
// T-22.12-14-01 — the DID is correlation against the caller's rows, never
// auth and never a client-supplied member id). The DID-bearing contact row
// (the only place a DID is stored) yields the positive remote_user_id plus
// the stored transport addresses; a project_members row under a project the
// caller owns confirms that id is a live membership — the exact direction-1
// shape GetContactSharedProjects resolves.
//
// Returns a zero remote id when no DID row exists (a truly-unknown DID) or
// when the row still carries a non-positive placeholder: callers then keep
// the placeholder fallback and never invent an id. liveMember is true only
// when a real member row backs the id, so the verified stamp is minted only
// from a membership this instance already holds — never from the bare paste.
func (db *Database) ResolveDIDLiveIdentity(localUserID int64, did string) (remoteUserID int64, tailcatAddr, serverURL string, liveMember bool, err error) {
	if did == "" {
		return 0, "", "", false, nil
	}
	var storedRemote int64
	var tailcat, server sql.NullString
	qerr := db.conn.QueryRow(
		`SELECT remote_user_id, tailcat_addr, server_url FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&storedRemote, &tailcat, &server)
	if qerr == sql.ErrNoRows {
		return 0, "", "", false, nil
	}
	if qerr != nil {
		return 0, "", "", false, qerr
	}
	if storedRemote <= 0 {
		// Negative placeholder or unresolvable id: no real identity to adopt.
		return 0, tailcat.String, server.String, false, nil
	}
	var one int
	merr := db.conn.QueryRow(
		`SELECT 1 FROM project_members pm JOIN projects p ON p.id = pm.project_id
		 WHERE p.owner_id = ? AND pm.user_id = ? LIMIT 1`,
		localUserID, storedRemote,
	).Scan(&one)
	switch {
	case merr == nil:
		return storedRemote, tailcat.String, server.String, true, nil
	case merr == sql.ErrNoRows:
		return storedRemote, tailcat.String, server.String, false, nil
	default:
		return storedRemote, tailcat.String, server.String, false, merr
	}
}

// MergeStrandedContactIntoDID folds a DID-less contact row minted by a legacy
// DID-less accept into the true-DID survivor row (22.12-08, G-22.12-1-5 —
// one-way per D-07: undoing requires re-splitting the rows).
//
// Matching uses the two existing keys only: the survivor by
// (local_user_id, did), the orphan by (local_user_id, remote_user_id) with
// an empty DID — DID-first stays the unification key, no new matching key.
// The orphan is the row a pre-fix accept minted for this same membership
// (EnsureCollaboratorUser re-adopts the member id per
// project/folder/access, so a later DID-carrying accept for that membership
// shares remote_user_id).
//
// Fold rule: the correct name is kept per the D-06 guard
// (effectiveDisplayName of survivor vs orphan — a username-shaped orphan
// name never clobbers a set name, the fresher real name wins); empty
// survivor addresses fill from the orphan, never clobber; the orphan's
// remote id is adopted only while the survivor still carries a non-positive
// placeholder (D-10 pattern — an already-bound positive id is never
// re-pointed, mirroring UpsertContactDIDFirst); verified_at is untouched
// (an unverified orphan must never verify the keeper); the orphan row is
// then deleted so no stale LAN card survives. Projects and tunnel stay on
// the survivor; project_members rows are never touched.
//
// When no survivor exists it degrades to the BindContactDID backfill; when
// no orphan exists (or did is not well-shaped) it is a no-op. Every real
// merge writes a Spanish activity row with both row ids (T-22.12-08-03);
// callers add the English slog. Returns the surviving contact id and whether
// a merge ran.
func (db *Database) MergeStrandedContactIntoDID(localUserID, remoteUserID int64, did string) (int64, bool, error) {
	if !IsDIDShape(did) {
		return 0, false, nil
	}
	var survivorID, survivorRemote int64
	var survivorName, survivorTailcat, survivorURL sql.NullString
	err := db.conn.QueryRow(
		`SELECT id, display_name, tailcat_addr, server_url, remote_user_id FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&survivorID, &survivorName, &survivorTailcat, &survivorURL, &survivorRemote)
	if err == sql.ErrNoRows {
		if berr := db.BindContactDID(localUserID, remoteUserID, did); berr != nil {
			return 0, false, berr
		}
		var id int64
		if qerr := db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&id); qerr != nil {
			return 0, false, nil
		}
		return id, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var orphanID int64
	var orphanName, orphanTailcat, orphanURL sql.NullString
	err = db.conn.QueryRow(
		`SELECT id, display_name, tailcat_addr, server_url FROM contacts
		 WHERE local_user_id = ? AND remote_user_id = ? AND COALESCE(did, '') = ''`,
		localUserID, remoteUserID,
	).Scan(&orphanID, &orphanName, &orphanTailcat, &orphanURL)
	if err == sql.ErrNoRows {
		return survivorID, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if orphanID == survivorID {
		return survivorID, false, nil
	}
	keptName := effectiveDisplayName(survivorName.String, orphanName.String)
	// Fill-empty-only: a set survivor address is never clobbered (the
	// UpsertContact COALESCE pattern is arrival-wins and would be wrong
	// here — the orphan is the older, weaker signal).
	if _, err := db.conn.Exec(
		`UPDATE contacts SET
		 display_name = COALESCE(NULLIF(?, ''), display_name),
		 tailcat_addr = CASE WHEN COALESCE(tailcat_addr, '') = '' THEN ? ELSE tailcat_addr END,
		 server_url = CASE WHEN COALESCE(server_url, '') = '' THEN ? ELSE server_url END,
		 last_seen = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		keptName, orphanTailcat.String, orphanURL.String, survivorID,
	); err != nil {
		return 0, false, err
	}
	if _, err := db.conn.Exec(`DELETE FROM contacts WHERE id = ?`, orphanID); err != nil {
		return 0, false, err
	}
	// Adopt the live membership id only while the survivor still carries a
	// non-positive placeholder (D-10 pattern — an already-bound positive id
	// is never re-pointed, mirroring UpsertContactDIDFirst). Runs after the
	// orphan delete so the (local, remote) unique index cannot collide.
	if survivorRemote <= 0 && remoteUserID > 0 {
		if _, err := db.conn.Exec(
			`UPDATE contacts SET remote_user_id = ? WHERE id = ?`,
			remoteUserID, survivorID,
		); err != nil {
			return 0, false, err
		}
	}
	keptPath := survivorName.String
	if keptPath == "" {
		keptPath = did
	}
	_ = db.LogActivity(localUserID, "contact_merged", keptPath,
		fmt.Sprintf("Contacto unificado por DID: la fila huerfana %d se unio a la fila %d.", orphanID, survivorID))
	return survivorID, true, nil
}

// MarkContactKind stamps a contact's node type ('server' or 'user'). A server
// is a hosting node, not a member: the UI never offers to invite it, and the
// server lists its accepted users as connections it may remove. The upserts
// deliberately do not touch kind, so a server row is never downgraded by a
// later user-shaped refresh; only an explicit caller changes it.
func (db *Database) MarkContactKind(localUserID int64, did, kind string) error {
	if kind != ContactKindServer && kind != ContactKindUser {
		return fmt.Errorf("invalid contact kind %q", kind)
	}
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET kind = ? WHERE local_user_id = ? AND did = ?`,
		kind, localUserID, did,
	)
	return err
}

// MarkContactVerified stamps the first authenticated peer exchange
// (22.11-01, D-15): verified_at is set to CURRENT_TIMESTAMP only where it
// is still empty, so the first exchange wins and later ones never re-stamp.
// Until then the row reads sin verificar. Callers: the joiner-side initial
// pull after accept (this plan); the accept fills and the migration
// backfill never call it.
func (db *Database) MarkContactVerified(localUserID int64, did string) error {
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET verified_at = CURRENT_TIMESTAMP
		 WHERE local_user_id = ? AND did = ? AND COALESCE(verified_at, '') = ''`,
		localUserID, did,
	)
	return err
}

// contactHasColumn probes one contacts column via PRAGMA table_info so the
// DID merge tolerates pre-v38 shapes (the v37 step reruns against tables
// that predate server_url — same window the pre-did early return covers).
func contactHasColumn(conn *sql.DB, column string) bool {
	rows, err := conn.Query(`PRAGMA table_info(contacts)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

// MergeDuplicateContactsByDID collapses duplicate contact rows sharing one
// non-empty DID into a single DID-indexed identity row (merge-now, owner
// verdict "merge-now (with backup)" — one-way: undoing requires re-creating
// the duplicate rows from backup). Grouped by (local_user_id, did), each
// group keeps: the most-recent tailcat_addr per transport, the max
// last_seen, the earliest added_at, and the most-recent non-empty
// display_name (T-22.10-04: most-recent-wins, pinned by migration tests).
// Rows with an empty DID are never touched: their DID is unknowable offline
// and they bind opportunistically via BindContactDID.
//
// FUTURE TRANSPORT EXTENSION POINT: today the contacts table carries exactly
// one transport address column (tailcat_addr). If a future transport adds a
// new address column, add one explicit most-recent-wins line for it next to
// the tailcat_addr line below, following the same rule. The DID key itself
// is transport-agnostic and needs no change.
//
// 22.11-01 (D-15): server_url joined that rule — the reachable address bound
// to the DID merges most-recent-wins exactly like tailcat_addr. verified_at
// is deliberately NOT merged: verification belongs to a live peer exchange,
// never to a row fold (an unverified duplicate must not verify the keeper).
func (db *Database) MergeDuplicateContactsByDID() error {
	var hasContacts int
	if err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'contacts'`,
	).Scan(&hasContacts); err != nil || hasContacts == 0 {
		return err
	}
	groups, err := db.conn.Query(
		`SELECT local_user_id, did FROM contacts
		 WHERE COALESCE(did, '') <> ''
		 GROUP BY local_user_id, did HAVING COUNT(*) > 1`,
	)
	if err != nil {
		// Pre-did databases (column added later in the same v37 step on
		// older SQLite builds): nothing mergeable yet, not a migration
		// failure.
		return nil
	}
	defer groups.Close()

	type groupKey struct {
		localUserID int64
		did         string
	}
	var dupes []groupKey
	for groups.Next() {
		var g groupKey
		if err := groups.Scan(&g.localUserID, &g.did); err != nil {
			continue
		}
		dupes = append(dupes, g)
	}
	groups.Close()

	// 22.11-01: server_url only exists once the v38 step ran. The v37 step
	// (and any rerun of it) calls this merge on pre-v38 shapes, so probe
	// the column and skip its line when absent — same tolerance spirit as
	// the pre-did early return above. A missing column means no row can
	// carry a value for it, so skipping changes nothing.
	hasServerURL := contactHasColumn(db.conn, "server_url")

	for _, g := range dupes {
		// Keeper: earliest added_at (tie: lowest id) — the original row
		// survives, later duplicates fold into it. NULL added_at never wins.
		var keeperID int64
		if err := db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND did = ?
			 ORDER BY COALESCE(added_at, '9999-12-31') ASC, id ASC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&keeperID); err != nil {
			continue
		}
		// Most-recent-wins per transport address column — tailcat_addr plus
		// server_url (22.11-01, D-15); see the extension-point note above.
		var tailcatAddr sql.NullString
		if err := db.conn.QueryRow(
			`SELECT tailcat_addr FROM contacts WHERE local_user_id = ? AND did = ?
			 AND COALESCE(tailcat_addr, '') <> ''
			 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&tailcatAddr); err != nil && err != sql.ErrNoRows {
			return err
		}
		var serverURL sql.NullString
		if hasServerURL {
			if err := db.conn.QueryRow(
				`SELECT server_url FROM contacts WHERE local_user_id = ? AND did = ?
				 AND COALESCE(server_url, '') <> ''
				 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
				g.localUserID, g.did,
			).Scan(&serverURL); err != nil && err != sql.ErrNoRows {
				return err
			}
		}
		var displayName sql.NullString
		if err := db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND did = ?
			 AND COALESCE(display_name, '') <> ''
			 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&displayName); err != nil && err != sql.ErrNoRows {
			return err
		}
		var maxLastSeen interface{}
		if err := db.conn.QueryRow(
			`SELECT MAX(last_seen) FROM contacts WHERE local_user_id = ? AND did = ?`,
			g.localUserID, g.did,
		).Scan(&maxLastSeen); err != nil {
			return err
		}
		var minAddedAt interface{}
		if err := db.conn.QueryRow(
			`SELECT MIN(added_at) FROM contacts WHERE local_user_id = ? AND did = ?`,
			g.localUserID, g.did,
		).Scan(&minAddedAt); err != nil {
			return err
		}
		if hasServerURL {
			if _, err := db.conn.Exec(
				`UPDATE contacts SET tailcat_addr = ?, server_url = ?, display_name = ?, last_seen = ?, added_at = ?
				 WHERE id = ?`,
				tailcatAddr, serverURL, displayName, maxLastSeen, minAddedAt, keeperID,
			); err != nil {
				return err
			}
		} else if _, err := db.conn.Exec(
			`UPDATE contacts SET tailcat_addr = ?, display_name = ?, last_seen = ?, added_at = ?
			 WHERE id = ?`,
			tailcatAddr, displayName, maxLastSeen, minAddedAt, keeperID,
		); err != nil {
			return err
		}
		if _, err := db.conn.Exec(
			`DELETE FROM contacts WHERE local_user_id = ? AND did = ? AND id <> ?`,
			g.localUserID, g.did, keeperID,
		); err != nil {
			return err
		}
	}
	return nil
}

// UpdateContactTailcat updates the tailcat address and last_seen for a contact.
func (db *Database) UpdateContactTailcat(localUserID, remoteUserID int64, tailcatAddr string) error {
	_, err := db.conn.Exec(
		`UPDATE contacts SET tailcat_addr = ?, last_seen = CURRENT_TIMESTAMP WHERE local_user_id = ? AND remote_user_id = ?`,
		tailcatAddr, localUserID, remoteUserID,
	)
	return err
}

// UpdateContactName updates the display_name for a contact.
// 22.12-10 (G-22.12-1-2, T-22.12-10-01): DID and machine shapes are rejected
// with ErrContactNameRejected — no path may persist a literal DID or a
// machine username as a display name. The rename handler maps the error to
// 400 plus a fixed Spanish message.
func (db *Database) UpdateContactName(localUserID, contactID int64, displayName string) error {
	if RejectsDisplayNameShape(displayName) {
		return ErrContactNameRejected
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET display_name = ? WHERE id = ? AND local_user_id = ?`,
		displayName, contactID, localUserID,
	)
	return err
}

// DeleteContact removes a contact.
func (db *Database) DeleteContact(localUserID, contactID int64) error {
	_, err := db.conn.Exec(
		`DELETE FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	)
	return err
}

// ErrContactNotFound is returned by DeleteContactWithCleanup when no contact
// row matches (id, local_user_id). The HTTP layer maps it to 404 — a delete of
// a missing contact is not a success (G-22.12-2-5).
var ErrContactNotFound = fmt.Errorf("contact not found")

// ContactDeleteReport states, per surface, what a contact delete actually cut,
// so the UI toast tells the truth instead of hardcoding a success string
// (G-22.12-2-5). ContactDID is audit correlation only — never an access input
// (T-22.12-13-01).
type ContactDeleteReport struct {
	// RemoteProjectsRevoked is the count of local remote_projects rows whose
	// revoked_at was stamped (collaborator-side, "remotos desvinculados").
	RemoteProjectsRevoked int `json:"remote_projects_revoked"`
	// MembersRevoked is the count of project_members rows removed from the
	// local user's own projects ("miembros revocados").
	MembersRevoked int `json:"members_revoked"`
	// InvitesCancelled is the count of pending project_invites deleted plus
	// pending incoming_shares cancelled for the same identity.
	InvitesCancelled int `json:"invites_cancelled"`
	// ContactDID is the deleted contact's DID, correlation for the audit row
	// only — it never gates any write here.
	ContactDID string `json:"-"`
}

// DeleteContactWithCleanup deletes a contact AND every access entitlement that
// identity carried on THIS instance (G-22.12-2-5, debug session
// delete-contact-keeps-project-access). The shipped delete dialog (app.js
// since 22.8-02) promises "cortará la conexión con TODOS los proyectos remotos
// compartidos con él"; contacts gate no access decision, so the promise is
// honored by cutting the rows that DO:
//
//   - collaborator side: every ACTIVE local remote_projects row matched to the
//     contact's identity under the D-19 union rule (tailcat_addr exact, or
//     host of server_url) is revoked via MarkRemoteProjectRevoked — revoked,
//     never purged, so HasActiveRemoteProject and every revoked_at IS NULL
//     gate ends access while the audit row survives.
//   - owner side: the contact's remote_user_id is removed from project_members
//     for every project the local user owns, replicating the owner "Revocar"
//     path (RemoveProjectMember with pending cleanup).
//   - invites: pending project_invites targeted at the contact's user id are
//     deleted and pending incoming_shares from the same sender host are
//     cancelled.
//
// Everything runs in ONE transaction on the deleter's own DB. The cascade makes
// ZERO cross-instance calls — the peer only learns via failed auth on its next
// sync (22.10 D-14's two-level rule, T-22.12-13-02). The contact DID is
// identity-correlation for the row match only; it is never an access input
// (T-22.12-13-01). A missing contact returns ErrContactNotFound.
func (db *Database) DeleteContactWithCleanup(localUserID, contactID int64) (*ContactDeleteReport, error) {
	tx, err := db.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Load the contact row BEFORE deleting it: its identity keys drive every
	//    match below.
	var remoteUserID int64
	var did, tailcatAddr, serverURL string
	err = tx.QueryRow(
		`SELECT remote_user_id, COALESCE(did, ''), COALESCE(tailcat_addr, ''), COALESCE(server_url, '')
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&remoteUserID, &did, &tailcatAddr, &serverURL)
	if err == sql.ErrNoRows {
		return nil, ErrContactNotFound
	}
	if err != nil {
		return nil, err
	}

	report := &ContactDeleteReport{ContactDID: did}

	// The contact's host fallback is the D-19 second key. extractHostFromURL
	// keeps host:port, so two LAN instances never collide across ports.
	hostFallback := ""
	if serverURL != "" {
		hostFallback = extractHostFromURL(serverURL)
	}

	// 2. Collaborator side: revoke every ACTIVE remote share matched by the D-19
	//    union rule (tailcat exact OR host(server_url)). Read + filter in Go
	//    because SQL has no host() and a LIKE substring would false-positive on
	//    overlapping hosts. Never purge (prohibition: no purge-by-default).
	rows, err := tx.Query(`SELECT id, COALESCE(server_url, ''), COALESCE(tailcat_addr, '') FROM remote_projects WHERE revoked_at IS NULL`)
	if err != nil {
		return nil, err
	}
	type activeRemote struct {
		id          int64
		serverURL   string
		tailcatAddr string
	}
	var matches []activeRemote
	for rows.Next() {
		var r activeRemote
		if err := rows.Scan(&r.id, &r.serverURL, &r.tailcatAddr); err != nil {
			rows.Close()
			return nil, err
		}
		tailcatMatch := tailcatAddr != "" && r.tailcatAddr == tailcatAddr
		hostMatch := hostFallback != "" && extractHostFromURL(r.serverURL) == hostFallback
		if tailcatMatch || hostMatch {
			matches = append(matches, r)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, m := range matches {
		if err := db.MarkRemoteProjectRevoked(m.id, tx); err != nil {
			return nil, err
		}
		report.RemoteProjectsRevoked++
	}

	// 3. Owner side: remove the contact's user from every project the local
	//    user owns (the "Revocar" path, replicated). Scoped by p.owner_id so a
	//    numeric coincidence on another owner's project never matches
	//    (T-22.12-13-03).
	ownerRows, err := tx.Query(
		`SELECT pm.project_id FROM project_members pm
		 JOIN projects p ON p.id = pm.project_id
		 WHERE p.owner_id = ? AND pm.user_id = ?`,
		localUserID, remoteUserID,
	)
	if err != nil {
		return nil, err
	}
	var ownedProjectIDs []int64
	for ownerRows.Next() {
		var pid int64
		if err := ownerRows.Scan(&pid); err != nil {
			ownerRows.Close()
			return nil, err
		}
		ownedProjectIDs = append(ownedProjectIDs, pid)
	}
	if err := ownerRows.Err(); err != nil {
		ownerRows.Close()
		return nil, err
	}
	ownerRows.Close()
	for _, pid := range ownedProjectIDs {
		if err := db.RemoveProjectMember(pid, remoteUserID, &RevokeCleanupOptions{PendingChanges: true}, tx); err != nil {
			return nil, err
		}
		report.MembersRevoked++
	}

	// 4. Invites: cancel pending outgoing invites targeted at this contact and
	//    pending incoming shares coming from the same sender host. incoming_shares
	//    has no tailcat/DID column, so the host of from_url is the shared key
	//    (D-19 host fallback).
	if remoteUserID > 0 {
		res, err := tx.Exec(`DELETE FROM project_invites WHERE target_user_id = ? AND used = 0`, remoteUserID)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err == nil {
			report.InvitesCancelled += int(n)
		}
	}
	if hostFallback != "" {
		shareRows, err := tx.Query(`SELECT id, COALESCE(from_url, '') FROM incoming_shares WHERE status = 'pending'`)
		if err != nil {
			return nil, err
		}
		var shareIDs []int64
		for shareRows.Next() {
			var id int64
			var fromURL string
			if err := shareRows.Scan(&id, &fromURL); err != nil {
				shareRows.Close()
				return nil, err
			}
			if extractHostFromURL(fromURL) == hostFallback {
				shareIDs = append(shareIDs, id)
			}
		}
		if err := shareRows.Err(); err != nil {
			shareRows.Close()
			return nil, err
		}
		shareRows.Close()
		for _, id := range shareIDs {
			if _, err := tx.Exec(`UPDATE incoming_shares SET status = 'cancelled' WHERE id = ?`, id); err != nil {
				return nil, err
			}
			report.InvitesCancelled++
		}
	}

	// 5. Delete the contact row itself. Rows-affected gates the 404: a delete
	//    that removed nothing must not report success.
	res, err := tx.Exec(`DELETE FROM contacts WHERE id = ? AND local_user_id = ?`, contactID, localUserID)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil, ErrContactNotFound
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return report, nil
}

// ContactSharedProjects represents the projects shared with a contact from both sides.
type ContactSharedProjects struct {
	// TheirProjectsWhereICollaborate: projects owned by the contact where the local user is a member
	TheirProjectsWhereICollaborate []Project `json:"their_projects_where_i_collaborate"`
	// MyProjectsWhereTheyCollaborate: projects owned by the local user where the contact is a member
	MyProjectsWhereTheyCollaborate []Project `json:"my_projects_where_they_collaborate"`
}

// scanSharedLocalProject scans the canonical local-project column list shared
// by every direction of GetContactSharedProjects. A scan error skips the row.
func scanSharedLocalProject(rows *sql.Rows) (Project, bool) {
	var p Project
	var quota sql.NullInt64
	var lastPing sql.NullTime
	if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &quota, &p.StorageMode, &p.CreatedAt, &lastPing, &p.MemberCount, &p.PendingCount); err != nil {
		return Project{}, false
	}
	if quota.Valid {
		q := quota.Int64
		p.QuotaBytes = &q
	}
	if lastPing.Valid {
		p.LastPingAt = &lastPing.Time
	}
	return p, true
}

// GetContactSharedProjects returns the projects shared with a contact from all
// perspectives. localUserID = the user on this instance; contactID = the
// contact's local ID (not remote_user_id).
//
// 23.19-09: besides the two historical directions it resolves the collaborator
// view (local user is an approved member and the contact also participates, by
// DID or remote user id) and, for a server contact, the hosted projects with a
// valid grant. Dedup identity is project + DID/tailcat_addr — never server_url
// (D-09). No new storage_path or absolute path leaves this function.
func (db *Database) GetContactSharedProjects(localUserID, contactID int64) (*ContactSharedProjects, error) {
	// Contact identity: DID drives the collaborator join, kind selects the
	// hosted-project view, tailcat_addr matches remote rows. COALESCE keeps the
	// scan tolerant of legacy NULLs.
	var remoteUserID int64
	var tailcatAddr, serverURL, did, kind string
	err := db.conn.QueryRow(
		`SELECT remote_user_id, COALESCE(tailcat_addr,''), COALESCE(server_url,''), COALESCE(did,''), COALESCE(kind,'user')
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&remoteUserID, &tailcatAddr, &serverURL, &did, &kind)
	if err != nil {
		return nil, err
	}

	result := &ContactSharedProjects{
		TheirProjectsWhereICollaborate: []Project{},
		MyProjectsWhereTheyCollaborate: []Project{},
	}

	// Dedup by project + identity (DID/tailcat_addr), never server_url. Local
	// and remote ids live in separate namespaces, hence the prefixes.
	seenLocal := make(map[string]struct{})
	seenRemote := make(map[string]struct{})
	addMine := func(p Project) {
		key := fmt.Sprintf("local:%d|%s", p.ID, did)
		if _, ok := seenLocal[key]; ok {
			return
		}
		seenLocal[key] = struct{}{}
		result.MyProjectsWhereTheyCollaborate = append(result.MyProjectsWhereTheyCollaborate, p)
	}
	addTheirs := func(p Project, identity string) {
		key := fmt.Sprintf("remote:%d|%s", p.ID, identity)
		if _, ok := seenRemote[key]; ok {
			return
		}
		seenRemote[key] = struct{}{}
		result.TheirProjectsWhereICollaborate = append(result.TheirProjectsWhereICollaborate, p)
	}

	// 1. My projects where they collaborate: projects I own where contact.remote_user_id is a member.
	// 22.12-01 (D-10): negative-placeholder remote_user_id rows resolve at
	// write time — UpsertContactDIDFirst adopts the real remote id when the
	// triple (or the join-accept member) arrives, so by the time a member
	// row exists the contact row already carries its id. Same-DID sibling
	// rows cannot exist (the v37 partial unique index rejects the second
	// writer), so no extra DID-to-user lookup is needed here.
	rows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at, p.last_ping_at,
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 JOIN project_members pm ON pm.project_id = p.id
		 WHERE p.owner_id = ? AND pm.user_id = ?
		 ORDER BY p.created_at DESC`,
		localUserID, remoteUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		if p, ok := scanSharedLocalProject(rows); ok {
			addMine(p)
		}
	}

	// 1b. 23.19-09 collaborator perspective: projects where the LOCAL user is
	// an approved member and the contact also participates. The contact is
	// resolved by remote_user_id (project_members) or by DID (approved
	// remote_project_members), and is an owner when p.owner_id matches its
	// remote id. This is the missing view for a collaborator who owns nothing.
	// Rows land in TheirProjectsWhereICollaborate — from a collaborator's
	// perspective these are projects owned by someone else where they work.
	collabRows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at, p.last_ping_at,
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 JOIN project_members mine ON mine.project_id = p.id AND mine.user_id = ?
		 WHERE p.owner_id = ?
		    OR EXISTS (SELECT 1 FROM project_members theirs WHERE theirs.project_id = p.id AND theirs.user_id = ?)
		    OR (? <> '' AND EXISTS (SELECT 1 FROM remote_project_members rpm
		         WHERE rpm.project_id = p.id AND rpm.did = ? AND rpm.status = 'approved'))
		 ORDER BY p.created_at DESC`,
		localUserID, remoteUserID, remoteUserID, did, did,
	)
	if err != nil {
		return nil, err
	}
	defer collabRows.Close()
	for collabRows.Next() {
		if p, ok := scanSharedLocalProject(collabRows); ok {
			addTheirs(p, did)
		}
	}

	// 2. Their projects where I collaborate: remote projects on this instance where the remote server matches the contact's server
	// We match by tailcat_addr (preferred) or by extracting host from server_url
	// For each matching remote project, we construct a Project struct with available data
	// Use last_seen_at from remote_projects as the "last ping" equivalent

	// Build WHERE clause for matching remote projects

	// F-UAT-03 (owner UAT 2026-10-12): LAN-only contacts — server_url set,
	// tailcat empty — must still match their remote projects. The tailcat
	// exact match stays the preferred key; when it is absent, all
	// remote_projects rows are read and filtered in Go by server host
	// (host:port via extractHostFromURL), which is the fallback the comment
	// below always promised but never implemented. Without it a
	// collaborator's "Sus proyectos donde colaboro" was always empty.
	// 22.12-01 (D-19): union — when BOTH keys are present a contact shows
	// every shared project even if some row arrived without tailcat
	// (F-UAT-24b). extractHostFromURL keeps host:port semantics, so two
	// instances on the same LAN never collide across different ports. The
	// default WHERE 1=0 applies only when both keys are empty.
	hostFallback := ""
	unionMode := false
	whereClause := "WHERE 1=0" // Default to no matches
	args := []interface{}{}

	if tailcatAddr != "" && serverURL != "" {
		// Union: fetch all rows and filter rp.tailcat_addr == ? OR
		// host(rp.server_url) == host(contact.server_url) in Go (SQL has no
		// host() function; a LIKE substring would false-positive on
		// overlapping hosts, so the exact Go comparison applies).
		whereClause = ""
		args = []interface{}{}
		hostFallback = extractHostFromURL(serverURL)
		unionMode = true
	} else if tailcatAddr != "" {
		// Match by tailcat_addr (exact match)
		whereClause = `WHERE rp.tailcat_addr = ?`
		args = []interface{}{tailcatAddr}
	} else if serverURL != "" {
		whereClause = ""
		args = []interface{}{}
		hostFallback = extractHostFromURL(serverURL)
	}

	// D-09: a revoked hosted row is no longer an active collaboration. Both
	// directions of the shared-projects payload use the same membership view.
	conditions := []string{"rp.revoked_at IS NULL"}
	if whereClause != "" {
		conditions = append(conditions, strings.TrimPrefix(whereClause, "WHERE "))
	}
	query := fmt.Sprintf(`
		SELECT rp.id, rp.project_name, rp.project_id, rp.server_url, rp.folder_path, rp.access, rp.joined_at, rp.last_seen_at, rp.tailcat_addr
		FROM remote_projects rp
		WHERE %s
		ORDER BY rp.joined_at DESC
	`, strings.Join(conditions, " AND "))

	rows2, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()

	for rows2.Next() {
		var rpID int64
		var projectName, serverURL, folderPath, access, joinedAt, tailcatAddrRP string
		var projectID int64
		var lastSeenAt sql.NullTime

		if err := rows2.Scan(&rpID, &projectName, &projectID, &serverURL, &folderPath, &access, &joinedAt, &lastSeenAt, &tailcatAddrRP); err != nil {
			continue
		}

		// F-UAT-03: host-filter pass for LAN-only contacts (tailcat empty).
		// extractHostFromURL keeps host:port, so two instances on the same
		// LAN do not collide across different ports.
		// 22.12-01 (D-19): in union mode a row matches on EITHER key.
		if unionMode {
			if tailcatAddrRP != tailcatAddr && extractHostFromURL(serverURL) != hostFallback {
				continue
			}
		} else if hostFallback != "" && extractHostFromURL(serverURL) != hostFallback {
			continue
		}

		// 23.19-09 / D-09: identity is tailcat_addr then DID, never the server
		// URL. OwnerName used to be the server host — that made one owner look
		// like several. The host stays display-only metadata on other surfaces.
		identity := strings.TrimSpace(tailcatAddrRP)
		if identity == "" {
			identity = strings.TrimSpace(did)
		}
		if identity == "" {
			identity = fmt.Sprintf("row:%d", rpID)
		}

		// Construct a Project struct from remote project data.
		// Use last_seen_at as LastPingAt equivalent. folder_path is the
		// project-relative mount point (never an absolute host path).
		p := Project{
			ID:           projectID, // Use the remote project's ID on the owner's server
			Name:         projectName,
			Description:  "",
			OwnerID:      0,        // Unknown on this instance
			OwnerName:    identity, // DID/tailcat identity, not server_url
			StoragePath:  folderPath,
			CreatedAt:    parseTimeOrZero(joinedAt),
			LastPingAt:   nil,
			MemberCount:  0,
			PendingCount: 0,
		}
		if lastSeenAt.Valid {
			p.LastPingAt = &lastSeenAt.Time
		}

		addTheirs(p, identity)
	}

	// 2b. 23.19-09 server contacts: a hosted project is visible when the
	// server is identified by DID/tailcat_addr (never server_url grouping) and
	// the local user still holds a valid grant — a non-revoked row with an
	// access level. This is the "collaborator sees the server's hosted
	// projects" view the owner asked for.
	if kind == ContactKindServer {
		serverRows, err := db.conn.Query(
			`SELECT rp.id, rp.project_name, rp.project_id, rp.server_url, rp.folder_path, rp.access, rp.joined_at, rp.last_seen_at, rp.tailcat_addr
			 FROM remote_projects rp
			 WHERE rp.revoked_at IS NULL AND COALESCE(rp.access,'') <> ''
			   AND ( (? <> '' AND rp.tailcat_addr = ?)
			      OR (? <> '' AND EXISTS (SELECT 1 FROM remote_project_members rpm
			           WHERE rpm.project_id = rp.id AND rpm.did = ? AND rpm.status = 'approved')) )
			 ORDER BY rp.joined_at DESC`,
			tailcatAddr, tailcatAddr, did, did,
		)
		if err != nil {
			return nil, err
		}
		defer serverRows.Close()
		for serverRows.Next() {
			var rpID int64
			var projectName, rowServerURL, folderPath, access, joinedAt, rowTailcat string
			var projectID int64
			var lastSeenAt sql.NullTime
			if err := serverRows.Scan(&rpID, &projectName, &projectID, &rowServerURL, &folderPath, &access, &joinedAt, &lastSeenAt, &rowTailcat); err != nil {
				continue
			}
			identity := strings.TrimSpace(rowTailcat)
			if identity == "" {
				identity = strings.TrimSpace(did)
			}
			if identity == "" {
				identity = fmt.Sprintf("row:%d", rpID)
			}
			p := Project{
				ID:          projectID,
				Name:        projectName,
				Description: "",
				OwnerID:     0,
				OwnerName:   identity,
				StoragePath: folderPath,
				CreatedAt:   parseTimeOrZero(joinedAt),
			}
			if lastSeenAt.Valid {
				p.LastPingAt = &lastSeenAt.Time
			}
			addTheirs(p, identity)
		}
	}

	return result, nil
}

// extractHostFromURL extracts the host from a URL string for display purposes.
func extractHostFromURL(urlStr string) string {
	// Simple extraction: remove protocol and path
	// e.g., "https://example.com:8080/path" -> "example.com:8080"
	if urlStr == "" {
		return "unknown"
	}
	// Remove protocol
	urlStr = strings.TrimPrefix(urlStr, "http://")
	urlStr = strings.TrimPrefix(urlStr, "https://")
	// Remove path
	if idx := strings.Index(urlStr, "/"); idx >= 0 {
		urlStr = urlStr[:idx]
	}
	return urlStr
}

// parseTimeOrZero parses a time string in RFC3339 format, returns zero time on error.
func parseTimeOrZero(s string) time.Time {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t
	}
	return time.Time{}
}

func (db *Database) CreatePendingChange(projectID, userID int64, action, sourcePath, targetPath, details string) error {
	_, err := db.CreatePendingChangeFull(projectID, userID, action, sourcePath, targetPath, details, "", "", "")
	return err
}

func (db *Database) CreatePendingChangeFull(projectID, userID int64, action, sourcePath, targetPath, details, sourceInstance, instanceName, contentHash string, txs ...*sql.Tx) (int64, error) {
	return db.CreatePendingChangeFullWithStagedKey(projectID, userID, action, sourcePath, targetPath, details, sourceInstance, instanceName, contentHash, "", txs...)
}

func (db *Database) CreatePendingChangeFullWithStagedKey(projectID, userID int64, action, sourcePath, targetPath, details, sourceInstance, instanceName, contentHash, stagedKey string, txs ...*sql.Tx) (int64, error) {
	now := time.Now().UTC()
	return db.execLastID(firstTx(txs),
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path, details, reviewed_at, reviewed_by, applied_at, auto_revert_at, snapshot_path, source_instance, instance_name, content_hash, staged_key)
		 VALUES (?, 'pending_changes', 'to_authority', ?, 'parked', 'pending', 'authority', ?, ?, '{}', 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?, ?, ?, ?, ?, NULL, 0, NULL, NULL, '', ?, ?, ?, ?)`,
		projectID, action, sourceInstance, targetPath,
		now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339),
		userID, action, sourcePath, targetPath, details, sourceInstance, instanceName, contentHash, stagedKey,
	)
}

// SetPendingChangeApplied marks a change as applied to the canonical tree with a
// reversible snapshot and an auto-revert deadline.
func (db *Database) SetPendingChangeApplied(id int64, snapshotPath string, autoRevertAt time.Time, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'applied', raw_status = 'applied', snapshot_path = ?, applied_at = CURRENT_TIMESTAMP, auto_revert_at = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		snapshotPath, autoRevertAt.Format(time.RFC3339), id,
	)
	return err
}

// SetPendingChangeAppliedNoAutoRevert marks a pending change applied without an
// automatic-revert deadline (auto_revert_at stays NULL). Used by /api/sync/review
// where no auto-revert window exists; only an explicit decision reverts.
func (db *Database) SetPendingChangeAppliedNoAutoRevert(id int64, snapshotPath string, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'applied', raw_status = 'applied', snapshot_path = ?, applied_at = CURRENT_TIMESTAMP, auto_revert_at = NULL, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		snapshotPath, id,
	)
	return err
}

// ListAppliedPendingChanges returns applied changes whose auto-revert deadline
// has already passed (candidates for automatic revert).
func (db *Database) ListAppliedPendingChanges(now time.Time) ([]PendingChange, error) {
	rows, err := db.conn.Query(
		`SELECT `+pendingChangeColumns+`
		 FROM parking pc JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.state = 'applied'
		   AND pc.auto_revert_at IS NOT NULL AND datetime(pc.auto_revert_at) <= datetime(?)
		 ORDER BY datetime(pc.auto_revert_at) ASC`,
		now.Format(time.RFC3339),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPendingChanges(rows)
}

func (db *Database) MarkPendingChangeReverted(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'expired', raw_status = 'reverted', reviewed_at = CURRENT_TIMESTAMP, reviewed_by = 0, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		id,
	)
	return err
}

// DeleteResolvedParkingRows borra las filas de parking ya resueltas
// (state NOT IN ('parked','delivered')) que quedaron persistidas antes de que
// el delete-on-decision entrara en vigor (planes 23.13-01/02). No toca filas
// en tránsito ('parked'/'delivered') y es idempotente: una segunda ejecución
// borra 0 filas. Se ejecuta como paso de migración v51 en cada arranque a
// través de migrate(). Devuelve el número de filas borradas.
func (db *Database) DeleteResolvedParkingRows() (int64, error) {
	res, err := db.conn.Exec(
		`DELETE FROM parking WHERE state NOT IN ('parked', 'delivered')`,
	)
	if err != nil {
		return 0, fmt.Errorf("delete resolved parking rows: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete resolved parking rows rowsAffected: %w", err)
	}
	slog.Info("resolved parking rows deleted", "rows", n)
	return n, nil
}

// ParkingTTLDays devuelve el TTL configurado para el parking (en días),
// clampado a [1,30]. Default 7 si ausente/inválido.
func (db *Database) ParkingTTLDays() int {
	v, err := db.GetSetting("parking_ttl_days")
	if err != nil {
		return 7
	}
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	if n < 1 {
		return 7
	}
	if n > 30 {
		return 30
	}
	return n
}

// SetParkingTTLDays valida (1-30) y persiste el setting.
func (db *Database) SetParkingTTLDays(days int) error {
	if days < 1 || days > 30 {
		return fmt.Errorf("parking_ttl_days must be between 1 and 30, got %d", days)
	}
	return db.SetSetting("parking_ttl_days", strconv.Itoa(days))
}

// ParkingExpiry returns now + ParkingTTLDays() days (UTC), used as expires_at
// for parking rows so the configured TTL actually takes effect.
func (db *Database) ParkingExpiry() time.Time {
	return time.Now().UTC().Add(time.Duration(db.ParkingTTLDays()) * 24 * time.Hour)
}

// parkingExpiry is the unexported alias kept for idiomatic db-package call sites.
func (db *Database) parkingExpiry() time.Time {
	return db.ParkingExpiry()
}

// ActivePendingChangeStagedKeys returns staged keys still referenced by a
// pending/applied pending_changes row. Used by staging GC (24.3-05).
func (db *Database) ActivePendingChangeStagedKeys() (map[string]struct{}, error) {
	rows, err := db.conn.Query(`SELECT staged_key FROM parking WHERE source = 'pending_changes' AND raw_status IN ('pending','applied') AND COALESCE(staged_key, '') != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil && strings.TrimSpace(k) != "" {
			out[k] = struct{}{}
		}
	}
	return out, rows.Err()
}

// GetParkingRowRef devuelve project_id para una fila de parking identificada por
// id+source. ok=false si no existe (o source mismatch).
func (db *Database) GetParkingRowRef(id int64, source string) (projectID int64, ok bool, err error) {
	err = db.conn.QueryRow(
		`SELECT project_id FROM parking WHERE id = ? AND source = ?`, id, source,
	).Scan(&projectID)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return projectID, true, nil
}

// GetParkingRowMeta devuelve project_id y legacy_id para una fila de parking
// identificada por id+source. ok=false si no existe (o source mismatch). Lo usa
// la cancelación para borrar también el force_push_intent asociado.
func (db *Database) GetParkingRowMeta(id int64, source string) (projectID, legacyID int64, ok bool, err error) {
	err = db.conn.QueryRow(
		`SELECT project_id, COALESCE(legacy_id,0) FROM parking WHERE id = ? AND source = ?`, id, source,
	).Scan(&projectID, &legacyID)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return projectID, legacyID, true, nil
}

// DeleteForcePushIntent borra la intención de force-push de un colaborador en
// un proyecto. Idempotente: si ya no existe no es un error.
func (db *Database) DeleteForcePushIntent(projectID, userID int64) error {
	_, err := db.conn.Exec(
		`DELETE FROM force_push_intents WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	)
	return err
}

// DeleteParkingRow borra una fila de parking por id+source. Idempotente.
func (db *Database) DeleteParkingRow(id int64, source string) error {
	_, err := db.conn.Exec(`DELETE FROM parking WHERE id = ? AND source = ?`, id, source)
	return err
}

// MarkParkingDelivered records a successful hand-off to the recipient while
// keeping the row. The row stays in-transit (`delivered`) with ack_at NULL
// until the recipient confirms; marking it also removes it from the due set so
// the worker never redelivers a shipment that is already on its way. Only the
// recipient ack (AcknowledgeParkingRow / AcknowledgeDeliveredParkingForProject)
// removes the row, so no shipment is ever dropped without a recorded confirmation.
func (db *Database) MarkParkingDelivered(id int64, source string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'delivered', raw_status = 'delivered', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		id, source,
	)
	return err
}

// AcknowledgeParkingRow is the recipient's implicit ack (pull/sync without
// error). It stamps ack_at and removes the row in a single transaction, so the
// shipment is never dropped without a recorded confirmation. Returns the ack
// timestamp that was written.
func (db *Database) AcknowledgeParkingRow(id int64, source string) (string, error) {
	ackAt := time.Now().UTC().Format(time.RFC3339)
	tx, err := db.conn.Begin()
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE parking SET ack_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND source = ?`, ackAt, id, source); err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM parking WHERE id = ? AND source = ?`, id, source); err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return ackAt, nil
}

// AcknowledgeDeliveredParkingForProject confirms delivery of every `delivered`
// parking row for a project after a successful recipient pull (D-07/WR-01).
// Each row is stamped with ack_at and removed through AcknowledgeParkingRow, so
// no shipment is ever dropped without a recorded confirmation. Returns the
// number of rows acknowledged.
func (db *Database) AcknowledgeDeliveredParkingForProject(projectID int64) (int, error) {
	if projectID <= 0 {
		return 0, nil
	}
	rows, err := db.conn.Query(
		`SELECT id, source FROM parking WHERE project_id = ? AND state = 'delivered'`,
		projectID,
	)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.source); err != nil {
			_ = rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// AcknowledgeAllDeliveredParking confirms every delivered row on this node.
// Used by the server's "Pendientes" cleanup (23.19-10 Task 5): a row that was
// already handed to its recipient must stop accumulating in the panel. Only
// state='delivered' rows are touched; parked rows stay pending.
func (db *Database) AcknowledgeAllDeliveredParking() (int, error) {
	rows, err := db.conn.Query(`SELECT id, source FROM parking WHERE state = 'delivered'`)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.source); err != nil {
			_ = rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// GetParkingContactRequestByToken localiza una fila de parking de tipo
// contact_request, aún aparcada, cuyo payload lleva el token del canje de
// invitación. Devuelve el member_did (holder) a quien va dirigida la solicitud
// de contacto, o "" si no existe. Usado por handleContactRequestAnswer para
// resolver contact_requests generados por canje de token que no tienen una
// fila incoming_share asociada (24.7-04).
func (db *Database) GetParkingContactRequestByToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	rows, err := db.conn.Query(
		`SELECT origin_did, payload FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND kind = 'contact_request'`,
	)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var originDID, payload string
		if err := rows.Scan(&originDID, &payload); err != nil {
			continue
		}
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			continue
		}
		if redeemed, _ := fields["token"].(string); strings.EqualFold(redeemed, token) {
			return strings.TrimSpace(originDID), nil
		}
	}
	return "", rows.Err()
}

// AcknowledgeDeferredParkingByToken stamps ack_at and removes ONLY parked
// deferred rows whose payload carries the exact token just redeemed by a real
// acceptance (23.19-10 Task 5). The worker and the pull ack never touch these
// rows, so without this they linger in Pendientes until TTL. A token that was
// not redeemed never reaches this call; a different kind or a change_delta row
// with the same token is left alone.
func (db *Database) AcknowledgeDeferredParkingByToken(kind, token string) (int, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, nil
	}
	rows, err := db.conn.Query(
		`SELECT id, source, payload FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND kind = ?`,
		kind,
	)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		var payload string
		if err := rows.Scan(&t.id, &t.source, &payload); err != nil {
			_ = rows.Close()
			return 0, err
		}
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			continue
		}
		redeemed, _ := fields["token"].(string)
		if redeemed == token {
			targets = append(targets, t)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// ApproveAppliedChange finalizes an applied change: keeps it in the tree and
// drops its snapshot / auto-revert deadline. The parking row is deleted in the
// same transaction as the state UPDATE so a resolved change never persists.
func (db *Database) ApproveAppliedChange(id, reviewerID int64, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'applied', raw_status = 'accepted', reviewed_at = CURRENT_TIMESTAMP, reviewed_by = ?, auto_revert_at = NULL, snapshot_path = '', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		reviewerID, id,
	)
	if err != nil {
		return err
	}
	_, err = db.exec(tx,
		`DELETE FROM parking WHERE id = ? AND source = 'pending_changes'`,
		id,
	)
	return err
}

// SetParkingStateApproved marca la fila de parking como `approved` (estado
// real de cambio, fase intermedia observable entre `parked` y `applied`).
// Es llamado por handleDecide tras la decisión de la autoridad, antes de
// pasar a `applied` (24.7-05, D-24.7-05).
func (db *Database) SetParkingStateApproved(id int64, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'approved', reviewed_at = datetime('now'), updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		id,
	)
	return err
}

const pendingChangeColumns = `pc.id, pc.project_id, pc.user_id, u.username, pc.action, pc.source_path, pc.target_path, pc.details, pc.raw_status, pc.state, pc.created_at, pc.reviewed_at, pc.reviewed_by, pc.applied_at, pc.auto_revert_at, pc.snapshot_path, pc.source_instance, pc.instance_name, pc.content_hash, COALESCE(pc.staged_key, ''), COALESCE(pc.author_did, '')`

func scanPendingChanges(rows *sql.Rows) ([]PendingChange, error) {
	var changes []PendingChange
	for rows.Next() {
		var c PendingChange
		var reviewedAt, appliedAt, autoRevertAt sql.NullTime
		var reviewedBy sql.NullInt64
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.UserID, &c.Username, &c.Action, &c.SourcePath, &c.TargetPath, &c.Details, &c.Status, &c.State, &c.CreatedAt, &reviewedAt, &reviewedBy, &appliedAt, &autoRevertAt, &c.SnapshotPath, &c.SourceInstance, &c.InstanceName, &c.ContentHash, &c.StagedKey, &c.AuthorDID); err != nil {
			continue
		}
		c.CanExclude = c.ContentHash != ""
		if reviewedAt.Valid {
			c.ReviewedAt = &reviewedAt.Time
		}
		if reviewedBy.Valid {
			c.ReviewedBy = reviewedBy.Int64
		}
		if appliedAt.Valid {
			c.AppliedAt = &appliedAt.Time
		}
		if autoRevertAt.Valid {
			c.AutoRevertAt = &autoRevertAt.Time
		}
		changes = append(changes, c)
	}
	return changes, nil
}

func (db *Database) GetPendingChanges(projectID int64) ([]PendingChange, error) {
	rows, err := db.conn.Query(
		`SELECT `+pendingChangeColumns+`
		 FROM parking pc JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.project_id = ? AND pc.raw_status IN ('pending','applied')
		 ORDER BY pc.created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	changes, err := scanPendingChanges(rows)
	if err != nil {
		return nil, err
	}
	// 24.7-01: resolve author_display_name per row — contact by normalized DID,
	// then the collaborator's account name; empty when unknown so the
	// frontend shows "Colaborador" instead of the raw DID.
	if opID, opErr := db.GetOperatorUserID(); opErr == nil && opID > 0 {
		for i := range changes {
			if changes[i].AuthorDID == "" {
				continue
			}
			if c, cerr := db.GetContactByDID(opID, changes[i].AuthorDID); cerr == nil && c != nil {
				if name := strings.TrimSpace(c.DisplayName); name != "" {
					changes[i].AuthorDisplayName = name
					continue
				}
			}
			if changes[i].Username != "" {
				changes[i].AuthorDisplayName = changes[i].Username
			}
		}
	}
	return changes, nil
}

func (db *Database) GetPendingChange(id int64) (*PendingChange, error) {
	row := db.conn.QueryRow(
		`SELECT `+pendingChangeColumns+`
		 FROM parking pc JOIN users u ON pc.user_id = u.id
		 WHERE pc.id = ? AND pc.source = 'pending_changes'`,
		id,
	)
	var c PendingChange
	var reviewedAt, appliedAt, autoRevertAt sql.NullTime
	var reviewedBy sql.NullInt64
	if err := row.Scan(&c.ID, &c.ProjectID, &c.UserID, &c.Username, &c.Action, &c.SourcePath, &c.TargetPath, &c.Details, &c.Status, &c.CreatedAt, &reviewedAt, &reviewedBy, &appliedAt, &autoRevertAt, &c.SnapshotPath, &c.SourceInstance, &c.InstanceName, &c.ContentHash, &c.StagedKey, &c.AuthorDID); err != nil {
		return nil, err
	}
	c.CanExclude = c.ContentHash != ""
	if reviewedAt.Valid {
		c.ReviewedAt = &reviewedAt.Time
	}
	if reviewedBy.Valid {
		c.ReviewedBy = reviewedBy.Int64
	}
	if appliedAt.Valid {
		c.AppliedAt = &appliedAt.Time
	}
	if autoRevertAt.Valid {
		c.AutoRevertAt = &autoRevertAt.Time
	}
	return &c, nil
}

func (db *Database) AcceptPendingChange(id, reviewerID int64, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'applied', raw_status = 'accepted', reviewed_at = CURRENT_TIMESTAMP, reviewed_by = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		reviewerID, id,
	)
	if err != nil {
		return err
	}
	_, err = db.exec(tx,
		`DELETE FROM parking WHERE id = ? AND source = 'pending_changes'`,
		id,
	)
	return err
}

func (db *Database) RejectPendingChange(id, reviewerID int64, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'rejected', raw_status = 'rejected', reviewed_at = CURRENT_TIMESTAMP, reviewed_by = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		reviewerID, id,
	)
	if err != nil {
		return err
	}
	_, err = db.exec(tx,
		`DELETE FROM parking WHERE id = ? AND source = 'pending_changes'`,
		id,
	)
	return err
}

func (db *Database) GetUserPendingChanges(userID int64) ([]PendingChange, error) {
	rows, err := db.conn.Query(
		`SELECT `+pendingChangeColumns+`
		 FROM parking pc JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.user_id = ?
		 ORDER BY pc.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPendingChanges(rows)
}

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

func (db *Database) ListPersistent(projectID int64) ([]PersistentResource, error) {
	rows, err := db.conn.Query(
		`SELECT pr.id, pr.project_id, pr.resource_path, pr.kind, pr.auto_sync, pr.created_by,
		        COALESCE(u.username, ''), pr.created_at
		 FROM persistent_resources pr LEFT JOIN users u ON pr.created_by = u.id
		 WHERE pr.project_id = ?
		 ORDER BY pr.resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var resources []PersistentResource
	for rows.Next() {
		var r PersistentResource
		var autoSync int
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.ResourcePath, &r.Kind, &autoSync, &r.CreatedBy, &r.Username, &r.CreatedAt); err != nil {
			continue
		}
		r.AutoSync = autoSync != 0
		resources = append(resources, r)
	}
	return resources, nil
}

// AddProjectExclusion records a standing rejection of one content hash.
// The UNIQUE(project_id, content_hash) constraint means re-creating a
// reverted exclusion reactivates the existing row instead of duplicating it.
func (db *Database) AddProjectExclusion(projectID int64, contentHash, resourcePath, reason string, userID int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`INSERT INTO project_exclusions (project_id, content_hash, resource_path, reason, created_by)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, content_hash) DO UPDATE SET
			resource_path = excluded.resource_path,
			reason = excluded.reason,
			created_by = excluded.created_by,
			created_at = CURRENT_TIMESTAMP,
			reverted_at = NULL`,
		projectID, contentHash, resourcePath, reason, userID,
	)
	return err
}

// ExclusionWriteOutcome represents the result of AddProjectExclusionIfAbsent.
type ExclusionWriteOutcome string

const (
	ExclusionCreated       ExclusionWriteOutcome = "created"
	ExclusionAlreadyActive ExclusionWriteOutcome = "already_active"
	ExclusionReactivated   ExclusionWriteOutcome = "reactivated"
)

// AddProjectExclusionIfAbsent creates a permanent exclusion only when one does
// not already exist for the content hash. It reads the existing row inside the
// caller's transaction and returns which outcome occurred:
//   - created: no row existed, a new exclusion is inserted
//   - already_active: a row exists with reverted_at NULL (no-op, original row unchanged)
//   - reactivated: a row exists but was reverted; it is re-activated with new
//     created_by, created_at, resource_path, reason, and reverted_at = NULL
//
// The caller must provide a transaction (txs) for the read and write to be
// atomic under SQLite's single-writer model.
func (db *Database) AddProjectExclusionIfAbsent(projectID int64, contentHash, resourcePath, reason string, userID int64, tx *sql.Tx) (ExclusionWriteOutcome, error) {
	if contentHash == "" {
		return "", fmt.Errorf("content_hash is empty: cannot create exclusion without a content hash")
	}
	// Read existing row inside the transaction.
	var existingID int64
	var existingRevertedAt sql.NullTime
	var existingCreatedBy int64
	var existingCreatedAt time.Time
	err := tx.QueryRow(
		`SELECT id, reverted_at, created_by, created_at FROM project_exclusions
		 WHERE project_id = ? AND content_hash = ?`,
		projectID, contentHash,
	).Scan(&existingID, &existingRevertedAt, &existingCreatedBy, &existingCreatedAt)
	if err == sql.ErrNoRows {
		// No row exists â€” insert new.
		_, err := tx.Exec(
			`INSERT INTO project_exclusions (project_id, content_hash, resource_path, reason, created_by)
			 VALUES (?, ?, ?, ?, ?)`,
			projectID, contentHash, resourcePath, reason, userID,
		)
		if err != nil {
			return "", err
		}
		return ExclusionCreated, nil
	}
	if err != nil {
		return "", err
	}
	if !existingRevertedAt.Valid {
		// Row exists and is active â€” no-op, keep original created_by/created_at.
		return ExclusionAlreadyActive, nil
	}
	// Row exists but was reverted â€” reactivate with new values.
	_, err = tx.Exec(
		`UPDATE project_exclusions
		 SET resource_path = ?, reason = ?, created_by = ?, created_at = CURRENT_TIMESTAMP, reverted_at = NULL
		 WHERE id = ? AND project_id = ?`,
		resourcePath, reason, userID, existingID, projectID,
	)
	if err != nil {
		return "", err
	}
	return ExclusionReactivated, nil
}

// RevertProjectExclusion re-includes content previously excluded. Both ids
// scope the same statement, so an exclusion id from another project matches
// no row and changes nothing. Returns true when a row was actually reverted.
func (db *Database) RevertProjectExclusion(projectID, exclusionID int64, txs ...*sql.Tx) (bool, error) {
	result, err := db.exec(firstTx(txs),
		`UPDATE project_exclusions SET reverted_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND project_id = ? AND reverted_at IS NULL`,
		exclusionID, projectID,
	)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// ListProjectExclusions returns the active (non-reverted) exclusions of one
// project, newest first. The content hash is deliberately not selected: it
// must never reach a response payload.
func (db *Database) ListProjectExclusions(projectID int64) ([]ProjectExclusion, error) {
	rows, err := db.conn.Query(
		`SELECT pe.id, pe.project_id, pe.resource_path, pe.reason, pe.created_by, u.username, pe.created_at
		 FROM project_exclusions pe JOIN users u ON pe.created_by = u.id
		 WHERE pe.project_id = ? AND pe.reverted_at IS NULL
		 ORDER BY pe.created_at DESC, pe.id DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exclusions []ProjectExclusion
	for rows.Next() {
		var e ProjectExclusion
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.ResourcePath, &e.Reason, &e.CreatedBy, &e.Username, &e.CreatedAt); err != nil {
			continue
		}
		exclusions = append(exclusions, e)
	}
	return exclusions, rows.Err()
}

// ListProjectExclusionHashes returns the project's active excluded hashes as
// a plain set. This is the push-path hot entry: one query per push, and the
// per-op membership check allocates nothing.
func (db *Database) ListProjectExclusionHashes(projectID int64) (map[string]struct{}, error) {
	rows, err := db.conn.Query(
		`SELECT content_hash FROM project_exclusions
		 WHERE project_id = ? AND reverted_at IS NULL`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	set := make(map[string]struct{})
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			continue
		}
		set[hash] = struct{}{}
	}
	return set, rows.Err()
}

// GetProjectExtensionRules returns every rule configured for a project,
// ordered by extension so the UI renders a stable chip list (D-07/D-08).
func (db *Database) GetProjectExtensionRules(projectID int64) ([]ProjectExtensionRule, error) {
	rows, err := db.conn.Query(
		`SELECT project_id, ext, rule FROM project_extension_rules
		 WHERE project_id = ? ORDER BY ext`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []ProjectExtensionRule
	for rows.Next() {
		var r ProjectExtensionRule
		if err := rows.Scan(&r.ProjectID, &r.Ext, &r.Rule); err != nil {
			continue
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

// ReplaceProjectExtensionRules mirrors the authority's effective rule set for
// one project instance (hosted custodian or collaborator share). It clears the
// old set first so a removed rule on the authority also disappears here.
// Invalid extensions/rules are skipped, never stored.
func (db *Database) ReplaceProjectExtensionRules(projectID int64, rules map[string]string) error {
	if projectID <= 0 {
		return fmt.Errorf("invalid project id")
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM project_extension_rules WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	for ext, rule := range rules {
		ext, nerr := NormalizeExtensionRuleExt(ext)
		if nerr != nil || !ValidExtensionRule(rule) {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO project_extension_rules (project_id, ext, rule) VALUES (?, ?, ?)
			 ON CONFLICT(project_id, ext) DO UPDATE SET rule = excluded.rule`,
			projectID, ext, rule); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetProjectExtensionRule inserts or replaces one rule for a project's
// extension. Both fields are validated at the boundary (T-23.19-08).
func (db *Database) SetProjectExtensionRule(projectID int64, ext, rule string) error {
	if projectID <= 0 {
		return fmt.Errorf("invalid project id")
	}
	ext, err := NormalizeExtensionRuleExt(ext)
	if err != nil {
		return err
	}
	if !ValidExtensionRule(rule) {
		return fmt.Errorf("invalid extension rule")
	}
	_, err = db.conn.Exec(
		`INSERT INTO project_extension_rules (project_id, ext, rule) VALUES (?, ?, ?)
		 ON CONFLICT(project_id, ext) DO UPDATE SET rule = excluded.rule`,
		projectID, ext, rule)
	return err
}

// DeleteProjectExtensionRule removes one extension rule. A missing rule is a
// no-op so a repeated delete stays idempotent.
func (db *Database) DeleteProjectExtensionRule(projectID int64, ext string) error {
	ext, err := NormalizeExtensionRuleExt(ext)
	if err != nil {
		return err
	}
	_, err = db.conn.Exec(`DELETE FROM project_extension_rules WHERE project_id = ? AND ext = ?`, projectID, ext)
	return err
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
