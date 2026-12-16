package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"espejosync/internal/db"
)

// The hub no longer presents a separate delegation credential at handshake.
// The authority-signed invitation token is the only grant, and the handshake
// never carries hub_did / hub_url / hub_ip (D-11/D-14).


// The hub no longer presents a separate delegation credential at handshake.
// The authority-signed invitation token is the only grant, and the handshake
// never carries hub_did / hub_url / hub_ip (D-11/D-14).

type NetworkMode string

const (
	ModeLAN     NetworkMode = "lan"
	ModeTailcat NetworkMode = "tailcat" // embedded WireGuard tunnel (Tailcat)
)

// PreferredNetworkMode (27d-gap) is the owner's boot intent: which transport
// EspejoSync should bring itself back up on after a restart. Auto resumes the
// mode that was active when the server last ran; LAN and Tailcat are explicit.
type PreferredNetworkMode string

const (
	// PreferredAuto resumes whatever network_mode was persisted (the pre-27d
	// behaviour) and is the default for installs that never picked a mode.
	PreferredAuto PreferredNetworkMode = "auto"
	// PreferredLAN always boots in LAN mode.
	PreferredLAN PreferredNetworkMode = "lan"
	// PreferredTailcat always boots the embedded Tailcat tunnel, falling back
	// when it cannot be established.
	PreferredTailcat PreferredNetworkMode = "tailcat"
)

// Settings keys owned by 27d-gap. Both live in the generic settings table
// (key/value), the same place network_mode and lan_invite_host are persisted —
// there is no network_config table, so no schema migration is needed for them.
const (
	preferredModeSetting  = "network_preferred_mode"
	lastSuccessfulSetting = "network_last_successful_mode"
)

type NetworkStatus struct {
	Mode        NetworkMode `json:"mode"`
	LANIP       string      `json:"lan_ip"`
	ExternalURL string      `json:"external_url"`
	TLS         bool        `json:"tls"`

	// Tailcat (0.10.3): estado del túnel tailcat embebido.
	TailcatEnabled    bool   `json:"tailcat_enabled"`
	TailcatAddr       string `json:"tailcat_addr,omitempty"`
	TailcatError      string `json:"tailcat_error,omitempty"`
	TailcatHealthy    bool   `json:"tailcat_healthy,omitempty"`
	TailcatStatusCode int    `json:"tailcat_status_code,omitempty"`
	TailcatPingMS     int64  `json:"tailcat_ping_ms,omitempty"`
	TailcatHealthAt   string `json:"tailcat_health_at,omitempty"`

	// Unified health tracking (27c-gap): counts automatic fallbacks across all modes.
	FallbackCount int `json:"fallback_count"`
}

// UnifiedHealthStatus represents the unified health check response for
// /api/network/status — covers LAN and Tailcat modes.
type UnifiedHealthStatus struct {
	Mode           string                 `json:"mode"`            // "LAN" | "Tailcat" | "Relay"
	ActiveTransport string                `json:"active_transport"` // alias for client (22.5-L1)
	Healthy        bool                   `json:"healthy"`         // overall health
	LastCheck      string                 `json:"last_check"`      // RFC3339 timestamp
	FallbackCount  int                    `json:"fallback_count"`  // number of automatic fallbacks triggered
	// 27d-gap: the boot preference and the last mode whose health check passed.
	// Additive — every 27c field keeps its name and meaning, so the existing
	// indicator/poller keeps working unchanged.
	PreferredMode      string                 `json:"preferred_mode"`
	LastSuccessfulMode string                 `json:"last_successful_mode"`
	ServerMode         bool                   `json:"server_mode"`      // true when server_mode=1 (D-23-06)
	Details            map[string]interface{} `json:"details,omitempty"` // per-mode details

	// 23.17.1 (D-07/D-08/D-09): the backend owns the route truth. Topbar, menu
	// and modal all paint ActiveRoute.Label verbatim; the client never infers a
	// transport from an address. Additive — no existing field changed.
	ActiveRoute     RouteView   `json:"active_route"`
	AvailableRoutes []RouteView `json:"available_routes"`
	Addresses       AddressView `json:"addresses"`
}

