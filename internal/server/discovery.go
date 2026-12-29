package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	discoveryPort    = 53318
	multicastAddr    = "224.0.0.167"
	multicastPort    = 53318
	peerTTL          = 60 * time.Second
	announceInterval = 3 * time.Second
	// multicastSendIntev is kept for compatibility with older readers; the
	// announce loop now uses announceInterval for every transport.
	multicastSendIntev = 3 * time.Second

	// discoveryPortSpan is the number of consecutive ports each node tries to
	// bind and announces to. Windows can refuse one port (firewall or an
	// excluded range) and two instances on one machine cannot share a single
	// port — both would otherwise leave discovery dead, which is exactly what
	// made contacts-by-DID undeliverable (phase 23.10, Capa 1).
	discoveryPortSpan = 10
)

type DiscoveredPeer struct {
	Hostname string    `json:"hostname"`
	IP       string    `json:"ip"`
	Port     int       `json:"port"`
	Version  string    `json:"version"`
	LastSeen time.Time `json:"last_seen"`
	// DID is the peer's self-asserted device identity (did:ed25519:...,
	// 22.11-03/F-22.11-03). Empty when the peer predates DID announce: such
	// peers stay listable, never filtered on absence (same rule as empty-DID
	// contacts). The DID is a hint until the verifyUserId crypto path
	// confirms it on add-as-contact (T-22.11-07); the UI in plan 05 matches
	// against contacts.did, with name-match as fallback only.
	DID string `json:"did,omitempty"`
	// ServerURL and TailcatAddr are the peer's reachable addresses, announced
	// so a DID can be resolved to a dialable address without a project token
	// (phase 23.10, Capa 1).
	ServerURL   string `json:"server_url,omitempty"`
	TailcatAddr string `json:"tailcat_addr,omitempty"`
}

type DiscoveryManager struct {
	mu        sync.RWMutex
	peers     map[string]*DiscoveredPeer
	port      int
	hostname  string
	conn      *net.UDPConn
	stopCh    chan struct{}
	localIP   string
	mcastConn *net.UDPConn
	// did is this node's own identity for the announce payload, set once at
	// boot from the persisted identity_user_id (read-only: a fresh instance
	// without identity yet simply announces without DID). Peers that upgrade
	// later fill it in on refresh; absence never filters.
	did string
	// serverURL and tailcatAddr are this node's own reachable addresses,
	// announced so peers can resolve a DID to a dialable address without
	// needing a project-share token (phase 23.10, Capa 1).
	serverURL   string
	tailcatAddr string
	// selfResolver, when set, refreshes this node's own DID / URL / tailcat
	// address on every announce. Identity and tailcat are created lazily
	// (gate setup, first invite), long after Start, so a boot-time snapshot
	// would announce a stale, DID-less node — exactly the case a peer needs
	// to resolve (phase 23.10, Capa 1).
	selfResolver func() (did, serverURL, tailcatAddr string)
	// testAnnounceNow replaces the wire send inside Refresh in unit tests
	// (nil in production). Same hook shape as the NetworkHandler test
	// hooks: lets the back-to-LAN regression test assert the refresh
	// fires without touching UDP sockets.
	testAnnounceNow func()
}

// SetDID records this node's own device identity for the announce payload.
// Empty clears it (announce omits the field via omitempty semantics).
func (dm *DiscoveryManager) SetDID(did string) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	dm.did = strings.TrimSpace(did)
}

// SetServerURL records this node's own HTTP URL for the announce payload.
func (dm *DiscoveryManager) SetServerURL(url string) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	dm.serverURL = strings.TrimSpace(url)
}

// SetTailcatAddr records this node's own tailcat address for the announce payload.
func (dm *DiscoveryManager) SetTailcatAddr(addr string) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	dm.tailcatAddr = strings.TrimSpace(addr)
}

// SetSelfResolver installs a callback that refreshes this node's own identity
// and reachable addresses on every announce. Nil clears it (tests keep the
// static SetDID/SetServerURL/SetTailcatAddr behaviour).
func (dm *DiscoveryManager) SetSelfResolver(fn func() (did, serverURL, tailcatAddr string)) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	dm.selfResolver = fn
}

