package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

// newPreferredModeHandler builds a handler whose Tailcat start is stubbed and
// whose port points at a live HTTP server, so the boot chain can be exercised
// without a real WireGuard tunnel (Start() needs network access to fetch the
// DERP map) and without the Tailcat health probe immediately tripping back to
// LAN (it probes http://127.0.0.1:<port>).
func newPreferredModeHandler(t *testing.T, d *db.Database) *NetworkHandler {
	t.Helper()
	h := newTestNetworkHandler(t, d)

	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(live.Close)
	h.port = live.Listener.Addr().(*net.TCPAddr).Port

	h.testStartTailcat = func() error {
		h.tailcat.mu.Lock()
		h.tailcat.running = true
		h.tailcat.addr = "tc://test.preferred"
		h.tailcat.mu.Unlock()
		return nil
	}
	return h
}

// failingPreferredModeHandler stubs Tailcat start so it always reports failure —
// the "the tunnel cannot come up" half of the fallback chain.
func failingPreferredModeHandler(t *testing.T, d *db.Database) *NetworkHandler {
	t.Helper()
	h := newTestNetworkHandler(t, d)
	h.testStartTailcat = func() error { return errTestTailcatStart }
	h.tailcat.mu.Lock()
	h.tailcat.running = false
	h.tailcat.mu.Unlock()
	return h
}

// errTestTailcatStart stands in for a real Tailcat start failure (no network,
// bad persisted key, DERP unreachable).
var errTestTailcatStart = errors.New("tailcat: no se pudo iniciar el túnel de prueba")

// TestPreferredModeDefaultsToAuto verifies an install with nothing stored keeps
// the pre-27d behaviour (Auto = resume whatever network_mode says).
func TestPreferredModeDefaultsToAuto(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	if got := h.GetPreferredMode(); got != PreferredAuto {
		t.Errorf("expected PreferredAuto when unset, got %q", got)
	}
	if got := h.GetLastSuccessfulMode(); got != "" {
		t.Errorf("expected empty last successful mode when unset, got %q", got)
	}
}

