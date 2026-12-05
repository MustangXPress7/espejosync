package server

// Phase 23.17.1 plan 01 — additive /api/network/status contract (D-07..D-12).
//
// Every assertion goes through the real mux and the real gate cookie, because a
// handler called directly can hide a 404/401 (CLAUDE.md invariant). The test
// also pins the backwards-compatible fields so a future refactor cannot drop
// them while adding the new route view.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func networkStatusContractMux(t *testing.T, srv *Server) (*http.ServeMux, string) {
	t.Helper()
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return mux, cookie
}

func networkStatusContractGet(t *testing.T, mux http.Handler, cookie string) map[string]json.RawMessage {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/network/status", nil)
	if cookie == "" {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status without cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
		}
		return nil
	}
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status with gate cookie: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("invalid status JSON: %v (%s)", err, rec.Body.String())
	}
	return raw
}

func assertHasKey(t *testing.T, obj map[string]json.RawMessage, parent, key string) {
	t.Helper()
	if _, ok := obj[key]; !ok {
		t.Fatalf("%s must contain %q; got keys %v", parent, key, mapKeys(obj))
	}
}

func mapKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestNetworkStatusContractAdditiveFields(t *testing.T) {
	srv := bootReadinessServer(t)
	mux, cookie := networkStatusContractMux(t, srv)

	// The gate is real for both endpoints, including the new fields.
	networkStatusContractGet(t, mux, "")

	// LAN scenario: LAN is the single active route when the manager is stopped,
	// even while a Tailcat address is published. Keep the async boot identity
	// bootstrap out of this case so it cannot start a real tunnel mid-test.
	tm := srv.network.tailcat
	tm.mu.Lock()
	tm.running = false
	tm.addr = ""
	tm.testStart = func() error { return errors.New("tailcat disabled in test") }
	tm.mu.Unlock()

	srv.network.mu.Lock()
	srv.network.status.Mode = ModeLAN
	srv.network.status.LANIP = "192.168.1.34"
	srv.network.status.ExternalURL = "https://owner.example.com"
	srv.network.status.TailcatAddr = "100.64.0.1:41641"
	srv.network.status.TailcatHealthy = true
	srv.network.mu.Unlock()

	raw := networkStatusContractGet(t, mux, cookie)
	for _, key := range []string{"mode", "active_transport", "healthy", "details", "active_route", "available_routes", "addresses"} {
		assertHasKey(t, raw, "status payload", key)
	}

	var route map[string]json.RawMessage
	if err := json.Unmarshal(raw["active_route"], &route); err != nil {
		t.Fatalf("invalid active_route: %v", err)
	}
	for _, key := range []string{"id", "state", "healthy", "label", "reason"} {
		assertHasKey(t, route, "active_route", key)
	}
	var routeView RouteView
	if err := json.Unmarshal(raw["active_route"], &routeView); err != nil {
		t.Fatalf("invalid RouteView: %v", err)
	}
	if routeView.ID != "lan" || routeView.Label != "Conectado (LAN)" || routeView.State != "up" {
		t.Fatalf("LAN active_route mismatch: %+v", routeView)
	}

	var addresses AddressView
	if err := json.Unmarshal(raw["addresses"], &addresses); err != nil {
		t.Fatalf("invalid addresses: %v", err)
	}
	// TailcatAddr comes from the live Snapshot (D-12/A6), so only its presence
	// is pinned here — the boot test server owns a real tailcat manager.
	if addresses.LANIP != "192.168.1.34" || addresses.ExternalURL != "https://owner.example.com" || addresses.TailcatAddr == "" {
		t.Fatalf("display-only addresses mismatch: %+v", addresses)
	}

	var routes []RouteView
	if err := json.Unmarshal(raw["available_routes"], &routes); err != nil {
		t.Fatalf("invalid available_routes: %v", err)
	}
	if len(routes) == 0 {
		t.Fatal("available_routes must be a non-empty plural list")
	}

	// Tailcat loopback health is labelled as locally checked — never as a
	// verified remote tunnel (D-09/INV-12).
	srv.network.mu.Lock()
	srv.network.status.Mode = ModeTailcat
	srv.network.mu.Unlock()
	raw = networkStatusContractGet(t, mux, cookie)
	if err := json.Unmarshal(raw["active_route"], &routeView); err != nil {
		t.Fatalf("invalid Tailcat active_route: %v", err)
	}
	if routeView.ID != "tailcat" || routeView.Reason != "comprobado localmente" {
		t.Fatalf("Tailcat loopback must be labelled 'comprobado localmente': %+v", routeView)
	}
}