func NewDiscoveryManager(port int) *DiscoveryManager {
	hostname, _ := os.Hostname()
	return &DiscoveryManager{
		peers:    make(map[string]*DiscoveredPeer),
		port:     port,
		hostname: hostname,
		stopCh:   make(chan struct{}),
	}
}

func (dm *DiscoveryManager) Start() {
	dm.localIP = getLANIP()
	if dm.localIP == "" {
		slog.Info("discovery: no LAN IP available, disabling discovery")
		return
	}
	slog.Info("discovery: started", "local_ip", dm.localIP, "hostname", dm.hostname)

	// Fase 1: Multicast listener (IGMP)
	go dm.startMulticastListener()

	// Fase 2: UDP broadcast listener (legacy)
	go dm.startBroadcastListener()

	// Fase 3: Anuncios periódicos (multicast + broadcast)
	go dm.announceLoop()
}

func (dm *DiscoveryManager) Stop() {
	select {
	case <-dm.stopCh:
	default:
		close(dm.stopCh)
	}
	if dm.conn != nil {
		dm.conn.Close()
	}
	if dm.mcastConn != nil {
		dm.mcastConn.Close()
	}
}

// --- Multicast ---

func (dm *DiscoveryManager) startMulticastListener() {
	iface, err := findMulticastInterface(dm.localIP)
	if err != nil {
		slog.Warn("discovery/mcast: no suitable interface", "error", err)
		return
	}
	var conn *net.UDPConn
	boundPort := 0
	for p := multicastPort; p < multicastPort+discoveryPortSpan; p++ {
		addr := &net.UDPAddr{IP: net.ParseIP(multicastAddr), Port: p}
		c, err := net.ListenMulticastUDP("udp4", iface, addr)
		if err != nil {
			slog.Debug("discovery/mcast: port unavailable", "addr", multicastAddr, "port", p, "error", err)
			continue
		}
		conn, boundPort = c, p
		break
	}
	if conn == nil {
		slog.Warn("discovery/mcast: cannot listen on any port", "addr", multicastAddr, "base_port", multicastPort, "span", discoveryPortSpan)
		return
	}
	dm.mcastConn = conn
	slog.Info("discovery/mcast: listening", "addr", multicastAddr, "port", boundPort, "iface", iface.Name)

	buf := make([]byte, 2048)
	for {
		select {
		case <-dm.stopCh:
			return
		default:
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}
			dm.handleDiscoveryMessage(buf[:n], src.IP.String())
		}
	}
}

func (dm *DiscoveryManager) sendMulticastAnnounce(msg []byte) {
	if dm.mcastConn == nil {
		return
	}
	for p := multicastPort; p < multicastPort+discoveryPortSpan; p++ {
		addr := &net.UDPAddr{IP: net.ParseIP(multicastAddr), Port: p}
		dm.mcastConn.WriteTo(msg, addr)
	}
}

