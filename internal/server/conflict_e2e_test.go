package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

// setupConflictTest creates a temporary project dir with an existing file,
// a remote project, an incoming change, and a SyncClient.
func setupConflictTest(t *testing.T) (*SyncClient, *db.RemoteProject, string) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	os.WriteFile(filepath.Join(projDir, "video.mov"), []byte("original content"), 0o644)

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, projDir)

	rp, err := d.GetRemoteProject("http://owner:8080", project.ID)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	return c, rp, projDir
}

// TestDecisionOverwriteCreatesBackup verifies that accepting an incoming
// overwrite (conflict_resolution=overwrite) creates a backup before writing.
func TestDecisionOverwriteCreatesBackup(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	// Write staged file in inbox.
	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(filepath.Dir(filepath.Join(inbox, "video.mov")), 0o755)
	os.WriteFile(filepath.Join(inbox, "video.mov"), []byte("new content"), 0o644)

	n, err := c.AcceptIncomingChanges(rp, []int64{chID}, "overwrite")
	if err != nil || n != 1 {
		t.Fatalf("accept overwrite failed: n=%d err=%v", n, err)
	}

	// Local file replaced.
	if b, _ := os.ReadFile(filepath.Join(projDir, "video.mov")); string(b) != "new content" {
		t.Fatalf("expected new content, got %q", b)
	}

	// Backup record exists.
	backups, _ := c.Database.ListLocalBackups(int64(rp.ID))
	if len(backups) == 0 {
		t.Fatal("expected backup record to be created")
	}
	if backups[0].Decision != "overwrite" {
		t.Fatalf("expected overwrite decision, got %s", backups[0].Decision)
	}

	// Inbox cleaned.
	if _, err := os.Stat(filepath.Join(inbox, "video.mov")); !os.IsNotExist(err) {
		t.Fatal("inbox file should be removed after accept")
	}
}

// TestDecisionKeepBothRenamesLocal verifies that keep_both accepts the
// incoming change and renames the original to *_local_<ts>.
func TestDecisionKeepBothRenamesLocal(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(filepath.Dir(filepath.Join(inbox, "video.mov")), 0o755)
	os.WriteFile(filepath.Join(inbox, "video.mov"), []byte("new content"), 0o644)

	n, err := c.AcceptIncomingChanges(rp, []int64{chID}, "keep_both")
	if err != nil || n != 1 {
		t.Fatalf("accept keep_both failed: n=%d err=%v", n, err)
	}

	// Local file replaced with incoming.
	if b, _ := os.ReadFile(filepath.Join(projDir, "video.mov")); string(b) != "new content" {
		t.Fatalf("expected new content, got %q", b)
	}

	// Original renamed to *_local_*.
	entries, _ := os.ReadDir(projDir)
	found := false
	for _, e := range entries {
		if e.Name() != "video.mov" && filepath.Ext(e.Name()) == ".mov" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected local file to be renamed with _local_ suffix")
	}

	// keep_both backup record exists.
	backups, _ := c.Database.ListLocalBackups(int64(rp.ID))
	foundKeepBoth := false
	for _, b := range backups {
		if b.Decision == "keep_both" {
			foundKeepBoth = true
		}
	}
	if !foundKeepBoth {
		t.Fatal("expected keep_both backup record")
	}
}

// TestDecisionCancelNoBackup verifies that cancel does not create a backup
// and does not modify the local file.
func TestDecisionCancelNoBackup(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	os.MkdirAll(filepath.Dir(filepath.Join(inbox, "video.mov")), 0o755)
	os.WriteFile(filepath.Join(inbox, "video.mov"), []byte("new content"), 0o644)

	n, err := c.RejectIncomingChanges(rp, []int64{chID})
	if err != nil || n != 1 {
		t.Fatalf("reject failed: n=%d err=%v", n, err)
	}

	// Local file untouched.
	if b, _ := os.ReadFile(filepath.Join(projDir, "video.mov")); string(b) != "original content" {
		t.Fatalf("expected original content, got %q", b)
	}

	// No backup record.
	backups, _ := c.Database.ListLocalBackups(int64(rp.ID))
	if len(backups) != 0 {
		t.Fatalf("expected no backup records, got %d", len(backups))
	}
}