// Regression for the invite auto-start path: the Tailcat manager is started
// while the cached mode stays LAN. The live Snapshot — not h.status.Mode —
// decides the canonical active_route, and LAN moves to available_routes.
func TestNetworkStatusContractLANModeWithRunningTailcatPublishesTailcatRoute(t *testing.T) {
	srv := bootReadinessServer(t)
	mux, cookie := networkStatusContractMux(t, srv)

	// The gate is real on this path too.
	networkStatusContractGet(t, mux, "")

	srv.network.mu.Lock()
	srv.network.status.Mode = ModeLAN
	srv.network.status.LANIP = "192.168.1.34"
	srv.network.status.TailcatAddr = ""
	srv.network.status.TailcatHealthy = true
	srv.network.mu.Unlock()

	// Drive the live manager directly so the async boot identity bootstrap
	// cannot bring up a real tunnel and make this test network-dependent.
	tm := srv.network.tailcat
	tm.mu.Lock()
	tm.running = false
	tm.addr = ""
	tm.testStart = func() error { return errors.New("tailcat disabled in test") }
	tm.mu.Unlock()

	// LAN-only baseline stays green while the manager is stopped.
	raw := networkStatusContractGet(t, mux, cookie)
	var route RouteView
	if err := json.Unmarshal(raw["active_route"], &route); err != nil {
		t.Fatalf("invalid LAN active_route: %v", err)
	}
	if route.ID != "lan" || route.Label != "Conectado (LAN)" || route.State != "up" {
		t.Fatalf("LAN-only active_route mismatch: %+v", route)
	}

	// Invite auto-start: manager running, cached mode still LAN.
	const liveAddr = "100.64.0.9:41641"
	tm.mu.Lock()
	tm.running = true
	tm.addr = liveAddr
	tm.errMsg = ""
	tm.mu.Unlock()

	raw = networkStatusContractGet(t, mux, cookie)
	var mode, activeTransport string
	if err := json.Unmarshal(raw["mode"], &mode); err != nil {
		t.Fatalf("invalid mode: %v", err)
	}
	if err := json.Unmarshal(raw["active_transport"], &activeTransport); err != nil {
		t.Fatalf("invalid active_transport: %v", err)
	}
	if mode != "LAN" || activeTransport != "LAN" {
		t.Fatalf("legacy mode fields must stay untouched: mode=%q active_transport=%q", mode, activeTransport)
	}

	if err := json.Unmarshal(raw["active_route"], &route); err != nil {
		t.Fatalf("invalid Tailcat active_route: %v", err)
	}
	if route.ID != "tailcat" || route.State != "up" || !route.Healthy ||
		route.Label != "Conectado (Tailcat)" || route.Reason != "comprobado localmente" || route.Addr != liveAddr {
		t.Fatalf("running Tailcat in LAN mode must own active_route: %+v", route)
	}

	var routes []RouteView
	if err := json.Unmarshal(raw["available_routes"], &routes); err != nil {
		t.Fatalf("invalid available_routes: %v", err)
	}
	lanAvailable := false
	for _, r := range routes {
		if r.ID == "lan" {
			lanAvailable = true
			if r.Label != "Conectado (LAN)" || r.Reason != "ruta local disponible" || r.Addr != "192.168.1.34" {
				t.Fatalf("LAN available route lost its labels: %+v", r)
			}
		}
	}
	if !lanAvailable {
		t.Fatalf("LAN must stay available when Tailcat is active: %+v", routes)
	}
}
