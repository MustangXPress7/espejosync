package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (db *Database) AddRemoteProject(serverURL, projectName string, projectID int64, folderPath, access, username, password, tailcatAddr string, tailcatPort int) error {
	// 22.6-B3: a name of " " looks blank on screen but is not equal to "", so
	// it survives every "is the name empty?" check downstream and leaves a card
	// with nothing on its title line. Trim on the way in.
	// G-24.15-5A: when this node owns the local project, carry its global id
	// into the remote row. A collaborator's row has no local project and keeps
	// an empty global id until the signed invite supplies it.
	globalID, _ := db.GlobalIDForProject(projectID)
	_, err := db.conn.Exec(
		`INSERT OR REPLACE INTO remote_projects (server_url, project_id, global_project_id, project_name, folder_path, access, username, password, tailcat_addr, tailcat_port) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		serverURL, projectID, globalID, strings.TrimSpace(projectName), folderPath, access, username, password, tailcatAddr, tailcatPort,
	)
	return err
}

// GlobalIDForProject returns the stable global identity of a local project.
// An empty result (or an error) means the id is not known on this node.
func (db *Database) GlobalIDForProject(projectID int64) (string, error) {
	var gid string
	err := db.conn.QueryRow(`SELECT global_id FROM projects WHERE id = ?`, projectID).Scan(&gid)
	return gid, err
}

// SetRemoteProjectGlobalID binds a remote row to the global identity carried
// by the authority-signed invitation. It never overwrites a known identity.
func (db *Database) SetRemoteProjectGlobalID(id int64, globalID string) error {
	globalID = strings.TrimSpace(globalID)
	if globalID == "" {
		return nil
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET global_project_id = ? WHERE id = ? AND (global_project_id = '' OR global_project_id IS NULL)`, globalID, id)
	return err
}

// SetRemoteProjectInviteToken persists the authority-signed invitation token
// on a collaborator's remote project. The same token is the read-only grant:
// no second credential is minted or stored (INV-10/16).
func (db *Database) SetRemoteProjectInviteToken(id int64, token string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET invite_token = ? WHERE id = ?`, token, id)
	return err
}

// SetRemoteProjectName fills in the project name of a remote project whose name
// is currently blank (22.6-B3). It is deliberately NOT an unconditional UPDATE:
// the owner's name is the authoritative one and this method only ever repairs a
// row that is missing it, so a later rename on the owner side can still be
// picked up through UpdateRemoteProjectConnection.
func (db *Database) SetRemoteProjectName(id int64, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return false, nil
	}
	res, err := db.conn.Exec(
		`UPDATE remote_projects SET project_name = ? WHERE id = ? AND TRIM(project_name) = ''`,
		name, id,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListOrphanRemoteProjects returns the remote-project rows that can never
// become anything useful (22.6-B3): no name, no local folder to sync into, and
// no manifest ever received — leftovers of a join that never completed.
//
// A blank name alone is NOT enough on purpose. A row that already has a local
// path or a manifest is a real project whose name simply failed to come
// through at creation; those are repaired from the owner on the next sync
// (SyncClient.repairRemoteProjectName) and, failing that, are left for the
// user to remove — silently deleting a project with files behind it would be
// the exact data loss this phase exists to prevent.
func (db *Database) ListOrphanRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE TRIM(project_name) = ''
		   AND TRIM(COALESCE(local_path, '')) = ''
		   AND TRIM(COALESCE(last_manifest, '')) = ''`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridge int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridge != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		out = append(out, p)
	}
	return out, err
}

func (db *Database) DeleteRemoteProject(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, id)
	if err != nil {
		return err
	}
	_, err = db.conn.Exec(`DELETE FROM remote_projects WHERE id = ?`, id)
	return err
}

// RemoteProjectPurgeReport lists what a purge actually removed, so the UI can
// tell the user instead of silently leaving a half-cleaned project behind
// (22.6-B2).
type RemoteProjectPurgeReport struct {
	IncomingChanges int `json:"incoming_changes"`
	LocalBackups    int `json:"local_backups"`
	TrashItems      int `json:"trash_items"`
	PendingChanges  int `json:"pending_changes"`
	BridgeQueues    int `json:"bridge_queues"`
	ManifestCache   int `json:"manifest_cache"`
	BridgeState     int `json:"bridge_state"`
	RemoteProject   int `json:"remote_project"`
}

