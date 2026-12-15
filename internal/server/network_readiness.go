package server

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"

	"github.com/tailscale/tailcat"
)

// shareAcceptMaxAttempts is the maximum number of attempts to contact the owner
// during share acceptance (primary LAN URL + Tailcat fallback).
const shareAcceptMaxAttempts = 3

// shareAcceptRetryDelay is the delay between share acceptance retry attempts.
const shareAcceptRetryDelay = 10 * time.Second

// Grupo readiness de NetworkHandler: readiness + modos + boot + peers/discovery/transport/share (AutoEnable*Mode, bootModeLocked, loops de fallback), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - validPreferredNetworkMode
//   - parsePreferredNetworkMode
//   - GetPreferredMode
//   - GetLastSuccessfulMode
//   - noteSuccessfulModeLocked
//   - lastSuccessfulModeLabel
//   - preferredModePayload
//   - handlePreferredMode
//   - handleReadiness
//   - autoTunnelPlan
//   - AutoEnableInternet
//   - autoEnableInternetLocked
//   - AutoEnablePreferredMode
//   - bootModeLocked
//   - autoEnableTailcatLocked
//   - fallbackToLANLocked
//   - handleListPeers
//   - handleDiscoveryStatus
//   - handleTransport
//   - handlePair
//   - handleShare
//   - handleShareIncoming
//   - handleListShares
//   - handleAcceptShare
//   - handleRejectShare

// validPreferredNetworkMode reports whether raw names a known preference.
// Unlike the tolerant parse below it rejects unknown values, so a user-facing
// endpoint can answer 400 instead of silently rewriting the value to Auto.
func validPreferredNetworkMode(raw string) bool {
	switch PreferredNetworkMode(strings.ToLower(strings.TrimSpace(raw))) {
	case PreferredAuto, PreferredLAN, PreferredTailcat:
		return true
	}
	return false
}

// parsePreferredNetworkMode maps a stored/POSTed value onto a known preference.
// Unknown values degrade to PreferredAuto rather than erroring: a row written by
// a newer build (or hand-edited in SQLite) must not wedge the boot chain.
func parsePreferredNetworkMode(raw string) PreferredNetworkMode {
	if !validPreferredNetworkMode(raw) {
		return PreferredAuto
	}
	return PreferredNetworkMode(strings.ToLower(strings.TrimSpace(raw)))
}

// handleTailcat starts the embedded tailcat tunnel. The first enable generates
// and persists a server identity (picking the nearest DERP region); later
// enables reuse it and are fully offline.
// This is the legacy action that starts Tailcat without changing the network mode.
// For mode-coordinated Tailcat, use action=tailcat_enable.
// GetPreferredMode returns the persisted boot preference, defaulting to
// PreferredAuto when nothing is stored yet (fresh installs and every install
// created before 27d-gap).
func (h *NetworkHandler) GetPreferredMode() PreferredNetworkMode {
	if h.database == nil {
		return PreferredAuto
	}
	raw, err := h.database.GetSetting(preferredModeSetting)
	if err != nil || raw == "" {
		return PreferredAuto
	}
	return parsePreferredNetworkMode(raw)
}

// GetLastSuccessfulMode returns the mode recorded by the last health check that
// passed, or "" when no check has succeeded yet.
func (h *NetworkHandler) GetLastSuccessfulMode() string {
	if h.database == nil {
		return ""
	}
	raw, err := h.database.GetSetting(lastSuccessfulSetting)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(raw)
}

// noteSuccessfulModeLocked records mode as the last one that actually worked,
// so a power cycle can come back up on it. Callers are the health probes (which
// hold h.mu) and the LAN branch of handleUnifiedStatus. It writes only when the
// value changes, so a healthy server costs no DB write per probe.
// Caller must hold h.mu.
func (h *NetworkHandler) noteSuccessfulModeLocked(mode NetworkMode) {
	if h.database == nil || mode == "" {
		return
	}
	value := string(mode)
	if h.GetLastSuccessfulMode() == value {
		return
	}
	if err := h.database.SetSetting(lastSuccessfulSetting, value); err != nil {
		slog.Warn("network: failed to persist last successful mode", "mode", value, "error", err)
		return
	}
	slog.Info("network: last successful mode updated", "mode", value)
}

// lastSuccessfulModeLabel renders a stored mode the way the status endpoint
// names it, so the UI does not have to know the raw settings values.
func lastSuccessfulModeLabel(mode NetworkMode) string {
	switch mode {
	case ModeLAN:
		return "LAN"
	case ModeTailcat:
		return "Tailcat"
	case ModeIntenet:
		return "Relay"
	default:
		return string(mode)
	}
}

// preferredModePayload is the shared shape for GET/POST /api/network/preferred-mode.
// preferred_modes lets the UI build the selector options from one source of
// truth instead of hardcoding the list next to the Go constants.
func (h *NetworkHandler) preferredModePayload() map[string]interface{} {
	last := h.GetLastSuccessfulMode()
	label := "ninguno todavía"
	if last != "" {
		label = lastSuccessfulModeLabel(NetworkMode(last))
	}
	return map[string]interface{}{
		"preferred_mode":        string(h.GetPreferredMode()),
		"last_successful_mode":  last,
		"last_successful_label": label,
		"preferred_modes": []string{
			string(PreferredAuto),
			string(PreferredLAN),
			string(PreferredTailcat),
		},
	}
}

// handlePreferredMode reads or updates the boot preference (27d-gap).
//
//	GET  /api/network/preferred-mode -> {preferred_mode, last_successful_mode, …}
//	POST /api/network/preferred-mode {"mode":"auto|lan|tailcat"}
//
// The POST is also reachable as POST /api/network?action=set_preferred_mode so
// the UI can reuse the shared networkAction() helper every other network
// control goes through. Changing the preference does not switch the live mode —
// it only decides what a restart comes up on; use action=lan / tailcat_enable
// for that.
func (h *NetworkHandler) handlePreferredMode(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeNetworkJSON(w, http.StatusOK, h.preferredModePayload())
		return
	}
	if r.Method != http.MethodPost {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"error": "method not allowed",
		})
		return
	}

	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "cuerpo inválido: {" + `"mode":"auto|lan|tailcat"` + "}",
		})
		return
	}
	if !validPreferredNetworkMode(req.Mode) {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "modo desconocido",
			"hint":  "Valores válidos: auto, lan, tailcat.",
		})
		return
	}
	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "base de datos no disponible",
		})
		return
	}

	mode := parsePreferredNetworkMode(req.Mode)
	if err := h.database.SetSetting(preferredModeSetting, string(mode)); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo guardar el modo preferido",
		})
		return
	}
	slog.Info("network: preferred mode set", "mode", mode)

	payload := h.preferredModePayload()
	payload["message"] = "modo preferido guardado"
	writeNetworkJSON(w, http.StatusOK, payload)
}

// handleReadiness reports whether the node is ready to collaborate (RD-01) in
// a single read-only probe: TLS/CA state, a live firewall probe, elevation,
// the LAN IP and the external invite URL. It never mutates anything — no
// certutil, no netsh add, no settings writes — so the frontend panel (14-06)
// can poll it freely.
func (h *NetworkHandler) handleReadiness(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// 18-01 (D-18-04): ?force=true bypasses the FRP port-check TTL cache so
	// the UI can re-probe on demand; the forced result is still re-cached, so
	// the next tab-gated poll does not re-dial.
	forceFRPCheck := r.URL.Query().Get("force") == "true"

	// Settings are nil-safe (a handler without a database reports defaults).
	// The tls_enabled seed from Server.New guarantees the key exists in
	// production; absent here means "no intent" → "0".
	tlsIntent := "0"
	caThumb := ""
	caStatus := ""
	fwAttempt := ""
	// 18-01 (D-18-16): FRP tunnel state for the readiness payload. Absent
	// require_frp_port_check behaves as "true" (seed-on-read — stricter, and
	// no ALTER TABLE); the check only exists for the provider key "frp".
	tunnelProvider := ""
	frpServerAddr := ""
	requireFRPCheck := true
	if h.database != nil {
		if v, err := h.database.GetSetting("tls_enabled"); err == nil && v != "" {
			tlsIntent = v
		}
		if v, err := h.database.GetSetting("ca_thumbprint"); err == nil {
			caThumb = v
		}
		if v, err := h.database.GetSetting("ca_install_status"); err == nil {
			caStatus = v
		}
		if v, err := h.database.GetSetting("firewall_setup_result"); err == nil {
			fwAttempt = v
		}
		if v, err := h.database.GetSetting("tunnel_provider"); err == nil {
			tunnelProvider = v
		}
		if v, err := h.database.GetSetting("frp_server_addr"); err == nil {
			frpServerAddr = v
		}
		if v, err := h.database.GetSetting("require_frp_port_check"); err == nil && v != "" {
			requireFRPCheck = v == "true"
		}
	}

	tlsActive := h.tlsEnabled
	tlsPending := (tlsIntent == "1") != tlsActive

	// caInstalled is gated by ca_status: only "" or "installed" may reach the
	// thumbprint comparison. "skipped" = CA not applicable (non-Windows/Docker,
	// 14-01 persists the skipped marker there), "failed" = install error,
	// "installing" = in flight — none of them claim installed.
	caInstalled := false
	if (caStatus == "" || caStatus == "installed") && tlsActive && h.tlsCertPath != "" && caThumb != "" {
		if thumb, err := caThumbprint(h.tlsCertPath); err == nil && thumb == caThumb {
			caInstalled = true
		}
	}

	fwExist := h.checkFirewallRulesExist() // live probe (netsh show rule, read-only)
	elev := isElevated()
	lanIP := getLANIP()
	inviteURL, inviteOK := h.GetInviteURL()

	ready := (!tlsActive || caInstalled || caStatus == "skipped") &&
		(fwExist || !elev) &&
		inviteOK && lanIP != ""

	// Tunnel status for domain_configured readiness check (D-16-10)
	tunnelActive := h.status.Mode == ModeIntenet && h.status.TunnelURL != "" && h.status.TunnelURL != "Waiting for tunnel URL..."
	tunnelHostname := ""
	tunnelURL := h.status.TunnelURL
	tunnelHostnameExpiresAt := ""
	tunnelHostnameExpiring := false
	tunnelHostnameExpired := false
	if h.database != nil {
		if val, err := h.database.GetSetting("tunnel_hostname"); err == nil {
			tunnelHostname = val
		}
		if val, err := h.database.GetSetting("tunnel_hostname_expires_at"); err == nil {
			tunnelHostnameExpiresAt = val
		}
	}
	// Evaluate expiry status (server-side clock, single source of truth)
	if tunnelHostnameExpiresAt != "" {
		tunnelHostnameExpiring, tunnelHostnameExpired = evaluateHostnameExpiry(time.Now(), tunnelHostnameExpiresAt)
	}

	// 18-01 (D-18-01/D-18-04): FRP control-port state served from the SAME
	// cache the validate_hostname save gate uses, so the 5s tab-gated poll is
	// cheap after the first probe (TTL 5m). Only the provider=frp branch
	// probes; other providers always report false with an empty timestamp.
	frpPortAccessible := false
	frpPortError := ""
	frpPortCheckedAt := ""
	if tunnelProvider == "frp" && frpServerAddr != "" {
		res := h.frpPortCheck(frpServerAddr, forceFRPCheck)
		frpPortAccessible = res.Ok
		frpPortError = res.ErrMsg
		frpPortCheckedAt = res.CheckedAt.Format(time.RFC3339)
	}

	// 18-02 (D-18-14): Cloudflare named-tunnel credentials state for the 18-03
	// banner chip. Only the provider=cloudflared + kind=named branch validates
	// (reads the saved file with the SAME validator that gates the save); every
	// other provider reports false with no error, never misleading the user.
	cfCredentialsValid := false
	cfCredentialsError := ""
	cfTunnelKind := ""
	cfCredentialsFile := ""
	if h.database != nil {
		if v, err := h.database.GetSetting("tunnel_kind"); err == nil {
			cfTunnelKind = v
		}
		if v, err := h.database.GetSetting("cf_credentials_file"); err == nil {
			cfCredentialsFile = v
		}
	}
	if tunnelProvider == "cloudflared" && cfTunnelKind == "named" && cfCredentialsFile != "" {
		raw, err := os.ReadFile(expandEnvVars(cfCredentialsFile))
		if err != nil {
			cfCredentialsError = fmt.Sprintf("no se puede leer el archivo de credenciales: %v", err)
		} else if _, err := validateCredentialsJSON(raw); err != nil {
			cfCredentialsError = err.Error()
		} else {
			cfCredentialsValid = true
		}
	}

	slog.Debug("network: readiness probed", "ready", ready, "tls_active", tlsActive, "tunnel_hostname", tunnelHostname, "tunnel_active", tunnelActive, "tunnel_hostname_expires_at", tunnelHostnameExpiresAt, "tunnel_hostname_expiring", tunnelHostnameExpiring, "tunnel_hostname_expired", tunnelHostnameExpired, "cf_credentials_valid", cfCredentialsValid)

	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"ready":                      ready,
		"tls_active":                 tlsActive,
		"tls_pending_restart":        tlsPending,
		"ca_installed":               caInstalled,
		"ca_status":                  caStatus,
		"firewall_setup_result":      fwAttempt,
		"firewall_rules_exist":       fwExist,
		"is_elevated":                elev,
		"lan_ip":                     lanIP,
		"port":                       h.port,
		"invite_url":                 inviteURL,
		"invite_url_ok":              inviteOK,
		"tunnel_hostname":            tunnelHostname,
		"tunnel_active":              tunnelActive,
		"tunnel_url":                 tunnelURL,
		"tunnel_hostname_expires_at": tunnelHostnameExpiresAt,
		"tunnel_hostname_expiring":   tunnelHostnameExpiring,
		"tunnel_hostname_expired":    tunnelHostnameExpired,
		// 18-01 (D-18-16): FRP port-check state for the readiness chip/gate
		"tunnel_provider":        tunnelProvider,
		"require_frp_port_check": requireFRPCheck,
		"frp_port_accessible":    frpPortAccessible,
		"frp_port_error":         frpPortError,
		"frp_port_checked_at":    frpPortCheckedAt,
		// 18-02 (D-18-14): Cloudflare credentials state for the banner chip
		"cf_credentials_valid": cfCredentialsValid,
		"cf_credentials_error": cfCredentialsError,
	})
}

