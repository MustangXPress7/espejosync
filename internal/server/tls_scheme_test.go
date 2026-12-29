package server

import (
	"testing"
	"time"
)

func TestResolveDialablePreservesHTTPSScheme(t *testing.T) {
	dm := NewDiscoveryManager(9091)
	dm.mu.Lock()
	dm.peers["peer1"] = &DiscoveredPeer{
		DID:       "did:test:one",
		IP:        "192.168.1.50",
		Port:      9091,
		ServerURL: "https://192.168.1.10:9091", // stale private LAN IP, TLS scheme
		LastSeen:  time.Now(),
	}
	dm.mu.Unlock()

	got, _ := dm.ResolveDialable("did:test:one")
	want := "https://192.168.1.50:9091"
	if got != want {
		t.Fatalf("ResolveDialable() = %q, want %q", got, want)
	}
}

func TestResolveDialableKeepsHTTP(t *testing.T) {
	dm := NewDiscoveryManager(9091)
	dm.mu.Lock()
	dm.peers["peer1"] = &DiscoveredPeer{
		DID:       "did:test:two",
		IP:        "192.168.1.51",
		Port:      9091,
		ServerURL: "http://192.168.1.10:9091", // stale private LAN IP, plain HTTP
		LastSeen:  time.Now(),
	}
	dm.mu.Unlock()

	got, _ := dm.ResolveDialable("did:test:two")
	want := "http://192.168.1.51:9091"
	if got != want {
		t.Fatalf("ResolveDialable() = %q, want %q", got, want)
	}
}

func TestLocalNodeURLScheme(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	if got := localNodeScheme(d); got != "https" {
		t.Fatalf("localNodeScheme() tls=1 = %q, want https", got)
	}
	if got := localNodeURL(d, "127.0.0.1", 9091); got != "https://127.0.0.1:9091" {
		t.Fatalf("localNodeURL() tls=1 = %q, want https://127.0.0.1:9091", got)
	}

	if err := d.SetSetting("tls_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	if got := localNodeScheme(d); got != "http" {
		t.Fatalf("localNodeScheme() tls=0 = %q, want http", got)
	}
	if got := localNodeURL(d, "127.0.0.1", 9091); got != "http://127.0.0.1:9091" {
		t.Fatalf("localNodeURL() tls=0 = %q, want http://127.0.0.1:9091", got)
	}
}

func TestPeerLANAddrURLPreservesKnownScheme(t *testing.T) {
	if got := peerLANAddrURL("192.168.1.10", 9091, "https"); got != "https://192.168.1.10:9091" {
		t.Fatalf("known https = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, "http"); got != "http://192.168.1.10:9091" {
		t.Fatalf("known http = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, ""); got != "http://192.168.1.10:9091" {
		t.Fatalf("unknown default = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, "ftp"); got != "http://192.168.1.10:9091" {
		t.Fatalf("unknown scheme fallback = %q", got)
	}
}