// RouteView is one backend-owned route description. State and Healthy are both
// published (D-09/Open Question 3); Reason is a short Spanish sentence. The
// Tailcat loopback probe is labelled "comprobado localmente" — never presented
// as a verified remote tunnel (D-09/INV-12).
type RouteView struct {
	ID      string `json:"id"`             // "lan" | "tailcat" | "relay"
	State   string `json:"state"`          // "up" | "down"
	Healthy bool   `json:"healthy"`
	Label   string `json:"label"`          // canonical label shared by all three renders
	Reason  string `json:"reason"`         // short Spanish reason; never empty in practice
	Addr    string `json:"addr,omitempty"` // display-only, never a transport classifier
}

// AddressView carries strings for sharing contact links. They are display-only:
// no consumer may classify a transport from them (D-07/T-23.17.1-02).
type AddressView struct {
	LANIP       string `json:"lan_ip"`
	TailcatAddr string `json:"tailcat_addr"`
	ExternalURL string `json:"external_url"`
}

type FirewallStatus struct {
	RulesExist     bool   `json:"rules_exist"`
	IsElevated     bool   `json:"is_elevated"`
	CanManageRules bool   `json:"can_manage_rules"`
	NetworkProfile string `json:"network_profile,omitempty"`
	Message        string `json:"message,omitempty"`
}

type NetworkHandler struct {
	storage     string
	port        int
	mu          sync.RWMutex
	status      NetworkStatus
	database    *db.Database
	joinSecret  []byte            // HMAC secret for collaborator join tokens (same as gate secret)
	discovery   *DiscoveryManager // LAN peer discovery; nil in tests that don't exercise share
	syncClient  *SyncClient       // for auto-accept pull (D-23-01)
	tlsCertPath string
	tlsKeyPath  string
	tlsEnabled  bool

	// tailcat (0.10.3): embedded WireGuard tunnel exposing the HTTP port to
	// collaborators. Nil means tailcat is not available (no DB).
	tailcat *tailcatManager

	// testStartTailcat replaces the real tunnel start in tests (see
	// handleEnableTailcat).
	testStartTailcat func() error
	// testInstallCA short-circuits CA installation in tests.
	testInstallCA func(certPath string) error
	// testFirewallRuleState short-circuits firewall rule inspection in tests.
	testFirewallRuleState func() (firewallRuleState, bool)
	// testRulesExist short-circuits the rules-exist check in tests.
	testRulesExist func() bool
	// testIsElevated short-circuits elevation check in tests.
	testIsElevated func() bool
	// testAddFirewallRule short-circuits firewall rule add in tests.
	testAddFirewallRule func(name, proto, port, exePath string) error

	// contact retry throttle (live share/contact path)
	contactRetryMu sync.Mutex
	contactRetryAt map[int64]time.Time

	// testPullChanges short-circuits owner pull in tests.
	testPullChanges func(rp *db.RemoteProject, callerID int64) (int, error)
	// testDialContext short-circuits outbound share dial in tests.
	testDialContext func(ctx context.Context, network, addr string) (net.Conn, error)
}

const (
	tunnelHealthInterval = 20 * time.Second

	tunnelHealthTimeout  = 5 * time.Second

	// lanShareTimeout bounds both instance-to-instance hops of the LAN share
	// flow (share-request -> share-incoming, shares/accept -> join/accept).
	// http.DefaultClient has no timeout, so a firewalled peer used to hang the
	// browser's request forever and the UI looked like it had done nothing.
	// Increased to 60s for tailcat/tunnel scenarios where session setup can be slow.
	lanShareTimeout = 60 * time.Second
)

// lanShareClient is the only HTTP client the LAN share flow uses. Both hops are
// same-LAN and carry a small JSON body, so a short bound turns "the peer is
// unreachable" into an actionable error instead of an indefinite wait.
var lanShareClient = &http.Client{Timeout: lanShareTimeout}

// collaboratorIdentityName returns the human-readable identity of this
// instance to register as the collaborator's display_name when it accepts a
// share. Priority: the operator's configured display name (set during gate
// setup), then the instance name, then the OS hostname. The owner's member
// list shows this instead of a faceless "collab_<id>_<ts>" username.
func collaboratorIdentityName(d *db.Database) string {
	if d != nil {
		if opID, err := d.GetOperatorUserID(); err == nil {
			if u, err := d.GetUserByID(opID); err == nil && u.DisplayName.Valid && u.DisplayName.String != "" {
				return u.DisplayName.String
			}
		}
		if n := d.GetInstanceName(); n != "" && n != "operator" {
			return n
		}
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		return host
	}
	return ""
}