// autoTunnelPlan resolves which tunnel the persisted settings ask for at
// startup. Returns "named" when a named tunnel is configured and complete,
// "quick" otherwise. Pure DB read, no side effects — unit-testable.
func (h *NetworkHandler) autoTunnelPlan() string {
	if h.database == nil {
		return "quick"
	}
	if val, err := h.database.GetSetting("tunnel_kind"); err == nil && val == "named" {
		if cfg := h.readNamedTunnelConfig(); cfg != nil {
			return "named"
		}
		return "quick"
	}
	return "quick"
}

// AutoEnableInternet relaunches the persisted internet tunnel at startup when
// the DB still stores network_mode=internet. It prefers a named tunnel when
// configured, else falls back to a quick tunnel. The tunnel URL is captured
// asynchronously (quick) or known up front (named), and the health loop starts
// probing it right away. Returns an error (warned, never fatal) when no tunnel
// can be started.
func (h *NetworkHandler) AutoEnableInternet() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.database == nil {
		return fmt.Errorf("database not available")
	}
	mode, err := h.database.GetSetting("network_mode")
	if err != nil || mode != "internet" {
		return nil
	}
	if h.tunnel != nil {
		slog.Info("network: tunnel already running at startup, skipping auto-enable")
		return nil
	}
	return h.autoEnableInternetLocked()
}

// autoEnableInternetLocked starts the configured internet tunnel (named when
// configured, else quick) without consulting network_mode — the boot chain in
// AutoEnablePreferredMode already decided internet is what should run, and the
// persisted network_mode may still name the mode that just failed.
// Caller must hold h.mu.
func (h *NetworkHandler) autoEnableInternetLocked() error {
	if h.tunnel != nil {
		slog.Info("network: tunnel already running, skipping internet resume")
		return nil
	}
	if h.autoTunnelPlan() == "named" {
		if cfg := h.readNamedTunnelConfig(); cfg != nil {
			if err := h.launchNamedTunnel(cfg); err == nil {
				slog.Info("network: internet mode resumed (named)", "url", h.status.TunnelURL)
				return nil
			} else {
				slog.Warn("network: persisted named tunnel failed, falling back to quick", "error", err)
			}
		} else {
			slog.Warn("network: persisted named tunnel config incomplete, falling back to quick")
		}
	}
	if err := h.launchQuickTunnel(); err != nil {
		slog.Warn("network: internet mode could not be resumed", "error", err)
		return err
	}
	slog.Info("network: internet mode resumed (quick)")
	return nil
}

// AutoEnablePreferredMode brings the server back up on the transport the owner
// asked for (27d-gap). Resolution order, each step best-effort:
//
//  1. the persisted preferred mode (auto by default);
//  2. the last mode whose health check passed — this is what makes a power
//     cycle land back on a mode that actually worked here;
//  3. resume whatever network_mode says (the pre-27d behaviour);
//  4. LAN, which always works.
//
// Steps 1 and 3 collapse into the same call: "auto" simply means "resume
// network_mode", so a fresh install behaves exactly as it did before. Only a
// real failure advances the chain, and the returned error describes what was
// tried — the caller only warns, the server boots either way.
func (h *NetworkHandler) AutoEnablePreferredMode() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.database == nil {
		return fmt.Errorf("database not available")
	}

	preferred := string(h.GetPreferredMode())
	var failures []string
	if err := h.bootModeLocked(preferred); err != nil {
		failures = append(failures, fmt.Sprintf("%s (%v)", preferred, err))
		slog.Warn("network: preferred mode not available at boot, falling back", "preferred", preferred, "error", err)
	} else {
		slog.Info("network: boot mode resolved from preference", "mode", preferred)
		return nil
	}

	// "auto" and "lan" both resolve unconditionally, so reaching this point
	// means the preferred transport could not be brought up at all.
	if last := h.GetLastSuccessfulMode(); last != "" && last != preferred {
		if err := h.bootModeLocked(last); err != nil {
			failures = append(failures, fmt.Sprintf("%s (%v)", last, err))
			slog.Warn("network: last successful mode not available at boot, falling back to LAN", "last_successful", last, "error", err)
		} else {
			slog.Info("network: boot mode resolved from last successful mode", "mode", last)
			return nil
		}
	}

	h.enableLANInternalLocked()
	return fmt.Errorf("network: ningún modo persistido pudo iniciarse (%s); arrancado en LAN",
		strings.Join(failures, ", "))
}

// bootModeLocked attempts to bring mode up and reports whether it worked. An
// empty, "auto" or unknown mode means "resume whatever network_mode already
// says", which is how a boot with no preference stored behaves.
// Caller must hold h.mu.
func (h *NetworkHandler) bootModeLocked(mode string) error {
	switch mode {
	case string(ModeLAN):
		h.enableLANInternalLocked()
		return nil
	case string(ModeTailcat):
		return h.autoEnableTailcatLocked()
	case string(ModeIntenet):
		return h.autoEnableInternetLocked()
	}
	switch persisted, _ := h.database.GetSetting("network_mode"); persisted {
	case string(ModeTailcat):
		return h.autoEnableTailcatLocked()
	case string(ModeIntenet):
		return h.autoEnableInternetLocked()
	default:
		h.enableLANInternalLocked()
		return nil
	}
}

// autoEnableTailcatLocked starts the embedded Tailcat tunnel, moves the server
// into Tailcat mode and propagates the address. Caller must hold h.mu.
func (h *NetworkHandler) autoEnableTailcatLocked() error {
	if h.tailcat == nil {
		return fmt.Errorf("tailcat not available")
	}
	if running, _, _ := h.tailcat.Snapshot(); running {
		slog.Info("network: Tailcat already running, skipping auto-enable")
		return nil
	}
	if err := h.startTailcat(); err != nil {
		return fmt.Errorf("no se pudo reanudar el túnel tailcat: %w", err)
	}
	tcAddr := h.tailcat.Addr()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = tcAddr
	h.status.TailcatError = ""
	h.status.ExternalURL = tcAddr
	h.status.LANIP = getLANIP()
	h.persistedTunnelURL = tcAddr
	if h.database != nil {
		h.database.SetSetting("network_mode", "tailcat")
		h.database.SetSetting("tunnel_url", tcAddr)
	}
	slog.Info("network: Tailcat mode resumed", "addr", tcAddr)

	// Start health check loop for Tailcat after a delay so the HTTP server
	// has time to be ready (autoEnableTailcatLocked runs during boot, before
	// the listener starts). Without this delay the first probe hits a
	// connection-refused and triggers an immediate fallback to LAN.
	go func() {
		time.Sleep(5 * time.Second)
		h.mu.RLock()
		epoch := h.tunnelEpoch
		h.mu.RUnlock()
		h.tailcatHealthLoop(epoch)
	}()

	// Propagate Tailcat address to remote projects (bridge mirrors: is_bridge=1)
	h.propagateServerURLToRemoteProjects(tcAddr, tcAddr, h.port)

	// Propagate Tailcat address to ALL collaborator remote projects (is_bridge=0)
	// Server-global mode: the Tailcat tunnel serves the entire server.
	if h.database != nil && IsServerMode(h.database) {
		collabProjects, err := h.database.ListCollaboratorRemoteProjects()
		if err == nil {
			for _, rp := range collabProjects {
				if err := h.database.UpdateRemoteProjectTailcat(int64(rp.ID), tcAddr, h.port); err != nil {
					slog.Warn("network: failed to update collaborator remote project tailcat (auto)", "rp_id", rp.ID, "error", err)
				}
			}
		} else {
			slog.Warn("network: failed to list collaborator remote projects for Tailcat propagation (auto)", "error", err)
		}
	}
	return nil
}

// autoEnableTailcatIfKeyExists starts Tailcat on boot if a Tailcat key exists
// in settings and the current network mode is not internet/cloudflare/FRP.
// This enables Tailcat as a default fallback transport when LAN is unavailable,
// independent of server_mode. Best-effort: failures are only warned.
func (h *NetworkHandler) autoEnableTailcatIfKeyExists() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.database == nil {
		return fmt.Errorf("database not available")
	}
	if h.tailcat == nil {
		return fmt.Errorf("tailcat not available")
	}

	// Check if tailcat_key exists
	tk, err := h.database.GetSetting("tailcat_key")
	if err != nil || tk == "" {
		return nil // No key configured, nothing to do
	}

	// Check current network_mode - skip if internet/cloudflare/FRP
	nm, _ := h.database.GetSetting("network_mode")
	if nm == "internet" || nm == "cloudflare" || nm == "frp" {
		return nil // Tunnel modes take precedence
	}

	// Check if Tailcat is already running
	if running, _, _ := h.tailcat.Snapshot(); running {
		slog.Info("network: Tailcat already running, skipping key-based auto-enable")
		return nil
	}

	// Start Tailcat
	if err := h.startTailcat(); err != nil {
		return fmt.Errorf("no se pudo iniciar el túnel tailcat: %w", err)
	}

	tcAddr := h.tailcat.Addr()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = tcAddr
	h.status.TailcatError = ""
	h.status.ExternalURL = tcAddr
	h.status.LANIP = getLANIP()
	h.persistedTunnelURL = tcAddr

	if h.database != nil {
		h.database.SetSetting("network_mode", "tailcat")
		h.database.SetSetting("tunnel_url", tcAddr)
	}

	slog.Info("network: Tailcat auto-enabled (key-based)", "addr", tcAddr)

	// Start health check loop for Tailcat after a delay so the HTTP server
	// has time to be ready. Without this delay the first probe hits a
	// connection-refused and triggers an immediate fallback to LAN.
	go func() {
		time.Sleep(5 * time.Second)
		h.mu.RLock()
		epoch := h.tunnelEpoch
		h.mu.RUnlock()
		h.tailcatHealthLoop(epoch)
	}()

	// Propagate Tailcat address to remote projects (bridge mirrors: is_bridge=1)
	h.propagateServerURLToRemoteProjects(tcAddr, tcAddr, h.port)

	// Propagate Tailcat address to ALL collaborator remote projects (is_bridge=0)
	// Server-global mode: the Tailcat tunnel serves the entire server.
	if h.database != nil && IsServerMode(h.database) {
		collabProjects, err := h.database.ListCollaboratorRemoteProjects()
		if err == nil {
			for _, rp := range collabProjects {
				if err := h.database.UpdateRemoteProjectTailcat(int64(rp.ID), tcAddr, h.port); err != nil {
					slog.Warn("network: failed to update collaborator remote project tailcat (auto)", "rp_id", rp.ID, "error", err)
				}
			}
		} else {
			slog.Warn("network: failed to list collaborator remote projects for Tailcat propagation (auto)", "error", err)
		}
	}
	return nil
}

// fallbackToLANLocked performs an emergency fallback to LAN mode when Tailcat
// or any tunnel becomes unhealthy. Caller must hold h.mu.
func (h *NetworkHandler) fallbackToLANLocked() {
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
	if h.tunnel != nil {
		h.tunnel.Kill()
		h.tunnel = nil
	}
	h.tunnelEpoch++
	h.status.Mode = ModeLAN
	h.status.TailcatEnabled = false
	h.status.TailcatAddr = ""
	h.status.TailcatError = ""
	h.status.TunnelPID = 0
	h.status.TunnelURL = ""
	h.status.TunnelHealthy = false
	h.persistedTunnelURL = ""
	h.status.LANIP = getLANIP()
	h.status.FallbackCount++ // Track automatic fallback
	var newURL string
	if h.status.LANIP != "" {
		newURL = h.lanURL(h.status.LANIP, h.port)
		h.status.ExternalURL = newURL
	}
	if h.database != nil {
		h.database.SetSetting("network_mode", "lan")
		h.database.SetSetting("tunnel_url", "")
	}
	slog.Info("network: fallback to LAN mode triggered", "ip", h.status.LANIP, "fallback_count", h.status.FallbackCount)
	if newURL != "" {
		h.propagateServerURLToRemoteProjects(newURL, "", 0)
	}
}

