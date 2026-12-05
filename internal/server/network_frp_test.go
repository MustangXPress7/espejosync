package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func newTestNetworkHandler(t *testing.T, d *db.Database) *NetworkHandler {
	t.Helper()
	storage := t.TempDir()
	h := NewNetworkHandler(storage, 8080, d, []byte("join-secret"), nil, nil)
	// The relay tests use synthetic subdomain hosts (relay.example.com,
	// r.example.com, test.local) that do not exist in real DNS. Stub the
	// resolver so the relay DNS gate and the wildcard probe
	// (probeWildcardResolves, label "probe-*") pass unless a specific
	// test overrides it to verify the gate itself.
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		return []string{"192.0.2.1"}, nil
	}
	// NewNetworkHandler keeps network.log open and may auto-start Tailcat
	// during boot. Close both so TempDir cleanup works on Windows and leaked
	// WireGuard devices do not pile up across the suite (they exhausted
	// handles and made unrelated DB tests hang).
	t.Cleanup(func() { h.Close() })
	// NewNetworkHandler resolves the boot transport (27d-gap: preference →
	// last successful → network_mode → LAN) in a goroutine that takes h.mu and
	// writes settings. A test that seeds h.status.Mode right after this helper
	// returns can have that state overwritten mid-test by the boot chain, so the
	// helper does not return until the boot is done. The boot only runs when a
	// database is wired, so there is nothing to wait for with a nil one.
	if h.database != nil {
		waitForStartupBoot(t, h)
	}
	return h
}

// waitForStartupBoot blocks until the boot chain NewNetworkHandler spawns in a
// goroutine has finished. h.status.Mode is pre-initialised to ModeLAN, so it
// cannot be used as a "has the boot run yet" signal — startupBootDone is the
// only reliable one.
func waitForStartupBoot(t *testing.T, h *NetworkHandler) {
	t.Helper()
	select {
	case <-h.startupBootDone:
	case <-time.After(10 * time.Second):
		t.Fatal("startup boot never completed")
	}
}

func TestHandleEnableFRPRequiresSubdomainHost(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Missing subdomain_host entirely
	body := `{"frp_server_addr":"x","frp_token":"t"}`
	req := httptest.NewRequest("POST", "/api/network?action=frp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing subdomain_host, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "frp_subdomain_host") {
		t.Errorf("response should mention frp_subdomain_host: %s", rec.Body.String())
	}

	// Invalid subdomain_host (scheme present)
	body2 := `{"frp_server_addr":"x","frp_token":"t","frp_subdomain_host":"http://x"}`
	req2 := httptest.NewRequest("POST", "/api/network?action=frp", strings.NewReader(body2))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid subdomain_host, got %d", rec2.Code)
	}
}

func TestHandleEnableFRPTunnelAlreadyRunning(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Preset a running tunnel
	h.tunnel = &os.Process{Pid: 1}

	body := `{"frp_server_addr":"x","frp_token":"t","frp_subdomain_host":"example.com"}`
	req := httptest.NewRequest("POST", "/api/network?action=frp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("expected 409 when tunnel already running, got %d", rec.Code)
	}
}

func TestRotateIdentityIdleBumpsGeneration(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Preseed DB: tunnel_config and frp_subdomain_host
	d.SetSetting("tunnel_config", `{"frp_server_addr":"frps.example.com","frp_token":"mytoken","frp_subdomain_host":"example.com"}`)
	d.SetSetting("frp_subdomain_host", "example.com")

	// No tunnel running
	h.tunnel = nil

	req := httptest.NewRequest("POST", "/api/network?action=rotate_identity", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for idle rotate, got %d: %s", rec.Code, rec.Body.String())
	}

	// Generation should be bumped to 1
	gen := getFRPGeneration(d)
	if gen != 1 {
		t.Errorf("frp_identity_generation = %d, want 1", gen)
	}

	// No process should have been spawned
	if h.tunnel != nil {
		t.Error("expected no tunnel process after idle rotate")
	}
}

