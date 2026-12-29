package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	stdSync "sync"

	"espejosync/internal/db"
	"espejosync/internal/sync"

	"github.com/tailscale/tailcat"
)

// SyncClient drives the collaborator side of the delta sync: it submits local
// changes to the owner (/api/sync/push) and pulls the owner's tree down
// (/api/sync/pull + /api/sync/file). Authentication uses the collaborator
// credentials stored in remote_projects (Basic auth).
//
// Large files (RP-01): uploads above sync.LargeFileThreshold travel through
// the resumable chunk protocol (/api/sync/upload/*); everything else keeps
// using the single multipart push capped at 512 MB.
// pullBackoffState tracks per-project exponential backoff for BridgePullLoop.
type pullBackoffState struct {
	lastTry time.Time
	delay   time.Duration // current delay: 0 on success, 1m→2m→4m→...→30m on failure
}

const bridgePullMaxBackoff = 30 * time.Minute

type SyncClient struct {
	Database    *db.Database
	StorageRoot string
	TempDir     string
	HTTPTimeout time.Duration

	// Discovery resolves the owner's fresh LAN address from its announced
	// DID when the stored server_url points at an old DHCP lease. Nil-safe:
	// callers that do not have a discovery manager keep the original routing.
	Discovery *DiscoveryManager

	// OnProgress, when set, receives transfer progress for UI reporting:
	// phase is "push" or "pull", transport is "p2p" or "http" ("http" for
	// pulls), sent/total are bytes of the current file (total <= 0 unknown).
	OnProgress func(rpID int64, phase, transport string, sent, total int64)

	// bridgePullBackoff tracks per-project backoff state for BridgePullLoop.
	// Only accessed from the single BridgePullLoop goroutine — no mutex needed.
	bridgePullBackoff map[int64]pullBackoffState

	// bridgeAuthFailed marks remote rows whose stored credentials the owner
	// rejected with 401 (F-05). Same single-goroutine discipline as
	// bridgePullBackoff; the value is the first-rejection time. Surfaced via
	// BridgeNeedsAuth, cleared on success or credential refresh.
	bridgeAuthFailed map[int64]time.Time

	// tailcatClients caches lazily-started tailcat clients per owner address
	// so all HTTP transports of a project reuse one tunnel. Guarded by
	// tailcatMu.
	tailcatMu      stdSync.Mutex
	tailcatClients map[string]*tailcat.Client

	// tailcatDial replaces the tunnel dial in tests so the fallback can be
	// exercised without a real relay. Production leaves it nil.
	tailcatDial func(ctx context.Context, client *tailcat.Client, port uint16) (net.Conn, error)

	// tailcatDialIdentity reports the single Tailcat identity dialed by the
	// tunnel fallback. Production leaves it nil; regressions record it to
	// prove the custodian is the only dial destination (INV-14).
	tailcatDialIdentity func(addr string, port uint16)

	// directDial replaces the LAN TCP dial in tests so the order and elapsed
	// time of the direct and DID-resolved probes can be asserted without real
	// sockets. Production leaves it nil.
	directDial func(ctx context.Context, network, addr string) (net.Conn, error)

	// pullNow carries remote-project ids that must be pulled the moment the
	// auto-sync loop is free — an invite or share link was just accepted, so
	// the first transfer must not wait for the user to press anything.
	// Buffered and non-blocking on the caller's side.
	pullNow chan int64

	// autoSyncBackoff tracks per-project retry delay for AutoSyncLoop so an
	// offline owner is not retried on every sweep.
	autoSyncBackoff map[int64]pullBackoffState

	// workspaceWatchers and workspaceDrafts belong to the single AutoSyncLoop
	// goroutine (same discipline as autoSyncBackoff): no second timer, no new
	// queue. workspaceDraftCount is published under workspaceMu so the gated
	// HTTP handler can read a snapshot without racing the loop.
	workspaceWatchers   map[int64]*sync.WorkspaceWatcher
	workspaceDrafts     map[int64]map[string]string
	workspaceMu         stdSync.RWMutex
	workspaceDraftCount map[int64]int

	// lastSweepAt / lastSweepInterval record the most recent sweep and the
	// interval the loop is currently applying. Published under workspaceMu
	// so the gated HTTP handler can read a snapshot without racing the loop.
	lastSweepAt       time.Time
	lastSweepInterval time.Duration

	// pulling guards against two concurrent pulls of the same remote project.
	// The auto-sync loop and a user pressing "Actualizar" would otherwise
	// interleave two applies over the same local folder.
	pullMu  stdSync.Mutex
	pulling map[int64]struct{}

	// bridgeForwardMu serializes forwardBridgeQueues so a kick from a
	// reconnecting owner cannot run concurrently with BridgeForwardLoop.
	bridgeForwardMu stdSync.Mutex

	// lastCollaboratorChanges holds the collaborator pending changes delivered
	// by the custodian in the most recent PullChanges response. Set by
	// PullChanges, read by handleRemoteProjectPull to surface them in the
	// owner's pull response HTTP body.
	lastCollaboratorChanges []map[string]interface{}
}