// Total is the number of database rows the purge deleted.
func (r RemoteProjectPurgeReport) Total() int {
	return r.IncomingChanges + r.LocalBackups + r.TrashItems + r.PendingChanges +
		r.BridgeQueues + r.ManifestCache + r.BridgeState + r.RemoteProject
}

// CountRemoteProjectResidue reports how many rows a purge WOULD delete, without
// deleting anything. The confirm dialog uses it to show real numbers instead of
// a generic "are you sure". Scoped exactly like the purge: mirror-space rows
// resolve through the remote-scoped bridge state, and pending_changes always
// reads 0 (no pending row belongs to a remote share — see PurgeRemoteProject).
func (db *Database) CountRemoteProjectResidue(rp *RemoteProject) (RemoteProjectPurgeReport, error) {
	var rep RemoteProjectPurgeReport
	counts := []struct {
		query string
		args  []interface{}
		dst   *int
	}{
		{`SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.IncomingChanges},
		{`SELECT COUNT(*) FROM local_backups WHERE incoming_change_id IN
		    (SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?)`,
			[]interface{}{int64(rp.ID)}, &rep.LocalBackups},
		{`SELECT COUNT(*) FROM trash_items WHERE remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.TrashItems},
		{`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, []interface{}{db.LocalMirrorProjectID(int64(rp.ID))}, &rep.BridgeQueues},
		{`SELECT COUNT(*) FROM project_manifest_cache WHERE project_id = ?`, []interface{}{db.LocalMirrorProjectID(int64(rp.ID))}, &rep.ManifestCache},
		{`SELECT COUNT(*) FROM bridge_state WHERE remote_project_id = ?`, []interface{}{int64(rp.ID)}, &rep.BridgeState},
		{`SELECT COUNT(*) FROM remote_projects WHERE id = ?`, []interface{}{int64(rp.ID)}, &rep.RemoteProject},
	}
	for _, c := range counts {
		if err := db.conn.QueryRow(c.query, c.args...).Scan(c.dst); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// PurgeRemoteProject deletes a remote project AND every row that only existed to
// serve it. DeleteRemoteProject used to remove incoming_changes and the row
// itself, which left five kinds of residue behind (22.6-B2):
//
//   - local_backups keyed to incoming_change_id: the change is gone, the backup
//     row survives pointing at a change that no longer exists, and the .espejosync
//     copies it names are unreferenced.
//   - trash_items: parked deletes that TrashPurgeLoop would later try to purge
//     using a remote project that is no longer there.
//   - bridge_queues and project_manifest_cache of the row's local mirror
//     project (22.11-02/F-04: resolved through the remote-scoped bridge_state,
//     never through the owner's project id — the old project_id deletes hit
//     whatever local project happened to share the number, usually the
//     node's own first project, and missed the mirror's real rows).
//   - project_manifest_cache, a stale manifest that makes a re-joined project
//     believe it is already up to date.
//
// pending_changes are deliberately NOT deleted here: their project_id is
// always a local project (owner-side review rows from handlePush/handleUpload
// on this node), so scoping them to the foreign owner number could only ever
// delete an unrelated local project's review queue on numeric coincidence.
//
// The row's own bridge_state registration (22.11-03/F-06) goes in the same
// transaction, keyed to remote_project_id — the same row scope F-04
// established — so a deleted remote leaves no orphan bridge row behind. A
// direct share never registers, so its delete matches zero rows.
//
// All of it runs in one transaction: a partial purge would leave exactly the
// orphans this exists to remove. The caller is responsible for the on-disk
// workspace (.espejosync, .pending) and must read rp before calling.
func (db *Database) PurgeRemoteProject(rp *RemoteProject) (RemoteProjectPurgeReport, error) {
	var rep RemoteProjectPurgeReport
	tx, err := db.conn.Begin()
	if err != nil {
		return rep, err
	}
	defer tx.Rollback()

	// F-04 row scope: the local mirror project serving THIS remote row.
	// Resolved before any delete. 0 for direct shares (they never enqueue
	// bridge rows and serve no mirror cache), in which case the two
	// mirror-scoped deletes below match zero rows by construction
	// (project ids start at 1).
	mirrorID := db.LocalMirrorProjectID(int64(rp.ID))

	exec := func(query string, args ...interface{}) (int64, error) {
		res, err := tx.Exec(query, args...)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		return int64(n), err
	}

	// local_backups first: it references incoming_changes by id and must be
	// collected before those rows disappear.
	if n, err := exec(`DELETE FROM local_backups WHERE incoming_change_id IN
		(SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?)`,
		int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.LocalBackups = int(n)
	}
	if n, err := exec(`DELETE FROM parking WHERE source = 'incoming_changes' AND remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.IncomingChanges = int(n)
	}
	if n, err := exec(`DELETE FROM trash_items WHERE remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.TrashItems = int(n)
	}
	if n, err := exec(`DELETE FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, mirrorID); err != nil {
		return rep, err
	} else {
		rep.BridgeQueues = int(n)
	}
	// Legacy table residue was dropped in v57; parking is the only queue now.
	if n, err := exec(`DELETE FROM project_manifest_cache WHERE project_id = ?`, mirrorID); err != nil {
		return rep, err
	} else {
		rep.ManifestCache = int(n)
	}
	if n, err := exec(`DELETE FROM bridge_state WHERE remote_project_id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.BridgeState = int(n)
	}
	if n, err := exec(`DELETE FROM remote_projects WHERE id = ?`, int64(rp.ID)); err != nil {
		return rep, err
	} else {
		rep.RemoteProject = int(n)
	}

	if err := tx.Commit(); err != nil {
		return rep, err
	}
	return rep, nil
}

func (db *Database) ListRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at,
		 (SELECT COUNT(*) FROM parking ic WHERE ic.source = 'incoming_changes' AND ic.remote_project_id = remote_projects.id AND ic.raw_status = 'pending') as incoming_count
		 FROM remote_projects ORDER BY joined_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridge int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt, &p.IncomingCount); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridge != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		// A revoked share carries no entitlement: its incoming count reads 0
		// even if incoming_changes rows still exist for it.
		if p.RevokedAt != nil {
			p.IncomingCount = 0
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}

// ListRemoteProjectsByOwner returns all remote projects for projects owned by
// the given ownerID, optionally filtered by is_bridge. When isBridge is -1,
// no filter is applied (returns both bridge and collaborator rows).
func (db *Database) ListRemoteProjectsByOwner(ownerID int64, isBridge int) ([]RemoteProject, error) {
	query := `SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`
	args := []interface{}{ownerID}
	if isBridge >= 0 {
		query += ` AND is_bridge = ?`
		args = append(args, isBridge)
	}
	query += ` ORDER BY joined_at DESC`
	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridge int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridge != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}



func (db *Database) GetRemoteProject(serverURL string, projectID int64) (*RemoteProject, error) {
	row := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects WHERE server_url = ? AND project_id = ?`,
		serverURL, projectID,
	)
	return scanRemoteProject(row)
}

func (db *Database) GetRemoteProjectByID(id int64) (*RemoteProject, error) {
	row := db.conn.QueryRow(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects WHERE id = ?`,
		id,
	)
	return scanRemoteProject(row)
}

const remoteProjectColumns = `id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at`

// GetRemoteProjectByProjectID resolves a remote row by local project id. When
// a global identity is supplied it discriminates by that identity instead, so
// two owners whose local project id is 1 cannot resolve each other's row (G-24.15-5A).
// A supplied but empty global id is a fence: it never falls back to the local id.
func (db *Database) GetRemoteProjectByProjectID(projectID int64, globalID ...string) (*RemoteProject, error) {
	if len(globalID) > 0 {
		gid := strings.TrimSpace(globalID[0])
		if gid == "" {
			return nil, sql.ErrNoRows
		}
		row := db.conn.QueryRow(
			`SELECT `+remoteProjectColumns+`
			 FROM remote_projects WHERE global_project_id = ?
			 ORDER BY (project_id = ?) DESC, joined_at DESC LIMIT 1`,
			gid, projectID,
		)
		p, err := scanRemoteProject(row)
		if err == nil {
			p.GlobalProjectID = gid
		}
		return p, err
	}
	row := db.conn.QueryRow(
		`SELECT `+remoteProjectColumns+`
		 FROM remote_projects WHERE project_id = ?`,
		projectID,
	)
	p, err := scanRemoteProject(row)
	if err == nil {
		db.loadRemoteProjectGlobal(p)
	}
	return p, err
}

// GetRemoteProjectByGlobalID resolves a remote row solely by its stable global
// identity. The local integer id is not part of the key.
func (db *Database) GetRemoteProjectByGlobalID(globalID string) (*RemoteProject, error) {
	gid := strings.TrimSpace(globalID)
	if gid == "" {
		return nil, sql.ErrNoRows
	}
	row := db.conn.QueryRow(
		`SELECT `+remoteProjectColumns+`
		 FROM remote_projects WHERE global_project_id = ?
		 ORDER BY joined_at DESC LIMIT 1`,
		gid,
	)
	p, err := scanRemoteProject(row)
	if err == nil {
		p.GlobalProjectID = gid
	}
	return p, err
}

func (db *Database) loadRemoteProjectGlobal(p *RemoteProject) {
	if p == nil {
		return
	}
	_ = db.conn.QueryRow(`SELECT global_project_id FROM remote_projects WHERE id = ?`, p.ID).Scan(&p.GlobalProjectID)
}

func scanRemoteProject(row *sql.Row) (*RemoteProject, error) {
	var p RemoteProject
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	if err := row.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	return &p, nil
}

func (db *Database) SetRemoteProjectAutoApply(id int64, value bool) error {
	v := 0
	if value {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET auto_apply = ? WHERE id = ?`, v, id)
	return err
}

func (db *Database) SetRemoteProjectLock(id int64, value bool) error {
	v := 0
	if value {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET locked_until_synced = ? WHERE id = ?`, v, id)
	return err
}

func (db *Database) SetRemoteProjectBridge(id int64, isBridge bool, instanceID string) error {
	v := 0
	if isBridge {
		v = 1
	}
	_, err := db.conn.Exec(`UPDATE remote_projects SET is_bridge = ?, bridge_instance_id = ? WHERE id = ?`, v, instanceID, id)
	return err
}

func (db *Database) UpdateRemoteProjectLocalPath(id int64, localPath string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET local_path = ? WHERE id = ?`, localPath, id)
	return err
}

func (db *Database) UpdateRemoteProjectTailcat(id int64, tailcatAddr string, tailcatPort int) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET tailcat_addr = ?, tailcat_port = ? WHERE id = ?`, tailcatAddr, tailcatPort, id)
	return err
}

func (db *Database) SetRemoteProjectCredentials(id int64, username, password string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET username = ?, password = ? WHERE id = ?`, username, password, id)
	return err
}

