package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/frps"
)

// testFRPS runs a real frps from the embedded binary on loopback with a
// throwaway subdomain host, so proxy registration and vhost routing can be
// exercised end-to-end without DNS or a public server.
type testFRPS struct {
	cmd       *exec.Cmd
	port      int
	vhostPort int
	token     string
	host      string
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func startTestFRPS(t *testing.T) *testFRPS {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("frps/frpc test harness runs the embedded Windows binaries")
	}
	bin, err := frps.Extract()
	if err != nil {
		t.Fatal(err)
	}
	cfgDir := t.TempDir()
	port := freeTCPPort(t)
	vhost := freeTCPPort(t)
	s := &testFRPS{
		port:      port,
		vhostPort: vhost,
		token:     "test-token",
		host:      "test.local",
	}
	toml := fmt.Sprintf(`bindAddr = "127.0.0.1"
bindPort = %d
auth.method = "token"
auth.token = %q
subDomainHost = %q
vhostHTTPPort = %d
webServer.addr = "127.0.0.1"
webServer.port = %d
log.to = %q
log.level = "warn"
`, port, s.token, s.host, vhost, freeTCPPort(t), filepath.Join(cfgDir, "frps.log"))
	cfgPath := filepath.Join(cfgDir, "frps.toml")
	if err := os.WriteFile(cfgPath, []byte(toml), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-c", cfgPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.cmd = cmd
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})

	// Wait for frps to accept on its bind port before any frpc connects.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			conn.Close()
			return s
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("frps did not start listening")
	return nil
}

// startOrigin runs a minimal local HTTP server that frpc tunnels to.
func startOrigin(t *testing.T) (port int, body string) {
	t.Helper()
	body = "hello from origin"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, body)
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

// waitFRPRoute polls the frps vhost port with the given Host header until the
// origin responds or the deadline expires. This exercises real proxy
// registration + virtual-host routing through frps.
func waitFRPRoute(t *testing.T, vhostPort int, hostHeader, wantBody string) {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d/_ping", vhostPort)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = hostHeader
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.Contains(string(b), wantBody) {
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("frp route %s never reached the origin (want body %q)", hostHeader, wantBody)
}

// enableFRP drives POST /api/network?action=frp against a real frps.
func enableFRP(t *testing.T, h *NetworkHandler, d *db.Database, s *testFRPS, originPort int) {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"frp_server_addr":   "127.0.0.1",
		"frp_server_port":   s.port,
		"frp_token":         s.token,
		"frp_subdomain_host": s.host,
		"frp_vhost_port":    s.vhostPort,
		"frp_local_port":    originPort,
	})
	req := httptest.NewRequest("POST", "/api/network?action=frp", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable frp: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid enable response: %v", err)
	}
	_ = resp
}

// stopTunnel kills the running frpc and waits briefly for monitorTunnel to
// finish its cleanup before the test returns (avoids writing to a closed DB).
func stopTunnel(t *testing.T, h *NetworkHandler) {
	t.Helper()
	h.mu.RLock()
	proc := h.tunnel
	h.mu.RUnlock()
	if proc != nil {
		proc.Kill()
	}
	time.Sleep(300 * time.Millisecond)
}

func newTestDBLinked(t *testing.T) (*db.Database, *NetworkHandler) {
	d := newTestDB(t)
	h := newTestNetworkHandler(t, d)
	return d, h
}

func TestEnableFRPEndToEnd(t *testing.T) {
	d, h := newTestDBLinked(t)
	defer d.Close()
	s := startTestFRPS(t)

	originPort, want := startOrigin(t)
	enableFRP(t, h, d, s, originPort)

	instanceID, err := d.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	sub := deriveFRPSubdomain(instanceID, 0)
	// Real routing through frps: reset Host to the derived subdomain host.
	waitFRPRoute(t, s.vhostPort, sub+"."+s.host, want)

	// Deterministic URL is reported and stable.
	status := h.GetStatus()
	wantURL := buildTunnelURL(sub, s.host, s.vhostPort)
	if status.TunnelURL != wantURL {
		t.Errorf("TunnelURL = %q, want %q", status.TunnelURL, wantURL)
	}
	if status.Mode != ModeIntenet {
		t.Errorf("mode = %q, want internet", status.Mode)
	}
	if status.TunnelPID == 0 {
		t.Error("expected a running frpc process")
	}

	// Persistence: the settings survive for rotation and restarts.
	val, _ := d.GetSetting("frp_subdomain_host")
	if val != s.host {
		t.Errorf("frp_subdomain_host = %q, want %q", val, s.host)
	}
	gen := getFRPGeneration(d)
	if gen != 0 {
		t.Errorf("frp_identity_generation = %d, want 0", gen)
	}
	stopTunnel(t, h)
}

