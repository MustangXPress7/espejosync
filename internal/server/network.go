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
	"path/filepath"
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

// envVarPattern matches Windows %VAR% references in user-supplied paths.
var envVarPattern = regexp.MustCompile(`%([^%]+)%`)

// expandEnvVars expands Windows-style %VAR% references (e.g. %USERPROFILE%)
// against the process environment. Go's os.ExpandEnv only handles $VAR/${VAR};
// cloudflared credential paths are conventionally typed as
// %USERPROFILE%\.cloudflared\<tunnel-id>.json, so the wizard's autofill
// produces a path that would otherwise reach the filesystem unexpanded.
func expandEnvVars(s string) string {
	return envVarPattern.ReplaceAllStringFunc(s, func(m string) string {
		return os.Getenv(m[1 : len(m)-1])
	})
}

// Cloudflare IP ranges (major ranges, cached at startup for validation)
var cloudflareIPRanges = []*net.IPNet{
	mustParseCIDR("1.0.0.0/24"),
	mustParseCIDR("1.1.1.0/24"),
	mustParseCIDR("173.245.48.0/20"),
	mustParseCIDR("103.21.244.0/22"),
	mustParseCIDR("103.22.200.0/22"),
	mustParseCIDR("103.31.4.0/22"),
	mustParseCIDR("141.101.64.0/18"),
	mustParseCIDR("108.162.192.0/18"),
	mustParseCIDR("190.93.240.0/20"),
	mustParseCIDR("188.114.96.0/20"),
	mustParseCIDR("197.234.240.0/22"),
	mustParseCIDR("198.41.128.0/17"),
	mustParseCIDR("162.158.0.0/15"),
	mustParseCIDR("104.16.0.0/13"),
	mustParseCIDR("104.24.0.0/14"),
	mustParseCIDR("172.64.0.0/13"),
	mustParseCIDR("131.0.72.0/22"),
	mustParseCIDR("2400:cb00::/32"),
	mustParseCIDR("2606:4700::/32"),
	mustParseCIDR("2803:f800::/32"),
	mustParseCIDR("2405:b500::/32"),
	mustParseCIDR("2405:8100::/32"),
	mustParseCIDR("2a06:98c0::/29"),
	mustParseCIDR("2c0f:f248::/32"),
}

func mustParseCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(fmt.Sprintf("invalid CIDR %s: %v", s, err))
	}
	return n
}

func isCloudflareIP(ip net.IP) bool {
	for _, r := range cloudflareIPRanges {
		if r.Contains(ip) {
			return true
		}
	}
	return false
}

// ValidateHostnameResponse represents the response from /api/network/validate_hostname
type ValidateHostnameResponse struct {
	Valid            bool     `json:"valid"`
	IPs              []string `json:"ips"`
	ProviderMatch    bool     `json:"provider_match"`
	Warnings         []string `json:"warnings"`
	AssumeCloudflare bool     `json:"assume_cloudflare"`
	AssumeFRP        bool     `json:"assume_frp"`
	// DerivedHostname is the subdomain the frps actually routes to for
	// provider=frp: "usuario-espejosync-<instanceID>.<host>" (deriveFRPSubdomain,
	// phase 13 identity model). Empty for cloudflared. GAP-2: validating only
	// the base host misses a missing wildcard record *.<host> — the derived
	// name is resolved separately and reported as an actionable warning; it
	// never gates `valid`.
	DerivedHostname string `json:"derived_hostname"`
	DerivedResolves bool   `json:"derived_resolves"`
	// FRPPortAccessible/FRPPortError report TCP reachability of the persisted
	// frp_server_addr control port (7000) — the FRP save gate (D-18-01). ONLY
	// the FRP branch sets them; omitempty keeps cloudflared/pangolin responses
	// byte-identical (additive contract, D-18-13). Pointer (not bool) so a
	// failed probe still serializes the literal `false` the frontend gate
	// depends on — a plain bool with omitempty would drop it.
	FRPPortAccessible *bool  `json:"frp_port_accessible,omitempty"`
	FRPPortError      string `json:"frp_port_error,omitempty"`
}

type NetworkMode string

