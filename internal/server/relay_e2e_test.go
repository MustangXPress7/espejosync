package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// waitRelayListening polls until the relay process reports Running and the
// bind address accepts TCP connections. PID alone is not enough: markRelayRunning
// runs at spawn, before frps actually binds.
func waitRelayListening(t *testing.T, h *NetworkHandler, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := h.GetStatus().Relay
		if st.Running && st.PID != 0 {
			conn, err := net.Dial("tcp", net.JoinHostPort(st.BindAddr, strconv.Itoa(st.BindPort)))
			if err == nil {
				conn.Close()
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("relay never started listening")
}

// enableRelay drives POST /api/network?action=relay (the REAL launch path: the
// embedded frps is extracted, config verified and the process spawned on
// loopback) and waits until it accepts connections on its bind port — frpc's
// loginFailExit default kills the client after one refused attempt.
func enableRelay(t *testing.T, h *NetworkHandler, cfg map[string]interface{}) {
	t.Helper()
	body, _ := json.Marshal(cfg)
	req := httptest.NewRequest("POST", "/api/network?action=relay", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable relay: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	waitRelayListening(t, h, 8*time.Second)
}

// stopRelay stops a real relay via the handler and waits for the process to
// die and monitorRelay to finish its cleanup.
func stopRelay(t *testing.T, h *NetworkHandler) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/network?action=relay_stop", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("relay_stop: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st := h.GetStatus(); !st.Relay.Running {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("relay process did not stop")
}

// TestEnableRelayServesFRPClientEndToEnd is the counterpart of
// TestEnableFRPEndToEnd for the relay role: the app runs the server (frps
// managed by /api/network?action=relay on loopback) and a second instance's
// frpc (driven by /api/network?action=frp) registers against it and tunnels an
// origin reachable through the relay's vhost port with the derived subdomain.
func TestEnableRelayServesFRPClientEndToEnd(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("relay E2E runs the embedded Windows frps binary")
	}
	relayDB, relayHandler := newTestDBLinked(t)
	defer relayDB.Close()

	originPort, want := startOrigin(t)

	// Act 1: this app becomes the relay. Loopback bind proves the whole
	// management path (extract → verify → start) with a real process.
	enableRelay(t, relayHandler, map[string]interface{}{
		"relay_token":           "relay-e2e-token",
		"relay_subdomain_host":  "test.local",
		"relay_bind_addr":       "127.0.0.1",
		"relay_bind_port":       freeTCPPort(t),
		"relay_vhost_http_port": freeTCPPort(t),
	})
	relaySt := relayHandler.GetStatus().Relay
	if !relaySt.Running || relaySt.PID == 0 {
		t.Fatalf("relay should be running with a pid: %+v", relaySt)
	}

	// Act 2: a collaborator instance tunnels an origin through this relay.
	clientDB, clientHandler := newTestDBLinked(t)
	defer clientDB.Close()
	fakeFRPS := &testFRPS{
		port:      relaySt.BindPort,
		vhostPort: relaySt.VhostHTTPPort,
		token:     "relay-e2e-token",
		host:      "test.local",
	}
	enableFRP(t, clientHandler, clientDB, fakeFRPS, originPort)

	instanceID, err := clientDB.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}

	// Act 3: route through the relay (real frps): derived subdomain → origin,
	// proving cross-instance tunneling with the embedded server.
	waitFRPRoute(t, relaySt.VhostHTTPPort, deriveFRPSubdomain(instanceID, 0)+".test.local", want)

	// Act 4: tear down the client tunnel first (its retry loop would otherwise
	// keep stdout pipes open after this test exits), then the relay itself.
	stopTunnel(t, clientHandler)
	stopRelay(t, relayHandler)
	if v, _ := relayDB.GetSetting("relay_enabled"); v != "0" {
		t.Errorf("relay_enabled after stop = %q, want 0", v)
	}
}

// crashRelay kills the relay process directly (a crash, NOT a clean /api stop)
// so the persisted relay_enabled=1 survives and AutoEnableRelay must resume it.
// It then waits until the bind port has no listener: a rebind in the same
// millisecond after a kill races Windows socket teardown (EADDRINUSE) — a real
// reboot closes the gap by minutes, so the test simulates the down state first.
func crashRelay(t *testing.T, h *NetworkHandler, bindAddr string, bindPort int) {
	t.Helper()
	h.mu.RLock()
	proc := h.relay
	h.mu.RUnlock()
	if proc == nil {
		t.Fatal("no relay process to crash")
	}
	proc.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := h.GetStatus()
		if !st.Relay.Running {
			// Process reaped; now confirm the port is actually free.
			conn, err := net.Dial("tcp", net.JoinHostPort(bindAddr, strconv.Itoa(bindPort)))
			if err != nil {
				return
			}
			conn.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("relay process did not die / port never freed")
}

// TestAutoEnableRelayPersistsAcrossRestart simulates a reboot: a relay started
// through the handler is fully stopped, a brand-new handler built on the SAME
// database resumes frps via AutoEnableRelay and keeps serving a fresh frpc
// tunnel with the persisted token/host.
func TestAutoEnableRelayPersistsAcrossRestart(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("relay E2E runs the embedded Windows frps binary")
	}
	d, h := newTestDBLinked(t)
	defer d.Close()

	originPort, want := startOrigin(t)
	bindPort := freeTCPPort(t)
	vhostPort := freeTCPPort(t)
	enableRelay(t, h, map[string]interface{}{
		"relay_token":           "relay-e2e-token",
		"relay_subdomain_host":  "test.local",
		"relay_bind_addr":       "127.0.0.1",
		"relay_bind_port":       bindPort,
		"relay_vhost_http_port": vhostPort,
	})
	raw, _ := d.GetSetting("relay_config")
	if raw == "" {
		t.Fatal("relay_config not persisted after start")
	}
	crashRelay(t, h, "127.0.0.1", bindPort) // process dies with relay_enabled=1

	// Simulate reboot: new handler over the same DB, no manual action.
	h2 := newTestNetworkHandler(t, d)
	if err := h2.AutoEnableRelay(); err != nil {
		t.Fatalf("AutoEnableRelay after restart: %v", err)
	}
	waitRelayListening(t, h2, 6*time.Second)
	st := h2.GetStatus().Relay
	if !st.Running || st.PID == 0 || st.BindPort != bindPort {
		t.Fatalf("relay not resumed by AutoEnableRelay: %+v", st)
	}

	// The resumed relay still serves a fresh frpc tunnel.
	clientDB, clientHandler := newTestDBLinked(t)
	defer clientDB.Close()
	fakeFRPS := &testFRPS{port: bindPort, vhostPort: vhostPort, token: "relay-e2e-token", host: "test.local"}
	enableFRP(t, clientHandler, clientDB, fakeFRPS, originPort)
	instanceID, err := clientDB.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	waitFRPRoute(t, vhostPort, deriveFRPSubdomain(instanceID, 0)+".test.local", want)

	// Stop the client tunnel before the relay so no frpc process leaks.
	stopTunnel(t, clientHandler)
	stopRelay(t, h2)
}

// startDistinctOrigin runs a minimal local HTTP server returning a body that
// differs from startOrigin's, so per-subdomain routing assertions are able to
// detect a misroute (client2's host header served by client1's origin would
// otherwise return the same "hello from origin" body and pass unnoticed).
func startDistinctOrigin(t *testing.T) (port int, body string) {
	t.Helper()
	body = "hello from origin two"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	_, portStr, ok := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
	if !ok {
		t.Fatal("unexpected origin URL")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("bad origin port %q: %v", portStr, err)
	}
	return port, body
}

// TestTwoFRPClientsEndToEnd proves the hub-and-spoke relay model with TWO
// collaborator tunnels against ONE managed relay: two frpc instances with
// distinct derived identities register against the same frps and both derived
// subdomains serve their own different origins concurrently through the
// relay's vhost port (D-19-04, D-19-00b).
func TestTwoFRPClientsEndToEnd(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("relay E2E runs the embedded Windows frps binary")
	}
	relayDB, relayHandler := newTestDBLinked(t)
	defer relayDB.Close()

	// Act 1: this app becomes the relay. Loopback bind proves the whole
	// management path (extract → verify → start) with a real process.
	enableRelay(t, relayHandler, map[string]interface{}{
		"relay_token":           "relay-e2e-token",
		"relay_subdomain_host":  "test.local",
		"relay_bind_addr":       "127.0.0.1",
		"relay_bind_port":       freeTCPPort(t),
		"relay_vhost_http_port": freeTCPPort(t),
	})
	relaySt := relayHandler.GetStatus().Relay
	if !relaySt.Running || relaySt.PID == 0 {
		t.Fatalf("relay should be running with a pid: %+v", relaySt)
	}

	// Act 2: TWO collaborator instances tunnel their own origins through
	// this relay, each with a distinct derived identity.
	fakeFRPS := &testFRPS{
		port:      relaySt.BindPort,
		vhostPort: relaySt.VhostHTTPPort,
		token:     "relay-e2e-token",
		host:      "test.local",
	}
	originPort1, want1 := startOrigin(t)
	db1, clientHandler1 := newTestDBLinked(t)
	defer db1.Close()
	enableFRP(t, clientHandler1, db1, fakeFRPS, originPort1)
	id1, err := db1.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}

	originPort2, want2 := startDistinctOrigin(t)
	db2, clientHandler2 := newTestDBLinked(t)
	defer db2.Close()
	enableFRP(t, clientHandler2, db2, fakeFRPS, originPort2)
	id2, err := db2.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	if id1 == id2 {
		t.Fatalf("client identities must be distinct for hub-and-spoke routing: %q == %q", id1, id2)
	}

	// Act 3: both derived subdomains route concurrently through the real
	// frps vhost — cross-instance tunneling with TWO clients.
	waitFRPRoute(t, relaySt.VhostHTTPPort, deriveFRPSubdomain(id1, 0)+".test.local", want1)
	waitFRPRoute(t, relaySt.VhostHTTPPort, deriveFRPSubdomain(id2, 0)+".test.local", want2)

	// Act 4: tear down the client tunnels first (their retry loops would
	// otherwise keep stdout pipes open after this test exits), then the
	// relay itself.
	stopTunnel(t, clientHandler1)
	stopTunnel(t, clientHandler2)
	stopRelay(t, relayHandler)
	if v, _ := relayDB.GetSetting("relay_enabled"); v != "0" {
		t.Errorf("relay_enabled after stop = %q, want 0", v)
	}
}