func findMulticastInterface(localIP string) (*net.Interface, error) {
	ip := net.ParseIP(localIP)
	if ip == nil {
		return nil, fmt.Errorf("invalid local IP")
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if ipNet.IP.Equal(ip) {
					return &iface, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("no interface with IP %s found", localIP)
}

// --- UDP Broadcast (existing) ---

func (dm *DiscoveryManager) startBroadcastListener() {
	var conn *net.UDPConn
	boundPort := 0
	for p := discoveryPort; p < discoveryPort+discoveryPortSpan; p++ {
		addr := net.UDPAddr{Port: p}
		c, err := net.ListenUDP("udp4", &addr)
		if err != nil {
			slog.Debug("discovery/bcast: port unavailable", "port", p, "error", err)
			continue
		}
		conn, boundPort = c, p
		break
	}
	if conn == nil {
		slog.Warn("discovery/bcast: cannot listen on any port", "base_port", discoveryPort, "span", discoveryPortSpan)
		return
	}
	dm.conn = conn
	slog.Info("discovery/bcast: listening", "port", boundPort)

	buf := make([]byte, 2048)
	for {
		select {
		case <-dm.stopCh:
			return
		default:
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}
			dm.handleDiscoveryMessage(buf[:n], src.IP.String())
		}
	}
}

func (dm *DiscoveryManager) handleDiscoveryMessage(raw []byte, srcIP string) {
	var msg map[string]interface{}
	if json.Unmarshal(raw, &msg) != nil {
		return
	}
	app, _ := msg["app"].(string)
	if app != "espejosync" && app != "localsend" {
		return
	}

	hostname, _ := msg["hostname"].(string)
	port, _ := msg["port"].(float64)
	version, _ := msg["version"].(string)
	alias, _ := msg["alias"].(string)
	did, _ := msg["did"].(string)
	serverURL, _ := msg["server_url"].(string)
	tailcatAddr, _ := msg["tailcat_addr"].(string)

	// Compatibilidad con protocolo LocalSend
	if hostname == "" && alias != "" {
		hostname = alias
	}

	// Ignore our own announce, not every same-host peer: two instances on one
	// machine (distinct app ports) are legitimate peers, and blocking them made
	// local multi-user testing impossible. The announced app port tells them
	// apart; our own burst carries dm.port. Loopback is included because the
	// announce loop also sends a copy to 127.0.0.1 so same-host instances can
	// discover each other even when the OS does not loop broadcast traffic.
	selfSrc := srcIP == dm.localIP || srcIP == "127.0.0.1" || srcIP == "::1"
	if selfSrc && int(port) == dm.port {
		return
	}

	key := fmt.Sprintf("%s:%d", srcIP, int(port))
	// An announce is the current source of truth for where a peer lives: a
	// DHCP move changes the UDP source IP while the DID and app port stay the
	// same. Refreshing only LastSeen pinned ResolveDialable to the dead IP
	// forever and kept the 60s TTL from ever evicting the stale record.
	// moveIP is false only when the new source:port is already owned by a
	// different peer — never clobber an unrelated entry to heal one.
	refresh := func(p *DiscoveredPeer, moveIP bool) {
		p.LastSeen = time.Now()
		if moveIP {
			p.IP = srcIP
			p.Port = int(port)
		}
		// A peer that upgrades to DID announce fills the field in on
		// refresh; an established DID is never blanked by a DID-less
		// re-announce (self-asserted hint, T-22.11-07).
		if p.DID == "" && did != "" {
			p.DID = did
		}
		// Refresh non-empty addresses: a DHCP move can change the announced
		// URL/tailcat address as well. An empty field never blanks an
		// established value.
		if serverURL != "" {
			p.ServerURL = serverURL
		}
		if tailcatAddr != "" {
			p.TailcatAddr = tailcatAddr
		}
	}

	dm.mu.Lock()
	target, keyExists := dm.peers[key]
	moveIP := keyExists
	if !keyExists && did != "" {
		// Same DID and port from a different source IP: a DHCP move (or the
		// loopback copy of one announce). Re-key the existing entry in place
		// so one peer owns the fresh address instead of refreshing a stale
		// record under the old key.
		for oldKey, p := range dm.peers {
			if p.DID != did || p.Port != int(port) {
				continue
			}
			target = p
			if _, occupied := dm.peers[key]; !occupied {
				delete(dm.peers, oldKey)
				dm.peers[key] = p
				moveIP = true
			}
			break
		}
	}
	if target != nil {
		refresh(target, moveIP)
	} else {
		dm.peers[key] = &DiscoveredPeer{
			Hostname:    hostname,
			IP:          srcIP,
			Port:        int(port),
			Version:     version,
			DID:         did,
			ServerURL:   serverURL,
			TailcatAddr: tailcatAddr,
			LastSeen:    time.Now(),
		}
		slog.Info("discovery: new peer", "hostname", hostname, "ip", srcIP, "port", int(port))
	}
	dm.mu.Unlock()
}

// --- Announce loop ---

// announcePayload builds the UDP announce body. Extracted from announceLoop
// so the DID wiring is unit-testable without sockets: a set node DID rides
// along, an unset one omits the field (peers stay listable either way).
func (dm *DiscoveryManager) announcePayload() []byte {
	dm.mu.RLock()
	did := dm.did
	serverURL := dm.serverURL
	tailcatAddr := dm.tailcatAddr
	resolver := dm.selfResolver
	dm.mu.RUnlock()
	if resolver != nil {
		// Identity/tailcat are created lazily after Start, so refresh them
		// here (outside the lock: the resolver touches the DB).
		rdid, rurl, rtc := resolver()
		if rdid != "" {
			did = rdid
		}
		if rurl != "" {
			serverURL = rurl
		}
		if rtc != "" {
			tailcatAddr = rtc
		}
	}
	payload := map[string]interface{}{
		"app":      "espejosync",
		"hostname": dm.hostname,
		"port":     dm.port,
		"version":  "2.0.0",
	}
	if did != "" {
		payload["did"] = did
	}
	if serverURL != "" {
		payload["server_url"] = serverURL
	}
	if tailcatAddr != "" {
		payload["tailcat_addr"] = tailcatAddr
	}
	msg, _ := json.Marshal(payload)
	return msg
}

func (dm *DiscoveryManager) announceLoop() {
	ticker := time.NewTicker(announceInterval + time.Duration(rand.Intn(int(announceInterval/5))))
	defer ticker.Stop()

	// Sockets para broadcast
	localIP := net.ParseIP(dm.localIP)
	localAddr := &net.UDPAddr{IP: localIP, Port: 0}

	conn, err := net.ListenUDP("udp4", localAddr)
	if err != nil {
		slog.Warn("discovery/announce: broadcast socket error", "error", err)
		return
	}
	defer conn.Close()

	var subnetBroadcast net.IP
	if ip4 := localIP.To4(); ip4 != nil {
		subnetBroadcast = net.IPv4(ip4[0], ip4[1], ip4[2], 255)
	}

	sendBurst := func() {
		// 22.12-09 (G-22.12-1-3): the payload is rebuilt on every burst
		// so a device identity created mid-session (SetDID after Start)
		// reaches the wire on the next burst instead of staying DID-less
		// until process restart (D-17).
		msg := dm.announcePayload()

		// Multicast
		dm.sendMulticastAnnounce(msg)

		// Limited broadcast (255.255.255.255) + subnet-directed, on
		// every candidate port so a peer bound to any of them hears us.
		// A loopback copy covers same-host instances: Windows does not
		// reliably loop broadcast/multicast back to sibling processes,
		// which made local multi-instance testing look like broken
		// discovery (phase 23.10).
		for p := discoveryPort; p < discoveryPort+discoveryPortSpan; p++ {
			conn.WriteTo(msg, &net.UDPAddr{IP: net.IPv4bcast, Port: p})
			if subnetBroadcast != nil {
				conn.WriteTo(msg, &net.UDPAddr{IP: subnetBroadcast, Port: p})
			}
			conn.WriteTo(msg, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p})
		}
	}

	// Announce immediately instead of waiting a full interval: a DID added to
	// a contact right after boot could otherwise miss the first burst. The
	// short delay lets the listener goroutines bind first.
	select {
	case <-dm.stopCh:
		return
	case <-time.After(400 * time.Millisecond):
	}
	sendBurst()

	for {
		select {
		case <-dm.stopCh:
			return
		case <-ticker.C:
			sendBurst()
		}
	}
}

