package server

import (
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"espejosync/internal/db"
)

// bootServerForTLS builds a Server via New() with a scratch storage/DB,
// optionally pre-seeding the tls_enabled setting (preset "" leaves the key
// absent so the seed path runs). The DB and network.log handles are closed
// through t.Cleanup so TempDir cleanup works on Windows.
func bootServerForTLS(t *testing.T, configTLSEnabled bool, preset string) *Server {
	t.Helper()
	dir := t.TempDir()
	var cfg Config
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 0
	cfg.Storage.RootPath = dir
	cfg.Database.Path = filepath.Join(dir, "test.db")
	cfg.TLS.Enabled = configTLSEnabled

	if preset != "" {
		seedDB, err := db.New(cfg.Database.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err := seedDB.SetSetting("tls_enabled", preset); err != nil {
			seedDB.Close()
			t.Fatal(err)
		}
		seedDB.Close()
	}

	srv, err := New(cfg, embed.FS{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		srv.database.Close()
		if srv.network.tunnelLogFile != nil {
			srv.network.tunnelLogFile.Close()
		}
	})
	return srv
}

func TestServerTLSEnabledResolver(t *testing.T) {
	// config.yaml enabled + no persisted setting → seed "1", effective true.
	srv := bootServerForTLS(t, true, "")
	if !srv.tlsEnabled {
		t.Errorf("expected tlsEnabled=true with config enabled and no settings, got false")
	}
	if !srv.network.tlsEnabled || srv.network.tlsCertPath == "" {
		t.Errorf("expected ConfigureTLS(true) with cert paths, got enabled=%v path=%q", srv.network.tlsEnabled, srv.network.tlsCertPath)
	}
	if v, err := srv.database.GetSetting("tls_enabled"); err != nil || v != "1" {
		t.Errorf("expected seeded tls_enabled=1, got %q err=%v", v, err)
	}

	// config.yaml enabled + settings "0" → override disables TLS.
	srv2 := bootServerForTLS(t, true, "0")
	if srv2.tlsEnabled {
		t.Errorf("expected tlsEnabled=false with settings override \"0\", got true")
	}
	if srv2.network.tlsEnabled || srv2.network.tlsCertPath != "" {
		t.Errorf("expected ConfigureTLS(false) with cleared paths, got enabled=%v path=%q", srv2.network.tlsEnabled, srv2.network.tlsCertPath)
	}

	// config.yaml disabled + settings "1" → override enables TLS.
	srv3 := bootServerForTLS(t, false, "1")
	if !srv3.tlsEnabled {
		t.Errorf("expected tlsEnabled=true with settings override \"1\", got false")
	}
	if !srv3.network.tlsEnabled || srv3.network.tlsCertPath == "" {
		t.Errorf("expected ConfigureTLS(true) with cert paths, got enabled=%v path=%q", srv3.network.tlsEnabled, srv3.network.tlsCertPath)
	}
}

// TestTLSToggleActionPersistsIntent covers the Red-tab toggle contract:
// tls_enable/tls_disable persist the intent in settings and answer with
// restart_required=true; the action whitelist rejects unknown actions.
func TestTLSToggleActionPersistsIntent(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/network?action=tls_enable", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for tls_enable, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rr, ok := body["restart_required"].(bool); !ok || !rr {
		t.Errorf("expected restart_required=true, got %v", body["restart_required"])
	}
	if msg, ok := body["message"].(string); !ok || !strings.Contains(msg, "HTTPS se activar") {
		t.Errorf("expected Spanish activation message, got %v", body["message"])
	}
	if v, err := d.GetSetting("tls_enabled"); err != nil || v != "1" {
		t.Errorf("expected tls_enabled=1 after tls_enable, got %q err=%v", v, err)
	}

	// tls_disable → "0"
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/api/network?action=tls_disable", nil)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for tls_disable, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if v, err := d.GetSetting("tls_enabled"); err != nil || v != "0" {
		t.Errorf("expected tls_enabled=0 after tls_disable, got %q err=%v", v, err)
	}

	// unknown action → 400 (whitelist intact)
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("POST", "/api/network?action=unknown", nil)
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown action, got %d", rec3.Code)
	}
}

