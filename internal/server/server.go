package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	gosync "sync"
	"sync/atomic"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type Config struct {
	Server struct {
		Host string `yaml:"host"`
		Port int    `yaml:"port"`
	} `yaml:"server"`
	Storage struct {
		RootPath string `yaml:"root_path"`
	} `yaml:"storage"`
	Database struct {
		Path string `yaml:"path"`
	} `yaml:"database"`
	TLS struct {
		Enabled  bool   `yaml:"enabled"`
		Auto     bool   `yaml:"auto"`
		CertPath string `yaml:"cert_path"`
		KeyPath  string `yaml:"key_path"`
	} `yaml:"tls"`
	DataRoot string `yaml:"data_root"`
	TempDir  string `yaml:"temp_dir"`
	LogDir   string `yaml:"log_dir"`
}

type Server struct {
	config              Config
	database            *db.Database
	tlsEnabled          bool
	webdav              *WebDAVHandler
	admin               *AdminHandler
	files               *FilesHandler
	activity            *ActivityHandler
	projects            *ProjectsHandler
	members             *ProjectMembersHandler
	known               *KnownMembersHandler
	connections         *ConnectionsHandler
	invites             *ProjectInviteHandler
	join                *ProjectJoinHandler
	joinAccept          *ProjectJoinAcceptHandler
	contacts            *ContactsHandler
	inbox               *InboxHandler
	pending             *PendingHandler
	persistent          *PersistentHandler
	exclusions          *ExclusionsHandler
	trash               *TrashHandler
	gate                *GateHandler
	network             *NetworkHandler
	discovery           *DiscoveryManager
	identity            *IdentityHandler
	sync                *SyncHandler
	syncClient          *SyncClient
	bridge              *BridgeHandler
	joinSecret          []byte
	webFS               embed.FS
	bridgeCtx           context.Context
	bridgeStop          context.CancelFunc
	limiter             *AuthLimiter
	syncLimiter         *AuthLimiter
	inboxWorker         *InboxWorker
	serverPendingTicker *time.Ticker
	serverPendingStop   chan struct{}
	lastIntegrityReport *db.IntegrityReport
	httpReady           atomic.Bool
	stopOnce            gosync.Once
	stopErr             error
}

