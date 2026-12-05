package server

import (
	"encoding/json"
	"testing"
	"time"
)

// TestAnnounceCarriesReachableAddresses pins phase 23.10 Capa 1: the announce
// payload carries server_url and tailcat_addr alongside the DID, so a peer can
// resolve a DID to a dialable address without a project-share token.
func TestAnnounceCarriesReachableAddresses(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.SetDID(testPeerDID)
	dm.SetServerURL("http://192.168.1.39:9595")
	dm.SetTailcatAddr("tc-addr-123")

	var payload map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &payload); err != nil {
		t.Fatal(err)
	}
	if got, _ := payload["did"].(string); got != testPeerDID {
		t.Fatalf("did = %q, want %q", got, testPeerDID)
	}
	if got, _ := payload["server_url"].(string); got != "http://192.168.1.39:9595" {
		t.Fatalf("server_url = %q", got)
	}
	if got, _ := payload["tailcat_addr"].(string); got != "tc-addr-123" {
		t.Fatalf("tailcat_addr = %q", got)
	}
}

// TestAnnounceSelfResolverRefreshesIdentity pins the lazy-identity case: gate
// setup creates the DID after discovery Start, so a resolver must be able to
// fill it in on a later announce without restarting the process.
func TestAnnounceSelfResolverRefreshesIdentity(t *testing.T) {
	dm := NewDiscoveryManager(9595)

	var payload map[string]interface{}
	if err := json.Unmarshal(dm.announcePayload(), &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["did"]; ok {
		t.Fatalf("pre-identity announce must omit did, got %v", payload["did"])
	}

	dm.SetSelfResolver(func() (string, string, string) {
		return testPeerDID, "http://192.168.1.39:9595", "tc-addr-123"
	})

	if err := json.Unmarshal(dm.announcePayload(), &payload); err != nil {
		t.Fatal(err)
	}
	if got, _ := payload["did"].(string); got != testPeerDID {
		t.Fatalf("resolver DID must reach the payload, got %q", got)
	}
	if got, _ := payload["server_url"].(string); got != "http://192.168.1.39:9595" {
		t.Fatalf("resolver server_url = %q", got)
	}
	if got, _ := payload["tailcat_addr"].(string); got != "tc-addr-123" {
		t.Fatalf("resolver tailcat_addr = %q", got)
	}
}

// TestResolvePeerByDID pins DID -> address resolution from the live peer table.
func TestResolvePeerByDID(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.peers["192.168.1.35:9595"] = &DiscoveredPeer{
		Hostname:    "peer-b",
		IP:          "192.168.1.35",
		Port:        9595,
		DID:         testPeerDID,
		ServerURL:   "http://192.168.1.35:9595",
		TailcatAddr: "tc-peer-b",
		LastSeen:    time.Now(),
	}

	url, tc, port, ip := dm.ResolvePeerByDID(testPeerDID)
	if url != "http://192.168.1.35:9595" || tc != "tc-peer-b" || port != 9595 || ip != "192.168.1.35" {
		t.Fatalf("resolve = (%q,%q,%d,%q)", url, tc, port, ip)
	}

	if url, tc, port, ip := dm.ResolvePeerByDID("did:ed25519:unknown"); url != "" || tc != "" || port != 0 || ip != "" {
		t.Fatalf("unknown DID must resolve empty, got (%q,%q,%d,%q)", url, tc, port, ip)
	}
}

// TestResolvePeerByDIDExpires pins the TTL rule: a stale announcement is not a
// dialable address.
func TestResolvePeerByDIDExpires(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.peers["192.168.1.35:9595"] = &DiscoveredPeer{
		IP:       "192.168.1.35",
		Port:     9595,
		DID:      testPeerDID,
		LastSeen: time.Now().Add(-2 * peerTTL),
	}

	if url, tc, port, ip := dm.ResolvePeerByDID(testPeerDID); url != "" || tc != "" || port != 0 || ip != "" {
		t.Fatalf("expired peer must not resolve, got (%q,%q,%d,%q)", url, tc, port, ip)
	}
}

// TestResolveDialablePrefersFreshLANOverStaleAnnouncedURL pins the DHCP case:
// the announced server_url was captured at boot with the old LAN IP, while the
// peer table keeps the address observed in the latest announcement. The fresh
// observed ip:port must win for private LAN peers.
func TestResolveDialablePrefersFreshLANOverStaleAnnouncedURL(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.peers["192.168.1.40:9595"] = &DiscoveredPeer{
		DID:         testPeerDID,
		IP:          "192.168.1.40",
		Port:        9595,
		ServerURL:   "http://192.168.1.39:9595", // stale DHCP lease
		TailcatAddr: "tc-owner",
		LastSeen:    time.Now(),
	}

	got, tc := dm.ResolveDialable(testPeerDID)
	if want := "http://192.168.1.40:9595"; got != want {
		t.Fatalf("ResolveDialable = %q, want fresh LAN %q", got, want)
	}
	if tc != "tc-owner" {
		t.Fatalf("tailcat address = %q, want %q", tc, "tc-owner")
	}
}

// TestDiscoveryRefreshesIPOnDHCPAnnounce pins WR-01 through the real announce
// path: a DHCP move keeps the DID and app port but changes the UDP source
// address. handleDiscoveryMessage must re-key the existing peer instead of
// refreshing a stale record, so ResolveDialable returns the new LAN address
// and the peer table still holds a single entry.
func TestDiscoveryRefreshesIPOnDHCPAnnounce(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	// The announced URL is captured at boot and stays stale across the move;
	// the fresh observed source must win under the private-LAN preference.
	announce := []byte(`{"app":"espejosync","hostname":"owner","port":9595,"version":"2.0.0","did":"` + testPeerDID + `","server_url":"http://192.168.1.39:9595","tailcat_addr":"tc-owner"}`)

	// The listener passes src.IP.String() from the UDP packet.
	dm.handleDiscoveryMessage(announce, "192.168.1.39")
	if got, tc := dm.ResolveDialable(testPeerDID); got != "http://192.168.1.39:9595" || tc != "tc-owner" {
		t.Fatalf("initial resolve = (%q, %q)", got, tc)
	}

	dm.handleDiscoveryMessage(announce, "192.168.1.40")

	got, tc := dm.ResolveDialable(testPeerDID)
	if want := "http://192.168.1.40:9595"; got != want {
		t.Fatalf("ResolveDialable after DHCP move = %q, want %q", got, want)
	}
	if tc != "tc-owner" {
		t.Fatalf("tailcat address = %q, want %q", tc, "tc-owner")
	}
	if len(dm.peers) != 1 {
		t.Fatalf("peer entries after DHCP move = %d, want 1", len(dm.peers))
	}
	p, ok := dm.peers["192.168.1.40:9595"]
	if !ok {
		t.Fatal("peer was not re-keyed to the new source address")
	}
	if p.IP != "192.168.1.40" || p.Port != 9595 || p.DID != testPeerDID {
		t.Fatalf("peer address = (%q, %d), DID match = %t", p.IP, p.Port, p.DID == testPeerDID)
	}

	// A genuinely duplicate announce from the healed address must fold into
	// the same entry, not create a second one.
	dm.handleDiscoveryMessage(announce, "192.168.1.40")
	if len(dm.peers) != 1 {
		t.Fatalf("duplicate announce added an entry: %d", len(dm.peers))
	}
}

// TestResolveDialableKeepsPublicAnnouncedURL pins the relay case: a public
// frp/derp URL stays untouched even when the observed UDP source is a private
// NAT address. Dialing that source would bypass the relay and fail.
func TestResolveDialableKeepsPublicAnnouncedURL(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.peers["10.0.0.7:9595"] = &DiscoveredPeer{
		DID:         testPeerDID,
		IP:          "10.0.0.7",
		Port:        9595,
		ServerURL:   "https://relay.example.net:8443",
		TailcatAddr: "tc-owner",
		LastSeen:    time.Now(),
	}

	got, _ := dm.ResolveDialable(testPeerDID)
	if want := "https://relay.example.net:8443"; got != want {
		t.Fatalf("ResolveDialable = %q, want unchanged public URL %q", got, want)
	}
}

// TestResolveDialableKeepsHostnameURL pins the hostname case: an announced
// mDNS/DNS name is not a private IP literal, so it stays authoritative.
func TestResolveDialableKeepsHostnameURL(t *testing.T) {
	dm := NewDiscoveryManager(9595)
	dm.peers["192.168.1.40:9595"] = &DiscoveredPeer{
		DID:       testPeerDID,
		IP:        "192.168.1.40",
		Port:      9595,
		ServerURL: "http://owner.local:9595",
		LastSeen:  time.Now(),
	}

	got, _ := dm.ResolveDialable(testPeerDID)
	if want := "http://owner.local:9595"; got != want {
		t.Fatalf("ResolveDialable = %q, want %q", got, want)
	}
}
