package db

import (
	"database/sql"
	"strings"
	"time"
)

func (db *Database) GetProjectMembers(projectID, viewerID int64) ([]ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username,
		        COALESCE(c.display_name, u.display_name, u.username) as display_name,
		        pm.folder_path, pm.access
		 FROM project_members pm
		 JOIN users u ON pm.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = pm.user_id
		 WHERE pm.project_id = ? AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		 UNION
		 SELECT 0, p.id, p.owner_id, u.username,
		        COALESCE(c2.display_name, u.display_name, u.username) as display_name,
		        '/', 'owner'
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 LEFT JOIN contacts c2 ON c2.local_user_id = ? AND c2.remote_user_id = p.owner_id
		 WHERE p.id = ? AND p.owner_id NOT IN (SELECT user_id FROM project_members WHERE project_id = ?)`,
		viewerID, projectID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%", viewerID, projectID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.DisplayName, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		members = append(members, m)
	}
	return members, nil
}

func (db *Database) GetUserProjects(userID int64) ([]ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username, COALESCE(u.display_name, ''), pm.folder_path, pm.access
		 FROM project_members pm JOIN users u ON pm.user_id = u.id
		 WHERE pm.user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.DisplayName, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		members = append(members, m)
	}
	return members, nil
}

func (db *Database) IsProjectOwner(projectID, userID int64) bool {
	var count int
	db.conn.QueryRow(`SELECT COUNT(*) FROM projects WHERE id = ? AND owner_id = ?`, projectID, userID).Scan(&count)
	return count > 0
}

// GetProjectMember returns the member row for a user in a project, or an error
// if the user is not a member (also used to detect revoked members). Cuando el
// usuario tiene varias filas (p.ej. ro en "/" y rw en "/footage") se prefiere
// la fila rw, que es la mas permisiva y la que gates handlePush.
func (db *Database) GetProjectMember(projectID, userID int64) (*ProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT pm.id, pm.project_id, pm.user_id, u.username, pm.folder_path, pm.access
		 FROM project_members pm JOIN users u ON pm.user_id = u.id
		 WHERE pm.project_id = ? AND pm.user_id = ?`,
		projectID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var best *ProjectMember
	for rows.Next() {
		m := &ProjectMember{}
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Username, &m.FolderPath, &m.Access); err != nil {
			continue
		}
		if best == nil || m.Access == "rw" {
			best = m
			if m.Access == "rw" {
				break
			}
		}
	}
	if best == nil {
		return nil, sql.ErrNoRows
	}
	return best, nil
}