func (h *NetworkHandler) handleListPeers(w http.ResponseWriter, r *http.Request) {
	if h.discovery == nil {
		writeNetworkJSON(w, http.StatusOK, []DiscoveredPeer{})
		return
	}
	peers := h.discovery.GetPeers()
	writeNetworkJSON(w, http.StatusOK, peers)
}

// PeerAddrForDID resolves a DID to a discovered LAN peer address. Adding a
// contact by DID alone only has a dialable destination while that peer is
// announcing itself on the LAN; without a match the request waits in the
// address book instead of being sent to a made-up target.
func (h *NetworkHandler) PeerAddrForDID(did string) (string, int) {
	if h == nil || h.discovery == nil || strings.TrimSpace(did) == "" {
		return "", 0
	}
	for _, p := range h.discovery.GetPeers() {
		if p.DID == did && p.IP != "" && p.Port > 0 && p.Port <= 65535 {
			return p.IP, p.Port
		}
	}
	return "", 0
}

func (h *NetworkHandler) handleDiscoveryStatus(w http.ResponseWriter, r *http.Request) {
	localIP := getLANIP()
	status := map[string]interface{}{
		"local_ip":       localIP,
		"hostname":       h.discovery.hostname,
		"discovery_port": discoveryPort,
		"app_port":       h.port,
		"listening":      h.discovery.conn != nil,
		"peer_count":     len(h.discovery.GetPeers()),
	}
	writeNetworkJSON(w, http.StatusOK, status)
}

func (h *NetworkHandler) handlePair(w http.ResponseWriter, r *http.Request) {
	writeNetworkJSON(w, http.StatusGone, map[string]interface{}{
		"error": "pair flow replaced by share-request/share-incoming",
		"hint":  "use POST /api/network/share-request on the sharing instance",
	})
}

// handleShare sends a share invitation to a discovered peer. The project is
// NOT created on the peer; instead the peer receives a pending incoming share
// the user can accept/reject with a local folder.
// cleanShareFolderPath normalizes a project-relative share folder
// (22.11-05 D-12 rollout): must start with /, may not escape with ..,
// redundant separators and trailing slashes collapse. Reports false
// instead of guessing when the shape is wrong.
func cleanShareFolderPath(folder string) (string, bool) {
	folder = strings.TrimSpace(folder)
	if folder == "" || !strings.HasPrefix(folder, "/") {
		return "", false
	}
	parts := strings.Split(folder, "/")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", false
		}
		kept = append(kept, p)
	}
	return "/" + strings.Join(kept, "/"), true
}

// custodianAddressForProject returns the durable address of the custodio that
// hosts a project when this node is the authority. The owner keeps a
// remote_projects row pointing at the server that accepted the hosted copy;
// that row's server_url and Tailcat identity are the addresses a collaborator
// must dial (PRODUCT "cadena de custodia", INV-14 "Tailcat primero, LAN como
// proveedor"). Returns empty when there is no hosting row or when the only
// candidate is this node itself — an invite must never point back at the
// authority, which is what made the collaborator dial itself in the E2E flow.
func custodianAddressForProject(d *db.Database, projectID int64, ownURL string) (serverURL, tcAddr string, tcPort int) {
	if d == nil || projectID == 0 {
		return "", "", 0
	}
	rp, err := d.GetRemoteProjectByProjectID(projectID)
	if err != nil || rp == nil || rp.RevokedAt != nil || strings.TrimSpace(rp.ServerURL) == "" {
		return "", "", 0
	}
	if ownURL != "" && strings.EqualFold(strings.TrimSuffix(rp.ServerURL, "/"), strings.TrimSuffix(ownURL, "/")) {
		return "", "", 0
	}
	return rp.ServerURL, rp.TailcatAddr, int(rp.TailcatPort)
}

// hostedInviteCustodian reports whether a project lives on a DISTINCT
// custodian and returns the triple the invite must sign. The predicate is the
// existence of a live hosting row that does not point back at this node — NOT
// the emptiness of custodianAddressForProject's triple, which is identical for
// "no row" and "self-hosted row" (G-23.18-1). A missing custodian Tailcat
// identity is NOT a reason to refuse the invitation: Tailcat is a transport
// preference, not a precondition for deferred delivery (INV-14). The signed
// custodian_url is still a verified, reachable destination — clientFor falls
// back to plain HTTP/LAN when TailcatAddr is empty — so the invite is minted
// and parked and the inviter is told honestly that the collaborator will see
// it on wake (INV-12). Only the dead authority must never be signed as the
// destination, and that is already excluded by the hosting-row check.
func hostedInviteCustodian(database *db.Database, projectID int64, ownURL string) (hosted bool, serverURL, tcAddr string, tcPort int, err error) {
	serverURL, tcAddr, tcPort = custodianAddressForProject(database, projectID, ownURL)
	if database == nil || projectID == 0 {
		return false, serverURL, tcAddr, tcPort, nil
	}
	rp, rerr := database.GetRemoteProjectByProjectID(projectID)
	if rerr != nil || rp == nil || rp.RevokedAt != nil || strings.TrimSpace(rp.ServerURL) == "" {
		return false, serverURL, tcAddr, tcPort, nil
	}
	if ownURL != "" && strings.EqualFold(strings.TrimSuffix(rp.ServerURL, "/"), strings.TrimSuffix(ownURL, "/")) {
		return false, serverURL, tcAddr, tcPort, nil
	}
	if strings.TrimSpace(rp.TailcatAddr) == "" {
		// URL-only invitation: the custodian has no tunnel identity yet, but
		// its signed HTTP address is enough for a waking collaborator to pull
		// over LAN/direct. Never fall back to the authority's own address.
		slog.Warn("invite: hosted custodian has no Tailcat identity; signing URL-only invite",
			"project_id", projectID, "server_url", serverURL)
		return true, serverURL, "", 0, nil
	}
	return true, serverURL, tcAddr, tcPort, nil
}

// globalIDFromShareToken reads the signed global project identity from an
// authority token. Only the token's signature vouches for it; an empty result
// means an older token without the claim and callers keep the legacy path.
func globalIDFromShareToken(token string) string {
	claims, err := ValidateJoinTokenByDID(strings.TrimSpace(token))
	if err != nil || claims == nil {
		return ""
	}
	return strings.TrimSpace(claims.GlobalProjectID)
}

// mintInviteForProject is the single mint + fail-closed point shared by the
// four invite entries (share, cross-machine, degraded card and manual link).
// authorityURL is where the live join validates the HMAC; the custodian triple
// travels in dedicated signed claims for the offline collaborator.
func mintInviteForProject(database *db.Database, secret []byte, identity *crypto.Identity, authorityURL, projectName string, projectID int64, folderPath, access, recipientDID string, expiresAt time.Time, localTcAddr string, localTcPort int, localCertFingerprint string) (token, custURL, custTcAddr string, custTcPort int, hosted bool, err error) {
	hosted, custURL, custTcAddr, custTcPort, err = hostedInviteCustodian(database, projectID, authorityURL)
	if err != nil {
		return "", "", "", 0, false, err
	}
	if !hosted {
		// No hosting row, or a self-hosted row: the node is its own custodian.
		// Keep the historical local behaviour verbatim.
		custURL, custTcAddr, custTcPort = authorityURL, localTcAddr, localTcPort
	}
	// The cert fingerprint claim is only meaningful when this node is the
	// custodian (same node). For a remote hosted custodian we do not know its
	// certificate fingerprint, so we must not claim our own.
	certFP := ""
	if !hosted {
		certFP = strings.TrimSpace(localCertFingerprint)
	}
	// G-24.15-5A: the signed invite carries the project's stable global
	// identity, never just the local integer that repeats on every node.
	globalID, _ := database.GlobalIDForProject(projectID)
	token, err = GenerateAuthorityJoinTokenForCustodian(secret, identity, authorityURL, custURL, custTcAddr, custTcPort,
		projectName, projectID, folderPath, access, recipientDID, expiresAt, certFP, globalID)
	if err != nil {
		return "", "", "", 0, hosted, err
	}
	return token, custURL, custTcAddr, custTcPort, hosted, nil
}

