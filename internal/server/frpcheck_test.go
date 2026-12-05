package server

// FRP port check tests (plan 18-01, D-18-01/02/03/04): splitFRPHostPort
// parsing, IPv6 literals, the validate_hostname E2E save gate and the frozen
// check constants. Dial tests use ONLY local listeners (127.0.0.1 / [::1]) —
// never external hosts (18-RESEARCH Pitfall 2).

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFRPCheckSplitHost(t *testing.T) {
	testCases := []struct {
		addr     string
		wantHost string
		wantPort int
	}{
		{"frp.example.com:7000", "frp.example.com", 7000},
		{"frp.example.com", "frp.example.com", 7000}, // bare hostname -> default port
		{"[::1]:7000", "::1", 7000},                  // bracketed IPv6 literal
		{"2001:db8::1", "2001:db8::1", 7000},         // unbracketed IPv6 literal -> default port
		{"frp.example.com:8080", "frp.example.com", 8080},
	}

	for _, tc := range testCases {
		host, port := splitFRPHostPort(tc.addr)
		if host != tc.wantHost || port != tc.wantPort {
			t.Errorf("splitFRPHostPort(%q) = (%q, %d), want (%q, %d)", tc.addr, host, port, tc.wantHost, tc.wantPort)
		}
	}
}

func TestFRPCheckIPv6(t *testing.T) {
	ln, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("IPv6 loopback not available")
	}
	defer ln.Close()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	res := h.frpPortCheck(ln.Addr().String(), true) // force: ignore any cache
	if !res.Ok {
		t.Errorf("frpPortCheck(%q) = Ok:%v, want Ok:true (err: %q)", ln.Addr().String(), res.Ok, res.ErrMsg)
	}
}

func TestFRPValidateHostnameE2E(t *testing.T) {
	// Goes through ServeHTTP exactly like TestHandleValidateHostname_Endpoint.
	// The response is decoded into a local mirror (readiness_test.go pattern)
	// so the RED scaffold only touches new files.
	probe := func(t *testing.T, frpServerAddr string) (int, *bool, string) {
		t.Helper()
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		if err := d.SetSetting("frp_server_addr", frpServerAddr); err != nil {
			t.Fatalf("seed frp_server_addr: %v", err)
		}
		req := httptest.NewRequest("GET", "/validate_hostname?host=test.local&provider=frp", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		var resp struct {
			FRPPortAccessible *bool  `json:"frp_port_accessible"`
			FRPPortError      string `json:"frp_port_error"`
		}
		if w.Code == http.StatusOK {
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v (body: %s)", err, w.Body.String())
			}
		}
		return w.Code, resp.FRPPortAccessible, resp.FRPPortError
	}

	t.Run("open port", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()

		code, accessible, portErr := probe(t, ln.Addr().String())
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		if accessible == nil {
			t.Fatalf("frp_port_accessible not set for provider=frp")
		}
		if !*accessible {
			t.Errorf("frp_port_accessible = false, want true")
		}
		if portErr != "" {
			t.Errorf("frp_port_error = %q, want empty", portErr)
		}
	})

	t.Run("closed port", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closedAddr := ln.Addr().String()
		ln.Close() // closed before the probe -> ECONNREFUSED

		code, accessible, portErr := probe(t, closedAddr)
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		if accessible == nil {
			t.Fatalf("frp_port_accessible not set for provider=frp")
		}
		if *accessible {
			t.Errorf("frp_port_accessible = true, want false")
		}
		// A locally closed port maps to the refused class, which carries the
		// "port forwarding" wording but NO "firewall" wording (locked timeout
		// message is pinned by TestClassifyFRPDialError, Task 2 Test F).
		if !strings.Contains(portErr, "7000") || !strings.Contains(portErr, "port forwarding") {
			t.Errorf("frp_port_error = %q, want refused-class message containing '7000' and 'port forwarding'", portErr)
		}
	})
}

func TestFRPCheckConstants(t *testing.T) {
	if frpCheckTimeout != 3*time.Second {
		t.Errorf("frpCheckTimeout = %v, want 3s", frpCheckTimeout)
	}
	if frpCheckRetries != 1 {
		t.Errorf("frpCheckRetries = %d, want 1", frpCheckRetries)
	}
	if frpCheckCacheTTL != 5*time.Minute {
		t.Errorf("frpCheckCacheTTL = %v, want 5m", frpCheckCacheTTL)
	}
	if frpCheckPort != 7000 {
		t.Errorf("frpCheckPort = %d, want 7000", frpCheckPort)
	}
}

// countingDial wraps net.DialTimeout and counts calls, restoring the package
// seam on test end. Tests swapping frpTestDial must go through here.
func countingDial(t *testing.T, counter *int) func() {
	t.Helper()
	orig := frpTestDial
	frpTestDial = func(network, addr string, timeout time.Duration) (net.Conn, error) {
		*counter++
		return net.DialTimeout(network, addr, timeout)
	}
	t.Cleanup(func() { frpTestDial = orig })
	return func() {}
}