// Refresh sends a single immediate announce burst with the current payload
// and re-resolves the local LAN IP first (a back-to-LAN transition may have
// moved subnets since Start). Single-shot on transition: it reuses the
// announce payload builder, adds no timers, and never grants access — the
// announce DID stays display-correlation only. Called from handleEnableLAN,
// the back-to-LAN transition hook.
func (dm *DiscoveryManager) Refresh() {
	if dm.testAnnounceNow != nil {
		dm.testAnnounceNow()
		return
	}
	if ip := getLANIP(); ip != "" {
		dm.mu.Lock()
		dm.localIP = ip
		dm.mu.Unlock()
	}
	dm.announceOnce()
}

// announceOnce emits one announce burst (multicast + limited broadcast +
// subnet-directed broadcast) with a freshly built payload. Best-effort:
// send errors are logged, never fatal — the periodic loop retries.
func (dm *DiscoveryManager) announceOnce() {
	msg := dm.announcePayload()

	dm.mu.RLock()
	localIP := dm.localIP
	dm.mu.RUnlock()
	parsed := net.ParseIP(localIP)
	if parsed == nil {
		return
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: parsed, Port: 0})
	if err != nil {
		slog.Warn("discovery/refresh: broadcast socket error", "error", err)
		return
	}
	defer conn.Close()

	var subnetBroadcast net.IP
	if ip4 := parsed.To4(); ip4 != nil {
		subnetBroadcast = net.IPv4(ip4[0], ip4[1], ip4[2], 255)
	}
	for p := discoveryPort; p < discoveryPort+discoveryPortSpan; p++ {
		conn.WriteTo(msg, &net.UDPAddr{IP: net.IPv4bcast, Port: p})
		if subnetBroadcast != nil {
			conn.WriteTo(msg, &net.UDPAddr{IP: subnetBroadcast, Port: p})
		}
		conn.WriteTo(msg, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p})
	}

	dm.sendMulticastAnnounce(msg)
	slog.Info("discovery: refresh burst sent")
}

