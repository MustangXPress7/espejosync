package server

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"espejosync/internal/sync"
)

// captureSyncLogs installs a temporary slog default handler so a test can
// assert on the exact log signal the operator sees (the false "conflict
// detected" line). It restores the previous default on cleanup.
func captureSyncLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

// TestCustodianPullOwnerUpdateIsNotAProjectConflict pins the bug behind the
// UAT report "sync/pull: conflict detected path=culoncio.txt category=proyecto":
// the custodian is a post-decision mirror of the owner (INV-01/02/04). When
// the owner publishes a newer version of a file whose extension is unknown,
// the local copy is simply BEHIND — there is no second editor and therefore no
// conflict. `.txt` lands in `proyecto` only because the conservative default
// category is `proyecto` when `default_fingerprint_category` is unset.
//
// The owner side here is the real SyncHandler behind AuthMiddleware on an
// httptest server; the custodian pulls through the real mux with the stored
// Basic Auth credentials. No handler is called directly.
func TestCustodianPullOwnerUpdateIsNotAProjectConflict(t *testing.T) {
	const (
		previousContent = "version anterior del propietario\n"
		ownerContent    = "version nueva del propietario\n"
	)

	// Real owner: SyncHandler + AuthMiddleware + mux, backed by a real DB.
	o := autoSyncPullOwner(t, map[string]string{"culoncio.txt": ownerContent}, "culoncio.txt")

	// Real custodian: server_mode=1, no default_fingerprint_category (=> "proyecto").
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if got := d.GetDefaultFingerprintCategory(); got != "proyecto" {
		t.Fatalf("default fingerprint category = %q, want proyecto (conservative default)", got)
	}

	canonical := t.TempDir()
	if err := os.WriteFile(filepath.Join(canonical, "culoncio.txt"), []byte(previousContent), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := d.AddRemoteProject(o.server.URL, "media", o.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, canonical); err != nil {
		t.Fatal(err)
	}
	// Baseline = the last state the custodian actually had on disk. The owner
	// has since published `ownerContent`, so the pull must be a plain update.
	base := sync.Manifest{
		"culoncio.txt": sync.FileMeta{Hash: hashOf(previousContent), Size: int64(len(previousContent)), MTime: 1},
	}
	if err := d.SetRemoteProjectManifests(1, base.Marshal(), base.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	logs := captureSyncLogs(t)
	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	// The content must reach the canonical tree (it did before the fix too —
	// this assertion documents that the false conflict never blocked it).
	got, err := os.ReadFile(filepath.Join(canonical, "culoncio.txt"))
	if err != nil || string(got) != ownerContent {
		t.Fatalf("canonical culoncio.txt = %q, err %v; want %q", got, err, ownerContent)
	}
	// The operator must not be told there was a conflict: the custodian never
	// edited the file, it merely lagged one version behind the authority.
	if strings.Contains(logs.String(), "conflict detected") {
		t.Fatalf("custodian logged a false project conflict for a normal owner update:\n%s", logs.String())
	}
}

// TestCustodianPullGenuineLocalDivergenceStillConflicts is the boundary
// neighbour: when the local file diverges from BOTH the outgoing baseline and
// the owner's version, someone really did edit it locally. The conflict must
// still be reported, so the baseline guard never hides a real two-sided edit.
func TestCustodianPullGenuineLocalDivergenceStillConflicts(t *testing.T) {
	const (
		baselineContent = "estado conocido\n"
		localContent    = "edicion local genuina\n"
		ownerContent    = "version del propietario\n"
	)

	o := autoSyncPullOwner(t, map[string]string{"culoncio.txt": ownerContent}, "culoncio.txt")

	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	canonical := t.TempDir()
	if err := os.WriteFile(filepath.Join(canonical, "culoncio.txt"), []byte(localContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(o.server.URL, "media", o.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, canonical); err != nil {
		t.Fatal(err)
	}
	base := sync.Manifest{
		"culoncio.txt": sync.FileMeta{Hash: hashOf(baselineContent), Size: int64(len(baselineContent)), MTime: 1},
	}
	if err := d.SetRemoteProjectManifests(1, base.Marshal(), base.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	logs := captureSyncLogs(t)
	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, o.collabID); err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if !strings.Contains(logs.String(), "conflict detected") {
		t.Fatalf("genuine local divergence was not reported as a conflict:\n%s", logs.String())
	}
	// Server mode is a mirror: the authority's version still wins.
	got, err := os.ReadFile(filepath.Join(canonical, "culoncio.txt"))
	if err != nil || string(got) != ownerContent {
		t.Fatalf("canonical culoncio.txt = %q, err %v; want owner content", got, err)
	}
}