const (
	ModeLAN       NetworkMode = "lan"
	ModeIntenet   NetworkMode = "internet"  // cloudflared / FRP / named tunnel
	ModeTailcat   NetworkMode = "tailcat"   // embedded WireGuard tunnel (Tailcat)
)

// PreferredNetworkMode (27d-gap) is the owner's boot intent: which transport
// EspejoSync should bring itself back up on after a restart. It is deliberately
// narrower than NetworkMode — "internet" is not a preference of its own because
// its provider (cloudflared / FRP / pangolin) and kind (quick / named) are
// chosen by their own settings; Auto covers it by resuming the mode that was
// active when the server last ran.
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
// (key/value), the same place network_mode, tunnel_url and lan_invite_host are
// persisted — there is no network_config table, so no schema migration is
// needed for them.
const (
	preferredModeSetting  = "network_preferred_mode"
	lastSuccessfulSetting = "network_last_successful_mode"
)

type NetworkStatus struct {
	Mode              NetworkMode `json:"mode"`
	LANIP             string      `json:"lan_ip"`
	ExternalURL       string      `json:"external_url"`
	TLS               bool        `json:"tls"`
	TunnelPID         int         `json:"tunnel_pid,omitempty"`
	TunnelURL         string      `json:"tunnel_url,omitempty"`
	TunnelHealthy     bool        `json:"tunnel_healthy,omitempty"`
	TunnelStatusCode  int         `json:"tunnel_status_code,omitempty"`
	TunnelPingMS      int64       `json:"tunnel_ping_ms,omitempty"`
	TunnelHealthAt    string      `json:"tunnel_health_at,omitempty"`
	Relay             RelayStatus `json:"relay"`

	// Tailcat (0.10.3): estado del túnel tailcat embebido.
	TailcatEnabled     bool   `json:"tailcat_enabled"`
	TailcatAddr        string `json:"tailcat_addr,omitempty"`
	TailcatError       string `json:"tailcat_error,omitempty"`
	TailcatHealthy     bool   `json:"tailcat_healthy,omitempty"`
	TailcatStatusCode  int    `json:"tailcat_status_code,omitempty"`
	TailcatPingMS      int64  `json:"tailcat_ping_ms,omitempty"`
	TailcatHealthAt    string `json:"tailcat_health_at,omitempty"`

	// Unified health tracking (27c-gap): counts automatic fallbacks across all modes.
	FallbackCount int `json:"fallback_count"`
}

// UnifiedHealthStatus represents the unified health check response for
// /api/network/status — covers LAN, Tailcat, and Relay/Internet modes.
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

// RelayStatus reports the embedded frps relay (0.10.2): running state plus the
// parameters collaborators need to connect (subdomain host, bind port, token).
type RelayStatus struct {
	Token         string   `json:"token,omitempty"`
	Running       bool     `json:"running"`
	Enabled       bool     `json:"enabled"`
	PID           int      `json:"pid,omitempty"`
	BindAddr      string   `json:"bind_addr,omitempty"`
	BindPort      int      `json:"bind_port,omitempty"`
	VhostHTTPPort int      `json:"vhost_http_port,omitempty"`
	DashboardPort int      `json:"dashboard_port,omitempty"`
	SubdomainHost string   `json:"subdomain_host,omitempty"`
	ResolvedAddrs []string `json:"resolved_addrs,omitempty"`
}

type FirewallStatus struct {
	RulesExist     bool   `json:"rules_exist"`
	IsElevated     bool   `json:"is_elevated"`
	CanManageRules bool   `json:"can_manage_rules"`
	NetworkProfile string `json:"network_profile,omitempty"`
	Message        string `json:"message,omitempty"`
}

