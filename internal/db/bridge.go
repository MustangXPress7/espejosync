package db

import (
	"database/sql"
	"fmt"
)

// GetBridgeState returns the OWNER-side bridge state for a project (row with
// no remote scope).
func (db *Database) GetBridgeState(projectID int64) (*BridgeState, error) {
	row := db.conn.QueryRow(`SELECT project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at FROM bridge_state WHERE project_id = ? AND remote_project_id IS NULL ORDER BY id LIMIT 1`, projectID)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// SetBridgeState creates or updates the OWNER-side bridge state for a project
// (the row with no remote scope). UPDATE-first because NULL never matches an
// ON CONFLICT target: at most one unscoped row per project may exist, and the
// ORDER BY id in GetBridgeState keeps the oldest if one ever slips through a
// concurrent double-enable.
func (db *Database) SetBridgeState(state *BridgeState) error {
	res, err := db.conn.Exec(
		`UPDATE bridge_state SET
		 bridge_instance_id = ?,
		 last_owner_manifest = ?,
		 last_bridge_manifest = ?,
		 local_project_id = ?,
		 last_sync_at = ?
		 WHERE project_id = ? AND remote_project_id IS NULL`,
		state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.LastSyncAt,
		state.ProjectID,
	)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		return nil
	}
	_, err = db.conn.Exec(
		`INSERT INTO bridge_state (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
		 VALUES (?, ?, ?, ?, ?, NULL, ?)`,
		state.ProjectID, state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.LastSyncAt,
	)
	return err
}

// GetBridgeStateByRemote returns the bridge state owned by one remote_projects
// row (22.11-02 v39 row scope, F-04).
func (db *Database) GetBridgeStateByRemote(remoteID int64) (*BridgeState, error) {
	row := db.conn.QueryRow(`SELECT project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at FROM bridge_state WHERE remote_project_id = ?`, remoteID)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// GetBridgeStateForServing resolves the state a bridge SERVES to collaborators
// pulling project_id.
func (db *Database) GetBridgeStateForServing(ownerProjectID int64) (*BridgeState, error) {
	if state, err := db.GetBridgeState(ownerProjectID); err == nil {
		return state, nil
	}
	row := db.conn.QueryRow(
		`SELECT b.project_id, b.bridge_instance_id, b.last_owner_manifest, b.last_bridge_manifest, b.local_project_id, b.remote_project_id, b.last_sync_at
		 FROM bridge_state b JOIN remote_projects r ON r.id = b.remote_project_id
		 WHERE b.project_id = ? AND r.is_bridge = 1 AND r.revoked_at IS NULL
		 ORDER BY b.id DESC LIMIT 1`,
		ownerProjectID,
	)
	var s BridgeState
	var lastOwner, lastBridge string
	var remote sql.NullInt64
	if err := row.Scan(&s.ProjectID, &s.BridgeInstanceID, &lastOwner, &lastBridge, &s.LocalProjectID, &remote, &s.LastSyncAt); err != nil {
		return nil, err
	}
	s.LastOwnerManifest = lastOwner
	s.LastBridgeManifest = lastBridge
	s.RemoteProjectID = remote.Int64
	return &s, nil
}

// SetBridgeStateRemote creates or updates the bridge state of one
// remote_projects row, keyed by remote_project_id.
func (db *Database) SetBridgeStateRemote(state *BridgeState) error {
	if state.RemoteProjectID == 0 {
		return fmt.Errorf("bridge_state: remote scope required (got 0)")
	}
	_, err := db.conn.Exec(
		`INSERT INTO bridge_state (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(remote_project_id) DO UPDATE SET
		 project_id = excluded.project_id,
		 bridge_instance_id = excluded.bridge_instance_id,
		 last_owner_manifest = excluded.last_owner_manifest,
		 last_bridge_manifest = excluded.last_bridge_manifest,
		 local_project_id = excluded.local_project_id,
		 last_sync_at = excluded.last_sync_at`,
		state.ProjectID, state.BridgeInstanceID, state.LastOwnerManifest, state.LastBridgeManifest, state.LocalProjectID, state.RemoteProjectID, state.LastSyncAt,
	)
	return err
}

// LocalMirrorProjectID resolves the local mirror project serving one remote
// row through its remote-scoped bridge state (0 when the row is a direct
// share with no mirror registration).
func (db *Database) LocalMirrorProjectID(remoteID int64) int64 {
	state, err := db.GetBridgeStateByRemote(remoteID)
	if err != nil || state == nil {
		return 0
	}
	return state.LocalProjectID
}

// ClearBridgeState removes all rows from bridge_state.
func (db *Database) ClearBridgeState() error {
	_, err := db.conn.Exec(`DELETE FROM bridge_state`)
	return err
}