// shareFromName returns the human name this instance stamps as share
// from_name on outbound LAN/card invites (22.12-10, G-22.12-1-2): the
// operator's configured display name first, then the raw instance_name
// setting when it is human-shaped. A machine username ("operator",
// collab_N_N) or an empty/unset name yields "" — the peer stores an empty
// name and the neutral display fallback renders, instead of a machine
// string degrading into a short-DID render. Deliberately NOT the
// GetInstanceName hostname fallback: an OS hostname is not a configured
// human name, so it is omitted rather than sent.
func shareFromName(d *db.Database) string {
	if d == nil {
		return ""
	}
	if opID, err := d.GetOperatorUserID(); err == nil && opID > 0 {
		if u, err := d.GetUserByID(opID); err == nil && u != nil {
			if n := strings.TrimSpace(u.DisplayName.String); n != "" && !db.IsUsernameShaped(n) {
				return n
			}
		}
	}
	if raw, err := d.GetSetting("instance_name"); err == nil {
		if n := strings.TrimSpace(raw); n != "" && !db.IsUsernameShaped(n) {
			return n
		}
	}
	return ""
}

func NewNetworkHandler(storage string, port int, database *db.Database, joinSecret []byte, discovery *DiscoveryManager, syncClient *SyncClient) *NetworkHandler {
	lanIP := getLANIP()
	externalURL := ""
	// 0.10.3: the initial invite URL uses the effective host (override,
	// Tailscale overlay IP when present, else the physical LAN IP).
	if host := resolveInviteHostWithDB(database); host != "" {
		externalURL = fmt.Sprintf("http://%s:%d", host, port)
	}
	h := &NetworkHandler{
		status: NetworkStatus{
			Mode:        ModeLAN,
			LANIP:       lanIP,
			TLS:         false,
			ExternalURL: externalURL,
		},
		storage:    storage,
		port:       port,
		database:   database,
		joinSecret: joinSecret,
		discovery:  discovery,
		syncClient: syncClient,
	}
	h.tailcat = newTailcatManager(h)
	// Bring the server back up on the owner's preferred transport (27d-gap):
	// PreferredMode → LastSuccessfulMode → resume network_mode → LAN.
	if database != nil {
		go func() {
			if err := h.AutoEnablePreferredMode(); err != nil {
				slog.Warn("network: boot mode resolution degraded", "error", err)
			}
		}()
	}
	return h
}

func (h *NetworkHandler) netlog(msg string, args ...interface{}) {
	// Retired tunnel log sink removed with tunnel backend.
	_ = msg
	_ = args
}

// Stop stops the embedded tailcat tunnel. Idempotent.
func (h *NetworkHandler) Stop() {
	if h == nil {
		return
	}
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
}

func (h *NetworkHandler) Close() {
	if h == nil {
		return
	}
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
}

