package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestEnsureFirewallRulesSkipWhenExist verifies the idempotency guard: when
// rules already exist (checkFirewallRulesExist returns true), ensureFirewallRules
// returns (false, false, nil) without spawning any netsh add calls.
func TestEnsureFirewallRulesSkipWhenExist(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	addCalled := false
	h.testAddFirewallRule = func(name, proto, port, exePath string) error {
		addCalled = true
		t.Fatal("addFirewallRule hook should not be called when rules exist")
		return nil
	}
	h.testRulesExist = func() bool { return true }
	// testIsElevated intentionally not set — check short-circuits before elevation

	rulesAdded, needsAdmin, err := h.ensureFirewallRules()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rulesAdded {
		t.Error("expected rulesAdded=false when rules already exist")
	}
	if needsAdmin {
		t.Error("expected needsAdmin=false when rules already exist")
	}
	if addCalled {
		t.Error("testAddFirewallRule should not have been invoked")
	}
}

// TestEnsureFirewallRulesNeedsAdmin verifies that when rules don't exist and
// the process is not elevated, ensureFirewallRules returns (false, true, nil)
// — needsAdmin without error — so the UI can show the admin button.
func TestEnsureFirewallRulesNeedsAdmin(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.testRulesExist = func() bool { return false }
	h.testIsElevated = func() bool { return false }
	h.testAddFirewallRule = func(name, proto, port, exePath string) error {
		t.Fatal("addFirewallRule hook should not be called when not elevated")
		return nil
	}

	rulesAdded, needsAdmin, err := h.ensureFirewallRules()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rulesAdded {
		t.Error("expected rulesAdded=false when not elevated")
	}
	if !needsAdmin {
		t.Error("expected needsAdmin=true when not elevated")
	}
}

// TestEnsureFirewallRulesAddsTwo verifies the happy path: rules don't exist,
// process is elevated, and exactly two rules are added via the hook with the
// correct names, protocols, and ports.
func TestEnsureFirewallRulesAddsTwo(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.testRulesExist = func() bool { return false }
	h.testIsElevated = func() bool { return true }

	type ruleCall struct{ name, proto, port, exePath string }
	var calls []ruleCall
	h.testAddFirewallRule = func(name, proto, port, exePath string) error {
		calls = append(calls, ruleCall{name, proto, port, exePath})
		return nil
	}

	rulesAdded, needsAdmin, err := h.ensureFirewallRules()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rulesAdded {
		t.Error("expected rulesAdded=true after adding rules")
	}
	if needsAdmin {
		t.Error("expected needsAdmin=false when elevated")
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 rule additions, got %d", len(calls))
	}

	expected := []struct{ name, proto, port string }{
		{"EspejoSync", "tcp", fmt.Sprintf("%d", h.port)},
		{"EspejoSync Discovery", "udp", "53318"},
	}
	for i, want := range expected {
		if calls[i].name != want.name {
			t.Errorf("rule %d: expected name=%q, got %q", i, want.name, calls[i].name)
		}
		if calls[i].proto != want.proto {
			t.Errorf("rule %d: expected proto=%q, got %q", i, want.proto, calls[i].proto)
		}
		if calls[i].port != want.port {
			t.Errorf("rule %d: expected port=%q, got %q", i, want.port, calls[i].port)
		}
	}
}