// TestInviteURLSchemeSurvivesStatusPoll guards CR-01: when the listener
// serves HTTPS in LAN mode, GetInviteURL must keep minting https:// links.
// handleStatus rebuilds ExternalURL on every poll and used to clobber the
// scheme SetTLSActive applied, so collaborators received a dead http:// link
// while readiness certified invite_url_ok=true.
func TestInviteURLSchemeSurvivesStatusPoll(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.ConfigureTLS("/x/cert.pem", "/x/key.pem", true)
	h.status.Mode = ModeLAN
	h.status.LANIP = "192.168.1.50"
	h.status.ExternalURL = "http://192.168.1.50:8080"
	h.SetTLSActive(true)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/network", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if tls, ok := body["tls"].(bool); !ok || !tls {
		t.Fatalf("expected tls=true in status response, got %v", body["tls"])
	}

	url, ok := h.GetInviteURL()
	if !ok {
		t.Fatalf("expected GetInviteURL ok in LAN mode, got not ok")
	}
	if !strings.HasPrefix(url, "https://") {
		t.Errorf("invite URL scheme clobbered after status poll: got %q, want https:// prefix", url)
	}
}

// TestInviteURLSchemeFallbackTLS guards CR-01 fallback: GetInviteURL must
// mint an https:// URL when ExternalURL is empty but TLS is active.
func TestInviteURLSchemeFallbackTLS(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.ConfigureTLS("/x/cert.pem", "/x/key.pem", true)
	h.status.Mode = ModeLAN
	h.status.LANIP = "192.168.1.50"
	h.status.ExternalURL = ""

	url, ok := h.GetInviteURL()
	if !ok {
		t.Fatalf("expected GetInviteURL ok in LAN mode, got not ok")
	}
	if !strings.HasPrefix(url, "https://") {
		t.Errorf("invite URL fallback scheme wrong under TLS: got %q, want https:// prefix", url)
	}
}

// TestHandleStopKeepsTLSTruth guards RESEARCH Pitfall 3: stopping the tunnel
// must not report TLS off when the listener still serves HTTPS. The truth
// lives in h.tlsEnabled resolved at boot.
func TestHandleStopKeepsTLSTruth(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.ConfigureTLS("/x/cert.pem", "/x/key.pem", true)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/network?action=stop", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if tls, ok := body["tls"].(bool); !ok || !tls {
		t.Errorf("expected tls=true in stop response when listener serves HTTPS, got %v", body["tls"])
	}

	// TLS inactive → stop keeps reporting false
	h.ConfigureTLS("", "", false)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/api/network?action=stop", nil)
	h.ServeHTTP(rec2, req2)
	var body2 map[string]interface{}
	if err := json.Unmarshal(rec2.Body.Bytes(), &body2); err != nil {
		t.Fatal(err)
	}
	if tls, ok := body2["tls"].(bool); !ok || tls {
		t.Errorf("expected tls=false in stop response, got %v", body2["tls"])
	}
}

// TestTLTSetupPersistsEnableHTTPS covers the initial setup checkbox: the
// handleSetup handler must persist enable_https to tls_enabled=1/0 so the
// listener decides at next boot.
func TestTLTSetupPersistsEnableHTTPS(t *testing.T) {
	// Case 1: enable_https=true → tls_enabled=1
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, nil, false)

	body := `{"password":"12345678","display_name":"Op","enable_https":true}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
	g.handleSetup(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if v, err := d.GetSetting("tls_enabled"); err != nil || v != "1" {
		t.Errorf("expected tls_enabled=1 after setup with enable_https=true, got %q err=%v", v, err)
	}

	// Case 2: enable_https absent (old client, false default) → tls_enabled=0
	d2 := newTestDB(t)
	defer d2.Close()
	h2 := newTestNetworkHandler(t, d2)
	g2 := NewGateHandler(d2, []byte("test-secret-0123456789abcdef0123456789abcdef"), h2, nil, false)

	body2 := `{"password":"12345678","display_name":"Op"}`
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(body2))
	req2.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
	g2.handleSetup(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if v, err := d2.GetSetting("tls_enabled"); err != nil || v != "0" {
		t.Errorf("expected tls_enabled=0 when enable_https absent, got %q err=%v", v, err)
	}
}