package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// postRelay drives POST /api/network?action=relay|relay_stop against a
// NetworkHandler whose launch path is stubbed with testLaunchRelay.
func postRelay(t *testing.T, h *NetworkHandler, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/network?action="+action, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandleEnableRelayStartsAndPersists(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	var launched *relayRequest
	h.testLaunchRelay = func(cfg relayRequest) error {
		launched = &cfg
		return nil
	}

	body, _ := json.Marshal(map[string]interface{}{
		"relay_token":          "a-valid-strong-token",
		"relay_subdomain_host": "relay.example.com",
		"relay_bind_port":      7000,
		"relay_vhost_http_port": 8080,
	})
	rec := postRelay(t, h, "relay", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("enable relay: want 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if launched == nil {
		t.Fatal("launchRelayLocked was not called")
	}
	if launched.BindAddr == "" || launched.BindPort == 0 || launched.VhostHTTPPort == 0 {
		t.Errorf("defaults missing in launched config: %+v", launched)
	}

	if val, _ := d.GetSetting("relay_enabled"); val != "1" {
		t.Errorf("relay_enabled = %q, want 1", val)
	}
	if raw, _ := d.GetSetting("relay_config"); !strings.Contains(raw, "relay_token") {
		t.Errorf("relay_config not persisted: %q", raw)
	}

	st := h.GetStatus()
	if !st.Relay.Running || st.Relay.SubdomainHost != "relay.example.com" || st.Relay.Token != "a-valid-strong-token" {
		t.Errorf("relay status not running/complete: %+v", st.Relay)
	}
	// The DNS gate must surface the resolved addresses so the UI can warn the
	// operator when the host points somewhere unexpected.
	if len(st.Relay.ResolvedAddrs) == 0 || st.Relay.ResolvedAddrs[0] != "192.0.2.1" {
		t.Errorf("relay status should carry the resolved addresses (default stub = 192.0.2.1), got %+v", st.Relay.ResolvedAddrs)
	}
	if !strings.Contains(rec.Body.String(), "resolved_addrs") {
		t.Errorf("enable response should include resolved_addrs for the frontend warning, got: %s", rec.Body.String())
	}

	// Second enable while running → 409.
	rec2 := postRelay(t, h, "relay", string(body))
	if rec2.Code != http.StatusConflict {
		t.Errorf("second enable: want 409, got %d", rec2.Code)
	}
}

func TestHandleEnableRelayValidation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.testLaunchRelay = func(cfg relayRequest) error { return nil }

	// Missing token and host → 400.
	rec := postRelay(t, h, "relay", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty relay config: want 400, got %d: %s", rec.Code, rec.Body.String())
	}

	// Invalid allowPorts → 400.
	rec2 := postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"r.example.com","relay_allow_ports":"nope"}`)
	if rec2.Code != http.StatusBadRequest {
		t.Errorf("bad allowPorts: want 400, got %d: %s", rec2.Code, rec.Body.String())
	}
}

func TestHandleEnableRelayHookFailureNoPersist(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.testLaunchRelay = func(cfg relayRequest) error {
		return errors.New("frps failed to start")
	}

	rec := postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"r.example.com"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("hook failure: want 500, got %d", rec.Code)
	}
	if val, _ := d.GetSetting("relay_enabled"); val != "" {
		t.Errorf("relay must not persist when launch fails, got relay_enabled=%q", val)
	}
	st := h.GetStatus()
	if st.Relay.Running {
		t.Error("relay must not be running when launch fails")
	}
}

// TestHandleEnableRelayRequiresResolvableHost is the UAT regression for the
// DNS gate: a relay subdomain host with no A/AAAA record must be rejected with
// 400 before frps is spawned or anything is persisted.
func TestHandleEnableRelayRequiresResolvableHost(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	var launched bool
	h.testLaunchRelay = func(cfg relayRequest) error {
		launched = true
		return nil
	}
	// Override the default success stub: the host does not exist.
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		return nil, errors.New("no such host (NXDOMAIN)")
	}

	rec := postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"culo.com"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unresolvable host: want 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "no resuelve") {
		t.Errorf("400 body should explain the DNS failure, got: %s", rec.Body.String())
	}
	if launched {
		t.Error("relay must not start when the subdomain host does not resolve")
	}
	if val, _ := d.GetSetting("relay_enabled"); val != "" {
		t.Errorf("relay must not persist when the subdomain host does not resolve, got relay_enabled=%q", val)
	}
	st := h.GetStatus()
	if st.Relay.Running {
		t.Error("relay must not be running when the subdomain host does not resolve")
	}
}

// TestRelayWildcardProbe verifies the probeWildcardResolves contract (D-19-02):
// with the default stub any host resolves (probe label included) and the probe
// reports true; an override that fails "probe-*" labels reports false with an
// actionable message containing "no resuelve".
func TestRelayWildcardProbe(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Default stub → the wildcard label resolves just like any other host.
	if ok, msg := h.probeWildcardResolves("test.local"); !ok {
		t.Errorf("default stub: probe should resolve, got ok=%v msg=%q", ok, msg)
	}

	// Override: base host resolves, probe labels do not (real wildcard gap).
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		if strings.HasPrefix(host, "probe-") {
			return nil, errors.New("no such host (NXDOMAIN)")
		}
		return []string{"192.0.2.1"}, nil
	}
	ok, msg := h.probeWildcardResolves("test.local")
	if ok {
		t.Error("probe must fail when the wildcard label does not resolve")
	}
	if !strings.Contains(msg, "wildcard") || !strings.Contains(msg, "no resuelve") {
		t.Errorf("failure message should mention wildcard and 'no resuelve', got: %q", msg)
	}
}

// TestHandleEnableRelayRequiresWildcard is the D-19-02 regression: when the
// base host resolves but the wildcard record (*.<dominio>) does not, the
// enable must be rejected with a 400 explaining the gap BEFORE frps is
// spawned and BEFORE anything is persisted — the silent NXDOMAIN that
// collaborators would hit must become an actionable error in the UI.
func TestHandleEnableRelayRequiresWildcard(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	var launched bool
	h.testLaunchRelay = func(cfg relayRequest) error {
		launched = true
		return nil
	}
	// Base host resolves, wildcard probe labels do not.
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		if strings.HasPrefix(host, "probe-") {
			return nil, errors.New("no such host (NXDOMAIN)")
		}
		return []string{"192.0.2.1"}, nil
	}

	rec := postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"test.local"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing wildcard: want 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "wildcard") {
		t.Errorf("400 body should explain the wildcard gap, got: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "no resuelve") {
		t.Errorf("400 body should say the wildcard does not resolve, got: %s", rec.Body.String())
	}
	if launched {
		t.Error("relay must not start when the wildcard record is missing")
	}
	if val, _ := d.GetSetting("relay_enabled"); val != "" {
		t.Errorf("relay must not persist when the wildcard record is missing, got relay_enabled=%q", val)
	}
	st := h.GetStatus()
	if st.Relay.Running {
		t.Error("relay must not be running when the wildcard record is missing")
	}
}

// TestHandleEnableRelayWildcardOK guards the happy path: with the wildcard
// resolving (default stub), enabling the relay succeeds end-to-end — the probe
// must never break the StartsAndPersists regression.
func TestHandleEnableRelayWildcardOK(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	var launched bool
	h.testLaunchRelay = func(cfg relayRequest) error {
		launched = true
		return nil
	}

	rec := postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"test.local"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable relay with resolving wildcard: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !launched {
		t.Error("launchRelayLocked was not called")
	}
	st := h.GetStatus()
	if !st.Relay.Running {
		t.Error("relay should be running after a successful enable")
	}
}

func TestHandleStopRelayClearsState(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.testLaunchRelay = func(cfg relayRequest) error { return nil }

	postRelay(t, h, "relay", `{"relay_token":"tok","relay_subdomain_host":"r.example.com"}`)
	d.SetSetting("relay_enabled", "1")

	rec := postRelay(t, h, "relay_stop", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stop relay: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if val, _ := d.GetSetting("relay_enabled"); val != "0" {
		t.Errorf("relay_enabled = %q, want 0", val)
	}
	st := h.GetStatus()
	if st.Relay.Running || st.Relay.Enabled {
		t.Errorf("relay should be stopped: %+v", st.Relay)
	}

	// idempotent
	rec2 := postRelay(t, h, "relay_stop", "")
	if rec2.Code != http.StatusOK {
		t.Errorf("stop when already stopped: want 200, got %d", rec2.Code)
	}
}

func TestAutoEnableRelayResumesPersisted(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting("relay_enabled", "1")
	cfg := `{"relay_token":"tok","relay_subdomain_host":"r.example.com","relay_bind_port":7000}`
	d.SetSetting("relay_config", cfg)

	var launched relayRequest
	h.testLaunchRelay = func(c2 relayRequest) error { launched = c2; return nil }
	if err := h.AutoEnableRelay(); err != nil {
		t.Fatalf("AutoEnableRelay: %v", err)
	}
	if launched.SubdomainHost != "r.example.com" || launched.Token != "tok" {
		t.Errorf("relay not resumed with persisted config: %+v", launched)
	}

	// Not enabled → no-op.
	d.SetSetting("relay_enabled", "0")
	if err := h.AutoEnableRelay(); err != nil {
		t.Errorf("disabled relay should no-op: %v", err)
	}
}

func TestAutoEnableRelayMissingConfigWarns(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting("relay_enabled", "1")
	d.SetSetting("relay_config", "")
	if err := h.AutoEnableRelay(); err == nil {
		t.Error("relay_enabled=1 without relay_config should return an error")
	}
}

// TestAutoEnableRelayWildcardWarnOnly is the D-19-02 boot contract: a missing
// wildcard record must NEVER block the boot resume — AutoEnableRelay returns
// nil, launches the relay and keeps the resolved addresses intact (the warning
// is a server-side slog not captured by tests; the nil return + intact state
// prove the warn-only contract).
func TestAutoEnableRelayWildcardWarnOnly(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting("relay_enabled", "1")
	d.SetSetting("relay_config", `{"relay_token":"tok","relay_subdomain_host":"test.local","relay_bind_port":7000}`)

	h.testLaunchRelay = func(cfg relayRequest) error { return nil }
	// Base host resolves, wildcard probe labels do not.
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		if strings.HasPrefix(host, "probe-") {
			return nil, errors.New("no such host (NXDOMAIN)")
		}
		return []string{"192.0.2.1"}, nil
	}

	if err := h.AutoEnableRelay(); err != nil {
		t.Fatalf("AutoEnableRelay must not block the boot on a missing wildcard: %v", err)
	}
	st := h.GetStatus()
	if !st.Relay.Running {
		t.Error("relay should be running despite the missing wildcard (warn-only)")
	}
	if len(st.Relay.ResolvedAddrs) != 1 || st.Relay.ResolvedAddrs[0] != "192.0.2.1" {
		t.Errorf("resolved addresses must survive the wildcard warn, got %+v", st.Relay.ResolvedAddrs)
	}
}

// TestAutoEnableRelayBaseHostFailureStillWarns preserves the pre-existing
// warn-only behavior for the base host: no DNS resolution at all must still
// resume the relay and return nil — the boot is never gated on DNS.
func TestAutoEnableRelayBaseHostFailureStillWarns(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting("relay_enabled", "1")
	d.SetSetting("relay_config", `{"relay_token":"tok","relay_subdomain_host":"test.local","relay_bind_port":7000}`)

	h.testLaunchRelay = func(cfg relayRequest) error { return nil }
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		return nil, errors.New("no such host (NXDOMAIN)")
	}

	if err := h.AutoEnableRelay(); err != nil {
		t.Fatalf("AutoEnableRelay must never block the boot when DNS fails: %v", err)
	}
	st := h.GetStatus()
	if !st.Relay.Running {
		t.Error("relay should be running even when the base host does not resolve (warn-only)")
	}
}