func (h *NetworkHandler) handleShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PeerIP     string `json:"peer_ip"`
		PeerPort   int    `json:"peer_port"`
		ProjectID  int64  `json:"project_id"`
		FolderPath string `json:"folder_path"`
		Access     string `json:"access"`
		// 23.5: a contact may be reachable only through its advertised HTTP URL
		// or its Tailcat tunnel (normal across NAT). LAN ip:port stays first
		// preference; these are the fallbacks that make "Invitar" work without
		// handing the owner a manual token link.
		PeerServerURL   string `json:"peer_server_url"`
		PeerTailcatAddr string `json:"peer_tailcat_addr"`
		// 23.17.1-10: buildCardInviteBody marks an ordinary collaborator
		// invitation with card_invite=true. That is a grant to a person, not
		// hosting project bytes on a custodio, so the D-27/D-29 admission
		// guard must not run for it (INV-13: the "Invitar" button).
		CardInvite bool `json:"card_invite"`
		// 23.18-13: the addressed collaborator DID travels in the existing
		// card-invite body (buildCardInviteBody already sends it). It names
		// the recipient of the parked row; no handshake field is added.
		JoinerDID string `json:"joiner_did"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "invalid request body",
		})
		return
	}
	hasLAN := req.PeerIP != "" || req.PeerPort != 0
	if hasLAN && (req.PeerIP == "" || req.PeerPort <= 0 || req.PeerPort > 65535) {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "peer_ip y peer_port deben ser válidos",
		})
		return
	}
	if !hasLAN && strings.TrimSpace(req.PeerServerURL) == "" && strings.TrimSpace(req.PeerTailcatAddr) == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "falta una dirección alcanzable del contacto (LAN, URL o Tailcat)",
		})
		return
	}
	if req.FolderPath == "" {
		req.FolderPath = "/"
	}
	// 22.11-05 (D-12 rollout): folder_path is project-relative, never a
	// server path — validate its shape fail-closed (leading slash, no ..
	// escape after cleaning). Existence inside the project tree is checked
	// at sync time; the token must never carry an escape.
	cleanFolder, folderOK := cleanShareFolderPath(req.FolderPath)
	if !folderOK {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "carpeta inválida: usa una ruta dentro del proyecto como / o /footage",
		})
		return
	}
	req.FolderPath = cleanFolder
	if req.Access == "" {
		req.Access = "rw"
	}
	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "database not available",
		})
		return
	}
	ownerID, err := h.database.GetOperatorUserID()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no operator user found — configure the gate first",
		})
		return
	}
	// 23.4: Contact request (project_id==0) is not a project share; skip
	// project ownership checks. The owner sends a contact request to a peer
	// server so the operator can accept/reject and create mutual contacts.
	isContactRequest := req.ProjectID == 0
	// CR-02 (D-29/INV-11): on the hosting path the client must not choose the
	// delivery target. peerPostTargets tries peer_ip:peer_port first, so a POST
	// naming a verified custodian in peer_server_url but an arbitrary host in
	// peer_ip would pass the admission guard and still deliver the signed
	// token to that host. Hosting uses only the validated URL/Tailcat address.
	if !isContactRequest && !req.CardInvite && (req.PeerIP != "" || req.PeerPort != 0) {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "En el alojamiento en servidor no se admiten direcciones IP/puerto del cliente; usa la URL del servidor o su dirección Tailcat.",
		})
		return
	}
	var project *db.Project
	if !isContactRequest {
		if !h.database.IsProjectOwner(req.ProjectID, ownerID) {
			writeNetworkJSON(w, http.StatusForbidden, map[string]interface{}{
				"error": "only the project owner can share it",
			})
			return
		}
		// VerifiedAt + ContactKindServer gate the custodian below (D-27/D-29):
		// hosting a project needs a mutually accepted custodian on the
		// operator's contact list, checked before any token is minted. A card
		// invite is a grant to a collaborator, not hosting, so it is outside
		// this gate.
		p, err := h.database.GetProjectByID(req.ProjectID)
		if err != nil {
			writeNetworkJSON(w, http.StatusNotFound, map[string]interface{}{
				"error": "project not found",
			})
			return
		}
		project = p
	}

	// D-27/D-29 (23.17.1-10): the real hosting entry point, not contact
	// creation, is where custodian admission belongs. Reuse the same
	// primitives as autoHostOperator (operator contacts, VerifiedAt and Kind),
	// with no second deciding path. Reject before token generation,
	// AddShareInvite, shareData or any POST to the peer (INV-09/10/11).
	// Card invites (project_id>0 + card_invite=true) grant a collaborator
	// access to the project; they do not host bytes on a custodian, so the
	// admission guard is scoped to the hosting path only (CR-01).
	custodianDID := ""
	if !isContactRequest && !req.CardInvite {
		peerURL := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(req.PeerServerURL, "/")))
		peerTC := strings.TrimSpace(req.PeerTailcatAddr)
		contacts, cerr := h.database.GetContacts(ownerID)
		if cerr != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no se pudo verificar la conexión de custodio",
			})
			return
		}
		custodian := false
		for _, c := range contacts {
			if c.VerifiedAt == "" || c.Kind != db.ContactKindServer {
				continue
			}
			contactURL := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(c.ServerURL, "/")))
			if (peerURL != "" && contactURL == peerURL) ||
				(peerTC != "" && strings.EqualFold(strings.TrimSpace(c.TailcatAddr), peerTC)) {
				custodian = true
				custodianDID = strings.TrimSpace(c.DID)
				break
			}
		}
		if !custodian {
			writeNetworkJSON(w, http.StatusForbidden, map[string]interface{}{
				"error": "Solo se puede alojar en una conexión de custodio aceptada mutuamente.",
			})
			return
		}
	}

	lanIP := getLANIP()
	if lanIP == "" {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no LAN IP detected",
		})
		return
	}
	// lanURL reads h.tlsEnabled, which the status poll writes under h.mu, so
	// the lock has to be held here too. Scoped to the single call because
	// GetInviteURL() below takes the same lock itself.
	h.mu.RLock()
	serverURL := h.lanURL(lanIP, h.port)
	h.mu.RUnlock()
	if ext, ok := h.GetInviteURL(); ok {
		serverURL = ext
	}
	expiresAt := h.database.ParkingExpiry()
	// Una única invitación: token firmado cuyo server_url es la URL del túnel
	// en modo internet (GetInviteURL), más la información tailcat completa
	// (tc_addr + puerto TCP exacto del servicio) para colaboradores detrás de
	// NAT. La identidad se genera automáticamente en la primera invitación —
	// sin paso manual obligatorio. El push LAN al peer es únicamente la
	// entrega directa de esta misma invitación.
	// The authority's own identity is resolved separately. The invite for a
	// hosted project must name the custodio, never this node; the shared mint
	// below resolves the triple and fails closed when it is incomplete.
	authorityURL := serverURL
	localTcAddr := h.TailcatAddrForInvite()
	localTcPort := 0
	if localTcAddr != "" {
		localTcPort = h.port
	}
	tcAddr, tcPort := localTcAddr, localTcPort
	projectName := "Contacto"
	if project != nil {
		projectName = project.Name
	}
	var token string
	var tokenErr error
	if isContactRequest {
		token = fmt.Sprintf("contact-request-%d-%d", ownerID, time.Now().UnixNano())
	} else {
		// One self-verifiable authority-signed token serves both the awake
		// delivery and the deferred parking path. serverURL already resolves to
		// the custodian for hosted projects, so it is also the signed
		// custodian_url the collaborator uses when the authority is offline.
		identity, identityErr := NewIdentityHandler(h.database).GetOrCreateIdentity()
		if identityErr != nil || identity == nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no se pudo firmar la invitación con la identidad de la autoridad",
			})
			return
		}
		localCertFP := ""
		if h.tlsCertPath != "" {
			if fp, fpErr := caThumbprint(h.tlsCertPath); fpErr == nil {
				localCertFP = fp
			}
		}
		tk, custURL, custTc, custPort, hosted, mintErr := mintInviteForProject(
			h.database, h.joinSecret, identity, authorityURL, project.Name, project.ID,
			req.FolderPath, req.Access, req.JoinerDID, expiresAt, localTcAddr, localTcPort, localCertFP)
		if mintErr != nil {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{"error": mintErr.Error()})
			return
		}
		if !isContactRequest {
			if hosted {
				slog.Info("network/share: addressing invite to hosted custodian",
					"project_id", req.ProjectID, "server_url", custURL)
			} else {
				// Beta limitation: no node-level failover. Without a hosting row
				// the invite necessarily carries this node's own address; say so.
				slog.Warn("network/share: no custodian registered for project; invite uses this node's own address (host the project before inviting collaborators)",
					"project_id", req.ProjectID)
			}
		}
		// The delivered payload keeps its historical shape: hosted projects
		// advertise the custodian URL, while the token keeps the authority URL
		// for the live HMAC join plus the custodian triple in signed claims.
		serverURL, tcAddr, tcPort = custURL, custTc, custPort
		token = tk
		if err := h.database.AddShareInvite(token, project.ID, ownerID, req.FolderPath, req.Access, expiresAt, serverURL); err != nil {
			slog.Warn("network/share: failed to persist invite", "error", err)
		}
	}
	_ = tokenErr
	_ = projectName
	// Persist on the owner too so Gestión de Miembros lists this share-link
	// as an invitation (Pendiente until accepted). Delivery to the peer is
	// the critical path; a failed INSERT only hides the row in the modal.
	// (contact requests are not persisted on the owner side)

	// Payload idéntico al de Invitar Miembro: el colaborador recibe el MISMO
	// token firmado por cualquier canal (push LAN o enlace manual). Ambos
	// se reflejan como la misma invitación en Gestión de Miembros.
	shareProjectID := int64(0)
	if project != nil {
		shareProjectID = project.ID
	}
	invitePayload := map[string]interface{}{
		"project_id":   shareProjectID,
		"project_name": projectName,
		"folder_path":  req.FolderPath,
		"access":       req.Access,
		"expires_at":   expiresAt.Format(time.RFC3339),
		"token":        token,
		"server_url":   serverURL,
		"tc_addr":      tcAddr,
		"tc_port":      tcPort,
	}
	fromDID := ""
	if ident, identErr := NewIdentityHandler(h.database).GetOrCreateIdentity(); identErr == nil && ident != nil {
		fromDID = ident.UserID
	}
	shareData := map[string]interface{}{
		"token":        token,
		"server_url":   serverURL,
		"project_id":   shareProjectID,
		"project_name": projectName,
		"folder_path":  req.FolderPath,
		"access":       req.Access,
		"expires_at":   expiresAt.Format(time.RFC3339),
		"tc_addr":      tcAddr,
		"tc_port":      tcPort,
		"from_name":    shareFromName(h.database),
		"from_did":     fromDID,
	}
	// share-incoming requires a canonical payload signed with this node's
	// Ed25519 identity; to_did targets the share-incoming recipient (the
	// peer/custodian), NOT the joiner the invitation is addressed to; ts+nonce
	// are fresh. custodianDID is the verified contact matching the peer.
	toDID := custodianDID
	if toDID == "" {
		toDID = strings.TrimSpace(req.JoinerDID)
	}
	shareBody, signErr := signShareIncoming(h.database, crypto.SignedPayload{
		ToDID:         toDID,
		Token:         token,
		ServerURL:     serverURL,
		FromServerURL: authorityURL,
		ProjectID:     shareProjectID,
		ProjectName:   projectName,
		FolderPath:    req.FolderPath,
		Access:        req.Access,
		ExpiresAt:     expiresAt.Format(time.RFC3339),
		TcAddr:        tcAddr,
		TcPort:        tcPort,
		FromName:      shareFromName(h.database),
	})
	if signErr != nil {
		slog.Warn("network/share: could not sign share-incoming", "error", signErr)
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo firmar la invitación con la identidad de la autoridad",
		})
		return
	}
	// WR-09-03 (D-02): this is the second Conexiones entry for a card invite.
	// It feeds the SAME parked queue as /api/projects/members instead of
	// POSTing to the peer's share-incoming. The custodian admission guard
	// above stays scoped to hosting; a card invite is outside it (CR-01).
	if req.CardInvite {
		members := &ProjectMembersHandler{Database: h.database, Port: h.port, Network: h}
		if strings.TrimSpace(req.JoinerDID) != "" && parkCardInviteInCustodian(members, project,
			req.JoinerDID, token, req.FolderPath, req.Access, expiresAt, shareData,
			req.PeerIP, req.PeerPort, req.PeerServerURL, req.PeerTailcatAddr, tcAddr, tcPort) {
			slog.Info("network/share: card invite parked in custodian", "project", project.Name, "recipient", req.JoinerDID)
			invitePayload["message"] = "Invitación enviada al custodio; aparecerá en los Pendientes del colaborador al despertar."
			invitePayload["parked"] = true
			invitePayload["delivered"] = true
			writeNetworkJSON(w, http.StatusOK, invitePayload)
			return
		}
		// No verified custodio hop: the signed link is the explicit backstop.
		// Never claim delivery (INV-12), and never push to the peer here.
		msg := "No se pudo entregar la invitación al custodio; usa el enlace para invitar manualmente"
		invitePayload["message"] = msg
		invitePayload["error"] = msg
		invitePayload["parked"] = false
		invitePayload["delivered"] = false
		writeNetworkJSON(w, http.StatusOK, invitePayload)
		return
	}
	targets := peerPostTargets(h.port, req.PeerIP, req.PeerPort, req.PeerServerURL, req.PeerTailcatAddr, 0)
	resp, err := postJSONToTargets(targets, "/api/network/share-incoming", shareBody)
	if err != nil || resp == nil {
		slog.Warn("network/share: failed to reach peer", "peer_ip", req.PeerIP, "peer_url", req.PeerServerURL, "peer_tailcat", req.PeerTailcatAddr, "error", err)
		msg := "no se pudo contactar con el peer; revisa que su firewall permita el puerto entrante o que su túnel esté activo — usa el enlace para invitar manualmente"
		invitePayload["message"] = msg
		invitePayload["error"] = msg
		if err != nil {
			invitePayload["detail"] = err.Error()
		}
		writeNetworkJSON(w, http.StatusBadGateway, invitePayload)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	peerLabel := firstNonEmpty(req.PeerIP, req.PeerServerURL, req.PeerTailcatAddr)
	slog.Info("network/share: project shared", "project", projectName, "peer", peerLabel)
	invitePayload["message"] = fmt.Sprintf("Invitación enviada a %s", peerLabel)
	writeNetworkJSON(w, http.StatusOK, invitePayload)
}

// shareIncomingTSWindow bounds how far `ts` may be from local time; an invite
// outside the window is rejected as stale or future-dated. shareIncomingNonceTTL
// is how long a consumed `nonce` is remembered to block replay; it spans the
// timestamp window on both sides. shareIncomingMaxBytes caps the signed body.
const (
	shareIncomingTSWindow  = 5 * time.Minute
	shareIncomingNonceTTL  = 10 * time.Minute
	shareIncomingMaxBytes  = 1 << 20
	contactRequestProjName = "Contacto"
)

// handleShareIncoming (public endpoint, but NOT unverified) stores a share
// invitation received from another instance only after cryptographic
// verification. The request must carry a canonical payload signed with the
// sender's existing Ed25519 identity (see internal/crypto.VerifyEnvelope):
//
//   - no signature / foreign key / altered byte / invalid signature -> 401, no row;
//   - from_did is DERIVED from the verified signature, never a declared field;
//   - to_did must equal this node's local identity -> 401 otherwise;
//   - ts must be inside shareIncomingTSWindow -> 401 otherwise;
//   - nonce is single-use per sender with TTL and purge -> replay -> 401;
//
// Only then is anything persisted. server_url is corroborated against known
// addresses of the verified contact; a mismatch leaves the row pending with no
// outgoing download and no auto-host. No new credential and no unsigned path.
func (h *NetworkHandler) handleShareIncoming(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"error": "method not allowed",
		})
		return
	}
	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "database not available",
		})
		return
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, shareIncomingMaxBytes))
	if err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "invalid request body"})
		return
	}
	var env crypto.SignedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "firma no válida"})
		return
	}

	// --- Cryptographic verification BEFORE anything is persisted. ----------
	req, fromDID, err := crypto.VerifyEnvelope(env)
	if err != nil {
		slog.Warn("network/share-incoming: rejected; signature not verified", "error", err)
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "firma no válida"})
		return
	}
	// from_did is the verified signer, not a declared body field. req.FromDID
	// inside the signed payload must equal it; any separate value is ignored.
	fromDID = strings.TrimSpace(fromDID)

	// to_did must equal this node's local identity.
	localDID, derr := h.localIdentityDID()
	if derr != nil || localDID == "" {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{"error": "local identity unavailable"})
		return
	}
	if strings.TrimSpace(req.ToDID) == "" || !strings.EqualFold(strings.TrimSpace(req.ToDID), localDID) {
		slog.Warn("network/share-incoming: rejected; to_did does not match local identity")
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "to_did no corresponde a este nodo"})
		return
	}

	// A node must never sign an invitation addressed to itself. Without this
	// guard a self-addressed contact request creates an unnamed contact that
	// resolves to this same node (the server "registers itself as owner").
	// Keep it before nonce/state so a rejected self-share leaves no row.
	if strings.EqualFold(strings.TrimSpace(fromDID), strings.TrimSpace(localDID)) {
		slog.Warn("network/share-incoming: rejected; self-addressed share")
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "from_did no puede ser este nodo"})
		return
	}

	// Timestamp window.
	ts, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(req.TS))
	if err != nil {
		// RFC3339 (second precision) is also acceptable.
		ts, err = time.Parse(time.RFC3339, strings.TrimSpace(req.TS))
	}
	if err != nil || !withinShareWindow(ts, shareIncomingTSWindow) {
		slog.Warn("network/share-incoming: rejected; ts outside window")
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "ts fuera de ventana"})
		return
	}

	// Anti-replay: a nonce is single-use per sender. Empty nonce is rejected.
	nonce := strings.TrimSpace(req.Nonce)
	if nonce == "" {
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "nonce requerido"})
		return
	}

	// Allow project_id=0 for contact requests (project_name="Contacto").
	// For regular project shares, project_id must be > 0.
	isContactRequest := req.ProjectID == 0 && req.ProjectName == contactRequestProjName
	if strings.TrimSpace(req.Token) == "" || strings.TrimSpace(req.ServerURL) == "" || (!isContactRequest && req.ProjectID == 0) {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "token, server_url and project_id required",
		})
		return
	}

	// Consume the nonce only after the signed payload has passed verification
	// and shape checks, and before anything is persisted.
	nonceOK, nerr := h.database.ConsumeShareNonce(nonce, fromDID, time.Now(), shareIncomingNonceTTL)
	if nerr != nil {
		slog.Error("network/share-incoming: nonce check failed", "error", nerr)
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{"error": "failed to check nonce"})
		return
	}
	if !nonceOK {
		slog.Warn("network/share-incoming: rejected; nonce repetido")
		writeNetworkJSON(w, http.StatusUnauthorized, map[string]interface{}{"error": "nonce repetido"})
		return
	}
	folderPath := req.FolderPath
	if folderPath == "" {
		folderPath = "/"
	}
	access := req.Access
	if access == "" {
		access = "rw"
	}
	expiresAt := h.database.ParkingExpiry()
	if t, perr := time.Parse(time.RFC3339, req.ExpiresAt); perr == nil {
		expiresAt = t
	}

	// D-0.2.0: an accepted (verified) connection is the authority to host, so
	// a declared URL we do not know can no longer turn its project into a
	// pending request. The signed token is untouched, but the TRANSPORT uses
	// the contact's known address: never POST the grant or download bytes to
	// an address chosen solely by the sender (24.3 SSRF guard stays intact).
	// Unknown senders get no override and still land as pending.
	if trustedURL, trustedTc := h.trustedContactAddress(fromDID); trustedURL != "" || trustedTc != "" {
		if trustedURL != "" {
			req.ServerURL = trustedURL
		}
		if trustedTc != "" {
			req.TcAddr = trustedTc
		}
	}

	// Contact requests collapse repeats from the same DID into one pending row:
	// a retry (or a second click) must never paint two cards or leave two
	// capabilities for the same handshake.
	if isContactRequest {
		if _, err := h.database.UpsertIncomingContactRequest(req.Token, req.FromName, req.ServerURL, req.TcAddr, req.TcPort, fromDID, expiresAt); err != nil {
			slog.Error("network/share-incoming: failed to store contact request", "error", err)
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to store contact request",
			})
			return
		}
	} else {
		// FromServerURL is the authority/owner's own URL (return address for
		// the accept handshake). ServerURL may be the custodian's URL for
		// hosted projects; use FromServerURL when present so accept reaches
		// the authority that signed the token, never the custodian. Fall back
		// to ServerURL for shares signed before this field existed.
		fromURL := req.ServerURL
		if req.FromServerURL != "" {
			fromURL = req.FromServerURL
		}
		share, err := h.database.CreateIncomingShare(req.Token, req.FromName, fromURL, req.ProjectID, req.ProjectName, folderPath, access, expiresAt, req.TcAddr, req.TcPort, fromDID)
		if err != nil {
			slog.Error("network/share-incoming: failed to store share", "error", err)
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to store incoming share",
			})
			return
		}
		// A server hosts projects from connections it already accepted: the
		// share is accepted on the spot (data folder + owner handshake) even
		// when the sender declared a URL we have never seen. maybeAutoHostProject
		// re-checks server mode and the verified contact via autoHostOperator,
		// so unknown senders still land as pending and are never hosted.
		h.maybeAutoHostProject(share, fromDID)
	}
	slog.Info("network/share-incoming: invite stored", "project", req.ProjectName, "from", req.FromName, "from_did", fromDID, "tc_addr", req.TcAddr, "tc_port", req.TcPort)
	writeNetworkJSON(w, http.StatusOK, map[string]string{
		"message": "share invitation received",
	})
}

// localIdentityDID returns this node's local Ed25519 DID, creating the identity
// if needed. to_did on an incoming signed share must match it.
func (h *NetworkHandler) localIdentityDID() (string, error) {
	if h == nil || h.database == nil {
		return "", errors.New("database not available")
	}
	ident, err := NewIdentityHandler(h.database).GetOrCreateIdentity()
	if err != nil || ident == nil {
		return "", err
	}
	return strings.TrimSpace(ident.UserID), nil
}

// withinShareWindow reports whether ts is within window of now (both stale and
// future-dated timestamps are rejected).
func withinShareWindow(ts time.Time, window time.Duration) bool {
	if ts.IsZero() {
		return false
	}
	delta := time.Since(ts)
	if delta < 0 {
		delta = -delta
	}
	return delta <= window
}

// newShareNonce returns a fresh random anti-replay nonce.
func newShareNonce() string {
	b := make([]byte, 16)
	if _, err := cryptorand.Read(b); err != nil {
		// Fall back to a timestamp-derived nonce; uniqueness is still enforced
		// at the receiver. crypto/rand failure is not expected in practice.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// signShareIncoming fills in signer identity, ts and nonce, signs the canonical
// payload with the local Ed25519 identity, and returns the wire envelope. No new
// credential is minted; the signature reuses this node's existing identity.
func signShareIncoming(database *db.Database, p crypto.SignedPayload) ([]byte, error) {
	if database == nil {
		return nil, errors.New("database not available")
	}
	ident, err := NewIdentityHandler(database).GetOrCreateIdentity()
	if err != nil || ident == nil || len(ident.PrivateKey) == 0 {
		return nil, errors.New("no se pudo firmar con la identidad local")
	}
	p.FromDID = strings.TrimSpace(ident.UserID)
	if p.FromDID == "" {
		return nil, errors.New("identidad local sin DID")
	}
	p.TS = time.Now().UTC().Format(time.RFC3339Nano)
	p.Nonce = newShareNonce()
	env, err := crypto.SignPayload(p, ident.PrivateKey)
	if err != nil {
		return nil, err
	}
	return json.Marshal(env)
}

// trustedContactAddress returns the known transport address of an accepted
// connection. D-0.2.0 uses it to host a verified contact's project even when
// the share declares a URL we have never seen: the grant is still the
// authority-signed token, but the callback and the download go to an address
// already on file, never to one chosen solely by the sender. An unknown or
// unverified sender has no known address and keeps the pending path.
func (h *NetworkHandler) trustedContactAddress(fromDID string) (string, string) {
	if h == nil || h.database == nil || strings.TrimSpace(fromDID) == "" {
		return "", ""
	}
	operatorID := resolveLocalOperator(h.database)
	if operatorID <= 0 {
		return "", ""
	}
	contact, err := h.database.GetContactByDID(operatorID, fromDID)
	if err != nil || contact == nil || contact.VerifiedAt == "" {
		return "", ""
	}
	return strings.TrimSpace(contact.ServerURL), strings.TrimSpace(contact.TailcatAddr)
}

func (h *NetworkHandler) handleListShares(w http.ResponseWriter, r *http.Request) {
	shares, err := h.database.ListIncomingShares()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "failed to list incoming shares",
		})
		return
	}
	// The UI polls this list every 10s: use that as the retry tick for contact
	// requests whose peer was not reachable when they were created.
	h.sweepOutgoingContactRequests(shares)
	writeNetworkJSON(w, http.StatusOK, shares)
}

// sweepOutgoingContactRequests retries pending contact requests this node sent
// when their target DID is now visible on the LAN. It is bounded: at most one
// attempt per row per minute, and only while the row is still pending. No new
// queue is introduced — the durable row already exists; this just re-uses the
// existing delivery function from an already-polled read.
func (h *NetworkHandler) sweepOutgoingContactRequests(shares []db.IncomingShare) {
	if h == nil || h.database == nil || h.discovery == nil {
		return
	}
	now := time.Now()
	active := map[int64]bool{}
	for _, s := range shares {
		if s.Direction != db.ShareDirectionOut || s.Status != "pending" || !s.IsContactRequest() {
			continue
		}
		active[s.ID] = true
		h.contactRetryMu.Lock()
		last, seen := h.contactRetryAt[s.ID]
		// Aligned with the UI poll of /api/network/shares (10s). A one-minute
		// throttle made owner->server contact requests appear up to a minute
		// after the peer became discoverable, while server->LAN shares (sent
		// synchronously) showed up on the first poll. Does not touch
		// parkingBackoff (D-23.14-02).
		if seen && now.Sub(last) < 10*time.Second {
			h.contactRetryMu.Unlock()
			continue
		}
		if h.contactRetryAt == nil {
			h.contactRetryAt = map[int64]time.Time{}
		}
		h.contactRetryAt[s.ID] = now
		h.contactRetryMu.Unlock()

		ip, port := h.PeerAddrForDID(s.ToDID)
		if ip == "" {
			continue
		}
		share := s
		peerURL := fmt.Sprintf("http://%s:%d", ip, port)
		go deliverContactRequest(h.database, h, h.port, share.FromDID, share.ToDID, peerURL, "", 0, share.Token, share.ExpiresAt)
	}
	h.contactRetryMu.Lock()
	for id := range h.contactRetryAt {
		if !active[id] {
			delete(h.contactRetryAt, id)
		}
	}
	h.contactRetryMu.Unlock()
}

// serverProjectFolder resolves where a hosted project lives inside the server's
// data folder: <server_data_dir>/<sanitized project name>. The name is reduced
// to a safe leaf so a project called "../x" can never escape the data root;
// the final containment check still runs through checkSavePath.
func (h *NetworkHandler) serverProjectFolder(projectName string) string {
	dataDir := ""
	if h != nil && h.database != nil {
		if v, err := h.database.GetSetting("server_data_dir"); err == nil {
			dataDir = strings.TrimSpace(v)
		}
	}
	if dataDir == "" {
		dataDir = "./data"
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		absData = dataDir
	}
	projName := projectName
	if projName == "" {
		projName = "Proyecto"
	}
	safe := strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '_'
		default:
			return r
		}
	}, projName)
	safe = strings.TrimSpace(safe)
	if safe == "" {
		safe = "Proyecto"
	}
	return filepath.Join(absData, safe)
}

// autoHostOperator is the ONE admission decision on the server (D-15/D-16).
// It is taken when the connection is accepted: once the operator has verified
// the peer's DID, that user has carte blanche to host every project it shares.
// There is no second, per-project approval, so maybeAutoHostProject and the
// manual handleAcceptShare reuse this exact same gate rather than deciding
// admission again. Capacity never re-asks admission (D-18): exhaustion only
// raises the persistent warning served by /api/server/capacity, so a full
// server returns no 4xx rejection and opens no waiting queue (INV-02/10).
func (h *NetworkHandler) autoHostOperator(fromDID string) (int64, bool) {
	if h == nil || h.database == nil || !IsServerMode(h.database) {
		return 0, false
	}
	if !db.IsDIDShape(strings.TrimSpace(fromDID)) {
		return 0, false
	}
	operatorID := resolveLocalOperator(h.database)
	if operatorID <= 0 {
		return 0, false
	}
	contact, err := h.database.GetContactByDID(operatorID, fromDID)
	if err != nil || contact == nil || contact.VerifiedAt == "" {
		return 0, false
	}
	return operatorID, true
}

// maybeAutoHostProject accepts a project share in the background on a server
// that already knows the sender. It reuses the exact manual accept path through
// handleAcceptShare, so hosting has one implementation, not two.
func (h *NetworkHandler) maybeAutoHostProject(share *db.IncomingShare, fromDID string) {
	if share == nil || share.IsContactRequest() {
		return
	}
	operatorID, ok := h.autoHostOperator(fromDID)
	if !ok {
		return
	}
	folder := h.serverProjectFolder(share.ProjectName)
	if err := os.MkdirAll(folder, 0755); err != nil {
		slog.Warn("network/share-incoming: auto-host mkdir failed", "path", folder, "error", err)
		return
	}
	abs, errJSON, ok := checkSavePath(folder, true)
	if !ok {
		slog.Warn("network/share-incoming: auto-host folder rejected", "path", folder, "detail", errJSON)
		return
	}
	shareID := share.ID
	projectName := share.ProjectName
	go func() {
		body, _ := json.Marshal(map[string]interface{}{"share_id": shareID, "local_path": abs})
		req, rerr := http.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(body))
		if rerr != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(context.WithValue(req.Context(), UserIDKey, operatorID))
		rec := &discardJSONWriter{}
		h.handleAcceptShare(rec, req)
		if rec.status != http.StatusOK {
			slog.Warn("network/share-incoming: auto-host failed; share stays pending for manual accept",
				"share_id", shareID, "project", projectName, "status", rec.status)
			return
		}
		slog.Info("network/share-incoming: project auto-hosted", "share_id", shareID, "project", projectName, "path", abs)
	}()
}

// discardJSONWriter absorbs a handler response for internal fire-and-forget
// calls (auto-host): the caller only needs the status code, never the body.
type discardJSONWriter struct {
	header http.Header
	status int
}

func (w *discardJSONWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *discardJSONWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return len(b), nil
}

func (w *discardJSONWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

// joinedAccept is the subset of the authority's /api/project/join/accept
// response the accept tail consumes. The offline custodian-verify fallback
// fills OwnerDID/OwnerName/ServerURL and the custodian triple from the locally
// verified token instead of a live response; every other field stays zero so
// the shared post-accept tail behaves exactly as on the live path.
type joinedAccept struct {
	ProjectID          int64    `json:"project_id"`
	Username           string   `json:"username"`
	Password           string   `json:"password"`
	Warnings           []string `json:"warnings"`
	OwnerDID           string   `json:"owner_did"`
	OwnerName          string   `json:"owner_name"`
	ServerURL          string   `json:"server_url"`
	TailcatAddr        string   `json:"tailcat_addr"`
	TailcatPort        int      `json:"tailcat_port"`
	CustodianServerURL string   `json:"custodian_server_url"`
	CustodianTcAddr    string   `json:"custodian_tc_addr"`
	CustodianTcPort    int      `json:"custodian_tc_port"`
}

// The deferred invitation no longer carries a parallel Ed25519 delegation.
// The share's own token is verified with ValidateJoinTokenByDID in the offline
// accept fallback: its authority signature, recipient DID, project and
// custodian address are all in the one signed artifact.

// handleAcceptShare joins the owner's project with the token stored in the
// incoming share, saves the remote project with the chosen local folder, and
// performs an initial pull of the owner's tree.
// For contact requests (project_id=0, project_name="Contacto"): creates mutual
// contact bidirectionally without project sync.
func (h *NetworkHandler) handleAcceptShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ShareID   int64  `json:"share_id"`
		LocalPath string `json:"local_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "invalid request body",
		})
		return
	}
	share, err := h.database.GetIncomingShare(req.ShareID)
	if err != nil {
		writeNetworkJSON(w, http.StatusNotFound, map[string]interface{}{
			"error": "share not found",
		})
		return
	}
	if share.Status != "pending" {
		writeNetworkJSON(w, http.StatusConflict, map[string]interface{}{
			"error": "share already resolved",
		})
		return
	}
	// An outgoing row is this node's own request; it can only be answered by
	// the peer's callback, never accepted/rejected from the local list.
	if share.Direction == db.ShareDirectionOut {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "esta solicitud la enviaste tú: espera la respuesta del contacto",
		})
		return
	}

	// Detect contact request: project_id=0 and project_name="Contacto"
	isContactRequest := share.ProjectID == 0 && share.ProjectName == "Contacto"

	localPath := strings.TrimSpace(req.LocalPath)
	// Auto-resolve in server mode: use server data folder + project subfolder
	// R1-rev (2026-10-30): persisted setting read per request — a restart
	// reboots straight into the server role, y el toggle aplica al instante.
	serverMode := IsServerMode(h.database)

	var abs string
	if isContactRequest {
		// Contact request: no folder needed, skip auto-create and validation
		abs = ""
	} else if localPath == "" {
		if serverMode {
			localPath = h.serverProjectFolder(share.ProjectName)
		} else {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "local_path required",
			})
			return
		}
	}

	if !isContactRequest {
		var errJSON string
		var ok bool
		if serverMode {
			// Explicit MkdirAll for the project subfolder before checkSavePath (D-10).
			// Treat existing subfolder as merge — checkSavePath with relocate=true allows it.
			if err := os.MkdirAll(localPath, 0755); err != nil {
				slog.Warn("network/shares/accept: failed to create project subfolder", "path", localPath, "error", err)
			}
			abs, errJSON, ok = checkSavePath(localPath, true) // relocate=true: merge existing (D-10)
			if !ok {
				writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
					"error": errJSON,
				})
				return
			}
		} else {
			// 22.11-05 (D-10): fail-closed re-check, never trust the field. The
			// accept folder must already exist (the picker guarantees it); nothing
			// is auto-created here anymore.
			abs, errJSON, ok = checkSavePath(localPath, false)
			if !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(errJSON))
				return
			}
		}
	}
	req.LocalPath = abs

	// For contact requests, the share.Token is a sentinel (not a real project token).
	// We still POST to owner's /api/project/join/accept to notify them and get their
	// DID + tunnel info, but we use a special accept body that the owner can recognize.
	// The owner's ProjectJoinAcceptHandler will need to handle project_id=0 tokens.
	// Unilateral contact: the requester's DID travels in the share, so the
	// server can create its contact locally without calling back to the user.
	// The old callback path below only runs for legacy shares without a DID.
	if isContactRequest && share.FromDID != "" {
		operatorID, opErr := h.database.GetOperatorUserID()
		if opErr != nil || operatorID <= 0 {
			operatorID = resolveLocalOperator(h.database)
		}
		if operatorID <= 0 {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no operator user found",
			})
			return
		}
		if _, err := h.database.UpsertContactByDID(operatorID, share.FromDID, share.FromName, share.TcAddr, share.FromURL); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to create contact",
			})
			return
		}
		_ = h.database.MarkContactVerified(operatorID, share.FromDID)
		_ = h.database.UpdateIncomingShare(req.ShareID, "accepted", "")

		// Answer the requester: without this hop its side stays "Solicitud
		// enviada" forever and never receives this node's DID/addresses. If the
		// hop fails now, the answer goes to the parking and the inbox worker
		// keeps retrying, so the requester still converges without a new queue.
		ownDID, ownName, ownURL, ownTc, ownTcPort := contactRequestIdentityFor(h.database, h, h.port)
		ownIsServer := IsServerMode(h.database)
		answered := contactRequestAnswerNotify(share, true, ownDID, ownName, ownURL, ownTc, ownTcPort, ownIsServer)
		warnings := []string{}
		if !answered {
			warnings = append(warnings, "El contacto se aceptó, pero no se pudo avisar al otro usuario; se reintentará en segundo plano.")
			// Only park the answer when there is a route back; otherwise the
			// warning above is the honest outcome and the peer keeps a pending
			// request it can resend.
			if dialablePeerAddress(share.FromURL) != "" || strings.TrimSpace(share.TcAddr) != "" {
				payload, jerr := json.Marshal(map[string]interface{}{
					"token":        share.Token,
					"from_url":     share.FromURL,
					"tc_addr":      share.TcAddr,
					"tc_port":      share.TcPort,
					"accepted":     true,
					"did":          ownDID,
					"display_name": ownName,
					"server_url":   ownURL,
					"tailcat_addr": ownTc,
					"tailcat_port": ownTcPort,
					"is_server":    ownIsServer,
				})
				if jerr == nil {
					_, _ = h.database.EnqueueInbox(0, share.FromDID, "contact_answer", string(payload), h.database.ParkingExpiry().Format(time.RFC3339))
				}
			}
		}
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"message":      "contacto creado",
			"project_id":   0,
			"project_name": "Contacto",
			"owner_did":    ownDID,
			"warnings":     warnings,
		})
		return
	}

	// Legacy path (no from_did): the only way to identify the peer is the
	// callback to /api/project/join/accept, so a share without a return address
	// can never be accepted. Refuse with an actionable message instead of
	// building an "unsupported protocol scheme" URL.
	if dialablePeerAddress(share.FromURL) == "" && strings.TrimSpace(share.TcAddr) == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "esta invitación no incluye una dirección de vuelta del solicitante; pídele que te envíe la solicitud de nuevo desde su versión actual",
		})
		return
	}

	joinerDID := ""
	if ident, identErr := NewIdentityHandler(h.database).GetOrCreateIdentity(); identErr == nil && ident != nil {
		joinerDID = ident.UserID
	}
	joinerServerURL, _ := h.GetInviteURL()
	// When this node is the custodio, issue the credentials that collaborators
	// will use against it and hand them to the authority in the accept request.
	// The authority stores them and returns them on every later collaborator
	// join, so Basic Auth succeeds against the custodio (E2E paso 11).
	hostedUser, hostedPass := "", ""
	// 24.15-09 (G-24.15-4C): emit the hosted pair whenever this accept is
	// going to complete the hosting queue below (same admission as the
	// remote row), NOT only in server mode. The old IsServerMode gate
	// diverged from that queue: a manual accept with server_mode=0 hosted
	// the project but sent an empty pair, the owner-side settings write
	// never fired, and "En servidor" stayed off forever. Either the accept
	// hosts and emits, or it does not host — no third "hosted, unannounced"
	// state. Contact requests carry no project and stay excluded.
	if !isContactRequest {
		hostedUser, hostedPass, err = ensureHostedSyncCredentials(h.database, share.ProjectID, globalIDFromShareToken(share.Token))
		if err != nil {
			slog.Warn("network/shares/accept: failed to prepare hosted credentials", "error", err)
			hostedUser, hostedPass = "", ""
		}
	}
	acceptBody, _ := json.Marshal(map[string]interface{}{
		"token":            share.Token,
		"display_name":     collaboratorIdentityName(h.database),
		"tailcat_addr":     h.GetTailcatAddr(),
		"server_url":       joinerServerURL,
		"joiner_did":       joinerDID,
		"hosted_sync_user": hostedUser,
		"hosted_sync_pass": hostedPass,
		"contact_request":  isContactRequest, // Signal this is a contact request acceptance
	})
	// Build primary URL (from share token)
	primaryURL := strings.TrimSuffix(share.FromURL, "/") + "/api/project/join/accept"

	// Prepare Tailcat dialer for fallback (if owner's tailcat_addr is available)
	var tailcatDialer func(ctx context.Context, network, addr string) (net.Conn, error)
	if share.TcAddr != "" {
		port := share.TcPort
		if port == 0 {
			port = h.port // fallback to joiner's port if owner's port not stored
		}
		// Create a Tailcat client for the owner's address
		tcClient := &tailcat.Client{Server: tailcat.Addr(share.TcAddr), Logf: tailcatLibLogf}
		tailcatDialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return tcClient.DialTCPPort(ctx, uint16(port))
		}
		slog.Debug("network/shares/accept: Tailcat fallback dialer prepared", "owner_tailcat_addr", share.TcAddr, "owner_tailcat_port", port)
	}

	slog.Debug("network/shares/accept: contacting owner", "primary_url", primaryURL, "has_tailcat_fallback", tailcatDialer != nil, "contact_request", isContactRequest)

	// Custom HTTP client with per-handler dialer (uses test hook when set).
	shareClient := &http.Client{
		Timeout: lanShareTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return h.shareDialContext(ctx, network, addr)
			},
		},
	}

	// The live response is the primary source of the post-accept data. The
	// offline custodian-verify fallback below fills the same struct from the
	// verified delegation, so the tail after this point is written only once.
	var joined joinedAccept

	// Retry loop: tries primary URL first (attempts 1-2), then fallback via Tailcat tunnel on last attempt (attempt 3).
	var resp *http.Response
	var lastErr error
	for attempt := 1; attempt <= shareAcceptMaxAttempts; attempt++ {
		urlToTry := primaryURL
		clientToUse := shareClient

		// On last attempt, try via Tailcat tunnel if available
		if attempt == shareAcceptMaxAttempts && tailcatDialer != nil {
			clientToUse = &http.Client{
				Timeout: lanShareTimeout,
				Transport: &http.Transport{
					DialContext: tailcatDialer,
				},
			}
			slog.Debug("network/shares/accept: attempting Tailcat fallback", "owner_tailcat_addr", share.TcAddr)
		}

		resp, lastErr = clientToUse.Post(urlToTry, "application/json", bytes.NewReader(acceptBody))
		if lastErr == nil && resp.StatusCode == http.StatusOK {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if attempt < shareAcceptMaxAttempts {
			slog.Warn("network/shares/accept: owner hop attempt failed, retrying",
				"attempt", attempt, "max", shareAcceptMaxAttempts, "delay", shareAcceptRetryDelay,
				"url_tried", urlToTry, "error", lastErr, "owner_tailcat_addr", share.TcAddr)
			time.Sleep(shareAcceptRetryDelay)
		}
	}
	if lastErr != nil {
		// The token IS the grant. With the authority unreachable, verify its
		// Ed25519 signature locally — no join_secret, no parallel delegation,
		// no hand-seeded binding and no separate TTL. The signed custodian_url
		// becomes the remote address, so the project is not left pointing at
		// the dead authority.
		claims, verifyErr := ValidateJoinTokenByDID(share.Token)
		revoked, revokeErr := hostedCopyRevoked(h.database, share.ProjectID)
		if verifyErr != nil || claims == nil || strings.TrimSpace(claims.Issuer) == "" ||
			claims.ProjectID != share.ProjectID || revokeErr != nil || revoked ||
			!strings.EqualFold(normalizeInviteDID(claims.Audience), normalizeInviteDID(joinerDID)) {
			fallbackDesc := "ninguno"
			if tailcatDialer != nil {
				fallbackDesc = "Tailcat tunnel (" + share.TcAddr + ")"
			}
			slog.Warn("network/shares/accept: owner contact failed after retries",
				"attempts", shareAcceptMaxAttempts, "primary_url", primaryURL, "fallback", fallbackDesc, "error", lastErr, "owner_tailcat_addr", share.TcAddr)
			writeNetworkJSON(w, http.StatusBadGateway, map[string]interface{}{
				"error": "no se pudo contactar con el propietario tras " + fmt.Sprint(shareAcceptMaxAttempts) + " intentos",
				"detail": "se intentó IP LAN (" + primaryURL + ") y " + fallbackDesc + ": " + lastErr.Error() +
					" — revisa que el firewall del propietario permita el puerto entrante, que la app esté arrancada y que el túnel esté activo (owner tailcat_addr: " + share.TcAddr + ")",
			})
			return
		}
		slog.Info("network/shares/accept: authority offline; accepted with the signed invitation token",
			"project_id", share.ProjectID, "owner_did", claims.Issuer)
		joined.OwnerDID = claims.Issuer
		joined.OwnerName = share.FromName
		joined.ServerURL = share.FromURL
		joined.CustodianServerURL = strings.TrimSpace(claims.CustodianURL)
		if claims.CustodianURL == "" {
			joined.CustodianServerURL = share.FromURL
		}
		// 23.18-15 (G-23.18-1): the signed custodian triple must reach the
		// remote row whole. share.TcAddr belongs to the (dead) authority and is
		// never a fallback here. Legacy tc_addr/tc_port are signed too and only
		// apply when the dedicated custodian claims are absent (local projects
		// where authority and custodian are the same node).
		joined.CustodianTcAddr = strings.TrimSpace(claims.CustodianTcAddr)
		if joined.CustodianTcAddr == "" {
			joined.CustodianTcAddr = strings.TrimSpace(claims.TcAddr)
		}
		joined.CustodianTcPort = claims.CustodianTcPort
		if joined.CustodianTcPort == 0 {
			joined.CustodianTcPort = claims.TcPort
		}
		joined.Warnings = []string{"El propietario no estaba disponible; la invitación firmada se verificó localmente y el proyecto se sirve desde el custodio."}
	} else {
		defer resp.Body.Close()
		// D-24.3-06: if the signed invitation carries a custodian certificate
		// fingerprint claim, compare it against the certificate presented by
		// the peer before trusting. A mismatch (e.g. cert regenerated) rejects.
		if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
			if claims, cerr := ValidateJoinTokenByDID(share.Token); cerr == nil && claims != nil {
				presented := certFingerprintFromDER(resp.TLS.PeerCertificates[0].Raw)
				if ferr := ValidateGrantCertFingerprint(claims, presented); ferr != nil {
					writeNetworkJSON(w, http.StatusBadGateway, map[string]interface{}{
						"error": ferr.Error(),
					})
					return
				}
			}
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			writeNetworkJSON(w, http.StatusBadGateway, map[string]interface{}{
				"error":  "el propietario rechazó la invitación",
				"detail": strings.TrimSpace(string(body)),
			})
			return
		}
		if err := json.NewDecoder(resp.Body).Decode(&joined); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "invalid join response",
			})
			return
		}
	}

	// The owner re-resolves the invite to the custodio in its accept response.
	// Use that address for the LOCAL remote row. Keep share.FromURL as the
	// authority's address for the owner contact and the contact vault.
	remoteServerURL := share.FromURL
	remoteTcAddr, remoteTcPort := share.TcAddr, share.TcPort
	if !isContactRequest && strings.TrimSpace(joined.CustodianServerURL) != "" {
		remoteServerURL = joined.CustodianServerURL
		remoteTcAddr, remoteTcPort = joined.CustodianTcAddr, joined.CustodianTcPort
	}

	if isContactRequest {
		// Contact request accepted: create mutual contact bidirectionally.
		// 1. upsertOwnerContact creates owner's contact on THIS server (server side).
		// 2. writeJoinerOwnerContact (via owner's response) creates server's contact on owner side.
		// Update incoming_share status to accepted
		if err := h.database.UpdateIncomingShare(req.ShareID, "accepted", ""); err != nil {
			slog.Error("network/shares/accept: failed to update contact request status", "error", err)
		}

		// D-4.1: upsertOwnerContact writes FULL metadata on server side
		tail := acceptPullTail{
			callerID:         GetUserID(r),
			ownerDID:         joined.OwnerDID,
			ownerName:        firstNonEmpty(joined.OwnerName, share.FromName),
			ownerServerURL:   joined.ServerURL,
			ownerTailcatAddr: joined.TailcatAddr,
			projectName:      "Contacto",
			shareID:          req.ShareID,
		}
		tail.operatorID, _ = h.database.GetOperatorUserID()
		if warn := h.upsertOwnerContact(tail); warn != "" {
			joined.Warnings = append(joined.Warnings, warn)
		} else {
			// R2c (D-23.5-1'): the mutual contact write just succeeded and the
			// accept IS the authenticated exchange — stamp the server-side
			// owner contact verified NOW. The regular project path stamps in
			// runAcceptPullTail after a successful pull, but contact requests
			// return before that (no pull exists), so the row stayed
			// 'sin verificar' forever.
			verifierID := tail.operatorID
			if verifierID <= 0 {
				if users, uerr := h.database.ListUsers(); uerr == nil && len(users) > 0 {
					verifierID = users[0].ID
				}
			}
			if verifierID > 0 && joined.OwnerDID != "" {
				if verr := h.database.MarkContactVerified(verifierID, joined.OwnerDID); verr != nil {
					slog.Warn("network/shares/accept: failed to mark owner contact verified", "error", verr)
				}
			}
		}

		// 2. Call writeJoinerOwnerContact on the OWNER side to create server contact there.
		// The owner's /api/project/join/accept response for contact requests includes
		// the server's info, but we need to trigger the owner to create our contact.
		// The owner's handler will call writeJoinerOwnerContact internally when it sees
		// contact_request=true. For now, we rely on the owner's handler doing this.
		// The response from owner already has the server contact created on owner side.

		// 22.10-01 tracer: re-emit the owner's warn-only steps verbatim.
		if joined.Warnings == nil {
			joined.Warnings = []string{}
		}
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"message":      "contacto mutuo creado",
			"project_id":   0,
			"project_name": "Contacto",
			"warnings":     joined.Warnings,
			"owner_did":    joined.OwnerDID,
		})
		return
	}

	// Regular project share acceptance (existing logic)
	// If B already tracks this owner project under a different server URL
	// (e.g. a Tailcat tunnel connection joined earlier), retarget that row
	// instead of creating a LAN-URL duplicate. The LAN accept carries no
	// tunnel address, so any stale tailcat_addr is cleared here.
	// Only a token that actually carries the signed identity may fence the
	// lookup: passing an empty variadic turned every legacy-token re-accept
	// into a miss, and the insert below then duplicated the row pointing at
	// the owner's URL.
	var existing *db.RemoteProject
	var findErr error
	if tokenGID := globalIDFromShareToken(share.Token); tokenGID != "" {
		existing, findErr = h.database.FindRemoteProjectForReconnect(share.ProjectID, share.ProjectName, tokenGID)
	} else {
		existing, findErr = h.database.FindRemoteProjectForReconnect(share.ProjectID, share.ProjectName)
	}
	if findErr == nil && existing != nil {
		if err := h.database.UpdateRemoteProjectConnection(int64(existing.ID), remoteServerURL, share.ProjectName, share.FolderPath, share.Access, joined.Username, joined.Password, remoteTcAddr, remoteTcPort); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to update remote project",
			})
			return
		}
		// F-05: the accept just stored fresh credentials for this row. A
		// stale 401 backoff/flag from the revoked set must not pin it for up
		// to 30m — the re-invite heals the row on the next pull tick.
		if h.syncClient != nil {
			h.syncClient.ResetBridgeAuth(int64(existing.ID))
		}
	} else {
		if err := h.database.AddRemoteProject(remoteServerURL, share.ProjectName, share.ProjectID, share.FolderPath, share.Access, joined.Username, joined.Password, remoteTcAddr, remoteTcPort); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to save remote project",
			})
			return
		}
	}
	if err := h.database.UpdateIncomingShare(req.ShareID, "accepted", abs); err != nil {
		slog.Error("network/shares/accept: failed to update share status", "error", err)
	}

	// 22.12-12 (G-22.12-2-1): snapshot the tail up front so the owner-contact
	// write can run SYNCHRONOUSLY before the response — the joiner must hold
	// the owner contact the moment the accept returns, not after a background
	// tail a restart could lose. Only the pull plus its verify stamp stay
	// backgrounded (D-01).
	tail := acceptPullTail{
		callerID:         GetUserID(r),
		ownerDID:         joined.OwnerDID,
		ownerName:        share.FromName,
		ownerServerURL:   joined.ServerURL,
		ownerTailcatAddr: joined.TailcatAddr,
		projectName:      share.ProjectName,
		shareID:          req.ShareID,
	}
	tail.operatorID, _ = h.database.GetOperatorUserID()
	if warn := h.upsertOwnerContact(tail); warn != "" {
		joined.Warnings = append(joined.Warnings, warn)
	}

	rp, err := h.database.GetRemoteProject(remoteServerURL, share.ProjectID)
	if err != nil {
		// 22.12-12 (G-22.12-2-1): a failed post-accept lookup used to skip
		// the whole transfer state silently. Log a Spanish activity row so
		// the loss is visible in Alertas instead of vanishing (T-22.12-12-03).
		slog.Warn("network/shares/accept: failed to load remote project after accept", "error", err)
		_ = h.database.LogActivity(tail.callerID, "join_warning", share.ProjectName, remoteLookupWarning)
	} else {
		// Ensure this remote project is NOT a bridge mirror (clean up any
		// leftover state from previous test runs). A share acceptance creates
		// a regular collaborator remote project, never a bridge mirror.
		h.database.SetRemoteProjectBridge(int64(rp.ID), false, "")
		h.database.UpdateRemoteProjectLocalPath(int64(rp.ID), abs)
		// A self-verifiable authority token is the read credential for this
		// project when the authority is offline. Older HMAC-only share tokens
		// are not stored here: they keep the Basic Auth path unchanged.
		if claims, err := ValidateJoinTokenByDID(share.Token); err == nil && claims != nil {
			if err := h.database.SetRemoteProjectInviteToken(int64(rp.ID), strings.TrimSpace(share.Token)); err != nil {
				slog.Warn("network/shares/accept: failed to store invitation read token", "rp_id", rp.ID, "error", err)
			}
		}
		// Provision an approved member row for the remote owner so the
		// autonomous parking flow (handlePushToServer) can accept their
		// pushes into this hosted project. Without it, every push from the
		// owner is rejected with 403 "not an approved member" and nothing
		// ever reaches the parking. Keyed by the project id (not the local
		// remote-projects row id) so it matches the sync membership gate.
		if share.FromDID != "" {
			if merr := h.database.AddRemoteProjectMember(share.ProjectID, nil, share.FromDID, "owner", "approved"); merr != nil {
				slog.Warn("network/shares/accept: failed to provision owner member row", "rp_id", rp.ID, "error", merr)
			}
		}
		// D-10 (CR-01): bind this hosted project to the owner DID received in
		// the accept handshake. The delegation gate compares every token's
		// `iss` against this value; without it the hub would trust self-signed
		// credentials. Prefer the DID returned by the owner, fall back to the
		// verified share sender.
		trustedOwnerDID := joined.OwnerDID
		if strings.TrimSpace(trustedOwnerDID) == "" {
			trustedOwnerDID = share.FromDID
		}
		globalID := globalIDFromShareToken(share.Token)
		if globalID != "" {
			_ = h.database.SetRemoteProjectGlobalID(int64(rp.ID), globalID)
		}
		bindHostedProjectOwner(h.database, share.ProjectID, trustedOwnerDID, globalID)
		// Bug 6 / PRODUCT "entrega diferida" + INV-09/10/16: redeeming an
		// authority-signed token IS the grant. Register the redeeming
		// collaborator as an approved member on this node with the signed
		// scope; no second invitation, no manual trigger, no new credential.
		registerRedeemedTokenMember(h.database, share.ProjectID, joinerDID, share.Access)
		// 22.12-01 (D-01): the remaining post-accept tail — initial pull plus
		// its verify stamp — runs in a goroutine keyed by the remote-project
		// id (F-UAT-16: accept returns at once). The transfer map marks the
		// pull in-flight immediately so the pull-status route reports it; the
		// tail clears it on completion. The owner-contact write already ran
		// synchronously above (22.12-12).
		rp.LocalPath = abs
		tail.rp = *rp
		ReportTransfer(int64(rp.ID), "pull", "", 0, 0)
		_ = h.database.LogActivity(tail.callerID, "sync_pull_started", share.ProjectName,
			fmt.Sprintf("Descarga de cambios iniciada (%s)", share.ProjectName))
		// No pull mechanism means unit-test direct calls only: production
		// New() always wires a sync client, so this branch never fires
		// outside tests. With no pull to background the tail is one indexed
		// write plus the verify stamp — running it inline keeps the caller's
		// DB assertions deterministic instead of racing a goroutine.
		if h.testPullChanges == nil && h.syncClient == nil {
			h.runAcceptPullTail(tail)
		} else {
			go h.runAcceptPullTail(tail)
		}
	}

	// 22.10-01 tracer: re-emit the owner's warn-only steps verbatim so the
	// joiner UI can toast them. Normalized to [] (never null) for a stable
	// contract against older owners that send no warnings key.
	// (The joiner-side owner contact upsert now runs in the background tail
	// above — Pitfall 2: the whole tail moved, never just PullChanges.)
	if joined.Warnings == nil {
		joined.Warnings = []string{}
	}
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":      "proyecto añadido; sincronización en segundo plano en curso",
		"project_id":   share.ProjectID,
		"project_name": share.ProjectName,
		"local_path":   abs,
		"warnings":     joined.Warnings,
		"owner_did":    joined.OwnerDID,
	})
}