// RequestImmediatePull asks the auto-sync loop to pull rpID as soon as it is
// free. It never blocks: if the loop is not running (or is mid-transfer on
// another project) the id is buffered, and the periodic sweep is the backstop.
func (c *SyncClient) RequestImmediatePull(rpID int64) {
	if c == nil || rpID <= 0 {
		return
	}
	if c.pullNow == nil {
		// Loop not started: nothing to signal. The next AutoSyncLoop sweep
		// picks the project up anyway.
		return
	}
	select {
	case c.pullNow <- rpID:
	default:
		slog.Debug("auto-sync: immediate pull queue full, will fall back to the periodic sweep", "rp_id", rpID)
	}
}

// RequestImmediatePullForProject wakes auto-sync for every remote row that
// tracks the given local project. Used by push-received completion paths.
// projectID is the LOCAL project id that received the push; match remote rows by
// GlobalProjectID (remote ProjectID is a different namespace). No numeric
// fallback is used across namespaces.
func (c *SyncClient) RequestImmediatePullForProject(projectID int64) {
	if c == nil || c.Database == nil || projectID <= 0 {
		return
	}
	globalID, err := c.Database.GetProjectGlobalID(projectID)
	if err != nil || strings.TrimSpace(globalID) == "" {
		return
	}
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		return
	}
	for i := range rps {
		if strings.TrimSpace(rps[i].GlobalProjectID) == globalID {
			c.RequestImmediatePull(int64(rps[i].ID))
		}
	}
}

// RequestImmediatePullForGlobalProject wakes auto-sync for every remote row
// whose stable global identity equals gid. Used by the hosted-push path,
// where the identity actually resolved for the push is the hosted project's
// gid — which differs from the custodian's same-int canonical-copy project
// gid, so RequestImmediatePullForProject(projectID) can never match it
// (WR-02, 25.5 review). No numeric fallback across namespaces.
func (c *SyncClient) RequestImmediatePullForGlobalProject(gid string) {
	gid = strings.TrimSpace(gid)
	if c == nil || c.Database == nil || gid == "" {
		return
	}
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		return
	}
	for i := range rps {
		if strings.TrimSpace(rps[i].GlobalProjectID) == gid {
			c.RequestImmediatePull(int64(rps[i].ID))
		}
	}
}

// beginPull claims rpID for an in-flight pull. It reports false when another
// pull of the same project is already running. Nil-safe: an instance with no
// sync client has nothing pulling, so everything is free.
func (c *SyncClient) beginPull(rpID int64) bool {
	if c == nil {
		return true
	}
	c.pullMu.Lock()
	defer c.pullMu.Unlock()
	if c.pulling == nil {
		c.pulling = map[int64]struct{}{}
	}
	if _, busy := c.pulling[rpID]; busy {
		return false
	}
	c.pulling[rpID] = struct{}{}
	return true
}

func (c *SyncClient) endPull(rpID int64) {
	if c == nil {
		return
	}
	c.pullMu.Lock()
	delete(c.pulling, rpID)
	c.pullMu.Unlock()
}

// IsDeferredInboxKind reports whether kind is a row the custodian parks for
// the recipient to pull (23.18: project_invite, contact_request,
// hosted_copy_revoked and the member_added notice). These rows travel through
// the existing /api/sync/inbox fetch and the single renderParkingEntry
// projection — there is no second renderer, endpoint or pull loop for them
// (INV-05/06/18).
func IsDeferredInboxKind(kind string) bool {
	switch kind {
	case "contact_request", "project_invite", "hosted_copy_revoked", "member_added", "member_revoked":
		return true
	default:
		return false
	}
}