// CheckProjectAccess returns true when userID may act on folderPath within
// projectID. The owner always passes; otherwise a matching membership row with
// sufficient access (rw for write) is required.
func (db *Database) CheckProjectAccess(userID, projectID int64, folderPath string, writeMode bool) bool {
	if db.IsProjectOwner(projectID, userID) {
		return true
	}

	// Normalize folderPath to have leading slash for consistent comparison
	// with project_members.folder_path which always has a leading slash.
	if folderPath != "" && !strings.HasPrefix(folderPath, "/") {
		folderPath = "/" + folderPath
	}

	rows, err := db.conn.Query(
		`SELECT folder_path, access FROM project_members WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	)
	if err != nil {
		return false
	}
	defer rows.Close()

	// A member may hold several rows (e.g. ro on "/" and rw on "/footage").
	// Access is the most permissive match: rw beats ro, and a match on a
	// more specific folder does not cancel an rw on a parent folder. Walk
	// every row and deny only when no row grants access. (Restored
	// pre-24.8-02 semantics: the extraction refactor had narrowed this to
	// exact folder_path equality, which denied members every path inside
	// their granted section.)
	granted := false
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.FolderPath, &m.Access); err != nil {
			continue
		}

		match := false
		if folderPath == m.FolderPath || folderPath == "" {
			match = true
		} else if m.FolderPath == "/" {
			// Root membership covers the whole tree.
			match = strings.HasPrefix(folderPath, "/")
		} else if len(folderPath) > len(m.FolderPath) && folderPath[:len(m.FolderPath)] == m.FolderPath && folderPath[len(m.FolderPath)] == '/' {
			// folderPath is inside the granted folder (slash boundary, so
			// "/sectionA" does not leak into "/sectionAB").
			match = true
		}
		if !match {
			continue
		}

		if !writeMode || m.Access == "rw" || m.Access == "owner" {
			granted = true
			if m.Access == "rw" || m.Access == "owner" {
				return true
			}
		}
	}
	return granted
}

func (db *Database) GetKnownMembers(ownerID, excludeProjectID int64) ([]KnownMember, error) {
	rows, err := db.conn.Query(
		`SELECT u.id, u.username,
		        COALESCE(c.display_name, u.display_name, u.username) as display_name,
		        p.id, p.name,
		        (SELECT a.created_at FROM activity_log a
		          WHERE a.user_id = u.id ORDER BY a.created_at DESC LIMIT 1)
		 FROM project_members pm
		 JOIN users u ON pm.user_id = u.id
		 JOIN projects p ON p.id = pm.project_id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = u.id
		 WHERE p.owner_id = ?
		   AND pm.user_id != ?
		   AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		   AND pm.user_id NOT IN (SELECT user_id FROM project_members WHERE project_id = ?)
		   AND pm.user_id NOT IN (
		       SELECT pi.target_user_id FROM project_invites pi
		       WHERE pi.project_id = ? AND pi.target_user_id IS NOT NULL
		         AND pi.used = 0 AND pi.expires_at > datetime('now'))
		 ORDER BY 6 DESC, display_name COLLATE NOCASE, p.name COLLATE NOCASE`,
		ownerID, ownerID, ownerID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%", excludeProjectID, excludeProjectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []KnownMember
	seen := map[int64]bool{}
	for rows.Next() {
		var m KnownMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.ProjectID, &m.ProjectName, &m.LastActivity); err != nil {
			continue
		}
		if seen[m.UserID] {
			continue
		}
		seen[m.UserID] = true
		members = append(members, m)
	}
	return members, nil
}

func (db *Database) GetKnownConnections(ownerID int64) ([]KnownConnection, error) {
	rows, err := db.conn.Query(
		`WITH owner_projects AS (
		     SELECT id, name FROM projects WHERE owner_id = ?
		 ),
		 candidates AS (
		     SELECT DISTINCT pm.user_id
		     FROM project_members pm
		     JOIN owner_projects op ON op.id = pm.project_id
		     JOIN users u ON u.id = pm.user_id
		     WHERE pm.user_id != ?
		       AND u.username NOT LIKE ? AND u.username NOT LIKE ?
		 )
		 SELECT c.user_id, u.username, COALESCE(u.display_name, ''), op.id, op.name,
		        EXISTS (SELECT 1 FROM project_members pm2
		                WHERE pm2.project_id = op.id AND pm2.user_id = c.user_id),
		        EXISTS (SELECT 1 FROM project_invites pi
		                WHERE pi.project_id = op.id AND pi.target_user_id = c.user_id
		                  AND pi.used = 0 AND pi.expires_at > datetime('now')),
		        (SELECT a.created_at FROM activity_log a
		         WHERE a.user_id = c.user_id ORDER BY a.created_at DESC LIMIT 1)
		 FROM candidates c
		 JOIN users u ON u.id = c.user_id
		 CROSS JOIN owner_projects op
		 ORDER BY 8 DESC, COALESCE(u.display_name, u.username) COLLATE NOCASE, op.name COLLATE NOCASE`,
		ownerID, ownerID, SyncCredentialUsernamePrefix+"%", HostedCredentialUsernamePrefix+"%",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byUser := map[int64]*KnownConnection{}
	var order []int64
	for rows.Next() {
		var (
			userID      int64
			username    string
			displayName string
			projID      int64
			projName    string
			isMember    bool
			hasPending  bool
			last        *time.Time
		)
		if err := rows.Scan(&userID, &username, &displayName, &projID, &projName, &isMember, &hasPending, &last); err != nil {
			continue
		}
		conn, ok := byUser[userID]
		if !ok {
			conn = &KnownConnection{
				UserID:         userID,
				Username:       username,
				DisplayName:    displayName,
				LastActivity:   last,
				OriginProjects: []ProjectRef{},
				Targets:        []ProjectRef{},
			}
			byUser[userID] = conn
			order = append(order, userID)
		}
		ref := ProjectRef{ID: projID, Name: projName}
		if isMember {
			conn.OriginProjects = append(conn.OriginProjects, ref)
		} else if !hasPending {
			conn.Targets = append(conn.Targets, ref)
		}
	}

	conns := make([]KnownConnection, 0, len(order))
	for _, id := range order {
		conns = append(conns, *byUser[id])
	}
	return conns, nil
}
