package db

import (
	"database/sql"
	"fmt"
	"time"
)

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
		// No row exists — insert new.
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
		// Row exists and is active — no-op, keep original created_by/created_at.
		return ExclusionAlreadyActive, nil
	}
	// Row exists but was reverted — reactivate with new values.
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