func (db *Database) UpdateRemoteProjectConnection(id int64, serverURL, projectName, folderPath, access, username, password, tailcatAddr string, tailcatPort int) error {
	name := strings.TrimSpace(projectName)
	_, err := db.conn.Exec(
		`UPDATE remote_projects
		 SET server_url = ?,
		     project_name = CASE WHEN ? = '' THEN project_name ELSE ? END,
		     folder_path = ?, access = ?, username = ?, password = ?,
		     tailcat_addr = ?, tailcat_port = ?, revoked_at = NULL
		 WHERE id = ?`,
		serverURL, name, name, folderPath, access, username, password, tailcatAddr, tailcatPort, id,
	)
	return err
}

func (db *Database) SetRemoteProjectManifests(id int64, last, outgoing string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET last_manifest = ?, outgoing_manifest = ? WHERE id = ?`, last, outgoing, id)
	return err
}

func (db *Database) SetRemoteProjectOutgoingManifest(id int64, outgoing string) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET outgoing_manifest = ? WHERE id = ?`, outgoing, id)
	return err
}

func (db *Database) UpdateRemoteProjectServerURLByOwner(ownerID int64, newServerURL string, tailcatAddr string, tailcatPort int) error {
	_, err := db.conn.Exec(
		`UPDATE remote_projects SET server_url = ?, tailcat_addr = ?, tailcat_port = ? WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?) AND is_bridge = 1`,
		newServerURL, tailcatAddr, tailcatPort, ownerID,
	)
	return err
}

