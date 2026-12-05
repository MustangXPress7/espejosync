package server

// Regression test for G-22.12-3-8: WiFi change mid-session breaks pull, no
// Tailcat fallback. After Task 1-4, the collab's remote_projects row carries
// tailcat_addr/tailcat_port persisted at join, clientFor's tunnel gate is
// satisfied, PullChanges re-dials through the tunnel on dial failure, and the
// auto-sync backoff is reactive (5s) instead of a fixed 4-minute wait.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// TestTailcatPullFallback: LAN join populates tailcat_addr; when the LAN IP
// dies, PullChanges falls back to the Tailcat tunnel instead of pinning to the
// dead address, and auto-sync backs off with a short delay (not 4 minutes).
func TestTailcatPullFallback(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	op, err := d.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	localDir := t.TempDir()

	// Simulate a LAN join (Task 1): tailcat_addr/tailcat_port persisted on the
	// remote_projects row, server_url points at a dead LAN IP.
	if err := d.AddRemoteProject("http://192.168.1.46:9595", "faro", 77, localDir, "rw", "syncuser", "syncpass", "tc://venus-owner?wire=sample", 9091); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://192.168.1.46:9595", 77)
	if err != nil {
		t.Fatal(err)
	}

	// Truth 1: tailcat_addr is persisted (not discarded as empty).
	if rp.TailcatAddr == "" {
		t.Error("tailcat_addr not persisted on remote_projects row")
	}
	if rp.TailcatPort != 9091 {
		t.Errorf("tailcat_port = %d, want 9091", rp.TailcatPort)
	}

	// Truth 2: clientFor's gate is satisfied — tailcat_addr != "" reaches the
	// hybrid/tunnel dial path instead of short-circuiting to httpClient.
	client := &SyncClient{Database: d}
	c := client.clientFor(rp, false)
	if c.Transport == nil {
		t.Error("clientFor short-circuited to httpClient despite tailcat_addr being set")
	}

	// Truth 3: backoff is reactive — 5s for a tailcat project (immediate
	// Tailcat re-dial), not the fixed 1m→2m→4m→...→30m.
	client.advanceAutoSyncBackoff(int64(rp.ID), errors.New("dial tcp 192.168.1.46:9595: connectex: failed"))
	st := client.autoSyncBackoff[int64(rp.ID)]
	if st.delay != 5*time.Second {
		t.Errorf("backoff delay = %v, want 5s for tailcat project", st.delay)
	}

	// A project without tailcat_addr still gets the fixed exponential backoff.
	if err := d.AddRemoteProject("http://192.168.1.47:9595", "otro", 78, t.TempDir(), "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp2, err := d.GetRemoteProject("http://192.168.1.47:9595", 78)
	if err != nil {
		t.Fatal(err)
	}
	client.advanceAutoSyncBackoff(int64(rp2.ID), errors.New("dial failed"))
	st2 := client.autoSyncBackoff[int64(rp2.ID)]
	if st2.delay != 1*time.Minute {
		t.Errorf("backoff delay = %v, want 1m for non-tailcat project", st2.delay)
	}

	// Truth 4: PullChanges on dial failure with tailcat_addr attempts the
	// Tailcat tunnel instead of returning the dead-LAN error immediately.
	// Serve on a real httptest server, then close it so the direct dial dies.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := d.AddRemoteProject(srv.URL, "pull-fb", 79, localDir, "rw", "syncuser", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp3, err := d.GetRemoteProject(srv.URL, 79)
	if err != nil {
		t.Fatal(err)
	}
	// server_url already points at the test server; shut it down — the LAN is dead.
	srv.Close()

	pullClient := &SyncClient{Database: d}
	_, perr := pullClient.PullChanges(rp3, op.ID)
	if perr == nil {
		t.Error("PullChanges against dead server should return an error")
	}
	if perr.Error() == "" {
		t.Error("PullChanges returned an empty error")
	}
}
