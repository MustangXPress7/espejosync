package db

import (
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// GetSetting reads a settings key.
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
// the DID of the authority that created it.
func HostedProjectOwnerDIDKey(projectID int64) string {
	return "hosted_owner_did:" + strconv.FormatInt(projectID, 10)
}

// HostedProjectOwnerDIDKeyGlobal keys the trusted owner binding by the
// project's global identity. Two owners whose local project id is 1 no longer
// share one setting key (G-24.15-5A).
func HostedProjectOwnerDIDKeyGlobal(globalID string) string {
	return "hosted_owner_did:" + strings.TrimSpace(globalID)
}

// SetHostedProjectOwnerDIDGlobal records the owner DID under the global id.
func (db *Database) SetHostedProjectOwnerDIDGlobal(globalID, ownerDID string) error {
	ownerDID = strings.TrimSpace(ownerDID)
	globalID = strings.TrimSpace(globalID)
	if globalID == "" || ownerDID == "" {
		return fmt.Errorf("invalid hosted project owner binding")
	}
	return db.SetSetting(HostedProjectOwnerDIDKeyGlobal(globalID), ownerDID)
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
	// Prefer the global-keyed binding when this node can resolve the project's
	// global identity (from a local project or a remote row). Falls back to the
	// legacy local-id key so rows created before v64 keep working.
	// Candidate global identities: this node's own local project first, then
	// the remote row's. On a custodian whose local project id collides with
	// the hosted project's id on the authority, the local identity names a
	// DIFFERENT project and its binding legitimately misses — the remote
	// row's signed identity is the one the accept bound, so a miss on the
	// first candidate must fall through to the second, not to legacy keys.
	var globalCandidates []string
	if gid, err := db.GlobalIDForProject(projectID); err == nil && strings.TrimSpace(gid) != "" {
		globalCandidates = append(globalCandidates, strings.TrimSpace(gid))
	}
	if rp, err := db.GetRemoteProjectByProjectID(projectID); err == nil && rp != nil && strings.TrimSpace(rp.GlobalProjectID) != "" {
		rpGid := strings.TrimSpace(rp.GlobalProjectID)
		already := false
		for _, cand := range globalCandidates {
			if cand == rpGid {
				already = true
			}
		}
		if !already {
			globalCandidates = append(globalCandidates, rpGid)
		}
	}
	for _, globalID := range globalCandidates {
		if did, err := db.GetSetting(HostedProjectOwnerDIDKeyGlobal(globalID)); err == nil && strings.TrimSpace(did) != "" {
			return did, nil
		}
	}
	did, settingErr := db.GetSetting(HostedProjectOwnerDIDKey(projectID))
	if settingErr == nil && strings.TrimSpace(did) != "" {
		return did, nil
	}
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

// GetHostedProjectOwnerDIDGlobal reads the owner binding by global identity.
// It never falls back to the local integer key: a caller that knows the global
// id must fail closed rather than bind another owner's project.
func (db *Database) GetHostedProjectOwnerDIDGlobal(globalID string) (string, error) {
	globalID = strings.TrimSpace(globalID)
	if globalID == "" {
		return "", fmt.Errorf("invalid global project id")
	}
	did, err := db.GetSetting(HostedProjectOwnerDIDKeyGlobal(globalID))
	if err != nil || strings.TrimSpace(did) == "" {
		return "", fmt.Errorf("no owner binding for global project %s", globalID)
	}
	return did, nil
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

// The hosted_ namespace is internal: custodian-minted sync users are named
// hosted_<global project id> (36-char UUID), so the pattern admits that one
// prefixed shape up to its full length. Every other username keeps the
// historical 32-char bound.
var usernamePattern = regexp.MustCompile(`^([a-zA-Z0-9_-]{1,32}|hosted_[a-zA-Z0-9_-]{1,36})$`)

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
