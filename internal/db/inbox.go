package db

import (
	"database/sql"
	"strings"
	"time"
)

func (db *Database) AddRemoteProjectMember(projectID int64, contactID *int64, did, role, status string) error {
	did = strings.TrimSpace(did)
	matchDID := normalizeRemoteMemberDID(did)
	rows, err := db.conn.Query(
		`SELECT id, contact_id, did, role, status FROM remote_project_members WHERE project_id=?`,
		projectID,
	)
	if err != nil {
		return err
	}

	var existingID int64
	var existingContact sql.NullInt64
	var existingRole, existingStatus string
	found := false
	for rows.Next() {
		var rowID int64
		var rowContact sql.NullInt64
		var rowDID, rowRole, rowStatus string
		if scanErr := rows.Scan(&rowID, &rowContact, &rowDID, &rowRole, &rowStatus); scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if strings.EqualFold(normalizeRemoteMemberDID(rowDID), matchDID) {
			existingID = rowID
			existingContact = rowContact
			existingRole = rowRole
			existingStatus = rowStatus
			found = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	if !found {
		_, err := db.conn.Exec(
			`INSERT INTO remote_project_members (project_id, contact_id, did, role, status, created_at)
			 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
			projectID, contactID, did, role, status,
		)
		return err
	}

	mergedContactID := contactID
	if mergedContactID == nil && existingContact.Valid {
		value := existingContact.Int64
		mergedContactID = &value
	}
	mergedRole := role
	if mergedRole == "" {
		mergedRole = existingRole
	}
	if existingRole == "owner" {
		mergedRole = "owner"
	}
	mergedStatus := status
	if mergedStatus == "" {
		mergedStatus = existingStatus
	}
	if existingStatus == "approved" && mergedStatus != "approved" {
		mergedStatus = existingStatus
	}
	_, err = db.conn.Exec(
		`UPDATE remote_project_members SET contact_id=?, role=?, status=? WHERE id=?`,
		mergedContactID, mergedRole, mergedStatus, existingID,
	)
	return err
}

func (db *Database) GetRemoteProjectMembers(projectID int64) ([]RemoteProjectMember, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, contact_id, did, role, status, COALESCE(verified_at,''), COALESCE(last_seen_at,''), created_at
		 FROM remote_project_members WHERE project_id = ? ORDER BY created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RemoteProjectMember
	for rows.Next() {
		var m RemoteProjectMember
		var contactID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProjectID, &contactID, &m.DID, &m.Role, &m.Status, &m.VerifiedAt, &m.LastSeenAt, &m.CreatedAt); err != nil {
			continue
		}
		if contactID.Valid {
			v := contactID.Int64
			m.ContactID = &v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (db *Database) GetRemoteProjectMember(projectID int64, did string) (*RemoteProjectMember, error) {
	wanted := normalizeRemoteMemberDID(did)
	if wanted == "" {
		return nil, sql.ErrNoRows
	}
	rows, err := db.conn.Query(
		`SELECT id, project_id, contact_id, did, role, status, COALESCE(verified_at,''), COALESCE(last_seen_at,''), created_at
		 FROM remote_project_members WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var m RemoteProjectMember
		var contactID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProjectID, &contactID, &m.DID, &m.Role, &m.Status, &m.VerifiedAt, &m.LastSeenAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		if contactID.Valid {
			v := contactID.Int64
			m.ContactID = &v
		}
		if strings.EqualFold(normalizeRemoteMemberDID(m.DID), wanted) {
			return &m, nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return nil, sql.ErrNoRows
}

func normalizeRemoteMemberDID(value string) string {
	value = strings.TrimSpace(value)
	const underscorePrefix = "did_ed25519_"
	const canonicalPrefix = "did:ed25519:"
	if len(value) >= len(underscorePrefix) && strings.EqualFold(value[:len(underscorePrefix)], underscorePrefix) {
		return canonicalPrefix + value[len(underscorePrefix):]
	}
	if len(value) >= len(canonicalPrefix) && strings.EqualFold(value[:len(canonicalPrefix)], canonicalPrefix) {
		return canonicalPrefix + value[len(canonicalPrefix):]
	}
	return value
}

// RevokeRemoteProjectMember marks the (project, DID) remote membership
// revoked, matching the DID by its normalized form exactly like
// GetRemoteProjectMember. It reports whether a row matched. The row is kept
// (status='revoked') so a later token push can be refused by identity and a
// re-join can re-approve it; display synthesis only projects approved rows.
func (db *Database) RevokeRemoteProjectMember(projectID int64, did string) (bool, error) {
	m, err := db.GetRemoteProjectMember(projectID, did)
	if err != nil || m == nil {
		return false, err
	}
	if _, err := db.conn.Exec(
		`UPDATE remote_project_members SET status = 'revoked' WHERE id = ?`, m.ID,
	); err != nil {
		return false, err
	}
	return true, nil
}

func (db *Database) UpdateRemoteProjectMemberStatus(projectID int64, did, status string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET status = ? WHERE project_id = ? AND did = ?`,
		status, projectID, did,
	)
	return err
}

func (db *Database) MarkRemoteProjectMemberVerified(projectID int64, did string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET verified_at = CURRENT_TIMESTAMP WHERE project_id = ? AND did = ?`,
		projectID, did,
	)
	return err
}

func (db *Database) UpdateRemoteProjectMemberLastSeen(projectID int64, did string) error {
	_, err := db.conn.Exec(
		`UPDATE remote_project_members SET last_seen_at = CURRENT_TIMESTAMP WHERE project_id = ? AND did = ?`,
		projectID, did,
	)
	return err
}

// EnqueueChange is the single writer of the unified parking queue. It stores
// the fixed project+DID address (project_id + dest_did), the origin DID and the
// physical actor for every row, one row per recipient, each with its own ack
// and TTL. The address is written once when the row is parked and never
// rewritten afterwards (D-01/02/03).
//
// Accepted kinds: change_delta (owner/collaborator file changes) and
// delete_hosted_copy (owner command to the hub, enqueued by a later plan).
// Contact and invitation kinds stay out of this queue in this phase (D-04).
// `source` is preserved for audit only and is never a routing discriminator
// (D-23).
func (db *Database) EnqueueChange(projectID int64, originDID, destDID, actor, kind, payload, expiresAt string) (int64, error) {
	return db.enqueueChange("pending_inbox", "to_authority", 1, projectID, originDID, destDID, actor, kind, payload, expiresAt)
}

// enqueueChange is the shared insert used by EnqueueChange and by the two
// legacy writers. source/direction/originLocal carry the legacy audit values
// so delegated callers keep their exact retry semantics.
func (db *Database) enqueueChange(source, direction string, originLocal int, projectID int64, originDID, destDID, actor, kind, payload, expiresAt string) (int64, error) {
	nextRetry := time.Now().UTC().Format(time.RFC3339)
	res, err := db.conn.Exec(
		`INSERT INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, origin_local, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'parked', 'queued', ?, ?, ?, ?, ?, ?, 0, ?, ?, '', 0, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		projectID, source, direction, kind, destDID, originDID, destDID, originDID, actor, payload, nextRetry, expiresAt, originLocal,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EnqueueInbox delegates to the unified writer. The legacy "owner" destination
// marker is kept as the DID value so existing selectors and views keep working;
// the literal is no longer hand-written in SQL.
func (db *Database) EnqueueInbox(projectID int64, memberDID, kind, payload, expiresAt string) (int64, error) {
	return db.EnqueueChange(projectID, memberDID, "owner", "hub", kind, payload, expiresAt)
}

// EnqueueInboxReceived stores a shipment received from a collaborator (peer ->
// authority). Such rows must never be retried by this instance, so origin_local
// is forced to 0. Selectors (GetDue*) already exclude origin_local=0.
func (db *Database) EnqueueInboxReceived(projectID int64, memberDID, kind, payload, expiresAt string) (int64, error) {
	return db.enqueueChange("pending_inbox", "to_authority", 0, projectID, memberDID, "owner", "hub", kind, payload, expiresAt)
}

func (db *Database) GetQueuedInbox(limit int) ([]InboxEntry, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at, expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		 FROM parking
		 WHERE source = 'pending_inbox' AND state = 'parked' AND next_retry_at <= ?
		 ORDER BY created_at ASC LIMIT ?`,
		now, limit,
	)
	if err != nil {
		return nil, err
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
	return out, rows.Err()
}

func (db *Database) MarkInboxDelivered(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'delivered', raw_status = 'delivered', delivered_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) IncrementInboxAttempt(id int64, nextRetry string) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET attempts = attempts + 1, next_retry_at = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		nextRetry, id,
	)
	return err
}

func (db *Database) MarkInboxDead(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'rejected', raw_status = 'dead', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) MarkInboxExpired(id int64) error {
	_, err := db.conn.Exec(
		`UPDATE parking SET state = 'expired', raw_status = 'expired', updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND source = 'pending_inbox'`,
		id,
	)
	return err
}

func (db *Database) GetInboxForProject(projectID int64) ([]InboxEntry, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, origin, kind, payload, attempts, next_retry_at, expires_at, raw_status, created_at, COALESCE(delivered_at,''),
		        dest_did, origin_did, actor
		 FROM parking WHERE source = 'pending_inbox' AND project_id = ? ORDER BY created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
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
	return out, rows.Err()
}
