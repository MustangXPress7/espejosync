package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"espejosync/internal/cloudflared"
)

// Grupo tunnel de NetworkHandler: tunel cloudflared (quick/named, health loops con epoch-guard y config), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - handleEnableInternet
//   - launchQuickTunnel
//   - launchNamedTunnel
//   - startNamedTunnel
//   - writeCloudflareNamedConfig
//   - readNamedTunnelConfig
//   - handleConfigureNamedTunnel
//   - handleClearNamedTunnel
//   - handleClearHostname
//   - parseCloudflaredOutput
//   - monitorTunnel
//   - tunnelHealthLoop
//   - probeTunnelHealth
//   - handleCloudflaredBin
//   - handleCloudflaredState
//   - runCloudflaredCommand
//   - handleCloudflaredRun
//   - userHomeDir
//   - fileExists
//   - validTunnelName
//   - validHostname
//   - handleValidateHostname
//   - handleUpdateTunnelConfig
//   - isValidHostname
//   - parseExpiryDate

func (h *NetworkHandler) handleEnableInternet(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.netlog("handleEnableInternet: request received", "client", r.RemoteAddr)
	if h.tunnel != nil {
		h.netlog("tunnel already running, rejecting")
		writeNetworkJSON(w, http.StatusConflict, map[string]interface{}{
			"error": "tunnel already running",
		})
		return
	}

	tunnelKind := "quick"
	if h.database != nil {
		if val, err := h.database.GetSetting("tunnel_kind"); err == nil && val != "" {
			tunnelKind = val
		}
	}
	if tunnelKind == "named" {
		cfg := h.readNamedTunnelConfig()
		if cfg == nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "configuracion de tunel nombrado incompleta",
				"hint":  "Guarda de nuevo el tunel nombrado en la pestana Red antes de exponer el servidor.",
			})
			return
		}
		h.startNamedTunnel(w, cfg)
		return
	}

	if err := h.launchQuickTunnel(); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": err.Error(),
			"hint":  "Error al iniciar el tunel de cloudflared. Revisa network.log.",
		})
		return
	}
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// launchQuickTunnel starts a cloudflared quick tunnel as a subprocess and
// captures its public URL asynchronously. It requires the caller to hold h.mu
// (the HTTP handlers and the startup auto-enable both do). Returns an error
// when extraction or process start fails.
func (h *NetworkHandler) launchQuickTunnel() error {
	if h.testLaunchQuick != nil {
		return h.testLaunchQuick()
	}
	cfPath, err := cloudflared.Extract()
	if err != nil {
		h.netlog("cloudflared extraction failed", "error", err)
		return fmt.Errorf("failed to extract cloudflared: %v", err)
	}
	h.netlog("cloudflared extracted", "path", cfPath)

	cmd := exec.Command(cfPath, "tunnel", "--url", fmt.Sprintf("http://localhost:%d", h.port))
	hideCmdWindow(cmd)
	// cloudflared writes everything (including the quick-tunnel URL banner) to
	// stderr on modern versions, so parse both pipes.
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		h.netlog("failed to create stderr pipe", "error", err)
		return fmt.Errorf("failed to create stderr pipe: %v", err)
	}

	// Capture stdout too (older cloudflared versions print the URL there).
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		h.netlog("failed to create stdout pipe", "error", err)
		return fmt.Errorf("failed to create stdout pipe: %v", err)
	}

	if err := cmd.Start(); err != nil {
		h.netlog("failed to start cloudflared", "error", err)
		return fmt.Errorf("failed to start cloudflared: %v", err)
	}

	pid := cmd.Process.Pid
	h.tunnel = cmd.Process
	h.tunnelEpoch++
	epoch := h.tunnelEpoch
	h.status.Mode = ModeIntenet
	h.status.TunnelPID = pid
	h.status.TunnelURL = "Waiting for tunnel URL..."
	h.status.TunnelHealthy = false
	h.persistedTunnelURL = ""
	if h.database != nil {
		h.database.SetSetting("network_mode", "internet")
		h.database.SetSetting("tunnel_url", "")
	}

	// Parse output in goroutines to extract URL (URL may come from either pipe)
	go h.parseCloudflaredOutput(stdoutPipe, cmd)
	go h.parseCloudflaredOutput(stderrPipe, cmd)
	go h.monitorTunnel(cmd)
	go h.tunnelHealthLoop(epoch)
	h.netlog("cloudflared started", "pid", pid, "args", fmt.Sprintf("tunnel --url http://localhost:%d", h.port))
	slog.Info("network: cloudflared tunnel started", "pid", pid)
	return nil
}