// TestRollbackOnApplyFailure verifies D-08: when ApplyDelta fails the
// local file is restored from backup and the record is dropped.
func TestRollbackOnApplyFailure(t *testing.T) {
	c, rp, projDir := setupConflictTest(t)

	info, _ := os.Stat(filepath.Join(projDir, "video.mov"))
	chID, _ := c.Database.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", info.Size(), info.ModTime().Unix(), "new-hash")

	// DO NOT create the inbox file — ApplyDelta will fail when it tries
	// to open sourceDir/video.mov.
	n, _ := c.AcceptIncomingChanges(rp, []int64{chID}, "overwrite")

	// The function returns 0 applied when ApplyDelta fails.
	if n != 0 {
		t.Fatalf("expected 0 accepted, got %d", n)
	}

	// Local file must be restored (never overwritten).
	if b, _ := os.ReadFile(filepath.Join(projDir, "video.mov")); string(b) != "original content" {
		t.Fatalf("local file should be restored after rollback, got %q", b)
	}

	// Backup record should have been cleaned up.
	backups, _ := c.Database.ListLocalBackups(int64(rp.ID))
	if len(backups) != 0 {
		t.Fatalf("expected no backup records after rollback, got %d", len(backups))
	}
}

// TestDiffEndpointText verifies the diff handler returns a line-level text diff
// for small text files.
func TestDiffEndpointText(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(filepath.Join(projDir, ".espejosync", "inbox"), 0o755)
	os.WriteFile(filepath.Join(projDir, "readme.txt"), []byte("line1\nline2\n"), 0o644)
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "readme.txt"), []byte("line1\nline2-changed\nline3\n"), 0o644)

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, projDir)
	rp, _ := d.GetRemoteProject("http://owner:8080", project.ID)

	chID, _ := d.CreateIncomingChange(int64(rp.ID), "upload", "readme.txt", "", 100, 0, "hash")

	s := &Server{database: d}
	req := httptest.NewRequest("GET", "/api/remote-projects/incoming/diff?id="+int64ToString(chID), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDiff(rec, req)

	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	diffMap, _ := resp["diff"].(map[string]interface{})
	if diffMap["is_text"] != true {
		t.Fatalf("expected is_text=true, got %v", diffMap["is_text"])
	}
	diffLines, _ := diffMap["diff"].([]interface{})
	if len(diffLines) < 3 {
		t.Fatalf("expected at least 3 diff lines, got %d", len(diffLines))
	}
}

// TestDiffEndpointMetadata verifies the diff handler returns metadata-only
// comparison for binary or oversized files.
func TestDiffEndpointMetadata(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(filepath.Join(projDir, ".espejosync", "inbox"), 0o755)
	// Simulate a large file (metadata-only path: local exists, incoming too big or binary).
	bigContent := make([]byte, 2_000_000) // 2 MB
	os.WriteFile(filepath.Join(projDir, "video.mov"), bigContent, 0o644)
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "video.mov"), []byte("also big"), 0o644)

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, projDir)
	rp, _ := d.GetRemoteProject("http://owner:8080", project.ID)

	chID, _ := d.CreateIncomingChange(int64(rp.ID), "upload", "video.mov", "", 5_000_000, 0, "hash") // bigger than max

	s := &Server{database: d}
	req := httptest.NewRequest("GET", "/api/remote-projects/incoming/diff?id="+int64ToString(chID), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncomingDiff(rec, req)

	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	diffMap, _ := resp["diff"].(map[string]interface{})
	if diffMap["is_text"] != false {
		t.Fatalf("expected is_text=false for metadata diff, got %v", diffMap["is_text"])
	}
	metaDiff, _ := diffMap["diff"].(map[string]interface{})
	localMap, _ := metaDiff["local"].(map[string]interface{})
	if localMap["exists"] != true {
		t.Fatal("expected local.exists=true")
	}
}

