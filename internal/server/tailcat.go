package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/wgengine/filter"
)

// tailcatManager owns the embedded tailcat Server (0.10.3): it proxies the
// local HTTP port to collaborators over a control-plane-free WireGuard tunnel
// (DERP bootstrap + direct path when possible). The server identity
// (tailcat.PrivateKey) and the resolved DERP bootstrap region are persisted in
// the settings table so the tailcat address is STABLE across restarts and no
// network is needed to bring it back up.
type tailcatManager struct {
	h  *NetworkHandler
	mu sync.Mutex

	srv     *tailcat.Server
	running bool
	addr    string
	errMsg  string
	// testStart replaces the real tunnel startup in unit tests so boot and
	// invite paths can be exercised without spinning up WireGuard/DERP.
	testStart func() error
}

func newTailcatManager(h *NetworkHandler) *tailcatManager {
	return &tailcatManager{h: h}
}

const tailcatKeySetting = "tailcat_key"
const tailcatAddrSetting = "tailcat_addr"

// loadKey returns the persisted server identity, or nil when none exists yet.
func (t *tailcatManager) loadKey() (*tailcat.PrivateKey, error) {
	if t.h.database == nil {
		return nil, nil
	}
	raw, err := t.h.database.GetSetting(tailcatKeySetting)
	if err != nil || raw == "" {
		return nil, nil
	}
	var key tailcat.PrivateKey
	if err := json.Unmarshal([]byte(raw), &key); err != nil {
		return nil, fmt.Errorf("tailcat: key corrupta: %w", err)
	}
	return &key, nil
}

func (t *tailcatManager) persistKey(key *tailcat.PrivateKey) error {
	if t.h.database == nil {
		return nil
	}
	raw, err := json.MarshalIndent(key, "", "\t")
	if err != nil {
		return fmt.Errorf("tailcat: marshal key: %w", err)
	}
	return t.h.database.SetSetting(tailcatKeySetting, string(raw))
}

// newKey generates a server identity and PINKS the nearest DERP bootstrap
// region into the public ConnInfo (embedded in the address), so future
// restarts never need to fetch a DERP map. Mirrors the CLI's
// `genkey --fixed-region --embed-derp-map` semantics.
func (t *tailcatManager) newKey() (*tailcat.PrivateKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	key := tailcat.NewPrivateKey()
	dm, err := tailcat.FetchDERPMap(ctx, tailcat.DERPMapURL(tailcat.DefaultDERPMapURL), tailcat.ExpandForServer)
	if err != nil {
		return nil, fmt.Errorf("no se pudo obtener el mapa DERP (¿hay conexión a internet?): %w", err)
	}
	id, err := tailcat.PickBestRegion(ctx, dm)
	if err != nil {
		return nil, fmt.Errorf("no se pudo elegir la región DERP: %w", err)
	}
	if id == 0 {
		return nil, errors.New("no se pudo determinar la región DERP más cercana")
	}
	reg := dm.Regions[id]
	if reg == nil {
		return nil, fmt.Errorf("región DERP %d sin nodos", id)
	}
	key.Public.Region = []*tailcfg.DERPRegion{embedRegion(reg)}
	key.Public.RegionID = 0
	return key, nil
}

// embedRegion trims a DERP map region to the minimal fields a client needs
// when the region is embedded in a self-contained tailcat address, keeping up
// to two relay nodes for redundancy.
func embedRegion(reg *tailcfg.DERPRegion) *tailcfg.DERPRegion {
	trimmed := &tailcfg.DERPRegion{
		RegionID:   reg.RegionID,
		RegionCode: reg.RegionCode,
		RegionName: reg.RegionName,
	}
	nodes := reg.Nodes
	if len(nodes) > 2 {
		nodes = nodes[:2]
	}
	for _, n := range nodes {
		clone := *n
		clone.IPv6 = ""
		clone.CanPort80 = false
		clone.RegionID = 0
		trimmed.Nodes = append(trimmed.Nodes, &clone)
	}
	return trimmed
}

