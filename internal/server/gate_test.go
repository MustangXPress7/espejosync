package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestSetupWithoutNetworkMode locks the D-08/D-09 setup contract: POST
// /api/gate/setup must succeed without the removed network_mode key, persist
// tls_enabled from enable_https, and still run ensureFirewallRules (the
// firewall_setup_result setting is written). Unknown fields in the payload
// are ignored by Go's JSON decoder, so a payload that still carries the old
// key among unknown fields must also return 200 — proving the contract no
// longer depends on that key.
func TestSetupWithoutNetworkMode(t *testing.T) {
	t.Run("no_network_mode_key", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return false }
		h.testIsElevated = func() bool { return false }
		g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

		body := `{"password":"12345678","display_name":"Op","enable_https":false}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
		g.handleSetup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if v, err := d.GetSetting("tls_enabled"); err != nil || v != "0" {
			t.Errorf("expected tls_enabled=0 from enable_https=false, got %q err=%v", v, err)
		}
		if v, err := d.GetSetting("firewall_setup_result"); err != nil || v != "needs_admin" {
			t.Errorf("expected firewall_setup_result=needs_admin, got %q err=%v", v, err)
		}
	})

	t.Run("old_key_among_unknown_fields", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.testRulesExist = func() bool { return true }
		g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

		// field-agnostic decoder: the removed key among unknown fields is ignored
		body := `{"password":"12345678","display_name":"Op","network_mode":"lan","enable_https":false}`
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
