package server

import (
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/sync"
)

// TestForcePushPullAppliesInServerMode: the custodio mirrors the authority.
// A force-push from the owner must land in the canonical tree so collaborators
// can pull it, instead of being staged as an incoming change awaiting a review
// nobody can perform (E2E paso 12).
func TestForcePushPullAppliesInServerMode(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	trees := map[string]string{"a.txt": "forced-alpha"}
	owner := forcePushOwnerServer(t, trees,
		[]sync.Op{{Type: "upload", Path: "a.txt", Size: int64(len("forced-alpha"))}},
		[]string{"a.txt"}, nil, "collab", "pass")

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}

	if _, err := c.PullChanges(rp, collab.ID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	// Applied to the canonical tree, not parked for review.
	if b, err := os.ReadFile(filepath.Join(localDir, "a.txt")); err != nil || string(b) != "forced-alpha" {
		t.Fatalf("canonical a.txt = %q, err %v; want forced content", b, err)
	}
	var incoming int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes'`).Scan(&incoming); err != nil {
		t.Fatal(err)
	}
	if incoming != 0 {
		t.Fatalf("custodian parked %d incoming changes; owner already decided", incoming)
	}
}
