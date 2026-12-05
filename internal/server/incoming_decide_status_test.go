package server

// INV-12: when the change was applied but its durable status write failed
// (the SQLITE_BUSY symptom), incoming/decide must NOT answer 200 with a
// success toast. Driven through the real mux + gate cookie (F-UAT-14).

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncomingDecideStatusWriteFailureIs500(t *testing.T) {
	srv, _, proj, mux, cookie := bootDIDFirstServer(t)

	projDir := filepath.Join(t.TempDir(), "proj")
	inbox := filepath.Join(projDir, ".espejosync", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	staged := "busy-forced.prproj"
	if err := os.WriteFile(filepath.Join(inbox, staged), []byte("aplicado\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := srv.database.AddRemoteProject("http://owner:8080", "busy", proj.ID, "/", "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProject("http://owner:8080", proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rp.ID), projDir); err != nil {
		t.Fatal(err)
	}
	chID, err := srv.database.CreateIncomingChange(int64(rp.ID), "upload", staged, "", 0, 0, "hash-busy")
	if err != nil {
		t.Fatal(err)
	}

	// Force the LogActivity write inside WithTx to fail, the same failure
	// shape the old shared-connection SQLITE_BUSY produced. Scoped to this
	// change's path so background activity writes stay unaffected.
	if _, err := srv.database.Exec(`CREATE TRIGGER fail_busy_decide_activity
		BEFORE INSERT ON activity_log
		WHEN NEW.details LIKE '%busy-forced.prproj%'
		BEGIN SELECT RAISE(ABORT, 'forced activity write failure'); END`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		srv.database.Exec(`DROP TRIGGER IF EXISTS fail_busy_decide_activity`)
	})

	rec := postMuxJSON(t, mux, "/api/remote-projects/incoming/decide", map[string]interface{}{
		"id":                 chID,
		"decision":           "accept",
		"conflict_resolution": "overwrite",
	}, cookie)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status write failure must not report success: got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "no se pudo registrar su estado") {
		t.Fatalf("expected the Spanish honest-status error, got %s", rec.Body.String())
	}
}