func (h *NetworkHandler) shareDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if h.testDialContext != nil {
		return h.testDialContext(ctx, network, addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

func (h *NetworkHandler) GetStatus() NetworkStatus {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.status
}

func (h *NetworkHandler) GetExternalURL() string {
	url, _ := h.GetInviteURL()
	return url
}

// GetInviteURL returns the URL a collaborator must reach this server through.
// In LAN/Tailcat modes the URL is the effective LAN URL (tailcat carry uses
// the separate tailcat addr fields).
func (h *NetworkHandler) GetInviteURL() (url string, ok bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch h.status.Mode {
	case ModeTailcat:
		// In Tailcat mode, the invite URL is the LAN URL (the Tailcat
		// address is not an HTTP URL). The readiness check only needs
		// inviteOK=true to pass; the actual reachability goes through
		// Tailcat. Returning the LAN URL keeps invite tokens valid.
		lanIP := h.status.LANIP
		if lanIP == "" {
			lanIP = getLANIP()
		}
		if lanIP != "" {
			return h.lanURL(lanIP, h.port), true
		}
		if h.status.ExternalURL != "" {
			return h.status.ExternalURL, true
		}
		return "", false
	case ModeLAN:
		// Explicit invite-host override wins over everything (0.10.3): the
		// owner pins a tailnet hostname/IP (p.ej. "maquina.tailnet.ts.net")
		// that no status poll can clobber.
		if h.database != nil {
			if v, err := h.database.GetSetting("lan_invite_host"); err == nil && v != "" {
				return h.lanURL(v, h.port), true
			}
		}
		if h.status.ExternalURL != "" {
			return h.status.ExternalURL, true
		}
		if h.status.LANIP != "" {
			return h.lanURL(h.status.LANIP, h.port), true
		}
		// Last resort before the physical LAN poll: if the status has not
		// been built yet but the machine is on a Tailscale overlay, mint the
		// tailnet URL instead of nothing.
		if v := getTailscaleIP(); v != "" {
			return h.lanURL(v, h.port), true
		}
	}
	return "", false
}

// propagateServerURLToRemoteProjects updates the server_url for all remote projects
// owned by this instance's operator when the effective server URL changes. When
// tailcatAddr is non-empty, tailcat_addr/tailcat_port are also persisted so
// clientFor's tunnel gate (tailcat_addr != "") is satisfied after a mode switch.
// clearSelfTailcatFromRemoteProjects repairs a client that had its own Tailcat
// address written into its collaborator remote projects by an older build: that
// made SyncClient dial localhost and get 401 from itself. A client never owns
// those rows, so a local address there is always stale.
func (h *NetworkHandler) clearSelfTailcatFromRemoteProjects(localAddr string) {
	if h.database == nil || localAddr == "" {
		return
	}
	projects, err := h.database.ListCollaboratorRemoteProjects()
	if err != nil {
		return
	}
	for _, rp := range projects {
		if rp.TailcatAddr != localAddr {
			continue
		}
		if err := h.database.UpdateRemoteProjectTailcat(int64(rp.ID), "", 0); err != nil {
			slog.Warn("network: failed to clear self Tailcat from remote project", "rp_id", rp.ID, "error", err)
		} else {
			slog.Info("network: cleared self Tailcat from remote project", "rp_id", rp.ID)
		}
	}
}

func (h *NetworkHandler) propagateServerURLToRemoteProjects(newURL string, tailcatAddr string, tailcatPort int) {
	if h.database == nil || newURL == "" {
		return
	}
	// Only a server owns bridge mirrors whose URL tracks this node. A client
	// (collaborator or owner laptop) must keep pointing at its peer; rewriting
	// its remote_projects.server_url here made it dial itself and receive 401.
	if !IsServerMode(h.database) {
		h.clearSelfTailcatFromRemoteProjects(tailcatAddr)
		return
	}
	operatorID, err := h.database.GetOperatorUserID()
	if err != nil || operatorID == 0 {
		return
	}
	// Skip propagation in test environments (database path contains "test" or "temp")
	if dbPath := h.database.Path(); dbPath != "" {
		lower := strings.ToLower(dbPath)
		if strings.Contains(lower, "test") || strings.Contains(lower, "temp") {
			slog.Debug("network: skipping server URL propagation in test environment")
			return
		}
	}
	if err := h.database.UpdateRemoteProjectServerURLByOwner(operatorID, newURL, tailcatAddr, tailcatPort); err != nil {
		slog.Warn("network: failed to propagate server URL to remote projects", "error", err, "url", newURL)
	} else {
		slog.Info("network: propagated server URL to remote projects", "url", newURL, "tailcat_addr", tailcatAddr)
	}
}

func (h *NetworkHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	slog.Debug("NetworkHandler.ServeHTTP", "method", r.Method, "path", r.URL.Path, "full", r.URL.String(), "remote", r.RemoteAddr)
	switch r.Method {
	case "GET":
		h.handleStatus(w, r)
	case "POST":
		action := r.URL.Query().Get("action")
		slog.Info("network: action", "action", action, "remote", r.RemoteAddr)
		switch action {
		case "lan":
			h.handleEnableLAN(w, r)
		case "tailcat_enable":
			h.handleEnableTailcat(w, r)
		case "stop":
			h.handleStop(w, r)
		case "firewall":
			h.handleFirewall(w, r)
		case "tls_enable":
			h.handleTLSToggle(w, r, true)
		case "tls_disable":
			h.handleTLSToggle(w, r, false)
		case "set_lan_invite_host":
			h.handleSetLanInviteHost(w, r)
		case "set_preferred_mode":
			h.handlePreferredMode(w, r)
		case "tailcat":
			h.handleTailcat(w, r)
		case "tailcat_stop":
			h.handleTailcatStop(w, r)
		case "set_server_mode":
			h.handleSetServerMode(w, r)
		case "":
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "missing action parameter",
				"hint":  "POST /api/network?action=lan|firewall|tls_enable|tls_disable|rotate_identity|stop|set_lan_invite_host|set_preferred_mode|tailcat|tailcat_stop|tailcat_enable|set_server_mode",
			})
		default:
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error":  "unknown action",
				"action": action,
				"hint":   "valid actions: lan, firewall, tls_enable, tls_disable, rotate_identity, stop, set_lan_invite_host, set_preferred_mode, tailcat, tailcat_stop, tailcat_enable, set_server_mode",
			})
		}
	default:
		writeNetworkJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"error": "method not allowed",
		})
	}
}

