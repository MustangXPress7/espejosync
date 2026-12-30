package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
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
	delay   time.Duration // current delay: 0 on success, 1mâ†’2mâ†’4mâ†’...â†’30m on failure
}

const bridgePullMaxBackoff = 30 * time.Minute

type SyncClient struct {
	Database    *db.Database
	StorageRoot string
	TempDir     string
	HTTPTimeout time.Duration

	// LocalTLSCertPath is this node's TLS cert path (when TLS is enabled).
	// Used to pin localhost tunnel HTTPS to the local self-signed cert.
	LocalTLSCertPath string

	// Discovery resolves the owner's fresh LAN address from its announced
	// DID when the stored server_url points at an old DHCP lease. Nil-safe:
	// callers that do not have a discovery manager keep the original routing.
	Discovery *DiscoveryManager

	// OnProgress, when set, receives transfer progress for UI reporting:
	// phase is "push" or "pull", transport is "p2p" or "http" ("http" for
	// pulls), sent/total are bytes of the current file (total <= 0 unknown).
	OnProgress func(rpID int64, phase, transport string, sent, total int64)

	// bridgePullBackoff tracks per-project backoff state for BridgePullLoop.
	// Only accessed from the single BridgePullLoop goroutine â€” no mutex needed.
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
	// auto-sync loop is free â€” an invite or share link was just accepted, so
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
// gid â€” which differs from the custodian's same-int canonical-copy project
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
// projection â€” there is no second renderer, endpoint or pull loop for them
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
// local numeric id, which collides across nodes â€” P0-1). It upserts the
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

func flipSchemeURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "https"
	case "https":
		u.Scheme = "http"
	default:
		return "", false
	}
	return u.String(), true
}

func isSchemeMismatchErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	// HTTPS client hit a plain-HTTP server.
	if strings.Contains(msg, "server gave http response to https client") {
		return true
	}
	// HTTP client hit a TLS server (TLS record interpreted as HTTP/plaintext).
	if strings.Contains(msg, "malformed http response") {
		return true
	}
	if strings.Contains(msg, "first record does not look like a tls handshake") {
		return true
	}
	// Defensive: some TLS-over-HTTP failures surface as oversized record.
	if strings.Contains(msg, "oversized record received") && strings.Contains(msg, "tls") {
		return true
	}
	return false
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func (c *SyncClient) tlsConfigForRemote(baseURL string, rp *db.RemoteProject) (*tls.Config, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	isHTTPS := strings.EqualFold(u.Scheme, "https")
	if !isHTTPS && !isLoopbackHost(host) && rp == nil {
		return nil, nil
	}
	if isLoopbackHost(host) && rp == nil {
		// Trust the local self-signed cert by loading it as a root. No
		// InsecureSkipVerify: the local cert is explicitly trusted.
		certPath := strings.TrimSpace(c.LocalTLSCertPath)
		if certPath == "" {
			if isHTTPS {
				return nil, fmt.Errorf("no se puede verificar el certificado TLS local: falta ruta del certificado")
			}
			return nil, nil
		}
		pemBytes, err := os.ReadFile(certPath)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer el certificado TLS local: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("no se pudo cargar el certificado TLS local")
		}
		return &tls.Config{
			MinVersion: tls.VersionTLS12,
			RootCAs:    pool,
			ServerName: host,
		}, nil
	}

	if !isHTTPS {
		// For plain HTTP we only need a config if we might flip to HTTPS.
		// Try to build one; if cert pinning info is missing, defer the error
		// to the actual HTTPS attempt.
	}
	// Remote peer (or tailcat tunnel to remote, where host is loopback but rp
	// is the real remote). Require cert fingerprint pinning from the signed
	// invite when available.
	if rp == nil || c.Database == nil {
		if isHTTPS {
			return nil, fmt.Errorf("no se puede verificar el certificado TLS del par: falta contexto del proyecto remoto")
		}
		return nil, nil
	}
	token, err := c.Database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil {
		if isHTTPS {
			return nil, fmt.Errorf("no se pudo leer la invitación del proyecto remoto: %w", err)
		}
		return nil, nil
	}
	token = strings.TrimSpace(token)
	claims, err := ValidateJoinTokenByDID(token)
	wantFP := ""
	if err == nil {
		wantFP = strings.ToUpper(strings.TrimSpace(claims.CertFingerprint))
	}
	if wantFP == "" {
		if isHTTPS {
			// No cert_fp available (old invite). Allow HTTPS but warn; when
			// cert_fp is present we still pin below.
			slog.Warn("tls: HTTPS sin cert_fp en invitación; se continúa sin pinning de huella", "rp_id", rp.ID, "host", host)
			return &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}, nil //nolint:gosec // no cert_fp available (old invite)
		}
		return nil, nil
	}
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ServerName:         host,
		InsecureSkipVerify: true, // required for self-signed fingerprint pinning; VerifyConnection enforces signed cert_fp
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("el par TLS no presentó certificado")
			}
			got := strings.ToUpper(strings.TrimSpace(certFingerprintFromDER(cs.PeerCertificates[0].Raw)))
			if got != wantFP {
				return fmt.Errorf("la huella del certificado TLS no coincide con la invitación")
			}
			return nil
		},
	}, nil
}
func cloneTransport(base http.RoundTripper) *http.Transport {
	if t, ok := base.(*http.Transport); ok {
		return t.Clone()
	}
	return &http.Transport{ForceAttemptHTTP2: true}
}

