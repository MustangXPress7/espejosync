package db

import (
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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


// CreateLocalBackup records a backup of a file that would be overwritten during
// conflict resolution. category is used to decide fingerprinting comparison.
func (db *Database) CreateLocalBackup(projectID int64, originalPath, backupPath, category string, decision string, size int64, incomingChangeID *int64) (int64, error) {
	return db.CreateLocalBackupWithHash(projectID, originalPath, backupPath, category, decision, size, incomingChangeID, "")
}

// CreateLocalBackupWithHash records a backup and links it to a content-addressed
// hash (when the content store was used). contentHash may be empty for legacy/fallback rows.
func (db *Database) CreateLocalBackupWithHash(projectID int64, originalPath, backupPath, category string, decision string, size int64, incomingChangeID *int64, contentHash string) (int64, error) {
	if decision == "" {
		decision = "overwrite"
	}
	result, err := db.conn.Exec(
		`INSERT INTO local_backups (project_id, original_path, backup_path, category, size, decision, incoming_change_id, content_hash)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, originalPath, backupPath, category, size, decision, incomingChangeID, contentHash,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// ListLocalBackups returns all backups for a project, ordered by creation time.
func (db *Database) ListLocalBackups(projectID int64) ([]LocalBackup, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, original_path, backup_path, category, size, decision, incoming_change_id, content_hash, created_at, restored_at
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
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.OriginalPath, &b.BackupPath, &b.Category, &b.Size, &b.Decision, &b.IncomingChangeID, &b.ContentHash, &b.CreatedAt, &b.RestoredAt); err != nil {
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
		`SELECT id, project_id, original_path, backup_path, category, size, decision, incoming_change_id, content_hash, created_at, restored_at
		 FROM local_backups WHERE id = ?`,
		id,
	)
	var b LocalBackup
	if err := row.Scan(&b.ID, &b.ProjectID, &b.OriginalPath, &b.BackupPath, &b.Category, &b.Size, &b.Decision, &b.IncomingChangeID, &b.ContentHash, &b.CreatedAt, &b.RestoredAt); err != nil {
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