func (db *Database) TouchRemoteProjectLastSeen(id int64) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET last_seen_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}


func (db *Database) GetProjectManifestCache(projectID int64, globalID ...string) (string, error) {
	if len(globalID) > 0 && strings.TrimSpace(globalID[0]) != "" {
		var manifest string
		gid := strings.TrimSpace(globalID[0])
		err := db.conn.QueryRow(`SELECT manifest FROM project_manifest_cache WHERE global_project_id = ?`, gid).Scan(&manifest)
		return manifest, err
	}
	var manifest string
	err := db.conn.QueryRow(`SELECT manifest FROM project_manifest_cache WHERE project_id = ?`, projectID).Scan(&manifest)
	if err != nil {
		return "", err
	}
	return manifest, nil
}

// SetProjectManifestCacheGlobal stores a project's cached manifest under its
// stable global identity, so a transferred/recreated local row keeps its cache.
func (db *Database) SetProjectManifestCacheGlobal(globalID, manifest string) error {
	gid := strings.TrimSpace(globalID)
	if gid == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`INSERT INTO project_manifest_cache (project_id, global_project_id, manifest) VALUES (?, ?, ?)
		 ON CONFLICT(global_project_id) WHERE global_project_id <> '' DO UPDATE SET manifest = excluded.manifest, updated_at = CURRENT_TIMESTAMP`,
		0, gid, manifest,
	)
	return err
}

