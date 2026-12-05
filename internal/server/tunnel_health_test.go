package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestState: starts a fake "public" server and verifies probeTunnelHealth
// records healthy + ping for a reachable URL, and unhealthy for a dead one.
func TestTunnelHealthProbeReachable(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer public.Close()

	// Simulate a live quick tunnel whose URL already resolved.
	h.mu.Lock()
	h.tunnelEpoch = 1
	h.status.Mode = ModeIntenet
	h.status.TunnelURL = public.URL
	h.mu.Unlock()

	if !h.probeTunnelHealth(1) {
		t.Fatal("probe should keep loop alive while tunnel is current")
	}
	h.mu.RLock()
	if !h.status.TunnelHealthy {
		t.Fatalf("expected healthy=true for reachable URL, status=%+v", h.status)
	}
	if h.status.TunnelPingMS <= 0 {
		t.Fatalf("expected ping > 0, got %d", h.status.TunnelPingMS)
	}
	if h.status.TunnelHealthAt == "" {
		t.Fatal("expected health_at timestamp set")
	}
	h.mu.RUnlock()
}

func TestTunnelHealthProbeUnreachable(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// A server that closes immediately — the URL is unreachable.
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	url := public.URL
	public.Close()

	h.mu.Lock()
	h.tunnelEpoch = 3
	h.status.Mode = ModeIntenet
	h.status.TunnelURL = url
	h.mu.Unlock()

	if !h.probeTunnelHealth(3) {
		t.Fatal("probe should keep loop alive while tunnel is current")
	}
	h.mu.RLock()
	if h.status.TunnelHealthy {
		t.Fatal("expected healthy=false for unreachable URL")
	}
	if h.status.TunnelPingMS < 0 {
		t.Fatalf("negative ping not allowed: %d", h.status.TunnelPingMS)
	}
	h.mu.RUnlock()
}

// The health loop exits when another tunnel replaces the epoch under it.
func TestTunnelHealthLoopStopsOnEpochChange(t *testing.T) {
	h := newTestNetworkHandler(t, nil)
	h.mu.Lock()
	h.tunnelEpoch = 5
	h.status.Mode = ModeIntenet
	h.status.TunnelURL = "http://127.0.0.1:1"
	h.mu.Unlock()

	done := make(chan bool)
	go func() {
		h.mu.Lock()
		h.tunnelEpoch = 6
		h.mu.Unlock()
		done <- true
	}()
	<-done

	// After the epoch bumps, the loop should terminate quickly (it checks on
	// the next tick). Run a bounded loop to assert it returns.
	stopped := make(chan struct{})
	go func() {
		h.tunnelHealthLoop(5)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("health loop should exit after epoch change")
	}
}

// TestStatusExposesTunnelHealth verifies /api/network includes the health
// fields (parsing contract for the Red tab UI).
func TestStatusExposesTunnelHealth(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.mu.Lock()
	h.status.Mode = ModeIntenet
	h.status.TunnelPID = 123
	h.status.TunnelURL = "https://a.trycloudflare.com"
	h.status.TunnelHealthy = true
	h.status.TunnelStatusCode = 200
	h.status.TunnelPingMS = 42
	h.status.TunnelHealthAt = "12:00:00"
	h.mu.Unlock()

	rec := httptest.NewRecorder()
	h.handleStatus(rec, httptest.NewRequest("GET", "/api/network", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	for _, field := range []string{"tunnel_url", "tunnel_healthy", "tunnel_status_code", "tunnel_ping_ms", "tunnel_health_at", "tunnel_provider", "tunnel_kind"} {
		if _, ok := body[field]; !ok {
			t.Fatalf("status response missing %q: %s", field, rec.Body.String())
		}
	}
	if body["tunnel_healthy"] != true {
		t.Fatalf("expected tunnel_healthy=true, got %v", body["tunnel_healthy"])
	}
	if body["tunnel_ping_ms"] != float64(42) {
		t.Fatalf("expected ping 42, got %v", body["tunnel_ping_ms"])
	}
}

// TestAutoEnableInternetNoopOutsideInternet verifies no tunnel starts when the
// persisted mode is not "internet" (the safe default in tests and fresh LAN).
func TestAutoEnableInternetNoopWhenLAN(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.database.SetSetting("network_mode", "lan")
	if err := h.AutoEnableInternet(); err != nil {
		t.Fatalf("expected no error on LAN mode, got %v", err)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.tunnel != nil {
		t.Fatal("no tunnel should start in LAN mode")
	}
	if h.status.Mode != ModeLAN {
		t.Fatalf("expected ModeLAN, got %s", h.status.Mode)
	}
}

// TestAutoTunnelPlanDefaultQuick verifies the plan prefers quick when nothing
// named is configured, and no tunnel is spawned (decision logic only).
func TestAutoTunnelPlanDefaultQuick(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	if plan := h.autoTunnelPlan(); plan != "quick" {
		t.Fatalf("expected plan quick, got %s", plan)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.tunnel != nil {
		t.Fatal("deciding the plan must never start a tunnel")
	}
}

// TestAutoTunnelPlanNamedWhenConfigured verifies a complete named-tunnel config
// flips the plan to "named" without spawning anything.
func TestAutoTunnelPlanNamedWhenConfigured(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.database.SetSetting("tunnel_kind", "named")
	h.database.SetSetting("cf_tunnel_name", "test")
	h.database.SetSetting("cf_credentials_file", "C:\\fake.json")
	h.database.SetSetting("cf_hostname", "t.example.com")

	if plan := h.autoTunnelPlan(); plan != "named" {
		t.Fatalf("expected plan named, got %s", plan)
	}
}

// TestAutoTunnelPlanNamedIncompleteFallsBack verifies a named tunnel_kind with
// missing config degrades to quick (never panics, never spawns).
func TestAutoTunnelPlanNamedIncompleteFallsBack(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.database.SetSetting("tunnel_kind", "named")
	// No cf_* settings stored → readNamedTunnelConfig returns nil.

	if plan := h.autoTunnelPlan(); plan != "quick" {
		t.Fatalf("expected plan quick for incomplete named config, got %s", plan)
	}
}

// TestAutoEnableInternetStartupFailureIsSafe verifies that when the persisted
// mode is internet but launching fails, AutoEnableInternet returns the error
// and leaves status safe to read (never panics). Launch functions are injected
// so the test never touches the network.
func TestAutoEnableInternetStartupFailureIsSafe(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	sentinel := "injected launch failure"
	h.testLaunchNamed = func(map[string]string) error { return nil }
	h.testLaunchQuick = func() error { return errors.New(sentinel) }

	h.database.SetSetting("network_mode", "internet")
	h.database.SetSetting("tunnel_kind", "quick")

	err := h.AutoEnableInternet()
	if err == nil || !strings.Contains(err.Error(), sentinel) {
		t.Fatalf("expected injected error, got %v", err)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.status.Mode == "" {
		t.Fatal("status corrupted after failed auto-enable")
	}
}