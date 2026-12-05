package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"espejosync/internal/db"
)

// newTestNetworkHandlerForTailcat creates a test handler with Tailcat test hooks.
// It stubs tailcat Start/Stop to avoid actual network operations.
func newTestNetworkHandlerForTailcat(t *testing.T, d *db.Database) *NetworkHandler {
	t.Helper()
	storage := t.TempDir()
	h := NewNetworkHandler(storage, 8080, d, []byte("join-secret"), nil, nil)

	// Stub tailcat to avoid actual network operations
	h.tailcat = &tailcatManager{
		h:       h,
		running: false,
		addr:    "",
		errMsg:  "",
	}

	// Override Start/Stop with test doubles
	originalTailcat := h.tailcat
	originalTailcat.mu.Lock()
	originalTailcat.srv = nil
	originalTailcat.mu.Unlock()

	// We can't easily override methods on the struct, so we'll test the handlers
	// by checking the status and database state changes.

	// Stub resolver for relay tests
	h.testResolveHost = func(ctx context.Context, host string) ([]string, error) {
		return []string{"192.0.2.1"}, nil
	}

	// Close log file for cleanup
	t.Cleanup(func() {
		if h.tunnelLogFile != nil {
			h.tunnelLogFile.Close()
		}
	})
	// See newTestNetworkHandler: the boot chain runs in a goroutine, so wait for
	// it before the test starts seeding status/mode expectations.
	if h.database != nil {
		waitForStartupBoot(t, h)
	}
	return h
}