func (c *SyncClient) persistWorkingBaseURL(rp *db.RemoteProject, workingBaseURL string, once *stdSync.Once) {
	do := func() {
		if c == nil || c.Database == nil || rp == nil || rp.ID <= 0 || rp.RevokedAt != nil {
			return
		}
		workingBaseURL = strings.TrimRight(strings.TrimSpace(workingBaseURL), "/")
		if workingBaseURL == "" || strings.EqualFold(workingBaseURL, strings.TrimRight(rp.ServerURL, "/")) {
			return
		}
		if err := c.Database.UpdateRemoteProjectConnection(
			int64(rp.ID), workingBaseURL, rp.ProjectName, rp.FolderPath,
			rp.Access, rp.Username, rp.Password,
			rp.TailcatAddr, rp.TailcatPort); err != nil {
			slog.Warn("sync: persisting working server_url failed", "rp_id", rp.ID, "error", err)
			return
		}
		slog.Info("sync: working server_url persisted", "rp_id", rp.ID, "from", rp.ServerURL, "to", workingBaseURL)
		rp.ServerURL = workingBaseURL
	}
	if once != nil {
		once.Do(do)
		return
	}
	do()
}

type schemeRetryTransport struct {
	base http.RoundTripper
	rp   *db.RemoteProject
	c    *SyncClient
	once *stdSync.Once
}

func isSchemeMismatchBody(b []byte) bool {
	s := strings.ToLower(string(b))
	return strings.Contains(s, "http request to an https server") ||
		strings.Contains(s, "https request to an http server") ||
		strings.Contains(s, "client sent an http request to an https server")
}

func (t *schemeRetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if req == nil || req.URL == nil || t.rp == nil || t.c == nil {
		return resp, err
	}
	schemeMismatch := false
	var mismatchResp *http.Response
	if err != nil {
		schemeMismatch = isSchemeMismatchErr(err)
	} else if resp != nil && (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden) {
		// Go's HTTPS server returns 400 with a known body when it receives plain
		// HTTP on a TLS port. Detect that response-shape mismatch.
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if isSchemeMismatchBody(b) {
			schemeMismatch = true
			mismatchResp = resp
		} else {
			resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b), resp.Body))
			return resp, nil
		}
	}
	if !schemeMismatch {
		return resp, err
	}
	// Bounded retry: only once. Do not replay non-replayable bodies.
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		if mismatchResp != nil {
			mismatchResp.Body.Close()
			return nil, fmt.Errorf("sync: esquema incompatible (http/https) y no se puede reintentar")
		}
		return resp, err
	}
	// Build flipped URL.
	u := *req.URL
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "https"
	case "https":
		u.Scheme = "http"
	default:
		return resp, err
	}
	slog.Warn("sync: scheme mismatch, retrying once with flipped scheme", "rp_id", t.rp.ID, "from", req.URL.Scheme, "to", u.Scheme)
	retryReq := req.Clone(req.Context())
	retryReq.URL = &u
	retryReq.Host = req.Host
	if req.GetBody != nil {
		b, gerr := req.GetBody()
		if gerr != nil {
			if mismatchResp != nil { mismatchResp.Body.Close() }
			return resp, err
		}
		retryReq.Body = b
	}
	rt := cloneTransport(t.base)
	flippedURL := (&u).String()
	tlsCfg, tlsErr := t.c.tlsConfigForRemote(flippedURL, t.rp)
	if tlsErr != nil {
		if mismatchResp != nil { mismatchResp.Body.Close() }
		return nil, tlsErr
	}
	rt.TLSClientConfig = tlsCfg
	resp2, err2 := rt.RoundTrip(retryReq)
	if err2 != nil {
		if mismatchResp != nil { mismatchResp.Body.Close() }
		return nil, err2
	}
	if mismatchResp != nil {
		io.Copy(io.Discard, mismatchResp.Body)
		mismatchResp.Body.Close()
	}
	// Persist the working scheme for this same remote row only.
	t.c.persistWorkingBaseURL(t.rp, (&url.URL{Scheme: u.Scheme, Host: u.Host}).String(), t.once)
	return resp2, nil
}