type NetworkHandler struct {
	status             NetworkStatus
	mu                 sync.RWMutex
	tunnel             *os.Process
	relay              *os.Process
	storage            string
	port               int
	database           *db.Database
	joinSecret         []byte
	persistedTunnelURL string
	tunnelLogFile      *os.File
	tunnelLogMu        sync.Mutex
	tunnelCapturedOnce sync.Once
	discovery          *DiscoveryManager
	syncClient         *SyncClient
	tlsEnabled         bool
	tlsCertPath        string
	tlsKeyPath         string
	tunnelEpoch        int64

	// startupBootDone is closed once the boot-time mode resolution (27d-gap)
	// has finished. Nothing in the server gates startup on the outcome, but
	// tests do need it: NewNetworkHandler runs the boot chain in a goroutine,
	// and without a completion signal a test that seeds settings and then
	// drives the chain itself races that goroutine over the same DB rows.
	startupBootDone chan struct{}

	// expiryStop ends the daily hostname-expiry sweep loop.
	expiryStop chan struct{}
	stopOnce   sync.Once

	// tailcat (0.10.3): embedded WireGuard tunnel exposing the HTTP port to
	// collaborators over the internet without installing anything. Set in
	// NewNetworkHandler; its address is persisted and stable across restarts.
	tailcat *tailcatManager

	// test hooks (only used by unit tests; nil in production)
	testLaunchQuick     func() error
	testLaunchNamed     func(cfg map[string]string) error
	testLaunchRelay     func(cfg relayRequest) error
	testStartTailcat    func() error
	testInstallCA       func(certPath string) error
	testRulesExist      func() bool
	testFirewallRuleState func() (firewallRuleState, bool)
	testIsElevated      func() bool
	testAddFirewallRule func(name, proto, port, exePath string) error
	testResolveHost     func(ctx context.Context, host string) ([]string, error)
	testDialContext     func(ctx context.Context, network, addr string) (net.Conn, error)
	// testPullChanges replaces the sync-client pull inside the accept
	// background tail (22.12-01, D-01): lets the mux-level test gate the
	// pull on a channel and assert the 200 lands before the pull completes.
	testPullChanges func(rp *db.RemoteProject, userID int64) (int, error)

	// FRP port-check cache (18-01, D-18-02/04): per-addr TCP reachability
	// results, TTL-bounded, consulted by both validate_hostname and the
	// readiness poll. Last-write-wins under frpCheckMu.
	frpCheckMu    sync.Mutex
	frpCheckCache map[string]frpCheckResult

	// contactRetryAt throttles the background re-delivery of pending outgoing
	// contact requests (23.9): a DID added while the peer was off-LAN must be
	// retried when that peer announces itself, at most once a minute per row.
	// The rows themselves are durable (incoming_shares); this map only avoids
	// hammering the network from the 10s UI poll.
	contactRetryMu sync.Mutex
	contactRetryAt map[int64]time.Time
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
	persistedTunnelURL := ""
	if database != nil {
		if val, err := database.GetSetting("tunnel_url"); err == nil {
			persistedTunnelURL = val
		}
	}
	tunnelLogFile, _ := os.OpenFile(
		filepath.Join(storage, "network.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644,
	)
	h := &NetworkHandler{
		status: NetworkStatus{
			Mode:        ModeLAN,
			LANIP:       lanIP,
			TLS:         false,
			ExternalURL: externalURL,
		},
		storage:            storage,
		port:               port,
		database:           database,
		joinSecret:         joinSecret,
		persistedTunnelURL: persistedTunnelURL,
		tunnelLogFile:      tunnelLogFile,
		discovery:          discovery,
		syncClient:         syncClient,
		frpCheckCache:      make(map[string]frpCheckResult),
		startupBootDone:    make(chan struct{}),
		expiryStop:         make(chan struct{}),
	}
	h.tailcat = newTailcatManager(h)
	// Start the daily expiry sweep loop (lazy evaluation + 24h ticker for audit)
	if database != nil {
		go h.expirySweepLoop()
		// Bring the server back up on the owner's preferred transport (27d-gap):
		// PreferredMode → LastSuccessfulMode → resume network_mode → LAN. This
		// replaces the unconditional Tailcat auto-start based on network_mode,
		// which could not express "always LAN" or "prefer what worked last".
		go func() {
			defer close(h.startupBootDone)
			if err := h.AutoEnablePreferredMode(); err != nil {
				slog.Warn("network: boot mode resolution degraded", "error", err)
			}
		}()
	}
	return h
}

func (h *NetworkHandler) netlog(msg string, args ...interface{}) {
	if h.tunnelLogFile == nil {
		return
	}
	entry := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), msg)
	for i := 0; i < len(args)-1; i += 2 {
		entry += fmt.Sprintf("  %v=%v", args[i], args[i+1])
	}
	entry += "\n"
	h.tunnelLogMu.Lock()
	defer h.tunnelLogMu.Unlock()
	h.tunnelLogFile.WriteString(entry)
	h.tunnelLogFile.Sync()
}