func TestFRPPersistence(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// getFRPGeneration returns 0 when unset
	gen := getFRPGeneration(d)
	if gen != 0 {
		t.Errorf("initial getFRPGeneration = %d, want 0", gen)
	}

	// setFRPGeneration persists
	if err := setFRPGeneration(d, 42); err != nil {
		t.Fatalf("setFRPGeneration: %v", err)
	}
	gen = getFRPGeneration(d)
	if gen != 42 {
		t.Errorf("getFRPGeneration after set = %d, want 42", gen)
	}

	// instance_id is created and persisted
	id, err := d.GetOrCreateInstanceID()
	if err != nil {
		t.Fatalf("GetOrCreateInstanceID: %v", err)
	}
	if id == "" {
		t.Error("GetOrCreateInstanceID returned empty string")
	}
	// Second call returns same ID
	id2, _ := d.GetOrCreateInstanceID()
	if id != id2 {
		t.Errorf("GetOrCreateInstanceID not deterministic: %q vs %q", id, id2)
	}
}

func TestNetStatusURL(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Set status to internet mode with a tunnel URL
	h.mu.Lock()
	h.status.Mode = ModeIntenet
	h.status.TunnelURL = "http://sub.example.com"
	h.status.ExternalURL = "http://sub.example.com"
	h.mu.Unlock()

	req := httptest.NewRequest("GET", "/api/network", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	tunnelURL, ok := resp["tunnel_url"].(string)
	if !ok || tunnelURL == "" {
		t.Errorf("tunnel_url missing or empty in response: %v", resp)
	}
	extURL, ok := resp["external_url"].(string)
	if !ok || extURL == "" {
		t.Errorf("external_url missing or empty in response: %v", resp)
	}
	if tunnelURL != extURL {
		t.Errorf("tunnel_url %q != external_url %q", tunnelURL, extURL)
	}
}

func TestHandleStopClearsTunnelURL(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Preset a tunnel URL
	d.SetSetting("tunnel_url", "http://sub.example.com")
	h.persistedTunnelURL = "http://sub.example.com"

	req := httptest.NewRequest("POST", "/api/network?action=stop", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	val, _ := d.GetSetting("tunnel_url")
	if val != "" {
		t.Errorf("tunnel_url after stop = %q, want empty", val)
	}
}

func TestMonitorTunnelEpochGuard(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// The plan's original cmd shape (&exec.Cmd{Process: &os.Process{Pid: 999}})
	// panics on Windows: Wait() on a hand-built Process calls
	// Process.handleTransientAcquire, which only accepts processes created by
	// newProcess. A zero-value Cmd (Process == nil) makes Wait() return
	// "exec: not started" immediately — no spawn, works on every platform. The
	// guard's pointer comparison is exercised identically: Variant A mismatches
	// (stale process bails, state untouched), Variant B matches (cleanup runs).

	t.Run("stale process does not clear state", func(t *testing.T) {
		cmd := &exec.Cmd{} // never started — Wait returns immediately
		h.mu.Lock()
		h.tunnel = &os.Process{Pid: 1}
		h.status.TunnelURL = "URL_NUEVA"
		h.status.Mode = ModeIntenet
		h.mu.Unlock()

		h.monitorTunnel(cmd)

		h.mu.RLock()
		defer h.mu.RUnlock()
		if h.status.TunnelURL != "URL_NUEVA" {
			t.Errorf("epoch guard should NOT clear state for stale process; TunnelURL = %q", h.status.TunnelURL)
		}
		if h.status.Mode != ModeIntenet {
			t.Errorf("epoch guard should NOT reset mode for stale process; Mode = %q", h.status.Mode)
		}
	})

	t.Run("matching process clears state", func(t *testing.T) {
		cmd := &exec.Cmd{} // never started — Wait returns immediately
		h.mu.Lock()
		h.tunnel = cmd.Process // nil == nil → guard does not trigger, cleanup runs
		h.status.TunnelURL = "URL_VIEJA"
		h.status.Mode = ModeIntenet
		h.mu.Unlock()

		h.monitorTunnel(cmd)

		h.mu.RLock()
		defer h.mu.RUnlock()
		if h.status.TunnelURL != "" {
			t.Errorf("matching process should clear TunnelURL; got %q", h.status.TunnelURL)
		}
		if h.status.Mode != ModeLAN {
			t.Errorf("matching process should reset Mode to lan; got %q", h.status.Mode)
		}
		if h.tunnel != nil {
			t.Error("matching process should clear tunnel handle")
		}
	})
}
