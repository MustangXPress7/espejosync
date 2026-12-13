package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"espejosync/internal/frps"
)

// Grupo relay del Embedded FRP relay (frps), extraído de network.go sin
// cambios (tracer Q25-01, fase 22.9 plan 01). El struct NetworkHandler con
// tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go quedan
// intactos en sus ficheros: aquí solo viven los 6 métodos movidos tal cual.

// handleEnableRelay validates the relay parameters and launches the embedded
// frps. The relay is infrastructure for collaborators ON THIS instance's
// server, orthogonal to this instance's own tunnel mode (lan/internet).
func (h *NetworkHandler) handleEnableRelay(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.relay != nil || h.status.Relay.Running {
		writeNetworkJSON(w, http.StatusConflict, map[string]interface{}{
			"error": "relay ya en ejecución",
		})
		return
	}

	var config relayRequest
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		json.Unmarshal(body, &config)
	}
	relayDefaults(&config)
	if err := validateRelayRequest(config); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
			"hint":  `POST /api/network?action=relay with {"relay_token":"...","relay_subdomain_host":"frps.example.com", ...}`,
		})
		return
	}
	// Fail-fast gate (UAT finding): never start the relay against a subdomain
	// host that does not resolve. A relay on a bogus subdomain host would
	// silently accept collaborators that can never reach it — block it before
	// spawning frps. Keep the resolved addresses so the UI can warn the
	// operator when the host points somewhere unexpected (e.g. a real but
	// foreign domain like culo.com).
	addrs, err := h.relayResolveHost(config.SubdomainHost)
	if err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "el dominio del relay no resuelve: " + err.Error(),
			"hint":  "el subdomain host debe tener un registro A/AAAA hacia esta máquina y estar propagado en DNS antes de activar el relay",
		})
		return
	}
	if len(addrs) == 0 {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "el dominio del relay no resuelve (sin registros A/AAAA)",
			"hint":  "el subdomain host debe tener un registro A/AAAA hacia esta máquina y estar propagado en DNS antes de activar el relay",
		})
		return
	}
	// Wildcard probe (D-19-02): the base host resolving is not enough —
	// collaborators connect via derived subdomains (usuario-espejosync-<id>),
	// so a missing *.<dominio> record makes the relay silently unreachable.
	// Fail fast before spawning frps, keeping the base gate's 400 first.
	if ok, wildcardErr := h.probeWildcardResolves(config.SubdomainHost); !ok {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": wildcardErr,
			"hint":  "crea el registro A/AAAA *.<dominio> → IP de esta máquina (wildcard) en tu proveedor DNS; sin él, los subdominios usuario-espejosync-<id> no resolverán para los colaboradores",
		})
		return
	}

	if err := h.launchRelayLocked(config, body); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  err.Error(),
			"detail": "config FRPS inválida o no se pudo arrancar el proceso",
		})
		return
	}
	h.status.Relay.ResolvedAddrs = addrs
	slog.Info("network: frps relay started", "pid", h.status.Relay.PID, "bind", h.status.Relay.BindPort, "host", h.status.Relay.SubdomainHost, "resolved", addrs)
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// launchRelayLocked extracts frps, renders+verifies the frps.toml and starts
// the process. The caller holds h.mu. Persists relay_config/relay_enabled so
// the relay resumes on the next boot (AutoEnableRelay).
func (h *NetworkHandler) launchRelayLocked(cfg relayRequest, body []byte) error {
	if h.testLaunchRelay != nil {
		if err := h.testLaunchRelay(cfg); err != nil {
			return err
		}
		h.markRelayRunning(cfg)
		h.persistRelaySettings(body)
		return nil
	}

	frpsPath, err := frps.Extract()
	if err != nil {
		return fmt.Errorf("failed to extract frps: %v", err)
	}

	configPath := filepath.Join(os.TempDir(), "espejosync-frps.toml")
	tomlConfig := buildFRPSConfig(cfg, filepath.Join(h.storage, "relay.log"))
	if err := os.WriteFile(configPath, []byte(tomlConfig), 0600); err != nil {
		return fmt.Errorf("failed to write frps config: %v", err)
	}

	// Fail-fast gate: never start frps with a config the binary rejects.
	verifyCmd := exec.Command(frpsPath, "verify", "-c", configPath)
	hideCmdWindow(verifyCmd)
	if out, err := verifyCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("config FRPS inválida: %s", truncate(string(out), 500))
	}

	cmd := exec.Command(frpsPath, "-c", configPath)
	hideCmdWindow(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start frps: %v", err)
	}
	h.relay = cmd.Process
	h.markRelayRunning(cfg)
	h.persistRelaySettings(body)
	go h.monitorRelay(cmd)
	h.netlog("frps relay started", "pid", h.relay.Pid, "bind", cfg.BindPort, "host", cfg.SubdomainHost)
	// Best-effort UPnP port mapping for FRPS ports (also run by
	// AutoEnableRelay at boot, both paths funnel through here).
	h.tryUPnP(cfg.BindPort, "FRPS Control")
	h.tryUPnP(cfg.VhostHTTPPort, "FRPS Vhost HTTP")
	return nil
}

