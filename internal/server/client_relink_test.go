package server

// Timing and observability contract for the DID -> LAN self-heal (ebc36ed):
// the fresh DID-resolved address must be attempted promptly, a successful LAN
// dial must short-circuit the tunnel, and a genuinely failing fallback must be
// reported once with a message that cannot be confused with "LAN healed".

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"espejosync/internal/db"

	"github.com/tailscale/tailcat"
)

func capturedLogMessages(c *logCapture) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.records))
	for _, r := range c.records {
		out = append(out, r.Message)
	}
	return out
}

// relinkTestClient builds a SyncClient with a DID-resolved LAN address and
// injectable LAN/tunnel dials. Events carry the dial target in order; a stale
// address blocks until the shared probe deadline so the test proves the fresh
// address is not waited out by a full directProbeTimeout.
func relinkTestClient(t *testing.T, staleAddr, freshAddr string) (*SyncClient, *db.RemoteProject, *[]string, *sync.Mutex, *int) {
	t.Helper()
	database := newTestDB(t)
	t.Cleanup(func() { database.Close() })
	const projectID int64 = 4321
	did := "did:ed25519:relink-owner"
	if err := database.SetHostedProjectOwnerDID(projectID, did); err != nil {
		t.Fatal(err)
	}
	_, portText, err := net.SplitHostPort(freshAddr)
	if err != nil {
		t.Fatal(err)
	}
	discovery := NewDiscoveryManager(9595)
	discovery.peers["fresh-relink-owner"] = &DiscoveredPeer{
		DID: did, IP: "127.0.0.1", Port: mustAtoi(t, portText), LastSeen: time.Now(),
	}
	c := &SyncClient{Database: database, Discovery: discovery, HTTPTimeout: 4 * time.Second}
	events := &[]string{}
	mu := &sync.Mutex{}
	tunnelCalls := 0
	record := func(event string) {
		mu.Lock()
		*events = append(*events, event)
		mu.Unlock()
	}
	c.directDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		record("dial:" + addr)
		if addr == freshAddr {
			conn, _ := net.Pipe()
			return conn, nil
		}
		// Unreachable stale LAN: hold the dial until the probe deadline.
		<-ctx.Done()
		return nil, ctx.Err()
	}
	c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
		record("tunnel")
		tunnelCalls++
		conn, _ := net.Pipe()
		return conn, nil
	}
	rp := &db.RemoteProject{
		ProjectID:   projectID,
		ServerURL:   "http://" + staleAddr,
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	return c, rp, events, mu, &tunnelCalls
}

func mustAtoi(t *testing.T, text string) int {
	t.Helper()
	value, err := strconv.Atoi(text)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestClientForTriesDIDAddressBeforeTunnelWithoutFullProbe(t *testing.T) {
	staleAddr := "192.0.2.1:9091"  // TEST-NET-1: never answers
	freshAddr := "127.0.0.1:19091" // DID-resolved, injected via directDial
	c, rp, events, mu, tunnelCalls := relinkTestClient(t, staleAddr, freshAddr)

	start := time.Now()
	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	conn, err := transport.DialContext(context.Background(), "tcp", staleAddr)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("DID-resolved dial failed: %v", err)
	}
	conn.Close()

	// Both addresses are raced in the same probe; goroutine scheduling decides
	// which starts first, but the DID one must be attempted at all (the old
	// sequential path only reached it after the stale probe timed out). The
	// loser may still be in flight when the winner returns, so wait briefly for
	// its record instead of reading a racy snapshot.
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		order := append([]string(nil), *events...)
		mu.Unlock()
		started := map[string]bool{}
		for _, event := range order {
			started[event] = true
		}
		if started["dial:"+staleAddr] && started["dial:"+freshAddr] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("dial events = %v, want both the stale and DID-resolved addresses", order)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if *tunnelCalls != 0 {
		t.Fatalf("tunnel dialed %d times even though the DID-resolved LAN worked", *tunnelCalls)
	}
	// The stale probe would have held the old sequential path for 2.5s. Racing
	// the fresh address makes the relink immediate.
	if elapsed >= directProbeTimeout {
		t.Errorf("LAN heal took %v, want less than the %v direct probe", elapsed, directProbeTimeout)
	}
}

func TestClientForLANHealedDoesNotLogTunnelFailure(t *testing.T) {
	capLog := installLogCapture(t)
	staleAddr := "192.0.2.1:9091"
	freshAddr := "127.0.0.1:19092"
	c, rp, _, _, tunnelCalls := relinkTestClient(t, staleAddr, freshAddr)

	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	conn, err := transport.DialContext(context.Background(), "tcp", staleAddr)
	if err != nil {
		t.Fatalf("DID-resolved dial failed: %v", err)
	}
	conn.Close()
	if *tunnelCalls != 0 {
		t.Fatalf("tunnel dialed %d times after the LAN healed", *tunnelCalls)
	}

	msgs := capturedLogMessages(capLog)
	healed := false
	for _, msg := range msgs {
		if strings.Contains(msg, "LAN healed via DID-resolved address") {
			healed = true
		}
		if strings.Contains(strings.ToLower(msg), "tunnel fallback failed") {
			t.Errorf("spurious tunnel failure after LAN healed: %q", msg)
		}
	}
	if !healed {
		t.Errorf("no 'LAN healed' stage log in %v", msgs)
	}
	if n := capLog.atOrAbove(slog.LevelError); n != 0 {
		t.Errorf("successful LAN heal logged %d error(s): %v", n, msgs)
	}
}

