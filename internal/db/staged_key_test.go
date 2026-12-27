package db

import "testing"

func TestStagedKeyMigration(t *testing.T) {
	d, err := New(t.TempDir() + "/staged.db")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass12345", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("p", "", t.TempDir()+"/proj", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Column exists and round-trips through the create/read path.
	id, err := d.CreatePendingChangeFullWithStagedKey(project.ID, owner.ID, "upload", "", "a/clip.mp4", "Subir a/clip.mp4", "inst", "pc", "hash", "key-abc-123")
	if err != nil {
		t.Fatalf("create with staged_key: %v", err)
	}
	got, err := d.GetPendingChange(id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.StagedKey != "key-abc-123" {
		t.Fatalf("staged_key = %q, want %q", got.StagedKey, "key-abc-123")
	}

	// Old-row read fallback: a row created without staged_key is readable and
	// returns empty staged_key (no data loss, no destructive migration).
	legacyID, err := d.CreatePendingChangeFull(project.ID, owner.ID, "upload", "", "b/clip.mp4", "Subir b/clip.mp4", "inst", "pc", "hash2")
	if err != nil {
		t.Fatalf("create legacy: %v", err)
	}
	legacy, err := d.GetPendingChange(legacyID)
	if err != nil {
		t.Fatalf("get legacy: %v", err)
	}
	if legacy.StagedKey != "" {
		t.Fatalf("legacy staged_key = %q, want empty", legacy.StagedKey)
	}
}