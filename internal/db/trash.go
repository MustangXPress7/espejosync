package db

import (
	"database/sql"
	"time"
)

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
	row := db.conn.QueryRow(`SELECT ` + trashItemColumns + ` FROM trash_items WHERE id = ?`, id)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// ListTrashItemsForProject returns the live entries one user accumulated in one
// shared project, newest first.
func (db *Database) ListTrashItemsForProject(userID, projectID int64) ([]TrashItem, error) {
	rows, err := db.conn.Query(`SELECT ` + trashItemColumns + ` FROM trash_items
		WHERE user_id = ? AND project_id = ? AND restored_at IS NULL AND purged_at IS NULL
		ORDER BY trashed_at DESC, id DESC`, userID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashItems(rows), nil
}

// GetTrashItemForUser retrieves one live entry, scoped to its owner in the same
// statement.
func (db *Database) GetTrashItemForUser(id, userID int64) (*TrashItem, error) {
	row := db.conn.QueryRow(`SELECT ` + trashItemColumns + ` FROM trash_items
		WHERE id = ? AND user_id = ? AND restored_at IS NULL AND purged_at IS NULL`, id, userID)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// GetTrashItemByID retrieves one live entry by ID only (no user scoping).
func (db *Database) GetTrashItemByID(id int64) (*TrashItem, error) {
	row := db.conn.QueryRow(`SELECT ` + trashItemColumns + ` FROM trash_items
		WHERE id = ? AND restored_at IS NULL AND purged_at IS NULL`, id)
	var it TrashItem
	if err := row.Scan(&it.ID, &it.ProjectID, &it.UserID, &it.RemoteProjectID, &it.OriginalPath,
		&it.TrashPath, &it.OriginalHash, &it.Size, &it.TrashedAt, &it.RestoredAt, &it.PurgedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

// ListTrashItemsForOwner returns live trash entries for a specific project owned by the owner.
func (db *Database) ListTrashItemsForOwner(projectID int64) ([]TrashItem, error) {
	rows, err := db.conn.Query(`SELECT ` + trashItemColumns + ` FROM trash_items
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
	rows, err := db.conn.Query(`SELECT ` + trashItemColumns + ` FROM trash_items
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
