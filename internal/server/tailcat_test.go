package server

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
)

// TestTailcatPrivateKeyJSONRoundTrip mirrors the CLI persistence contract
// (genkey writes tailcat.PrivateKey as JSON, serve reloads it and derives the
// same stable address): a round-trip must preserve the PSK and the embedded
// DERP region, and yield the SAME tailcat address.
func TestTailcatPrivateKeyJSONRoundTrip(t *testing.T) {
	key := tailcat.NewPrivateKey()
	key.Public.RegionID = 2
	key.Public.Region = []*tailcfg.DERPRegion{{
		RegionID:   2,
		RegionCode: "test",
		RegionName: "Test Region",
		Nodes: []*tailcfg.DERPNode{{
			Name:        "n1",
			RegionID:    2,
			HostName:    "relay1.test.derp",
			IPv4:        "203.0.113.1",
			CertName:    "relay1.test.derp",
			STUNPort:    3478,
			DERPPort:   443,
			CanPort80:  true,
		}},
	}}

	raw, err := json.Marshal(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	var got tailcat.PrivateKey
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal key: %v", err)
	}
	if !bytes.Equal(got.Public.PresharedKey[:], key.Public.PresharedKey[:]) {
		t.Errorf("preshared key changed across round-trip")
	}
	if len(got.Public.Region) != 1 || got.Public.Region[0].RegionID != 2 {
		t.Errorf("embedded region lost across round-trip: %+v", got.Public.Region)
	}
	if string(got.Public.Addr()) != string(key.Public.Addr()) {
		t.Errorf("address not stable across round-trip: %q != %q", got.Public.Addr(), key.Public.Addr())
	}
}

// TestTailcatAddrParse covers the ParseAddr guard used by the join proxy and
// the remote-project save path: valid addresses parse, garbage does not.
func TestTailcatAddrParse(t *testing.T) {
	key := tailcat.NewPrivateKey()
	addr := tailcat.Addr(key.Public.Addr())
	if addr == "" {
		t.Fatal("NewPrivateKey produced an empty address")
	}
	if _, err := tailcat.ParseAddr(addr); err != nil {
		t.Errorf("valid address rejected: %v", err)
	}
	for _, bad := range []tailcat.Addr{"", "garbage", "http://x", "tc", "tc="} {
		if _, err := tailcat.ParseAddr(bad); err == nil {
			t.Errorf("invalid address %q accepted", bad)
		}
	}
}

// TestEmbedRegion confirms the DERP region trim keeps two relay nodes for
// redundancy, strips non-essential per-node fields, and does NOT mutate the
// source region (Start/resolveRegion run it over persisted keys).
func TestEmbedRegion(t *testing.T) {
	reg := &tailcfg.DERPRegion{
		RegionID:   7,
		RegionName: "Seattle",
		Nodes:      make([]*tailcfg.DERPNode, 5),
	}
	for i := range reg.Nodes {
		reg.Nodes[i] = &tailcfg.DERPNode{
			Name:     "n" + string(rune('0'+i)),
			RegionID: 7,
			HostName: "relay" + string(rune('0'+i)) + ".example",
			IPv6:     "2001:db8::1",
			STUNPort: 3478,
			DERPPort: 443,
			CanPort80: true,
		}
	}

	trimmed := embedRegion(reg)

	if len(reg.Nodes) != 5 {
		t.Errorf("embedRegion mutated the source region (len %d, want 5)", len(reg.Nodes))
	}
	if len(trimmed.Nodes) != 2 {
		t.Fatalf("trimmed to %d nodes, want 2", len(trimmed.Nodes))
	}
	for i, n := range trimmed.Nodes {
		if n.IPv6 != "" {
			t.Errorf("node %d still has IPv6 %q", i, n.IPv6)
		}
		if n.CanPort80 {
			t.Errorf("node %d still allows port 80", i)
		}
		if n.RegionID != 0 {
			t.Errorf("node %d still carries RegionID %d", i, n.RegionID)
		}
		if n.HostName == "" {
			t.Errorf("node %d lost HostName", i)
		}
		if n.DERPPort == 0 {
			t.Errorf("node %d lost DERPPort", i)
		}
	}
	if trimmed.RegionID != 7 || trimmed.RegionName != "Seattle" {
		t.Errorf("region identity lost: %+v", trimmed)
	}
}