func (c *SyncClient) wrapTransport(base http.RoundTripper, rp *db.RemoteProject, once *stdSync.Once) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &schemeRetryTransport{base: base, rp: rp, c: c, once: once}
}
type tlsConfigErrTransport struct{ err error }

func (t *tlsConfigErrTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, t.err }

func (c *SyncClient) httpClient() *http.Client {
	return c.httpClientFor(nil, "")
}

func (c *SyncClient) httpClientFor(rp *db.RemoteProject, baseURL string) *http.Client {
	timeout := c.HTTPTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	tr := cloneTransport(http.DefaultTransport)
	if rp != nil {
		if baseURL == "" {
			baseURL = rp.ServerURL
		}
		tlsCfg, err := c.tlsConfigForRemote(baseURL, rp)
		if err != nil {
			return &http.Client{Timeout: timeout, Transport: &tlsConfigErrTransport{err: err}}
		}
		tr.TLSClientConfig = tlsCfg
	}
	return &http.Client{Timeout: timeout, Transport: c.wrapTransport(tr, rp, nil)}
}

// streamClient returns an HTTP client for bulk data transfers (file downloads,
// multipart pushes, chunk uploads). Unlike httpClient it has NO global request
// timeout: a multi-GB file over a tunnel can legally take minutes, and a
// wall-clock deadline kills it mid-body. Dial/TLS/header timeouts still bound
// the connection so a dead peer is detected promptly.
func (c *SyncClient) streamClient() *http.Client {
	return c.streamClientFor(nil, "")
}

func (c *SyncClient) streamClientFor(rp *db.RemoteProject, baseURL string) *http.Client {
	tr := &http.Transport{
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
	if rp != nil {
		if baseURL == "" {
			baseURL = rp.ServerURL
		}
		tlsCfg, err := c.tlsConfigForRemote(baseURL, rp)
		if err != nil {
			return &http.Client{Transport: &tlsConfigErrTransport{err: err}}
		}
		tr.TLSClientConfig = tlsCfg
	}
	return &http.Client{Transport: c.wrapTransport(tr, rp, nil)}
}

// Dial returns the HTTP client to talk to a remote project. It is the single
// dialer for all sync traffic: Tailcat first when the project carries a
// Tailcat address or public hostname, LAN (direct) as the provider otherwise.
// The stream flag selects a client without a global request deadline for bulk
// transfers. All transport-route selection lives here (INV-14 â€” un solo
// Dial(node), sin selector de modos).
func (c *SyncClient) Dial(node *db.RemoteProject, stream bool) *http.Client {
	if node == nil {
		if stream {
			return c.streamClient()
		}
		return c.httpClient()
	}
	// Self-healing routing: a ServerURL whose host is an IP literal (LAN
	// address or loopback) is dialed DIRECT first â€” the fast LAN path â€” and
	// only falls back to the tailcat tunnel when the direct dial stops
	// responding (the owner changed networks / NAT). The tunnel identity is
	// stable (persisted key), so the SAME connection survives the change
	// without a re-invite. Building the transport must not create the tailcat
	// client: it is created lazily, only when the fallback actually fires, so
	// co-located LAN syncs never pay the relay round-trip wave.
	//
	// 24.15-10 (G-24.15-4A): this IP-literal race runs for LAN-only rows too
	// (TailcatAddr == ""). A custodian DHCP move across restart used to be
	// fatal for exactly those rows â€” the plain client dialed the dead stored
	// IP forever â€” because healing was gated on having a tunnel identity.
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
		return c.hybridClientFor(node, dial, stream, node.ServerURL, &persistOnce)
	}
	if node.TailcatAddr == "" {
		// Hostname URL without a tunnel identity keeps the plain path.
		if stream {
			return c.streamClientFor(node, node.ServerURL)
		}
		return c.httpClientFor(node, node.ServerURL)
	}
	// El puerto a dialar por el tÃºnel es SIEMPRE el puerto TCP que el servidor
	// tailcat del owner sirve (su puerto HTTP), nunca el puerto del server_url:
	// en modo internet ese es el puerto del vhost pÃºblico (frp: 80/443/8080â€¦)
	// que casi nunca coincide con el servicio real â€” con el puerto equivocado
	// todo dial cae con 502. El puerto correcto viaja firmado en la invitaciÃ³n
	// (â†’ remote_projects.tailcat_port).
	// With a public hostname the tunnel is authoritative: keep the client
	// cached from the first Dial call (existing behavior).
	c.tailcatClientFor(node.TailcatAddr)
	dialPort := tailcatDialPort(node)
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return c.dialTailcat(ctx, node, dialPort)
	}
	return c.hybridClientFor(node, dial, stream, node.ServerURL, nil)
}

