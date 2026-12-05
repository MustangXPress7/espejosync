package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestMidSessionDIDReachesWire pins the 22.12-09 (G-22.12-1-3) tracer fix:
// a device identity recorded via SetDID AFTER the manager exists (the normal
// case — GetOrCreateIdentity runs on first share/accept, after discovery
// Start) must be visible on the very next announce payload, because
// announceLoop now rebuilds the payload per tick instead of snapshotting it
// once pre-loop. Wire format, port and interval are untouched — only payload
// freshness changes (D-17: one person never two identities).
func TestMidSessionDIDReachesWire(t *testing.T) {
	dm := NewDiscoveryManager(53317)

	// Boot without identity: the field is omitted, never empty.
	var boot map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &boot); err != nil {
		t.Fatal(err)
	}
	if _, ok := boot["did"]; ok {
		t.Fatalf("pre-identity announce must omit did, got %v", boot["did"])
	}

	// Identity created mid-session: the NEXT payload carries it.
	dm.SetDID(testPeerDID)
	var live map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &live); err != nil {
		t.Fatal(err)
	}
	if got, _ := live["did"].(string); got != testPeerDID {
		t.Fatalf("mid-session DID must reach the next payload, got %q want %q", got, testPeerDID)
	}

	// A later identity change is equally live (no stale snapshot).
	dm.SetDID("did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")
	var rotated map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &rotated); err != nil {
		t.Fatal(err)
	}
	if got, _ := rotated["did"].(string); got != "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB" {
		t.Fatalf("rotated DID must reach the next payload, got %q", got)
	}

	// Clearing restores the omit shape.
	dm.SetDID("")
	var cleared map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &cleared); err != nil {
		t.Fatal(err)
	}
	if _, ok := cleared["did"]; ok {
		t.Fatalf("cleared DID must omit the field, got %v", cleared["did"])
	}
}

// TestBackToLANRefresh pins the 22.12-09 (G-22.12-1-3) refresh half: the
// back-to-LAN transition (POST /api/network?action=lan, i.e. handleEnableLAN)
// fires an explicit single-shot discovery refresh instead of the removed dead
// HTTP scan. The hook counts refreshes without touching UDP sockets; the
// mode switch itself must still succeed.
func TestBackToLANRefresh(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	dm := NewDiscoveryManager(8080)
	refreshes := 0
	dm.testAnnounceNow = func() { refreshes++ }
	h.discovery = dm

	req := httptest.NewRequest("POST", "/api/network?action=lan", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for LAN enable, got %d: %s", rec.Code, rec.Body.String())
	}
	if refreshes != 1 {
		t.Fatalf("back-to-LAN must fire exactly one discovery refresh, got %d", refreshes)
	}
}