func (h *NetworkHandler) handleStatus(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.status.LANIP = getLANIP()
	// 0.10.3: in LAN mode the external/invite URL resolves the effective host
	// (override → Tailscale overlay IP → LAN IP). LANIP keeps the physical
	// interface address; nothing else in the status uses it as the invite URL.
	inviteHost := ""
	if h.status.Mode == ModeLAN && h.status.LANIP != "" {
		inviteHost = h.resolveInviteHost()
		if inviteHost != "" {
			h.status.ExternalURL = h.lanURL(inviteHost, h.port)
		}
	} else if h.status.Mode == ModeTailcat && h.status.TailcatAddr != "" {
		h.status.ExternalURL = h.status.TailcatAddr
	} else if h.status.ExternalURL == "" && h.status.LANIP != "" {
		h.status.ExternalURL = h.lanURL(h.status.LANIP, h.port)
	}

	lanInviteHost := ""
	if h.database != nil {
		if val, err := h.database.GetSetting("lan_invite_host"); err == nil {
			lanInviteHost = val
		}
	}

	response := map[string]interface{}{
		"mode":            h.status.Mode,
		"lan_ip":          h.status.LANIP,
		"external_url":    h.status.ExternalURL,
		"tls":             h.status.TLS,
		"invite_host":     inviteHost,
		"lan_invite_host": lanInviteHost,
	}
	if h.tailcat != nil {
		tcRunning, tcAddr, tcErr := h.tailcat.Snapshot()
		response["tailcat_enabled"] = tcRunning
		response["tailcat_addr"] = tcAddr
		response["tailcat_error"] = tcErr
		response["tailcat_healthy"] = h.status.TailcatHealthy
		response["tailcat_status_code"] = h.status.TailcatStatusCode
		response["tailcat_ping_ms"] = h.status.TailcatPingMS
		response["tailcat_health_at"] = h.status.TailcatHealthAt
	}
	writeNetworkJSON(w, http.StatusOK, response)
}

