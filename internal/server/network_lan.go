package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Grupo lan de NetworkHandler: LAN + firewall (enable, invite-host, reglas, perfil red, validacion invitado), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - handleEnableLAN
//   - handleSetLanInviteHost
//   - EnableLANInternal
//   - enableLANInternalLocked
//   - handleFirewallStatus
//   - handleFirewall
//   - ensureFirewallRules
//   - addFirewallRule
//   - getWindowsNetworkProfile
//   - validateInviteHost

func (h *NetworkHandler) handleEnableLAN(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Stop any running tunnel (cloudflared/FRP) and Tailcat before switching to LAN
	if h.tunnel != nil {
		h.tunnel.Kill()
		h.tunnel = nil
	}
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
	h.tunnelEpoch++

	lanIP := getLANIP()
	if lanIP == "" {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no LAN IP detected",
			"hint":  "Conecta este PC a la red (WiFi o cable) e inténtalo de nuevo.",
		})
		return
	}
	h.status.Mode = ModeLAN
	h.status.LANIP = lanIP
	// Clear Tailcat status fields when switching to LAN
	h.status.TailcatEnabled = false
	h.status.TailcatAddr = ""
	h.status.TailcatError = ""
	h.status.TailcatHealthy = false
	h.status.TailcatStatusCode = 0
	h.status.TailcatPingMS = 0
	h.status.TailcatHealthAt = ""
	// 0.10.3: the invite/external URL resolves the effective host (override,
	// Tailscale overlay IP, else the physical LAN IP); LANIP stays the real
	// interface address for UPnP/firewall/discovery.
	var newURL string
	if host := h.resolveInviteHost(); host != "" {
		newURL = h.lanURL(host, h.port)
		h.status.ExternalURL = newURL
	}
	if h.database != nil {
		h.database.SetSetting("network_mode", "lan")
	}
	slog.Info("network: LAN mode enabled", "ip", lanIP, "port", h.port)
	// Propagate new server URL to remote projects (bridge mirrors, etc.)
	if newURL != "" {
		h.propagateServerURLToRemoteProjects(newURL, "", 0)
	}
	// 22.12-09 (G-22.12-1-3): back-to-LAN explicitly re-triggers discovery —
	// a single immediate announce burst so peers repopulate at once instead
	// of waiting for the next periodic tick. Replaces the removed dead HTTP
	// scan (no localsend register route exists); no new timers, no new HTTP
	// surface. Synchronous UDP, best-effort: send errors never fail the
	// mode switch.
	if h.discovery != nil {
		h.discovery.Refresh()
	}
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// handleSetLanInviteHost handles POST /api/network?action=set_lan_invite_host
// with body {"host":"..."}: persists the LAN invite host override (0.10.3,
// Tailscale). An empty host clears the override and returns to automatic
// resolution (Tailscale IP when present, else the physical LAN IP). Only
// hostnames and IPv4/IPv6 are accepted — never a scheme, port or path.
func (h *NetworkHandler) handleSetLanInviteHost(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var req struct {
		Host string `json:"host"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "cuerpo inválido: {" + `"host":"..."` + "}",
		})
		return
	}
	req.Host = strings.TrimSpace(strings.ToLower(req.Host))
	req.Host = strings.TrimSuffix(req.Host, ".")
	if req.Host != "" {
		if err := validateInviteHost(req.Host); err != nil {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{"error": err.Error()})
			return
		}
	}
	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "base de datos no disponible",
		})
		return
	}
	if err := h.database.SetSetting("lan_invite_host", req.Host); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo guardar el host de invitación",
		})
		return
	}
	// Rebuild the LAN external URL so invite links reflect the new host
	// immediately, without waiting for the next status poll.
	var newURL string
	if h.status.Mode == ModeLAN {
		if host := h.resolveInviteHost(); host != "" {
			h.status.LANIP = getLANIP()
			newURL = h.lanURL(host, h.port)
			h.status.ExternalURL = newURL
		}
	}
	message := "host de invitación actualizado"
	if req.Host == "" {
		message = "host de invitación limpio: vuelve a detección automática"
	}
	// Propagate new server URL to remote projects if in LAN mode
	if newURL != "" {
		h.propagateServerURLToRemoteProjects(newURL, "", 0)
	}
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":         message,
		"lan_invite_host": req.Host,
	})
}

func (h *NetworkHandler) EnableLANInternal() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.enableLANInternalLocked()
}

// enableLANInternalLocked is the LAN branch of the boot chain. Caller must hold
// h.mu. LAN never fails: with no LAN IP it still settles on ModeLAN so the
// server always comes up reachable through whatever else is configured.
func (h *NetworkHandler) enableLANInternalLocked() {
	lanIP := getLANIP()
	if lanIP == "" {
		slog.Warn("network: no LAN IP detected at startup, staying in LAN mode without IP")
		h.status.Mode = ModeLAN
		return
	}
	h.status.Mode = ModeLAN
	h.status.LANIP = lanIP
	// 0.10.3: same effective-host resolution as handleStatus/handleEnableLAN.
	if host := h.resolveInviteHost(); host != "" {
		h.status.ExternalURL = h.lanURL(host, h.port)
	}
	if h.database != nil {
		h.database.SetSetting("network_mode", "lan")
	}
	// 24.15-10 (G-24.15-4A): re-ensure the firewall rules for the exe+port
	// actually running on the startup path too. Best-effort only: a
	// needsAdmin outcome is logged with its hint and never elevates or blocks
	// boot (same contract as the manual firewall action).
	if rulesAdded, needsAdmin, fwErr := h.ensureFirewallRules(); fwErr != nil {
		slog.Warn("network: firewall re-ensure at startup failed", "error", fwErr)
	} else if needsAdmin {
		slog.Info("network: firewall rules need administrator to re-ensure at startup",
			"hint", "run the firewall action elevated or use netsh with the current exe path and port")
	} else if rulesAdded {
		slog.Info("network: firewall rules re-ensured at startup", "port", h.port)
	}
	slog.Info("network: LAN mode enabled at startup", "ip", lanIP)
}

func (h *NetworkHandler) handleFirewallStatus(w http.ResponseWriter, r *http.Request) {
	status := FirewallStatus{
		IsElevated:     isElevated(),
		CanManageRules: false,
		NetworkProfile: getWindowsNetworkProfile(),
	}

	status.RulesExist = h.checkFirewallRulesExist()
	status.CanManageRules = status.IsElevated

	if status.IsElevated {
		status.Message = "Ejecutando como administrador. Puedes agregar reglas de firewall."
	} else {
		status.Message = "No tienes permisos de administrador. Usa el botón para lanzar la configuración elevada."
	}

	writeNetworkJSON(w, http.StatusOK, status)
}

func (h *NetworkHandler) handleFirewall(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "firewall rules only supported on Windows",
		})
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("cannot determine executable path: %v", err),
		})
		return
	}

	rulesAdded, needsAdmin, err := h.ensureFirewallRules()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  "failed to add firewall rule",
			"detail": fmt.Sprintf("%v", err),
		})
		return
	}
	if needsAdmin {
		writeNetworkJSON(w, http.StatusForbidden, map[string]interface{}{
			"error":       "se requieren permisos de administrador",
			"hint":        "Ejecuta este mismo comando como administrador:\n  netsh advfirewall firewall add rule name=EspejoSync dir=in action=allow protocol=tcp localport=" + fmt.Sprintf("%d", h.port) + " program=\"" + exePath + "\"\n\nO usa el atajo: pulsa el botón secundario > 'Ejecutar como administrador' al iniciar espejosync.exe",
			"needs_admin": true,
			"exe_path":    exePath,
			"port":        h.port,
		})
		return
	}
	if rulesAdded {
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"message": fmt.Sprintf("Reglas de firewall agregadas (TCP %d + UDP 53318). El colaborador ya debería poder conectarse.", h.port),
			"port":    h.port,
		})
		return
	}

	// Rules already existed — idempotent no-op.
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Las reglas de firewall ya estaban configuradas.",
		"skipped": true,
		"port":    h.port,
	})
}

// ensureFirewallRules makes sure the two inbound rules exist for the exe+port
// actually running, idempotently. Returns rulesAdded=true when it added them,
// needsAdmin=true when the process is not elevated (callers keep the request
// successful and surface an admin hint instead of an error), and an error only
// when elevation was available but a netsh command failed. 24.15-10
// (G-24.15-4A): the exists check contrasts the current rule against
// os.Executable()+h.port — a same-named rule bound to another exe or port is
// re-added, not short-circuited — and still short-circuits before any
// elevation probing or netsh add when it does match.
func (h *NetworkHandler) ensureFirewallRules() (rulesAdded, needsAdmin bool, err error) {
	// The test hook must short-circuit BEFORE the real netsh probe: calling
	// checkFirewallRulesExist() first spawns netsh even in tests that stub the
	// result, and a blocked netsh hangs the whole suite.
	rulesExist := false
	if h.testRulesExist != nil {
		rulesExist = h.testRulesExist()
	} else {
		rulesExist = h.checkFirewallRulesExist()
	}
	if rulesExist {
		return false, false, nil
	}

	elevated := isElevated()
	if h.testIsElevated != nil {
		elevated = h.testIsElevated()
	}
	if !elevated {
		return false, true, nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return false, false, fmt.Errorf("cannot determine executable path: %v", err)
	}

	rules := []struct{ name, proto, port string }{
		{"EspejoSync", "tcp", fmt.Sprintf("%d", h.port)},
		{"EspejoSync Discovery", "udp", "53318"},
	}
	for _, r := range rules {
		var addErr error
		if h.testAddFirewallRule != nil {
			addErr = h.testAddFirewallRule(r.name, r.proto, r.port, exePath)
		} else {
			addErr = h.addFirewallRule(r.name, r.proto, r.port, exePath)
		}
		if addErr != nil {
			return false, false, fmt.Errorf("failed to add firewall rule %s/%s: %v", r.name, r.proto, addErr)
		}
	}
	return true, false, nil
}

// addFirewallRule runs a single netsh add rule command and returns any error.
func (h *NetworkHandler) addFirewallRule(name, proto, port, exePath string) error {
	cmd := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name="+name, "dir=in", "action=allow", "protocol="+proto,
		"localport="+port, "program="+exePath)
	hideCmdWindow(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		slog.Error("network: firewall rule failed", "name", name, "proto", proto, "output", strings.TrimSpace(string(output)), "error", err)
		return err
	}
	slog.Info("network: firewall rule added", "name", name, "proto", proto, "port", port)
	return nil
}

// getWindowsNetworkProfile returns the current network profile type on Windows
// by checking the known networks via netsh. Returns "private", "public", or "unknown".
func getWindowsNetworkProfile() string {
	if runtime.GOOS != "windows" {
		return "unknown"
	}
	cmd := exec.Command("netsh", "advfirewall", "show", "currentprofile")
	hideCmdWindow(cmd)
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	out := strings.ToLower(string(output))
	if strings.Contains(out, "private") {
		return "private"
	}
	if strings.Contains(out, "public") {
		return "public"
	}
	if strings.Contains(out, "domain") {
		return "domain"
	}
	return "unknown"
}

// validateInviteHost checks a LAN invite host override: a bare hostname or IP
// with no scheme, port or path. Input is expected pre-normalized (trimmed,
// lower-cased, trailing dot removed).
func validateInviteHost(s string) error {
	if s == "" || len(s) > 253 {
		return errors.New("host de invitación inválido (solo host o IP, sin esquema, puerto ni ruta)")
	}
	if net.ParseIP(s) != nil {
		return nil
	}
	if strings.ContainsAny(s, "/: ") {
		return errors.New("host de invitación inválido (solo host o IP, sin esquema, puerto ni ruta)")
	}
	if !inviteHostRe.MatchString(s) {
		return errors.New("host de invitación inválido (solo host o IP, sin esquema, puerto ni ruta)")
	}
	return nil
}