// persistRelaySettings stores the relay parameters + auto-restart flag so the
// relay resumes on the next boot (AutoEnableRelay). Caller holds h.mu.
func (h *NetworkHandler) persistRelaySettings(body []byte) {
	if h.database == nil {
		return
	}
	if body == nil {
		body = []byte("{}")
	}
	h.database.SetSetting("relay_config", string(body))
	h.database.SetSetting("relay_enabled", "1")
}

// markRelayRunning updates the status relay fields after a successful start.
// Called with h.mu held (launchRelayLocked / test hook path).
func (h *NetworkHandler) markRelayRunning(cfg relayRequest) {
	h.status.Relay = RelayStatus{
		Token:         cfg.Token,
		Running:       true,
		Enabled:       true,
		BindAddr:      cfg.BindAddr,
		BindPort:      cfg.BindPort,
		VhostHTTPPort: cfg.VhostHTTPPort,
		DashboardPort: cfg.DashboardPort,
		SubdomainHost: cfg.SubdomainHost,
	}
	if h.relay != nil {
		h.status.Relay.PID = h.relay.Pid
	}
}

// monitorRelay awaits the frps process and clears the relay state on exit.
// The pointer guard keeps a newer process's state intact (mirror monitorTunnel).
func (h *NetworkHandler) monitorRelay(cmd *exec.Cmd) {
	err := cmd.Wait()
	h.netlog("frps relay process exited", "error", err)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.relay != cmd.Process {
		return
	}
	// Intent is left intact (relay_enabled stays 1): like network_mode on the
	// tunnel side, a crash must be resumed by AutoEnableRelay at the next boot.
	// Only the explicit relay_stop action clears the persisted flag.
	h.relay = nil
	h.status.Relay.Running = false
	h.status.Relay.PID = 0
	slog.Info("network: frps relay ended", "error", err)
}

// AutoEnableRelay resumes a persisted relay at startup when relay_enabled=1.
// Failures are warned, never fatal — the server still boots normally.
func (h *NetworkHandler) AutoEnableRelay() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.database == nil {
		return fmt.Errorf("database not available")
	}
	enabled, err := h.database.GetSetting("relay_enabled")
	if err != nil || enabled != "1" {
		return nil
	}
	if h.relay != nil {
		slog.Info("network: relay already running at startup, skipping auto-enable")
		return nil
	}
	raw, err := h.database.GetSetting("relay_config")
	if err != nil || raw == "" {
		return fmt.Errorf("relay_enabled=1 but relay_config missing")
	}
	var cfg relayRequest
	if json.Unmarshal([]byte(raw), &cfg) != nil {
		return fmt.Errorf("relay_config no válida")
	}
	relayDefaults(&cfg)
	slog.Info("network: persisted relay resuming", "bind", cfg.BindPort, "host", cfg.SubdomainHost)
	if err := h.launchRelayLocked(cfg, []byte(raw)); err != nil {
		return err
	}
	if addrs, rerr := h.relayResolveHost(cfg.SubdomainHost); rerr == nil {
		h.status.Relay.ResolvedAddrs = addrs
	} else {
		slog.Warn("network: relay resumed but subdomain host no longer resolves", "host", cfg.SubdomainHost, "err", rerr)
	}
	// Wildcard warn-only (D-19-02): a missing *.<dominio> record makes derived
	// subdomains unreachable for collaborators, but the boot must NEVER block
	// on DNS — same warn-after-launch contract as the base host above.
	if ok, werr := h.probeWildcardResolves(cfg.SubdomainHost); !ok {
		slog.Warn("network: relay resumed but wildcard record missing", "host", cfg.SubdomainHost, "err", werr)
	}
	return nil
}