func (h *NetworkHandler) handleUnifiedStatus(w http.ResponseWriter, r *http.Request) {
	h.mu.RLock()
	mode := h.status.Mode
	lanIP := h.status.LANIP
	externalURL := h.status.ExternalURL
	tailcatHealthy := h.status.TailcatHealthy
	tailcatAddr := h.status.TailcatAddr
	fallbackCount := h.status.FallbackCount
	h.mu.RUnlock()

	// D-12/A6: read the live manager ONCE here, the same source /api/network
	// uses. The old h.status.TailcatEnabled cache disagreed with the live
	// Snapshot and produced the "LAN visible with Tailcat keys" toggle bug.
	tailcatEnabled := false
	if h.tailcat != nil {
		tcRunning, tcAddr, _ := h.tailcat.Snapshot()
		tailcatEnabled = tcRunning
		if tcAddr != "" {
			tailcatAddr = tcAddr
		}
	}

	var unifiedMode string
	var healthy bool
	details := make(map[string]interface{})
	activeRoute := RouteView{ID: "unknown", State: "down", Reason: "sin ruta disponible"}
	availableRoutes := []RouteView{}
	upOrDown := func(ok bool) string {
		if ok {
			return "up"
		}
		return "down"
	}

	switch mode {
	case ModeLAN:
		unifiedMode = "LAN"
		// LAN mode is healthy if we have a LAN IP
		healthy = lanIP != ""
		details["lan_ip"] = lanIP
		lanRoute := RouteView{
			ID: "lan", State: upOrDown(healthy), Healthy: healthy,
			Label: "Conectado (LAN)", Reason: "ruta local disponible", Addr: lanIP,
		}
		if !healthy {
			lanRoute.Label = "Solo LAN (sin IP)"
			lanRoute.Reason = "sin dirección LAN"
		}
		if tailcatEnabled {
			// The invite auto-start path brings the manager up without promoting
			// the cached mode. The live Snapshot is the route truth (INV-14):
			// publish Tailcat as active and keep LAN as an available route.
			// Loopback health is local evidence, never a verified remote tunnel.
			activeRoute = RouteView{
				ID: "tailcat", State: "up", Healthy: tailcatHealthy,
				Label: "Conectado (Tailcat)", Reason: "comprobado localmente", Addr: tailcatAddr,
			}
			availableRoutes = append(availableRoutes, lanRoute)
			details["tailcat_available"] = true
			details["tailcat_addr"] = tailcatAddr
			details["tailcat_healthy"] = tailcatHealthy
		} else {
			activeRoute = lanRoute
			availableRoutes = append(availableRoutes, activeRoute)
		}
	case ModeTailcat:
		unifiedMode = "Tailcat"
		healthy = tailcatEnabled && tailcatHealthy
		activeRoute = RouteView{
			ID: "tailcat", State: upOrDown(healthy), Healthy: healthy,
			Label: "Conectado (Tailcat)", Reason: "comprobado localmente", Addr: tailcatAddr,
		}
		if !healthy {
			activeRoute.Label = "Tailcat: Reconectando..."
		}
		availableRoutes = append(availableRoutes, activeRoute)
		if lanIP != "" {
			availableRoutes = append(availableRoutes, RouteView{
				ID: "lan", State: "up", Healthy: true,
				Label: "Conectado (LAN)", Reason: "ruta local disponible", Addr: lanIP,
			})
		}
		details["tailcat_addr"] = tailcatAddr
		details["tailcat_healthy"] = tailcatHealthy
		details["lan_ip"] = lanIP
	default:
		// Retired modes (e.g. persisted "internet") fall back to LAN view.
		unifiedMode = "LAN"
		healthy = lanIP != ""
		activeRoute = RouteView{ID: "lan", State: upOrDown(healthy), Healthy: healthy, Label: "Conectado (LAN)", Reason: "ruta local disponible", Addr: lanIP}
		availableRoutes = append(availableRoutes, activeRoute)
		details["lan_ip"] = lanIP
	}

	// tailcat_addr siempre presente en details (vacío si no hay) para que el
	// frontend pueda construir enlaces de contacto sin depender del modo.
	details["tailcat_addr"] = tailcatAddr

	lastCheck := time.Now().Format(time.RFC3339)

	// server_mode exposicion para el frontend (D-23-06/B6): permite aplicar
	// gating headless en la UI cuando el nodo está en modo servidor.
	// R1-rev (2026-10-30): la fuente es el setting persistido, leído por request.
	serverMode := IsServerMode(h.database)

	// LAN has no background probe loop (there is no external URL to poll), so
	// this handler is where LAN health is evaluated and therefore where LAN
	// success gets recorded for 27d-gap. noteSuccessfulModeLocked only writes
	// when the persisted value changes, so steady-state polling costs nothing.
	if unifiedMode == "LAN" && healthy {
		h.mu.Lock()
		h.noteSuccessfulModeLocked(ModeLAN)
		h.mu.Unlock()
	}

	resp := UnifiedHealthStatus{
		Mode:               unifiedMode,
		ActiveTransport:    unifiedMode, // alias for client clarity (22.5-L1)
		Healthy:            healthy,
		LastCheck:          lastCheck,
		FallbackCount:      fallbackCount,
		PreferredMode:      string(h.GetPreferredMode()),
		LastSuccessfulMode: h.GetLastSuccessfulMode(),
		ServerMode:         serverMode,
		Details:            details,
		ActiveRoute:        activeRoute,
		AvailableRoutes:    availableRoutes,
		Addresses: AddressView{
			LANIP:       lanIP,
			TailcatAddr: tailcatAddr,
			ExternalURL: externalURL,
		},
	}
	writeNetworkJSON(w, http.StatusOK, resp)
}