// TestSetPreferredModePersists covers the POST action: a valid mode is stored,
// and the response echoes the persisted state back for the UI.
func TestSetPreferredModePersists(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	req := httptest.NewRequest("POST", "/api/network?action=set_preferred_mode",
		strings.NewReader(`{"mode":"tailcat"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	stored, err := d.GetSetting(preferredModeSetting)
	if err != nil {
		t.Fatalf("preferred mode not persisted: %v", err)
	}
	if stored != "tailcat" {
		t.Errorf("expected stored preferred mode 'tailcat', got %q", stored)
	}
	if h.GetPreferredMode() != PreferredTailcat {
		t.Errorf("expected GetPreferredMode()==PreferredTailcat")
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["preferred_mode"] != "tailcat" {
		t.Errorf("expected response preferred_mode=tailcat, got %v", resp["preferred_mode"])
	}
	modes, ok := resp["preferred_modes"].([]interface{})
	if !ok || len(modes) != 3 {
		t.Errorf("expected 3 advertised preferred_modes, got %v", resp["preferred_modes"])
	}
}

// TestSetPreferredModeRejectsUnknown locks input validation on the
// user-facing endpoint: an unknown mode must not silently become "auto".
func TestSetPreferredModeRejectsUnknown(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	for _, body := range []string{`{"mode":"relay"}`, `{"mode":""}`, `{"mode":"LAN!"}`, `{}`} {
		req := httptest.NewRequest("POST", "/api/network?action=set_preferred_mode", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: expected 400, got %d: %s", body, rec.Code, rec.Body.String())
		}
	}

	// Nothing must have been written by a rejected request.
	if v, err := d.GetSetting(preferredModeSetting); err == nil && v != "" {
		t.Errorf("rejected request persisted %q", v)
	}
}

// TestGetPreferredModeEndpoint verifies the read endpoint serves the same shape
// the POST returns, including the human-readable label for the UI.
func TestGetPreferredModeEndpoint(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting(lastSuccessfulSetting, "tailcat")

	rec := httptest.NewRecorder()
	h.handlePreferredMode(rec, httptest.NewRequest("GET", "/api/network/preferred-mode", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["preferred_mode"] != "auto" {
		t.Errorf("expected preferred_mode=auto, got %v", resp["preferred_mode"])
	}
	if resp["last_successful_mode"] != "tailcat" {
		t.Errorf("expected last_successful_mode=tailcat, got %v", resp["last_successful_mode"])
	}
	if resp["last_successful_label"] != "Tailcat" {
		t.Errorf("expected label 'Tailcat', got %v", resp["last_successful_label"])
	}
}

// TestPowerCycleReturnsToLastWorkingMode is the core 27d criterion: stop → start
// must come back on a mode that actually worked, not on one that merely is the
// preference. Here Tailcat cannot start, so a power cycle must fall through to
// the LAN mode recorded by the last successful health check.
func TestPowerCycleReturnsToLastWorkingMode(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := failingPreferredModeHandler(t, d)

	// The owner prefers Tailcat...
	d.SetSetting(preferredModeSetting, "tailcat")
	// ...but LAN was the last mode whose health check passed.
	d.SetSetting(lastSuccessfulSetting, "lan")
	// network_mode says tailcat (that's what we were trying), Tailcat cannot come up.
	d.SetSetting("network_mode", "tailcat")

	// The chain degrades once (Tailcat unavailable) and recovers on the second
	// rung, so this is a successful boot, not a hard failure.
	if err := h.AutoEnablePreferredMode(); err != nil {
		t.Fatalf("expected boot to recover on the last successful mode: %v", err)
	}

	h.mu.RLock()
	mode := h.status.Mode
	h.mu.RUnlock()
	if mode != ModeLAN {
		t.Errorf("expected boot to land on the last working mode (LAN), got %v", mode)
	}
	// The persisted mode must match the mode we actually came up on, otherwise
	// the next boot would retry Tailcat all over again.
	if v, _ := d.GetSetting("network_mode"); v != "lan" {
		t.Errorf("expected network_mode=lan after fallback, got %q", v)
	}
}

// TestBootResumesPersistedModeWhenPreferredUnavailable walks the third rung:
// nothing preferred and no last-successful record, so the chain resumes whatever
// network_mode says — the pre-27d behaviour.
func TestBootResumesPersistedModeWhenPreferredUnavailable(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newPreferredModeHandler(t, d)

	d.SetSetting("network_mode", "tailcat")

	if err := h.AutoEnablePreferredMode(); err != nil {
		t.Fatalf("expected boot to succeed by resuming network_mode: %v", err)
	}

	h.mu.RLock()
	mode := h.status.Mode
	addr := h.status.TailcatAddr
	h.mu.RUnlock()
	if mode != ModeTailcat {
		t.Errorf("expected resumed mode tailcat, got %v", mode)
	}
	if addr != "tc://test.preferred" {
		t.Errorf("expected tailcat address to be recorded, got %q", addr)
	}
}

// TestPreferredTailcatWinsWhenAvailable verifies the chain stops at the first
// rung when the preferred transport does come up.
func TestPreferredTailcatWinsWhenAvailable(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newPreferredModeHandler(t, d)

	d.SetSetting(preferredModeSetting, "tailcat")
	d.SetSetting(lastSuccessfulSetting, "lan")
	d.SetSetting("network_mode", "lan")

	if err := h.AutoEnablePreferredMode(); err != nil {
		t.Fatalf("expected boot to succeed on the preferred mode: %v", err)
	}
	if got := h.GetStatus().Mode; got != ModeTailcat {
		t.Errorf("expected mode tailcat, got %v", got)
	}
}

// TestPreferredLANStaysInLAN verifies PreferredLAN does not get dragged into
// Tailcat by a stale network_mode=tailcat.
func TestPreferredLANStaysInLAN(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newPreferredModeHandler(t, d)

	d.SetSetting(preferredModeSetting, "lan")
	d.SetSetting("network_mode", "tailcat")

	if err := h.AutoEnablePreferredMode(); err != nil {
		t.Fatalf("expected boot to succeed: %v", err)
	}
	if got := h.GetStatus().Mode; got != ModeLAN {
		t.Errorf("expected mode lan, got %v", got)
	}
}

// TestUnifiedStatusExposesPreferredAndLastSuccessful checks the status payload
// the UI polls carries both new fields, additively.
func TestUnifiedStatusExposesPreferredAndLastSuccessful(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newPreferredModeHandler(t, d)

	d.SetSetting(preferredModeSetting, "lan")
	// Seed a last-successful mode that differs from the live one and put the
	// handler on Tailcat, so the LAN branch of handleUnifiedStatus (which
	// legitimately records its own success) cannot clobber the seeded value
	// and mask a bug in the read path.
	d.SetSetting(lastSuccessfulSetting, "internet")
	h.mu.Lock()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatHealthy = true
	h.mu.Unlock()

	rec := httptest.NewRecorder()
	h.handleUnifiedStatus(rec, httptest.NewRequest("GET", "/api/network/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["preferred_mode"] != "lan" {
		t.Errorf("expected preferred_mode=lan, got %v", resp["preferred_mode"])
	}
	if resp["last_successful_mode"] != "internet" {
		t.Errorf("expected last_successful_mode=internet, got %v", resp["last_successful_mode"])
	}
	// 27c fields must be untouched.
	for _, field := range []string{"mode", "healthy", "last_check", "fallback_count"} {
		if _, ok := resp[field]; !ok {
			t.Errorf("expected 27c field %s to remain present", field)
		}
	}
}

// TestLANHealthRecordsLastSuccessfulMode verifies the LAN branch of the unified
// health check is what writes "lan" as the last working mode.
func TestLANHealthRecordsLastSuccessfulMode(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.mu.Lock()
	h.status.Mode = ModeLAN
	h.status.LANIP = "192.168.1.50"
	h.mu.Unlock()

	rec := httptest.NewRecorder()
	h.handleUnifiedStatus(rec, httptest.NewRequest("GET", "/api/network/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if got := h.GetLastSuccessfulMode(); got != "lan" {
		t.Errorf("expected last successful mode recorded as lan, got %q", got)
	}
}

// TestUnifiedStatusOnRegisteredRoute proves the new explicit route does not
// collide with the /api/network/ subtree pattern: registering
// /api/network/preferred-mode alongside it must still route correctly.
func TestUnifiedStatusOnRegisteredRoute(t *testing.T) {
	mux := http.NewServeMux()
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	gate := func(next http.Handler) http.Handler { return next }

	mux.Handle("/api/network/", gate(h))
	mux.Handle("/api/network/preferred-mode", gate(http.HandlerFunc(h.handlePreferredMode)))

	req := httptest.NewRequest("POST", "/api/network/preferred-mode", strings.NewReader(`{"mode":"lan"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected explicit route to win over the subtree pattern, got %d: %s",
			rec.Code, rec.Body.String())
	}

	// The subtree pattern must still serve the network status endpoint.
	// Go's ServeMux 301-redirects "/api/network" to the registered subtree
	// pattern "/api/network/", so the request has to carry the trailing slash.
	req2 := httptest.NewRequest("GET", "/api/network/", nil)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected subtree pattern to still serve /api/network, got %d", rec2.Code)
	}
	var statusResp map[string]interface{}
	json.Unmarshal(rec2.Body.Bytes(), &statusResp)
	if _, ok := statusResp["mode"]; !ok {
		t.Errorf("expected mode in subtree response, got %v", statusResp)
	}
}

// TestPreferredModeRouteIsBehindGate documents the route's gating contract: it
// is registered through the gate middleware, so an unauthenticated caller never
// sees the stored preference.
func TestPreferredModeRouteIsBehindGate(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	d.SetSetting(preferredModeSetting, "tailcat")

	// With no gate cookie, GateMiddleware must refuse before the handler runs.
	gate := NewGateHandler(d, []byte("test-secret"), h, NewAuthLimiter(time.Now), false)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/network/preferred-mode", nil)
	GateMiddleware(gate)(http.HandlerFunc(h.handlePreferredMode)).ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Errorf("expected the gate to block /api/network/preferred-mode, got 200: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "tailcat") {
		t.Errorf("blocked response leaked the preferred mode: %s", rec.Body.String())
	}
}