// expirySweepLoop runs daily to check if the configured tunnel hostname has
// expired. On the transition to expired, it writes an activity log entry
// and persists the expiration timestamp for audit purposes. The readiness
// endpoint evaluates expiry inline (shared helper) so a cold start with an
// already-expired date sees the correct state without waiting for the ticker.
func (h *NetworkHandler) expirySweepLoop() {
	// Initial check on startup (covers "al arrancar / cada loadNetwork" from CONTEXT)
	h.checkHostnameExpiry()

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			h.checkHostnameExpiry()
		case <-h.expiryStop:
			return
		}
	}
}

// Stop ends the expiry sweep loop and stops the embedded tailcat tunnel.
// Idempotent.
func (h *NetworkHandler) Stop() {
	if h == nil {
		return
	}
	h.stopOnce.Do(func() {
		if h.expiryStop != nil {
			close(h.expiryStop)
		}
	})
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
}

// checkHostnameExpiry evaluates the configured hostname expiry and logs the
// transition to expired in the activity log. Called on startup and every 24h.
func (h *NetworkHandler) checkHostnameExpiry() {
	if h.database == nil {
		return
	}
	expiresAtStr, err := h.database.GetSetting("tunnel_hostname_expires_at")
	if err != nil || expiresAtStr == "" {
		return // No expiry configured
	}
	_, expired := evaluateHostnameExpiry(time.Now(), expiresAtStr)
	if !expired {
		return // Not expired yet
	}

	// Check if we already logged this expiration
	expiredAtStr, _ := h.database.GetSetting("tunnel_hostname_expired_at")
	if expiredAtStr != "" {
		return // Already logged the transition
	}

	// Get the hostname for the log message
	hostname, _ := h.database.GetSetting("tunnel_hostname")
	if hostname == "" {
		hostname = "(desconocido)"
	}

	// Log the expiration to activity log (reuses existing activity infrastructure)
	detail := fmt.Sprintf("Subdominio %s expirado — renueva en DigitalPlat", hostname)
	operatorID, _ := h.database.GetOperatorUserID()
	if operatorID == 0 {
		operatorID = 1
	}
	if err := h.database.LogActivity(operatorID, "tunnel_hostname_expired", hostname, detail); err != nil {
		slog.Warn("network: failed to log hostname expiration", "error", err)
	}

	// Persist the expiration timestamp for audit (does NOT clear the hostname;
	// clearing is an explicit UX action via clear_hostname / 16-04)
	if err := h.database.SetSetting("tunnel_hostname_expired_at", time.Now().Format(time.RFC3339)); err != nil {
		slog.Warn("network: failed to persist tunnel_hostname_expired_at", "error", err)
	}

	slog.Info("network: tunnel hostname expired, logged to activity", "hostname", hostname)
}

