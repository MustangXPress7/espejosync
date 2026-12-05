package db

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestBootPragmas asserts that opening a database with the real constructor New
// activates WAL journal mode and a 5s busy timeout on the live connection.
// It fails if the PRAGMAs in the DSN (internal/db/sqlite.go New) are removed
// or degraded. No DSN rewriting; no migration changes.
func TestBootPragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "espejosync-test.db")
	d, err := New(dbPath)
	if err != nil {
		t.Fatalf("open temp database: %v", err)
	}
	defer d.Close()

	var journalMode string
	if err := d.conn.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("query PRAGMA journal_mode: %v", err)
	}
	if got := strings.ToLower(strings.TrimSpace(journalMode)); got != "wal" {
		t.Fatalf("journal_mode=%q, want wal", journalMode)
	}

	var busyTimeout int
	if err := d.conn.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatalf("query PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout=%d, want 5000", busyTimeout)
	}
}
