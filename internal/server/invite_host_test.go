package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateInviteHost(t *testing.T) {
	valid := []string{
		"maquina.tailnet.ts.net",
		"espejosync-maquina.tailnet.ts.net",
		"192.168.1.34",
		"100.64.0.7",
		"laptop",
		"Mi-PC_2",
		"2001:db8::1",
	}
	for _, h := range valid {
		if err := validateInviteHost(h); err != nil {
			t.Errorf("validateInviteHost(%q): unexpected error: %v", h, err)
		}
	}
	invalid := []string{
		"",
		"http://maquina.tailnet.ts.net",
		"https://x.example.com",
		"maquina.tailnet.ts.net:8080",
		"100.64.0.7:9091",
		"maquina/path",
		"maquina path",
		" mail.com",
		".local",
		strings.Repeat("a", 300) + ".com",
		"-leading-and-trailing-",
		"usuario.espejosync.foo/bar:80",
	}
	for _, h := range invalid {
		if err := validateInviteHost(h); err == nil {
			t.Errorf("validateInviteHost(%q): expected error, got nil", h)
		}
	}
}

func TestIsTailscaleCGNAT(t *testing.T) {
	inside := []string{"100.64.0.1", "100.127.255.255", "100.64.0.0", "100.99.0.1"}
	for _, s := range inside {
		if !isTailscaleCGNAT(net.ParseIP(s)) {
			t.Errorf("isTailscaleCGNAT(%s): expected true", s)
		}
	}
	outside := []string{"100.63.255.255", "100.128.0.1", "10.0.0.1", "192.168.1.34", "172.16.0.1"}
	for _, s := range outside {
		if isTailscaleCGNAT(net.ParseIP(s)) {
			t.Errorf("isTailscaleCGNAT(%s): expected false", s)
		}
	}
}

// TestGetInviteURLOverrideWins guards the override-first contract: the pinned
// lan_invite_host must win over any ExternalURL/LANIP a status poll may have
// minted, and must respect the effective TLS scheme.
func TestGetInviteURLOverrideWins(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	h.status.Mode = ModeLAN
	h.status.LANIP = "192.168.1.50"
	h.status.ExternalURL = "http://192.168.1.50:8080"

	if err := d.SetSetting("lan_invite_host", "100.64.0.7"); err != nil {
		t.Fatal(err)
	}
	url, ok := h.GetInviteURL()
	if !ok {
		t.Fatalf("expected GetInviteURL ok in LAN mode, got not ok")
	}
	if url != "http://100.64.0.7:8080" {
		t.Errorf("override did not win: got %q, want http://100.64.0.7:8080", url)
	}

	// TLS active → the override URL must switch scheme too (CR-01 parity).
	h.ConfigureTLS("/x/cert.pem", "/x/key.pem", true)
	url, ok = h.GetInviteURL()
	if !ok || !strings.HasPrefix(url, "https://100.64.0.7:8080") {
		t.Errorf("override URL under TLS: got %q, want https://100.64.0.7:8080", url)
	}
}

// TestSetLanInviteHostFlow exercises the full handler round-trip: set →
// status reflects host/URL → clear → back to automatic resolution.
func TestSetLanInviteHostFlow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	const hostname = "espejosync-maquina.tailnet.ts.net"

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/network?action=set_lan_invite_host", strings.NewReader(`{"host":"`+hostname+`"}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("set: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/api/network", nil)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("status: expected 200, got %d", rec2.Code)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec2.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["lan_invite_host"] != hostname {
		t.Errorf("lan_invite_host: got %v, want %s", body["lan_invite_host"], hostname)
	}
	if body["invite_host"] != hostname {
		t.Errorf("invite_host: got %v, want %s", body["invite_host"], hostname)
	}
	wantURL := "http://" + hostname + ":8080"
	if body["external_url"] != wantURL {
		t.Errorf("external_url: got %v, want %s", body["external_url"], wantURL)
	}

	// Clear: empty host removes the override.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("POST", "/api/network?action=set_lan_invite_host", strings.NewReader(`{"host":""}`))
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("clear: expected 200, got %d: %s", rec3.Code, rec3.Body.String())
	}
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest("GET", "/api/network", nil)
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("status after clear: expected 200, got %d", rec4.Code)
	}
	var body2 map[string]interface{}
	if err := json.Unmarshal(rec4.Body.Bytes(), &body2); err != nil {
		t.Fatal(err)
	}
	if body2["lan_invite_host"] != "" {
		t.Errorf("lan_invite_host after clear: got %v, want empty", body2["lan_invite_host"])
	}
	if strings.Contains(body2["external_url"].(string), hostname) {
		t.Errorf("external_url after clear still references override: %v", body2["external_url"])
	}

	// Reject payloads with a scheme/port.
	rec5 := httptest.NewRecorder()
	req5 := httptest.NewRequest("POST", "/api/network?action=set_lan_invite_host", strings.NewReader(`{"host":"http://x.example.com"}`))
	h.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusBadRequest {
		t.Fatalf("scheme payload: expected 400, got %d", rec5.Code)
	}
}
