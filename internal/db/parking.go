package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// OwnerPushEntry is a minimal projection of an owner->collaborator shipment
// stored in the parking table (source='owner_push').
type OwnerPushEntry struct {
	ID          int64
	State       string
	RawStatus   string
	CreatedAt   string
	MemberID    int64
	Recipient   string
	Payload     string
	Attempts    int
	NextRetryAt string
	ExpiresAt   string
}

// ListOwnerPushEntries returns the pending owner->collaborator shipments for a
// project so the parking read model can surface them.
func (db *Database) ListOwnerPushEntries(projectID int64) ([]OwnerPushEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, state, raw_status, created_at, legacy_id,
		        COALESCE(recipient,''), COALESCE(payload,''), attempts,
		        COALESCE(next_retry_at,''), COALESCE(expires_at,'')
		 FROM parking WHERE source = 'owner_push' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OwnerPushEntry
	for rows.Next() {
		var e OwnerPushEntry
		if err := rows.Scan(&e.ID, &e.State, &e.RawStatus, &e.CreatedAt, &e.MemberID,
			&e.Recipient, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// BridgeQueueEntry is a minimal projection of a bridge-queue parking row
// (source='bridge_queues') used by the due selector for retry scheduling.
type BridgeQueueEntry struct {
	ID                int64
	ProjectID         int64
	SourceInstanceID  string
	TargetInstanceID  string
	Direction         string
	Payload           string
	State             string
	Attempts          int
	NextRetryAt       string
	ExpiresAt         string
	CreatedAt         string
	ForwardedChangeID int64
}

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

// EnqueueBridgePush registers a pending collaborator->authority shipment marker
// in parking so the bridge can forward it.
func (db *Database) EnqueueBridgePush(projectID int64, sourceInstanceID, targetInstanceID string, payload string, legacyID int64, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	_, err := db.exec(firstTx(txs),
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (?, 'bridge_queues', 'to_authority', 'change', 'parked', 'queued', ?, ?, ?, 0, ?, ?, 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, targetInstanceID, sourceInstanceID, payload,
		now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), legacyID,
	)
	return err
}

// EnqueueOwnerPush registers a pending owner->collaborator shipment marker in
// parking so the UI can show that an "Enviar" is in transit until the
// collaborator pulls. The marker's identity is (project, member user id).
// Re-sending replaces the previous marker instead of accumulating rows.
func (db *Database) EnqueueOwnerPush(projectID, memberUserID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'owner_push' AND project_id = ?
			    AND legacy_source = 'owner_push' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'owner_push', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'owner_push', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), payload,
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ClearOwnerPush removes the pending owner->collaborator marker once the
// collaborator has pulled (received) the project.
func (db *Database) ClearOwnerPush(projectID, memberUserID int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`DELETE FROM parking
		  WHERE source = 'owner_push' AND project_id = ?
		    AND legacy_source = 'owner_push' AND legacy_id = ?`,
		projectID, memberUserID,
	)
	return err
}

// EnqueueBridgePull adds a pull request to the bridge queue for later forwarding.
func (db *Database) EnqueueBridgePull(projectID int64, sourceInstanceID, targetInstanceID, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	_, err := db.exec(firstTx(txs),
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
		 VALUES (?, 'bridge_queues', 'to_collaborator', 'change', 'parked', 'queued', ?, ?, ?, 0, ?, ?, '', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, targetInstanceID, sourceInstanceID, payload,
		now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339),
	)
	return err
}

// BridgeToCollaboratorEntry is a minimal projection of a bridge queue item
// directed to a collaborator (source='bridge_queues', direction='to_collaborator').
type BridgeToCollaboratorEntry struct {
	ID           int64
	ProjectID    int64
	MemberUserID int64
	Paths        []string
	Manifest     string
	OpsJSON      string
	State        string
	RawStatus    string
	Attempts     int
	NextRetryAt  string
	ExpiresAt    string
	CreatedAt    string
}

// EnqueueBridgeToCollaborator inserts a bridge queue item directed to a
// collaborator (owner -> collaborator force push).
func (db *Database) EnqueueBridgeToCollaborator(projectID, memberUserID int64, paths []string, manifest string, opsJSON string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	var ops interface{}
	if opsJSON != "" {
		if err := json.Unmarshal([]byte(opsJSON), &ops); err != nil {
			ops = opsJSON // fallback to raw string
		}
	}
	payload, err := json.Marshal(map[string]interface{}{
		"paths":    paths,
		"manifest": manifest,
		"ops":      ops,
	})
	if err != nil {
		return err
	}
	write := func(tx *sql.Tx) error {
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'bridge_queues' AND project_id = ?
			    AND legacy_source = 'bridge_queues' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'bridge_queues', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'bridge_queues', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), string(payload),
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ListBridgeToCollaborator returns bridge_queues/to_collaborator items for a
// project, for the parking projection.
func (db *Database) ListBridgeToCollaborator(projectID int64) ([]BridgeToCollaboratorEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, legacy_id, payload, state, raw_status, attempts,
		        next_retry_at, expires_at, created_at
		 FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = ? ORDER BY id DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeToCollaboratorEntry
	for rows.Next() {
		var e BridgeToCollaboratorEntry
		var payload string
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberUserID, &payload, &e.State, &e.RawStatus, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt); err != nil {
			continue
		}
		var p struct {
			Paths    []string        `json:"paths"`
			Manifest string          `json:"manifest"`
			Ops      json.RawMessage `json:"ops"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err == nil {
			e.Paths = p.Paths
			e.Manifest = p.Manifest
			if len(p.Ops) > 0 {
				e.OpsJSON = string(p.Ops)
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EnqueueCollabServerPending creates a server_pending parking row on the
// collaborator side when pushing to a bridge.
func (db *Database) EnqueueCollabServerPending(projectID, remoteProjectID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'server_pending', 'to_authority', 'change', 'parked', 'queued', 'bridge', ?, ?, 0, ?, ?, 'server_pending', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("remote:%d", remoteProjectID), payload,
			now.Format(time.RFC3339), db.parkingExpiry().Format(time.RFC3339), remoteProjectID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// UpdateCollabServerPendingBridgeQueueID updates the payload of a
// collaborator's server_pending entry with the bridge_queue_id returned by
// the bridge.
func (db *Database) UpdateCollabServerPendingBridgeQueueID(id int64, bridgeQueueID int64, txs ...*sql.Tx) error {
	write := func(tx *sql.Tx) error {
		var payload string
		err := db.conn.QueryRow(`SELECT payload FROM parking WHERE id = ? AND source = 'server_pending'`, id).Scan(&payload)
		if err != nil {
			return err
		}
		var p map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			p = make(map[string]interface{})
		}
		p["bridge_queue_id"] = bridgeQueueID
		newPayload, err := json.Marshal(p)
		if err != nil {
			return err
		}
		_, err = db.exec(tx,
			`UPDATE parking SET payload = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND source = 'server_pending'`,
			string(newPayload), id,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// EnqueueServerPending creates a server_pending parking row for owner->
// collaborator force-push via bridge.
func (db *Database) EnqueueServerPending(projectID, memberUserID int64, payload string, txs ...*sql.Tx) error {
	now := time.Now().UTC()
	write := func(tx *sql.Tx) error {
		if _, err := db.exec(tx,
			`DELETE FROM parking
			  WHERE source = 'server_pending' AND project_id = ?
			    AND legacy_source = 'server_pending' AND legacy_id = ?`,
			projectID, memberUserID,
		); err != nil {
			return err
		}
		_, err := db.exec(tx,
			`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at)
			 VALUES (?, 'server_pending', 'to_collaborator', 'change', 'parked', 'queued', ?, 'owner', ?, 0, ?, ?, 'server_pending', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			projectID, fmt.Sprintf("user:%d", memberUserID), payload,
			now.Format(time.RFC3339), db.ServerPendingExpiry(now), memberUserID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// ServerPendingEntry is a minimal projection of a server_pending parking row
// (source='server_pending') used by the parking read model.
type ServerPendingEntry struct {
	ID          int64
	State       string
	RawStatus   string
	CreatedAt   string
	MemberID    int64
	Recipient   string
	Payload     string
	Attempts    int
	NextRetryAt string
	ExpiresAt   string
}

// ListServerPending returns the pending server-side shipments for a project
// so the parking read model can surface them.
func (db *Database) ListServerPending(projectID int64) ([]ServerPendingEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, state, raw_status, created_at, legacy_id,
		        COALESCE(recipient,''), COALESCE(payload,''), attempts,
		        COALESCE(next_retry_at,''), COALESCE(expires_at,'')
		 FROM parking WHERE source = 'server_pending' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ServerPendingEntry
	for rows.Next() {
		var e ServerPendingEntry
		if err := rows.Scan(&e.ID, &e.State, &e.RawStatus, &e.CreatedAt, &e.MemberID,
			&e.Recipient, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// ServerPendingExpiry returns the expiry time for server_pending items.
// Uses the configured ParkingTTLDays but clamps to hours with a default of 2h
// for short-lived server-side pending entries.
func (db *Database) ServerPendingExpiry(now time.Time) string {
	days := db.ParkingTTLDays()
	hours := days * 24
	if hours < 2 {
		hours = 2
	}
	if hours > 72 {
		hours = 72
	}
	return now.UTC().Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

// GetDueInbox returns pending_inbox parking rows due for retry.
func (db *Database) GetDueInbox(limit int) []InboxEntry {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at,
		        expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		   FROM parking
		  WHERE source = 'pending_inbox' AND origin_local = 1
		    AND state = 'parked'
		    AND datetime(next_retry_at) <= datetime(?)
		    AND datetime(expires_at) > datetime(?)
		  ORDER BY datetime(next_retry_at) ASC
		  LIMIT ?`,
		now, now, limit,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []InboxEntry
	for rows.Next() {
		var e InboxEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberDID, &e.Kind, &e.Payload, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.Status, &e.CreatedAt, &e.DeliveredAt, &e.DestDID, &e.OriginDID, &e.Actor); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out
}

// GetDueBridge returns bridge_queues parking rows due for retry.
func (db *Database) GetDueBridge() []BridgeQueueEntry {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, state, attempts, next_retry_at, expires_at, created_at, forwarded_change_id
 		   FROM parking
 		  WHERE source = 'bridge_queues' AND origin_local = 1
 		    AND direction = 'to_authority'
 		    AND state = 'parked'
 		    AND datetime(next_retry_at) <= datetime(?)
 		    AND datetime(expires_at) > datetime(?)
 		  ORDER BY datetime(next_retry_at) ASC`,
		now, now,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []BridgeQueueEntry
	for rows.Next() {
		var e BridgeQueueEntry
		var fwdChangeID sql.NullInt64
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.SourceInstanceID, &e.TargetInstanceID, &e.Direction, &e.Payload, &e.State, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt, &fwdChangeID); err != nil {
			continue
		}
		if fwdChangeID.Valid {
			e.ForwardedChangeID = fwdChangeID.Int64
		}
		out = append(out, e)
	}
	return out
}

// RequeueBridgeForProject makes parked to_authority bridge rows immediately due again.
func (db *Database) RequeueBridgeForProject(projectID int64) (int, error) {
	res, err := db.conn.Exec(
		`UPDATE parking
		    SET next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		  WHERE source = 'bridge_queues' AND origin_local = 1
		    AND direction = 'to_authority' AND state = 'parked'
		    AND project_id = ?`,
		time.Now().UTC().Format(time.RFC3339), projectID,
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// ExpireParkingShipments marks expired the delivery-queue rows whose TTL has
// passed. Only send sources are touched; review queues are never expired.
func (db *Database) ExpireParkingShipments() (int, error) {
	res, err := db.conn.Exec(
		`UPDATE parking
		 SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		   WHERE state IN ('parked', 'delivered')
		     AND source IN ('pending_inbox', 'bridge_queues', 'owner_push', 'server_pending')
		     AND datetime(expires_at) <= datetime('now')`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// IncrementParkingAttempt increments the attempt counter and reschedules the
// next retry for a parking row.
func (db *Database) IncrementParkingAttempt(id int64, source string, nextRetry string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		nextRetry, id, source,
	)
	return err
}

// MarkParkingExpired marks a parking row expired.
func (db *Database) MarkParkingExpired(id int64, source string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		id, source,
	)
	return err
}

// GetQueuedBridgeItems returns items ready for forwarding (queued, attempts < max, direction=up).
func (db *Database) GetQueuedBridgeItems(maxAttempts int) ([]BridgeQueue, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, payload, raw_status, attempts, created_at, delivered_at
		 FROM parking
		 WHERE source = 'bridge_queues' AND state = 'parked' AND raw_status = 'queued'
		   AND direction = 'to_authority' AND attempts < ?
		 ORDER BY created_at ASC`,
		maxAttempts,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []BridgeQueue
	for rows.Next() {
		var q BridgeQueue
		var fwd sql.NullTime
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.SourceInstanceID, &q.TargetInstanceID, &q.Payload, &q.Status, &q.Attempts, &q.CreatedAt, &fwd); err != nil {
			continue
		}
		q.Direction = "up"
		if fwd.Valid {
			q.ForwardedAt = &fwd.Time
		}
		items = append(items, q)
	}
	return items, nil
}

// ListBridgeQueueForProject returns bridge queue items for one project with
// direction='to_authority' (collaborator -> owner).
func (db *Database) ListBridgeQueueForProject(projectID int64) ([]BridgeQueue, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, raw_status, attempts, created_at, delivered_at, expires_at, next_retry_at
		 FROM parking WHERE source = 'bridge_queues' AND direction = 'to_authority' AND project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeQueue
	for rows.Next() {
		var q BridgeQueue
		var parkingDirection string
		var fwd sql.NullTime
		var expiresAt, nextRetryAt sql.NullString
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.SourceInstanceID, &q.TargetInstanceID, &parkingDirection, &q.Payload, &q.Status, &q.Attempts, &q.CreatedAt, &fwd, &expiresAt, &nextRetryAt); err != nil {
			continue
		}
		q.Direction = "down"
		if parkingDirection == "to_authority" {
			q.Direction = "up"
		}
		if fwd.Valid {
			q.ForwardedAt = &fwd.Time
		}
		if expiresAt.Valid {
			q.ExpiresAt = expiresAt.String
		}
		if nextRetryAt.Valid {
			q.NextRetryAt = nextRetryAt.String
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// MarkBridgeItemForwarded marks a queue item as forwarded.
func (db *Database) MarkBridgeItemForwarded(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'delivered', raw_status = 'forwarded', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// MarkBridgeItemAcked marks a queue item as acknowledged by the owner.
func (db *Database) MarkBridgeItemAcked(id int64, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`UPDATE parking SET state = 'applied', raw_status = 'acked', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// IncrementBridgeItemAttempt increments the attempt counter for a queue item.
func (db *Database) IncrementBridgeItemAttempt(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// MarkBridgeItemFailed marks a queue item as permanently failed.
func (db *Database) MarkBridgeItemFailed(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'rejected', raw_status = 'failed', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'bridge_queues'`, id)
	return err
}

// ResetFailedBridgeItems resets failed items back to 'queued' for retry,
// but only if they haven't exceeded maxAttempts.
func (db *Database) ResetFailedBridgeItems(maxAttempts int) (int64, error) {
	res, err := db.conn.Exec(
		`UPDATE parking SET state = 'parked', raw_status = 'queued', updated_at = CURRENT_TIMESTAMP
		 WHERE source = 'bridge_queues' AND state = 'rejected' AND raw_status = 'failed' AND attempts < ?`,
		maxAttempts,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneBridgeQueues removes items older than TTL days.
func (db *Database) PruneBridgeQueues(ttlDays int) (int64, error) {
	res, err := db.conn.Exec(`DELETE FROM parking WHERE source = 'bridge_queues' AND created_at < datetime('now', ?)`, fmt.Sprintf("-%d days", ttlDays))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GetBridgeQueueStats returns counts by status for a project.
func (db *Database) GetBridgeQueueStats(projectID int64) (map[string]int, error) {
	rows, err := db.conn.Query(
		`SELECT raw_status, COUNT(*) FROM parking WHERE source = 'bridge_queues' AND project_id = ? GROUP BY raw_status`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make(map[string]int)
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			continue
		}
		stats[status] = count
	}
	return stats, nil
}

// GetBridgeQueuesByPaths returns bridge_queues items with direction='to_authority'
// that match the given path exactly.
func (db *Database) GetBridgeQueuesByPaths(projectID int64, path string) ([]BridgeQueueEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, recipient, direction, payload, state, attempts, next_retry_at, expires_at, created_at
		   FROM parking
		  WHERE source = 'bridge_queues' AND direction = 'to_authority'
		    AND project_id = ? AND path = ?
		    AND state IN ('parked', 'delivered')
		  ORDER BY datetime(next_retry_at) ASC`,
		projectID, path,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BridgeQueueEntry
	for rows.Next() {
		var e BridgeQueueEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.SourceInstanceID, &e.TargetInstanceID, &e.Direction, &e.Payload, &e.State, &e.Attempts, &e.NextRetryAt, &e.ExpiresAt, &e.CreatedAt); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetPendingChangeIDByPath returns the ID of a pending_changes entry for the
// given project and exact path.
func (db *Database) GetPendingChangeIDByPath(projectID int64, path string) (int64, error) {
	var id int64
	err := db.conn.QueryRow(
		`SELECT id FROM parking
		  WHERE source = 'pending_changes' AND project_id = ? AND path = ?
		  AND state IN ('parked', 'delivered')
		  ORDER BY created_at DESC LIMIT 1`,
		projectID, path,
	).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

// SetBridgeQueueForwardedChangeID sets the forwarded_change_id on a
// bridge_queues parking row.
func (db *Database) SetBridgeQueueForwardedChangeID(queueID, changeID int64, txs ...*sql.Tx) error {
	write := func(tx *sql.Tx) error {
		_, err := db.exec(tx,
			`UPDATE parking SET forwarded_change_id = ?, updated_at = CURRENT_TIMESTAMP
			  WHERE id = ? AND source = 'bridge_queues'`,
			changeID, queueID,
		)
		return err
	}
	if tx := firstTx(txs); tx != nil {
		return write(tx)
	}
	return db.WithTx(write)
}

// DeleteResolvedParkingRows borra las filas de parking ya resueltas
// (state NOT IN ('parked','delivered')).
func (db *Database) DeleteResolvedParkingRows() (int64, error) {
	res, err := db.conn.Exec(
		`DELETE FROM parking WHERE state NOT IN ('parked', 'delivered')`,
	)
	if err != nil {
		return 0, fmt.Errorf("delete resolved parking rows: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete resolved parking rows rowsAffected: %w", err)
	}
	slog.Info("resolved parking rows deleted", "rows", n)
	return n, nil
}

// ParkingTTLDays devuelve el TTL configurado para el parking (en días),
// clampado a [1,30]. Default 7 si ausente/inválido.
func (db *Database) ParkingTTLDays() int {
	v, err := db.GetSetting("parking_ttl_days")
	if err != nil {
		return 7
	}
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	if n < 1 {
		return 7
	}
	if n > 30 {
		return 30
	}
	return n
}

// SetParkingTTLDays valida (1-30) y persiste el setting.
func (db *Database) SetParkingTTLDays(days int) error {
	if days < 1 || days > 30 {
		return fmt.Errorf("parking_ttl_days must be between 1 and 30, got %d", days)
	}
	return db.SetSetting("parking_ttl_days", strconv.Itoa(days))
}

// ParkingExpiry returns now + ParkingTTLDays() days (UTC).
func (db *Database) ParkingExpiry() time.Time {
	return time.Now().UTC().Add(time.Duration(db.ParkingTTLDays()) * 24 * time.Hour)
}

// parkingExpiry is the unexported alias kept for idiomatic db-package call sites.
func (db *Database) parkingExpiry() time.Time {
	return db.ParkingExpiry()
}

// GetParkingRowRef devuelve project_id para una fila de parking identificada por
// id+source.
func (db *Database) GetParkingRowRef(id int64, source string) (projectID int64, ok bool, err error) {
	err = db.conn.QueryRow(
		`SELECT project_id FROM parking WHERE id = ? AND source = ?`, id, source,
	).Scan(&projectID)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return projectID, true, nil
}

// GetParkingRowMeta devuelve project_id y legacy_id para una fila de parking.
func (db *Database) GetParkingRowMeta(id int64, source string) (projectID, legacyID int64, ok bool, err error) {
	err = db.conn.QueryRow(
		`SELECT project_id, COALESCE(legacy_id,0) FROM parking WHERE id = ? AND source = ?`, id, source,
	).Scan(&projectID, &legacyID)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return projectID, legacyID, true, nil
}

// DeleteForcePushIntent borra la intención de force-push de un colaborador en
// un proyecto.
func (db *Database) DeleteForcePushIntent(projectID, userID int64) error {
	_, err := db.conn.Exec(
		`DELETE FROM force_push_intents WHERE project_id = ? AND user_id = ?`,
		projectID, userID,
	)
	return err
}

// DeleteParkingRow borra una fila de parking por id+source.
func (db *Database) DeleteParkingRow(id int64, source string) error {
	_, err := db.conn.Exec(`DELETE FROM parking WHERE id = ? AND source = ?`, id, source)
	return err
}

// MarkParkingDelivered records a successful hand-off to the recipient while
// keeping the row.
func (db *Database) MarkParkingDelivered(id int64, source string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'delivered', raw_status = 'delivered', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = ?`,
		id, source,
	)
	return err
}

// AcknowledgeParkingRow es el ack implícito del destinatario. Devuelve el
// timestamp del ack.
func (db *Database) AcknowledgeParkingRow(id int64, source string) (string, error) {
	ackAt := time.Now().UTC().Format(time.RFC3339)
	tx, err := db.conn.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE parking SET ack_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND source = ?`, ackAt, id, source); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM parking WHERE id = ? AND source = ?`, id, source); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return ackAt, nil
}

// AcknowledgeDeliveredParkingForProject confirma la entrega de cada fila
// `delivered` de un proyecto tras un pull exitoso del destinatario.
func (db *Database) AcknowledgeDeliveredParkingForProject(projectID int64) (int, error) {
	if projectID <= 0 {
		return 0, nil
	}
	rows, err := db.conn.Query(
		`SELECT id, source FROM parking WHERE project_id = ? AND state = 'delivered'`,
		projectID,
	)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.source); err != nil {
			_ = rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// AcknowledgeAllDeliveredParking confirma cada fila `delivered` en este nodo.
func (db *Database) AcknowledgeAllDeliveredParking() (int, error) {
	rows, err := db.conn.Query(`SELECT id, source FROM parking WHERE state = 'delivered'`)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.source); err != nil {
			_ = rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// GetParkingContactRequestByToken localiza una fila de parking de tipo
// contact_request.
func (db *Database) GetParkingContactRequestByToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	rows, err := db.conn.Query(
		`SELECT origin_did, payload FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND kind = 'contact_request'`,
	)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var originDID, payload string
		if err := rows.Scan(&originDID, &payload); err != nil {
			continue
		}
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			continue
		}
		if redeemed, _ := fields["token"].(string); strings.EqualFold(redeemed, token) {
			return strings.TrimSpace(originDID), nil
		}
	}
	return "", rows.Err()
}

// AcknowledgeDeferredParkingByToken marca ack_at y elimina SOLO filas
// diferidas aparcadas cuyo payload lleva el token exacto.
func (db *Database) AcknowledgeDeferredParkingByToken(kind, token string) (int, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, nil
	}
	rows, err := db.conn.Query(
		`SELECT id, source, payload FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND kind = ?`,
		kind,
	)
	if err != nil {
		return 0, err
	}
	type target struct {
		id     int64
		source string
	}
	var targets []target
	for rows.Next() {
		var t target
		var payload string
		if err := rows.Scan(&t.id, &t.source, &payload); err != nil {
			_ = rows.Close()
			return 0, err
		}
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &fields); err != nil {
			continue
		}
		redeemed, _ := fields["token"].(string)
		if redeemed == token {
			targets = append(targets, t)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	acked := 0
	for _, t := range targets {
		if _, err := db.AcknowledgeParkingRow(t.id, t.source); err != nil {
			return acked, err
		}
		acked++
	}
	return acked, nil
}

// ActivePendingChangeStagedKeys returns staged keys still referenced by a
// pending/applied pending_changes row.
func (db *Database) ActivePendingChangeStagedKeys() (map[string]struct{}, error) {
	rows, err := db.conn.Query(`SELECT staged_key FROM parking WHERE source = 'pending_changes' AND raw_status IN ('pending','applied') AND COALESCE(staged_key, '') != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil && strings.TrimSpace(k) != "" {
			out[k] = struct{}{}
		}
	}
	return out, rows.Err()
}

// SetParkingStateApproved marca la fila de parking como `approved` (estado
// real de cambio, fase intermedia observable entre `parked` y `applied`).
// Es llamado por handleDecide tras la decisión de la autoridad, antes de
// pasar a `applied` (24.7-05, D-24.7-05).
func (db *Database) SetParkingStateApproved(id int64, txs ...*sql.Tx) error {
	tx := firstTx(txs)
	_, err := db.exec(tx,
		`UPDATE parking SET state = 'approved', reviewed_at = datetime('now'), updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		id,
	)
	return err
}