// ImportDeferredInboxEntries folds deferred rows fetched from the custodian's
// /api/sync/inbox into this node's pending panel through the single parking
// writer. It is idempotent: the signed token (or, for a token-less revoke
// notice, the payload itself) is the dedupe identity, and the marker lives in
// the settings KV so a row deleted on ack is never resurrected by a later pull.
// Returns the number of rows newly imported; a DB failure on one row never
// blocks the others (best-effort, like the rest of the pull tail).
func (c *SyncClient) ImportDeferredInboxEntries(entries []db.InboxEntry) int {
	if c == nil || c.Database == nil {
		return 0
	}
	imported := 0
	for _, e := range entries {
		if !IsDeferredInboxKind(e.Kind) {
			continue
		}
		// member_added is directed at the project owner (PRODUCT deferred
		// delivery 5); origin_did names the JOINING member, so the generic
		// recipient derivation below would resolve to the subject itself.
		// Never park it as an inbox row: on the owner's own node it instead
		// materializes the membership (contact + approved remote member),
		// which is what makes the collaborator appear in the owner's member
		// list. Everywhere else (subject node, foreign node) it is dropped.
		if e.Kind == "member_added" {
			c.materializeMemberAddedMembership(e)
			continue
		}
		// member_revoked is directed at the revoked collaborator (the
		// subject). On the subject's own node it revokes that node's remote
		// project row, so the project visibly disappears there; anywhere
		// else (owner node, custodian, another collaborator) it is dropped,
		// never parked as an inbox row. Never counted as imported.
		if e.Kind == "member_revoked" {
			c.applyMemberRevoked(e)
			continue
		}
		var signed struct {
			Token string `json:"token"`
			DID   string `json:"did"`
		}
		// Authority-signed invitations carry a token; a revoke notice carries
		// only a project id and DID (T-23.18-06). Both need a stable dedupe key
		// so a parked row is imported once and never resurrected after ack.
		_ = json.Unmarshal([]byte(e.Payload), &signed)
		identity := signed.Token
		if identity == "" {
			identity = e.Payload
		}
		if identity == "" {
			continue
		}
		// WR-02: two revoke notices for the same project carry an identical
		// token-less payload. A payload-only key would swallow the second one,
		// so add the custodian row id (creation time for synthesised rows) as a
		// per-row discriminator while keeping the payload hash.
		rowIdentity := e.CreatedAt
		if e.ID != 0 {
			rowIdentity = fmt.Sprintf("%d", e.ID)
		}
		key := "deferred_inbox_imported:" + e.Kind + ":" + sync.ShortHash(identity) + ":" + rowIdentity
		if seen, err := c.Database.GetSetting(key); err == nil && seen != "" {
			continue
		}
		// WR-01: the shared writer leaves the legacy literal "owner" in
		// dest_did; the real addressee lives in origin_did, then the payload
		// did, then member_did. Copy the target priority used by the pull
		// serve path (sync.go) and never attribute a signed row to "owner"
		// (T-23.18-10).
		recipient := strings.TrimSpace(e.OriginDID)
		if recipient == "" {
			recipient = strings.TrimSpace(signed.DID)
		}
		if recipient == "" {
			recipient = strings.TrimSpace(e.MemberDID)
		}
		if recipient == "" {
			continue // no addressee: never import under the legacy owner marker
		}
		// Skip rows addressed to another DID: importing them would surface a
		// foreign signed invitation in this recipient's pending panel. A node
		// without a local identity cannot distinguish recipients, so it keeps
		// the existing best-effort behaviour (T-23.18-10).
		localDID := ""
		if did, err := c.Database.GetSetting("identity_user_id"); err == nil {
			localDID = strings.TrimSpace(did)
		}
		if localDID != "" && !strings.EqualFold(recipient, localDID) {
			slog.Debug("sync: skip deferred inbox row addressed to another DID",
				"id", e.ID, "kind", e.Kind, "recipient", recipient)
			continue
		}
		if _, err := c.Database.EnqueueInboxReceived(0, recipient, e.Kind, e.Payload, e.ExpiresAt); err != nil {
			slog.Warn("sync: failed to import deferred inbox row", "id", e.ID, "kind", e.Kind, "error", err)
			continue
		}
		if err := c.Database.SetSetting(key, "1"); err != nil {
			slog.Warn("sync: failed to mark deferred inbox row imported", "id", e.ID, "error", err)
		}
		imported++
		slog.Info("sync: imported deferred inbox row", "id", e.ID, "kind", e.Kind)
	}
	return imported
}

// materializeMemberAddedMembership folds a member_added notice into real
// membership, but ONLY on the project owner's node: the importer must not be
// the subject the notice describes, and it must own the local project
// resolved by the notice's stable global_project_id (never the custodian's
// local numeric id, which collides across nodes — P0-1). It upserts the
// member's contact and records an approved remote_project_members row with
// the existing primitives; the members endpoint then projects that row into
// the owner's list. Any mismatch (foreign node, subject node, legacy notice
// without a global id, unknown project) is a silent no-op: the notice is
// simply not for this node. Returns true when a membership row now exists.
func (c *SyncClient) materializeMemberAddedMembership(e db.InboxEntry) bool {
	if c == nil || c.Database == nil {
		return false
	}
	var payload struct {
		MemberDID       string `json:"member_did"`
		MemberName      string `json:"member_name"`
		GlobalProjectID string `json:"global_project_id"`
	}
	_ = json.Unmarshal([]byte(e.Payload), &payload)
	subjectDID := strings.TrimSpace(payload.MemberDID)
	if subjectDID == "" {
		subjectDID = strings.TrimSpace(e.OriginDID)
	}
	if subjectDID == "" || !db.IsDIDShape(normalizeInviteDID(subjectDID)) {
		return false
	}
	// The subject's own node never materializes itself as its own member.
	localDID := ""
	if did, err := c.Database.GetSetting("identity_user_id"); err == nil {
		localDID = strings.TrimSpace(did)
	}
	if localDID != "" && strings.EqualFold(normalizeInviteDID(subjectDID), normalizeInviteDID(localDID)) {
		return false
	}
	globalID := strings.TrimSpace(payload.GlobalProjectID)
	if globalID == "" {
		// Legacy notices carry only the custodian-local numeric id, which
		// is not a safe identity (P0-1): fail closed instead of guessing.
		return false
	}
	var projectID, ownerID int64
	if err := c.Database.QueryRow(
		`SELECT id, owner_id FROM projects WHERE global_id = ?`, globalID,
	).Scan(&projectID, &ownerID); err != nil {
		return false
	}
	opID, err := c.Database.GetOperatorUserID()
	if err != nil || opID <= 0 || ownerID != opID {
		// Only the owning operator's node materializes the membership.
		return false
	}
	contactID, err := c.Database.UpsertContactByDID(opID, subjectDID, strings.TrimSpace(payload.MemberName), "", "")
	if err != nil {
		slog.Warn("sync: member_added contact upsert failed", "id", e.ID, "error", err)
		return false
	}
	if err := c.Database.AddRemoteProjectMember(projectID, &contactID, subjectDID, "collaborator", "approved"); err != nil {
		slog.Warn("sync: member_added membership write failed", "id", e.ID, "project_id", projectID, "error", err)
		return false
	}
	slog.Info("sync: member_added materialized as project membership", "id", e.ID, "project_id", projectID, "member_did", subjectDID)
	return true
}