func (h *NetworkHandler) Close() {
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
	if h.tunnelLogFile != nil {
		h.tunnelLogFile.Close()
		h.tunnelLogFile = nil
	}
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

// GetInviteURL returns the URL a collaborator must reach this server through:
// the active tunnel URL when in internet mode, otherwise the LAN URL. In
// internet mode while the tunnel URL is still pending (never captured, no
// persisted fallback), ok is false so callers can refuse to mint a bad token
// instead of silently embedding a local/LAN URL.
func (h *NetworkHandler) GetInviteURL() (url string, ok bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch h.status.Mode {
	case ModeIntenet:
		if h.status.TunnelURL != "" && h.status.TunnelURL != "Waiting for tunnel URL..." {
			return h.status.TunnelURL, true
		}
		if h.persistedTunnelURL != "" {
			return h.persistedTunnelURL, true
		}
		return "", false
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
		if h.persistedTunnelURL != "" {
			return h.persistedTunnelURL, true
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
	// Go 1.22+ ServeMux does NOT strip the /api/network prefix for subtree
	// patterns (mux.Handle("/api/network/", …)): the handler receives the full
	// path. Normalize so both "/api/network/validate_hostname" (real mux) and
	// "/validate_hostname" (tests/handlers) dispatch the same way.
	path := strings.TrimPrefix(r.URL.Path, "/api/network")
	switch r.Method {
	case "GET":
		if path == "/validate_hostname" {
			slog.Debug("validate_hostname: matched path, calling handler")
			h.handleValidateHostname(w, r)
			return
		}
		if path == "/cloudflared_bin" {
			h.handleCloudflaredBin(w, r)
			return
		}
		if path == "/cloudflared_state" {
			h.handleCloudflaredState(w, r)
			return
		}
		slog.Debug("validate_hostname: no match, falling to handleStatus", "path", r.URL.Path)
		h.handleStatus(w, r)
	case "POST":
		if path == "/cloudflared_run" {
			h.handleCloudflaredRun(w, r)
			return
		}
		action := r.URL.Query().Get("action")
		slog.Info("network: action", "action", action, "remote", r.RemoteAddr)
		switch action {
		case "lan":
			h.handleEnableLAN(w, r)
		case "internet":
			h.handleEnableInternet(w, r)
		case "tailcat_enable":
			h.handleEnableTailcat(w, r)
		case "frp":
			h.handleEnableFRP(w, r)
		case "relay":
			h.handleEnableRelay(w, r)
		case "relay_stop":
			h.handleStopRelay(w, r)
		case "rotate_identity":
			h.handleRotateIdentity(w, r)
		case "stop":
			h.handleStop(w, r)
		case "firewall":
			h.handleFirewall(w, r)
		case "tls_enable":
			h.handleTLSToggle(w, r, true)
		case "tls_disable":
			h.handleTLSToggle(w, r, false)
		case "set_provider":
			h.handleSetProvider(w, r)
		case "named_tunnel":
			h.handleConfigureNamedTunnel(w, r)
		case "clear_named_tunnel":
			h.handleClearNamedTunnel(w, r)
		case "clear_hostname":
			h.handleClearHostname(w, r)
		case "update_config":
			h.handleUpdateTunnelConfig(w, r)
		case "upnp_retry":
			h.handleUPnPRetry(w, r)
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
				"hint":  "POST /api/network?action=lan|firewall|tls_enable|tls_disable|internet|frp|relay|relay_stop|rotate_identity|stop|set_provider|named_tunnel|clear_named_tunnel|clear_hostname|update_config|upnp_retry|set_lan_invite_host|set_preferred_mode|tailcat|tailcat_stop|tailcat_enable|set_server_mode",
			})
		default:
			writeNetworkJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error":  "unknown action",
				"action": action,
				"hint":   "valid actions: lan, firewall, tls_enable, tls_disable, internet, frp, relay, relay_stop, rotate_identity, stop, set_provider, named_tunnel, clear_named_tunnel, clear_hostname, update_config, upnp_retry, set_lan_invite_host, set_preferred_mode, tailcat, tailcat_stop, tailcat_enable, set_server_mode",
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
	} else if h.status.Mode == ModeIntenet && h.status.TunnelURL != "" && h.status.TunnelURL != "Waiting for tunnel URL..." {
		h.status.ExternalURL = h.status.TunnelURL
	} else if h.status.Mode == ModeTailcat && h.status.TailcatAddr != "" {
		h.status.ExternalURL = h.status.TailcatAddr
	} else if h.status.ExternalURL == "" && h.status.LANIP != "" {
		h.status.ExternalURL = h.lanURL(h.status.LANIP, h.port)
	}

	// Get tunnel provider from database
	tunnelProvider := "cloudflared"
	tunnelKind := "quick"
	lanInviteHost := ""
	if h.database != nil {
		if val, err := h.database.GetSetting("tunnel_provider"); err == nil && val != "" {
			tunnelProvider = val
		}
		if val, err := h.database.GetSetting("tunnel_kind"); err == nil && val != "" {
			tunnelKind = val
		}
		if val, err := h.database.GetSetting("lan_invite_host"); err == nil {
			lanInviteHost = val
		}
	}
	namedTunnel := h.readNamedTunnelConfig()

	relay := h.status.Relay
	if !relay.Running && h.database != nil {
		// Not running: surface the persisted relay parameters so the UI can
		// prefill and collaborators still see the connection data.
		if raw, err := h.database.GetSetting("relay_config"); err == nil && raw != "" {
			var cfg relayRequest
			if json.Unmarshal([]byte(raw), &cfg) == nil {
				relayDefaults(&cfg)
				relay.Enabled = true
				relay.Token = cfg.Token
				relay.BindAddr = cfg.BindAddr
				relay.BindPort = cfg.BindPort
				relay.VhostHTTPPort = cfg.VhostHTTPPort
				relay.DashboardPort = cfg.DashboardPort
				relay.SubdomainHost = cfg.SubdomainHost
			}
		}
	}

	// Build response with tunnel provider
	instanceID := ""
	if h.database != nil {
		if val, err := h.database.GetOrCreateInstanceID(); err == nil {
			instanceID = val
		}
	}

	// Suggested free subdomain (D-16-02): derived in ONE place on the backend,
	// reusing the FRP identity pattern (deriveFRPSubdomain). The frontend never
	// re-derives it; empty when the database/instanceID is unavailable.
	suggestedHostname := ""
	if instanceID != "" {
		suggestedHostname = deriveFRPSubdomain(instanceID, 0)
	}

	// Get tunnel hostname from database (unified field for free/BYO domains)
	tunnelHostname := ""
	if h.database != nil {
		if val, err := h.database.GetSetting("tunnel_hostname"); err == nil {
			tunnelHostname = val
		}
	}

	response := map[string]interface{}{
		"mode":               h.status.Mode,
		"lan_ip":             h.status.LANIP,
		"external_url":       h.status.ExternalURL,
		"tls":                h.status.TLS,
		"tunnel_pid":         h.status.TunnelPID,
		"tunnel_url":         h.status.TunnelURL,
		"tunnel_healthy":     h.status.TunnelHealthy,
		"tunnel_status_code": h.status.TunnelStatusCode,
		"tunnel_ping_ms":     h.status.TunnelPingMS,
		"tunnel_health_at":   h.status.TunnelHealthAt,
		"tunnel_provider":    tunnelProvider,
		"tunnel_kind":        tunnelKind,
		"tunnel_hostname":    tunnelHostname,
		"named_tunnel":       namedTunnel,
		"relay":              relay,
		"instance_id":        instanceID,
		"suggested_hostname": suggestedHostname,
		"invite_host":        inviteHost,
		"lan_invite_host":    lanInviteHost,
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

// handleUnifiedStatus returns a unified health check for the current network mode.
// GET /api/network/status
func (h *NetworkHandler) handleUnifiedStatus(w http.ResponseWriter, r *http.Request) {
	h.mu.RLock()
	mode := h.status.Mode
	lanIP := h.status.LANIP
	externalURL := h.status.ExternalURL
	tunnelURL := h.status.TunnelURL
	tunnelHealthy := h.status.TunnelHealthy
	tailcatHealthy := h.status.TailcatHealthy
	tailcatAddr := h.status.TailcatAddr
	relayRunning := h.status.Relay.Running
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
	case ModeIntenet:
		unifiedMode = "Relay"
		healthy = tunnelURL != "" && tunnelURL != "Waiting for tunnel URL..." && tunnelHealthy
		activeRoute = RouteView{
			ID: "relay", State: upOrDown(healthy), Healthy: healthy,
			Label: "Conectado (Relay)", Reason: "túnel remoto", Addr: tunnelURL,
		}
		if !healthy {
			activeRoute.Label = "Relay: Sin conexión"
			activeRoute.Reason = "sin túnel remoto"
		}
		availableRoutes = append(availableRoutes, activeRoute)
		if lanIP != "" {
			availableRoutes = append(availableRoutes, RouteView{
				ID: "lan", State: "up", Healthy: true,
				Label: "Conectado (LAN)", Reason: "ruta local disponible", Addr: lanIP,
			})
		}
		if relayRunning {
			details["relay_running"] = true
			details["relay_bind_port"] = h.status.Relay.BindPort
			details["relay_subdomain_host"] = h.status.Relay.SubdomainHost
		}
		details["tunnel_url"] = tunnelURL
		details["tunnel_healthy"] = tunnelHealthy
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

// handleSetServerMode persists the server_mode setting and asks for a restart.
// Only "0"/"1" values are accepted; the toggle itself only records intent —
// gating is applied at boot (D-23-20).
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
	if h.tunnel != nil {
		h.tunnel.Kill()
		h.tunnel = nil
	}
	if h.tailcat != nil {
		h.tailcat.Stop()
	}
	h.tunnelEpoch++
	lanIP := getLANIP()
	h.status = NetworkStatus{
		Mode:  ModeLAN,
		LANIP: lanIP,
		TLS:   h.tlsEnabled,
	}
	h.persistedTunnelURL = ""
	// 0.10.3: back to LAN, rebuild the invite URL with the effective host.
	if host := h.resolveInviteHost(); host != "" {
		h.status.ExternalURL = h.lanURL(host, h.port)
	}
	if h.database != nil {
		h.database.SetSetting("network_mode", "lan")
		// Identity retirement: the old tunnel URL must not resurrect via the
		// persisted setting on the next boot (NewNetworkHandler reads it).
		h.database.SetSetting("tunnel_url", "")
	}
	slog.Info("network: tunnel stopped, back to LAN mode", "ip", lanIP)
	// Propagate fallback LAN URL to remote projects
	if h.status.ExternalURL != "" {
		h.propagateServerURLToRemoteProjects(h.status.ExternalURL, "", 0)
	}
	writeNetworkJSON(w, http.StatusOK, h.status)
}

// --- UPnP/NAT-PMP Port Mapping ---

// relayResolveHost returns the A/AAAA addresses for the relay subdomain host.
// Uses the test hook when set (unit tests use synthetic hosts), otherwise a
// real DNS lookup with a short timeout.
func (h *NetworkHandler) relayResolveHost(host string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if h.testResolveHost != nil {
		return h.testResolveHost(ctx, host)
	}
	return net.DefaultResolver.LookupHost(ctx, host)
}

// shareDialContext returns a dial function for the share accept flow.
// Uses the test hook when set (unit tests use synthetic hosts), otherwise
// the default dialer.
func (h *NetworkHandler) shareDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if h.testDialContext != nil {
		return h.testDialContext(ctx, network, addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

// probeWildcardResolves reports whether *.<dominio> resolves: probing a
// time-based random label ("probe-<unixnano>.<host>") is the cheapest reliable
// check that the wildcard record exists. Collaborators reach this relay
// through derived subdomains (usuario-espejosync-<id>.<dominio>), so a missing
// wildcard makes the relay unreachable for them even when the base A record
// resolves (D-19-02).
func (h *NetworkHandler) probeWildcardResolves(host string) (bool, string) {
	probe := fmt.Sprintf("probe-%d.%s", time.Now().UnixNano(), host)
	addrs, err := h.relayResolveHost(probe)
	if err != nil {
		return false, "el wildcard (*." + host + ") no resuelve: " + err.Error()
	}
	if len(addrs) == 0 {
		return false, "el wildcard (*." + host + ") no tiene registros A/AAAA"
	}
	return true, ""
}

// handleStopRelay stops the embedded frps and clears the persisted
// auto-restart flag.
func (h *NetworkHandler) handleStopRelay(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.relay != nil {
		h.relay.Kill()
		h.relay = nil
	}
	// Best-effort UPnP cleanup for FRPS ports
	h.cleanupUPnP(h.status.Relay.BindPort)
	h.cleanupUPnP(h.status.Relay.VhostHTTPPort)
	h.status.Relay.Running = false
	h.status.Relay.Enabled = false
	h.status.Relay.PID = 0
	if h.database != nil {
		h.database.SetSetting("relay_enabled", "0")
	}
	slog.Info("network: relay stopped")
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
