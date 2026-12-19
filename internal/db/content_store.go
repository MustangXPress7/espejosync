package db

import (
	"database/sql"
	"fmt"
	"log/slog"
)

// ContentStoreInsert inserts a content address into the store, or returns the
// existing one if the hash is already present. Returns the hash and whether it
// was newly inserted (true) or already existed (false).
func (db *Database) ContentStoreInsert(hash string, size int64, path string) (string, bool, error) {
	if hash == "" {
		return "", false, fmt.Errorf("content store: empty hash")
	}
	// Check if it already exists first.
	exists, err := db.ContentStoreExists(hash)
	if err != nil {
		return "", false, err
	}
	if exists {
		// Already exists; increment ref count, report not newly inserted.
		if err := db.ContentStoreIncrementRef(hash); err != nil {
			return "", false, err
		}
		return hash, false, nil
	}
	// Insert new row.
	_, err = db.conn.Exec(
		`INSERT INTO content_store (hash, size, path, ref_count)
		 VALUES (?, ?, ?, 1)`,
		hash, size, path,
	)
	if err != nil {
		return "", false, fmt.Errorf("content store insert: %w", err)
	}
	return hash, true, nil
}

// ContentStoreExists returns true if the hash is already present in the store.
func (db *Database) ContentStoreExists(hash string) (bool, error) {
	if hash == "" {
		return false, fmt.Errorf("content store: empty hash")
	}
	var dummy int
	err := db.conn.QueryRow(`SELECT 1 FROM content_store WHERE hash = ?`, hash).Scan(&dummy)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("content store exists: %w", err)
	}
	return true, nil
}

// ContentStoreGet returns the content store row for a hash, or nil if absent.
func (db *Database) ContentStoreGet(hash string) (*ContentStoreEntry, error) {
	row := db.conn.QueryRow(
		`SELECT hash, size, path, created_at, ref_count FROM content_store WHERE hash = ?`,
		hash,
	)
	var e ContentStoreEntry
	if err := row.Scan(&e.Hash, &e.Size, &e.Path, &e.CreatedAt, &e.RefCount); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("content store get: %w", err)
	}
	return &e, nil
}

// ContentStoreIncrementRef increments the reference count for a hash.
func (db *Database) ContentStoreIncrementRef(hash string) error {
	if hash == "" {
		return fmt.Errorf("content store: empty hash")
	}
	result, err := db.conn.Exec(
		`UPDATE content_store SET ref_count = ref_count + 1 WHERE hash = ?`,
		hash,
	)
	if err != nil {
		return fmt.Errorf("content store increment ref: %w", err)
	}
	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("content store: hash %q not found", hash)
	}
	return nil
}

// ContentStoreDecrementRef decrements the reference count for a hash.
// Returns true if the count reached zero (caller may delete the physical file).
func (db *Database) ContentStoreDecrementRef(hash string) (bool, error) {
	if hash == "" {
		return false, fmt.Errorf("content store: empty hash")
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return false, fmt.Errorf("content store begin tx: %w", err)
	}
	defer tx.Rollback()
	var refCount int
	if err := tx.QueryRow(
		`SELECT ref_count FROM content_store WHERE hash = ?`,
		hash,
	).Scan(&refCount); err != nil {
		if err == sql.ErrNoRows {
			return false, fmt.Errorf("content store: hash %q not found", hash)
		}
		return false, fmt.Errorf("content store read ref: %w", err)
	}
	if refCount <= 0 {
		return false, fmt.Errorf("content store: hash %q already at zero refs", hash)
	}
	newCount := refCount - 1
	if _, err := tx.Exec(
		`UPDATE content_store SET ref_count = ? WHERE hash = ?`,
		newCount, hash,
	); err != nil {
		return false, fmt.Errorf("content store decrement ref: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("content store commit: %w", err)
	}
	slog.Info("content store ref decremented", "hash", hash, "ref_count", newCount)
	return newCount == 0, nil
}

// ContentStoreListUnreferenced returns hashes whose ref_count is 0 and that
// still have a physical file on disk (candidates for garbage collection).
func (db *Database) ContentStoreListUnreferenced() ([]string, error) {
	rows, err := db.conn.Query(
		`SELECT hash FROM content_store WHERE ref_count <= 0`,
	)
	if err != nil {
		return nil, fmt.Errorf("content store list unreferenced: %w", err)
	}
	defer rows.Close()
	var hashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			continue
		}
		hashes = append(hashes, h)
	}
	return hashes, rows.Err()
}

// ContentStoreDelete removes a row from the store. The caller is responsible
// for deleting the physical file.
func (db *Database) ContentStoreDelete(hash string) error {
	if hash == "" {
		return fmt.Errorf("content store: empty hash")
	}
	_, err := db.conn.Exec(`DELETE FROM content_store WHERE hash = ?`, hash)
	if err != nil {
		return fmt.Errorf("content store delete: %w", err)
	}
	return nil
}

// ContentStoreEntry represents a row in the content_store table.
type ContentStoreEntry struct {
	Hash      string
	Size      int64
	Path      string
	CreatedAt string
	RefCount  int
}