// registerRedeemedTokenMember records the redeeming collaborator as an
// approved member of a project after it presented an authority-signed token
// (PRODUCT "entrega diferida": the token IS the grant; INV-01/02/09/10/16).
// It reuses the existing member + person primitives; no second invitation, no
// manual trigger, no new credential, no parallel queue. The scope comes from
// the signed token (default rw). Membership is keyed by project id. Best
// effort: a failure never fails the join; the change still parks (INV-01/04).
func registerRedeemedTokenMember(d *db.Database, projectID int64, joinerDID, access string) {
	if d == nil || projectID <= 0 {
		return
	}
	joinerDID = strings.TrimSpace(joinerDID)
	if joinerDID == "" {
		return
	}
	did := normalizeInviteDID(joinerDID)
	if !db.IsDIDShape(did) && !strings.HasPrefix(joinerDID, "did_ed25519_") {
		return
	}
	if strings.TrimSpace(access) == "" {
		access = "rw"
	}
	// Person: bind + verify the collaborator DID on the operator's contact
	// vault (INV-09); no new surface, no new credential.
	if op, err := d.GetOperatorUserID(); err == nil && op > 0 {
		if _, cerr := d.UpsertContactByDID(op, did, "", "", ""); cerr == nil {
			_ = d.MarkContactVerified(op, did)
		}
	}
	var contactID *int64
	if op, err := d.GetOperatorUserID(); err == nil && op > 0 {
		if c, cerr := d.GetContactByDID(op, did); cerr == nil && c != nil {
			id := c.ID
			contactID = &id
		}
	}
	if err := d.AddRemoteProjectMember(projectID, contactID, did, "collaborator", "approved"); err != nil {
		slog.Warn("token redemption: failed to register collaborator member", "project_id", projectID, "error", err)
	}
	// Sync membership + member list are project_members keyed by local user
	// id. Add the redeeming operator as a member with the signed scope so the
	// collaborator appears as a member immediately (INV-11 reads backend
	// capabilities; no dead button, no second confirmation). Idempotent.
	if op, err := d.GetOperatorUserID(); err == nil && op > 0 {
		if aerr := d.AddProjectMember(projectID, op, "/", access); aerr != nil {
			slog.Warn("token redemption: failed to add project member", "project_id", projectID, "error", aerr)
		}
	}
	// 24.7-02: notify the owner when a collaborator registers via token
	// (member_added deferred kind, idempotent per member per project).
	enqueueMemberAdded(d, projectID, did, did)
}

