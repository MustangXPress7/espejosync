package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Grupo tailcat de NetworkHandler: tailcat (enable/stop, health loop con probe, start), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - handleTailcat
//   - handleTailcatStop
//   - handleEnableTailcat
//   - tailcatHealthLoop
//   - probeTailcatHealth
//   - startTailcat

func (h *NetworkHandler) handleTailcat(w http.ResponseWriter, r *http.Request) {
	if h.tailcat == nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "tailcat no disponible",
		})
		return
	}
	if err := h.tailcat.Start(); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  "no se pudo iniciar el túnel tailcat",
			"detail": err.Error(),
		})
		return
	}

	// Switch the network mode to Tailcat so /api/network/status reports it.
	// Without this, handleUnifiedStatus keeps reporting "LAN" even while the
	// Tailcat tunnel is the active/only transport (G-22.12-3-14).
	h.mu.Lock()
	tcAddr := h.tailcat.Addr()
	h.status.Mode = ModeTailcat
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = tcAddr
	h.status.TailcatError = ""
	// Populate LANIP immediately so GetInviteURL() (ModeTailcat branch) has a
	// reachable address right after the toggle, instead of waiting for the next
	// /api/network/status poll (~10s). Without this, "Crear Token" returns 503
	// just after enabling Tailcat because LANIP is still empty.
	h.status.LANIP = getLANIP()
	if h.status.LANIP != "" {
		h.status.ExternalURL = h.lanURL(h.status.LANIP, h.port)
	}
	h.mu.Unlock()

	if h.database != nil {
		h.database.SetSetting("network_mode", "tailcat")
		h.database.SetSetting("tunnel_url", tcAddr)
	}

	slog.Info("network: Tailcat mode enabled via toggle", "addr", tcAddr)

	// Start health loop for parity with handleEnableTailcat; stop's
	// Mode == ModeTailcat guard now matches this start, keeping start/stop
	// symmetric.
	go h.tailcatHealthLoop(h.tunnelEpoch)

	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":      "túnel tailcat iniciado",
		"tailcat_addr": tcAddr,
	})
}

func (h *NetworkHandler) handleTailcatStop(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.tailcat != nil {
		h.tailcat.Stop()
	}

	// If we were in Tailcat mode, fall back to LAN
	if h.status.Mode == ModeTailcat {
		h.tunnelEpoch++
		h.status.Mode = ModeLAN
		h.status.TailcatEnabled = false
		h.status.TailcatAddr = ""
		h.status.TailcatError = ""
		h.status.TailcatHealthy = false
		h.persistedTunnelURL = ""
		h.status.LANIP = getLANIP()
		var newURL string
		if h.status.LANIP != "" {
			newURL = h.lanURL(h.status.LANIP, h.port)
			h.status.ExternalURL = newURL
		}
		if h.database != nil {
			h.database.SetSetting("network_mode", "lan")
			h.database.SetSetting("tunnel_url", "")
		}
		if newURL != "" {
			h.propagateServerURLToRemoteProjects(newURL, "", 0)
		}
	}

	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message": "túnel tailcat detenido",
	})
}

// handleEnableTailcat switches to Tailcat mode (embedded WireGuard tunnel).
// It stops any running tunnel (cloudflared/FRP), starts Tailcat, and updates
// the network mode state. The Tailcat address is propagated to remote projects.
func (h *NetworkHandler) handleEnableTailcat(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()

	if h.tailcat == nil {
		h.mu.Unlock()
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error": "tailcat no disponible",
		})
		return
	}

	// Stop any running tunnel (cloudflared/FRP) before starting Tailcat
	if h.tunnel != nil {
		h.tunnel.Kill()
		h.tunnel = nil
	}
	h.tunnelEpoch++

	if err := h.tailcat.Start(); err != nil {
		h.mu.Unlock()
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"error":  "no se pudo iniciar el túnel tailcat",
			"detail": err.Error(),
		})
		return
	}

	h.status.Mode = ModeTailcat
	tcAddr := h.tailcat.Addr()
	h.status.TailcatEnabled = true
	h.status.TailcatAddr = tcAddr
	h.status.TailcatError = ""
	h.status.ExternalURL = tcAddr // Use Tailcat address as external URL
	h.persistedTunnelURL = tcAddr

	if h.database != nil {
		h.database.SetSetting("network_mode", "tailcat")
		h.database.SetSetting("tunnel_url", tcAddr)
	}

	epoch := h.tunnelEpoch
	h.mu.Unlock()

	slog.Info("network: Tailcat mode enabled", "addr", tcAddr)

	// Start health check loop for Tailcat
	go h.tailcatHealthLoop(epoch)

	// Propagate Tailcat address to remote projects (bridge mirrors: is_bridge=1)
	h.propagateServerURLToRemoteProjects(tcAddr, tcAddr, h.port)

	// Propagate Tailcat address and port (h.port) to ALL collaborator remote projects (is_bridge=0)
	// Server-global mode: the Tailcat tunnel serves the entire server, so all collaborator
	// remote_projects across all projects get the owner's Tailcat address and the owner's HTTP port.
	if h.database != nil && IsServerMode(h.database) {
		collabProjects, err := h.database.ListCollaboratorRemoteProjects()
		if err == nil {
			for _, rp := range collabProjects {
				if err := h.database.UpdateRemoteProjectTailcat(int64(rp.ID), tcAddr, h.port); err != nil {
					slog.Warn("network: failed to update collaborator remote project tailcat", "rp_id", rp.ID, "error", err)
				} else {
					slog.Info("network: propagated Tailcat addr to collaborator remote project", "rp_id", rp.ID, "project", rp.ProjectName, "tailcat_addr", tcAddr, "tailcat_port", h.port)
				}
			}
		} else {
			slog.Warn("network: failed to list collaborator remote projects for Tailcat propagation", "error", err)
		}
	}

	h.mu.Lock()
	writeNetworkJSON(w, http.StatusOK, h.status)
	h.mu.Unlock()
}