// TestHandleEnableTailcatMode tests switching to Tailcat mode via the new action.
func TestHandleEnableTailcatMode(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Since we can't easily mock tailcat.Start in the current architecture,
	// we test the handler behavior by checking the response and state.
	// The actual tailcat.Start will fail without network, but we can verify
	// the handler attempts the transition correctly.

	// First, ensure we're in LAN mode
	req := httptest.NewRequest("POST", "/api/network?action=lan", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for LAN enable, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify initial state is LAN
	var statusResp map[string]interface{}
	req2 := httptest.NewRequest("GET", "/api/network", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	json.Unmarshal(rec2.Body.Bytes(), &statusResp)
	if statusResp["mode"] != "lan" {
		t.Errorf("expected mode=lan, got %v", statusResp["mode"])
	}

	// Now try to enable Tailcat mode - this will fail without network but
	// we can check it returns an appropriate error (not a panic)
	req3 := httptest.NewRequest("POST", "/api/network?action=tailcat_enable", strings.NewReader(""))
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	// Should either succeed (if mock worked) or return 500 with error
	if rec3.Code != http.StatusOK && rec3.Code != http.StatusInternalServerError {
		t.Errorf("unexpected status code for tailcat_enable: %d: %s", rec3.Code, rec3.Body.String())
	}
	if rec3.Code == http.StatusInternalServerError {
		var errResp map[string]interface{}
		json.Unmarshal(rec3.Body.Bytes(), &errResp)
		if !strings.Contains(errResp["error"].(string), "tailcat") {
			t.Errorf("expected tailcat error, got: %v", errResp)
		}
	}
}

// TestHandleEnableLANStopsTailcat tests that enabling LAN mode stops Tailcat.
func TestHandleEnableLANStopsTailcat(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Simulate Tailcat running by setting status fields
	h.mu.Lock()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = "tc://test.addr"
	h.status.ExternalURL = "tc://test.addr"
	h.mu.Unlock()

	// Call handleEnableLAN
	req := httptest.NewRequest("POST", "/api/network?action=lan", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for LAN enable, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify mode switched to LAN and Tailcat fields cleared
	h.mu.RLock()
	mode := h.status.Mode
	tailcatEnabled := h.status.TailcatEnabled
	tailcatAddr := h.status.TailcatAddr
	h.mu.RUnlock()

	if mode != ModeLAN {
		t.Errorf("expected mode=lan after enable LAN, got %v", mode)
	}
	if tailcatEnabled {
		t.Error("expected TailcatEnabled=false after enable LAN")
	}
	if tailcatAddr != "" {
		t.Errorf("expected TailcatAddr cleared after enable LAN, got %s", tailcatAddr)
	}
}

// TestHandleStopStopsTailcat tests that stop action stops Tailcat and falls back to LAN.
func TestHandleStopStopsTailcat(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Simulate Tailcat running
	h.mu.Lock()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = "tc://test.addr"
	h.status.ExternalURL = "tc://test.addr"
	h.mu.Unlock()

	// Call handleStop
	req := httptest.NewRequest("POST", "/api/network?action=stop", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for stop, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify mode switched to LAN and Tailcat fields cleared
	h.mu.RLock()
	mode := h.status.Mode
	tailcatEnabled := h.status.TailcatEnabled
	tailcatAddr := h.status.TailcatAddr
	h.mu.RUnlock()

	if mode != ModeLAN {
		t.Errorf("expected mode=lan after stop, got %v", mode)
	}
	if tailcatEnabled {
		t.Error("expected TailcatEnabled=false after stop")
	}
	if tailcatAddr != "" {
		t.Errorf("expected TailcatAddr cleared after stop, got %s", tailcatAddr)
	}
}

// TestHandleTailcatStopFallsBackToLAN tests the legacy tailcat_stop action falls back to LAN.
func TestHandleTailcatStopFallsBackToLAN(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Simulate Tailcat running in Tailcat mode
	h.mu.Lock()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = "tc://test.addr"
	h.status.ExternalURL = "tc://test.addr"
	h.mu.Unlock()

	// Call handleTailcatStop (legacy action)
	req := httptest.NewRequest("POST", "/api/network?action=tailcat_stop", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for tailcat_stop, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify mode switched to LAN and Tailcat fields cleared
	h.mu.RLock()
	mode := h.status.Mode
	tailcatEnabled := h.status.TailcatEnabled
	tailcatAddr := h.status.TailcatAddr
	h.mu.RUnlock()

	if mode != ModeLAN {
		t.Errorf("expected mode=lan after tailcat_stop, got %v", mode)
	}
	if tailcatEnabled {
		t.Error("expected TailcatEnabled=false after tailcat_stop")
	}
	if tailcatAddr != "" {
		t.Errorf("expected TailcatAddr cleared after tailcat_stop, got %s", tailcatAddr)
	}
}

// TestAutoEnableTailcatAtStartup checks the boot chain's tailcat branch.
//
// It used to assert a single fixed outcome -- "mode must be LAN" -- on the
// strength of a premise that does not hold: the comment said tailcat.Start
// would fail because there was no valid key, and never forced that failure. On a
// host where the embedded tunnel *does* come up, the chain correctly resolved to
// ModeTailcat and the assertion failed. The test also seeded network_mode before
// NewNetworkHandler, so the constructor's boot goroutine called the real
// tailcat.Start() against the network, and then slept 500ms and asserted while
// that goroutine was still running (which is where the "database is closed"
// warning came from: d.Close() had already returned).
//
// So both halves of the branch are now driven explicitly, through the
// testStartTailcat hook that exists for this purpose, and network_mode is seeded
// after construction so no test reaches the network. AutoEnablePreferredMode is
// synchronous, so there is no sleep to get wrong.
func TestAutoEnableTailcatAtStartup(t *testing.T) {
	t.Run("tailcat arranca y el modo queda en tailcat", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()

		// newPreferredModeHandler stubs the tunnel start so it succeeds with a
		// known address, and points the port at a live server so the health
		// probe does not trip us back to LAN.
		h := newPreferredModeHandler(t, d)

		// autoEnableTailcatLocked spawns tailcatHealthLoop, which keeps writing
		// last_successful_mode. Bumping the epoch is the documented way to retire
		// those loops; registered after defer d.Close() so it runs first (LIFO)
		// and the loop cannot touch a closed database after the test ends.
		defer func() {
			h.mu.Lock()
			h.tunnelEpoch++
			h.mu.Unlock()
		}()

		// Seeded after construction on purpose: newTestNetworkHandler waits for
		// the boot goroutine, and that boot goes to LAN because network_mode is
		// still unset at that point.
		d.SetSetting("network_mode", "tailcat")

		if err := h.AutoEnablePreferredMode(); err != nil {
			t.Fatalf("AutoEnablePreferredMode() = %v, want nil when the tunnel starts", err)
		}

		h.mu.RLock()
		mode, enabled, addr := h.status.Mode, h.status.TailcatEnabled, h.status.TailcatAddr
		h.mu.RUnlock()

		if mode != ModeTailcat {
			t.Errorf("mode = %v, want %v after auto-enable succeeds", mode, ModeTailcat)
		}
		if !enabled {
			t.Error("TailcatEnabled = false, want true when auto-enable succeeds")
		}
		if addr != "tc://test.preferred" {
			t.Errorf("TailcatAddr = %q, want the address the tunnel reported", addr)
		}
		if stored, _ := d.GetSetting("network_mode"); stored != string(ModeTailcat) {
			t.Errorf("persisted network_mode = %q, want %q", stored, ModeTailcat)
		}
	})

	t.Run("tailcat no arranca y el modo cae a LAN", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()

		// Stubbed to always fail: the "tunnel cannot come up" half of the chain.
		h := failingPreferredModeHandler(t, d)
		d.SetSetting("network_mode", "tailcat")

		// The chain degrades on purpose and still boots, so an error here is the
		// documented contract, not a failure.
		if err := h.AutoEnablePreferredMode(); err == nil {
			t.Error("AutoEnablePreferredMode() = nil, want a degraded-boot error when no transport starts")
		}

		h.mu.RLock()
		mode, enabled := h.status.Mode, h.status.TailcatEnabled
		h.mu.RUnlock()

		if mode != ModeLAN {
			t.Errorf("mode = %v, want %v after the tunnel fails to start", mode, ModeLAN)
		}
		if enabled {
			t.Error("TailcatEnabled = true, want false when the tunnel failed to start")
		}
	})
}

// TestNetworkStatusIncludesTailcatHealthFields tests that status response includes Tailcat health fields.
func TestNetworkStatusIncludesTailcatHealthFields(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	req := httptest.NewRequest("GET", "/api/network", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for status, got %d", rec.Code)
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	// Check that Tailcat health fields are present (even if zero values)
	expectedFields := []string{
		"tailcat_enabled",
		"tailcat_addr",
		"tailcat_error",
		"tailcat_healthy",
		"tailcat_status_code",
		"tailcat_ping_ms",
		"tailcat_health_at",
	}
	for _, field := range expectedFields {
		if _, ok := resp[field]; !ok {
			t.Errorf("expected field %s in status response", field)
		}
	}
}

// TestModeTailcatConstantExists verifies the ModeTailcat constant is defined.
func TestModeTailcatConstantExists(t *testing.T) {
	if ModeTailcat != "tailcat" {
		t.Errorf("expected ModeTailcat='tailcat', got %q", ModeTailcat)
	}
	if ModeLAN != "lan" {
		t.Errorf("expected ModeLAN='lan', got %q", ModeLAN)
	}
	if ModeIntenet != "internet" {
		t.Errorf("expected ModeIntenet='internet', got %q", ModeIntenet)
	}
}

// TestHandleEnableInternetDoesNotStartTailcat tests that enabling internet mode
// doesn't implicitly start Tailcat (they are separate modes).
func TestHandleEnableInternetDoesNotStartTailcat(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Start in LAN mode
	req := httptest.NewRequest("POST", "/api/network?action=lan", strings.NewReader(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN enable failed: %s", rec.Body.String())
	}

	// Try to enable internet (will fail without cloudflared, but shouldn't start Tailcat)
	req2 := httptest.NewRequest("POST", "/api/network?action=internet", strings.NewReader(""))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	// May fail due to missing cloudflared, that's OK
	// The important thing is Tailcat is not started

	h.mu.RLock()
	tailcatEnabled := h.status.TailcatEnabled
	h.mu.RUnlock()

	if tailcatEnabled {
		t.Error("Tailcat should not be enabled when switching to internet mode")
	}
}