func New(config Config, webFS embed.FS) (*Server, error) {
	// Create data-root subdirectories at boot (defense in depth alongside main.go)
	for _, sub := range []string{"database", "storage", "logs", "temp"} {
		if err := os.MkdirAll(filepath.Join(config.DataRoot, sub), 0755); err != nil {
			return nil, fmt.Errorf("failed to create data subdirectory %q: %w", sub, err)
		}
	}

	if err := os.MkdirAll(config.Storage.RootPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create storage directory: %w", err)
	}

	database, err := db.New(config.Database.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}

	webdav := &WebDAVHandler{
		StorageRoot: config.Storage.RootPath,
		Database:    database,
	}

	admin := &AdminHandler{
		Database: database,
	}

	files := &FilesHandler{
		StorageRoot: config.Storage.RootPath,
		Database:    database,
	}

	activity := &ActivityHandler{
		Database: database,
	}

	projects := &ProjectsHandler{
		StorageRoot: config.Storage.RootPath,
		Database:    database,
	}

	members := &ProjectMembersHandler{
		Database:    database,
		StorageRoot: config.Storage.RootPath,
	}

	known := &KnownMembersHandler{
		Database: database,
	}

	connections := &ConnectionsHandler{
		Database: database,
	}

	secret := make([]byte, 32)
	if existingSecret, err := database.GetSecret("gate_secret"); err == nil && len(existingSecret) == 32 {
		copy(secret, existingSecret)
		slog.Info("gate secret loaded from database")
	} else {
		if _, err := rand.Read(secret); err != nil {
			return nil, fmt.Errorf("failed to generate gate secret: %w", err)
		}
		database.SetSecret("gate_secret", secret)
		slog.Info("new gate secret generated and persisted")
	}

	joinSecret := make([]byte, 32)
	if existingJoinSecret, err := database.GetSecret("join_secret"); err == nil && len(existingJoinSecret) == 32 {
		copy(joinSecret, existingJoinSecret)
		slog.Info("join secret loaded from database")
	} else {
		if _, err := rand.Read(joinSecret); err != nil {
			return nil, fmt.Errorf("failed to generate join secret: %w", err)
		}
		database.SetSecret("join_secret", joinSecret)
		slog.Info("new join secret generated and persisted")
	}

	invites := &ProjectInviteHandler{
		Database:   database,
		JoinSecret: joinSecret,
		Port:       config.Server.Port,
	}

	bridge := &BridgeHandler{
		Database:    database,
		StorageRoot: config.Storage.RootPath,
		TempDir:     config.TempDir,
	}

	join := &ProjectJoinHandler{
		Database:   database,
		JoinSecret: joinSecret,
	}

	joinAccept := &ProjectJoinAcceptHandler{
		Database:   database,
		JoinSecret: joinSecret,
	}

	identity := &IdentityHandler{
		database: database,
	}

	pending := &PendingHandler{
		StorageRoot: config.Storage.RootPath,
		TempDir:     config.TempDir,
		Database:    database,
	}

	persistent := &PersistentHandler{
		Database: database,
	}

	exclusions := &ExclusionsHandler{
		Database:    database,
		StorageRoot: config.Storage.RootPath,
	}

	trash := &TrashHandler{
		Database:    database,
		StorageRoot: config.Storage.RootPath,
	}

	syncHandler := &SyncHandler{
		StorageRoot: config.Storage.RootPath,
		TempDir:     config.TempDir,
		Database:    database,
	}

	syncClient := &SyncClient{
		Database: database,
		OnProgress: func(rpID int64, phase, transport string, sent, total int64) {
			ReportTransfer(rpID, phase, transport, sent, total)
		},
	}

	// Wired after the client exists so an accepted join token can start the
	// first transfer immediately instead of waiting for the auto-sync sweep
	// (22.6-B1).
	joinAccept.SyncClient = syncClient
	// Wired after the client exists so a reconnecting owner can kick the
	// pending server->owner forward drain immediately (no waiting for the
	// periodic BridgeForwardLoop tick).
	syncHandler.SyncClient = syncClient

	discovery := NewDiscoveryManager(config.Server.Port)
	// The sync client resolves the owner's fresh LAN address by DID after a
	// stale server_url direct dial fails; no new endpoint or state map.
	syncClient.Discovery = discovery

	// The network handler signs collaborator join tokens (handleShare), so it
	// 22.11-03/F-22.11-03 (D-16 backend half): LAN peers carry this node's
	// DID so the contacts dropdown can offer add-as-contact / DID auto-cross
	// in plan 05. Read-only: a fresh instance without identity yet simply
	// announces without DID, and those peers stay listable.
	if did, err := database.GetSetting("identity_user_id"); err == nil && strings.TrimSpace(did) != "" {
		discovery.SetDID(strings.TrimSpace(did))
	}
	// Resolve the effective TLS state once at boot: the persisted tls_enabled
	// setting overrides config.yaml so the UI toggle can flip HTTPS without
	// editing the file (decision D-04). No hot-swap: the listener keeps
	// serving the current protocol until the next Start.
	effectiveTLS := config.TLS.Enabled
	if v, err := database.GetSetting("tls_enabled"); err == nil {
		effectiveTLS = v == "1"
		slog.Info("tls: settings override applied", "tls_enabled", v, "config_yaml", config.TLS.Enabled)
	} else {
		// seed: key does not exist -> persist the config.yaml value so the
		// settings table becomes the single source of truth from now on
		seed := "0"
		if config.TLS.Enabled {
			seed = "1"
		}
		_ = database.SetSetting("tls_enabled", seed)
	}

	if effectiveTLS {
		certPath, _ := resolveTLSPaths(config)
		syncClient.LocalTLSCertPath = certPath
	}

	// Phase 23.10, Capa 1: announce this node's reachable HTTP URL so peers
	// can resolve a DID to a dialable address without a project-share token.
	lanURL := ""
	if ip := getLANIP(); ip != "" {
		scheme := "http"
		if effectiveTLS {
			scheme = "https"
		}
		lanURL = fmt.Sprintf("%s://%s:%d", scheme, ip, config.Server.Port)
		discovery.SetServerURL(lanURL)
	}
	// needs joinSecret — not the gate secret. The share flow crosses instances:
	// the receiving instance POSTs the token to /api/project/join/accept, which
	// verifies with joinSecret. Handing over `secret` here made every LAN share
	// token unverifiable ("invalid token signature") while discovery still
	// listed the peer. Pinned by TestLANShareTokenAcceptedByJoinAccept.
	network := NewNetworkHandler(config.Storage.RootPath, config.Server.Port, database, joinSecret, discovery, syncClient)
	// Phase 23.10, Capa 1: identity and tailcat are created lazily (gate setup
	// runs after Start, tailcat starts on first invite), so resolve them per
	// announce instead of snapshotting at boot. Without this a node announces
	// no DID until restart, and peers can never resolve it.
	discovery.SetSelfResolver(func() (string, string, string) {
		did, _ := database.GetSetting("identity_user_id")
		// Compute the LAN URL dynamically so we never announce a stale scheme.
		// TLS state is fixed until restart, but using the network handler keeps
		// the scheme aligned with the effective runtime TLS state.
		resolvedLAN := ""
		if ip := getLANIP(); ip != "" {
			if network != nil {
				network.mu.RLock()
				resolvedLAN = network.lanURL(ip, config.Server.Port)
				network.mu.RUnlock()
			} else {
				scheme := "http"
				if effectiveTLS {
					scheme = "https"
				}
				resolvedLAN = fmt.Sprintf("%s://%s:%d", scheme, ip, config.Server.Port)
			}
		}
		return strings.TrimSpace(did), resolvedLAN, network.GetTailcatAddr()
	})
	// Announce the tailcat identity right away when one already exists; the
	// resolver keeps it fresh if the tunnel starts later.
	if tc := network.TailcatAddrForInvite(); tc != "" {
		discovery.SetTailcatAddr(tc)
	}
	invites.Network = network
	members.JoinSecret = joinSecret
	members.Port = config.Server.Port
	members.Network = network
	// 22.11-01 (D-15): the owner accept response carries the owner tunnel
	// triple resolved through the network handler.
	joinAccept.Network = network
	joinAccept.Port = config.Server.Port

	contacts := &ContactsHandler{
		Database: database,
		Network:  network,
		Port:     config.Server.Port,
	}

	inbox := &InboxHandler{
		Database: database,
	}

	// Resolve the effective TLS state once at boot: the persisted tls_enabled
	// effectiveTLS was resolved above (before announce) so the announced URL
	// uses the same scheme as the listener. Apply it to the network handler.
	if effectiveTLS {
		certPath, keyPath := resolveTLSPaths(config)
		network.ConfigureTLS(certPath, keyPath, true)
	} else {
		network.ConfigureTLS("", "", false) // clears any previous paths/flag
	}

	// Create shared auth rate limiter
	limiter := NewAuthLimiter(time.Now)

	// Sync limiter with much higher global limit for bulk transfers (LAN sync can
	// involve dozens of concurrent file downloads). Default globalMaxPerIP=30 is
	// too low; use 500 to allow large project syncs without 429 errors.
	syncLimiter := NewAuthLimiterWithGlobalLimit(time.Now, 500)

	gate := NewGateHandler(database, secret, network, limiter, effectiveTLS)

	// C-02/D-24.3-02: when no master password exists yet, surface a one-time
	// setup token at startup for initial setup from a remote address. Printed
	// once to stdout (not added to logs); stored in the settings KV. No new
	// surface, no migration.
	if _, err := database.GetMasterPassword(); err != nil {
		if token, terr := gate.EnsureSetupToken(); terr == nil && token != "" {
			fmt.Printf("EspejoSync: token de un solo uso para el alta inicial desde red: %s\n", token)
		}
	}

	// Load persisted network mode from DB.
	// LAN is the default (and the only "local" mode since Local was removed).
	// Retired tunnel modes (internet/relay) are pruned: always boot in LAN.
	if _, err := database.GetSetting("network_mode"); err == nil {
		network.EnableLANInternal()
	} else {
		// No setting stored: default to LAN immediately.
		network.EnableLANInternal()
	}

	// Tailcat auto-enable on boot: if a tailcat_key exists, start Tailcat as
	// the default fallback transport.
	// This is independent of server_mode — any instance with a Tailcat key can
	// serve as a tunnel fallback for collaborators when LAN is unavailable.
	if err := network.autoEnableTailcatIfKeyExists(); err != nil {
		slog.Warn("network: tailcat auto-enable (key-based) failed", "error", err)
	}
	// First run has no key yet: generate it and bring the tunnel up in the
	// background so the first contact invite does not need a manual
	// stop/start. Best-effort — LAN keeps working if there is no internet.
	go network.ensureTailcatIdentityAtBoot()

	// server_mode (D-23-01): preset por composición.
	// 23.1-02 (D-04): "server_mode manda en el arranque" — el rol es una
	// configuración PERSISTENTE de la instancia. El boot relee server_mode y
	// reactiva el preset (bridge + tailcat auto-start) para que un servidor
	// reiniciado siga siendo servidor: alcanzable para shares entrantes, UI
	// de hosting visible, superficies cliente ocultas. El runtime gate consulta
	// la BD en cada request (IsServerMode, ver server_mode.go) — el toggle la
	// escribe y el cambio es inmediato, sin reinicio (R1-rev 2026-10-30).
	applyServerModePreset(database, bridge, network)

	// 23.6: inbox worker drains pending_inbox with retry/backoff/TTL.
	// 23.18: deferred kinds stay parked in the single queue and are served to
	// the recipient by pull — never pushed or auto-acked by the custodian.
	// change_delta is drained to the recipient when they come online.
	inboxDeliverer := func(entry db.InboxEntry) bool {
		// 23.18 (D-06/T-23.18-05): once the owner revokes a hosted copy the
		// custodian stops serving rows addressed to that project. Skipping is
		// terminal (true) so a revoked recipient never produces a retry storm.
		// Hub commands are exempt: delete_hosted_copy must still execute, and
		// the notification itself must stay parked for the recipient to pull.
		if skipRevokedProjectDelivery(database, entry) {
			slog.Info("inbox worker: revoked project; skipping delivery",
				"id", entry.ID, "project_id", entry.ProjectID, "kind", entry.Kind, "dest_did", entry.DestDID)
			return true
		}
		// 23.18 (CR-01/T-23.18-02): authority-signed deferred rows are parked
		// for the recipient to pull. Return terminal-true to keep them off the
		// backoff path; InboxWorker skips MarkParkingDelivered for these kinds
		// so the single state='parked' serve filter keeps returning the row.
		// IsDeferredInboxKind is the one deferred-kind vocabulary (client.go).
		if IsDeferredInboxKind(entry.Kind) {
			slog.Info("inbox worker: deferred row parked for recipient pull",
				"id", entry.ID, "kind", entry.Kind, "project_id", entry.ProjectID, "dest_did", entry.DestDID)
			return true
		}
		switch entry.Kind {
		case "contact_answer":
			// The accept side answers asynchronously when the requester was
			// momentarily unreachable; the answer rides the same parking and
			// worker as every other undeliverable message (INV-06). The payload
			// carries the token and the requester address, so a retry works even
			// after the original row was deleted (reject path).
			var p struct {
				Token       string `json:"token"`
				FromURL     string `json:"from_url"`
				TcAddr      string `json:"tc_addr"`
				TcPort      int    `json:"tc_port"`
				Accepted    bool   `json:"accepted"`
				DID         string `json:"did"`
				DisplayName string `json:"display_name"`
				ServerURL   string `json:"server_url"`
				TailcatAddr string `json:"tailcat_addr"`
				TailcatPort int    `json:"tailcat_port"`
				IsServer    bool   `json:"is_server"`
			}
			if err := json.Unmarshal([]byte(entry.Payload), &p); err != nil {
				slog.Warn("inbox worker: bad contact_answer payload", "id", entry.ID, "error", err)
				return false
			}
			share := &db.IncomingShare{Token: p.Token, FromURL: p.FromURL, TcAddr: p.TcAddr, TcPort: p.TcPort}
			return contactRequestAnswerNotify(share, p.Accepted, p.DID, p.DisplayName, p.ServerURL, p.TailcatAddr, p.TailcatPort, p.IsServer)

		case "change_delta":
			// Transport only: hand the change to its recipient (project+DID).
			// The hub never decides content and never emits an approval (INV-01/02/04).
			return drainToRecipient(database, syncClient, entry)

		case "delete_hosted_copy":
			// Owner-issued command carried by the queue (D-09/D-19). The hub
			// executes the hosted-copy cleanup in server_projects.go with
			// pathguard; it is not a file push. No hub-side approval is emitted.
			return drainHostedDelete(database, entry)

		case "revoke_member":
			// Owner-issued membership fence carried by the queue (qt5
			// Task 3a). The hub executes drainRevokeMember: it marks
			// (gid, member_did) revoked or persists a tombstone. It never
			// decides content or membership itself (INV-01/02).
			return drainRevokeMember(database, entry)

		default:
			// Other transition kinds (admin_cmd, force_sync) - treat as delivered
			// to avoid dead-lettering; deferred kinds are handled by the guard
			// before this switch.
			return true
		}
	}
	inboxWorker := NewInboxWorker(database, inboxDeliverer)
	inboxWorker.Start()

	s := &Server{
		config:      config,
		database:    database,
		tlsEnabled:  effectiveTLS,
		webdav:      webdav,
		admin:       admin,
		files:       files,
		activity:    activity,
		projects:    projects,
		members:     members,
		known:       known,
		connections: connections,
		invites:     invites,
		join:        join,
		joinAccept:  joinAccept,
		contacts:    contacts,
		inbox:       inbox,
		identity:    identity,
		pending:     pending,
		persistent:  persistent,
		exclusions:  exclusions,
		trash:       trash,
		gate:        gate,
		network:     network,
		discovery:   discovery,
		sync:        syncHandler,
		syncClient:  syncClient,
		bridge:      bridge,
		joinSecret:  joinSecret,
		webFS:       webFS,
		limiter:     limiter,
		syncLimiter: syncLimiter,
		inboxWorker: inboxWorker,
	}

	return s, nil
}

