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
	"strconv"
	"strings"

	"espejosync/internal/db"
	"espejosync/internal/frpc"
)

// Grupo frp de NetworkHandler: FRP (enable, start, rotate_identity, set_provider, generation), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - getFRPGeneration
//   - setFRPGeneration
//   - frpRequest
//   - handleEnableFRP
//   - startFRPTunnel
//   - handleRotateIdentity
//   - handleSetProvider

// getFRPGeneration reads the frp_identity_generation setting from the DB.
// Returns 0 when the key is absent or contains non-integer data.
func getFRPGeneration(database *db.Database) int {
	v, err := database.GetSetting("frp_identity_generation")
	if err != nil || v == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0
	}
	return n
}

// setFRPGeneration persists the FRP identity generation counter.
func setFRPGeneration(database *db.Database, n int) error {
	return database.SetSetting("frp_identity_generation", strconv.Itoa(n))
}

// frpRequest carries the FRP tunnel parameters shared by handleEnableFRP,
// startFRPTunnel and handleRotateIdentity; it also mirrors the persisted
// tunnel_config body so rotation can rebuild the same tunnel parameters.
type frpRequest struct {
	ServerAddr    string `json:"frp_server_addr"`
	ServerPort    int    `json:"frp_server_port,omitempty"`
	Token         string `json:"frp_token"`
	ProxyName     string `json:"frp_proxy_name,omitempty"`
	LocalPort     int    `json:"frp_local_port,omitempty"`
	SubdomainHost string `json:"frp_subdomain_host"`
	VhostPort     int    `json:"frp_vhost_port,omitempty"`
}

func (h *NetworkHandler) handleEnableFRP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tunnel != nil {
		writeNetworkJSON(w, http.StatusConflict, map[string]interface{}{
			"error": "tunnel already running",
		})
		return
	}

	var config frpRequest
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		json.Unmarshal(body, &config)
	}

	if config.ServerAddr == "" || config.Token == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "missing required fields: frp_server_addr and frp_token",
			"hint":  "POST /api/network?action=frp with {\"frp_server_addr\":\"...\", \"frp_token\":\"...\"}",
		})
		return
	}

	if err := validateSubDomainHost(config.SubdomainHost); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
			"hint":  `frp_subdomain_host es obligatorio (ej. "frps.example.com") — solo hostname, sin esquema, puerto ni ruta`,
		})
		return
	}
	if err := validateFRPSecret(config.Token); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	if config.ServerPort == 0 {
		config.ServerPort = 7000
	}
	if config.LocalPort == 0 {
		config.LocalPort = h.port
	}
	if config.VhostPort == 0 {
		config.VhostPort = 80
	}

	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "database not available",
		})
		return
	}
	instanceID, err := h.database.GetOrCreateInstanceID()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to resolve instance identity: %v", err),
		})
		return
	}
	gen := getFRPGeneration(h.database)
	sub := deriveFRPSubdomain(instanceID, gen)
	if config.ProxyName == "" {
		config.ProxyName = sub
	}

	// Canonical host form (TrimSpace → ToLower → TrimSuffix(".")), same
	// normalization validateSubDomainHost applies internally.
	normalizedHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(config.SubdomainHost)), ".")
	h.startFRPTunnel(w, config, sub, normalizedHost, config.VhostPort, gen, body)
}

// startFRPTunnel builds, verifies and starts an frpc process, then updates the
// handler state and persists the tunnel settings. It writes the JSON error
// response itself and returns false when any step fails.
func (h *NetworkHandler) startFRPTunnel(w http.ResponseWriter, cfg frpRequest, subdomain, host string, vhostPort, gen int, body []byte) bool {
	frpcPath, err := frpc.Extract()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to extract frpc: %v", err),
		})
		return false
	}

	tomlConfig := buildFRPConfig(cfg.ServerAddr, cfg.ServerPort, cfg.Token, cfg.ProxyName, cfg.LocalPort, subdomain)

	// Write config to temp file; 0600 so the auth token is not world-readable.
	configPath := filepath.Join(os.TempDir(), "espejosync-frpc.toml")
	if err := os.WriteFile(configPath, []byte(tomlConfig), 0600); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to write frpc config: %v", err),
		})
		return false
	}

	// Fail-fast offline gate: never start frpc with a config the binary rejects.
	verifyCmd := exec.Command(frpcPath, "verify", "-c", configPath)
	hideCmdWindow(verifyCmd)
	if out, err := verifyCmd.CombinedOutput(); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  "config FRP inválida",
			"detail": truncate(string(out), 500),
		})
		return false
	}

	cmd := exec.Command(frpcPath, "-c", configPath)
	hideCmdWindow(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to start frpc: %v", err),
		})
		return false
	}

	url := buildTunnelURL(subdomain, host, vhostPort)
	pid := cmd.Process.Pid
	h.tunnel = cmd.Process
	h.tunnelEpoch++
	epoch := h.tunnelEpoch
	h.status.Mode = ModeIntenet
	h.status.TunnelPID = pid
	h.status.TunnelURL = url
	h.status.ExternalURL = url
	h.status.TunnelHealthy = false
	h.persistedTunnelURL = url
	if h.database != nil {
		h.database.SetSetting("network_mode", "internet")
		h.database.SetSetting("tunnel_provider", "frp")
		h.database.SetSetting("tunnel_config", string(body))
		h.database.SetSetting("tunnel_url", url)
		h.database.SetSetting("frp_subdomain_host", host)
		h.database.SetSetting("frp_vhost_port", strconv.Itoa(vhostPort))
		setFRPGeneration(h.database, gen)
	}
	go h.monitorTunnel(cmd)
	go h.tunnelHealthLoop(epoch)
	slog.Info("network: frpc tunnel started", "pid", pid, "server", cfg.ServerAddr)

	// Propagate new server URL to remote projects
	h.propagateServerURLToRemoteProjects(url, "", 0)

	writeNetworkJSON(w, http.StatusOK, h.status)
	return true
}