// resolveRegion returns a usable bootstrap region for the given key: the
// embedded one when present (no network), otherwise by expanding the stored
// RegionID against the current DERP map.
func (t *tailcatManager) resolveRegion(key *tailcat.PrivateKey) (*tailcfg.DERPRegion, error) {
	if len(key.Public.Region) > 0 {
		return embedRegion(key.Public.Region[0]), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ci := key.Public
	if err := ci.Expand(ctx, tailcat.ExpandForServer, tailcat.DERPMapURL(tailcat.DefaultDERPMapURL)); err != nil {
		return nil, fmt.Errorf("no se pudo resolver la región DERP guardada: %w", err)
	}
	if len(ci.Region) == 0 {
		return nil, fmt.Errorf("fallo al resolver región DERP (¿hay internet?)")
	}
	return embedRegion(ci.Region[0]), nil
}

// Start brings up the tailcat tunnel proxy. With a persisted key it needs no
// network except the eventual DERP relay connection itself.
func (t *tailcatManager) Start() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running {
		return nil
	}
	if t.testStart != nil {
		if err := t.testStart(); err != nil {
			t.errMsg = err.Error()
			return err
		}
		t.running = true
		t.addr = "tcpTEST.example"
		t.errMsg = ""
		if t.h.database != nil {
			_ = t.h.database.SetSetting(tailcatAddrSetting, t.addr)
		}
		return nil
	}

	key, err := t.loadKey()
	if err != nil {
		t.errMsg = err.Error()
		return err
	}
	if key == nil {
		key, err = t.newKey()
		if err != nil {
			t.errMsg = err.Error()
			return err
		}
		if perr := t.persistKey(key); perr != nil {
			slog.Warn("tailcat: failed to persist key", "error", perr)
		}
	}

	region, err := t.resolveRegion(key)
	if err != nil {
		t.errMsg = err.Error()
		return err
	}

	target := "127.0.0.1:" + strconv.Itoa(t.h.port)
	srv := &tailcat.Server{
		Key:           key.Private,
		PresharedKey:  key.Public.PresharedKey,
		Region:        region,
		Logf:          tailcatLibLogf,
		OnTCP:         func(port uint16) func(net.Conn) { return forwardTailcatConn(target) },
		ServedTCPPorts: []filter.PortRange{{First: uint16(t.h.port), Last: uint16(t.h.port)}},
	}
	if err := srv.Start(); err != nil {
		t.errMsg = fmt.Sprintf("tailcat: el túnel no pudo iniciarse: %v", err)
		slog.Error("tailcat: start failed", "error", err)
		return err
	}
	addr := string(srv.TailcatAddr())

	t.srv = srv
	t.addr = addr
	t.running = true
	t.errMsg = ""
	if t.h.database != nil {
		_ = t.h.database.SetSetting(tailcatAddrSetting, addr)
	}
	t.h.netlog("tailcat started", "addr", shortenTailcatAddr(addr))
	slog.Info("tailcat: started", "port", t.h.port, "addr_short", shortenTailcatAddr(addr))
	return nil
}

// Stop tears down the tunnel; the address stays valid for collaborators and
// the next Start yields the same address.
func (t *tailcatManager) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.running || t.srv == nil {
		return
	}
	_ = t.srv.Close()
	t.srv = nil
	t.running = false
	t.h.netlog("tailcat stopped")
	slog.Info("tailcat: stopped")
}

// Addr returns the current tunnel address, falling back to the persisted one
// (deterministic from the key) so invites feature the address even while the
// tunnel is stopped.
func (t *tailcatManager) Addr() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.addr != "" {
		return t.addr
	}
	if t.h.database == nil {
		return ""
	}
	v, _ := t.h.database.GetSetting(tailcatAddrSetting)
	return v
}

