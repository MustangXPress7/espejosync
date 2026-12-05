package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"espejosync/internal/sync"
)

// TestPullRefreshesStaleHostedCredentials pins the self-heal the user asked
// for instead of "re-invite to heal": handlePull hands the custodio's already
// issued hosted write pair to a token-authenticated reader. PullChanges used
// to store it only when the row had NO credentials, so a stale pair was kept
// forever and every bridge forward POST /api/sync/push 401'd — the owner never
// received the change. A differing pair from the authoritative owner must
// replace the stale one and clear the bridge auth backoff.
func TestPullRefreshesStaleHostedCredentials(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"manifest":       sync.Manifest{}.Marshal(),
			"ops":            []sync.Op{},
			"write_username": "fresh_user",
			"write_password": "fresh_pass",
		})
	})
	owner := httptest.NewServer(mux)
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "stale_user", "stale_pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectInviteToken(int64(rp.ID), "signed-token"); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	if _, err := c.PullChanges(rp, user.ID); err != nil {
		t.Fatal(err)
	}
	rp2, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if rp2.Username != "fresh_user" || rp2.Password != "fresh_pass" {
		t.Fatalf("stale credentials survived the pull: user=%q pass=%q", rp2.Username, rp2.Password)
	}
}