// applyMemberRevoked folds a member_revoked notice into this node's remote
// project row, but ONLY when this node is the revoked subject: the importer
// identity must equal the payload's member DID and the remote row must
// resolve by the payload's stable global_project_id (never the numeric id
// that collides across nodes). Revoking the row makes HasActiveRemoteProject
// false here, which is the gate the collaborator's own panels read. Any
// mismatch is a silent no-op. Returns true when a row was revoked.
func (c *SyncClient) applyMemberRevoked(e db.InboxEntry) bool {
	if c == nil || c.Database == nil {
		return false
	}
	var payload struct {
		MemberDID       string `json:"member_did"`
		GlobalProjectID string `json:"global_project_id"`
		ProjectID       int64  `json:"project_id"`
	}
	_ = json.Unmarshal([]byte(e.Payload), &payload)
	subjectDID := strings.TrimSpace(payload.MemberDID)
	if subjectDID == "" {
		subjectDID = strings.TrimSpace(e.OriginDID)
	}
	if subjectDID == "" || !db.IsDIDShape(normalizeInviteDID(subjectDID)) {
		return false
	}
	localDID := ""
	if did, err := c.Database.GetSetting("identity_user_id"); err == nil {
		localDID = strings.TrimSpace(did)
	}
	if localDID == "" || !strings.EqualFold(normalizeInviteDID(subjectDID), normalizeInviteDID(localDID)) {
		return false
	}
	gid := strings.TrimSpace(payload.GlobalProjectID)
	if gid == "" {
		return false // legacy notice without stable identity: fail closed
	}
	rp, err := c.Database.GetRemoteProjectByGlobalID(gid)
	if err != nil || rp == nil {
		return false
	}
	if err := c.Database.RevokeRemoteProject(int64(rp.ID)); err != nil {
		slog.Warn("sync: member_revoked remote revoke failed", "id", e.ID, "error", err)
		return false
	}
	slog.Info("sync: member_revoked revoked remote project on subject node", "id", e.ID, "remote_id", rp.ID, "member_did", subjectDID)
	return true
}

func (c *SyncClient) httpClient() *http.Client {
	timeout := c.HTTPTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// streamClient returns an HTTP client for bulk data transfers (file downloads,
// multipart pushes, chunk uploads). Unlike httpClient it has NO global request
// timeout: a multi-GB file over a tunnel can legally take minutes, and a
// wall-clock deadline kills it mid-body. Dial/TLS/header timeouts still bound
// the connection so a dead peer is detected promptly.
func (c *SyncClient) streamClient() *http.Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	return &http.Client{Transport: transport}
}