// --- Peer management ---

func (dm *DiscoveryManager) GetPeers() []DiscoveredPeer {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	now := time.Now()
	var result []DiscoveredPeer
	for key, p := range dm.peers {
		if now.Sub(p.LastSeen) > peerTTL {
			delete(dm.peers, key)
			continue
		}
		result = append(result, *p)
	}
	return result
}

// ResolvePeerByDID returns the reachable address (URL + tailcat) for a peer
// whose announced DID matches. Returns empty strings when not found or expired.
// Phase 23.10, Capa 1: lets a DID resolve to a dialable address without a
// project-share token.
func (dm *DiscoveryManager) ResolvePeerByDID(did string) (serverURL string, tailcatAddr string, port int, ip string) {
	did = strings.TrimSpace(did)
	if did == "" {
		return
	}
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	now := time.Now()
	for _, p := range dm.peers {
		if now.Sub(p.LastSeen) > peerTTL {
			continue
		}
		if p.DID == did {
			return p.ServerURL, p.TailcatAddr, p.Port, p.IP
		}
	}
	return
}

// isPrivateLANHost reports whether host is an IP literal in a private LAN
// range. Public hosts (frp/derp relays, internet hostnames) are deliberately
// excluded: the observed UDP source of a relayed peer is a NAT address and
// must never replace the announced public URL.
func isPrivateLANHost(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsPrivate()
}

// ResolveDialable resolves a DID to the addresses delivery code can dial.
// The announced URL is captured at boot and goes stale after DHCP moves the
// owner to a new LAN IP; the peer table is refreshed by every announcement, so
// its observed ip:port is the fresh LAN address. Prefer that source when both
// the observed IP and the announced host are private LAN addresses. Keep the
// announced URL unchanged for public/internet URLs so a NAT/relay source is
// never dialed instead of the relay itself. The announced scheme is preserved
// on LAN rewrites so a TLS-enabled peer (https) is never rewritten to http.
func (dm *DiscoveryManager) ResolveDialable(did string) (peerURL, tailcatAddr string) {
	announced, tc, port, ip := dm.ResolvePeerByDID(did)
	observedLAN := ip != "" && port > 0 && isPrivateLANHost(ip)
	scheme := "http"
	if announced != "" {
		if u, err := url.Parse(announced); err == nil {
			if u.Scheme != "" {
				scheme = strings.ToLower(u.Scheme)
			}
			host := u.Hostname()
			if observedLAN && (host == "" || isPrivateLANHost(host)) {
				return fmt.Sprintf("%s://%s:%d", scheme, ip, port), tc
			}
		}
		return announced, tc
	}
	if ip != "" && port > 0 {
		// No announced scheme is known for this peer; default to http.
		return fmt.Sprintf("http://%s:%d", ip, port), tc
	}
	return "", tc
}
