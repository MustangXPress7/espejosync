package db

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ageTrashItem backdates a row using SQLite's own datetime() so the stored text
// keeps the exact format CURRENT_TIMESTAMP produces; a Go time.Time binding can
// carry an offset that does not compare the same way.
func ageTrashItem(t *testing.T, d *Database, id int64, days int) {
	t.Helper()
	res, err := d.conn.Exec(
		`UPDATE trash_items SET trashed_at = datetime('now', ?) WHERE id = ?`,
		"-"+itoa(days)+" days", id,
	)
	if err != nil {
		t.Fatalf("backdate trash item %d: %v", id, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("backdate touched %d rows, want 1", n)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func newTrashDB(t *testing.T) *Database {
	t.Helper()
	d, err := New(filepath.Join(t.TempDir(), "trash.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// addTrashFile writes a file into a fake project trash and registers it.
func addTrashFile(t *testing.T, d *Database, root, rel, content string, userID, rpID int64) TrashItem {
	t.Helper()
	abs := filepath.Join(root, ".espejosync", "trash", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := d.AddTrashItem(TrashItem{
		ProjectID:       7,
		UserID:          userID,
		RemoteProjectID: rpID,
		OriginalPath:    rel,
		TrashPath:       abs,
		Size:            int64(len(content)),
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := d.GetTrashItem(id)
	if err != nil {
		t.Fatal(err)
	}
	return *item
}

func TestTrashItemsCRUD(t *testing.T) {
	d := newTrashDB(t)
	root := t.TempDir()

	expired := addTrashFile(t, d, root, "escenas/a.mp4", "a", 3, 11)
	other := addTrashFile(t, d, root, "escenas/b.mp4", "b", 4, 11)

	items, err := d.ListTrashItems(3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != expired.ID {
		t.Fatalf("list must be scoped to the user, got %+v", items)
	}
	items, err = d.ListTrashItems(3, 11)
	if err != nil || len(items) != 1 {
		t.Fatalf("list by remote project failed: %v %+v", err, items)
	}
	if items, err = d.ListTrashItems(3, 99); err != nil || len(items) != 0 {
		t.Fatalf("another project's trash must be empty: %v %+v", err, items)
	}
	if len(other.TrashPath) == 0 {
		t.Error("trash path must be stored, the purge job needs it")
	}

	if err := d.MarkTrashItemRestored(expired.ID); err != nil {
		t.Fatal(err)
	}
	restored, err := d.GetTrashItem(expired.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.RestoredAt == nil {
		t.Error("restored_at must be set")
	}
	if items, _ = d.ListTrashItems(3, 0); len(items) != 0 {
		t.Errorf("a restored entry must leave the trash list: %+v", items)
	}
	if _, err := d.ExpiredTrashItems(7); err != nil {
		t.Errorf("ExpiredTrashItems: %v", err)
	}
}

func TestTrashPurgeJob(t *testing.T) {
	d := newTrashDB(t)
	root := t.TempDir()

	expired := addTrashFile(t, d, root, "escenas/viejo.mp4", "contenido viejo", 1, 5)
	fresh := addTrashFile(t, d, root, "escenas/nuevo.mp4", "contenido nuevo", 1, 5)
	ageTrashItem(t, d, expired.ID, 8)
	ageTrashItem(t, d, fresh.ID, 1)

	n, err := d.PurgeExpiredTrash(7)
	if err != nil {
		t.Fatalf("PurgeExpiredTrash: %v", err)
	}
	if n != 1 {
		t.Fatalf("purged %d entries, want only the expired one", n)
	}

	if _, err := os.Stat(expired.TrashPath); !os.IsNotExist(err) {
		t.Fatalf("the expired file must be gone from disk: %v", err)
	}
	gone, err := d.GetTrashItem(expired.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gone.PurgedAt == nil {
		t.Error("the expired row must be closed with purged_at")
	}

	if _, err := os.Stat(fresh.TrashPath); err != nil {
		t.Fatalf("a file inside the window was purged: %v", err)
	}
	kept, err := d.GetTrashItem(fresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kept.PurgedAt != nil {
		t.Error("a fresh entry must stay open")
	}

	// The pass is idempotent: a second run finds nothing left to do.
	if n, err = d.PurgeExpiredTrash(7); err != nil || n != 0 {
		t.Fatalf("second pass purged %d (err %v), want 0", n, err)
	}
}

func TestTrashPurgeJobKeepsRowWhenFileIsLocked(t *testing.T) {
	if isWindows() {
		t.Skip("Windows keeps a deleted-but-open file locked; the read-only-dir trick is unix-only")
	}
	d := newTrashDB(t)
	root := t.TempDir()

	item := addTrashFile(t, d, root, "a.mp4", "x", 1, 5)
	ageTrashItem(t, d, item.ID, 9)
	if err := os.Chmod(filepath.Dir(item.TrashPath), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(item.TrashPath), 0o755) })

	if _, err := d.PurgeExpiredTrash(7); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(item.TrashPath); err != nil {
		t.Fatalf("an unremovable file must not be unlinked: %v", err)
	}
	kept, _ := d.GetTrashItem(item.ID)
	if kept.PurgedAt != nil {
		t.Error("a failed removal must leave the row open so a later pass retries it")
	}
}

func TestTrashPurgeJobRefusesPathsOutsideTheTrash(t *testing.T) {
	d := newTrashDB(t)
	root := t.TempDir()

	victim := filepath.Join(root, "documentos", "contrato.txt")
	if err := os.MkdirAll(filepath.Dir(victim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, []byte("no tocar"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := d.AddTrashItem(TrashItem{
		ProjectID: 7, UserID: 1, OriginalPath: "documentos/contrato.txt", TrashPath: victim,
	})
	if err != nil {
		t.Fatal(err)
	}
	ageTrashItem(t, d, id, 30)

	if _, err := d.PurgeExpiredTrash(7); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("a row pointing outside the trash deleted a live file: %v", err)
	}
}

func TestTrashRetentionWindowIsSevenDays(t *testing.T) {
	d := newTrashDB(t)
	root := t.TempDir()

	justInside := addTrashFile(t, d, root, "dentro.mp4", "x", 1, 5)
	justOutside := addTrashFile(t, d, root, "fuera.mp4", "x", 1, 5)
	ageTrashItem(t, d, justInside.ID, 6)
	ageTrashItem(t, d, justOutside.ID, 8)

	pending, err := d.ExpiredTrashItems(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != justOutside.ID {
		t.Fatalf("retention boundary wrong, got %+v", pending)
	}

	// A clock skew must not turn a boundary entry into a stale one.
	future := addTrashFile(t, d, root, "futuro.mp4", "x", 1, 5)
	if _, err := d.conn.Exec(`UPDATE trash_items SET trashed_at = ? WHERE id = ?`,
		time.Now().UTC().Add(time.Hour).Format("2006-01-02 15:04:05"), future.ID); err != nil {
		t.Fatal(err)
	}
	pending, err = d.ExpiredTrashItems(7)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pending {
		if p.ID == future.ID {
			t.Fatal("an entry stamped in the future must never be purged")
		}
	}
}

func isWindows() bool { return os.PathSeparator == '\\' }