// launchNamedTunnel starts a cloudflared named tunnel (stable URL via the
// user's own domain) instead of the ephemeral quick tunnel. The public
// hostname is known in advance, so no stdout parsing is needed. Requires the
// caller to hold h.mu.
func (h *NetworkHandler) launchNamedTunnel(cfg map[string]string) error {
	if h.testLaunchNamed != nil {
		return h.testLaunchNamed(cfg)
	}
	cfPath, err := cloudflared.Extract()
	if err != nil {
		return fmt.Errorf("failed to extract cloudflared: %v", err)
	}
	confPath, err := writeCloudflareNamedConfig(h.port, cfg)
	if err != nil {
		return fmt.Errorf("failed to write cloudflared config: %v", err)
	}
	logPath := filepath.Join(os.TempDir(), "espejosync-cloudflared.log")
	cmd := exec.Command(cfPath, "tunnel", "--config", confPath, "run")
	hideCmdWindow(cmd)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start cloudflared: %v", err)
	}

	host := cfg["hostname"]
	tunnelURL := "https://" + host
	pid := cmd.Process.Pid
	h.tunnel = cmd.Process
	h.tunnelEpoch++
	epoch := h.tunnelEpoch
	h.status.Mode = ModeIntenet
	h.status.TunnelPID = pid
	h.status.TunnelURL = tunnelURL
	h.status.ExternalURL = tunnelURL
	h.status.TunnelHealthy = false
	h.persistedTunnelURL = tunnelURL
	if h.database != nil {
		h.database.SetSetting("network_mode", "internet")
		h.database.SetSetting("tunnel_url", tunnelURL)
	}
	go h.monitorTunnel(cmd)
	go h.tunnelHealthLoop(epoch)
	slog.Info("network: named tunnel started", "pid", pid, "url", tunnelURL, "logfile", logPath)

	// Propagate new server URL to remote projects
	h.propagateServerURLToRemoteProjects(tunnelURL, "", 0)

	return nil
}

// startNamedTunnel is the HTTP wrapper for launchNamedTunnel; it maps start
// failures to a JSON error response.
func (h *NetworkHandler) startNamedTunnel(w http.ResponseWriter, cfg map[string]string) {
	if err := h.launchNamedTunnel(cfg); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": err.Error(),
			"hint":  "Revisa la ruta del archivo de credenciales y que contenga un TunnelID valido.",
		})
		return
	}
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// writeCloudflareNamedConfig generates a cloudflared YAML config that routes the
// public hostname to the local HTTP server, and writes it to a temp file.
func writeCloudflareNamedConfig(port int, cfg map[string]string) (string, error) {
	credsFile := expandEnvVars(cfg["credentials_file"])
	host := cfg["hostname"]
	if credsFile == "" || host == "" {
		return "", fmt.Errorf("missing credentials_file or hostname")
	}
	tunnelID := ""
	if b, err := os.ReadFile(credsFile); err == nil {
		var c struct {
			TunnelID string `json:"TunnelID"`
		}
		if json.Unmarshal(b, &c) == nil {
			tunnelID = c.TunnelID
		}
	}
	if tunnelID == "" {
		return "", fmt.Errorf("cannot read TunnelID from %s", credsFile)
	}
	yamlStr := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	conf := fmt.Sprintf("tunnel: %s\ncredentials-file: %s\n\ningress:\n  - hostname: %s\n    service: http://localhost:%d\n  - service: http_status:404\n",
		yamlStr(tunnelID), yamlStr(credsFile), yamlStr(host), port)
	confPath := filepath.Join(os.TempDir(), "espejosync-cloudflared.yml")
	if err := os.WriteFile(confPath, []byte(conf), 0o600); err != nil {
		return "", err
	}
	return confPath, nil
}

// readNamedTunnelConfig returns the saved named-tunnel settings from the DB, or
// nil when none is configured.
func (h *NetworkHandler) readNamedTunnelConfig() map[string]string {
	if h.database == nil {
		return nil
	}
	name, _ := h.database.GetSetting("cf_tunnel_name")
	creds, _ := h.database.GetSetting("cf_credentials_file")
	host, _ := h.database.GetSetting("cf_hostname")
	if name == "" && creds == "" && host == "" {
		return nil
	}
	return map[string]string{"tunnel_name": name, "credentials_file": creds, "hostname": host}
}

