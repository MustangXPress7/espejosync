package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
)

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