// acceptPullTail carries everything the background post-accept tail needs.
// Snapshotted before the 200 returns; the request must not be touched after.
type acceptPullTail struct {
	rp               db.RemoteProject
	callerID         int64
	operatorID       int64
	ownerDID         string
	ownerName        string
	ownerServerURL   string
	ownerTailcatAddr string
	projectName      string
	shareID          int64 // for D-08 metadata in contact row
}

// Fixed Spanish templates for the LAN-leg owner-contact step and its gates
// (22.12-12, G-22.12-2-1) — never raw err text (T-22.12-12-03), never fatal.
const (
	ownerTunnelWarning     = "No se pudo guardar la dirección de conexión del propietario; el proyecto se añadió correctamente, pero el contacto no mostrará su dirección alcanzable."
	ownerDIDMissingWarning = "No se pudo guardar el contacto del propietario: la respuesta de alta no incluía su identidad (DID), así que el contacto no se creó."
	ownerOperatorWarning   = "No se pudo guardar el contacto del propietario: esta instancia no tiene un usuario operador configurado."
	remoteLookupWarning    = "No se pudo preparar la sincronización inicial del proyecto unido; el proyecto se añadió correctamente."
)

// upsertOwnerContact writes the joiner's owner-contact row SYNCHRONOUSLY inside
// the accept request (22.12-12, G-22.12-2-1): the row must exist the moment the
// accept returns, so a restart can no longer lose it to a background tail.
// Returns a fixed Spanish warning when the write is skipped or fails, so the
// caller surfaces it through the existing joined.Warnings channel (the LAN leg
// already re-emits those to the joiner UI); "" means the write succeeded. The
// operatorID/ownerDID gate that used to skip silently now emits an English
// slog plus that warning (T-22.12-12-03). DID-first, fill-empty-only tunnel —
// an empty value never clobbers the stored row.
// D-08: writes metadata into existing columns (server_url/tailcat_addr) without schema change.
// server_url = "share_id:<id>|origen:invitacion|fecha:<iso>", tailcat_addr = ownerTailcatAddr.
func (h *NetworkHandler) upsertOwnerContact(t acceptPullTail) string {
	if t.ownerDID == "" {
		slog.Warn("network/shares/accept: owner DID absent; skipping owner contact", "project", t.projectName)
		_ = h.database.LogActivity(t.callerID, "join_warning", t.projectName, ownerDIDMissingWarning)
		return ownerDIDMissingWarning
	}
	// Operator fallback: mirror writeJoinerOwnerContact (server_invites.go:477-489)
	// so the activity row attributes to a real user, not user_id 0 (which GetActivity hides).
	operatorID := t.operatorID
	logUserID := t.callerID
	if operatorID <= 0 {
		if users, err := h.database.ListUsers(); err == nil && len(users) > 0 {
			operatorID = users[0].ID
			logUserID = users[0].ID
			slog.Info("network/shares/accept: operator fallback to first available user", "user_id", operatorID)
		}
	}
	if operatorID <= 0 {
		slog.Warn("network/shares/accept: operator unresolved; skipping owner contact", "project", t.projectName)
		_ = h.database.LogActivity(logUserID, "join_warning", t.projectName, ownerOperatorWarning)
		return ownerOperatorWarning
	}

	// D-08: metadata into existing columns (no schema change)
	// server_url = "share_id:<id>|origen:invitacion|fecha:<iso>"
	// tailcat_addr = ownerTailcatAddr
	// R2b (D-23.5-08/1'): embed the owner's dialable URL in the metadata so
	// later flows can extract a real address via dialablePeerAddress — the
	// metadata-only string was never dialable and silently killed delivery.
	isoDate := time.Now().Format(time.RFC3339)
	metadataServerURL := fmt.Sprintf("share_id:%d|origen:invitacion|fecha:%s", t.shareID, isoDate)
	if dialable := dialablePeerAddress(t.ownerServerURL); dialable != "" {
		metadataServerURL += "|url:" + dialable
	}

	if _, err := h.database.UpsertContactByDID(operatorID, t.ownerDID, t.ownerName, t.ownerTailcatAddr, metadataServerURL); err != nil {
		slog.Warn("network/shares/accept: failed to store owner contact", "error", err)
		_ = h.database.LogActivity(logUserID, "join_contact_failed", t.projectName, ownerTunnelWarning)
		return ownerTunnelWarning
	}
	return ""
}

