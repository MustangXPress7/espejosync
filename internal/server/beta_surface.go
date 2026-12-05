package server

import (
	"net/http"
	"strings"
)

// betaRetiredFeature returns the human label for a network surface that is
// retired from the beta. The beta transport is Tailcat + LAN; everything else
// is post-beta (see DELETE.md).
func betaRetiredFeature(name string) (string, bool) {
	switch name {
	case "internet":
		return "Cloudflare/Internet", true
	case "frp":
		return "FRP", true
	case "relay", "relay_stop":
		return "Relay FRPS", true
	case "set_provider", "named_tunnel", "clear_named_tunnel", "clear_hostname", "update_config":
		return "La configuración de túneles alternativos", true
	case "upnp_retry":
		return "UPnP", true
	default:
		return "", false
	}
}

// betaRetiredRequest maps the production HTTP surface to a retired feature.
// The handler keeps the old code for post-beta, but the mux must not expose it:
// tests that call the handler directly still exercise that code, while real
// clients get an honest 410.
func betaRetiredRequest(r *http.Request) (string, bool) {
	path := strings.TrimPrefix(r.URL.Path, "/api/network")
	switch r.Method {
	case http.MethodGet:
		switch path {
		case "/validate_hostname":
			return "La validación de dominios de túnel", true
		case "/cloudflared_bin", "/cloudflared_state":
			return "Cloudflare", true
		}
	case http.MethodPost:
		if path == "/cloudflared_run" {
			return "Cloudflare", true
		}
		return betaRetiredFeature(r.URL.Query().Get("action"))
	}
	return "", false
}

// betaNetworkSurface wraps the network handler so retired features answer 410
// before reaching the handler. Tailcat, LAN, TLS, firewall and server mode pass
// through untouched.
func betaNetworkSurface(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if feature, ok := betaRetiredRequest(r); ok {
			writeBetaRetired(w, feature)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeBetaGone answers 410 for a retired surface. It is deliberately a JSON
// body with a hint: the UI hides these controls, but an old client or a
// bookmark must get an honest answer instead of a silent no-op.
func writeBetaGone(w http.ResponseWriter, feature, hint string) {
	writeNetworkJSON(w, http.StatusGone, map[string]interface{}{
		"error": feature + " no está disponible en la beta",
		"hint":  hint,
	})
}

// writeBetaRetired is the network-specific wrapper: the beta transport is
// Tailcat + LAN, and the alternative tunnels are post-beta.
func writeBetaRetired(w http.ResponseWriter, feature string) {
	writeBetaGone(w, feature, "La beta usa Tailcat como camino remoto y LAN como red local. Ver DELETE.md.")
}

// handleProjectQuotaRetired closes the project quota/mode surface for the beta.
// The handler and its tests stay for post-beta.
func handleProjectQuotaRetired(w http.ResponseWriter, r *http.Request) {
	writeBetaGone(w, "Las cuotas", "Se aparcan para después de la beta. Ver DELETE.md.")
}
