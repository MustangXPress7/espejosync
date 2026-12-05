package server

// FRP control-port (7000) reachability check (plan 18-01, D-18-01/02/03/04).
//
// The app checks TCP reachability of the PERSISTED frp_server_addr control
// port (7000, frp's bindPort) before an FRP config is applied, and surfaces
// the same cached state on the readiness banner. Dials target the
// server-persisted addr only — never the user-controlled host query param —
// and are connect+close with zero payload (T-18-01).

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	frpCheckTimeout  = 3 * time.Second
	frpCheckRetries  = 1
	frpCheckCacheTTL = 5 * time.Minute
	frpCheckPort     = 7000
)

// frpTestDial is the dial function the probe uses. Production code always
// calls net.DialTimeout; tests swap it for a dial-counting wrapper (same
// convention as the NetworkHandler.test* hooks).
var frpTestDial = net.DialTimeout

// frpCheckResult is the outcome of one TCP reachability probe of the FRP
// control port: whether the dial succeeded, the actionable Spanish error when
// it did not, and when the result was computed (cache TTL basis).
type frpCheckResult struct {
	Ok        bool
	ErrMsg    string
	CheckedAt time.Time
}

// splitFRPHostPort splits a frp_server_addr into host and port with
// net.SplitHostPort semantics and the frpCheckPort default:
//
//   - "frp.example.com:7000"      -> ("frp.example.com", 7000)
//   - "frp.example.com"            -> ("frp.example.com", 7000)  (bare hostname)
//   - "[::1]:7000"                 -> ("::1", 7000)              (bracketed IPv6)
//   - "2001:db8::1"                -> ("2001:db8::1", 7000)      (bare IPv6 literal)
//   - "frp.example.com:8080"       -> ("frp.example.com", 8080)
//
// A port outside 1-65535 (or non-numeric) falls back to frpCheckPort.
// NEVER parsed with strings.Index — the old code (network.go:2586-2590)
// truncated unbracketed IPv6 literals at the first ':'.
func splitFRPHostPort(addr string) (host string, port int) {
	port = frpCheckPort
	// Bare multi-colon string: net.SplitHostPort would misparse
	// "2001:db8::1" as host "2001:db8:" port "1" (last-colon rule). An
	// unbracketed IPv6 literal maps to host=addr with the default port;
	// bracketed literals ("[::1]:7000") fall through to SplitHostPort,
	// which handles them natively.
	if strings.Count(addr, ":") > 1 && !strings.HasPrefix(addr, "[") {
		return addr, port
	}
	if h, p, err := net.SplitHostPort(addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n >= 1 && n <= 65535 {
			return h, n
		}
		return h, port // port present but not a valid 1-65535 number -> default
	}
	// No ':' -> bare hostname (or bare IPv4), default port.
	return addr, port
}

// classifyFRPDialError maps a dial error to an actionable Spanish message.
// The refused class carries the "port forwarding" wording but NO "firewall"
// wording; the firewall hint lives only in the locked timeout-class message
// (18-RESEARCH lines 281-282 taxonomy).
func classifyFRPDialError(err error) string {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "No se puede resolver el servidor FRP (hostname/IP inválido o sin DNS)"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "El puerto 7000 no es accesible desde Internet. Verifica el port forwarding en tu router y el firewall del servidor."
	}
	if errors.Is(err, syscall.ECONNREFUSED) ||
		// Windows wraps the refused connect as "connectex: ... actively
		// refused it." with an Errno that errors.Is(syscall.ECONNREFUSED)
		// does NOT match (verified on win32) — the message substrings are the
		// portable predicate.
		strings.Contains(err.Error(), "connection refused") ||
		strings.Contains(err.Error(), "actively refused") {
		return "El servidor FRP está activo pero rechaza conexiones en el puerto 7000. Comprueba que el frps esté en marcha (bindPort=7000) y que el router del servidor haga port forwarding."
	}
	return "No se pudo comprobar el puerto 7000 del servidor FRP (" + err.Error() + ")"
}

// frpPortCheck probes TCP reachability of addr's FRP control port. Results
// are cached per host:port for frpCheckCacheTTL; a forced probe bypasses the
// TTL check and re-dials (the result is re-cached so the next poll is cheap).
// Worst case per request: (frpCheckRetries+1) x frpCheckTimeout = 6s
// (D-18-02). Concurrent probes race with last-write-wins under frpCheckMu —
// no singleflight, duplicate first-dials are acceptable.
func (h *NetworkHandler) frpPortCheck(addr string, force bool) frpCheckResult {
	host, port := splitFRPHostPort(addr)
	key := net.JoinHostPort(host, strconv.Itoa(port))

	if !force {
		h.frpCheckMu.Lock()
		cached, ok := h.frpCheckCache[key]
		h.frpCheckMu.Unlock()
		if ok && time.Since(cached.CheckedAt) < frpCheckCacheTTL {
			return cached
		}
	}

	var lastErr error
	for attempt := 0; attempt <= frpCheckRetries; attempt++ {
		conn, err := frpTestDial("tcp", key, frpCheckTimeout)
		if err == nil {
			conn.Close()
			res := frpCheckResult{Ok: true, CheckedAt: time.Now()}
			h.storeFRPCheck(key, res)
			return res
		}
		lastErr = err
	}
	res := frpCheckResult{Ok: false, ErrMsg: classifyFRPDialError(lastErr), CheckedAt: time.Now()}
	h.storeFRPCheck(key, res)
	return res
}

func (h *NetworkHandler) storeFRPCheck(key string, res frpCheckResult) {
	h.frpCheckMu.Lock()
	defer h.frpCheckMu.Unlock()
	h.frpCheckCache[key] = res
}

// invalidateFRPCache clears all cached FRP port check results. Called when
// the persisted FRP config changes so stale results never outlive the
// frp_server_addr they were computed for (D-18-04).
func (h *NetworkHandler) invalidateFRPCache() {
	h.frpCheckMu.Lock()
	defer h.frpCheckMu.Unlock()
	h.frpCheckCache = make(map[string]frpCheckResult)
}