// TestAutoResumeServesTwoClientsAfterReboot simulates a reboot while the relay
// intent is persisted (D-19-00): after crashRelay kills frps with
// relay_enabled=1, a brand-new handler built on the SAME database resumes frps
// via AutoEnableRelay and keeps serving TWO fresh frpc tunnels with distinct
// derived identities, both routed through the resumed relay's vhost port.
func TestAutoResumeServesTwoClientsAfterReboot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("relay E2E runs the embedded Windows frps binary")
	}
	d, h := newTestDBLinked(t)
	defer d.Close()

	originPort1, want1 := startOrigin(t)
	originPort2, want2 := startDistinctOrigin(t)
	bindPort := freeTCPPort(t)
	vhostPort := freeTCPPort(t)
	enableRelay(t, h, map[string]interface{}{
		"relay_token":           "relay-e2e-token",
		"relay_subdomain_host":  "test.local",
		"relay_bind_addr":       "127.0.0.1",
		"relay_bind_port":       bindPort,
		"relay_vhost_http_port": vhostPort,
	})
	raw, _ := d.GetSetting("relay_config")
	if raw == "" {
		t.Fatal("relay_config not persisted after start")
	}
	crashRelay(t, h, "127.0.0.1", bindPort) // process dies with relay_enabled=1

	// Simulate reboot: new handler over the same DB, no manual action.
	h2 := newTestNetworkHandler(t, d)
	if err := h2.AutoEnableRelay(); err != nil {
		t.Fatalf("AutoEnableRelay after restart: %v", err)
	}
	waitRelayListening(t, h2, 6*time.Second)
	st := h2.GetStatus().Relay
	if !st.Running || st.PID == 0 || st.BindPort != bindPort {
		t.Fatalf("relay not resumed by AutoEnableRelay: %+v", st)
	}

	// The resumed relay serves TWO fresh frpc tunnels that did NOT survive
	// the crash: they re-register with distinct derived identities.
	fakeFRPS := &testFRPS{port: bindPort, vhostPort: vhostPort, token: "relay-e2e-token", host: "test.local"}
	db1, h3 := newTestDBLinked(t)
	defer db1.Close()
	enableFRP(t, h3, db1, fakeFRPS, originPort1)
	id1, err := db1.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	db2, h4 := newTestDBLinked(t)
	defer db2.Close()
	enableFRP(t, h4, db2, fakeFRPS, originPort2)
	id2, err := db2.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	if id1 == id2 {
		t.Fatalf("client identities must be distinct: %q == %q", id1, id2)
	}
	waitFRPRoute(t, vhostPort, deriveFRPSubdomain(id1, 0)+".test.local", want1)
	waitFRPRoute(t, vhostPort, deriveFRPSubdomain(id2, 0)+".test.local", want2)

	// Stop the client tunnels before the relay so no frpc process leaks.
	stopTunnel(t, h3)
	stopTunnel(t, h4)
	stopRelay(t, h2)
	if v, _ := d.GetSetting("relay_enabled"); v != "0" {
		t.Errorf("relay_enabled after stop = %q, want 0", v)
	}
}