// Dial returns the HTTP client to talk to a remote project. It is the single
// dialer for all sync traffic: Tailcat first when the project carries a
// Tailcat address or public hostname, LAN (direct) as the provider otherwise.
// The stream flag selects a client without a global request deadline for bulk
// transfers. All transport-route selection lives here (INV-14 — un solo
// Dial(node), sin selector de modos).
func (c *SyncClient) Dial(node *db.RemoteProject, stream bool) *http.Client {
	if node == nil {
		if stream {
			return c.streamClient()
		}
		return c.httpClient()
	}
	// Self-healing routing: a ServerURL whose host is an IP literal (LAN
	// address or loopback) is dialed DIRECT first — the fast LAN path — and
	// only falls back to the tailcat tunnel when the direct dial stops
	// responding (the owner changed networks / NAT). The tunnel identity is
	// stable (persisted key), so the SAME connection survives the change
	// without a re-invite. Building the transport must not create the tailcat
	// client: it is created lazily, only when the fallback actually fires, so
	// co-located LAN syncs never pay the relay round-trip wave.
	//
	// 24.15-10 (G-24.15-4A): this IP-literal race runs for LAN-only rows too
	// (TailcatAddr == ""). A custodian DHCP move across restart used to be
	// fatal for exactly those rows — the plain client dialed the dead stored
	// IP forever — because healing was gated on having a tunnel identity.
	// The tunnel fallback below is now the only TailcatAddr-gated step: with
	// no tunnel identity and no fresh address, the direct probe error is
	// returned honestly (INV-12) instead of inventing a route.
	if u, err := url.Parse(node.ServerURL); err == nil && net.ParseIP(u.Hostname()) != nil {
		dialPort := tailcatDialPort(node)
		// DID resolution is a DB read plus an in-memory peer lookup: do it
		// once, before the first dial, so a healed LAN address is known without
		// waiting out the stale direct probe first.
		var didOnce stdSync.Once
		var altAddr string
		var persistOnce stdSync.Once
		dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
			didOnce.Do(func() { altAddr = c.didResolvedAddr(node, addr) })
			start := time.Now()
			if altAddr != "" {
				// Race the stale stored address against the fresh DID-resolved
				// one under ONE directProbeTimeout. A refused stale address no
				// longer costs 2.5s before the healed address is tried, and a
				// successful DID dial short-circuits the tunnel entirely.
				conn, via, probeErr := c.dialLanRace(ctx, network, addr, altAddr)
				elapsed := time.Since(start).Milliseconds()
				if probeErr == nil {
					if via == altAddr {
						slog.Info("Dial: LAN healed via DID-resolved address",
							"from", addr, "to", altAddr, "elapsed_ms", elapsed)
						c.persistHealedLANURL(node, altAddr, &persistOnce)
					} else {
						slog.Info("Dial: direct LAN dial succeeded", "addr", addr, "elapsed_ms", elapsed)
					}
					return conn, nil
				}
				slog.Info("Dial: LAN unavailable, tunnel fallback needed",
					"addr", addr, "did_addr", altAddr, "elapsed_ms", elapsed, "error", probeErr)
				if node.TailcatAddr == "" {
					return nil, probeErr
				}
			} else {
				conn, probeErr := c.probeDirect(ctx, network, addr)
				if probeErr == nil {
					slog.Info("Dial: direct LAN dial succeeded",
						"addr", addr, "elapsed_ms", time.Since(start).Milliseconds())
					return conn, nil
				}
				// No fresh DID address: the tunnel is genuinely needed.
				slog.Info("Dial: LAN unavailable, tunnel fallback needed",
					"addr", addr, "elapsed_ms", time.Since(start).Milliseconds(), "error", probeErr)
				if node.TailcatAddr == "" {
					return nil, probeErr
				}
			}
			return c.dialTailcat(ctx, node, dialPort)
		}
		return c.hybridClient(dial, stream)
	}
	if node.TailcatAddr == "" {
		// Hostname URL without a tunnel identity keeps the plain path.
		if stream {
			return c.streamClient()
		}
		return c.httpClient()
	}
	// El puerto a dialar por el túnel es SIEMPRE el puerto TCP que el servidor
	// tailcat del owner sirve (su puerto HTTP), nunca el puerto del server_url:
	// en modo internet ese es el puerto del vhost público (frp: 80/443/8080…)
	// que casi nunca coincide con el servicio real — con el puerto equivocado
	// todo dial cae con 502. El puerto correcto viaja firmado en la invitación
	// (→ remote_projects.tailcat_port).
	// With a public hostname the tunnel is authoritative: keep the client
	// cached from the first Dial call (existing behavior).
	c.tailcatClientFor(node.TailcatAddr)
	dialPort := tailcatDialPort(node)
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return c.dialTailcat(ctx, node, dialPort)
	}
	return c.hybridClient(dial, stream)
}

// persistHealedLANURL records a discovery-healed LAN address back onto the
// remote-project row (24.15-10, G-24.15-4A) so the next dial needs no healing
// race and the row survives custodian restarts without a re-join. Only the
// winning altAddr of dialLanRace — resolved by Discovery.ResolveDialable
// from the private-LAN peer table, never from a network payload — is
// persisted, keeping the row's scheme and every other field untouched via
// the existing UpdateRemoteProjectConnection funnel. Best-effort by design:
// a persistence failure is logged and never fails the connection already won.
// Revoked rows are skipped because the funnel clears revoked_at.
func (c *SyncClient) persistHealedLANURL(node *db.RemoteProject, altAddr string, once *stdSync.Once) {
	once.Do(func() {
		if c == nil || c.Database == nil || node == nil || node.ID <= 0 || node.RevokedAt != nil {
			return
		}
		scheme := "http"
		if u, err := url.Parse(node.ServerURL); err == nil && u.Scheme != "" {
			scheme = u.Scheme
		}
		fresh := scheme + "://" + altAddr
		if err := c.Database.UpdateRemoteProjectConnection(
			int64(node.ID), fresh, node.ProjectName, node.FolderPath,
			node.Access, node.Username, node.Password,
			node.TailcatAddr, node.TailcatPort); err != nil {
			slog.Warn("Dial: LAN healed but persisting fresh server_url failed",
				"rp_id", node.ID, "error", err)
			return
		}
		slog.Info("Dial: LAN healed server_url persisted",
			"rp_id", node.ID, "from", node.ServerURL, "to", fresh)
		node.ServerURL = fresh
	})
}

// clientFor returns the HTTP client to talk to a remote project. It is a thin
// wrapper around Dial(node) kept for callers that still reference it by name.
// All routing logic lives in Dial.
func (c *SyncClient) clientFor(rp *db.RemoteProject, stream bool) *http.Client {
	return c.Dial(rp, stream)
}

