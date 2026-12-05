package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway1"
)

// Grupo upnp de NetworkHandler: UPnP (try/cleanup/retry + gateway helper), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - tryUPnP
//   - cleanupUPnP
//   - getLocalIPForGateway
//   - handleUPnPRetry

// tryUPnP attempts to create a UPnP/NAT-PMP port mapping for the given port.
// This is best-effort: failures are logged at debug level and do not block the
// calling flow. Returns nil on success or if UPnP is not available.
func (h *NetworkHandler) tryUPnP(port int, desc string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Discover UPnP Internet Gateway Devices
	clients, _, err := internetgateway1.NewWANIPConnection1ClientsCtx(ctx)
	if err != nil {
		slog.Debug("UPnP: no IGD devices found", "port", port, "error", err)
		return nil // not an error, just not available
	}
	if len(clients) == 0 {
		slog.Debug("UPnP: no WANIPConnection clients found", "port", port)
		return nil
	}

	// Get local IP for the mapping
	localIP := h.getLocalIPForGateway()
	if localIP == "" {
		slog.Debug("UPnP: could not determine local IP", "port", port)
		return nil
	}

	// Try each client until one succeeds
	for _, client := range clients {
		err := client.AddPortMappingCtx(ctx, "", uint16(port), "TCP", uint16(port), localIP, true, desc, 0)
		if err == nil {
			slog.Info("UPnP: port mapped automatically", "port", port, "desc", desc, "local_ip", localIP)
			return nil
		}
		slog.Debug("UPnP: AddPortMapping failed on client", "port", port, "error", err)
	}

	slog.Debug("UPnP: all clients failed to map port", "port", port)
	return nil // best-effort, don't propagate error
}

// cleanupUPnP attempts to delete a UPnP port mapping for the given port.
// Best-effort: failures are logged at debug level.
func (h *NetworkHandler) cleanupUPnP(port int) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	clients, _, err := internetgateway1.NewWANIPConnection1ClientsCtx(ctx)
	if err != nil || len(clients) == 0 {
		slog.Debug("UPnP cleanup: no IGD devices found", "port", port)
		return
	}

	for _, client := range clients {
		err := client.DeletePortMappingCtx(ctx, "", uint16(port), "TCP")
		if err == nil {
			slog.Info("UPnP: port mapping removed", "port", port)
			return
		}
		slog.Debug("UPnP cleanup: DeletePortMapping failed", "port", port, "error", err)
	}
}

// getLocalIPForGateway returns the local IP address to use for UPnP mappings.
// It prefers the LAN IP used for the server.
func (h *NetworkHandler) getLocalIPForGateway() string {
	h.mu.RLock()
	lanIP := h.status.LANIP
	h.mu.RUnlock()
	if lanIP != "" {
		return lanIP
	}
	return getLANIP()
}

// handleUPnPRetry handles POST /api/network/upnp-retry — retries UPnP mapping
// for the standard ports (7000 FRPS control, 80 FRPS vhost, 9091 App UI).
// Returns the status of each port mapping attempt.
func (h *NetworkHandler) handleUPnPRetry(w http.ResponseWriter, r *http.Request) {
	type portStatus struct {
		Port   int    `json:"port"`
		Desc   string `json:"desc"`
		Mapped bool   `json:"mapped"`
		Error  string `json:"error,omitempty"`
	}

	ports := []portStatus{
		{Port: 7000, Desc: "FRPS Control"},
		{Port: 80, Desc: "FRPS Vhost HTTP"},
		{Port: h.port, Desc: "App UI"},
	}

	for i := range ports {
		err := h.tryUPnP(ports[i].Port, ports[i].Desc)
		ports[i].Mapped = (err == nil)
		if err != nil {
			ports[i].Error = err.Error()
		}
	}

	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"ports": ports,
	})
}

// --- Embedded FRP relay (frps) ---