func (h *NetworkHandler) handleConfigureNamedTunnel(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var req struct {
		TunnelName      string `json:"tunnel_name"`
		CredentialsFile string `json:"credentials_file"`
		Hostname        string `json:"hostname"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "cuerpo invalido",
		})
		return
	}
	if req.TunnelName == "" || req.CredentialsFile == "" || req.Hostname == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "tunnel_name, credentials_file y hostname son obligatorios",
		})
		return
	}
	abs, err := filepath.Abs(expandEnvVars(req.CredentialsFile))
	if err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "ruta de credenciales invalida",
		})
		return
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": fmt.Sprintf("no se puede leer el archivo de credenciales: %v", err),
			"hint":  "Se genera con 'cloudflared tunnel create <nombre>' y vive en ~/.cloudflared/<tunnel-id>.json.",
		})
		return
	}
	// 18-02 (D-18-07): validate the credentials.json SERVER-SIDE with the same
	// validator that feeds the readiness payload before persisting anything.
	if _, err := validateCredentialsJSON(data); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": err.Error(),
			"hint":  credentialsHint,
		})
		return
	}
	if h.database != nil {
		h.database.SetSetting("tunnel_kind", "named")
		h.database.SetSetting("cf_tunnel_name", req.TunnelName)
		h.database.SetSetting("cf_credentials_file", abs)
		h.database.SetSetting("cf_hostname", req.Hostname)
	}
	slog.Info("network: named tunnel configured", "tunnel", req.TunnelName, "hostname", req.Hostname)
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":  "tunel nombrado guardado. El boton Exponer servidor usara la URL estable.",
		"hostname": "https://" + req.Hostname,
	})
}

func (h *NetworkHandler) handleClearNamedTunnel(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.database != nil {
		h.database.SetSetting("tunnel_kind", "quick")
		h.database.SetSetting("cf_tunnel_name", "")
		h.database.SetSetting("cf_credentials_file", "")
		h.database.SetSetting("cf_hostname", "")
	}
	slog.Info("network: back to quick tunnel")
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message": "volviste al tunel quick (URL aleatoria trycloudflare.com)",
	})
}

// handleClearHostname releases the configured tunnel hostname (OQ-12).
// POST /api/network?action=clear_hostname
//
// Clears settings.tunnel_hostname (the unified free/BYO hostname, D-16-09) plus
// the frp residues written by the 16-03 flow: frp_vhost is always cleared
// (idempotent), and frp_subdomain_host — the key frpc/frps actually route on —
// only when tunnel_provider is "frp" (for cloudflared it is not our domain; the
// named-tunnel config has its own clear_named_tunnel). Also clears the expiry
// date fields (16-05): tunnel_hostname_expires_at and tunnel_hostname_expired_at
// — a released hostname does not expire. It never touches tunnel_provider, the
// cf_* named-tunnel fields, the network mode, or a running tunnel, and it makes
// NO third-party API calls: deleting the subdomain at DigitalPlat/Cloudflare is
// manual in the user's dashboard (locked decision).
// D-16-10 reacts immediately: readiness derives domain_configured from the
// string, now empty → chip disappears without the frontend having to recompute.
func (h *NetworkHandler) handleClearHostname(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.database != nil {
		h.database.SetSetting("tunnel_hostname", "")
		h.database.SetSetting("frp_vhost", "")
		// 16-05: clear expiry date fields — a released hostname does not expire
		h.database.SetSetting("tunnel_hostname_expires_at", "")
		h.database.SetSetting("tunnel_hostname_expired_at", "")
		if provider, err := h.database.GetSetting("tunnel_provider"); err == nil && provider == "frp" {
			h.database.SetSetting("frp_subdomain_host", "")
		}
	}
	slog.Info("network: hostname released")
	// Re-read the cleared value (same read as handleStatus) so the frontend can
	// consume the refreshed state without re-querying.
	tunnelHostname := ""
	if h.database != nil {
		if val, err := h.database.GetSetting("tunnel_hostname"); err == nil {
			tunnelHostname = val
		}
	}
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":         "Hostname liberado",
		"tunnel_hostname": tunnelHostname,
	})
}

func (h *NetworkHandler) parseCloudflaredOutput(pipe io.ReadCloser, cmd *exec.Cmd) {
	buf := make([]byte, 4096)
	var output strings.Builder

	for {
		n, err := pipe.Read(buf)
		if n > 0 {
			output.Write(buf[:n])
			// Print to console AND to the tunnel log file so the user can
			// diagnose from disk instead of reading the noisy console.
			os.Stdout.Write(buf[:n])
			h.tunnelLogMu.Lock()
			h.tunnelLogFile.Write(buf[:n])
			h.tunnelLogFile.Sync()
			h.tunnelLogMu.Unlock()

			// Look for URL pattern
			lines := strings.Split(output.String(), "\n")
			for _, line := range lines {
				if strings.Contains(line, "trycloudflare.com") {
					// Extract URL
					start := strings.Index(line, "https://")
					if start >= 0 {
						end := strings.IndexByte(line[start:], ' ')
						if end < 0 {
							end = len(line) - start
						}
						url := strings.TrimSpace(line[start : start+end])

						h.tunnelCapturedOnce.Do(func() {
							h.mu.Lock()
							h.status.TunnelURL = url
							h.status.ExternalURL = url
							h.persistedTunnelURL = url
							h.mu.Unlock()

							if h.database != nil {
								h.database.SetSetting("tunnel_url", url)
							}

							h.netlog("tunnel URL captured", "url", url)
							slog.Info("network: cloudflared URL captured", "url", url)

							// Propagate new server URL to remote projects
							h.propagateServerURLToRemoteProjects(url, "", 0)
						})
						return
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	if output.Len() > 0 {
		h.netlog("cloudflared output ended without URL captured", "output_sample", truncate(output.String(), 500))
	} else {
		h.netlog("cloudflared output pipe ended, no output received")
	}
}

func (h *NetworkHandler) monitorTunnel(cmd *exec.Cmd) {
	err := cmd.Wait()
	h.netlog("cloudflared process exited", "error", err)
	h.mu.Lock()
	defer h.mu.Unlock()
	// Epoch guard: when the tunnel was rotated while this process was running,
	// the handler state belongs to the newer process — return without resetting.
	if h.tunnel != cmd.Process {
		return
	}
	h.tunnelEpoch++
	if err != nil {
		slog.Info("network: cloudflare tunnel ended", "error", err)
	}
	h.tunnel = nil
	h.status.Mode = ModeLAN
	h.status.TunnelPID = 0
	h.status.TunnelURL = ""
	h.status.TunnelHealthy = false
	h.status.TunnelStatusCode = 0
	h.status.TunnelPingMS = 0
	h.status.TunnelHealthAt = ""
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
	// Propagate fallback LAN URL to remote projects
	if newURL != "" {
		h.propagateServerURLToRemoteProjects(newURL, "", 0)
	}
	slog.Info("network: tunnel process exited, fallback to LAN", "fallback_count", h.status.FallbackCount)
}

// tunnelHealthLoop probes the active tunnel URL every tunnelHealthInterval and
// records reachability + latency into h.status. It exits when the tunnel epoch
// changes, i.e. when the process is stopped or replaced by a new one.
func (h *NetworkHandler) tunnelHealthLoop(epoch int64) {
	ticker := time.NewTicker(tunnelHealthInterval)
	defer ticker.Stop()
	for {
		if !h.probeTunnelHealth(epoch) {
			return
		}
		select {
		case <-ticker.C:
		}
	}
}

// probeTunnelHealth performs a single GET against the active tunnel URL. It
// returns false when the tunnel epoch changed (process stopped/replaced),
// signalling the loop to stop. While no URL is resolved yet (quick tunnel
// still handshaking) it skips probing and keeps looping.
func (h *NetworkHandler) probeTunnelHealth(epoch int64) bool {
	h.mu.RLock()
	if h.tunnelEpoch != epoch {
		h.mu.RUnlock()
		return false
	}
	url := h.status.TunnelURL
	h.mu.RUnlock()

	if url == "" || url == "Waiting for tunnel URL..." {
		return true
	}

	client := &http.Client{Timeout: tunnelHealthTimeout}
	start := time.Now()
	resp, err := client.Get(url)
	elapsed := time.Since(start).Milliseconds()
	healthy := false
	statusCode := 0
	if err == nil {
		resp.Body.Close()
		healthy = true
		statusCode = resp.StatusCode
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tunnelEpoch != epoch {
		return false
	}
	h.status.TunnelHealthy = healthy
	h.status.TunnelStatusCode = statusCode
	h.status.TunnelPingMS = elapsed
	h.status.TunnelHealthAt = time.Now().Format("15:04:05")
	if !healthy {
		slog.Warn("network: tunnel health check failed", "url", url, "error", err)
	} else {
		slog.Debug("network: tunnel health ok", "url", url, "status", statusCode, "ping_ms", elapsed)
		// 27d-gap: the relay tunnel answered, so record it as the last mode
		// that worked — it becomes the boot fallback after a power cycle.
		if h.status.Mode == ModeIntenet {
			h.noteSuccessfulModeLocked(ModeIntenet)
		}
	}
	return true
}

// handleCloudflaredBin ensures the embedded cloudflared.exe is extracted and
// returns its real path on disk. The wizard uses this to give the user
// copy-paste commands that work out of the box — no manual download/install of
// the binary is ever needed (UAT finding: a "stuck" installer fetched from the
// Cloudflare site).
// GET /api/network/cloudflared_bin
func (h *NetworkHandler) handleCloudflaredBin(w http.ResponseWriter, r *http.Request) {
	path, err := cloudflared.Extract()
	if err != nil {
		slog.Error("cloudflared_bin: extract failed", "err", err)
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo extraer el binario integrado de cloudflared: " + err.Error(),
			"hint":  "revisa los permisos de la carpeta temporal e inténtalo de nuevo",
		})
		return
	}
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"path": path,
	})
}

// cloudflaredState reports the Cloudflare wizard's environment: the embedded
// binary path, the user's .cloudflared credentials dir, whether cert.pem
// (authenticated account) exists, and any named-tunnel credential JSON files
// already present. The wizard polls this while `cloudflared tunnel login`
// waits for the browser OAuth to finish.
// GET /api/network/cloudflared_state
func (h *NetworkHandler) handleCloudflaredState(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}
	binPath, _ := cloudflared.Extract()
	credsDir := filepath.Join(userHomeDir(), ".cloudflared")
	certPath := filepath.Join(credsDir, "cert.pem")
	certExists := fileExists(certPath)

	state := map[string]interface{}{
		"bin_path":         binPath,
		"credentials_dir":  credsDir,
		"cert_exists":      certExists,
		"credentials_file": "",
	}
	if certExists {
		// Scan for named-tunnel credential JSONs (<tunnel-id>.json).
		if entries, err := os.ReadDir(credsDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				state["credentials_file"] = filepath.Join(credsDir, e.Name())
			}
		}
	}
	writeNetworkJSON(w, http.StatusOK, state)
}

// runCloudflaredCommand executes the embedded cloudflared.exe with a fixed
// argument list. No user-controlled shell: args are appended verbatim as
// exec.Command arguments (never through a shell), so there is no injection
// surface beyond the process's own flags. Used by handleCloudflaredRun.
func runCloudflaredCommand(binPath string, args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, args...)
	hideCmdWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

// handleCloudflaredRun drives cloudflared from the wizard buttons instead of
// making the user type terminal commands. Supported bodies:
//
//	{ "action": "login" }                      -> cloudflared tunnel login (opens browser, waits)
//	{ "action": "create", "name": "espejosync" } -> cloudflared tunnel create <name>
//	{ "action": "route", "name": "espejosync", "hostname": "sync.dominio.com" }
//	                                                -> cloudflared tunnel route dns <name> <hostname>
//
// login is async (the browser OAuth may take minutes); the other two are
// short-running commands. The frontend polls /cloudflared_state between calls.
// POST /api/network/cloudflared_run
func (h *NetworkHandler) handleCloudflaredRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}
	var req struct {
		Action   string `json:"action"`
		Name     string `json:"name"`
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "cuerpo JSON inválido: " + err.Error()})
		return
	}

	binPath, err := cloudflared.Extract()
	if err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo extraer el binario integrado de cloudflared: " + err.Error(),
		})
		return
	}

	switch req.Action {
	case "login":
		// Async: returns immediately; the browser must complete OAuth and write
		// cert.pem. Frontend polls /cloudflared_state until cert_exists=true.
		cmd := exec.Command(binPath, "tunnel", "login")
		hideCmdWindow(cmd)
		var buf bytes.Buffer
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		if err := cmd.Start(); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no se pudo lanzar cloudflared tunnel login: " + err.Error(),
			})
			return
		}
		go cmd.Wait()
		writeNetworkJSON(w, http.StatusAccepted, map[string]interface{}{
			"ok":      true,
			"message": "login iniciado: completa la autorización en el navegador",
		})
	case "create":
		if !validTunnelName(req.Name) {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "nombre de túnel inválido: solo letras, números y guiones (no al inicio/final)",
			})
			return
		}
		out, err := runCloudflaredCommand(binPath, []string{"tunnel", "create", req.Name}, 60*time.Second)
		if err != nil {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error":  "cloudflared tunnel create falló: " + err.Error(),
				"output": out,
			})
			return
		}
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"ok":     true,
			"output": out,
			"name":   req.Name,
		})
	case "route":
		if !validTunnelName(req.Name) {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "nombre de túnel inválido",
			})
			return
		}
		if !validHostname(req.Hostname) {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "hostname inválido (ej. sync.midominio.com)",
			})
			return
		}
		if _, err := os.Stat(filepath.Join(userHomeDir(), ".cloudflared", "cert.pem")); err != nil {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "primero autoriza con tu cuenta (el archivo cert.pem aún no existe)",
			})
			return
		}
		out, err := runCloudflaredCommand(binPath, []string{"tunnel", "route", "dns", req.Name, req.Hostname}, 60*time.Second)
		if err != nil {
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error":  "cloudflared tunnel route falló: " + err.Error(),
				"output": out,
			})
			return
		}
		writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"output":   out,
			"name":     req.Name,
			"hostname": req.Hostname,
		})
	default:
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "acción no soportada: usa login, create o route",
		})
	}
}

// userHomeDir returns the current user's home directory (os.UserHomeDir with a
// safe fallback).
func userHomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	if os.Getenv("USERPROFILE") != "" {
		return os.Getenv("USERPROFILE")
	}
	return "."
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// validTunnelName matches a cloudflared named-tunnel name ([a-z0-9-], no
// leading/trailing hyphen).
func validTunnelName(s string) bool {
	if len(s) == 0 || len(s) > 100 {
		return false
	}
	if !regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$`).MatchString(s) {
		return false
	}
	return true
}