func TestRotateIdentityLiveTunnel(t *testing.T) {
	d, h := newTestDBLinked(t)
	defer d.Close()
	s := startTestFRPS(t)

	originPort, want := startOrigin(t)
	enableFRP(t, h, d, s, originPort)
	instanceID, err := d.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	sub0 := deriveFRPSubdomain(instanceID, 0)
	waitFRPRoute(t, s.vhostPort, sub0+"."+s.host, want)

	req := httptest.NewRequest("POST", "/api/network?action=rotate_identity", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate: want 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Generation bumped and the new subdomain (gen suffix) serves the origin.
	gen := getFRPGeneration(d)
	if gen != 1 {
		t.Fatalf("frp_identity_generation = %d, want 1", gen)
	}
	sub1 := deriveFRPSubdomain(instanceID, 1)
	waitFRPRoute(t, s.vhostPort, sub1+"."+s.host, want)

	status := h.GetStatus()
	wantURL := buildTunnelURL(sub1, s.host, s.vhostPort)
	if status.TunnelURL != wantURL {
		t.Errorf("TunnelURL after rotate = %q, want %q", status.TunnelURL, wantURL)
	}
	stopTunnel(t, h)
}

// TestEnableFRPVerifyGateNoSpawn drives the fail-fast gate in startFRPTunnel
// with a real frpc binary: a config the binary rejects must answer 500 and
// must NOT start the tunnel process.
func TestEnableFRPVerifyGateNoSpawn(t *testing.T) {
	d, h := newTestDBLinked(t)
	defer d.Close()
	s := startTestFRPS(t)

	// localPort = -1 survives handler validation (only 0 is defaulted) and is
	// rejected by `frpc verify` → 500, no process spawn.
	body, _ := json.Marshal(map[string]interface{}{
		"frp_server_addr":    "127.0.0.1",
		"frp_server_port":    s.port,
		"frp_token":          s.token,
		"frp_subdomain_host": s.host,
		"frp_vhost_port":     s.vhostPort,
		"frp_local_port":     -1,
	})
	req := httptest.NewRequest("POST", "/api/network?action=frp", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 from verify gate, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "config FRP inv") {
		t.Errorf("response should describe the invalid config: %s", rec.Body.String())
	}
	h.mu.RLock()
	noTunnel := h.tunnel == nil
	pid := h.status.TunnelPID
	h.mu.RUnlock()
	if !noTunnel {
		t.Error("verify gate must not leave a running tunnel process")
	}
	if pid != 0 {
		t.Errorf("status TunnelPID = %d, want 0 (no spawn)", pid)
	}
}

// TestMonitorTunnelEpochGuardLive observes the rotation race with real frpc
// processes against a live frps: when the old process dies, its monitorTunnel
// goroutine must NOT reset the state that now belongs to the rotated tunnel.
func TestMonitorTunnelEpochGuardLive(t *testing.T) {
	d, h := newTestDBLinked(t)
	defer d.Close()
	s := startTestFRPS(t)

	originPort, want := startOrigin(t)
	enableFRP(t, h, d, s, originPort)
	instanceID, err := d.GetOrCreateInstanceID()
	if err != nil {
		t.Fatal(err)
	}
	sub0 := deriveFRPSubdomain(instanceID, 0)
	waitFRPRoute(t, s.vhostPort, sub0+"."+s.host, want)

	// Rotate: kills the old process and starts a new one. The old monitorTunnel
	// goroutine fires on the old process exit; without the epoch guard it would
	// reset mode/URL to LAN. With a live frps the old proxy must disappear and
	// the state must keep pointing at the new gen tunnel.
	req := httptest.NewRequest("POST", "/api/network?action=rotate_identity", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	sub1 := deriveFRPSubdomain(instanceID, 1)
	waitFRPRoute(t, s.vhostPort, sub1+"."+s.host, want)

	// Give the old monitor goroutine time to observe the old process exit.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := h.GetStatus()
		if st.Mode != ModeIntenet || st.TunnelURL != buildTunnelURL(sub1, s.host, s.vhostPort) {
			t.Fatalf("epoch guard failed: state reset to %+v after old process death", st)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stopTunnel(t, h)
}