func (h *NetworkHandler) handleSetServerMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "invalid request"})
		return
	}
	val := "0"
	if req.Enabled {
		val = "1"
	}
	if err := h.database.SetSetting("server_mode", val); err != nil {
		writeNetworkJSON(w, http.StatusInternalServerError, map[string]interface{}{"error": err.Error()})
		return
	}
	// R1-rev (2026-10-30): persist + no restart needed — the persisted
	// setting IS the runtime gate (readers read the DB per request).
	msg := "modo servidor desactivado"
	if req.Enabled {
		msg = "modo servidor activado"
	}
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{"message": msg, "server_mode": val})
}

// lanURL returns the scheme-correct LAN URL for ip:port. It respects the
// effective TLS state so invite links are always https:// when the listener
// serves HTTPS, even after handleStatus rebuilds ExternalURL on a poll
// (CR-01). Callers must hold h.mu.
func (h *NetworkHandler) lanURL(ip string, port int) string {
	scheme := "http"
	if h.tlsEnabled {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s:%d", scheme, ip, port)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

func (h *NetworkHandler) handleStop(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
	lanIP := getLANIP()
	h.status = NetworkStatus{
		Mode:  ModeLAN,
		LANIP: lanIP,
		TLS:   h.tlsEnabled,
	}
	// Back to LAN: rebuild the invite URL with the effective host.
	if host := h.resolveInviteHost(); host != "" {
		h.status.ExternalURL = h.lanURL(host, h.port)
	}
	if h.database != nil {
		h.database.SetSetting("network_mode", "lan")
	}
	slog.Info("network: stopped, back to LAN mode", "ip", lanIP)
	// Propagate fallback LAN URL to remote projects
	if h.status.ExternalURL != "" {
		h.propagateServerURLToRemoteProjects(h.status.ExternalURL, "", 0)
	}
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// --- Firewall handling ---

// firewallRuleState is the exe+port binding of the existing EspejoSync
// firewall rule, as observed for the current-rule check (24.15-10,
// G-24.15-4A): a same-named rule bound to another exe or port does not cover
// the running binary, so existence alone is not a match.
type firewallRuleState struct {
	Program   string
	LocalPort string
}

// firewallRuleStateMatches reports whether an observed rule binding covers
// the currently running exe and port. An empty or relative program never
// matches an absolute executable path, so it counts as a mismatch.
func firewallRuleStateMatches(state firewallRuleState, exePath, port string) bool {
	program := strings.Trim(strings.TrimSpace(state.Program), `"`)
	if program == "" || exePath == "" {
		return false
	}
	return strings.EqualFold(program, exePath) && strings.TrimSpace(state.LocalPort) == port
}

// firewallRuleMatchesExePort parses `netsh show rule name=EspejoSync verbose`
// output and reports whether any Program/LocalPort pair equals the running
// exe and port. Lines are matched on their netsh keys, case-insensitively.
func firewallRuleMatchesExePort(output, exePath, port string) bool {
	var program string
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "program:"):
			program = strings.TrimSpace(trimmed[len("program:"):])
		case strings.HasPrefix(lower, "localport:"):
			localPort := strings.TrimSpace(trimmed[len("localport:"):])
			if firewallRuleStateMatches(firewallRuleState{Program: program, LocalPort: localPort}, exePath, port) {
				return true
			}
			program = ""
		}
	}
	return false
}

func (h *NetworkHandler) checkFirewallRulesExist() bool {
	if h.testFirewallRuleState != nil {
		state, exists := h.testFirewallRuleState()
		if !exists {
			return false
		}
		exePath, err := os.Executable()
		if err != nil {
			return false
		}
		return firewallRuleStateMatches(state, exePath, fmt.Sprintf("%d", h.port))
	}
	if runtime.GOOS != "windows" {
		return true
	}
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
		fmt.Sprintf("name=%s", "EspejoSync"),
		"verbose")
	hideCmdWindow(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return firewallRuleMatchesExePort(string(output), exePath, fmt.Sprintf("%d", h.port))
}

