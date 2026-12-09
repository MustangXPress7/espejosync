package db

// Invite token redemption trace (24.6-01): honest, additive, secret-free.
// `invite_token_redemption` records that a token fingerprint was consumed at
// real membership/access materialization. It NEVER stores the raw token.

// ConsumeInviteTokenByFingerprint atomically records a `consumido` redemption.
// Returns true when this call inserted the row (first use); false when a
// `consumido` row for this fingerprint already exists. Re-use detection and
// tracing of `rechazado_ya_usado` are separate calls; membership checks decide
// whether a repeat is benign or rejected.
func (db *Database) ConsumeInviteTokenByFingerprint(fp string, projectID int64, consumerDID string) (bool, error) {
	if db == nil || fp == "" {
		return false, nil
	}
	res, err := db.conn.Exec(
		`INSERT OR IGNORE INTO invite_token_redemption (token_fp, project_id, consumer_did, outcome, consumed_at)
		 VALUES (?, ?, ?, 'consumido', datetime('now'))`,
		fp, projectID, consumerDID,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// HasInviteTokenOutcome reports whether any row exists for fp with outcome.
func (db *Database) HasInviteTokenOutcome(fp, outcome string) (bool, error) {
	if db == nil || fp == "" {
		return false, nil
	}
	var n int
	if err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM invite_token_redemption WHERE token_fp = ? AND outcome = ?`,
		fp, outcome,
	).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// TraceInviteTokenReuse records a minimal `rechazado_ya_usado` trace for a
// token fingerprint. It stores no secret, no raw token, no session detail.
func (db *Database) TraceInviteTokenReuse(fp string, projectID int64, consumerDID string) error {
	if db == nil || fp == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`INSERT OR IGNORE INTO invite_token_redemption (token_fp, project_id, consumer_did, outcome, consumed_at)
		 VALUES (?, ?, ?, 'rechazado_ya_usado', datetime('now'))`,
		fp, projectID, consumerDID,
	)
	return err
}

// SetParkingAuthorDID sets the additive real-author field on one parking row.
func (db *Database) SetParkingAuthorDID(id int64, authorDID string) error {
	if db == nil || id <= 0 {
		return nil
	}
	_, err := db.conn.Exec(`UPDATE parking SET author_did = ? WHERE id = ?`, authorDID, id)
	return err
}
