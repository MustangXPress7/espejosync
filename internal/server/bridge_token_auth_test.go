package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBridgeManifestFetchUsesInviteToken pins the fix for BUG Z's credential
// signal: "bridge-pull: owner rejected stored credentials, backing off —
// re-invite to heal" comes from fetchOwnerManifest receiving a 401 because it
// sends stale Basic Auth, while /api/sync/manifest is mounted behind
// ReadTokenAuth and the authority-signed invite token is already stored on the
// row. PullChanges already prefers that token (setReadAuth); the bridge path
// must do the same or it never refreshes and never delivers.
func TestBridgeManifestFetchUsesInviteTokenWhenCredentialsStale(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const token = "signed-invite-token"
	var gotAuth string
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if strings.HasPrefix(gotAuth, "Bearer ") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"manifest":"{}","etag":"x"}`))
			return
		}
		// The stored Basic Auth pair is stale: the real owner rejects it.
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid credentials"))
	}))
	defer owner.Close()

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "stale_user", "stale_pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d}
	if _, _, err := c.fetchOwnerManifest(rp); err != nil {
		t.Fatalf("fetchOwnerManifest with a valid invite token failed: %v", err)
	}
	if gotAuth != "Bearer "+token {
		t.Fatalf("manifest request auth = %q, want Bearer token", gotAuth)
	}
}
