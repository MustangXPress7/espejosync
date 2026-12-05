package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBetaRetiredFeature(t *testing.T) {
	retired := []string{
		"internet", "frp", "relay", "relay_stop", "set_provider",
		"named_tunnel", "clear_named_tunnel", "clear_hostname",
		"update_config", "upnp_retry",
	}
	for _, name := range retired {
		if _, ok := betaRetiredFeature(name); !ok {
			t.Errorf("%q should be retired in the beta", name)
		}
	}

	kept := []string{
		"lan", "tailcat_enable", "tailcat", "tailcat_stop", "stop",
		"firewall", "tls_enable", "tls_disable", "rotate_identity",
		"set_lan_invite_host", "set_preferred_mode", "set_server_mode",
	}
	for _, name := range kept {
		if _, ok := betaRetiredFeature(name); ok {
			t.Errorf("%q should stay available", name)
		}
	}
}

func TestBetaRetiredRequest(t *testing.T) {
	cases := []struct {
		method  string
		target  string
		retired bool
		want    string
	}{
		{http.MethodGet, "/api/network/cloudflared_bin", true, "Cloudflare"},
		{http.MethodGet, "/api/network/cloudflared_state", true, "Cloudflare"},
		{http.MethodGet, "/api/network/validate_hostname?host=x", true, "La validación de dominios de túnel"},
		{http.MethodPost, "/api/network?action=frp", true, "FRP"},
		{http.MethodPost, "/api/network?action=relay", true, "Relay FRPS"},
		{http.MethodPost, "/api/network?action=set_provider", true, "La configuración de túneles alternativos"},
		{http.MethodPost, "/api/network?action=tailcat_enable", false, ""},
		{http.MethodPost, "/api/network?action=lan", false, ""},
		{http.MethodPost, "/api/network?action=tailcat", false, ""},
		{http.MethodGet, "/api/network/status", false, ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		feature, retired := betaRetiredRequest(req)
		if retired != tc.retired {
			t.Errorf("%s %s: retired = %v, want %v", tc.method, tc.target, retired, tc.retired)
			continue
		}
		if retired && feature != tc.want {
			t.Errorf("%s %s: feature = %q, want %q", tc.method, tc.target, feature, tc.want)
		}
	}
}

func TestBetaNetworkSurface(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := betaNetworkSurface(next)

	cases := []struct {
		method string
		target string
		want   int
	}{
		{http.MethodPost, "/api/network?action=frp", http.StatusGone},
		{http.MethodGet, "/api/network/cloudflared_bin", http.StatusGone},
		{http.MethodPost, "/api/network?action=tailcat_enable", http.StatusOK},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.target, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d: %s", tc.method, tc.target, rec.Code, tc.want, rec.Body.String())
		}
	}
}