// lanDialResult is the outcome of one LAN probe. addr is the dial target that
// produced it, so the caller can tell a direct win from a DID-resolved win.
type lanDialResult struct {
	conn net.Conn
	err  error
	addr string
}

// directDialContext is the single LAN dial entry point. The injectable hook
// exists only for timing/order tests; production always uses net.Dialer.
func (c *SyncClient) directDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if c != nil && c.directDial != nil {
		return c.directDial(ctx, network, addr)
	}
	return (&net.Dialer{}).DialContext(ctx, network, addr)
}

// probeDirect bounds a single LAN dial and logs its elapsed time. The 2.5s
// directProbeTimeout remains the safety bound for an unreachable address.
func (c *SyncClient) probeDirect(ctx context.Context, network, addr string) (net.Conn, error) {
	pctx, cancel := context.WithTimeout(ctx, directProbeTimeout)
	defer cancel()
	start := time.Now()
	conn, err := c.directDialContext(pctx, network, addr)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		slog.Debug("clientFor: direct LAN dial failed", "addr", addr, "elapsed_ms", elapsed, "error", err)
	} else {
		slog.Info("clientFor: direct LAN dial succeeded", "addr", addr, "elapsed_ms", elapsed)
	}
	return conn, err
}

// dialLanRace tries the stale stored address and the DID-resolved address at
// the same time under a single directProbeTimeout. The first successful dial
// wins; the loser's connection, if any, is closed by a drain goroutine. This
// is what makes a relink prompt: a refused stale address no longer consumes
// the whole probe before the fresh address is tried.
func (c *SyncClient) dialLanRace(ctx context.Context, network, staleAddr, altAddr string) (net.Conn, string, error) {
	probeCtx, cancel := context.WithTimeout(ctx, directProbeTimeout)
	defer cancel()
	results := make(chan lanDialResult, 2)
	for _, target := range []string{staleAddr, altAddr} {
		target := target
		go func() {
			start := time.Now()
			conn, err := c.directDialContext(probeCtx, network, target)
			elapsed := time.Since(start).Milliseconds()
			if err != nil {
				slog.Debug("clientFor: LAN dial attempt failed", "addr", target, "elapsed_ms", elapsed, "error", err)
			}
			results <- lanDialResult{conn: conn, err: err, addr: target}
		}()
	}
	var lastErr error
	for i := 0; i < 2; i++ {
		res := <-results
		if res.err == nil {
			// Both addresses may answer; never strand the losing socket.
			go func() {
				late := <-results
				if late.conn != nil {
					late.conn.Close()
				}
			}()
			return res.conn, res.addr, nil
		}
		lastErr = res.err
	}
	return nil, "", lastErr
}

// tunnelClientFor returns an HTTP client that always dials through the
// Tailcat tunnel (no direct-first probe). Used as a fallback when the LAN
// or direct path is dead after a network change, so the pull can resume over
// the tunnel without waiting out the fixed backoff.
func (c *SyncClient) tunnelClientFor(rp *db.RemoteProject, stream bool) *http.Client {
	dialPort := tailcatDialPort(rp)
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return c.dialTailcat(ctx, rp, dialPort)
	}
	return c.hybridClient(dial, stream)
}

// didResolvedAddr returns the fresh owner address advertised by discovery for
// this project, when it differs from the stale dial target. Only the host:port
// pair is used — no credentials or URL query are ever logged.
func (c *SyncClient) didResolvedAddr(rp *db.RemoteProject, staleAddr string) string {
	if c == nil || c.Discovery == nil || c.Database == nil || rp == nil || rp.ProjectID <= 0 {
		return ""
	}
	did, err := c.Database.GetHostedProjectOwnerDID(rp.ProjectID)
	if err != nil {
		slog.Debug("clientFor: owner DID lookup failed", "project_id", rp.ProjectID, "error", err)
		return ""
	}
	if strings.TrimSpace(did) == "" {
		return ""
	}
	// Hosted rows point at the CUSTODIAN, whose address is not the owner's
	// DID-resolved one: racing (and worse, persisting) the owner's LAN
	// address into such a row strands it on the authority — offline owner,
	// dead pull. When the stored URL differs from the owner's join-time
	// contact URL, this row serves from a distinct custodian, so the owner
	// DID alt must neither be raced nor persisted.
	if c.rowServesAwayFromOwner(rp, did) {
		return ""
	}
	announced, _ := c.Discovery.ResolveDialable(did)
	if announced == "" {
		return ""
	}
	u, err := url.Parse(announced)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	altAddr := u.Host
	if u.Port() == "" {
		if _, port, splitErr := net.SplitHostPort(staleAddr); splitErr == nil {
			altAddr = net.JoinHostPort(u.Hostname(), port)
		}
	}
	if altAddr == staleAddr {
		return ""
	}
	return altAddr
}

