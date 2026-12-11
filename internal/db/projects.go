package db

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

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
