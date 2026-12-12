package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"

	"github.com/tailscale/tailcat"
)

// TestClientForUsesDIDResolvedAddressBeforeTunnel pins the stale-DHCP rescue:
// after a direct dial to the stored (dead) LAN address fails, the DID-resolved
// fresh address is tried BEFORE the tunnel. The test uses a real listener so
// the dial is exercised through the actual transport created by clientFor.
func TestClientForUsesDIDResolvedAddressBeforeTunnel(t *testing.T) {
	database := newTestDB(t)
	t.Cleanup(func() { database.Close() })
	const projectID int64 = 42
	did := "did:ed25519:owner-selfheal"
	if err := database.SetHostedProjectOwnerDID(projectID, did); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	discovery := NewDiscoveryManager(9595)
	discovery.peers["fresh-owner"] = &DiscoveredPeer{
		DID:      did,
		IP:       "127.0.0.1",
		Port:     port,
		LastSeen: time.Now(),
	}

	c := &SyncClient{Database: database, Discovery: discovery, HTTPTimeout: 4 * time.Second}
	tunnelCalls := 0
	c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
		tunnelCalls++
		return nil, errors.New("tunnel must not be dialed when the fresh LAN address works")
	}
	rp := &db.RemoteProject{
		ProjectID:   projectID,
		ServerURL:   "http://127.0.0.1:1", // stale address: connection refused
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	conn, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("dial through DID-resolved address failed: %v", err)
	}
	defer conn.Close()

	select {
	case peerConn := <-accepted:
		defer peerConn.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("the DID-resolved address never received a connection")
	}
	if tunnelCalls != 0 {
		t.Fatalf("tunnel dialed %d times before the fresh LAN address succeeded", tunnelCalls)
	}
}

// TestClientForTailcatFailureEvictsAndRetriesFreshClient pins the second root
// cause: a cached tailcat client with upDone=true reuses a stale peer. A failed
// tunnel dial must evict it and retry once with a freshly built client, with
// both attempts bounded by their own deadline.
func TestClientForTailcatFailureEvictsAndRetriesFreshClient(t *testing.T) {
	c := &SyncClient{HTTPTimeout: 4 * time.Second}
	rp := &db.RemoteProject{
		ServerURL:   "http://127.0.0.1:1", // stale address: connection refused
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	cached := c.tailcatClientFor(rp.TailcatAddr)

	var attempts []*tailcat.Client
	deadlines := 0
	var peerConns []net.Conn
	c.tailcatDial = func(ctx context.Context, client *tailcat.Client, _ uint16) (net.Conn, error) {
		attempts = append(attempts, client)
		if _, ok := ctx.Deadline(); ok {
			deadlines++
		}
		if len(attempts) == 1 {
			return nil, errors.New("stale tailcat peer")
		}
		clientConn, peerConn := net.Pipe()
		peerConns = append(peerConns, peerConn)
		return clientConn, nil
	}
	defer func() {
		for _, peerConn := range peerConns {
			peerConn.Close()
		}
	}()

	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	conn, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("tunnel retry failed: %v", err)
	}
	defer conn.Close()

	if len(attempts) != 2 {
		t.Fatalf("tunnel attempts = %d, want 2 (stale client + fresh retry)", len(attempts))
	}
	if attempts[0] != cached {
		t.Fatal("first tunnel attempt did not use the cached client")
	}
	if attempts[1] == attempts[0] {
		t.Fatal("retry reused the stale client instead of building a fresh one")
	}
	if deadlines != 2 {
		t.Fatalf("bounded tunnel attempts = %d, want 2", deadlines)
	}
	c.tailcatMu.Lock()
	current := c.tailcatClients[rp.TailcatAddr]
	c.tailcatMu.Unlock()
	if current != attempts[1] {
		t.Fatal("fresh client was not cached for later requests")
	}
}

// TestClientForNilDiscoveryIsSafe pins the existing callers that construct a
// SyncClient without discovery: routing must keep working unchanged.
func TestClientForNilDiscoveryIsSafe(t *testing.T) {
	c := &SyncClient{}
	rp := &db.RemoteProject{ServerURL: "http://127.0.0.1:1", TailcatAddr: "tunnel-addr"}
	transport := c.clientFor(rp, false).Transport.(*http.Transport)
	if transport.DialContext == nil {
		t.Fatal("clientFor produced a transport without a dialer")
	}
}

// TestClientForTailcatTimeoutEvictsAndRetriesFreshClientOnce pins the
// confirmed 24.9 contract (D-24.9-03): a deadline/timeout on the cached tunnel
// client evicts it and retries once with a fresh client in the SAME dial;
// errTunnelExhausted is returned only when that fresh retry also genuinely
// fails. Supersedes the D-23.18-16-02 single-attempt reading.
func TestClientForTailcatTimeoutEvictsAndRetriesFreshClientOnce(t *testing.T) {
	c := &SyncClient{HTTPTimeout: 4 * time.Second}
	rp := &db.RemoteProject{
		ServerURL:   "http://127.0.0.1:1", // stale address: connection refused
		TailcatAddr: "tunnel-addr",
		TailcatPort: 9091,
	}
	cached := c.tailcatClientFor(rp.TailcatAddr)

	var attempts []*tailcat.Client
	var peerConns []net.Conn
	c.tailcatDial = func(_ context.Context, client *tailcat.Client, _ uint16) (net.Conn, error) {
		attempts = append(attempts, client)
		if len(attempts) == 1 {
			return nil, context.DeadlineExceeded
		}
		clientConn, peerConn := net.Pipe()
		peerConns = append(peerConns, peerConn)
		return clientConn, nil
	}
	defer func() {
		for _, peerConn := range peerConns {
			peerConn.Close()
		}
	}()

	transport := c.clientFor(rp, false).Transport.(*http.Transport)

	// First dial: transient tunnel timeout on the cached client -> evict +
	// one fresh retry -> success, no error and no tunnel exhaustion.
	conn, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("first dial after evict+retry failed: %v", err)
	}
	conn.Close()
	if len(attempts) != 2 {
		t.Fatalf("attempts after timeout = %d, want 2 (cached timeout + fresh retry)", len(attempts))
	}
	if attempts[0] != cached {
		t.Fatal("first attempt did not use the cached client")
	}

	// The poisoned cached client must be evicted so later requests reuse the recovered tunnel.
	c.tailcatMu.Lock()
	current := c.tailcatClients[rp.TailcatAddr]
	c.tailcatMu.Unlock()
	if current == cached {
		t.Fatal("timeout did not evict the poisoned cached tailcat client")
	}
	if attempts[1] != current {
		t.Fatal("fresh retry did not use the freshly evicted client")
	}

	// Second dial (new request): the fresh cached client recovers on the first attempt.
	conn, err = transport.DialContext(context.Background(), "tcp", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("second dial after timeout recovery failed: %v", err)
	}
	defer conn.Close()

	if len(attempts) != 3 {
		t.Fatalf("attempts after recovery = %d, want 3 (two from first dial + one cached reuse)", len(attempts))
	}
	if attempts[2] != current {
		t.Fatal("second dial did not reuse the fresh cached client")
	}
}