// rowServesAwayFromOwner reports whether the row's stored URL points at a
// node other than the authority identified by ownerDID — i.e. a custodian.
// The discriminator is the owner's contact URL recorded at join time: a
// plain row still carries that exact origin (stale only when the owner
// moved, which is precisely the heal case), while a hosted row carries the
// custodian's origin instead. Unknown contact or unparseable URL means
// "not away", preserving the healing behaviour for rows without a contact.
func (c *SyncClient) rowServesAwayFromOwner(rp *db.RemoteProject, ownerDID string) bool {
	if c == nil || c.Database == nil || rp == nil {
		return false
	}
	contactURL := ""
	if opID, err := c.Database.GetOperatorUserID(); err == nil && opID > 0 {
		for _, cand := range []string{ownerDID, normalizeInviteDID(ownerDID)} {
			if cand == "" {
				continue
			}
			if contact, cerr := c.Database.GetContactByDID(opID, cand); cerr == nil && contact != nil && strings.TrimSpace(contact.ServerURL) != "" {
				contactURL = strings.TrimSpace(contact.ServerURL)
				break
			}
		}
	}
	if contactURL == "" {
		return false
	}
	rowOrigin := urlOrigin(rp.ServerURL)
	contactOrigin := urlOrigin(contactURL)
	return rowOrigin != "" && contactOrigin != "" && !strings.EqualFold(rowOrigin, contactOrigin)
}

func urlOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	return scheme + "://" + strings.ToLower(u.Host)
}

// tailcatDialTimeout bounds each tunnel dial independently of the HTTP client
// timeout (stream clients have none). The library's own Ping uses 10s, so 12s
// leaves room for the handshake plus the TCP dial.
const tailcatDialTimeout = 12 * time.Second

// errTunnelExhausted marks a dial failure after the tunnel fallback was
// genuinely attempted and failed (LAN unavailable). Callers use it to avoid a
// second, spurious tunnel retry and a duplicate error after the LAN heals.
var errTunnelExhausted = errors.New("tailcat tunnel fallback exhausted")

// isDialFailure reports whether err came from the TCP dial rather than from an
// HTTP response. Only a dead LAN route justifies a tunnel retry; an application
// error (401/500) must not trigger one.
func isDialFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errTunnelExhausted) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return isDialFailure(urlErr.Err)
	}
	return false
}

// isUnreachableIdentity is the narrow discriminator between a dead single
// destination and a stale cached client. A deadline/timeout means the dialed
// Tailcat identity is unreachable: retrying burns another 12s against the same
// dead peer. Any other dial error (a stale tunnel peer, an identity change)
// keeps the legitimate fresh-client retry.
func isUnreachableIdentity(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return isUnreachableIdentity(urlErr.Err)
	}
	return false
}