// validHostname matches a conventional fully-qualified hostname.
func validHostname(s string) bool {
	// Reuse the same pattern the frontend validator enforces.
	return regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`).MatchString(s)
}

// handleValidateHostname validates a hostname's DNS resolution against the
// expected tunnel provider (cloudflared or frp).
// GET /api/network/validate_hostname?host=sync.example.com&provider=cloudflared|frp&assume_cloudflare=true&assume_frp=true
func (h *NetworkHandler) handleValidateHostname(w http.ResponseWriter, r *http.Request) {
	slog.Debug("validate_hostname: request", "path", r.URL.Path, "host", r.URL.Query().Get("host"), "provider", r.URL.Query().Get("provider"), "remote", r.RemoteAddr)
	if r.Method != "GET" {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"error": "method not allowed",
		})
		return
	}

	host := r.URL.Query().Get("host")
	provider := r.URL.Query().Get("provider")
	assumeCloudflare := r.URL.Query().Get("assume_cloudflare") == "true"
	assumeFRP := r.URL.Query().Get("assume_frp") == "true"

	if host == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "missing 'host' query parameter",
		})
		return
	}
	if provider == "" {
		provider = "cloudflared"
	}
	if provider != "cloudflared" && provider != "frp" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "invalid provider: must be 'cloudflared' or 'frp'",
		})
		return
	}

	// Basic hostname format validation
	if !isValidHostname(host) {
		writeNetworkJSON(w, http.StatusOK, ValidateHostnameResponse{
			Valid:            false,
			IPs:              []string{},
			ProviderMatch:    false,
			Warnings:         []string{"Formato de hostname inválido"},
			AssumeCloudflare: assumeCloudflare,
			AssumeFRP:        assumeFRP,
			DerivedHostname:  "",
			DerivedResolves:  false,
		})
		return
	}

	var ips []string
	var warnings []string
	providerMatch := false
	derivedHostname := ""
	derivedResolves := false
	// persisted frp_server_addr — read once, used by BOTH the providerMatch
	// comparison and the 7000 port probe (one host source, no divergence,
	// 18-01 key_links). Empty for cloudflared/pangolin.
	frpServerAddr := ""

	// Resolve A/AAAA records
	aRecords, err := net.LookupIP(host)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("No se pudo resolver A/AAAA: %v", err))
	} else {
		for _, ip := range aRecords {
			ips = append(ips, ip.String())
		}
	}

	// Resolve CNAME
	cname, err := net.LookupCNAME(host)
	if err == nil && cname != host+"." {
		warnings = append(warnings, fmt.Sprintf("CNAME apunta a: %s", strings.TrimSuffix(cname, ".")))
	}

	// Check provider-specific match
	if provider == "cloudflared" {
		if assumeCloudflare {
			providerMatch = true
			warnings = append(warnings, "Modo 'asumo DNS en Cloudflare' activado — validación de IP omitida")
		} else {
			for _, ipStr := range ips {
				ip := net.ParseIP(ipStr)
				if ip != nil && isCloudflareIP(ip) {
					providerMatch = true
					break
				}
			}
			if !providerMatch && len(ips) > 0 {
				warnings = append(warnings, "El hostname no resuelve a IPs de Cloudflare. ¿Gestionas el DNS en Cloudflare? Si es así, marca 'asumo DNS en Cloudflare'.")
			}
		}
	} else if provider == "frp" {
		if h.database != nil {
			if val, err := h.database.GetSetting("frp_server_addr"); err == nil {
				frpServerAddr = val
			}
		}
		if frpServerAddr == "" {
			warnings = append(warnings, "No hay frp_server_addr configurado en el servidor")
		}

		if assumeFRP {
			providerMatch = true
			if frpServerAddr != "" {
				warnings = append(warnings, "Modo 'es mi VPS/relay' activado — validación de IP omitida")
			}
		} else if frpServerAddr != "" {
			// Host part of the persisted frp_server_addr via net.SplitHostPort
			// semantics — NEVER strings.Index (the old code truncated
			// unbracketed IPv6 literals at the first ':', D-18-03). The same
			// split feeds the 7000 port probe below.
			frpHost, _ := splitFRPHostPort(frpServerAddr)
			frpIPs, err := net.LookupIP(frpHost)
			if err == nil {
				for _, ip := range frpIPs {
					for _, hostIP := range aRecords {
						if ip.Equal(hostIP) {
							providerMatch = true
							break
						}
					}
					if providerMatch {
						break
					}
				}
			}
			if !providerMatch && len(ips) > 0 {
				warnings = append(warnings, fmt.Sprintf("El hostname no resuelve a la IP del servidor FRP (%s). ¿Es tu VPS/relay? Si es así, marca 'es mi VPS/relay'.", frpHost))
			}
		}

		// GAP-2 (RESEARCH §Q3 / Pitfall 3): the frps routes the DERIVED
		// subdomain — usuario-espejosync-<instanceID>.<host> — which requires a
		// wildcard record *.<host>. Validating only the base host misses a
		// missing wildcard (the derived name NXDOMAINs). One extra net.LookupIP;
		// the result is an actionable warning, never a blocker on `valid`
		// (same "warnings is the deliverable" model as the rest of the endpoint).
		if h.database != nil {
			if instanceID, err := h.database.GetOrCreateInstanceID(); err == nil {
				derived := deriveFRPSubdomain(instanceID, 0) + "." + host
				derivedHostname = derived
				if _, err := net.LookupIP(derived); err == nil {
					derivedResolves = true
				} else {
					warnings = append(warnings, fmt.Sprintf(
						"El subdominio derivado %s no resuelve. El tráfico FRP se sirve en usuario-espejosync-<id>.<host>; crea el registro A/AAAA *.%s → IP del frps (wildcard).",
						derived, host))
				}
			}
		}
	}

	valid := len(ips) > 0 && providerMatch

	resp := ValidateHostnameResponse{
		Valid:            valid,
		IPs:              ips,
		ProviderMatch:    providerMatch,
		Warnings:         warnings,
		AssumeCloudflare: assumeCloudflare,
		AssumeFRP:        assumeFRP,
		DerivedHostname:  derivedHostname,
		DerivedResolves:  derivedResolves,
	}
	// D-18-01/D-18-13: FRP save-gate probe — TCP reachability of the PERSISTED
	// frp_server_addr control port (7000). Runs for provider=frp regardless of
	// assume_frp (the save blocks unconditionally) and only ever targets the
	// persisted addr, never the user-controlled host param (T-18-01). A failed
	// probe must serialize literal `false` for the frontend
	// (data.frp_port_accessible === false) gate.
	if provider == "frp" {
		// D-18-01/D-18-13: the save gate always needs a definite answer. With
		// a persisted addr we probe it; without one (nothing to probe) the
		// check reports false explicitly so the gate cannot look fresh — the
		// frontend blocks the save either way ("No hay frp_server_addr"
		// warning is appended by the schema/derivation code above).
		ok := false
		if frpServerAddr != "" {
			res := h.frpPortCheck(frpServerAddr, false)
			ok = res.Ok
			resp.FRPPortError = res.ErrMsg
		}
		resp.FRPPortAccessible = &ok
	}
	slog.Debug("validate_hostname: response", "valid", valid, "ips", ips, "providerMatch", providerMatch, "warnings", warnings)
	writeNetworkJSON(w, http.StatusOK, resp)
}

// handleUpdateTunnelConfig saves the tunnel configuration including hostname.
// POST /api/network?action=update_config
func (h *NetworkHandler) handleUpdateTunnelConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"error": "method not allowed",
		})
		return
	}

	var req struct {
		Provider            string  `json:"provider"`
		Hostname            string  `json:"hostname"`
		FRPServerAddr       string  `json:"frp_server_addr"`
		FRPToken            string  `json:"frp_token"`
		Vhost               string  `json:"vhost"`
		ExpiresAt           *string `json:"expires_at"`
		RequireFRPPortCheck *bool   `json:"require_frp_port_check"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "cuerpo inválido",
		})
		return
	}

	if req.Provider == "" {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
			"error": "provider requerido",
		})
		return
	}

	if h.database == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "base de datos no disponible",
		})
		return
	}

	// Save tunnel provider
	if err := h.database.SetSetting("tunnel_provider", req.Provider); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "no se pudo guardar el proveedor",
		})
		return
	}

	// Save tunnel hostname (unified field for both free and BYO domains)
	if req.Hostname != "" {
		if err := h.database.SetSetting("tunnel_hostname", req.Hostname); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no se pudo guardar el hostname",
			})
			return
		}
	}

	// Validate and persist expiry date (optional) — ISO 8601 (RFC3339) or YYYY-MM-DD
	if req.ExpiresAt != nil {
		if *req.ExpiresAt != "" {
			expiresAt, err := parseExpiryDate(*req.ExpiresAt)
			if err != nil {
				writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
					"error": "fecha de expiración inválida (formato ISO)",
				})
				return
			}
			// Persist in RFC3339 format for consistency
			if err := h.database.SetSetting("tunnel_hostname_expires_at", expiresAt.Format(time.RFC3339)); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo guardar la fecha de expiración",
				})
				return
			}
		} else {
			// Explicit empty string = clear the expiry date
			if err := h.database.SetSetting("tunnel_hostname_expires_at", ""); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo limpiar la fecha de expiración",
				})
				return
			}
		}
	}
	// If req.ExpiresAt is nil (field not provided), don't touch the setting

	// Provider-specific config
	switch req.Provider {
	case "cloudflared":
		// For named tunnel, hostname is already saved above
		// The existing named tunnel config (cf_tunnel_name, cf_credentials_file, cf_hostname) is handled separately
	case "frp":
		if req.FRPServerAddr != "" {
			if err := h.database.SetSetting("frp_server_addr", req.FRPServerAddr); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo guardar frp_server_addr",
				})
				return
			}
			// D-18-04: the addr changed -> cached port-check results are stale;
			// empty the cache so the next save gate / readiness poll re-probes.
			h.invalidateFRPCache()
		}
		// D-18-16: persist the port-check gate flag only when the client sent
		// it explicitly; an absent field leaves the stored value untouched
		// (seed-on-read default "true" covers fresh installs).
		if req.RequireFRPPortCheck != nil {
			v := "false"
			if *req.RequireFRPPortCheck {
				v = "true"
			}
			if err := h.database.SetSetting("require_frp_port_check", v); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo guardar el check de puerto",
				})
				return
			}
		}
		if req.FRPToken != "" {
			if err := h.database.SetSetting("frp_token", req.FRPToken); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo guardar frp_token",
				})
				return
			}
		}
		// GAP-2 (16-03, RESEARCH Q2): the validated BYO hostname must match what
		// frp actually routes. The frps serves <derived-subdomain>.<host> from
		// frp_subdomain_host (phase 13 identity model, deriveFRPSubdomain), so the
		// hostname validated by the BYO-frp route is persisted as
		// frp_subdomain_host — the source of truth for frpc/frps. The legacy
		// `vhost` input is still parsed for old clients but deliberately ignored:
		// frp_vhost was write-only (nothing ever read it), so no value is derived
		// from it.
		if req.Hostname != "" {
			if err := h.database.SetSetting("frp_subdomain_host", req.Hostname); err != nil {
				writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
					"error": "no se pudo guardar frp_subdomain_host",
				})
				return
			}
		}
		// Clean the residual frp_vhost from older installs (idempotent: settings
		// is key/value, no schema). Only the dead key is touched — never a live
		// tunnel config, since frp startup never read frp_vhost.
		if err := h.database.SetSetting("frp_vhost", ""); err != nil {
			writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
				"error": "no se pudo limpiar frp_vhost",
			})
			return
		}
	case "pangolin":
		// Pangolin config handled elsewhere if needed
	}

	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Configuración guardada",
	})
}

// isValidHostname performs basic hostname validation (RFC 1123)
func isValidHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	// Allow trailing dot for FQDN
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	labels := strings.Split(host, ".")
	// Require at least 2 labels (hostname + TLD)
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		// Must start and end with alphanumeric, middle can have hyphens
		if !strings.ContainsAny(label[0:1], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
			return false
		}
		if !strings.ContainsAny(label[len(label)-1:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
			return false
		}
		for _, r := range label {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-", r) {
				return false
			}
		}
	}
	return true
}

// parseExpiryDate parses an expiry date string in either RFC3339 or YYYY-MM-DD format.
// Returns the parsed time in UTC. Returns error if the format is invalid.
func parseExpiryDate(s string) (time.Time, error) {
	// Try RFC3339 first (e.g., "2026-12-31T23:59:59Z" or "2026-12-31T23:59:59+01:00")
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	// Try YYYY-MM-DD (date only, treated as end of day UTC)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.UTC), nil
	}
	return time.Time{}, fmt.Errorf("invalid date format")
}