// TestConflictPolicyFullFlow is an integration test that exercises the full
// incoming → conflict detection → decide flow via HTTP handlers.
func TestConflictPolicyFullFlow(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(filepath.Join(projDir, ".espejosync", "inbox"), 0o755)
	// Local file already exists with different content — will conflict.
	os.WriteFile(filepath.Join(projDir, "scene.prproj"), []byte("local edit"), 0o644)

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddRemoteProject("http://owner:8080", "test", project.ID, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, projDir)
	rp, _ := d.GetRemoteProject("http://owner:8080", project.ID)

	localInfo, _ := os.Stat(filepath.Join(projDir, "scene.prproj"))
	// Incoming has different content (different hash for proyecto category).
	incomingHash := hashOf("remote edit")
	chID, _ := d.CreateIncomingChange(int64(rp.ID), "upload", "scene.prproj", "", localInfo.Size(), localInfo.ModTime().Unix(), incomingHash)

	// Stage the incoming file in inbox.
	os.WriteFile(filepath.Join(projDir, ".espejosync", "inbox", "scene.prproj"), []byte("remote edit"), 0o644)

	s := &Server{database: d, syncClient: &SyncClient{Database: d}}

	// 1. GET incoming list — should show conflict flag.
	req := httptest.NewRequest("GET", "/api/remote-projects/incoming?id="+int64ToString(int64(rp.ID)), nil)
	rec := httptest.NewRecorder()
	s.handleRemoteProjectIncoming(rec, req)
	if rec.Code != 200 {
		t.Fatalf("incoming list: %d", rec.Code)
	}
	var incomingResp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&incomingResp)
	changes := incomingResp["changes"].([]interface{})
	first := changes[0].(map[string]interface{})
	if first["conflict"] != true {
		t.Fatal("expected conflict=true in incoming list")
	}

	// 2. GET diff for this change.
	req = httptest.NewRequest("GET", "/api/remote-projects/incoming/diff?id="+int64ToString(chID), nil)
	rec = httptest.NewRecorder()
	s.handleRemoteProjectIncomingDiff(rec, req)
	if rec.Code != 200 {
		t.Fatalf("diff: %d", rec.Code)
	}

	// 3. POST decide: accept with overwrite.
	body, _ := json.Marshal(map[string]interface{}{
		"id":                 chID,
		"decision":           "accept",
		"conflict_resolution": "overwrite",
	})
	req = httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	s.handleRemoteProjectIncomingDecide(rec, req)
	if rec.Code != 200 {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}

	// Verify local replaced, backup exists.
	if b, _ := os.ReadFile(filepath.Join(projDir, "scene.prproj")); string(b) != "remote edit" {
		t.Fatalf("expected remote edit, got %q", b)
	}
	backups, _ := d.ListLocalBackups(int64(rp.ID))
	if len(backups) != 1 {
		t.Fatalf("expected 1 backup after decide, got %d", len(backups))
	}

	// 4. GET incoming list — change should be gone (row deleted on decision).
	req = httptest.NewRequest("GET", "/api/remote-projects/incoming?id="+int64ToString(int64(rp.ID)), nil)
	rec = httptest.NewRecorder()
	s.handleRemoteProjectIncoming(rec, req)
	json.NewDecoder(rec.Body).Decode(&incomingResp)
	changes = incomingResp["changes"].([]interface{})
	if len(changes) != 0 {
		t.Fatalf("expected 0 changes after decide (row deleted), got %d", len(changes))
	}
}

func int64ToString(n int64) string {
	return strconv.FormatInt(n, 10)
}