// dialTailcat connects through the custodian's tunnel — the single identity
// named by the signed invite in rp.TailcatAddr. A deadline/timeout on that one
// identity fails fast with errTunnelExhausted; a stale cached client (any other
// dial error) is evicted and retried once with a fresh client. A cached client
// whose upDone flag is already set short-circuits the handshake forever, so
// after an identity change it keeps dialing a stale peer; evicting it forces a
// new Ping and a fresh peer lookup.
func (c *SyncClient) dialTailcat(ctx context.Context, rp *db.RemoteProject, port uint16) (net.Conn, error) {
	addr := rp.TailcatAddr
	start := time.Now()
	cached := c.tailcatClientFor(addr)
	attempt := func(client *tailcat.Client) (net.Conn, error) {
		bctx, cancel := context.WithTimeout(ctx, tailcatDialTimeout)
		defer cancel()
		if c.tailcatDialIdentity != nil {
			c.tailcatDialIdentity(addr, port)
		}
		if c.tailcatDial != nil {
			return c.tailcatDial(bctx, client, port)
		}
		return client.DialTCPPort(bctx, port)
	}

	conn, err := attempt(cached)
	if err == nil {
		slog.Info("clientFor: custodian tunnel connected", "addr", addr,
			"elapsed_ms", time.Since(start).Milliseconds())
		return conn, nil
	}
	// The dial timed out. Fail fast in this dial (no second 12s attempt against
	// the same peer, D-23.18-16-02), but evict the cached client so the next
	// request gets a fresh tunnel client. A transient relay/NAT hiccup can
	// poison the cached client; keeping it would make the failure permanent
	// until process restart.
	if isUnreachableIdentity(err) {
		slog.Warn("clientFor: custodian tunnel identity unreachable (timeout), retrying fresh once",
			"addr", addr, "error", err, "elapsed_ms", time.Since(start).Milliseconds())
		freshRetry := c.replaceTailcatClient(addr)
		retryConn, retryErr := attempt(freshRetry)
		if retryErr != nil {
			return nil, fmt.Errorf("%w: %v", errTunnelExhausted, retryErr)
		}
		return retryConn, nil
	}
	// A cached client with upDone=true is expected to fail after an identity
	// change. Debug, not Warn/Error: the fresh-client retry below is part of
	// the normal fallback path, not an alarm.
	slog.Debug("clientFor: tunnel dial failed with cached client, retrying fresh",
		"addr", addr, "error", err, "elapsed_ms", time.Since(start).Milliseconds())
	fresh := c.replaceTailcatClient(addr)
	conn, retryErr := attempt(fresh)
	if retryErr != nil {
		// The tunnel was genuinely needed (LAN/DID unavailable) and it failed:
		// one clear, honest message distinguishes it from a healed LAN.
		slog.Error("clientFor: tunnel fallback failed (LAN unavailable)",
			"addr", addr, "error", retryErr, "elapsed_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("%w: %v", errTunnelExhausted, retryErr)
	}
	slog.Info("clientFor: tunnel fallback recovered with fresh client",
		"addr", addr, "elapsed_ms", time.Since(start).Milliseconds())
	return conn, nil
}

// hybridClient builds the tunnel/hybrid HTTP transport around a dial function.
// HTTP/1.1 over the tunnel (fewer round trips on a lossy UDP relay); the
// client timeout bounds the whole request including the direct probe.
func (c *SyncClient) hybridClient(dial func(ctx context.Context, network, addr string) (net.Conn, error), stream bool) *http.Client {
	transport := &http.Transport{
		DialContext:         dial,
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        10,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 30 * time.Second,
	}
	if stream {
		return &http.Client{Transport: transport}
	}
	timeout := c.HTTPTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport.ResponseHeaderTimeout = timeout
	return &http.Client{Timeout: timeout, Transport: transport}
}

// directProbeTimeout bounds the direct TCP probe before falling back to the
// tailcat tunnel: short enough that a dead LAN address doesn't stall the sync
// (a Windows connect to an unreachable LAN IP otherwise hangs ~21s), long
// enough that a real LAN peer answers in milliseconds.
const directProbeTimeout = 2500 * time.Millisecond

// tailcatDialPort returns the TCP service port to dial through the owner's
// tailcat tunnel. The embedded tailcat server only serves the owner's HTTP
// port, so the port comes from the signed invite (RemoteProject.TailcatPort).
// Never use the public server URL port (vhost port) as it differs from the
// actual service port. Default is 9091 (the embedded Tailcat server's HTTP
// port; 80 is wrong and causes 502).
func tailcatDialPort(rp *db.RemoteProject) uint16 {
	if rp == nil {
		return 9091
	}
	if rp.TailcatPort > 0 {
		return uint16(rp.TailcatPort)
	}
	// TailcatPort not set: default to the embedded Tailcat server's HTTP port.
	// Do NOT fall back to ServerURL port — that is the public vhost port (e.g.,
	// FRP tunnel port 9595), not the owner's actual HTTP port (9091) that the
	// Tailcat tunnel connects to.
	return 9091
}

// newTailcatClient builds a tunnel client with no prior handshake state.
func newTailcatClient(addr string) *tailcat.Client {
	return &tailcat.Client{Server: tailcat.Addr(addr), Logf: tailcatLibLogf}
}

// tailcatClientFor returns a lazily-started tailcat client for an owner
// address, cached per address so multiple transports share one tunnel.
func (c *SyncClient) tailcatClientFor(addr string) *tailcat.Client {
	c.tailcatMu.Lock()
	defer c.tailcatMu.Unlock()
	if c.tailcatClients == nil {
		c.tailcatClients = map[string]*tailcat.Client{}
	}
	if cl, ok := c.tailcatClients[addr]; ok {
		return cl
	}
	cl := newTailcatClient(addr)
	c.tailcatClients[addr] = cl
	return cl
}

// replaceTailcatClient evicts a stale cached client and installs a fresh one
// so future requests reuse the recovered tunnel instead of the dead peer.
func (c *SyncClient) replaceTailcatClient(addr string) *tailcat.Client {
	cl := newTailcatClient(addr)
	c.tailcatMu.Lock()
	defer c.tailcatMu.Unlock()
	if c.tailcatClients == nil {
		c.tailcatClients = map[string]*tailcat.Client{}
	}
	c.tailcatClients[addr] = cl
	return cl
}

// PrewarmTailcat establishes a Tailcat connection in the background so the
// first real request doesn't pay the dial penalty. Safe to call multiple
// times; reuses existing client if already connected.
func (c *SyncClient) PrewarmTailcat(ctx context.Context, addr string, port int) error {
	c.tailcatMu.Lock()
	defer c.tailcatMu.Unlock()
	if c.tailcatClients == nil {
		c.tailcatClients = map[string]*tailcat.Client{}
	}
	if _, ok := c.tailcatClients[addr]; ok {
		return nil // already cached
	}
	cl := newTailcatClient(addr)
	c.tailcatClients[addr] = cl
	// Fire-and-forget dial; we don't wait for it to complete because the
	// first real request will block on it anyway if not ready.
	go func() {
		if _, err := cl.DialTCPPort(ctx, uint16(port)); err != nil {
			slog.Debug("tailcat prewarm dial failed", "addr", addr, "error", err)
		}
	}()
	return nil
}

func (c *SyncClient) notifyProgress(rp *db.RemoteProject, phase, transport string, sent, total int64) {
	if c.OnProgress != nil {
		c.OnProgress(int64(rp.ID), phase, transport, sent, total)
	}
}
