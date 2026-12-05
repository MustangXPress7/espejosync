package server

import (
	"testing"
	"time"

	"espejosync/internal/db"
)

// TestClientForDirectFirstLazilyTunnels pins the self-healing routing
// decision in clientFor: a remote project whose ServerURL is a LAN/loopback IP
// is dialed DIRECT first (fast LAN path) and only falls back to the tailcat
// tunnel when the direct dial stops responding. Building the transport must
// NOT create the tailcat client (lazy fallback) so co-located LAN syncs never
// pay the relay round-trip wave; hostname ServerURLs with a tc address tunnel
// eagerly (the public URL is only used to build paths there).
func TestClientForDirectFirstLazilyTunnels(t *testing.T) {
	tunnelAddr := "persisted-tunnel-addr"
	cases := []struct {
		name       string
		serverURL  string
		tailcat    string
		stream     bool
		wantTunnel bool
	}{
		{"lan ip, no tc addr", "http://192.168.1.34:9091", "", false, false},
		{"lan ip, tc addr (direct first, lazy tunnel)", "http://192.168.1.34:9091", tunnelAddr, false, false},
		{"lan ip, tc addr, stream", "http://192.168.1.34:9091", tunnelAddr, true, false},
		{"loopback ip, tc addr", "http://127.0.0.1:9091", tunnelAddr, false, false},
		{"hostname, no tc addr", "http://maquina.test.local:9091", "", false, false},
		{"hostname, tc addr", "http://maquina.test.local:9091", tunnelAddr, false, true},
		{"hostname, tc addr, stream", "http://maquina.test.local:9091", tunnelAddr, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &SyncClient{}
			rp := &db.RemoteProject{ServerURL: tc.serverURL, TailcatAddr: tc.tailcat}
			c.clientFor(rp, tc.stream)
			c.tailcatMu.Lock()
			tunneled := len(c.tailcatClients) > 0
			c.tailcatMu.Unlock()
			if tunneled != tc.wantTunnel {
				t.Fatalf("clientFor(%q, tailcat=%q, stream=%v): tunnel cache populated=%v, want %v",
					tc.serverURL, tc.tailcat, tc.stream, tunneled, tc.wantTunnel)
			}
		})
	}
}

// TestGetTailcatAddrEmbedsStableIdentity pins that the invite flow carries
// the tailcat identity whenever it exists — in ANY network mode. The identity
// is deterministic from the persisted key, so a LAN-mode invite still travels
// with the connection info that survives a network change (the collaborator
// dials direct first and falls back to the tunnel). Gating on ModeIntenet
// made LAN-era invites travel with NO tailcat info, leaving them permanently
// unreachable after the owner changed networks (the 502 join failures).
func TestGetTailcatAddrEmbedsStableIdentity(t *testing.T) {
	h := &NetworkHandler{status: NetworkStatus{Mode: ModeLAN}}
	h.tailcat = &tailcatManager{h: h, addr: "tunnel-addr"}

	if got := h.GetTailcatAddr(); got != "tunnel-addr" {
		t.Fatalf("LAN mode: GetTailcatAddr() = %q, want %q (identity survives network changes)", got, "tunnel-addr")
	}

	h.status.Mode = ModeIntenet
	if got := h.GetTailcatAddr(); got != "tunnel-addr" {
		t.Fatalf("internet mode: GetTailcatAddr() = %q, want %q", got, "tunnel-addr")
	}

	h2 := &NetworkHandler{status: NetworkStatus{Mode: ModeIntenet}}
	if got := h2.GetTailcatAddr(); got != "" {
		t.Fatalf("no tailcat manager: GetTailcatAddr() = %q, want empty", got)
	}
}

// TestClientForDirectFallbackEngagesTailcat proves the rescue path actually
// fires: a ServerURL whose LAN IP stopped responding (unroutable TEST-NET
// address) must engage the tailcat fallback after the short direct probe —
// the same connection survives a network change instead of dying with a
// ~21s Windows connect timeout.
func TestClientForDirectFallbackEngagesTailcat(t *testing.T) {
	c := &SyncClient{HTTPTimeout: 4 * time.Second}
	rp := &db.RemoteProject{ServerURL: "http://203.0.113.5:9091", TailcatAddr: "persisted-tunnel-addr", TailcatPort: 9091}

	done := make(chan error, 1)
	go func() {
		_, err := c.clientFor(rp, false).Get("http://203.0.113.5:9091/api/project/join?token=x")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("esperaba error de dial (direct inalcanzable + tailcat falso)")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("el dial híbrido no terminó a tiempo: el fallback no debe colgar el sync")
	}

	c.tailcatMu.Lock()
	engaged := len(c.tailcatClients) > 0
	c.tailcatMu.Unlock()
	if !engaged {
		t.Error("el fallback tailcat no se activó tras el fallo del dial directo")
	}
}