// runAcceptPullTail finishes an accepted share in the background (22.12-01,
// D-01): initial pull plus the verify stamp. The owner contact row is written
// synchronously by upsertOwnerContact before the accept returns (22.12-12) —
// only the verify stamp stays here because it depends on a successful pull over
// the just-issued credentials, the first authenticated peer exchange. Failures
// log English slog plus a Spanish activity row — the accept already returned,
// so nothing here can fail it. Spanish user strings, English logs.
func (h *NetworkHandler) runAcceptPullTail(t acceptPullTail) {
	defer clearTransferKeyed(int64(t.rp.ID), strconv.FormatInt(int64(t.rp.ID), 10))

	var pullErr error
	var pulledOps int
	if h.testPullChanges != nil {
		pulledOps, pullErr = h.testPullChanges(&t.rp, t.callerID)
	} else if h.syncClient != nil {
		if pulledOps, pullErr = h.syncClient.PullChanges(&t.rp, t.callerID); pullErr == nil {
			slog.Info("network/shares/accept: background pull applied", "ops", pulledOps)
		}
	}
	if pullErr != nil {
		slog.Warn("network/shares/accept: background pull failed", "error", pullErr)
		_ = h.database.LogActivity(t.callerID, "sync_pull_failed", t.projectName,
			fmt.Sprintf("Descarga de cambios fallida: %s", t.projectName))
	}
	// 23.19-fix (owner bug 3): this tail was the ONLY immediate attempt to
	// copy the owner's tree into the custodian. If it failed (owner asleep)
	// or delivered nothing, wake the auto-sync loop so a healthy authority
	// is retried promptly instead of leaving an empty hosted folder forever.
	if (pullErr != nil || pulledOps == 0) && h.syncClient != nil {
		slog.Info("network/shares/accept: scheduling an immediate pull retry",
			"rp_id", t.rp.ID, "ops", pulledOps, "error", pullErr)
		h.syncClient.RequestImmediatePull(int64(t.rp.ID))
	}

	// 22.12-12 (G-22.12-2-1): the DID-keyed owner contact row was already
	// upserted synchronously (upsertOwnerContact), so only the verify stamp
	// remains here. It requires a successful pull: a failed pull is no
	// authenticated exchange, so the stamp is skipped (row reads sin verificar).
	if pullErr == nil && t.operatorID > 0 && t.ownerDID != "" {
		if verr := h.database.MarkContactVerified(t.operatorID, t.ownerDID); verr != nil {
			slog.Warn("network/shares/accept: failed to mark owner contact verified", "error", verr)
		}
	}
}

