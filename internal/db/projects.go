package db

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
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
	// G-24.15-5A: the project's identity is global from creation, not the local
	// integer id. The local id stays an internal detail and may repeat on
	// another node.
	gid := GenerateGlobalProjectID()
	result, err := db.conn.Exec(
		`INSERT INTO projects (name, description, storage_path, owner_id, global_id) VALUES (?, ?, ?, ?, ?)`,
		name, description, storagePath, ownerID, gid,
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
		GlobalID:    gid,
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

// ListAllProjects returns every project row with the same shape as
// ListProjects but without the owner/member filter. 24.15-08: the
// server_admin operator view (ProjectsHandler.handleList) uses it so the
// custodian panel seeds hosted ids (T-24.15-15: gate stays gateMW,
// response fields unchanged); it predates that use for upload GC.
func (db *Database) ListAllProjects() ([]Project, error) {
	rows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at,
		 COALESCE(p.locked_until_synced, 0),
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 ORDER BY p.created_at DESC`,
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

// GetProjectGlobalID returns the project's global identity (global_id). It is a
// narrow helper used when callers need the cross-node identity without widening
// GetProjectByID's scan shape. An empty string means no global id is set.
func (db *Database) GetProjectGlobalID(id int64) (string, error) {
	var globalID string
	if err := db.conn.QueryRow(`SELECT COALESCE(global_id, '') FROM projects WHERE id = ?`, id).Scan(&globalID); err != nil {
		return "", err
	}
	return strings.TrimSpace(globalID), nil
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
