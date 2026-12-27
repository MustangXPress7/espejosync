package db

import (
	"path/filepath"
	"testing"
)

func TestContentStoreInsertAndGet(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "content_store.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	// Insert new content.
	hash, inserted, err := d.ContentStoreInsert("abc123", 100, "/content/ab/abc123")
	if err != nil {
		t.Fatalf("ContentStoreInsert failed: %v", err)
	}
	if !inserted {
		t.Fatalf("expected inserted=true for new hash")
	}
	if hash != "abc123" {
		t.Fatalf("expected hash abc123, got %q", hash)
	}

	// Insert same content again: should NOT be newly inserted.
	hash2, inserted2, err := d.ContentStoreInsert("abc123", 100, "/content/ab/abc123")
	if err != nil {
		t.Fatalf("ContentStoreInsert duplicate failed: %v", err)
	}
	if inserted2 {
		t.Fatalf("expected inserted=false for existing hash")
	}
	if hash2 != "abc123" {
		t.Fatalf("expected hash abc123, got %q", hash2)
	}

	// Get the entry.
	entry, err := d.ContentStoreGet("abc123")
	if err != nil {
		t.Fatalf("ContentStoreGet failed: %v", err)
	}
	if entry == nil {
		t.Fatalf("expected entry for abc123, got nil")
	}
	if entry.Size != 100 {
		t.Fatalf("expected size 100, got %d", entry.Size)
	}
	if entry.RefCount != 2 {
		t.Fatalf("expected ref_count 2, got %d", entry.RefCount)
	}

	// Get missing hash.
	entry, err = d.ContentStoreGet("nonexistent")
	if err != nil {
		t.Fatalf("ContentStoreGet missing failed: %v", err)
	}
	if entry != nil {
		t.Fatalf("expected nil for missing hash, got %+v", entry)
	}
}

func TestContentStoreIncrementDecrementRef(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "content_store.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	if _, _, err := d.ContentStoreInsert("xyz789", 200, "/content/xy/xyz789"); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	// Increment ref.
	if err := d.ContentStoreIncrementRef("xyz789"); err != nil {
		t.Fatalf("increment ref failed: %v", err)
	}

	// Decrement twice: first leaves 1, second reaches 0.
	zero, err := d.ContentStoreDecrementRef("xyz789")
	if err != nil {
		t.Fatalf("first decrement failed: %v", err)
	}
	if zero {
		t.Fatalf("expected ref_count > 0 after first decrement")
	}

	zero, err = d.ContentStoreDecrementRef("xyz789")
	if err != nil {
		t.Fatalf("second decrement failed: %v", err)
	}
	if !zero {
		t.Fatalf("expected ref_count = 0 after second decrement")
	}

	// Decrement again should fail (already at zero).
	_, err = d.ContentStoreDecrementRef("xyz789")
	if err == nil {
		t.Fatalf("expected error when decrementing below zero")
	}
}

func TestContentStoreListUnreferenced(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "content_store.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	// Insert three entries.
	d.ContentStoreInsert("h1", 10, "/content/h1")
	d.ContentStoreInsert("h2", 20, "/content/h2")
	d.ContentStoreInsert("h3", 30, "/content/h3")

	// All have ref_count = 1 initially.
	unref, err := d.ContentStoreListUnreferenced()
	if err != nil {
		t.Fatalf("list unreferenced failed: %v", err)
	}
	if len(unref) != 0 {
		t.Fatalf("expected 0 unreferenced, got %d", len(unref))
	}

	// Decrement all to 0.
	for _, h := range []string{"h1", "h2", "h3"} {
		if _, err := d.ContentStoreDecrementRef(h); err != nil {
			t.Fatalf("decrement %s failed: %v", h, err)
		}
	}

	// Now all three should be unreferenced.
	unref, err = d.ContentStoreListUnreferenced()
	if err != nil {
		t.Fatalf("list unreferenced after decrement failed: %v", err)
	}
	if len(unref) != 3 {
		t.Fatalf("expected 3 unreferenced, got %d: %v", len(unref), unref)
	}
}

func TestContentStoreEmptyHashRejected(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "content_store.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()

	_, _, err = d.ContentStoreInsert("", 10, "/path")
	if err == nil {
		t.Fatalf("expected error for empty hash")
	}

	err = d.ContentStoreIncrementRef("")
	if err == nil {
		t.Fatalf("expected error for empty hash increment")
	}

	_, err = d.ContentStoreDecrementRef("")
	if err == nil {
		t.Fatalf("expected error for empty hash decrement")
	}

	err = d.ContentStoreDelete("")
	if err == nil {
		t.Fatalf("expected error for empty hash delete")
	}
}
