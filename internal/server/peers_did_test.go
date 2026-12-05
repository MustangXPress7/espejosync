package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// Coverage for 22.11-03/F-22.11-03 (D-16 backend half): a DID injected at
// announce must survive verbatim to the peers endpoint response, and a
// DID-less peer must still list (never filtered on absence — the v37
// empty-DID contacts rule). The UI offer of anadir como contacto and DID
// auto-cross via UpsertContactByDID ships in plan 05, not here.

const testPeerDID = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestPeersDIDPassthrough(t *testing.T) {
	dm := NewDiscoveryManager(53317)

	// A modern peer announcing with DID, plus a legacy peer without one.
	dm.handleDiscoveryMessage([]byte(`{"app":"espejosync","hostname":"peer-nueva","port":53317,"version":"2.0.0","did":"`+testPeerDID+`"}`), "192.168.1.50")
	dm.handleDiscoveryMessage([]byte(`{"app":"espejosync","hostname":"peer-vieja","port":53317,"version":"2.0.0"}`), "192.168.1.51")

	peers := dm.GetPeers()
	if len(peers) != 2 {
		t.Fatalf("expected 2 peers, got %d", len(peers))
	}
	byIP := map[string]DiscoveredPeer{}
	for _, p := range peers {
		byIP[p.IP] = p
	}
	withDID, ok := byIP["192.168.1.50"]
	if !ok {
		t.Fatal("DID-announcing peer missing from GetPeers")
	}
	if withDID.DID != testPeerDID {
		t.Fatalf("peer DID = %q, want it verbatim %q", withDID.DID, testPeerDID)
	}
	withoutDID, ok := byIP["192.168.1.51"]
	if !ok {
		t.Fatal("DID-less peer must stay listable, it is missing")
	}
	if withoutDID.DID != "" {
		t.Fatalf("DID-less peer should carry empty DID, got %q", withoutDID.DID)
	}

	// Through the endpoint handler: the DID rides the DiscoveredPeer JSON
	// untouched, and the DID-less peer is still present.
	h := &NetworkHandler{discovery: dm}
	rec := httptest.NewRecorder()
	h.handleListPeers(rec, httptest.NewRequest("GET", "/api/network/peers", nil))
	if rec.Code != 200 {
		t.Fatalf("peers endpoint: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp []map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp) != 2 {
		t.Fatalf("endpoint should list both peers, got %d", len(resp))
	}
	byIPResp := map[string]map[string]interface{}{}
	for _, p := range resp {
		ip, _ := p["ip"].(string)
		byIPResp[ip] = p
	}
	if got, _ := byIPResp["192.168.1.50"]["did"].(string); got != testPeerDID {
		t.Fatalf("endpoint did = %q, want verbatim %q", got, testPeerDID)
	}
	if _, ok := byIPResp["192.168.1.51"]; !ok {
		t.Fatal("endpoint must still list the DID-less peer")
	}
}

// TestAnnouncePayloadDID pins the announce side: a set node DID rides the
// payload, an unset one omits the field entirely (never an empty did key).
func TestAnnouncePayloadDID(t *testing.T) {
	dm := NewDiscoveryManager(53317)

	var fresh map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &fresh); err != nil {
		t.Fatal(err)
	}
	if _, ok := fresh["did"]; ok {
		t.Fatalf("announce without node DID must omit the field, got %v", fresh["did"])
	}

	dm.SetDID(testPeerDID)
	var with map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &with); err != nil {
		t.Fatal(err)
	}
	if got, _ := with["did"].(string); got != testPeerDID {
		t.Fatalf("announce did = %q, want %q", got, testPeerDID)
	}

	// A re-announce from a known peer heals a DID-less entry once the peer
	// upgrades; an established DID is never blanked by a DID-less message.
	dm.handleDiscoveryMessage([]byte(`{"app":"espejosync","hostname":"peer","port":53317,"version":"2.0.0"}`), "192.168.1.60")
	dm.handleDiscoveryMessage([]byte(`{"app":"espejosync","hostname":"peer","port":53317,"version":"2.0.0","did":"`+testPeerDID+`"}`), "192.168.1.60")
	found := false
	for _, p := range dm.GetPeers() {
		if p.IP == "192.168.1.60" {
			found = true
			if p.DID != testPeerDID {
				t.Fatalf("re-announce should heal the DID, got %q", p.DID)
			}
		}
	}
	if !found {
		t.Fatal("peer missing after re-announce")
	}
	dm.handleDiscoveryMessage([]byte(`{"app":"espejosync","hostname":"peer","port":53317,"version":"2.0.0"}`), "192.168.1.60")
	for _, p := range dm.GetPeers() {
		if p.IP == "192.168.1.60" && p.DID != testPeerDID {
			t.Fatalf("DID-less re-announce blanked the DID, got %q", p.DID)
		}
	}
}