// DashboardURL returns the local dashboard URL with the scheme that matches
// the effective TLS state resolved at boot (https when tls_enabled, http
// otherwise). main.go uses it before Start() to open the browser.
func (s *Server) DashboardURL() string {
	scheme := "http"
	if s.tlsEnabled {
		scheme = "https"
	}
	return fmt.Sprintf("%s://localhost:%d/", scheme, s.config.Server.Port)
}

// TLSEnabled reports whether the server is configured to serve HTTPS.
func (s *Server) TLSEnabled() bool { return s.tlsEnabled }

// IsServerMode reports whether this instance is running in server mode.
// R1-rev (2026-10-30): the persisted server_mode setting is the single source
// of truth — read per request, so the explicit toggle applies without restart.
func (s *Server) IsServerMode() bool {
	return IsServerMode(s.database)
}

// IsHeadlessMode reports whether this instance should run without opening the browser.
// Decoupled from server_mode: headless is opt-in via headless_mode setting or --headless flag.
func (s *Server) IsHeadlessMode(cliFlag bool) bool {
	return IsHeadlessMode(s.database, cliFlag)
}

// RunDBIntegrityCheck runs the DB integrity check in the background and caches
// the report. Real implementation in dbintegrity.go (Task 2).
func (s *Server) RunDBIntegrityCheck() {
	go func() {
		rep := RunDBIntegrityCheck(s.database)
		s.lastIntegrityReport = &rep
		if rep.HasFindings() {
			slog.Warn("db-integrity: hallazgos", "count", len(rep.Findings))
		} else {
			slog.Info("db-integrity: sin hallazgos")
		}
	}()
}

