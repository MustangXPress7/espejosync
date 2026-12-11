package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"golang.org/x/crypto/bcrypt"
	"fmt"
	"strings"
	"time"
)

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