// TestHandleFirewallHTTPContract verifies the HTTP contract of the firewall
// action endpoint: 403+needs_admin when not elevated, 200 when elevated or
// rules already exist. Only runs on Windows (the non-Windows guard returns 400).
func TestHandleFirewallHTTPContract(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("firewall HTTP contract is Windows-only")
	}

	t.Run("not-elevated-returns-403", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return false }
		h.testIsElevated = func() bool { return false }

		req := httptest.NewRequest("POST", "/api/network?action=firewall", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &body)
		if na, ok := body["needs_admin"].(bool); !ok || !na {
			t.Errorf("expected needs_admin=true, got %v", body["needs_admin"])
		}
		if hint, ok := body["hint"].(string); !ok || !strings.Contains(hint, "netsh") {
			t.Errorf("expected hint to contain 'netsh', got %v", body["hint"])
		}
	})

	t.Run("elevated-rules-exist-returns-200", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return true }
		h.testIsElevated = func() bool { return true }

		req := httptest.NewRequest("POST", "/api/network?action=firewall", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &body)
		if skipped, ok := body["skipped"].(bool); !ok || !skipped {
			t.Errorf("expected skipped=true when rules exist, got %v", body["skipped"])
		}
	})

	t.Run("elevated-rules-added-returns-200", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return false }
		h.testIsElevated = func() bool { return true }
		h.testAddFirewallRule = func(name, proto, port, exePath string) error {
			return nil
		}

		req := httptest.NewRequest("POST", "/api/network?action=firewall", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

// TestFirewallSetupPersist verifies that handleSetup calls ensureFirewallRules
// and persists the outcome to firewall_setup_result in the reachable states.
func TestFirewallSetupPersist(t *testing.T) {
	t.Run("needs_admin", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return false }
		h.testIsElevated = func() bool { return false }
		g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

		body := `{"password":"12345678","display_name":"Op"}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
		g.handleSetup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		v, err := d.GetSetting("firewall_setup_result")
		if err != nil {
			t.Fatalf("expected firewall_setup_result to be set, got err: %v", err)
		}
		if v != "needs_admin" {
			t.Errorf("expected firewall_setup_result=needs_admin, got %q", v)
		}
	})

	t.Run("ok", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return false }
		h.testIsElevated = func() bool { return true }
		h.testAddFirewallRule = func(name, proto, port, exePath string) error { return nil }
		g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

		body := `{"password":"12345678","display_name":"Op"}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
		g.handleSetup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		v, err := d.GetSetting("firewall_setup_result")
		if err != nil {
			t.Fatalf("expected firewall_setup_result to be set, got err: %v", err)
		}
		if v != "ok" {
			t.Errorf("expected firewall_setup_result=ok, got %q", v)
		}
	})

	t.Run("skipped_existing", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return true }
		g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

		body := `{"password":"12345678","display_name":"Op"}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
		g.handleSetup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		v, err := d.GetSetting("firewall_setup_result")
		if err != nil {
			t.Fatalf("expected firewall_setup_result to be set, got err: %v", err)
		}
		if v != "skipped_existing" {
			t.Errorf("expected firewall_setup_result=skipped_existing, got %q", v)
		}
	})
}

// TestEnsureFirewallRulesReAddsWhenRuleForOtherExeOrPort is G-24.15-4A's
// firewall half: a same-named EspejoSync rule bound to ANOTHER exe or ANOTHER
// port must not short-circuit ensureFirewallRules — the rule is re-ensured
// for the exe+port actually running. A rule that already matches the current
// exe+port stays an idempotent no-op.
func TestEnsureFirewallRulesReAddsWhenRuleForOtherExeOrPort(t *testing.T) {
	exePath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		state      firewallRuleState
		wantAdd    bool
		wantExeSub string
	}{
		{
			name:    "other exe re-adds",
			state:   firewallRuleState{Program: `C:\other\espejosync.exe`, LocalPort: "8080"},
			wantAdd: true,
		},
		{
			name:    "other port re-adds",
			state:   firewallRuleState{Program: exePath, LocalPort: "9595"},
			wantAdd: true,
		},
		{
			name:    "relative program counts as mismatch",
			state:   firewallRuleState{Program: "espejosync.exe", LocalPort: "8080"},
			wantAdd: true,
		},
		{
			name:    "matching exe and port is a no-op",
			state:   firewallRuleState{Program: exePath, LocalPort: "8080"},
			wantAdd: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDB(t)
			defer d.Close()
			h := newTestNetworkHandler(t, d)

			h.testFirewallRuleState = func() (firewallRuleState, bool) { return tc.state, true }
			h.testIsElevated = func() bool { return true }
			adds := 0
			h.testAddFirewallRule = func(name, proto, port, p string) error {
				adds++
				return nil
			}

			rulesAdded, needsAdmin, err := h.ensureFirewallRules()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if needsAdmin {
				t.Error("expected needsAdmin=false when elevated")
			}
			if tc.wantAdd {
				if !rulesAdded || adds != 2 {
					t.Fatalf("mismatched rule: rulesAdded=%v adds=%d, want re-add of both rules", rulesAdded, adds)
				}
			} else if rulesAdded || adds != 0 {
				t.Fatalf("matching rule: rulesAdded=%v adds=%d, want untouched no-op", rulesAdded, adds)
			}
		})
	}
}

// TestFirewallRuleOutputMatchesExePort pins the netsh verbose parser: only a
// Program+LocalPort pair equal to the running exe and port counts as a match.
func TestFirewallRuleOutputMatchesExePort(t *testing.T) {
	verbose := "Rule Name:                            EspejoSync\r\n" +
		"Program:                              C:\\other\\espejosync.exe\r\n" +
		"LocalPort:                            9595\r\n"
	if firewallRuleMatchesExePort(verbose, `C:\other\espejosync.exe`, "9595") != true {
		t.Error("exact program+port pair should match")
	}
	if firewallRuleMatchesExePort(verbose, `C:\other\espejosync.exe`, "8080") {
		t.Error("same program, different port must not match")
	}
	if firewallRuleMatchesExePort(verbose, `C:\mine\espejosync.exe`, "9595") {
		t.Error("different program, same port must not match")
	}
	if firewallRuleMatchesExePort("Rule Name: EspejoSync\r\n", `C:\other\espejosync.exe`, "9595") {
		t.Error("output without program/localport must not match")
	}
}

// TestEnableLANInternalReEnsuresFirewallRules pins the startup path: enabling
// LAN at boot re-ensures the firewall rules for the current exe+port
// best-effort (a needsAdmin outcome is logged, never elevated, never blocking).
func TestEnableLANInternalReEnsuresFirewallRules(t *testing.T) {
	if getLANIP() == "" {
		t.Skip("no LAN IP on this machine; enableLANInternalLocked settles without IP")
	}
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.testFirewallRuleState = func() (firewallRuleState, bool) {
		return firewallRuleState{Program: `C:\stale\espejosync.exe`, LocalPort: "9091"}, true
	}
	h.testIsElevated = func() bool { return true }
	adds := 0
	h.testAddFirewallRule = func(name, proto, port, p string) error {
		adds++
		return nil
	}

	h.EnableLANInternal()
	if adds != 2 {
		t.Fatalf("EnableLANInternal did not re-ensure firewall rules: adds=%d, want 2", adds)
	}
}