// tailcatHealthLoop probes the Tailcat tunnel health every tunnelHealthInterval.
// If Tailcat becomes unhealthy, it triggers an automatic fallback to LAN mode.
// It exits when Tailcat is no longer running (epoch changes or Stop called).
func (h *NetworkHandler) tailcatHealthLoop(epoch int64) {
	ticker := time.NewTicker(tunnelHealthInterval)
	defer ticker.Stop()
	for {
		if !h.probeTailcatHealth(epoch) {
			return
		}
		select {
		case <-ticker.C:
		}
	}
}

// probeTailcatHealth checks if the Tailcat tunnel is still healthy.
// Returns false when Tailcat is no longer running (epoch changed or stopped),
// signalling the loop to stop. If unhealthy, triggers fallback to LAN.
func (h *NetworkHandler) probeTailcatHealth(epoch int64) bool {
	h.mu.RLock()
	if h.tunnelEpoch != epoch {
		h.mu.RUnlock()
		return false
	}
	// Check if Tailcat is still running via the manager
	if h.tailcat == nil {
		h.mu.RUnlock()
		return false
	}
	running, _, tcErr := h.tailcat.Snapshot()
	h.mu.RUnlock()

	if !running {
		slog.Info("network: Tailcat health check - tunnel stopped")
		return false
	}
	if tcErr != "" {
		slog.Warn("network: Tailcat health check - tunnel error", "error", tcErr)
	}

	// Probe local HTTP endpoint directly (NOT through the Tailcat tunnel).
	// This checks local server health but does NOT verify the Tailcat tunnel itself.
	// The tunnel could be down (DERP relay failure, key rotation, network partition)
	// while the local HTTP server is still healthy. This is a known limitation:
	// a more thorough check would require dialing the owner's Tailcat address
	// from a test client, which is not done here to avoid complexity.
	client := &http.Client{Timeout: tunnelHealthTimeout}
	localURL := fmt.Sprintf("http://127.0.0.1:%d", h.port)
	start := time.Now()
	resp, err := client.Get(localURL)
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
	h.status.TailcatHealthy = healthy
	h.status.TailcatStatusCode = statusCode
	h.status.TailcatPingMS = elapsed
	h.status.TailcatHealthAt = time.Now().Format("15:04:05")

	if !healthy {
		slog.Warn("network: Tailcat health check failed, triggering fallback to LAN", "error", err)
		// Trigger fallback to LAN
		h.fallbackToLANLocked()
		return false
	}
	// 27d-gap: Tailcat answered, so it becomes the mode a power cycle falls
	// back to when the preference cannot be established.
	if h.status.Mode == ModeTailcat {
		h.noteSuccessfulModeLocked(ModeTailcat)
	}
	slog.Debug("network: Tailcat health ok", "status", statusCode, "ping_ms", elapsed)
	return true
}

// startTailcat starts the embedded tunnel through the test hook when one is
// installed, so unit tests can drive the boot chain without a real WireGuard
// tunnel (which needs network access to fetch the DERP map).
func (h *NetworkHandler) startTailcat() error {
	if h.testStartTailcat != nil {
		return h.testStartTailcat()
	}
	return h.tailcat.Start()
}
