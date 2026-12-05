package db

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A connection created over LAN must be retargetable to the Tailcat tunnel
// URL when the collaborator re-joins the same owner project, preserving the
// chosen local folder and sync manifests. Bridge mirror rows must never be
// merged into a direct collaboration.
func TestRemoteProjectReconnectRetargetsRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reconnect.db")
	d, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// 1. LAN connection first, with a chosen local folder and manifests.
	if err := d.AddRemoteProject("http://192.168.1.34:9091", "venus", 2, "/", "rw", "collab_lan", "p1", "", 0); err != nil {
		t.Fatal(err)
	}
	lan := filepath.Join(t.TempDir(), "bproj")
	if err := os.MkdirAll(lan, 0o755); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://192.168.1.34:9091", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), lan); err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectManifests(int64(rp.ID), `{"v":1}`, `{"o":1}`); err != nil {
		t.Fatal(err)
	}

	// 2. Re-join the same owner project through the tunnel: find + retarget.
	found, err := d.FindRemoteProjectForReconnect(2, "venus")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectConnection(int64(found.ID), "https://venus-owner.tailcat", "venus", "/", "rw", "collab_tc", "p2", "tc://venus-owner", 9091); err != nil {
		t.Fatal(err)
	}

	projs, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projs) != 1 {
		t.Fatalf("expected a single retargeted row, got %d", len(projs))
	}
	got := projs[0]
	if got.ServerURL != "https://venus-owner.tailcat" {
		t.Errorf("server_url = %q, want tunnel URL", got.ServerURL)
	}
	if got.TailcatAddr != "tc://venus-owner" {
		t.Errorf("tailcat_addr = %q, want tc://venus-owner", got.TailcatAddr)
	}
	if got.Username != "collab_tc" || got.Password != "p2" {
		t.Errorf("credentials not refreshed: %q/%q", got.Username, got.Password)
	}
	if got.TailcatPort != 9091 {
		t.Errorf("tailcat_port = %d, want 9091", got.TailcatPort)
	}
	if got.LocalPath != lan {
		t.Errorf("local_path = %q, want %q (preserved)", got.LocalPath, lan)
	}
	if got.LastManifest != `{"v":1}` || got.OutgoingManifest != `{"o":1}` {
		t.Errorf("manifests must be preserved, got %q/%q", got.LastManifest, got.OutgoingManifest)
	}

	// 3. A bridge mirror of the same project must not be picked: it is a
	// different role. Insert one AFTER the retarget so joined_at ordering
	// would prefer it if the exclusion failed.
	if _, err := d.conn.Exec(`INSERT INTO remote_projects (server_url, project_id, project_name, folder_path, access, username, password, is_bridge, bridge_instance_id, joined_at)
		VALUES ('http://192.168.1.34:9091', 2, 'venus', '/', 'rw', 'b', 'x', 1, 'node2', datetime('now'))`); err != nil {
		t.Fatal(err)
	}
	again, err := d.FindRemoteProjectForReconnect(2, "venus")
	if err != nil {
		t.Fatal(err)
	}
	if again.ServerURL != "https://venus-owner.tailcat" || again.IsBridge {
		t.Errorf("reconnect must skip bridge rows, got server=%q bridge=%v", again.ServerURL, again.IsBridge)
	}

	// 4. No known project → sql.ErrNoRows.
	if _, err := d.FindRemoteProjectForReconnect(999, "nope"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows for unknown project, got %v", err)
	}
}