func (s *Server) Start() error {
	// Start UDP discovery for LAN peer finding
	go s.discovery.Start()

	// Trash sweep: an owner delete parks the collaborator's file for 7 days,
	// then the bytes go away from both the database and the disk.
	go TrashPurgeLoop(s.database)
	// Content-store GC: borra blobs no referenciados (ref_count=0) sin bloquear.
	go ContentStorePurgeLoop(s.database, filepath.Dir(s.config.Storage.RootPath))

	// 22.6-B3: remote projects that a failed join left behind with no name and
	// nothing to sync into are swept at startup and once a day. Rows that can
	// still be named are repaired by the next sync instead, never deleted.
	go s.OrphanPurgeLoop()

	// Check de integridad de BD (F-23-01): no bloqueante, report-only.
	// La implementación real de RunDBIntegrityCheck vive en dbintegrity.go (Task 2).
	go s.RunDBIntegrityCheck()

	// Store-and-forward bridge loops: forward queued pushes to owners and
	// keep mirror mirrors fresh. No-ops when the node has no bridge projects.
	// AutoSyncLoop is what makes a newly accepted project transfer itself
	// instead of waiting for the user to press "Actualizar" (22.6-B1).
	if s.syncClient != nil {
		s.bridgeCtx, s.bridgeStop = context.WithCancel(context.Background())
		go s.syncClient.BridgeForwardLoop(s.bridgeCtx, 60*time.Second, 10)
		go s.syncClient.BridgePullLoop(s.bridgeCtx, 60*time.Second)
		go s.syncClient.AutoSyncLoop(s.bridgeCtx, GetAutoSyncIntervalFromSettings(s.database))
	}

	// Server-pending retry ticker: re-attempt force-push to bridge every 2 min
	// with exponential backoff (parkingBackoff 30s→1h). Runs only in owner mode.
	s.serverPendingStop = make(chan struct{})
	s.serverPendingTicker = time.NewTicker(2 * time.Minute)
	go s.retryServerPending()

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		return err
	}

	handler := CORS(Logging(mux))

	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)

	if s.tlsEnabled {
		certPath, keyPath := resolveTLSPaths(s.config)
		// Always generate a self-signed pair when the files are missing. TLS
		// can be switched on from the UI (settings tls_enabled=1), so the next
		// boot must never fail-start because of cert files the operator had to
		// create by hand. Operator-provided files (config.yaml custom paths or
		// /api/network/tls/custom) are left untouched when present.
		generated, err := ensureSelfSignedCert(certPath, keyPath)
		if err != nil {
			return fmt.Errorf("tls: certificate generation failed: %w", err)
		}
		if generated {
			slog.Warn("tls: certificate files missing, generated a self-signed pair", "cert", certPath, "key", keyPath)
		}
		s.network.SetTLSActive(true)
		go s.network.MaybeInstallCA(certPath)
		slog.Info("espejosync starting (TLS)", "addr", addr, "version", Version)
		slog.Info("dashboard ready", "url", fmt.Sprintf("https://localhost:%d/", s.config.Server.Port))
		slog.Info("webdav ready", "url", fmt.Sprintf("https://localhost:%d/webdav/", s.config.Server.Port))
		// Start server in goroutine; wait for socket to accept connections before marking ready
		errCh := make(chan error, 1)
		go func() {
			errCh <- http.ListenAndServeTLS(addr, certPath, keyPath, handler)
		}()
		s.waitForHTTPReady(addr)
		// Warm-up: pre-establish connections and compute manifests in background
		go s.warmUpConnections()
		return <-errCh
	}

	slog.Info("espejosync starting", "addr", addr, "version", Version)
	slog.Info("dashboard ready", "url", fmt.Sprintf("http://localhost:%d/", s.config.Server.Port))
	slog.Info("webdav ready", "url", fmt.Sprintf("http://localhost:%d/webdav/", s.config.Server.Port))
	// Start server in goroutine; wait for socket to accept connections before marking ready
	errCh := make(chan error, 1)
	go func() {
		errCh <- http.ListenAndServe(addr, handler)
	}()
	s.waitForHTTPReady(addr)
	// Warm-up: pre-establish connections and compute manifests in background
	go s.warmUpConnections()
	return <-errCh
}

