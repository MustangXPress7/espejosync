package db

import (
	"database/sql"
	"strings"
	"time"
)

const pendingChangeColumns = `pc.id, pc.project_id, pc.user_id, u.username, pc.action, pc.source_path, pc.target_path, pc.details, pc.raw_status, pc.state, pc.created_at, pc.reviewed_at, pc.reviewed_by, pc.applied_at, pc.auto_revert_at, pc.snapshot_path, pc.source_instance, pc.instance_name, pc.content_hash, COALESCE(pc.staged_key, ''), COALESCE(pc.author_did, ''), COALESCE(pc.rejection_reason, '')`

func scanPendingChanges(rows *sql.Rows) ([]PendingChange, error) {
	var changes []PendingChange
	for rows.Next() {
		var c PendingChange
		var reviewedAt, appliedAt, autoRevertAt sql.NullTime
		var reviewedBy sql.NullInt64
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.UserID, &c.Username, &c.Action, &c.SourcePath, &c.TargetPath, &c.Details, &c.Status, &c.State, &c.CreatedAt, &reviewedAt, &reviewedBy, &appliedAt, &autoRevertAt, &c.SnapshotPath, &c.SourceInstance, &c.InstanceName, &c.ContentHash, &c.StagedKey, &c.AuthorDID, &c.RejectionReason); err != nil {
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

// MarkPendingChangeApplied marks a parking change as applied with a snapshot
// and no automatic-revert deadline. Replaced SetPendingChangeApplied /
// SetPendingChangeAppliedNoAutoRevert after the temporal review path
// (/api/sync/review + auto-revert) was retired in favor of /api/sync/decide
// (24.7-10).
func (db *Database) MarkPendingChangeApplied(id int64, snapshotPath string, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'applied', raw_status = 'applied', snapshot_path = ?, applied_at = CURRENT_TIMESTAMP, auto_revert_at = NULL, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		snapshotPath, id,
	)
	return err
}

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

// RejectPendingChange registra el rechazo de un cambio pendiente de forma
// persistente: la fila se conserva con state='rejected' y el motivo del
// rechazo (rejection_reason) para que el colaborador pueda leerlo, sin crear
// un cambio nuevo observable (24.7-12, Opción C).
func (db *Database) RejectPendingChange(id, reviewerID int64, rejectionReason string, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'rejected', raw_status = 'rejected', rejection_reason = ?, reviewed_at = CURRENT_TIMESTAMP, reviewed_by = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_changes'`,
		rejectionReason, reviewerID, id,
	)
	return err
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
	if err := row.Scan(&c.ID, &c.ProjectID, &c.UserID, &c.Username, &c.Action, &c.SourcePath, &c.TargetPath, &c.Details, &c.Status, &c.State, &c.CreatedAt, &reviewedAt, &reviewedBy, &appliedAt, &autoRevertAt, &c.SnapshotPath, &c.SourceInstance, &c.InstanceName, &c.ContentHash, &c.StagedKey, &c.AuthorDID, &c.RejectionReason); err != nil {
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
