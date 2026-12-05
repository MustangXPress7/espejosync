package db

import "time"

// ConsumeShareNonce records a single-use (nonce, from_did) pair for the signed
// share-incoming replay window. It purges already-expired rows, then inserts
// atomically: it returns true when the nonce was not seen before (within its
// TTL) and is now recorded, false when it is a repeat. ttl bounds how long a
// nonce is remembered; seen_at/expires_at are unix seconds. No credential is
// created: this table only backs anti-replay alongside the Ed25519 signature.
func (db *Database) ConsumeShareNonce(nonce, fromDID string, now time.Time, ttl time.Duration) (bool, error) {
	// Best-effort purge of expired rows in the same call; harmless if it races.
	_, _ = db.conn.Exec(`DELETE FROM share_nonce WHERE expires_at <= ?`, now.Unix())

	expiresAt := now.Add(ttl).Unix()
	res, err := db.conn.Exec(
		`INSERT OR IGNORE INTO share_nonce (nonce, from_did, seen_at, expires_at) VALUES (?, ?, ?, ?)`,
		nonce, fromDID, now.Unix(), expiresAt,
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

// PurgeShareNonces deletes nonce rows whose TTL has elapsed. It returns the
// number of rows removed; non-expired (still-relevant) rows are never touched.
func (db *Database) PurgeShareNonces(now time.Time) (int64, error) {
	res, err := db.conn.Exec(`DELETE FROM share_nonce WHERE expires_at <= ?`, now.Unix())
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// ShareNonceCount returns the number of stored nonce rows (test/diagnostics).
func (db *Database) ShareNonceCount() (int, error) {
	var n int
	if err := db.conn.QueryRow(`SELECT COUNT(*) FROM share_nonce`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