// persistHealedLANURL records a discovery-healed LAN address back onto the
// remote-project row (24.15-10, G-24.15-4A) so the next dial needs no healing
// race and the row survives custodian restarts without a re-join. Only the
// winning altAddr of dialLanRace â€” resolved by Discovery.ResolveDialable
// from the private-LAN peer table, never from a network payload â€” is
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
	scheme := "http"
	if rp != nil {
		if u, err := url.Parse(strings.TrimSpace(rp.ServerURL)); err == nil && strings.EqualFold(u.Scheme, "https") {
			scheme = "https"
		} else if strings.TrimSpace(c.LocalTLSCertPath) != "" {
			// No URL scheme signal; local TLS doesn't prove remote TLS, but prefer
			// https only when invite carried cert fingerprint (checked below in TLS config).
			scheme = "http"
		}
	} else if strings.TrimSpace(c.LocalTLSCertPath) != "" {
		scheme = "https"
	}
	baseURL := fmt.Sprintf("%s://localhost:%d", scheme, dialPort)
	// Pass rp so TLS pinning uses the remote invite cert_fp when available.
	// tlsConfigForRemote handles loopback-host + rp (tunnel) as remote pinning.
	return c.hybridClientFor(rp, dial, stream, baseURL, nil)
}

// didResolvedAddr returns the fresh owner address advertised by discovery for
// this project, when it differs from the stale dial target. Only the host:port
// pair is used â€” no credentials or URL query are ever logged.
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
	// address into such a row strands it on the authority â€” offline owner,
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
// node other than the authority identified by ownerDID â€” i.e. a custodian.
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

// dialTailcat connects through the custodian's tunnel â€” the single identity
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
	return c.hybridClientFor(nil, dial, stream, "", nil)
}

func (c *SyncClient) hybridClientFor(rp *db.RemoteProject, dial func(ctx context.Context, network, addr string) (net.Conn, error), stream bool, baseURL string, once *stdSync.Once) *http.Client {
	transport := &http.Transport{
		DialContext:         dial,
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        10,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 30 * time.Second,
	}
	if baseURL == "" && rp != nil {
		baseURL = rp.ServerURL
	}
	if baseURL != "" {
		// Apply TLS config for the base URL (loopback or remote). When rp is
		// nil (tunnel localhost), tlsConfigForRemote handles loopback by host.
		tlsCfg, err := c.tlsConfigForRemote(baseURL, rp)
		if err != nil {
			timeout := c.HTTPTimeout
			if timeout <= 0 {
				timeout = 30 * time.Second
			}
			return &http.Client{Timeout: timeout, Transport: &tlsConfigErrTransport{err: err}}
		}
		transport.TLSClientConfig = tlsCfg
	}
	wrapped := c.wrapTransport(transport, rp, once)
	if stream {
		return &http.Client{Transport: wrapped}
	}
	timeout := c.HTTPTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport.ResponseHeaderTimeout = timeout
	return &http.Client{Timeout: timeout, Transport: wrapped}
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
	// Do NOT fall back to ServerURL port â€” that is the public vhost port (e.g.,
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