// Snapshot returns (running, addr, lastErr) for the status endpoint.
func (t *tailcatManager) Snapshot() (running bool, addr, errMsg string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	running = t.running
	addr = t.addr
	if addr == "" && t.h.database != nil {
		if v, err := t.h.database.GetSetting(tailcatAddrSetting); err == nil {
			addr = v
		}
	}
	return running, addr, t.errMsg
}

// GetTailcatAddr exposes the tailcat address to the invite flow on the owner
// side: the frontend shows it next to the HTTP invite URL for collaborators
// behind NAT that add the project manually.
//
// GetTailcatAddr returns the owner's tailcat identity address whenever it
// exists — running OR persisted — regardless of the current network mode.
// The identity is deterministic from the persisted key, so an invite minted
// in LAN mode still carries the connection info that survives a network
// change: the collaborator dials the LAN address direct first and falls back
// to the tunnel when it stops responding (clientFor dial fallback). Gating on
// ModeIntenet made LAN-era invites travel with NO tailcat info, so a network
// change left them permanently unreachable (the 502 join failures).
func (h *NetworkHandler) GetTailcatAddr() string {
	if h.tailcat == nil {
		return ""
	}
	return h.tailcat.Addr()
}

// TailcatAddrForInvite returns the owner's tailcat identity for an invitation,
// generating and persisting it on FIRST use so the invite itself already
// carries the connection info that survives a network change — no mandatory
// manual toggle before inviting. The first generation needs internet once
// (DERP region); from then on the persisted key makes every later call
// offline-fast and the tunnel auto-starts at boot. A failure never blocks the
// invitation: it returns "" and the invite stays LAN-reachable (same as a
// fresh install that never used tailcat).
func (h *NetworkHandler) TailcatAddrForInvite() string {
	if h.tailcat == nil {
		return ""
	}
	// Addr() falls back to the persisted identity even when the tunnel is
	// stopped. Returning that stale address made the invite carry a dead route
	// while the status panel still read "activo"; the recovery was a manual
	// stop/start. Require a RUNNING tunnel before trusting the address.
	if running, addr, _ := h.tailcat.Snapshot(); running && addr != "" {
		return addr
	}
	if err := h.tailcat.Start(); err != nil {
		slog.Warn("network/invite: tailcat identity unavailable, minting LAN-only invite", "error", err)
		return ""
	}
	return h.tailcat.Addr()
}

// ensureTailcatIdentityAtBoot brings the embedded tunnel up on the first run
// (when no key exists yet) so the very first invite can use it without a
// manual stop/start. LAN stays the HTTP route: this only makes the Tailcat
// dial path ready, it does not add a mode or a second dialer (INV-14).
func (h *NetworkHandler) ensureTailcatIdentityAtBoot() {
	if h.tailcat == nil {
		return
	}
	if addr := h.TailcatAddrForInvite(); addr != "" {
		slog.Info("network: tailcat identity ready at boot", "addr", shortenTailcatAddr(addr))
	}
}

// forwardTailcatConn proxies one incoming tunneled TCP stream to a local
// target (the app's HTTP port). Copy ends when either side closes.
func forwardTailcatConn(target string) func(net.Conn) {
	return func(c net.Conn) {
		defer c.Close()
		back, err := net.Dial("tcp", target)
		if err != nil {
			slog.Debug("tailcat: forward dial failed", "target", target, "error", err)
			return
		}
		defer back.Close()
		go func() { _, _ = io.Copy(back, c) }()
		_, _ = io.Copy(c, back)
	}
}

// tailcatLibLogf routes tailcat's chatty internal logs to slog.Debug so the
// console stays clean (errors surface through Start/Close return values).
func tailcatLibLogf(format string, args ...interface{}) {
	if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		slog.Debug(fmt.Sprintf("tailcat: "+format, args...))
	}
}

// shortenTailcatAddr keeps the address readable in logs; it's a base64url blob.
func shortenTailcatAddr(addr string) string {
	if len(addr) > 24 {
		return addr[:22] + "…"
	}
	return addr
}