func TestClientForTriesDIDBeforeTunnelWhenLANIsDead(t *testing.T) {
	staleAddr := "192.0.2.1:9091"
	freshAddr := "127.0.0.1:19093"
	c, rp, events, mu, tunnelCalls := relinkTestClient(t, staleAddr, freshAddr)
	// Both LAN addresses fail fast; only then is the tunnel genuinely needed.
	c.directDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		mu.Lock()
		*events = append(*events, "dial:"+addr)
		mu.Unlock()
		return nil, errors.New("LAN unreachable")
	}

	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	conn, err := transport.DialContext(context.Background(), "tcp", staleAddr)
	if err != nil {
		t.Fatalf("tunnel fallback failed: %v", err)
	}
	conn.Close()

	mu.Lock()
	order := append([]string(nil), *events...)
	mu.Unlock()
	if len(order) != 3 || order[2] != "tunnel" {
		t.Fatalf("dial order = %v, want both LAN addresses before the tunnel", order)
	}
	if *tunnelCalls != 1 {
		t.Fatalf("tunnel calls = %d, want 1", *tunnelCalls)
	}
}

func TestTunnelFailureIsMarkedAndLoggedOnlyWhenGenuinelyNeeded(t *testing.T) {
	capLog := installLogCapture(t)
	c := &SyncClient{HTTPTimeout: 4 * time.Second}
	rp := &db.RemoteProject{
		ServerURL:   "http://192.0.2.1:9091",
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	// No DID address: both LAN stages fail immediately, tunnel is required and
	// fails twice (cached client + fresh retry).
	c.directDial = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("LAN unreachable")
	}
	attempts := 0
	deadlines := 0
	c.tailcatDial = func(ctx context.Context, _ *tailcat.Client, _ uint16) (net.Conn, error) {
		attempts++
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= tailcatDialTimeout {
			deadlines++
		}
		return nil, errors.New("stale tunnel peer")
	}

	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	_, err := transport.DialContext(context.Background(), "tcp", "192.0.2.1:9091")
	if err == nil {
		t.Fatal("expected a tunnel failure")
	}
	if !errors.Is(err, errTunnelExhausted) {
		t.Errorf("dial error = %v, want errTunnelExhausted so callers skip a second tunnel retry", err)
	}
	if attempts != 2 || deadlines != 2 {
		t.Errorf("tunnel attempts/deadlines = %d/%d, want 2/2", attempts, deadlines)
	}

	msgs := capturedLogMessages(capLog)
	failed := false
	for _, msg := range msgs {
		if strings.Contains(msg, "tunnel fallback failed (LAN unavailable)") {
			failed = true
		}
		if strings.Contains(strings.ToLower(msg), "lan healed") {
			t.Errorf("LAN should not be reported as healed: %q", msg)
		}
	}
	if !failed {
		t.Errorf("missing honest tunnel failure log in %v", msgs)
	}
}

func TestHTTPClientPreservesTunnelExhaustedMarker(t *testing.T) {
	installLogCapture(t) // keep the honest Error log out of the test output
	c := &SyncClient{HTTPTimeout: 2 * time.Second}
	rp := &db.RemoteProject{
		ServerURL:   "http://192.0.2.1:9091",
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	c.directDial = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("LAN unreachable")
	}
	c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
		return nil, errors.New("stale tunnel peer")
	}
	_, err := c.clientFor(rp, false).Get(rp.ServerURL + "/api/health")
	if err == nil {
		t.Fatal("expected a dial failure")
	}
	if !errors.Is(err, errTunnelExhausted) {
		t.Errorf("HTTP client error = %v, want it to preserve errTunnelExhausted through url.Error", err)
	}
}

func TestIsDialFailureDoesNotTreatHTTPErrorAsTransport(t *testing.T) {
	if !isDialFailure(&net.OpError{Op: "dial", Err: errors.New("refused")}) {
		t.Error("a net dial error should justify a tunnel retry")
	}
	if !isDialFailure(errTunnelExhausted) {
		t.Error("the exhausted-tunnel sentinel is a dial failure")
	}
	if isDialFailure(errors.New("pull rejected (500): server error")) {
		t.Error("an HTTP application error must not trigger a tunnel retry")
	}
	if isDialFailure(nil) {
		t.Error("nil is not a dial failure")
	}
}