// Stop shuts down background workers and closes the database. It is idempotent:
// tray "Salir" and main's deferred stopServer can both reach it without
// double-closing channels or panicking on an already-closed database.
func (s *Server) Stop() error {
	s.stopOnce.Do(func() {
		s.stopErr = s.stop()
	})
	return s.stopErr
}

func (s *Server) stop() error {
	if s.inboxWorker != nil {
		s.inboxWorker.Stop()
	}
	if s.discovery != nil {
		s.discovery.Stop()
	}
	if s.bridgeStop != nil {
		s.bridgeStop()
	}
	if s.serverPendingTicker != nil {
		s.serverPendingTicker.Stop()
	}
	if s.serverPendingStop != nil {
		close(s.serverPendingStop)
	}
	if s.limiter != nil {
		s.limiter.Stop()
	}
	if s.syncLimiter != nil {
		s.syncLimiter.Stop()
	}
	if s.network != nil {
		s.network.Stop()
		// Best-effort UPnP cleanup for App UI port
		// Stop the embedded Tailcat tunnel before closing the database so no
		// WireGuard/netstack goroutine outlives the server; nil-safe and called
		// once via stopOnce, and tailcat.Stop returns early when not running (D-07).
		if s.network.tailcat != nil {
			s.network.tailcat.Stop()
		}
	}
	if s.database != nil {
		return s.database.Close()
	}
	return nil
}

// retryServerPending re-attempts server_pending force-push to bridge with
// exponential backoff (parkingBackoff 30s→1h). Runs every 2 minutes.
func (s *Server) retryServerPending() {
	if s.syncClient == nil {
		return
	}
	// Run once immediately
	s.retryServerPendingOnce()
	for {
		select {
		case <-s.serverPendingStop:
			return
		case <-s.serverPendingTicker.C:
			s.retryServerPendingOnce()
		}
	}
}

