package db

import (
	"database/sql"
	"time"
)

// CreateIncomingChange records a received owner change awaiting local
// acceptance. If a pending change for the same path already exists it is
// replaced, so re-downloads keep a single entry.
//
// mtime and hash carry the owner's fingerprint for conflict detection
// (RP-05): compare against the local file at decision time to surface a
// conflict instead of blind overwrite.
//
// state/raw_status are stored as (derived parking projection, source raw). For a
// new pending review row that means ('delivered','pending') by design: "delivered
// to the collaborator for review" is not the same as a raw "pending" decision.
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
	// state stores the derived parking projection; raw_status keeps the source
	// status. The pair is intentionally (projection, raw) as in CreateIncomingChange.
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