func (db *Database) ListCollaboratorRemoteProjects() ([]RemoteProject, error) {
	rows, err := db.conn.Query(
		`SELECT id, server_url, project_id, project_name, folder_path, access, username, password, local_path, last_manifest, outgoing_manifest, auto_apply, is_bridge, bridge_instance_id, tailcat_addr, tailcat_port, revoked_at, last_seen_at, joined_at
		 FROM remote_projects
		 WHERE is_bridge = 0
		 ORDER BY joined_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []RemoteProject
	for rows.Next() {
		var p RemoteProject
		var revokedAt, lastSeenAt sql.NullTime
		var autoApply, isBridgeVal int
		if err := rows.Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridgeVal, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt); err != nil {
			continue
		}
		p.AutoApply = autoApply != 0
		p.IsBridge = isBridgeVal != 0
		if revokedAt.Valid {
			p.RevokedAt = &revokedAt.Time
		}
		if lastSeenAt.Valid {
			p.LastSeenAt = &lastSeenAt.Time
		}
		projects = append(projects, p)
	}
	if projects == nil {
		projects = []RemoteProject{}
	}
	return projects, nil
}

func (db *Database) HasActiveRemoteProject(projectID int64) (bool, error) {
	var one int
	err := db.conn.QueryRow(
		`SELECT 1 FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL LIMIT 1`,
		projectID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (db *Database) RegisterBridgeMirror(rpID, localProjectID int64) (string, error) {
	rp, err := db.GetRemoteProjectByID(rpID)
	if err != nil {
		return "", fmt.Errorf("remote project not found: %w", err)
	}
	instanceID, _ := db.GetOrCreateInstanceID()
	if err := db.SetRemoteProjectBridge(rpID, true, instanceID); err != nil {
		return "", err
	}
	now := time.Now()
	if err := db.SetBridgeStateRemote(&BridgeState{
		ProjectID:          rp.ProjectID,
		BridgeInstanceID:   instanceID,
		LastOwnerManifest:  "{}",
		LastBridgeManifest: "{}",
		LocalProjectID:     localProjectID,
		RemoteProjectID:    rpID,
		LastSyncAt:         &now,
	}); err != nil {
		return "", err
	}
	return instanceID, nil
}

// FindRemoteProjectForReconnect matches by the project's global identity when
// one is supplied. A row with an empty global id is never used for a global
// reconnect (fence): it fails honestly instead of pairing by the local id.
func (db *Database) FindRemoteProjectForReconnect(projectID int64, projectName string, globalID ...string) (*RemoteProject, error) {
	if len(globalID) > 0 {
		gid := strings.TrimSpace(globalID[0])
		if gid == "" {
			return nil, sql.ErrNoRows
		}
		p, err := scanRemoteProject(db.conn.QueryRow(
			`SELECT `+remoteProjectColumns+`
			 FROM remote_projects
			 WHERE global_project_id = ? AND is_bridge = 0
			 ORDER BY (project_name = ?) DESC, joined_at DESC
			 LIMIT 1`,
			gid, projectName,
		))
		if err == nil {
			p.GlobalProjectID = gid
		}
		return p, err
	}
	p := &RemoteProject{}
	var revokedAt, lastSeenAt sql.NullTime
	var autoApply, isBridge int
	err := db.conn.QueryRow(
		`SELECT `+remoteProjectColumns+`
		 FROM remote_projects
		 WHERE project_id = ? AND is_bridge = 0
		 ORDER BY (project_name = ?) DESC, joined_at DESC
		 LIMIT 1`,
		projectID, projectName,
	).Scan(&p.ID, &p.ServerURL, &p.ProjectID, &p.ProjectName, &p.FolderPath, &p.Access, &p.Username, &p.Password, &p.LocalPath, &p.LastManifest, &p.OutgoingManifest, &autoApply, &isBridge, &p.BridgeInstanceID, &p.TailcatAddr, &p.TailcatPort, &revokedAt, &lastSeenAt, &p.JoinedAt)
	if err != nil {
		return nil, err
	}
	p.AutoApply = autoApply != 0
	p.IsBridge = isBridge != 0
	if revokedAt.Valid {
		p.RevokedAt = &revokedAt.Time
	}
	if lastSeenAt.Valid {
		p.LastSeenAt = &lastSeenAt.Time
	}
	db.loadRemoteProjectGlobal(p)
	return p, nil
}

func (db *Database) SetProjectManifestCache(projectID int64, manifest string) error {
	_, err := db.conn.Exec(
		`INSERT INTO project_manifest_cache (project_id, manifest) VALUES (?, ?)
		 ON CONFLICT(project_id) DO UPDATE SET manifest = excluded.manifest, updated_at = CURRENT_TIMESTAMP`,
		projectID, manifest,
	)
	return err
}

func (db *Database) DeleteProjectManifestCache(projectID int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs), `DELETE FROM project_manifest_cache WHERE project_id = ?`, projectID)
	return err
}

func (db *Database) MarkRemoteProjectRevoked(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs), `UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}


// RevokeRemoteProjectsByServerURL revokes all active remote_projects rows
// matching the given server_url. This is used for mutual
// contact deletion (D-6.1): when a contact with a server_url is deleted, all
// remote projects associated with that server_url are revoked.
// Returns the count of revoked rows.
// RevokeRemoteProject marks a single remote_projects row as revoked.
func (db *Database) RevokeRemoteProject(id int64) error {
	_, err := db.conn.Exec(`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE id = ? AND revoked_at IS NULL`, id)
	return err
}

// RevokeRemoteProjectsByProjectID marks all non-revoked remote_projects rows for
// a given owner project_id as revoked. Returns the number of rows affected.
func (db *Database) RevokeRemoteProjectsByProjectID(projectID int64) (int, error) {
	res, err := db.conn.Exec(`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE project_id = ? AND revoked_at IS NULL`, projectID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (db *Database) RevokeRemoteProjectsByServerURL(userID int64, serverURL string, txs ...*sql.Tx) (int, error) {
	if serverURL == "" {
		return 0, nil
	}
	res, err := db.exec(firstTx(txs),
		`UPDATE remote_projects SET revoked_at = CURRENT_TIMESTAMP WHERE server_url = ? AND revoked_at IS NULL`,
		serverURL,
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}