func TestFRPCheckTimeoutAndRetry(t *testing.T) {
	// A closed local port: refused-class error and the retry loop dials
	// exactly frpCheckRetries+1 times (2 attempts, D-18-02).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	ln.Close()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	dials := 0
	countingDial(t, &dials)

	res := h.frpPortCheck(closedAddr, true)
	if res.Ok {
		t.Errorf("expected Ok=false for a closed port, got true")
	}
	if !strings.Contains(res.ErrMsg, "rechaza conexiones") {
		t.Errorf("ErrMsg = %q, want refused-class message containing 'rechaza conexiones'", res.ErrMsg)
	}
	if dials != frpCheckRetries+1 {
		t.Errorf("dials = %d, want %d (frpCheckRetries+1)", dials, frpCheckRetries+1)
	}
}

// timeoutErr implements net.Error with Timeout()==true for synthetic tests.
type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestClassifyFRPDialError(t *testing.T) {
	const (
		dnsMsg     = "No se puede resolver el servidor FRP (hostname/IP inválido o sin DNS)"
		timeoutMsg = "El puerto 7000 no es accesible desde Internet. Verifica el port forwarding en tu router y el firewall del servidor."
		refusedMsg = "El servidor FRP está activo pero rechaza conexiones en el puerto 7000. Comprueba que el frps esté en marcha (bindPort=7000) y que el router del servidor haga port forwarding."
	)

	testCases := []struct {
		name string
		err  error
		want string // exact message, or prefix for the generic class
	}{
		{
			name: "dns error",
			err:  &net.DNSError{Err: "no such host", Name: "frp.example.com"},
			want: dnsMsg,
		},
		{
			name: "timeout class is the locked firewall message",
			err:  &net.OpError{Op: "dial", Net: "tcp", Err: timeoutErr{}},
			want: timeoutMsg,
		},
		{
			name: "posix connection refused",
			err:  &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)},
			want: refusedMsg,
		},
		{
			name: "windows connectex refused (active-refused wording)",
			err:  errors.New("dial tcp 127.0.0.1:50276: connectex: No connection could be made because the target machine actively refused it."),
			want: refusedMsg,
		},
		{
			name: "unknown error maps to the generic prefix",
			err:  errors.New("boom"),
			want: "No se pudo comprobar el puerto 7000 del servidor FRP (",
		},
	}

	for _, tc := range testCases {
		got := classifyFRPDialError(tc.err)
		if tc.name == "unknown error maps to the generic prefix" {
			if !strings.HasPrefix(got, tc.want) {
				t.Errorf("classifyFRPDialError(%v) = %q, want prefix %q", tc.err, got, tc.want)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("classifyFRPDialError(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestFRPCheckCache(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	dials := 0
	countingDial(t, &dials)

	r1 := h.frpPortCheck(addr, false) // dials
	r2 := h.frpPortCheck(addr, false) // within TTL -> cache hit, no dial

	if dials != 1 {
		t.Errorf("dials = %d, want 1 (second call served from cache)", dials)
	}
	if !r1.Ok || !r2.Ok {
		t.Errorf("expected Ok=true for an open port, got r1=%v r2=%v", r1.Ok, r2.Ok)
	}
	if !r1.CheckedAt.Equal(r2.CheckedAt) {
		t.Errorf("cache should return the stored result verbatim: r1.CheckedAt=%v r2.CheckedAt=%v", r1.CheckedAt, r2.CheckedAt)
	}
}

func TestFRPCheckForceBypassCache(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	dials := 0
	countingDial(t, &dials)

	// Seed Ok=true against the live listener.
	r1 := h.frpPortCheck(addr, false)
	if !r1.Ok {
		t.Fatalf("expected Ok=true while the listener is up, got %v (%q)", r1.Ok, r1.ErrMsg)
	}

	// Close the listener: a NON-force call within TTL still serves cached Ok=true.
	ln.Close()
	r2 := h.frpPortCheck(addr, false)
	if !r2.Ok {
		t.Errorf("expected cached Ok=true despite the closed listener (TTL hit), got %v", r2.Ok)
	}
	if dials != 1 {
		t.Errorf("dials = %d after a cached read, want 1", dials)
	}

	// force bypasses the TTL cache and re-dials -> sees the closed port. A
	// refused probe runs the retry loop, so the forced call dials
	// frpCheckRetries+1 times.
	before := dials
	r3 := h.frpPortCheck(addr, true)
	if delta := dials - before; delta != frpCheckRetries+1 {
		t.Errorf("forced probe dial delta = %d, want %d (refused -> retried)", delta, frpCheckRetries+1)
	}
	if r3.Ok {
		t.Errorf("expected Ok=false after a forced re-dial (listener closed), got true")
	}

	// The forced result is re-cached: a non-force call returns it with no dial.
	r4 := h.frpPortCheck(addr, false)
	if r4.Ok {
		t.Errorf("expected cached Ok=false after the forced probe, got true")
	}
	if dials != before+frpCheckRetries+1 {
		t.Errorf("dials = %d after the second cached read, want %d (no new dial)", dials, before+frpCheckRetries+1)
	}
}