// handleRotateIdentity bumps frp_identity_generation and switches the live
// tunnel to the new subdomain (gen suffix) without touching DNS. A running
// tunnel is only stopped after the new config verifies, so a failed rotate
// leaves the old identity untouched.
func (h *NetworkHandler) handleRotateIdentity(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "database not available",
		})
		return
	}

	host, err := h.database.GetSetting("frp_subdomain_host")
	if err != nil || host == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "no hay subDomainHost guardado",
			"hint":  "Activa el tunel FRP al menos una vez antes de rotar la identidad.",
		})
		return
	}

	rawCfg, err := h.database.GetSetting("tunnel_config")
	if err != nil || rawCfg == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "no hay configuracion de tunel guardada",
			"hint":  "Activa el tunel FRP al menos una vez antes de rotar la identidad.",
		})
		return
	}
	var cfg frpRequest
	if json.Unmarshal([]byte(rawCfg), &cfg) != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "la configuracion de tunel guardada no es valida",
		})
		return
	}

	if cfg.ServerAddr == "" || cfg.Token == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "la configuracion de tunel guardada esta incompleta",
		})
		return
	}
	if err := validateFRPSecret(cfg.Token); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
		})
		return
	}
	if err := validateSubDomainHost(host); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
		})
		return
	}
	normalizedHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")

	if cfg.ServerPort == 0 {
		cfg.ServerPort = 7000
	}
	if cfg.LocalPort == 0 {
		cfg.LocalPort = h.port
	}
	if cfg.VhostPort == 0 {
		cfg.VhostPort = 80
	}

	gen := getFRPGeneration(h.database) + 1
	instanceID, err := h.database.GetOrCreateInstanceID()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to resolve instance identity: %v", err),
		})
		return
	}
	sub := deriveFRPSubdomain(instanceID, gen)
	if cfg.ProxyName == "" {
		cfg.ProxyName = sub
	}

	if h.tunnel == nil {
		// No live tunnel: only bump the generation, the next enable uses the
		// new subdomain.
		if err := setFRPGeneration(h.database, gen); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": fmt.Sprintf("failed to persist identity generation: %v", err),
			})
			return
		}
		slog.Info("network: FRP identity rotated (no tunnel running)", "generation", gen, "subdomain", sub)
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"message": "identidad rotada; el próximo enable usará el nuevo subdominio",
		})
		return
	}

	// Verify the new config BEFORE touching the running tunnel: a failed verify
	// leaves the old identity untouched and the generation unbumped.
	frpcPath, err := frpc.Extract()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to extract frpc: %v", err),
		})
		return
	}
	tomlConfig := buildFRPConfig(cfg.ServerAddr, cfg.ServerPort, cfg.Token, cfg.ProxyName, cfg.LocalPort, sub)
	configPath := filepath.Join(os.TempDir(), "espejosync-frpc.toml")
	if err := os.WriteFile(configPath, []byte(tomlConfig), 0600); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to write frpc config: %v", err),
		})
		return
	}
	verifyCmd := exec.Command(frpcPath, "verify", "-c", configPath)
	hideCmdWindow(verifyCmd)
	if out, err := verifyCmd.CombinedOutput(); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  "config FRP inválida",
			"detail": truncate(string(out), 500),
		})
		return
	}

	// Bump AFTER verify and BEFORE killing the old tunnel so a failed rotate
	// never leaves a generation gap.
	if err := setFRPGeneration(h.database, gen); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": fmt.Sprintf("failed to persist identity generation: %v", err),
		})
		return
	}
	h.tunnel.Kill()
	h.tunnel = nil
	h.startFRPTunnel(w, cfg, sub, normalizedHost, cfg.VhostPort, gen, []byte(rawCfg))
}

func (h *NetworkHandler) handleSetProvider(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	var req struct {
		Provider string `json:"provider"`
	}
	if r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &req)
	}

	if req.Provider == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "missing provider field",
		})
		return
	}

	// Validate provider
	validProviders := map[string]bool{"cloudflared": true, "frp": true, "pangolin": true}
	if !validProviders[req.Provider] {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "invalid provider",
			"hint":  "valid providers: cloudflared, frp, pangolin",
		})
		return
	}

	if h.database != nil {
		h.database.SetSetting("tunnel_provider", req.Provider)
	}

	slog.Info("network: tunnel provider set", "provider", req.Provider)
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"provider": req.Provider,
	})
}