// retryServerPendingOnce processes all due server_pending entries once.
func (s *Server) retryServerPendingOnce() {
	if s.database == nil || s.syncClient == nil {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := s.database.Query(
		`SELECT id, project_id, legacy_id, payload, attempts, next_retry_at, expires_at, state
		 FROM parking
		WHERE source = 'server_pending'
		  AND state = 'parked'
		  AND datetime(expires_at) > datetime(?)
		  AND datetime(next_retry_at) <= datetime(?)
		ORDER BY datetime(next_retry_at) ASC`,
		now, now,
	)
	if err != nil {
		slog.Warn("retryServerPending: query failed", "error", err)
		return
	}
	defer rows.Close()

	type pendingItem struct {
		id           int64
		projectID    int64
		memberUserID int64
		payload      string
		attempts     int
		nextRetryAt  string
		expiresAt    string
		state        string
	}
	var items []pendingItem
	for rows.Next() {
		var item pendingItem
		if err := rows.Scan(&item.id, &item.projectID, &item.memberUserID, &item.payload, &item.attempts, &item.nextRetryAt, &item.expiresAt, &item.state); err != nil {
			continue
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return
	}

	slog.Info("retryServerPending: processing", "count", len(items))

	for _, item := range items {
		// Get project to find bridge
		project, err := s.database.GetProjectByID(item.projectID)
		if err != nil {
			slog.Warn("retryServerPending: project not found", "project_id", item.projectID, "error", err)
			continue
		}
		if project.BridgeNodeID == nil {
			// No bridge configured, mark as expired or just reschedule
			slog.Info("retryServerPending: no bridge configured, rescheduling", "id", item.id)
			backoff := parkingBackoff(item.attempts)
			next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
			_ = s.database.IncrementParkingAttempt(item.id, "server_pending", next)
			continue
		}

		// Find bridge remote project
		bridgeRPs, err := s.database.ListRemoteProjectsByOwner(project.OwnerID, 1)
		if err != nil {
			slog.Warn("retryServerPending: bridge RP lookup failed", "project_id", item.projectID, "error", err)
			continue
		}
		var bridgeRP *db.RemoteProject
		for _, rp := range bridgeRPs {
			if rp.ProjectID == project.ID && rp.RevokedAt == nil {
				bridgeRP = &rp
				break
			}
		}
		if bridgeRP == nil {
			// An unreachable/missing bridge must not leave the row parked with a
			// past next_retry_at (hot loop with no attempt counter and no TTL).
			// Reschedule it with the same backoff used for every other failure.
			slog.Warn("retryServerPending: no bridge RP found, rescheduling", "project_id", item.projectID)
			backoff := parkingBackoff(item.attempts)
			next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
			_ = s.database.IncrementParkingAttempt(item.id, "server_pending", next)
			continue
		}

		// Parse payload to get paths
		var serverPayload struct {
			BridgeQueueID int64    `json:"bridge_queue_id"`
			Paths         []string `json:"paths"`
		}
		if err := json.Unmarshal([]byte(item.payload), &serverPayload); err != nil {
			slog.Warn("retryServerPending: invalid payload", "id", item.id, "error", err)
			continue
		}

		// Build manifest and ops for the paths
		projectDir := projectDirFor(project, s.config.Storage.RootPath)
		baseStr, _ := s.database.GetProjectManifestCache(project.ID)
		baseline, _ := sync.LoadManifest(baseStr)
		manifest, merr := sync.ComputeManifestCached(projectDir, baseline)
		if merr != nil {
			slog.Warn("retryServerPending: manifest compute failed", "project_id", project.ID, "error", merr)
			continue
		}
		s.database.SetProjectManifestCache(project.ID, manifest.Marshal())
		ops := sync.ComputeDelta(manifest, baseline)
		// Filter ops to only allowed paths
		allowedSet := make(map[string]bool, len(serverPayload.Paths))
		for _, p := range serverPayload.Paths {
			allowedSet[p] = true
		}
		filteredOps := make([]sync.Op, 0, len(ops))
		for _, op := range ops {
			if allowedSet[op.Path] {
				filteredOps = append(filteredOps, op)
			}
		}
		if len(filteredOps) == 0 {
			// No changes to push, ack the entry
			slog.Info("retryServerPending: no ops to push, acking", "id", item.id)
			_ = s.database.DeleteParkingRow(item.id, "server_pending")
			continue
		}

		// Prepare multipart request to bridge
		opsJSON, _ := json.Marshal(filteredOps)
		manifestJSON := manifest.Marshal()

		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
		mw.WriteField("target_user_id", strconv.FormatInt(item.memberUserID, 10))
		mw.WriteField("manifest", manifestJSON)
		mw.WriteField("ops", string(opsJSON))

		// Stage files for upload/move ops
		for _, op := range filteredOps {
			if op.Type == "upload" || op.Type == "move" {
				src := filepath.Join(projectDir, filepath.FromSlash(op.Path))
				f, ferr := os.Open(src)
				if ferr != nil {
					slog.Warn("retryServerPending: failed to open file", "path", op.Path, "error", ferr)
					continue
				}
				part, perr := mw.CreateFormFile(op.Path, filepath.Base(op.Path))
				if perr != nil {
					f.Close()
					slog.Warn("retryServerPending: failed to create form part", "path", op.Path, "error", perr)
					continue
				}
				if _, cerr := io.Copy(part, f); cerr != nil {
					f.Close()
					slog.Warn("retryServerPending: failed to copy file", "path", op.Path, "error", cerr)
					continue
				}
				f.Close()
			}
		}
		mw.Close()

		// Send to bridge
		url := strings.TrimSuffix(bridgeRP.ServerURL, "/") + "/api/bridge/force-push"
		reqFactory := func() (*http.Request, error) {
			req, err := http.NewRequest("POST", url, bytes.NewReader(body.Bytes()))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", mw.FormDataContentType())
			req.SetBasicAuth(bridgeRP.Username, bridgeRP.Password)
			return req, nil
		}

		client := s.syncClient.clientFor(bridgeRP, false)
		resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
		if err != nil {
			slog.Error("retryServerPending: bridge force-push failed", "id", item.id, "error", err)
			backoff := parkingBackoff(item.attempts)
			next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
			_ = s.database.IncrementParkingAttempt(item.id, "server_pending", next)
			continue
		}
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			// Success: ack (delete) the server_pending entry
			slog.Info("retryServerPending: force-push succeeded, acking", "id", item.id)
			_ = s.database.DeleteParkingRow(item.id, "server_pending")
		} else {
			slog.Warn("retryServerPending: bridge force-push rejected", "id", item.id, "status", resp.StatusCode, "body", string(respBody))
			backoff := parkingBackoff(item.attempts)
			next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
			_ = s.database.IncrementParkingAttempt(item.id, "server_pending", next)
		}
	}
}

// waitForHTTPReady polls the HTTP address until a TCP connection succeeds,
// indicating the server is accepting connections. This ensures /api/health
// returns 200 only when the UI can actually reach the server.
func (s *Server) waitForHTTPReady(addr string) {
	for i := 0; i < 50; i++ { // up to ~5s
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			s.httpReady.Store(true)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Fallback: mark ready anyway to avoid permanent degraded state
	s.httpReady.Store(true)
	slog.Warn("HTTP server readiness timeout, marking ready anyway", "addr", addr)
}

// warmUpConnections runs in the background after the server is ready to
// pre-establish Tailcat connections for remote projects and pre-compute
// manifests. This eliminates the "first request is slow" warm-up effect.
func (s *Server) warmUpConnections() {
	// Small delay to let the server fully settle
	time.Sleep(2 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Pre-establish Tailcat connections for all remote projects that have them
	if s.syncClient != nil {
		remotes, err := s.database.ListRemoteProjects()
		if err == nil {
			for _, rp := range remotes {
				if rp.TailcatAddr != "" && rp.RevokedAt == nil {
					slog.Debug("warm-up: pre-dialing Tailcat", "addr", rp.TailcatAddr, "project", rp.ProjectName)
					// Access the internal tailcat client map via a helper
					_ = s.syncClient.PrewarmTailcat(ctx, rp.TailcatAddr, rp.TailcatPort)
				}
			}
		}
	}

	// 2. Pre-compute manifests for all local projects (owner's own projects)
	// Note: ListProjects requires a userID; we skip this for now and let
	// the first request compute the manifest. The Tailcat pre-dial is the
	// main warm-up benefit.

	// 3. Reset failed bridge queue items for retry (transient failures)
	if s.syncClient != nil {
		reset, err := s.database.ResetFailedBridgeItems(10)
		if err == nil && reset > 0 {
			slog.Info("warm-up: reset failed bridge items for retry", "count", reset)
		}
	}
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, s.webFS, "web/index.html")
}

func (s *Server) handleGatePage(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, s.webFS, "web/gate.html")
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(gateCookieName)
	unlocked := err == nil && s.gate.validateGateCookie(cookie.Value)
	if !unlocked {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.ServeFileFS(w, r, s.webFS, "web/index.html")
}

// writeJSONError writes an escaped-JSON error body so the message always
// survives to the frontend (http.Error interpolates raw strings, which
// corrupts the JSON when the text contains quotes and hides the real cause).
func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// isOwnerOnline checks if the owner of a project has been active recently
// (within 5 minutes). Used by the inbox worker to decide whether to drain
// change_delta entries or re-queue them for later.
func isOwnerOnline(database *db.Database, projectID int64) (bool, error) {
	// Check remote_projects for recent activity (last_seen_at within 5 min)
	// This mirrors the presence logic in the frontend (D-23-28).
	row := database.QueryRow(
		`SELECT last_seen_at FROM remote_projects WHERE project_id = ? AND revoked_at IS NULL`,
		projectID,
	)
	var lastSeen sql.NullTime
	if err := row.Scan(&lastSeen); err != nil {
		if err == sql.ErrNoRows {
			slog.Debug("isOwnerOnline", "project_id", projectID, "online", false)
			return false, nil
		}
		slog.Warn("isOwnerOnline: scan failed", "project_id", projectID, "error", err)
		return false, err
	}
	if !lastSeen.Valid {
		slog.Debug("isOwnerOnline", "project_id", projectID, "online", false)
		return false, nil
	}
	online := time.Since(lastSeen.Time) <= 5*time.Minute
	slog.Debug("isOwnerOnline", "project_id", projectID, "online", online)
	return online, nil
}

// isRemoteProjectOnline is the row-scoped presence form (SC3): it queries
// last_seen_at by remote row id for the exact row drainToRecipient
// resolved, so a same-int homonym's presence never stands in for it. The
// int-keyed isOwnerOnline above is kept unchanged for its other callers.
func isRemoteProjectOnline(database *db.Database, remoteProjectID int64) (bool, error) {
	row := database.QueryRow(
		`SELECT last_seen_at FROM remote_projects WHERE id = ? AND revoked_at IS NULL`,
		remoteProjectID,
	)
	var lastSeen sql.NullTime
	if err := row.Scan(&lastSeen); err != nil {
		if err == sql.ErrNoRows {
			slog.Debug("isRemoteProjectOnline", "remote_project_id", remoteProjectID, "online", false)
			return false, nil
		}
		slog.Warn("isRemoteProjectOnline: scan failed", "remote_project_id", remoteProjectID, "error", err)
		return false, err
	}
	if !lastSeen.Valid {
		slog.Debug("isRemoteProjectOnline", "remote_project_id", remoteProjectID, "online", false)
		return false, nil
	}
	online := time.Since(lastSeen.Time) <= 5*time.Minute
	slog.Debug("isRemoteProjectOnline", "remote_project_id", remoteProjectID, "online", online)
	return online, nil
}

// boundOwnerDIDForRemote returns the owner DID bound to one remote row:
// the global-keyed binding when the row carries a gid (never an int
// fallback, so a same-int homonym cannot corroborate), else the legacy
// int-keyed binding.
func boundOwnerDIDForRemote(database *db.Database, rp *db.RemoteProject) string {
	if database == nil || rp == nil {
		return ""
	}
	if gid := strings.TrimSpace(rp.GlobalProjectID); gid != "" {
		if did, err := database.GetHostedProjectOwnerDIDGlobal(gid); err == nil {
			return strings.TrimSpace(did)
		}
		return ""
	}
	did, err := database.GetHostedProjectOwnerDID(rp.ProjectID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(did)
}

// resolveDrainRecipient picks the single remote row a change_delta may be
// pushed to (SC3). With a gid it resolves by gid only, fenced by
// rp.ProjectID == projectID. Without one, exactly one live candidate row
// for the int keeps today's behaviour; with several candidates the DestDID
// must corroborate exactly one row's bound owner DID. Zero or ambiguous
// candidates return nil so the drain refuses instead of misrouting.
func resolveDrainRecipient(database *db.Database, projectID int64, gid, destDID string) *db.RemoteProject {
	if gid = strings.TrimSpace(gid); gid != "" {
		rp, err := database.GetRemoteProjectByGlobalID(gid)
		if err != nil || rp == nil || rp.RevokedAt != nil || rp.ProjectID != projectID {
			return nil
		}
		return rp
	}
	all, err := database.ListRemoteProjects()
	if err != nil {
		return nil
	}
	var candidates []*db.RemoteProject
	for i := range all {
		if all[i].ProjectID == projectID && all[i].RevokedAt == nil {
			candidates = append(candidates, &all[i])
		}
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	if len(candidates) == 0 || strings.TrimSpace(destDID) == "" {
		return nil
	}
	var matched []*db.RemoteProject
	for _, rp := range candidates {
		ownerDID := boundOwnerDIDForRemote(database, rp)
		if ownerDID != "" && strings.EqualFold(normalizeInviteDID(ownerDID), normalizeInviteDID(destDID)) {
			matched = append(matched, rp)
		}
	}
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}

// drainToRecipient transports a change_delta to its recipient, addressed by
// project_id + dest_did (D-01). It never decides on content, writes an approval
// state or exposes an approval handler — the authority alone arbitrates
// (INV-01/02/04, D-05/D-08). Returns true when the hand-off succeeded, false to
// retry with the existing backoff.
//
// Full flow (D-05): A -> hub (parked) -> authority (decides) -> hub -> B.
// This function is only the transport leg: the hub never delivers A -> B
// directly and is never the author of a change. The row stays parked until the
// authority arbitrates; the server-mode mirror in client_sync.go runs after
// that decision, never in its place (Open Q6).
func drainToRecipient(database *db.Database, syncClient *SyncClient, entry db.InboxEntry) bool {
	// Parse the payload with Changes field (plus ProjectID, MemberDID, FromName)
	var payload struct {
		ProjectID       int64                    `json:"project_id"`
		GlobalProjectID string                   `json:"global_project_id"`
		MemberDID       string                   `json:"member_did"`
		FromName        string                   `json:"from_name"`
		Changes         []map[string]interface{} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(entry.Payload), &payload); err != nil {
		slog.Warn("inbox worker: bad change_delta payload", "id", entry.ID, "error", err)
		return false
	}
	projectID := payload.ProjectID
	if projectID == 0 {
		projectID = entry.ProjectID
	}
	// The fixed address travels on the row; older rows fall back to the payload
	// member DID so in-flight shipments are not lost by the migration.
	destDID := entry.DestDID
	if destDID == "" {
		destDID = payload.MemberDID
	}
	slog.Debug("drain: payload parsed", "id", entry.ID, "project_id", projectID, "dest_did", destDID, "actor", entry.Actor, "stored_changes", len(payload.Changes))
	if projectID == 0 {
		slog.Warn("inbox worker: change_delta missing project_id", "id", entry.ID)
		return false
	}

	// Length guard: nothing to transport. The row is still handed off to the
	// recipient by the worker, which keeps it until the ack.
	if len(payload.Changes) == 0 {
		slog.Info("inbox worker: change_delta has empty changes array, treating as delivered", "id", entry.ID, "project_id", projectID, "dest_did", destDID)
		return true
	}

	// SC3: resolve the recipient row by gid/DestDID before any push. An
	// unresolved or ambiguous same-int routing refuses (false -> retry
	// with the existing backoff) instead of pushing against an arbitrary
	// same-int row.
	rp := resolveDrainRecipient(database, projectID, payload.GlobalProjectID, destDID)
	if rp == nil {
		slog.Warn("inbox worker: ambiguous or unresolved change_delta recipient, refusing", "project_id", projectID, "dest_did", destDID, "global_project_id", strings.TrimSpace(payload.GlobalProjectID))
		return false
	}

	// Presence is advisory: last_seen_at only moves on a successful exchange,
	// so gating the retry on it would deadlock the queue until some other
	// traffic refreshes it. Try the push; a real failure re-queues below.
	// SC3: presence is read for the resolved row only.
	online, err := isRemoteProjectOnline(database, int64(rp.ID))
	if err != nil {
		slog.Warn("inbox worker: isRemoteProjectOnline failed", "project_id", projectID, "remote_project_id", rp.ID, "error", err)
	} else if !online {
		slog.Info("inbox worker: recipient marked offline, attempting push anyway", "project_id", projectID, "dest_did", destDID)
	}

	// Re-compute the delta and push to the recipient using the existing
	// PushChanges logic. Mirror the direct handler: if direct fails and a
	// Tailcat address is configured, retry through the tunnel before parking again.
	count, err := syncClient.PushChanges(rp)
	if err != nil && errors.Is(err, errTunnelExhausted) {
		// The dial already tried LAN, DID-resolved LAN and the tunnel. Do not
		// redial a dead tunnel; the honest failure is logged by dialTailcat.
		slog.Info("inbox worker: tunnel fallback already tried; LAN unavailable", "project_id", projectID)
	} else if err != nil && rp.TailcatAddr != "" && isDialFailure(err) {
		slog.Info("inbox worker: direct dial failed, retrying via Tailcat", "project_id", projectID)
		count, err = syncClient.PushChangesWithTunnel(rp)
	}
	if err != nil {
		slog.Warn("inbox worker: failed to push change_delta to recipient", "project_id", projectID, "dest_did", destDID, "error", err)
		return false
	}

	// Update last_seen_at on the remote project
	if err := database.TouchRemoteProjectLastSeen(int64(rp.ID)); err != nil {
		slog.Warn("inbox worker: failed to touch last_seen_at", "rp_id", rp.ID, "error", err)
	}

	slog.Info("inbox worker: change_delta drained to recipient", "project_id", projectID, "dest_did", destDID, "count", count, "stored_changes", len(payload.Changes))
	return true
}

func applyServerModePreset(database *db.Database, bridge *BridgeHandler, network *NetworkHandler) bool {
	if v, _ := database.GetSetting("server_mode"); v != "1" {
		return false
	}
	slog.Info("server_mode: preset activo (bridge+tailcat)")
	tlsOn := false
	if tv, _ := database.GetSetting("tls_enabled"); tv == "1" {
		tlsOn = true
	}
	hasReach := false
	if tk, _ := database.GetSetting("tailcat_key"); tk != "" {
		hasReach = true
	}
	if _, err := database.GetSetting("sync_toast_silenced"); err != nil {
		_ = database.SetSetting("sync_toast_silenced", "1")
	}
	if bridge != nil {
		bridge.BridgeEnabled = true
	}
	// Auto-start Tailcat in server mode (D-10) so the server is reachable
	// via tunnel without manual configuration. Best-effort: failures are
	// only warned, the server boots either way.
	if network != nil {
		network.mu.Lock()
		if err := network.autoEnableTailcatLocked(); err != nil {
			slog.Warn("server_mode: tailcat auto-start failed", "error", err)
		} else {
			slog.Info("server_mode: tailcat auto-started", "addr", network.status.TailcatAddr)
			hasReach = true
		}
		network.mu.Unlock()
	}
	if !tlsOn && !hasReach {
		slog.Warn("server_mode: sin TLS ni camino de reachability configurado")
	}
	return true
}

// ResolveDataRoot resolves the data root path using the priority:
// CLI flag → settings KV server_data_dir → platform default (packaged
// installs only: .app bundle / AppImage, 24.16-01) → folder beside exe →
// ./data fallback.
// Exported (24.15-10, G-24.15-4B) so main()'s boot resolves through this single
// tested path with exeDir derived from os.Executable() instead of hand-rolling
// an invocation-dependent resolution.
func ResolveDataRoot(cliFlag string, db *db.Database, exeDir string) (string, error) {
	if cliFlag != "" {
		return cliFlag, nil
	}
	if db != nil {
		if v, err := db.GetSetting("server_data_dir"); err == nil && strings.TrimSpace(v) != "" {
			return v, nil
		}
	}
	if exeDir != "" && exeDir != "." {
		// Packaged installs (24.16-01, D-24.16-03) never keep data beside
		// the executable: a .app bundle is signed and an AppImage mount is
		// ephemeral. The platform default wins over exeDir here; on flat
		// binaries PlatformDataRoot returns "" and beside-exe is unchanged.
		if platformRoot := PlatformDataRoot(exeDir); platformRoot != "" {
			return platformRoot, nil
		}
		return exeDir, nil
	}
	return "./data", nil
}

// resolveDataPaths derives all data-root subpaths from the data root.
func resolveDataPaths(dataRoot string) (dbPath, storageRoot, logDir, tempDir string) {
	dbPath = filepath.Join(dataRoot, "database", "espejosync.db")
	storageRoot = filepath.Join(dataRoot, "storage")
	logDir = filepath.Join(dataRoot, "logs")
	tempDir = filepath.Join(dataRoot, "temp")
	return
}