func filepathBase(path string) string {
	if idx := strings.LastIndexAny(path, "\\/"); idx >= 0 {
		return path[idx+1:]
	}
	return path
}

func writeNetworkJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// isElevated returns true if the process is running with admin rights on Windows.
// On non-Windows it returns true since there's no equivalent requirement.
func isElevated() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	cmd := exec.Command("net", "session")
	hideCmdWindow(cmd)
	err := cmd.Run()
	return err == nil
}

func getLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := iface.Name
		lower := strings.ToLower(name)
		if strings.Contains(lower, "v ethernet") || strings.Contains(lower, "vethernet") ||
			strings.Contains(lower, "virtual") || strings.Contains(lower, "docker") ||
			strings.Contains(lower, "hyper-v") || strings.Contains(lower, "vmware") ||
			strings.Contains(lower, "vbox") || strings.Contains(lower, "bluetooth") ||
			strings.HasPrefix(lower, "lo") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				ip := ipNet.IP.String()
				if len(ip) >= 8 && ip[:8] == "169.254." {
					continue
				}
				return ip
			}
		}
	}
	return ""
}

// getTailscaleIP returns the first IPv4 of the Tailscale overlay when the
// machine is on a tailnet: an interface whose name contains "tailscale"
// (Windows "Tailscale", Linux/macOS "tailscale0") or whose address falls in
// 100.64.0.0/10 (the shared-address space Tailscale uses). Returns "" when no
// overlay is present. getLANIP() is deliberately left untouched: discovery,
// multicast and UPnP keep using the physical interface.
func getTailscaleIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ipStr := ipNet.IP.String()
			if len(ipStr) >= 8 && ipStr[:8] == "169.254." {
				continue
			}
			if strings.Contains(strings.ToLower(iface.Name), "tailscale") || isTailscaleCGNAT(ipNet.IP) {
				return ipStr
			}
		}
	}
	return ""
}

// isTailscaleCGNAT reports whether ip is inside 100.64.0.0/10, the
// CGNAT shared-address space Tailscale assigns as overlay IPs.
func isTailscaleCGNAT(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	mask := net.CIDRMask(10, 32)
	base := net.ParseIP("100.64.0.0").To4()
	for i := 0; i < 4; i++ {
		if ip4[i]&mask[i] != base[i]&mask[i] {
			return false
		}
	}
	return true
}

// resolveInviteHostWithDB resolves the host collaborators must use to reach
// this server in LAN mode (0.10.3). Precedence: persisted override
// (lan_invite_host), then a Tailscale overlay IP when on a tailnet, then the
// physical LAN IP.
func resolveInviteHostWithDB(d *db.Database) string {
	if d != nil {
		if v, err := d.GetSetting("lan_invite_host"); err == nil && v != "" {
			return v
		}
	}
	if v := getTailscaleIP(); v != "" {
		return v
	}
	return getLANIP()
}

// resolveInviteHost is the NetworkHandler variant of resolveInviteHostWithDB.
func (h *NetworkHandler) resolveInviteHost() string {
	return resolveInviteHostWithDB(h.database)
}

// inviteHostRe matches ASCII hostnames and hostname-ish identifiers used by
// overwlay tools (MagicDNS "maquina.tailnet.ts.net", Windows machine names
// with underscores). IP addresses are validated separately by net.ParseIP.
var inviteHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,251}[A-Za-z0-9])?$`)

// evaluateHostnameExpiry evaluates whether a tunnel hostname is expiring (≤120 days)
// or expired, given the current time and the stored expiry date string.
// Returns (expiring, expired). Empty expiry string → (false, false).
func evaluateHostnameExpiry(now time.Time, expiresAtStr string) (expiring bool, expired bool) {
	if expiresAtStr == "" {
		return false, false
	}
	expiresAt, err := time.Parse(time.RFC3339, expiresAtStr)
	if err != nil {
		// If parsing fails, treat as no expiry (fail-safe)
		return false, false
	}
	if !now.Before(expiresAt) {
		// now >= expiresAt → expired (includes exact equality)
		return false, true
	}
	// expiring: now >= expiresAt - 120 days
	warningThreshold := expiresAt.AddDate(0, 0, -120)
	if !now.Before(warningThreshold) {
		// now >= warningThreshold → expiring
		return true, false
	}
	return false, false
}