func (h *NetworkHandler) handleRejectShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ShareID int64 `json:"share_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "invalid request body",
		})
		return
	}

	// Get the share to check if it's a contact request (project_id=0)
	share, err := h.database.GetIncomingShare(req.ShareID)
	if err != nil {
		writeNetworkJSON(w, http.StatusNotFound, map[string]interface{}{
			"error": "share not found",
		})
		return
	}

	isContactRequest := share.ProjectID == 0 && share.ProjectName == "Contacto"

	if share.Direction == db.ShareDirectionOut {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "esta solicitud la enviaste tú: espera la respuesta del contacto",
		})
		return
	}

	if isContactRequest {
		// Tell the requester before deleting the row, so its side resolves to
		// "Rechazado" instead of staying pending forever. The payload carries
		// the token and the requester address, so a parked retry still works
		// after the row is gone.
		ownDID, ownName, ownURL, ownTc, ownTcPort := contactRequestIdentityFor(h.database, h, h.port)
		ownIsServer := IsServerMode(h.database)
		if ownDID != "" && !contactRequestAnswerNotify(share, false, ownDID, ownName, ownURL, ownTc, ownTcPort, ownIsServer) {
			if payload, jerr := json.Marshal(map[string]interface{}{
				"token":        share.Token,
				"from_url":     share.FromURL,
				"tc_addr":      share.TcAddr,
				"tc_port":      share.TcPort,
				"accepted":     false,
				"did":          ownDID,
				"display_name": ownName,
				"server_url":   ownURL,
				"tailcat_addr": ownTc,
				"tailcat_port": ownTcPort,
				"is_server":    ownIsServer,
			}); jerr == nil {
				_, _ = h.database.EnqueueInbox(0, share.FromDID, "contact_answer", string(payload), h.database.ParkingExpiry().Format(time.RFC3339))
			}
		}
		// Contact request: delete the row entirely (no contact created)
		if err := h.database.DeleteIncomingShare(req.ShareID); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "failed to delete contact request",
			})
			return
		}
		writeNetworkJSON(w, http.StatusOK, map[string]string{"message": "contact request rejected"})
		return
	}

	// Regular project share: update status to rejected (existing behavior)
	if err := h.database.UpdateIncomingShare(req.ShareID, "rejected", ""); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "failed to reject share",
		})
		return
	}
	writeNetworkJSON(w, http.StatusOK, map[string]string{"message": "share rejected"})
}

// bestEffortNotifyOwnerRevoke performs a best-effort server->owner revoke
// notice. It is a variable so tests can replace it with a capturing stub.
// Errors are swallowed by callers; this helper returns the underlying error
// for observability but callers should ignore it (23.6 owns retry).
var bestEffortNotifyOwnerRevoke = func(ownerURL string, rp db.RemoteProject) error {
	return ownerNotifyDo(revokeNotify{
		OwnerURL:        ownerURL,
		ProjectID:       rp.ProjectID,
		GlobalProjectID: rp.GlobalProjectID,
		Username:        rp.Username,
		Password:        rp.Password,
	})
}
