package server

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// SyncHandler implements the delta-sync API between instances.
//
// Endpoints mounted under AuthMiddleware (cross-instance, basic auth):
//
//	POST /api/sync/push  — collaborator submits a delta for owner review
//	POST /api/sync/pull  — collaborator asks for the owner's manifest + ops
//	GET  /api/sync/file  — collaborator downloads a file from the owner tree
//
// Endpoints mounted under GateMiddleware (owner-side actions):
//
//	POST /api/sync/decide      — owner approves (keep) or rejects (restore) an applied change
//	POST /api/sync/resolve     — owner resolves a conflict on an unapplied change
//	                            (theirs | mine | merged)
//	GET  /api/sync/pending-diff — owner-side diff of a pending change against local bytes
//	POST /api/sync/force-push  — owner enqueues a forced delivery of non-persistent files
type SyncHandler struct {
	StorageRoot string
	TempDir     string
	Database    *db.Database
	// SyncClient is wired by Server so a reconnecting owner can kick the
	// pending server->owner forward drain immediately. Nil-safe.
	SyncClient *SyncClient
}

func (h *SyncHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/sync/push":
		h.handlePush(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/pull":
		h.handlePull(w, r)
	case r.Method == "GET" && r.URL.Path == "/api/sync/file":
		h.handleFile(w, r)
	case r.Method == "GET" && r.URL.Path == "/api/sync/manifest":
		h.handleManifestGet(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/upload/init":
		h.handleUploadInit(w, r)
	case r.Method == "PUT" && r.URL.Path == "/api/sync/upload/chunk":
		h.handleUploadChunk(w, r)
	case r.Method == "GET" && r.URL.Path == "/api/sync/upload/status":
		h.handleUploadStatus(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/upload/complete":
		h.handleUploadComplete(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/decide":
		h.handleDecide(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/resolve":
		h.handleResolve(w, r)
	case r.Method == "GET" && r.URL.Path == "/api/sync/pending-diff":
		h.handlePendingDiff(w, r)
	case r.Method == "POST" && r.URL.Path == "/api/sync/force-push":
		h.handleForcePush(w, r)
	case r.Method == "GET" && r.URL.Path == "/api/sync/ping-status":
		h.handlePingStatus(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func projectDirFor(project *db.Project, storageRoot string) string {
	if project.StoragePath != "" {
		return project.StoragePath
	}
	return filepath.Join(storageRoot, "projects", project.Name)
}

// safeMemberFolderPath reports whether folder can scope a project member.
// Project member folders are project-relative and normally begin with "/";
// check the in-root portion with safeRelPath and reject any escaping segment.
func safeMemberFolderPath(folder string) bool {
	folder = strings.TrimSpace(folder)
	if folder == "" || folder == "/" {
		return true
	}
	rel := strings.TrimPrefix(folder, "/")
	if rel == "" {
		return true
	}
	if !safeRelPath(rel) {
		return false
	}
	normalizedRel := strings.ReplaceAll(rel, "\\", "/")
	for _, part := range strings.Split(normalizedRel, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// safeRelPath reports whether a slash path is usable as a project-relative
// path: non-empty, not absolute, and still inside the root after normalization
// (rejects "../" anywhere in the chain, e.g. "a/../../secret").
func safeRelPath(p string) bool {
	if p == "" || p == "." || p == ".." {
		return false
	}
	rel := filepath.Clean(filepath.FromSlash(p))
	if filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveNonPersistentPaths returns every non-persistent path in the owner's
// current project tree, sorted for deterministic delivery. It is the shared
// path set behind an "Enviar": handleForcePush intersects its result with an
// explicit request, and handleProjectForceSync fans it out to every member.
func (h *SyncHandler) resolveNonPersistentPaths(project *db.Project) ([]string, error) {
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return nil, err
	}
	baseStr, _ := h.Database.GetProjectManifestCache(project.ID)
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		return nil, err
	}
	h.Database.SetProjectManifestCache(project.ID, manifest.Marshal())

	persistent, err := h.Database.ListPersistentPaths(project.ID)
	if err != nil {
		return nil, err
	}
	persistentSet := make(map[string]bool, len(persistent))
	for _, p := range persistent {
		persistentSet[p] = true
	}
	paths := make([]string, 0, len(manifest))
	for p := range manifest {
		if !persistentSet[p] {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// memberFor checks that userID is an active member of projectID.
func (h *SyncHandler) memberFor(projectID, userID int64) (*db.ProjectMember, error) {
	member, err := h.Database.GetProjectMember(projectID, userID)
	if err != nil {
		return nil, fmt.Errorf("not a project member")
	}
	return member, nil
}

// requeuePendingServerToOwnerOnReconnect is a server owner's first task when
// it connects to a project: check what the custodian left pending for transfer
// (INV-06 one parking; INV-14 one dialer; no new surface). Pending server->
// owner transfers in `parking` (`source='bridge_queues'`, `direction=
// 'to_authority'`, `state='parked'`) accumulate exponential retry backoff
// (`next_retry_at`, capped `parkingBackoff`) while the owner is away; on
// reconnect they must not wait out a stale `next_retry_at`. Requeue them as
// immediately due via the existing `RequeueBridgeForProject` (only
// `next_retry_at` reset; `attempts` kept; `state='parked'` only; no approval
// or content decision INV-01/02/04) and, when any were requeued, kick the
// EXISTING `forwardBridgeQueues` drain async (never block the response; same
// drain `BridgeForwardLoop` uses; serialized with `bridgeForwardMu`). Harmless
// when nothing is pending. Called on BOTH `/api/sync/pull` (`handlePull`) and
// `/api/sync/manifest` (`handleManifestGet`) because `PullChanges` issues the
// manifest ETag check first and on an unchanged-tree 304 it never reaches
// `handlePull`; `handleManifestGet` is reached on every connect. (Mirrors the
// existing `HasForcePushIntent` break of the 304 fast path.)
func (h *SyncHandler) requeuePendingServerToOwnerOnReconnect(projectID int64) {
	if h == nil || h.Database == nil || projectID <= 0 {
		return
	}
	requeued, err := h.Database.RequeueBridgeForProject(projectID)
	if err != nil {
		slog.Warn("sync: requeue pending server->owner on reconnect failed", "project_id", projectID, "error", err)
		return
	}
	if requeued <= 0 {
		return
	}
	slog.Info("sync: requeued pending server->owner transfers on reconnect", "project_id", projectID, "count", requeued)
	if h.SyncClient != nil {
		go h.SyncClient.forwardBridgeQueues(10)
	}
}

func registerRedeemedTokenMemberKeepCallerMembership(d *db.Database, projectID, userID int64, joinerDID, access string) {
	if d == nil || projectID <= 0 {
		return
	}
	var opID int64
	var opMember *db.ProjectMember
	if id, err := d.GetOperatorUserID(); err == nil && id > 0 && id != userID {
		opID = id
		if m, mErr := d.GetProjectMember(projectID, opID); mErr == nil {
			opMember = m
		}
	}

	registerRedeemedTokenMember(d, projectID, joinerDID, access)

	if opID == 0 {
		return
	}
	if opMember != nil {
		if err := d.AddProjectMember(projectID, opID, opMember.FolderPath, opMember.Access); err != nil {
			slog.Warn("sync/push: failed to restore operator member", "project_id", projectID, "user_id", opID, "error", err)
		}
		return
	}
	if err := d.AddProjectMember(projectID, opID, "/", "ro"); err != nil {
		slog.Warn("sync/push: failed to restore operator member", "project_id", projectID, "user_id", opID, "error", err)
	}
}

func addProjectMemberIfAbsent(d *db.Database, projectID, userID int64, folderPath, access string) error {
	var existing int
	if err := d.QueryRow(
		`SELECT COUNT(*) FROM project_members WHERE project_id=? AND user_id=? AND folder_path=?`,
		projectID, userID, folderPath).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	return d.AddProjectMember(projectID, userID, folderPath, access)
}

// enqueueMemberAdded parks a member_added notification for the project owner
// when a collaborator registers for the first time (first token redemption or
// first push that materialises membership). It is idempotent: re-notifying the
// same member in the same project never duplicates the row.
func enqueueMemberAdded(database *db.Database, projectID int64, memberDID, memberName string) {
	if database == nil || projectID <= 0 || memberDID == "" {
		return
	}
	// A notice about this node's own DID is self-referential noise: the
	// custodian accepting a hosting share registers ITSELF as the member,
	// and the resulting "Se ha unido un miembro" row sat parked forever
	// because it is only ever served to the project owner. Membership
	// itself is still registered by the callers; only the notice is skipped.
	if ownDID, err := database.GetSetting("identity_user_id"); err == nil && strings.TrimSpace(ownDID) != "" &&
		strings.EqualFold(normalizeInviteDID(memberDID), normalizeInviteDID(ownDID)) {
		return
	}
	var existing string
	if err := database.QueryRow(
		`SELECT id FROM parking WHERE project_id = ? AND kind = 'member_added' AND origin_did = ? LIMIT 1`,
		projectID, memberDID,
	).Scan(&existing); err == nil && existing != "" {
		return
	}
	// global_project_id rides along (24.15 global identity): the owner's
	// node resolves its LOCAL project row by this stable id, never by the
	// custodian's local numeric id, which collides across nodes.
	payload, err := json.Marshal(map[string]interface{}{
		"project_id":        projectID,
		"member_did":        memberDID,
		"member_name":       memberName,
		"global_project_id": globalProjectIDFor(database, projectID),
	})
	if err != nil {
		slog.Warn("member_added: failed to marshal payload", "project_id", projectID, "member_did", memberDID, "error", err)
		return
	}
	expires := database.ParkingExpiry().Format(time.RFC3339)
	if _, err := database.EnqueueInboxReceived(projectID, memberDID, "member_added", string(payload), expires); err != nil {
		slog.Warn("member_added: failed to enqueue notification", "project_id", projectID, "member_did", memberDID, "error", err)
	}
}

// enqueueMemberRevoked parks a member_revoked notice for the revoked
// collaborator (deferred kind, same queue as member_added). It is served to
// the subject's pull and, on the subject's own node, revokes its remote
// project row — the collaborator visibly loses the project. Idempotent per
// project+DID while parked. The payload carries the stable global_project_id
// so the subject resolves its remote row by identity, never by the numeric
// id that collides across nodes.
func enqueueMemberRevoked(database *db.Database, projectID int64, memberDID string) {
	if database == nil || projectID <= 0 || strings.TrimSpace(memberDID) == "" {
		return
	}
	memberDID = normalizeInviteDID(strings.TrimSpace(memberDID))
	var existing string
	if err := database.QueryRow(
		`SELECT id FROM parking WHERE project_id = ? AND kind = 'member_revoked' AND origin_did = ? LIMIT 1`,
		projectID, memberDID,
	).Scan(&existing); err == nil && existing != "" {
		return
	}
	payload, err := json.Marshal(map[string]interface{}{
		"project_id":        projectID,
		"member_did":        memberDID,
		"global_project_id": globalProjectIDFor(database, projectID),
		"reason":            "member_revoked",
	})
	if err != nil {
		slog.Warn("member_revoked: failed to marshal payload", "project_id", projectID, "error", err)
		return
	}
	expires := database.ParkingExpiry().Format(time.RFC3339)
	if _, err := database.EnqueueInboxReceived(projectID, memberDID, "member_revoked", string(payload), expires); err != nil {
		slog.Warn("member_revoked: failed to enqueue notification", "project_id", projectID, "error", err)
	}
}

// inviteTokenFingerprint returns a SHA-256 hex fingerprint of the exact raw
// token string. Traces and logs carry only this fingerprint; the token itself
// is a secret and is never persisted in the redemption table or logged.
func inviteTokenFingerprint(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// consumeInviteTokenByFingerprint atomically records a single-use redemption.
// `consumed` reports this call inserted the `consumido` row; `reused` reports
// a `consumido` row already existed. D-24.6-06/07; never called on passive
// validation. An empty bearer (e.g. pure Basic Auth pushes) consumes nothing.
func consumeInviteTokenByFingerprint(d *db.Database, rawToken string, projectID int64, consumerDID string) (consumed bool, reused bool) {
	if d == nil || rawToken == "" {
		return false, false
	}
	fp := inviteTokenFingerprint(rawToken)
	inserted, err := d.ConsumeInviteTokenByFingerprint(fp, projectID, consumerDID)
	if err != nil {
		slog.Warn("invite_token_redemption: consume failed", "project_id", projectID, "consumer_did", consumerDID, "error", err)
		return false, false
	}
	if inserted {
		return true, false
	}
	already, herr := d.HasInviteTokenOutcome(fp, "consumido")
	if herr != nil {
		slog.Warn("invite_token_redemption: lookup failed", "project_id", projectID, "error", herr)
		return false, false
	}
	return false, already
}

func callerRegistrationDID(r *http.Request) string {
	if r == nil {
		return ""
	}
	if did := strings.TrimSpace(GetTokenUser(r)); did != "" {
		did = normalizeInviteDID(did)
		if db.IsDIDShape(did) {
			return did
		}
	}
	if username := strings.TrimSpace(GetUsername(r)); username != "" {
		did := normalizeInviteDID(username)
		if db.IsDIDShape(did) {
			return did
		}
	}
	return ""
}

func remoteApprovedMemberForCaller(d *db.Database, projectID, userID int64, r *http.Request) bool {
	if d == nil || projectID <= 0 {
		return false
	}
	var member *db.ProjectMember
	if userID > 0 {
		if m, err := d.GetProjectMember(projectID, userID); err == nil {
			member = m
		}
	}
	for _, candidate := range callerRemoteMemberDIDs(d, projectID, userID, r, member) {
		if m, err := d.GetRemoteProjectMember(projectID, candidate); err == nil && m != nil && m.Status == "approved" {
			return true
		}
	}
	return false
}

// isPullProjectOwner is the single owner predicate for handlePull
// (24.15-09, G-24.15-4E): a caller is the project owner when either the
// local project matches (project.OwnerID == userID, the 24.15-07 path) OR
// the project is hosted/synthetic and the caller resolves to the bound
// owner DID (GetHostedProjectOwnerDID) through a candidate DID
// (callerRemoteMemberDIDs, incl. the token audience) backed by an approved
// remote owner member row. Fail-closed: without a bound DID or without the
// approved owner row, hosted never resolves an owner, so member_added is
// never served to a collaborator, to the subject it describes, or to a
// hosted non-owner user.
func isPullProjectOwner(d *db.Database, project *db.Project, hosted bool, userID int64, r *http.Request) bool {
	if d == nil || project == nil || project.ID <= 0 {
		return false
	}
	if project.OwnerID > 0 && userID > 0 && userID == project.OwnerID {
		return true
	}
	if !hosted {
		return false
	}
	boundDID, err := d.GetHostedProjectOwnerDID(project.ID)
	// Same global overlay the inbox verifiers apply: when the remote row
	// carries the signed identity, its binding wins over the local-key
	// resolution (which on a colliding custodian project id can miss).
	if globalID := globalProjectIDFor(d, project.ID); globalID != "" {
		if globalOwner, gerr := d.GetHostedProjectOwnerDIDGlobal(globalID); gerr == nil && strings.TrimSpace(globalOwner) != "" {
			boundDID, err = globalOwner, nil
		}
	}
	if err != nil || strings.TrimSpace(boundDID) == "" {
		return false
	}
	bound := normalizeInviteDID(boundDID)
	var member *db.ProjectMember
	if userID > 0 {
		if m, mErr := d.GetProjectMember(project.ID, userID); mErr == nil {
			member = m
		}
	}
	for _, candidate := range callerRemoteMemberDIDs(d, project.ID, userID, r, member) {
		if !strings.EqualFold(normalizeInviteDID(candidate), bound) {
			continue
		}
		m, mErr := d.GetRemoteProjectMember(project.ID, candidate)
		if mErr == nil && m != nil && m.Status == "approved" && strings.EqualFold(strings.TrimSpace(m.Role), "owner") {
			return true
		}
	}
	return false
}

func callerRemoteMemberDIDs(d *db.Database, projectID, userID int64, r *http.Request, member *db.ProjectMember) []string {
	var candidates []string
	seen := make(map[string]bool)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		value = normalizeInviteDID(value)
		key := strings.ToLower(value)
		if seen[key] {
			return
		}
		seen[key] = true
		candidates = append(candidates, value)
	}

	callerName := ""
	if r != nil {
		add(GetTokenUser(r))
		callerName = strings.TrimSpace(GetUsername(r))
		add(callerName)
	}
	if member == nil && d != nil && userID > 0 {
		if m, err := d.GetProjectMember(projectID, userID); err == nil {
			member = m
		}
	}
	if member != nil {
		add(member.Username)
	}
	for _, did := range contactDIDCandidates(d, userID, member, callerName) {
		add(did)
	}
	return candidates
}

func contactDIDCandidates(d *db.Database, userID int64, member *db.ProjectMember, callerName string) []string {
	if d == nil {
		return nil
	}
	var matchUserIDs []int64
	if userID > 0 {
		matchUserIDs = append(matchUserIDs, userID)
	}
	matchNames := []string{callerName}
	if member != nil {
		if member.UserID > 0 {
			matchUserIDs = append(matchUserIDs, member.UserID)
		}
		matchNames = append(matchNames, member.Username)
	}
	localUserIDs := []int64{userID}
	if op, err := d.GetOperatorUserID(); err == nil && op > 0 {
		localUserIDs = append(localUserIDs, op)
	}

	var out []string
	for _, localUserID := range localUserIDs {
		if localUserID <= 0 {
			continue
		}
		contacts, err := d.GetContacts(localUserID)
		if err != nil {
			continue
		}
		for _, contact := range contacts {
			if contact.DID == "" {
				continue
			}
			matched := false
			for _, id := range matchUserIDs {
				if id > 0 && contact.RemoteUserID == id {
					matched = true
					break
				}
			}
			if !matched {
				for _, name := range matchNames {
					if name != "" && strings.EqualFold(name, contact.DID) {
						matched = true
						break
					}
				}
			}
			if matched {
				out = append(out, contact.DID)
			}
		}
	}
	return out
}

// resolvedSyncProject is the single resolution outcome shared by the sync
// hot path (push/pull/manifest/file) and the chunked-upload path (SC3).
// When status is non-zero the request must be refused with that HTTP status
// and message before any tree or cache access.
type resolvedSyncProject struct {
	project *db.Project
	hosted  bool
	rp      *db.RemoteProject
	status  int
	msg     string
}

// resolveSyncProject resolves a sync request's project. With a non-empty
// global identity the resolution is by that identity ONLY: the local
// project whose global_id equals the gid, or a live hosted
// remote_projects row named by the gid (whose integer id must equal the
// supplied projectID when one was supplied). The local match is probed
// first because the two coincide only when this node originated the
// project (a custodian's same-int homonym carries a DIFFERENT gid and
// never matches); when both name the gid — e.g. this node's own tracking
// row for its project — the local tree is the canonical one. A gid that
// names nothing live, a revoked row, or a local homonym with a different
// global_id refuses fail-closed (404) and never falls back to the
// same-int local tree (INV-16). With no gid the exact legacy path runs
// byte-for-byte: local project first, hosted remote row as fallback.
func (h *SyncHandler) resolveSyncProject(projectID int64, gid string) resolvedSyncProject {
	gid = strings.TrimSpace(gid)
	if gid != "" {
		if projectID > 0 {
			if local, err := h.Database.GetProjectByID(projectID); err == nil && local != nil {
				if localGID, gerr := h.Database.GlobalIDForProject(local.ID); gerr == nil &&
					strings.EqualFold(strings.TrimSpace(localGID), gid) {
					return resolvedSyncProject{project: local}
				}
			}
		}
		if rp, err := h.Database.GetRemoteProjectByGlobalID(gid); err == nil && rp != nil {
			if rp.RevokedAt == nil && (projectID <= 0 || rp.ProjectID == projectID) {
				return resolvedSyncProject{
					project: &db.Project{ID: rp.ProjectID, Name: rp.ProjectName, StoragePath: rp.LocalPath},
					hosted:  true,
					rp:      rp,
				}
			}
			return resolvedSyncProject{status: http.StatusNotFound, msg: "project not found"}
		}
		return resolvedSyncProject{status: http.StatusNotFound, msg: "project not found"}
	}
	project, err := h.Database.GetProjectByID(projectID)
	if err == nil && project != nil {
		return resolvedSyncProject{project: project}
	}
	if rp, rpErr := h.Database.GetRemoteProjectByProjectID(projectID); rpErr == nil && rp != nil && rp.RevokedAt == nil {
		return resolvedSyncProject{
			project: &db.Project{ID: projectID, Name: rp.ProjectName, StoragePath: rp.LocalPath},
			hosted:  true,
			rp:      rp,
		}
	}
	return resolvedSyncProject{status: http.StatusNotFound, msg: "project not found"}
}

// resolvedGlobalID returns the global identity of a resolved sync project:
// the hosted row's gid, or the local project's own global_id.
func resolvedGlobalID(database *db.Database, res resolvedSyncProject) string {
	if res.rp != nil {
		return strings.TrimSpace(res.rp.GlobalProjectID)
	}
	if database != nil && res.project != nil {
		gid, err := database.GlobalIDForProject(res.project.ID)
		if err == nil {
			return strings.TrimSpace(gid)
		}
	}
	return ""
}

// tokenRequestGidContradicts reports whether a verified token gid
// contradicts the gid carried by the request itself. It runs BEFORE
// resolution so a mismatch is a 403 refusal, never a misleading 404 from
// resolving the wrong gid.
func tokenRequestGidContradicts(r *http.Request, requestGID string) bool {
	tokenGID := GetTokenGlobalProject(r)
	return tokenGID != "" && strings.TrimSpace(requestGID) != "" &&
		!strings.EqualFold(tokenGID, strings.TrimSpace(requestGID))
}

// tokenGidContradicts reports whether a verified token carrying a global
// project identity contradicts the request gid (when the request carries
// one) or the resolved row/project gid (when that gid is known). Legacy
// rows without a gid keep today's behaviour: the int scope and the
// middleware owner binding already ran.
func tokenGidContradicts(r *http.Request, database *db.Database, requestGID string, res resolvedSyncProject) bool {
	tokenGID := GetTokenGlobalProject(r)
	if tokenGID == "" {
		return false
	}
	if reqGID := strings.TrimSpace(requestGID); reqGID != "" && !strings.EqualFold(tokenGID, reqGID) {
		return true
	}
	if resolvedGID := resolvedGlobalID(database, res); resolvedGID != "" && !strings.EqualFold(tokenGID, resolvedGID) {
		// Legacy mirror resolution: a token pull WITHOUT request gid
		// resolves the custodian's local canonical-copy project by int
		// (its own gid), while the token names the hosted project. When
		// this DB hosts that gid at the same int, the token names this
		// tree — not a contradiction. A hosted resolution never gets
		// this excuse: its row gid is the identity being served.
		if !res.hosted && res.project != nil && database != nil {
			if rp, err := database.GetRemoteProjectByGlobalID(tokenGID); err == nil && rp != nil &&
				rp.ProjectID == res.project.ID {
				return false
			}
		}
		return true
	}
	return false
}

// handlePush receives a collaborator delta (multipart):
// fields: project_id, manifest, ops, instance_id, instance_name
// files:  one part per relative path (only for upload/move ops)
// Files are staged under .pending/<userID>/<path> and a PendingChange row is
// created for each op, so the owner can review them.
func (h *SyncHandler) handlePush(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	startTotal := time.Now()
	userID := GetUserID(r)
	slog.Info("push pipeline", "stage", "handle_push_start", "user_id", userID)

	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	// Live receiver reporting (24.15-04, G-24.15-2; remapped 24.15-08):
	// wrap the body BEFORE parsing so progress is reported during reception
	// under the verified projectID (token or sniffed), the id the panel
	// seed polls. The sessionID
	// is captured here (receiver instance) so the live reports and the
	// post-parse final report update the SAME composite key; the deferred
	// exact clear runs only when the wrapper actually reported live —
	// a sole post-completion final report is governed by the read TTL.
	transferSessionID, _ := h.Database.GetOrCreateInstanceID()
	progressBody := newReceiverProgressReader(r.Body, GetTokenProject(r), r.ContentLength, transferSessionID)
	r.Body = progressBody
	defer func() {
		if progressBody.liveReported {
			clearTransferComposite(progressBody.rpID, "sync", "push", transferSessionID)
		}
	}()
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		slog.Info("push pipeline", "stage", "handle_push_parse_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
		http.Error(w, `{"error":"invalid form data or payload too large"}`, http.StatusBadRequest)
		return
	}

	projectID, err := strconv.ParseInt(r.FormValue("project_id"), 10, 64)
	if err != nil {
		slog.Info("push pipeline", "stage", "handle_push_parse_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	// SC3: a request carrying global_project_id resolves by that identity
	// only (hosted row by gid, or the local project whose global_id equals
	// it); without gid the legacy local-first path runs unchanged.
	requestGID := strings.TrimSpace(r.FormValue("global_project_id"))
	if tokenRequestGidContradicts(r, requestGID) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	resolved := h.resolveSyncProject(projectID, requestGID)
	if resolved.status != 0 {
		slog.Info("push pipeline", "stage", "handle_push_db_end", "duration_ms", time.Since(startTotal).Milliseconds(), "project_id", projectID)
		http.Error(w, `{"error":"`+resolved.msg+`"}`, resolved.status)
		return
	}
	project := resolved.project
	hosted := resolved.hosted
	// A verified token gid must agree with both the request gid and the
	// resolved row/project gid before any tree access (SC3/T-sc3-03).
	if tokenGidContradicts(r, h.Database, requestGID, resolved) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	// B+C (owner decision): a verified invite token is a write grant scoped to
	// ONE project. Enforce that scope in the handler (the middleware cannot
	// read the multipart project_id before the body is parsed), and register
	// the invitee as a real project member on first write. This is the deferred
	// half of B: when the authority was offline at redemption, no member row
	// existed — the first token push creates it with the granted scope, using
	// the existing member primitives (no new state or endpoint, INV-18).
	// tokenScoped records that a verified single-project token authorized this
	// request; such callers already passed `tokenProject==projectID` + `rw` +
	// `iss==ownerDID`, so the hosted membership gate below does not re-check
	// them (D-05; no Bearer mandate; no new credential).
	tokenScoped := GetTokenProject(r) > 0
	if tokenProject := GetTokenProject(r); tokenProject > 0 {
		if tokenProject != projectID {
			http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
			return
		}
		// qt5 Task 3b (explicit push fence): a revoked DID is refused before
		// ANY registration/auto-approve write below (EnsureCollaboratorUser
		// included). The ReadTokenAuth middleware already fences this route;
		// this guards handler mounts that reach push without it.
		if tokenMemberRevoked(h.Database, projectID, GetTokenUser(r)) {
			http.Error(w, `{"error":"acceso denegado: la membresía fue revocada"}`, http.StatusForbidden)
			return
		}
		if access := GetTokenAccess(r); access != "" && access != "rw" {
			http.Error(w, `{"error":"este token no autoriza escribir en el proyecto"}`, http.StatusForbidden)
			return
		}

		memberFolder := strings.TrimSpace(GetTokenFolder(r))
		if memberFolder == "" {
			memberFolder = "/"
		}
		memberAccess := strings.TrimSpace(GetTokenAccess(r))
		if memberAccess == "" {
			memberAccess = "rw"
		}
		if memberAccess != "rw" && memberAccess != "ro" {
			http.Error(w, `{"error":"este token no autoriza escribir en el proyecto"}`, http.StatusForbidden)
			return
		}
		if !safeMemberFolderPath(memberFolder) {
			http.Error(w, `{"error":"invalid op path"}`, http.StatusBadRequest)
			return
		}

		// Register verified token callers as real project members keyed by
		// projectID. Reuse existing member primitives; registration failures are
		// logged and never fail an otherwise verified push.
		if userID == 0 {
			creds, cerr := h.Database.EnsureCollaboratorUser(projectID, memberFolder, memberAccess)
			if cerr != nil {
				slog.Warn("sync/push: failed to register invited collaborator", "project_id", projectID, "error", cerr)
			} else {
				userID = creds.UserID
			}
		}
		if callerDID := callerRegistrationDID(r); callerDID != "" {
			// A still-valid token must never resurrect a membership the
			// owner revoked by DID: refuse before any registration write.
			// A fresh join re-approves the row first, so legitimate
			// re-invites are unaffected.
			if m, merr := h.Database.GetRemoteProjectMember(projectID, callerDID); merr == nil && m != nil && m.Status == "revoked" {
				http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
				return
			}
			registerRedeemedTokenMemberKeepCallerMembership(h.Database, projectID, userID, callerDID, memberAccess)
		}
		if userID > 0 {
			if aerr := addProjectMemberIfAbsent(h.Database, projectID, userID, memberFolder, memberAccess); aerr != nil {
				slog.Warn("sync/push: failed to grant invited collaborator", "project_id", projectID, "user_id", userID, "error", aerr)
			}
		}
		// 24.7-02: notify the owner when a collaborator registers for the first
		// time (member_added deferred kind, idempotent per member per project).
		if memberDID := callerRegistrationDID(r); memberDID != "" {
			var memberName string
			if userID > 0 {
				_ = h.Database.QueryRow(`SELECT username FROM users WHERE id = ?`, userID).Scan(&memberName)
			}
			if memberName == "" {
				memberName = memberDID
			}
			enqueueMemberAdded(h.Database, projectID, memberDID, memberName)
		}
		// 24.6-01 token lifecycle: consume the redeemed token for real
		// membership/access. Additive trace keyed by sha256(token); never in
		// passive validators. A repeat by an already-materialized member is
		// traced `rechazado_ya_usado` but not blocked; no change is rejected
		// here and no `remote_project_members` row is written by this wrapper.
		if rawToken := readTokenFromRequest(r); rawToken != "" {
			consumerDID := callerRegistrationDID(r)
			if inserted, reused := consumeInviteTokenByFingerprint(h.Database, rawToken, projectID, consumerDID); reused {
				if terr := h.Database.TraceInviteTokenReuse(inviteTokenFingerprint(rawToken), projectID, consumerDID); terr != nil {
					slog.Warn("invite_token_redemption: reuse trace failed", "project_id", projectID, "error", terr)
				}
				slog.Info("invite_token_reuse", "project_id", projectID, "consumer_did", consumerDID, "outcome", "rechazado_ya_usado")
			} else if inserted {
				slog.Info("invite_token_consumed", "project_id", projectID, "consumer_did", consumerDID, "outcome", "consumido")
			}
		}
	}

	if hosted {
		// D-04/D-05 (INV-16): a `remote_projects` row is NOT a grant. `syncAuth`
		// validates a local user, not project membership, and `memberFor` was
		// previously skipped when `hosted`, letting any authenticated non-member
		// park changes + EnqueueBridgePush on a hosted custodian (IDOR). Require,
		// for a non-token caller, either an `rw` `project_members` grant OR an
		// `approved` `remote_project_members` row for this caller. Fail closed;
		// no Bearer mandate; no `approved` self-heal; no new credential; no
		// schema change; `approved` member status name unchanged. Scoped-token
		// callers already passed the B+C block (`tokenProject==projectID`, `rw`,
		// `iss==ownerDID`). `/api/sync/push-to-server` is untouched. The change
		// stays `parked` until authority approves (INV-01/04); canonical tree
		// unchanged; `applied` not emitted.
		if !tokenScoped {
			memberOK := false
			if member, mErr := h.memberFor(projectID, userID); mErr == nil && member != nil && member.Access == "rw" {
				memberOK = true
			}
			if !memberOK {
				memberOK = remoteApprovedMemberForCaller(h.Database, projectID, userID, r)
			}
			if !memberOK {
				slog.Info("push pipeline", "stage", "handle_push_db_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", "hosted-non-member")
				http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
				return
			}
		}
	} else {
		member, err := h.memberFor(projectID, userID)
		if err != nil {
			slog.Info("push pipeline", "stage", "handle_push_db_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
		if member.Access != "rw" {
			slog.Info("push pipeline", "stage", "handle_push_db_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", "read-only")
			http.Error(w, `{"error":"read-only member cannot submit changes"}`, http.StatusForbidden)
			return
		}
	}

	// 22.12-03 (D-14, T-22.12-07): principal-aware lock gate. A locked
	// project refuses collaborator pushes with an actionable message naming
	// the failed step plus the remedy; the owner path above is untouched.
	// Fails closed on lookup error (same posture as the exclusion lookup).
	if !hosted {
		if blocked, lockErr := pushBlockedByLock(h.Database, project, userID); lockErr != nil {
			slog.Error("sync/push: lock lookup failed, refusing push to maintain security", "project_id", projectID, "error", lockErr)
			http.Error(w, `{"error":"estado de bloqueo no disponible, envío rechazado; puede reintentarse"}`, http.StatusServiceUnavailable)
			return
		} else if blocked {
			slog.Info("push pipeline", "stage", "handle_push_db_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", "locked")
			http.Error(w, `{"error":"No se pudo enviar: el propietario bloqueó el proyecto hasta sincronizar. Actualiza primero y pide al propietario que lo desbloquee."}`, http.StatusLocked)
			return
		}
	}

	// 24.6-01 real author: separate field, never collapsed into transport
	// (userID / instance). Token callers are attributed to their verified `aud`;
	// bridge relays may forward `author_did`; it must at least have DID shape.
	// Display name is never used to infer identity.
	authorDID := callerRegistrationDID(r)
	if authorDID == "" {
		if formDID := normalizeInviteDID(strings.TrimSpace(r.FormValue("author_did"))); db.IsDIDShape(formDID) {
			authorDID = formDID
		}
	}

	var ops []sync.Op
	if err := json.Unmarshal([]byte(r.FormValue("ops")), &ops); err != nil {
		http.Error(w, `{"error":"invalid ops payload"}`, http.StatusBadRequest)
		return
	}
	manifest, err := sync.LoadManifest(r.FormValue("manifest"))
	if err != nil {
		http.Error(w, `{"error":"invalid manifest payload"}`, http.StatusBadRequest)
		return
	}
	instanceID := r.FormValue("instance_id")
	if instanceID == "" {
		instanceID = "unknown"
	}
	instanceName := r.FormValue("instance_name")

	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		http.Error(w, `{"error":"failed to access project"}`, http.StatusInternalServerError)
		return
	}

	if growth, _ := pushDeltaBytes(projectDir, ops, r.MultipartForm); growth > 0 {
		if err := enforceProjectQuota(project, projectDir, growth); err != nil {
			jsonError(w, http.StatusForbidden, err.Error())
			return
		}
	}

	// Standing rejections (D-03/D-05): fetch the project's excluded hash set
	// once per push, above the dispatch loop — never per op. A read failure
	// fails closed: the push is refused before any staging so excluded content
	// is never admitted while the exclusion machinery is unhealthy.
	excluded, err := loadExcludedHashesForScope(h.Database, projectID)
	if err != nil {
		slog.Error("sync/push: exclusion lookup failed, refusing push to maintain security", "project_id", projectID, "error", err)
		http.Error(w, `{"error":"sistema de exclusiones no disponible, push rechazado; puede reintentarse"}`, http.StatusServiceUnavailable)
		return
	}

	// Per-extension project rules (D-07/D-08): resolved once per push, beside
	// the exclusion hashes. The filter_scope setting decides whether the rule
	// set comes from this project only or from every project on the node.
	// A read failure fails closed before any staging.
	extensionRules, err := loadExtensionRulesForScope(h.Database, projectID)
	if err != nil {
		slog.Error("sync/push: extension rule lookup failed, refusing push to maintain security", "project_id", projectID, "error", err)
		http.Error(w, `{"error":"sistema de reglas por extension no disponible, push rechazado; puede reintentarse"}`, http.StatusServiceUnavailable)
		return
	}
	defaultCategory := h.Database.GetDefaultFingerprintCategory()

	// Restricciones de sincronización por colaborador (24.19-08): política por
	// proyecto configurada por el propietario. Se evalúa antes de aceptar/stage
	// (draft->parked). Defensa en profundidad en servidor.
	collabRules, err := loadCollaboratorRulesForUser(h.Database, projectID, userID)
	if err != nil {
		slog.Error("sync/push: collaborator restriction lookup failed, refusing push to maintain security", "project_id", projectID, "user_id", userID, "error", err)
		http.Error(w, `{"error":"sistema de restricciones de sincronización no disponible, push rechazado; puede reintentarse"}`, http.StatusServiceUnavailable)
		return
	}

	created := 0
	skipped := 0
	changeIDs := []int64{}
	for _, op := range ops {
		op.Path = strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
		op.TargetPath = strings.TrimPrefix(filepath.ToSlash(op.TargetPath), "/")
		if !safeRelPath(op.Path) {
			http.Error(w, `{"error":"invalid op path"}`, http.StatusBadRequest)
			return
		}
		if op.Type == "move" && !safeRelPath(op.TargetPath) {
			http.Error(w, `{"error":"invalid move target_path"}`, http.StatusBadRequest)
			return
		}

		// Definitive rejection: an op carrying excluded content is dropped
		// before staging — no staged file, no pending_changes row — and the
		// skip is audited and reported so it is never silent. The decision
		// keys on the content hash only (D-03); the op's manifest entry is
		// the hash the pushing side vouches for.
		var contentHash string
		if op.Type == "upload" || op.Type == "move" {
			if fm, ok := manifest[op.Path]; ok && fm.Hash != "" {
				contentHash = fm.Hash
				if _, isExcluded := excluded[contentHash]; isExcluded {
					skipped++
					if err := h.Database.LogActivity(userID, "sync_push_skipped", op.Path,
						fmt.Sprintf("Cambio omitido por exclusion permanente: %s (%s)", op.Path, op.Type)); err != nil {
						slog.Error("sync/push: failed to audit skipped op", "path", op.Path, "error", err)
					}
					continue
				}
			}
		}

		// Per-extension rules reuse the same drop path and audit trail: an
		// exclude rule drops the op before staging, with no new policy system
		// (D-08/INV-18). Files with no rule keep the current behaviour.
		decision := extensionRuleDecision(defaultCategory, extensionRules, op.Path)
		if decision.Skip {
			skipped++
			if err := h.Database.LogActivity(userID, "sync_push_skipped", op.Path,
				fmt.Sprintf("Cambio omitido por regla de extension: %s (%s)", op.Path, op.Type)); err != nil {
				slog.Error("sync/push: failed to audit extension-skipped op", "path", op.Path, "error", err)
			}
			continue
		}

		// Restricciones de sincronización por colaborador (24.19-08): rechaza el
		// push antes de stagear/crear el cambio (queda en draft en el cliente).
		if msg := collaboratorRuleViolation(collabRules, op, manifest); msg != "" {
			slog.Info("sync/push: blocked by collaborator restriction", "project_id", projectID, "user_id", userID, "path", op.Path, "type", op.Type)
			http.Error(w, `{"error":`+strconv.Quote(msg)+`}`, http.StatusForbidden)
			return
		}

		details := filepath.Base(op.Path)
		switch op.Type {
		case "upload":
			details = fmt.Sprintf("Subir %s", op.Path)
		case "move":
			if op.TargetPath == "" {
				http.Error(w, `{"error":"move op missing target_path"}`, http.StatusBadRequest)
				return
			}
			details = fmt.Sprintf("Mover %s → %s", op.TargetPath, op.Path)
		case "delete":
			details = fmt.Sprintf("Eliminar %s", op.Path)
		default:
			jsonError(w, http.StatusBadRequest, "unknown op type: "+op.Type)
			return
		}
		// Nota opcional del colaborador al enviar (24.19-03): si se indica,
		// se guarda como detalle humano del cambio; si no, se conserva la
		// descripción automática anterior.
		if note := strings.TrimSpace(r.FormValue("note")); note != "" {
			runes := []rune(note)
			if len(runes) > 500 {
				note = string(runes[:500])
			}
			details = note
		}

		// Stage file content for upload/move ops.
		stagedKey := ""
		if op.Type == "upload" || op.Type == "move" {
			stagedKey = newStagingKey()
			if err := h.stagePendingFile(r, projectID, projectDir, h.StorageRoot, userID, op.Path, stagedKey); err != nil {
				slog.Warn("sync/push: stagePendingFile failed", "path", op.Path, "error", err)
				jsonError(w, http.StatusBadRequest, "no se pudo preparar "+op.Path+": "+err.Error()+". Revise los permisos de escritura de la ruta indicada.")
				return
			}
		}

		id, err := h.Database.CreatePendingChangeFullWithStagedKey(projectID, userID, op.Type, op.TargetPath, op.Path, details, instanceID, instanceName, contentHash, stagedKey)
		if err != nil {
			slog.Error("sync/push: failed to record change", "error", err)
			continue
		}
		if authorDID != "" {
			if aerr := h.Database.SetParkingAuthorDID(id, authorDID); aerr != nil {
				// Never fail an otherwise verified change for attribution
				// bookkeeping; log honestly and keep parked content intact.
				slog.Warn("sync/push: failed to set author_did", "project_id", projectID, "change_id", id, "error", aerr)
			}
		}
		created++
		changeIDs = append(changeIDs, id)

		// A persistent rule auto-applies the existing persistent mark on the
		// staged path; no new flag, queue or settings surface (D-07/INV-15).
		if decision.Persistent {
			if err := h.Database.MarkPersistentWithKind(projectID, op.Path, decision.PersistentKind, true, userID); err != nil {
				slog.Error("sync/push: failed to auto-apply persistent rule", "path", op.Path, "error", err)
			}
		}
	}

	// 23.19-11: the pusher sends the classification it already resolved with
	// its own rules. These marks win over local heuristics, so a custodio that
	// never learned the owner's rules can still serve auto-sync files while
	// the authority is offline. No new table or endpoint: persistent_resources
	// is the single source that handlePull projects into auto_sync_paths.
	var transportedMarks []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	}
	if raw := r.FormValue("persistent_marks"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &transportedMarks); err != nil {
			slog.Warn("sync/push: invalid transported persistent marks", "error", err)
		}
	}
	for _, mark := range transportedMarks {
		if !db.ValidPersistentKind(mark.Kind) || !safeRelPath(mark.Path) {
			continue
		}
		if err := h.Database.MarkPersistentWithKind(projectID, mark.Path, mark.Kind, true, userID); err != nil {
			slog.Warn("sync/push: transported persistent mark failed", "path", mark.Path, "error", err)
		}
	}

	h.Database.LogActivity(userID, "sync_push", project.Name,
		fmt.Sprintf("%d cambio(s) enviado(s) para revisión (%s)", created, instanceName))
	// Transfer trace (R22-02): the payload provably arrived — the change rows
	// exist. Attributed to the pushing principal, never user zero, so the
	// notification widget shows it to a real person.
	h.Database.LogActivity(userID, "sync_push_received", project.Name,
		fmt.Sprintf("%d cambio(s) recibidos de %s", created, instanceName))

	// A custodio must also queue the change for delivery to the authority.
	// /api/sync/push only records a pending review row; without this bridge
	// row the forwarder never sees the change and the owner never receives it.
	if hosted && created > 0 {
		bridgePayload, _ := json.Marshal(map[string]interface{}{
			"manifest":      r.FormValue("manifest"),
			"ops":           r.FormValue("ops"),
			"instance_id":   instanceID,
			"instance_name": instanceName,
			"pending_user":  fmt.Sprintf("%d", userID),
			"author_did":    authorDID,
			// SC3: the forwarder resolves the owner row by this gid when
			// present; empty on pre-gid rows keeps the legacy routing.
			"global_project_id": resolvedGlobalID(h.Database, resolved),
			"pushed_at":         time.Now().UTC().Format(time.RFC3339),
			"persistent_marks":  r.FormValue("persistent_marks"),
		})
		if berr := h.Database.EnqueueBridgePush(projectID, instanceID, fmt.Sprintf("%d", userID), string(bridgePayload), userID); berr != nil {
			slog.Error("sync/push: failed to queue hosted change for authority", "project_id", projectID, "error", berr)
		} else {
			slog.Info("push pipeline", "stage", "hosted_forward_queued", "project_id", projectID, "ops", created)
		}
	}

	slog.Info("push pipeline", "stage", "handle_push_end", "project_id", projectID, "user_id", userID, "created", created, "skipped", skipped, "duration_ms", time.Since(startTotal).Milliseconds())

	// Report transfer at the real byte boundary: real bytes were received
	// and staged as pending changes. real_ack=false (parked; authority applies
	// at review).
	var pushBytes int64
	if r.MultipartForm != nil && r.MultipartForm.File != nil {
		for _, op := range ops {
			if op.Type == "upload" || op.Type == "move" {
				if parts := r.MultipartForm.File[op.Path]; len(parts) > 0 {
					pushBytes += parts[0].Size
				}
			}
		}
	}
	if pushBytes > 0 {
		ReportTransferDetailed(
			projectID, "push", "http", pushBytes, pushBytes,
			"sync", "push", project.Name, "", "", "",
			"", "transfer", transferSessionID,
			false, false, false,
		)
	}

	// Wake local autosync (scan/pull) after receiving a push so draft detection
	// and pull cadence react without waiting for the full interval. Wake by
	// the identity actually resolved for this push: a hosted push carries the
	// hosted project's gid (different from the custodian's same-int local
	// canonical-copy gid), so the numeric-project wake would silently miss
	// the hosted row (WR-02, 25.5 review). Legacy local rows with no gid
	// keep the numeric-project wake.
	if h.SyncClient != nil && created > 0 {
		if gid := resolvedGlobalID(h.Database, resolved); gid != "" {
			h.SyncClient.RequestImmediatePullForGlobalProject(gid)
		} else {
			h.SyncClient.RequestImmediatePullForProject(projectID)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    fmt.Sprintf("%d cambios enviados para revisión", created),
		"count":      created,
		"skipped":    skipped,
		"change_ids": changeIDs,
	})
}

// stagingRoots lists, in preference order, the roots under which a pushed file
// may be staged for a project. Metadata interna vive bajo data_root (D-23.12-03):
//
//  1. <data-root>/projects/<projectName>/.espejosync/staging — app-owned staging
//     inside the project under data_root, writable even when projectDir is not.
//  2. <data-root>/temp/espejosync-staging/<projectID> — fallback temp.
//
// projectDir/.pending is NO longer a staging root (D-23.12-03 / D-23.12-06):
// if no root under data_root is writable, staging fails with a clear error.
func stagingRoots(projectID int64, projectDir, storageRoot, tempDir string) []string {
	roots := make([]string, 0, 2)
	dataRoot := filepath.Dir(storageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	projectName := filepath.Base(projectDir)
	if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
		projectName = fmt.Sprintf("project-%d", projectID)
	}
	if dataRoot != "" && dataRoot != "." && projectName != "" {
		roots = append(roots, filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging"))
	}
	if tempDir != "" {
		roots = append(roots, filepath.Join(tempDir, "espejosync-staging", strconv.FormatInt(projectID, 10)))
	}
	return roots
}

// stagingDir returns the first staging root where <root>/<userID> can be
// created, so a push never fails because the project folder is read-only. The
// returned error names every attempted root and its underlying failure: staging
// must never silently relocate to a directory the review paths do not read, nor
// report a permission problem without saying which path it applies to.
func stagingDir(projectID int64, projectDir, storageRoot, tempDir string, userID int64) (string, error) {
	roots := stagingRoots(projectID, projectDir, storageRoot, tempDir)
	if len(roots) == 0 {
		return "", fmt.Errorf("no staging location configured for project %d", projectID)
	}
	var failures []string
	for _, root := range roots {
		userSub := filepath.Join(root, strconv.FormatInt(userID, 10))
		if err := os.MkdirAll(userSub, 0o755); err == nil {
			return root, nil
		} else {
			failures = append(failures, fmt.Sprintf("%s: %v", root, err))
		}
	}
	return "", fmt.Errorf("no writable staging directory for project %d (%s)",
		projectID, strings.Join(failures, "; "))
}

// stagedFile locates a file already staged for a change, searching the same
// roots the writer used. Reads must never assume the primary root: the bytes
// may be in the project's .pending or in the app-owned staging dir, and which
// one is used depends on the write permissions at push time.
func stagedFile(projectID int64, projectDir, storageRoot, tempDir string, userID int64, rel, stagedKey string) (string, error) {
	var tried []string
	roots := stagingRoots(projectID, projectDir, storageRoot, tempDir)
	// Backward compat: chunked uploads (upload.go) still stage under
	// projectDir/.pending, so keep it as a search root for review even though
	// sync push no longer creates staging there (D-23.12-03 / D-23.12-06).
	if projectDir != "" {
		roots = append(roots, filepath.Join(projectDir, ".pending"))
	}
	rel = normalizedStagingRel(rel)
	// 1) Keyed path (24.3-05): unique per change, no user+rel collision.
	if stagedKey != "" {
		for _, root := range roots {
			candidate := filepath.Join(root, filepath.FromSlash(stagedKeyRelPath(stagedKey)))
			if _, err := os.Stat(candidate); err == nil {
				return candidate, nil
			}
			tried = append(tried, candidate)
		}
	}
	// 2) Case-safe sidecar pointer (rel -> key) for keyed staging when key unknown.
	sidecar := stagedSidecarRelPath(userID, rel)
	for _, root := range roots {
		sc := filepath.Join(root, filepath.FromSlash(sidecar))
		b, err := os.ReadFile(sc)
		if err != nil {
			continue
		}
		key := strings.TrimSpace(string(b))
		if key == "" {
			continue
		}
		candidate := filepath.Join(root, filepath.FromSlash(stagedKeyRelPath(key)))
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		tried = append(tried, candidate)
	}
	// 3) Legacy fallback (rows/files created before staged_key). Do not delete.
	for _, root := range roots {
		candidate := filepath.Join(root, strconv.FormatInt(userID, 10), filepath.FromSlash(rel))
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		tried = append(tried, candidate)
	}
	if len(tried) == 0 {
		return "", fmt.Errorf("no staging location configured for project %d", projectID)
	}
	return "", fmt.Errorf("staged file not found: %s", strings.Join(tried, ", "))
}

func newStagingKey() string {
	return newUploadID()
}

func stagedKeyRelPath(stagedKey string) string {
	return filepath.ToSlash(filepath.Join("by-key", filepath.Clean(stagedKey)))
}

// stagedSidecarRelPath stores a case-safe pointer (rel -> staged_key) so lookups
// without a known key (bridge forward, legacy callers) can resolve the key-based
// blob. The rel is hex-encoded to preserve case on Windows.
func stagedSidecarRelPath(userID int64, rel string) string {
	name := hex.EncodeToString([]byte(filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))))) + ".key"
	return filepath.ToSlash(filepath.Join(fmt.Sprintf("%d", userID), ".staging-keys", name))
}

func normalizedStagingRel(rel string) string {
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimPrefix(rel, "/"))))
}

func stagePendingFileWithKey(r *http.Request, projectID int64, projectDir, storageRoot, tempDir string, userID int64, rel, stagedKey string) error {
	rel = normalizedStagingRel(rel)
	if stagedKey == "" {
		return fmt.Errorf("staged key required")
	}
	// Exact match only (24.3-05 / C-05): the multipart part key must equal the
	// normalized operation path. Basename/filename/single-part fallbacks removed.
	fileHeaders := r.MultipartForm.File[rel]
	if len(fileHeaders) == 0 {
		// Accept only an exact normalized match (slash-canonical). No basename/filename fallbacks.
		for k, fh := range r.MultipartForm.File {
			if normalizedStagingRel(k) == rel {
				fileHeaders = fh
				break
			}
		}
	}
	if len(fileHeaders) == 0 {
		available := make([]string, 0, len(r.MultipartForm.File))
		names := make([]string, 0, len(r.MultipartForm.File))
		for k, fh := range r.MultipartForm.File {
			available = append(available, k)
			if len(fh) > 0 {
				names = append(names, fh[0].Filename)
			}
		}
		slog.Warn("stagePendingFile: no file part", "rel", rel, "available_keys", available, "filenames", names)
		return fmt.Errorf("no file part for %s", rel)
	}
	src, err := fileHeaders[0].Open()
	if err != nil {
		return err
	}
	defer src.Close()

	base, err := stagingDir(projectID, projectDir, storageRoot, tempDir, userID)
	if err != nil {
		return err
	}

	root, err := OpenRoot(base)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	// Store bytes at a key-derived path (never user+rel) so two pushes of the
	// same rel (or case-colliding rels on Windows) cannot mix bytes.
	keyRel := stagedKeyRelPath(stagedKey)
	absTarget, relPath, err := ResolvePath(base, keyRel)
	if err != nil {
		return fmt.Errorf("resolve pending path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absTarget), 0o755); err != nil {
		return err
	}
	dst, err := root.OpenFile(relPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if !VerifyHandleIdentity(root, dst, base, relPath) {
		dst.Close()
		return fmt.Errorf("post-open identity mismatch")
	}
	if _, err := sync.CopyLarge(dst, src); err != nil {
		dst.Close()
		_ = root.Remove(relPath)
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}

	// Write a case-safe sidecar pointer (rel -> key) for lookups that do not
	// carry the staged_key (bridge forward / legacy read fallback by rel).
	sidecarRel := stagedSidecarRelPath(userID, rel)
	absSide, sideRelPath, err := ResolvePath(base, sidecarRel)
	if err != nil {
		return fmt.Errorf("resolve staging sidecar: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absSide), 0o755); err != nil {
		return err
	}
	sf, err := root.OpenFile(sideRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if !VerifyHandleIdentity(root, sf, base, sideRelPath) {
		sf.Close()
		return fmt.Errorf("post-open identity mismatch")
	}
	if _, err := sf.Write([]byte(stagedKey)); err != nil {
		sf.Close()
		return err
	}
	return sf.Close()
}

// stagePendingFile stores an uploaded part under a key-derived staging path.
// Uses pathguard for canonical root boundary and post-open identity verification.
func (h *SyncHandler) stagePendingFile(r *http.Request, projectID int64, projectDir, storageRoot string, userID int64, rel, stagedKey string) error {
	return stagePendingFileWithKey(r, projectID, projectDir, storageRoot, h.TempDir, userID, rel, stagedKey)
}

// StagePendingFile is a package-level function for staging files in the pending directory.
// Used by both SyncHandler and BridgeHandler.
func StagePendingFile(r *http.Request, projectID int64, projectDir, storageRoot, tempDir string, userID int64, rel string) error {
	return stagePendingFileWithKey(r, projectID, projectDir, storageRoot, tempDir, userID, rel, newStagingKey())
}

// classificationFingerprint is the stable X-EspejoSync-Rules header value.
// handlePull and handleManifestGet MUST emit the same string when the policy
// has not changed: the client stores it on one endpoint and compares it with
// the other on every ETag check. The old ad-hoc snapshot included row ids and
// created_at timestamps (rewritten on every pull by SyncProjectFilePaths) and
// caller-specific entitlement filtering, so it changed on every tick. The
// client then saw "classification changed without a tree change", forced a
// full POST every 30s and wrote one sync_pull_received ("sirvió cambios de")
// alert per project per cycle. Only the policy itself belongs in the header;
// derived lists stay in the response bodies where they are used.
func classificationFingerprint(database *db.Database, projectID int64) string {
	if database == nil {
		return ""
	}
	rules, _ := loadExtensionRulesForScope(database, projectID)
	marks, _ := database.ListPersistent(projectID)
	type stableMark struct {
		Path     string `json:"path"`
		Kind     string `json:"kind"`
		AutoSync bool   `json:"auto_sync"`
	}
	normalized := make([]stableMark, 0, len(marks))
	for _, m := range marks {
		normalized = append(normalized, stableMark{Path: m.ResourcePath, Kind: m.Kind, AutoSync: m.AutoSync})
	}
	snapshot, err := json.Marshal(map[string]interface{}{
		"rules":      rules,
		"persistent": normalized,
	})
	if err != nil {
		return ""
	}
	return string(snapshot)
}

// handlePull returns the owner's canonical manifest plus the ops needed to
// bring the collaborator's `since` state up to date.
func (h *SyncHandler) handlePull(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	tokenProject := GetTokenProject(r)
	var req struct {
		ProjectID       int64  `json:"project_id"`
		Since           string `json:"since"`
		GlobalProjectID string `json:"global_project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	// A read token is a grant for exactly one project. Reject a cross-project
	// request before reading any manifest or file of the requested tree (INV-16).
	if tokenProject > 0 && req.ProjectID != tokenProject {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	// SC3: gid-bearing pulls resolve by global identity only (see
	// resolveSyncProject); legacy no-gid pulls keep the local-first path.
	requestGID := strings.TrimSpace(req.GlobalProjectID)
	if tokenRequestGidContradicts(r, requestGID) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	resolved := h.resolveSyncProject(req.ProjectID, requestGID)
	if resolved.status != 0 {
		http.Error(w, `{"error":"`+resolved.msg+`"}`, resolved.status)
		return
	}
	project := resolved.project
	hosted := resolved.hosted
	if tokenGidContradicts(r, h.Database, requestGID, resolved) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	// A hosted project has no local project_members row: access is the grant
	// carried by the signed read token or by the custodian's sync credentials.
	// Requiring memberFor here emptied auto_sync_paths for every offline pull
	// (INV-03). Non-hosted projects keep the exact membership check.
	if tokenProject == 0 {
		if hosted {
			// Camino hosted: Basic Auth valida el usuario local, no la
			// pertenencia al proyecto remoto (F-03/IDOR, reproducido en
			// 24.7-07). Exigir memberFor local o remote_project_members
			// aprobada para este caller, igual que el push hosted (24.2,
			// D-04/D-05, INV-16). Fail closed: 403, sin self-heal ni Bearer
			// obligatorio.
			memberOK := false
			if member, mErr := h.memberFor(req.ProjectID, userID); mErr == nil && member != nil {
				memberOK = true
			}
			if !memberOK {
				memberOK = remoteApprovedMemberForCaller(h.Database, req.ProjectID, userID, r)
			}
			if !memberOK {
				http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
				return
			}
		} else if _, err := h.memberFor(req.ProjectID, userID); err != nil {
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
	}
	// A server owner connecting has, as its first task on this project, to
	// check what the custodian left pending for transfer.
	h.requeuePendingServerToOwnerOnReconnect(project.ID)
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		http.Error(w, `{"error":"failed to access project"}`, http.StatusInternalServerError)
		return
	}
	// SC3: a hosted resolution carrying gid reads/writes the gid-keyed
	// manifest cache so a same-int local homonym never poisons it; every
	// other resolution keeps the int key exactly as before.
	var baseStr string
	if hosted && strings.TrimSpace(requestGID) != "" {
		baseStr, _ = h.Database.GetProjectManifestCache(project.ID, requestGID)
	} else {
		baseStr, _ = h.Database.GetProjectManifestCache(project.ID)
	}
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		http.Error(w, `{"error":"failed to read project tree"}`, http.StatusInternalServerError)
		return
	}
	if hosted && strings.TrimSpace(requestGID) != "" {
		h.Database.SetProjectManifestCacheGlobal(requestGID, manifest.Marshal())
	} else {
		h.Database.SetProjectManifestCache(project.ID, manifest.Marshal())
	}
	since, _ := sync.LoadManifest(req.Since)
	ops := sync.ComputeDelta(manifest, since)

	// Auto-sync delivery (R22-04): the list is generated by the server from
	// the owner's stored marking only — the request body is never consulted
	// for path or flag values. Each candidate path is re-checked against the
	// caller's own membership (the server's data, not any client claim)
	// before it enters the response: a flagged path outside the caller's
	// sections is simply not delivered, not an error. This is the one place
	// content reaches a collaborator without their per-file decision, so the
	// entitlement check runs on every pull, never cached (T-22-05-01).
	// 23.19-fix: the effective extension-rule policy is part of what a
	// custodio must honour when serving, not only a classification applied to
	// future pushes. Without this, files already in the tree were delivered
	// as unclassified even though the project had ".mp4 → Persistente" etc.
	effectiveRules, _ := loadExtensionRulesForScope(h.Database, project.ID)
	defaultCat := h.Database.GetDefaultFingerprintCategory()

	marked, err := h.Database.ListAutoSyncPaths(project.ID)
	if err != nil {
		// Fail closed: a broken lookup must never widen the list.
		slog.Warn("sync/pull: auto-sync path lookup failed", "error", err)
		marked = nil
	}

	// Gap 24-gap-01: exclude project_file paths from auto-sync — they must
	// always go through reviewed mode (Entrantes) even if auto_sync=1.
	// Build a map of path -> kind for all persistent resources.
	persistentResources, err := h.Database.ListPersistent(project.ID)
	projectFilePaths := make(map[string]bool)
	if err == nil {
		for _, pr := range persistentResources {
			if pr.Kind == db.PersistentKindProjectFile {
				projectFilePaths[pr.ResourcePath] = true
			}
		}
	} else {
		slog.Warn("sync/pull: persistent resource lookup failed, project_file filter skipped", "error", err)
	}

	// Apply the policy to the paths the custodio is actually serving. Rules
	// never change the canonical tree: they only decide delivery mode.
	autoSyncCandidates := make(map[string]bool, len(marked))
	for _, p := range marked {
		autoSyncCandidates[p] = true
	}
	for path := range manifest {
		decision := extensionRuleDecision(defaultCat, effectiveRules, path)
		if !decision.Persistent || decision.Skip {
			continue
		}
		if decision.PersistentKind == db.PersistentKindProjectFile {
			projectFilePaths[path] = true
			// A file force-marked as project_file must never auto-apply, even
			// if it also carries an old persistent mark (gap 24-gap-01).
			delete(autoSyncCandidates, path)
		} else {
			autoSyncCandidates[path] = true
		}
	}

	autoSyncPaths := make([]string, 0, len(autoSyncCandidates))
	for p := range autoSyncCandidates {
		// D-24.7-06: el grant de invitación es de proyecto completo. folder_path
		// solo se usa al registrar al invitado en el primer push (handlePush);
		// pull/manifest/file no filtran por carpeta. Cualquier miembro con acceso
		// válido ve todo el proyecto, por lo que no se acota por sección aquí.
		if p == "" || projectFilePaths[p] {
			continue
		}
		autoSyncPaths = append(autoSyncPaths, p)
	}
	sort.Strings(autoSyncPaths)

	// Ship the owner's project_file marks for the collaborator's workspace.
	// Since 23.19-10 the "Guardar copia" action is decided in GetDecisionMatrix
	// by the file category (only project files), not by ListPersistentKinds.
	projectFilePathsList := make([]string, 0, len(projectFilePaths))
	for p := range projectFilePaths {
		projectFilePathsList = append(projectFilePathsList, p)
	}
	sort.Strings(projectFilePathsList)

	// Force-push delivery (22-13/R22-04): the owner's intents are drained
	// here, at pull time, because the owner cannot write this DB. Every
	// forced path gets the same entitlement re-check as auto-sync (the
	// server's data, never a client claim) — an out-of-section path is
	// silently dropped, and a path no longer in the owner's manifest is
	// skipped. Delivered paths ride the ordinary ops (so reviewed-mode
	// clients stage them as incoming changes) plus the dedicated
	// force_push_paths field, which lets a client in auto-apply mode deflect
	// them to review instead of auto-applying (handled client-side, 22-13-02).
	// Force-push intents are addressed to a member user id. A token principal
	// has none, so it neither drains nor receives them; it still receives the
	// canonical tree through the ordinary ops above.
	forced := []string(nil)
	if tokenProject == 0 && !hosted {
		forced, err = h.Database.TakeForcePushPaths(project.ID, userID)
		if err != nil {
			// Fail closed: a broken lookup must never widen delivery.
			slog.Warn("sync/pull: force-push intent lookup failed", "error", err)
			forced = nil
		}
	}
	forcePushPaths := make([]string, 0, len(forced))
	if len(forced) > 0 {
		existing := make(map[string]bool, len(ops))
		for _, op := range ops {
			existing[op.Path] = true
		}
		for _, p := range forced {
			// D-24.7-06: entrega completa del proyecto; sin acotar por sección del miembro.
			if p == "" {
				continue
			}
			meta, ok := manifest[p]
			if !ok {
				continue // no longer part of the owner's tree
			}
			forcePushPaths = append(forcePushPaths, p)
			if existing[p] {
				continue // already an ordinary op of this pull
			}
			// Append only. Safe without re-sorting: every forced path lives
			// in the current manifest, so it can never be a delete target or
			// a move's removed source, and the client's applier sorts the
			// batch anyway.
			ops = append(ops, sync.Op{Type: "upload", Path: p, Size: meta.Size})
		}
	}

	// 23.14: ack owner_push markers — the collaborator has pulled, so the
	// owner's pending shipment for this collaborator is delivered. Clear the
	// parking row so it stops showing as "pending" on the owner's side.
	h.Database.ClearOwnerPush(req.ProjectID, userID)

	// Transfer trace (R22-02): the pull exchange completed on the owner
	// side. Attributed to the pulling principal so the feed names a person.
	h.Database.LogActivity(userID, "sync_pull_received", project.Name,
		fmt.Sprintf("Contenido servido al colaborador (%d operación(es))", len(ops)))

	// 23.18 (D-07): serve authority-signed deferred rows parked for this
	// principal through the SAME pull response. No second endpoint and no
	// second pull loop: the custodian only parks and serves the opaque
	// payload, the recipient imports it into its own pending panel and
	// accepts with the token the authority already signed (INV-01/02/10).
	deferredInbox := []db.InboxEntry{}
	if queued, qerr := h.Database.GetQueuedInbox(200); qerr == nil {
		caller := strings.TrimSpace(GetUsername(r))
		for _, e := range queued {
			if !IsDeferredInboxKind(e.Kind) {
				continue
			}
			// member_added is addressed to the project OWNER (PRODUCT deferred
			// delivery 5), never to the member it describes. Serving it to
			// every project puller leaked "Se ha unido un miembro" into the
			// new collaborator's own queue. Only the owner's pull receives it;
			// the single isPullProjectOwner resolver also covers hosted
			// synthetic projects (OwnerID=0) via the bound owner DID.
			if e.Kind == "member_added" && !isPullProjectOwner(h.Database, project, hosted, userID, r) {
				continue
			}
			// member_revoked is addressed to its SUBJECT only: project-scoped
			// rows otherwise reach every puller of the project. Serve it only
			// when the caller resolves to the payload's member DID.
			if e.Kind == "member_revoked" {
				var rp struct {
					MemberDID string `json:"member_did"`
				}
				_ = json.Unmarshal([]byte(e.Payload), &rp)
				subject := normalizeInviteDID(strings.TrimSpace(rp.MemberDID))
				if subject == "" {
					subject = normalizeInviteDID(strings.TrimSpace(e.OriginDID))
				}
				callerDID := callerRegistrationDID(r)
				if callerDID == "" || !strings.EqualFold(subject, callerDID) {
					continue
				}
			}
			if e.ProjectID == req.ProjectID {
				deferredInbox = append(deferredInbox, e)
				continue
			}
			// Global rows (project_id=0, e.g. a DID contact request) are only
			// served to the DID they name. The shared writer stores that DID in
			// origin_did / origin, not in dest_did (which is the legacy
			// "owner" marker), so compare those and the signed payload.
			if e.ProjectID != 0 {
				continue
			}
			var signed struct {
				DID string `json:"did"`
			}
			_ = json.Unmarshal([]byte(e.Payload), &signed)
			targets := []string{e.OriginDID, e.MemberDID, signed.DID}
			for _, target := range targets {
				if target = strings.TrimSpace(target); target != "" && caller != "" && strings.EqualFold(target, caller) {
					deferredInbox = append(deferredInbox, e)
					break
				}
			}
		}
	}

	// Same stable fingerprint as /api/sync/manifest, so the client can detect a
	// classification-only change even when the tree is unchanged — without
	// mistaking rewritten row ids/timestamps for a policy change.
	if snapshot := classificationFingerprint(h.Database, project.ID); snapshot != "" {
		w.Header().Set("X-EspejoSync-Rules", snapshot)
	}

	// 23.19-fix: a collaborator that joined with the authority's token while
	// the owner slept has only the read grant, so its row has no Basic Auth
	// pair and every write 401s. Hand out the custodio's already-issued hosted
	// credentials OVER THIS TOKEN-AUTHENTICATED READ: no new credential or
	// approval is created (INV-01/10), the token is scoped to this project by
	// the guard above, and the pair is what the authority issued at host time.
	var writeUsername, writePassword string
	// qt5 Task 3c: the handed pair is the per-project hosted pair minted for
	// THIS project's grant (hosted_<gid>, issued at host time to the
	// project's members), so it belongs to the token caller's own project
	// principal — never another principal's credentials. It is handed only
	// to write-capable tokens (rw/unspecified); a read-only token receives
	// no write pair. Revoked DIDs never reach this point (token fence).
	if tokenProject > 0 && (strings.TrimSpace(GetTokenAccess(r)) == "" || strings.TrimSpace(GetTokenAccess(r)) == "rw") {
		// Global-preferring read: the pair was minted global-keyed at accept
		// time; a local-key-only read emitted an empty pair and the offline
		// collaborator could never reconcile its stored credentials.
		hostedIdentity := &db.RemoteProject{ProjectID: project.ID, GlobalProjectID: globalProjectIDFor(h.Database, project.ID)}
		writeUsername, _ = getHostedSyncUserSetting(h.Database, hostedIdentity)
		writePassword, _ = getHostedSyncPassSetting(h.Database, hostedIdentity)
	}

	// Serve collaborator pending changes parked in this custodian to the
	// owner when pulling a hosted project. qt5 Task 3c: ONLY the strict
	// project owner (isPullProjectOwner) consumes/acks this queue — a
	// token-scoped non-owner pull still receives the tree and rows addressed
	// to them, but must never ack the owner's collaborator->owner queue
	// (the old `|| tokenScoped` annulled the strict owner check). B+C
	// deletes the old HasActiveRemoteProject shortcut: a remote_projects
	// row was never proof of a grant, only a route. The token is the grant.
	// Mark delivered rows so they are not re-sent on later pulls.
	var collaboratorChanges []map[string]interface{}
	if hosted {
		isOwner := isPullProjectOwner(h.Database, project, hosted, userID, r)
		if isOwner {
			pending, perr := h.Database.GetPendingChanges(project.ID)
			if perr == nil {
				for _, pc := range pending {
					if pc.UserID != userID {
						collaboratorChanges = append(collaboratorChanges, map[string]interface{}{
							"id":       pc.ID,
							"action":   pc.Action,
							"path":     pc.TargetPath,
							"status":   pc.Status,
							"username": pc.Username,
						})
						// Mark as delivered AND remove so subsequent pulls
						// never re-send them (no alert storms).
						_ = h.Database.MarkParkingDelivered(pc.ID, "pending_changes")
					}
				}
			}
		}
	}

	// 22.6-B3: the owner names itself here too, so a client whose remote
	// project row was created without a name (the "card with just an IP")
	// recovers the real name from its first successful pull.

	// Report transfer at the real byte boundary: pull served real ops (and
	// thus real bytes) to the collaborator. real_ack=false: pull serves
	// content; canonical apply happens client-side.
	var pullBytes int64
	for _, op := range ops {
		if op.Type == "upload" || op.Type == "move" {
			if meta, ok := manifest[op.Path]; ok {
				pullBytes += meta.Size
			}
		}
	}
	if pullBytes > 0 {
		// Direction is named from THIS node's side: bytes served out to the
		// puller are an upload here ("subiendo" on the serving UI), even
		// though the requester calls its operation a pull.
		ReportTransferDetailed(
			project.ID, "push", "http", pullBytes, pullBytes,
			"sync", "push", project.Name, "", "", "",
			"", "transfer", "",
			false, false, false,
		)
	}

	// G-24.15-3f: the member_added notice served above was addressed to the
	// project owner (the only puller this branch reaches, OwnerID filter
	// upstream). Ack it delivered so it leaves the queued serve set; a
	// failed ack is logged and the row is simply re-served on the next
	// pull — never silently dropped. No other Kind is acked here.
	for _, e := range deferredInbox {
		if e.Kind != "member_added" && e.Kind != "member_revoked" {
			continue
		}
		if err := h.Database.MarkInboxDelivered(e.ID); err != nil {
			slog.Warn("member_added: failed to ack delivered notice", "id", e.ID, "error", err)
		}
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"project_name":       project.Name,
		"manifest":           manifest.Marshal(),
		"ops":                ops,
		"auto_sync_paths":    autoSyncPaths,
		"force_push_paths":   forcePushPaths,
		"project_file_paths": projectFilePathsList,
		// 23.19-fix: the authority's rule POLICY travels with the tree, not
		// just its result (persistent marks). The custodian and collaborators
		// mirror it into their own project instance so rules are visible and
		// future pushes classify files the same way while the owner sleeps.
		"extension_rules": effectiveRules,
		"write_username":  writeUsername,
		"write_password":  writePassword,
		"deferred_inbox":  deferredInbox,
		// Pending changes parked by collaborators in this custodian, delivered
		// to the owner on pull so changes flow servidor→owner even when the
		// server cannot push proactively.
		"collaborator_changes": collaboratorChanges,
		// 24.19-08: restricciones de sincronización propias del colaborador (para
		// que su nodo pueda mostrar qué cambios quedan bloqueados antes de enviar).
		"collaborator_restrictions": func() []db.CollaboratorRule {
			rules, rerr := h.Database.GetCollaboratorRules(project.ID, userID)
			if rerr != nil || rules == nil {
				return []db.CollaboratorRule{}
			}
			return rules
		}(),
	})

	// 24.15-11 (S1/Z5): the pull-served final report above was only a
	// delivery marker at the real byte boundary — leaving it readable
	// painted a static bytes==total "bajando" phantom on the custodian
	// (and the pulling node) until the 5-minute TTL expired. Clear that
	// exact composite key now that the response is delivered, mirroring
	// the chunk-session final clear in upload.go. Live per-file serve
	// reports (direction upload, separate key) are untouched.
	if pullBytes > 0 {
		clearTransferComposite(project.ID, "sync", "push", "")
	}

	// D-14/BL-01: a pull only serves content — it never releases the lock.
	// locked_until_synced is an explicit owner decision and stays set until
	// POST /api/projects/unlock, even after the collaborator has pulled. An
	// implicit clear here made the owner's UI show the project unlocked
	// without any decision on their part (C12/D12).
}

// handleForcePush lets the owner enqueue a forced delivery of the project's
// non-persistent files to selected collaborators (22-13/R22-04). The endpoint
// only records the intent — actual delivery happens on the collaborator's next
// pull (handlePull drains force_push_intents). It never applies anything by
// itself: content still lands as an incoming change subject to the
// collaborator's review, exactly like a normal push.
//
// Path selection: an empty `paths` means "every non-persistent file of the
// project" — everything in the owner's manifest with no exact
// persistent_resources row (IsPersistent semantics: whole paths only, no
// prefix expansion, T-22-05-02). An explicit `paths` list is intersected
// against the manifest and the persistent set too: persistent files are
// always out of scope, they already have their own delivery channel.
//
// Per-target handling: membership is re-checked against the server's data
// before enqueueing (a revoked member is a failure, not a delivery), the
// owner itself is rejected as a target, and every path is restricted to the
// target's sections via CheckProjectAccess — out-of-section files are dropped
// from that target's intent, never delivered (T-22-05-01).
func (h *SyncHandler) handleForcePush(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	var req struct {
		ProjectID     int64    `json:"project_id"`
		TargetUserIDs []int64  `json:"target_user_ids"`
		Paths         []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if !h.Database.IsProjectOwner(project.ID, userID) {
		http.Error(w, `{"error":"solo el propietario puede forzar una sincronización"}`, http.StatusForbidden)
		return
	}
	if len(req.TargetUserIDs) == 0 {
		http.Error(w, `{"error":"target_user_ids required"}`, http.StatusBadRequest)
		return
	}

	// Resolve the forced path set once, from the current owner manifest.
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		http.Error(w, `{"error":"failed to access project"}`, http.StatusInternalServerError)
		return
	}
	baseStr, _ := h.Database.GetProjectManifestCache(project.ID)
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		http.Error(w, `{"error":"failed to read project tree"}`, http.StatusInternalServerError)
		return
	}
	h.Database.SetProjectManifestCache(project.ID, manifest.Marshal())

	persistent, err := h.Database.ListPersistentPaths(project.ID)
	if err != nil {
		// Fail closed: a broken lookup must never widen the forced set to
		// include persistent files.
		slog.Warn("sync/force-push: persistent path lookup failed", "error", err)
		persistent = nil
	}
	persistentSet := make(map[string]bool, len(persistent))
	for _, p := range persistent {
		persistentSet[p] = true
	}

	var paths []string
	if len(req.Paths) == 0 {
		paths = make([]string, 0, len(manifest))
		for p := range manifest {
			if !persistentSet[p] {
				paths = append(paths, p)
			}
		}
	} else {
		// Explicit list: keep only paths that exist in the owner's tree AND
		// are non-persistent. A deleted file cannot be forced; a persistent
		// file is always out of scope.
		paths = make([]string, 0, len(req.Paths))
		for _, p := range req.Paths {
			if _, ok := manifest[p]; ok && !persistentSet[p] {
				paths = append(paths, p)
			}
		}
	}
	// Deterministic intent content: manifest iteration is map order, and the
	// stored paths_json (and thus delivery order) should not vary per run.
	sort.Strings(paths)

	enqueued := 0
	failed := []failedTarget{}
	for _, targetID := range req.TargetUserIDs {
		if targetID == userID {
			failed = append(failed, failedTarget{UserID: targetID, Reason: "es el propietario"})
			continue
		}
		if _, err := h.Database.GetProjectMember(project.ID, targetID); err != nil {
			failed = append(failed, failedTarget{UserID: targetID, Reason: "no es miembro"})
			continue
		}
		// Restrict to the member's sections: out-of-section files are dropped
		// from this target's intent, not delivered (same entitlement rule as
		// auto-sync, T-22-05-01).
		allowed := make([]string, 0, len(paths))
		for _, p := range paths {
			if h.Database.CheckProjectAccess(targetID, project.ID, p, false) {
				allowed = append(allowed, p)
			}
		}
		if err := h.Database.EnqueueForcePush(project.ID, targetID, allowed); err != nil {
			slog.Warn("sync/force-push: enqueue failed", "user_id", targetID, "error", err)
			failed = append(failed, failedTarget{UserID: targetID, Reason: "error interno"})
			continue
		}
		enqueued++
		h.Database.LogActivity(userID, "force_push", project.Name,
			fmt.Sprintf("Sincronización forzada programada para el usuario %d (%d ruta(s))", targetID, len(allowed)))
	}
	// Stamp last_ping_at so collaborators see there are new changes
	if enqueued > 0 {
		h.Database.UpdateProjectLastPingAt(project.ID)
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"enqueued": enqueued,
		"failed":   failed,
	})
}

// handlePingStatus returns the last ping timestamp and notified count for a project.
// Mounted under Basic Auth at /api/sync/ping-status (dual-mount like exclusions)
// for collaborator-to-owner polling.
func (h *SyncHandler) handlePingStatus(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	projectID, err := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	_, err = h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if _, err := h.memberFor(projectID, userID); err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	status, err := h.Database.GetProjectPingStatus(userID, projectID)
	if err != nil {
		http.Error(w, `{"error":"failed to get ping status"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

type failedTarget struct {
	UserID int64  `json:"user_id"`
	Reason string `json:"reason"`
}

// handleManifestGet serves the owner's canonical manifest with an ETag so
// collaborators can skip the pull entirely when nothing changed. A client
// that already stores the manifest string sends If-None-Match: <short hash>;
// a match answers 304 Not Modified without computing ops or payloads.
func (h *SyncHandler) handleManifestGet(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	tokenProject := GetTokenProject(r)
	projectID, err := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	// INV-16: a read token is scoped to the single project it names, checked
	// before any canonical manifest is computed for a different tree.
	if tokenProject > 0 && projectID != tokenProject {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	// SC3: gid-bearing manifest requests resolve by global identity only.
	requestGID := strings.TrimSpace(r.URL.Query().Get("global_project_id"))
	if tokenRequestGidContradicts(r, requestGID) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	resolved := h.resolveSyncProject(projectID, requestGID)
	if resolved.status != 0 {
		http.Error(w, `{"error":"`+resolved.msg+`"}`, resolved.status)
		return
	}
	project := resolved.project
	hosted := resolved.hosted
	if tokenGidContradicts(r, h.Database, requestGID, resolved) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	if tokenProject == 0 {
		if hosted {
			// Camino hosted: exigir memberFor local o remote_project_members
			// aprobada para este caller (F-03/IDOR; gate igual que push
			// hosted, 24.2 D-04/D-05, INV-16). Fail closed: 403.
			memberOK := false
			if member, mErr := h.memberFor(projectID, userID); mErr == nil && member != nil {
				memberOK = true
			}
			if !memberOK {
				memberOK = remoteApprovedMemberForCaller(h.Database, projectID, userID, r)
			}
			if !memberOK {
				http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
				return
			}
		} else if _, err := h.memberFor(projectID, userID); err != nil {
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
	}
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		http.Error(w, `{"error":"failed to access project"}`, http.StatusInternalServerError)
		return
	}
	// SC3: hosted resolutions carrying gid use the gid-keyed cache.
	var baseStr string
	if hosted && strings.TrimSpace(requestGID) != "" {
		baseStr, _ = h.Database.GetProjectManifestCache(project.ID, requestGID)
	} else {
		baseStr, _ = h.Database.GetProjectManifestCache(project.ID)
	}
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		http.Error(w, `{"error":"failed to read project tree"}`, http.StatusInternalServerError)
		return
	}
	manifestJSON := manifest.Marshal()
	if hosted && strings.TrimSpace(requestGID) != "" {
		h.Database.SetProjectManifestCacheGlobal(requestGID, manifestJSON)
	} else {
		h.Database.SetProjectManifestCache(project.ID, manifestJSON)
	}

	// 23.19-fix (owner): make the effective classification visible on the
	// custodian for troubleshooting. It rides on the ALREADY-MOUNTED manifest
	// endpoint — no new route, surface or second policy vocabulary (INV-18).
	// The header is also present on a 304, which is exactly when a client
	// complains that a rule change was not picked up.
	effectiveRules, _ := loadExtensionRulesForScope(h.Database, project.ID)
	persistentMarks, _ := h.Database.ListPersistent(project.ID)
	autoSyncPaths, _ := h.Database.ListAutoSyncPaths(project.ID)
	projectFilePaths := make([]string, 0, len(persistentMarks))
	for _, mark := range persistentMarks {
		if mark.Kind == db.PersistentKindProjectFile {
			projectFilePaths = append(projectFilePaths, mark.ResourcePath)
		}
	}
	if snapshot := classificationFingerprint(h.Database, project.ID); snapshot != "" {
		w.Header().Set("X-EspejoSync-Rules", snapshot)
	}

	etag := `"` + sync.ShortHash(manifestJSON) + `"`
	w.Header().Set("ETag", etag)

	// A pending force-push intent must break the ETag fast path: delivery
	// happens in handlePull, so returning 304 here would strand the intent
	// forever (the client would skip the pull entirely). Fail open to a full
	// pull on lookup error — the safe direction is delivering, never skipping.
	// 23.14: ack owner_push markers — the collaborator pulled, so the
	// owner's pending shipment for this collaborator is delivered.
	h.Database.ClearOwnerPush(projectID, userID)

	// A server owner connecting has, as its first task on this project, to
	// check what the custodian left pending for transfer. `PullChanges` calls
	// this ETag manifest check first and on an unchanged-tree 304 it never
	// reaches `handlePull`, so requeue + kick the pending server->owner drain
	// here too (not reliant on `HasForcePushIntent`, which is a different
	// pending source).
	h.requeuePendingServerToOwnerOnReconnect(projectID)

	if pending, perr := h.Database.HasForcePushIntent(projectID, userID); r.Header.Get("If-None-Match") == etag && (perr != nil || !pending) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// 22.6-B3: project_name leads the body on purpose. A client that only
	// needs the name (to repair a row that lost it, see
	// SyncClient.repairRemoteProjectName) decodes into a struct with only that
	// field, and Go's encoder emits struct fields in declaration order — so
	// the decoder stops right after the name instead of buffering a manifest
	// that can be megabytes on a big project.
	_ = json.NewEncoder(w).Encode(struct {
		ProjectName      string            `json:"project_name"`
		Manifest         string            `json:"manifest"`
		ETag             string            `json:"etag"`
		ExtensionRules   map[string]string `json:"extension_rules"`
		AutoSyncPaths    []string          `json:"auto_sync_paths"`
		ProjectFilePaths []string          `json:"project_file_paths"`
	}{
		ProjectName:      project.Name,
		Manifest:         manifestJSON,
		ETag:             etag,
		ExtensionRules:   effectiveRules,
		AutoSyncPaths:    autoSyncPaths,
		ProjectFilePaths: projectFilePaths,
	})
}

// countingResponseWriter wraps an http.ResponseWriter to count the bytes
// actually written through Write. handleFile uses it to report real transferred
// bytes after http.ServeContent completes instead of pre-declaring info.Size()
// (WR-01: never over-report on client abort or mid-download network failure).
type countingResponseWriter struct {
	http.ResponseWriter
	written int64
	// onWrite, when set, fires after each successful Write with the
	// running total of bytes actually streamed (24.15-11 S3: live
	// download reporting on the custodian during a served pull).
	onWrite func(written int64)
}

func (w *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.written += int64(n)
	if n > 0 && w.onWrite != nil {
		w.onWrite(w.written)
	}
	return n, err
}

// handleFile streams a single file from the project tree (used by pull).
// Uses pathguard for canonical root boundary.
func (h *SyncHandler) handleFile(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	tokenProject := GetTokenProject(r)
	projectID, err := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	// INV-16: never open a tree outside the one named in the token. This runs
	// before the pathguard below, so a cross-project path cannot be probed
	// through a different project id.
	if tokenProject > 0 && projectID != tokenProject {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	rel := strings.TrimPrefix(filepath.ToSlash(r.URL.Query().Get("path")), "/")
	if rel == "" || rel == ".." || strings.HasPrefix(rel, "../") {
		http.Error(w, `{"error":"path required"}`, http.StatusBadRequest)
		return
	}
	// SC3: gid-bearing file requests resolve by global identity only, so a
	// same-int local homonym tree can never serve the bytes.
	requestGID := strings.TrimSpace(r.URL.Query().Get("global_project_id"))
	if tokenRequestGidContradicts(r, requestGID) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	resolved := h.resolveSyncProject(projectID, requestGID)
	if resolved.status != 0 {
		http.Error(w, `{"error":"`+resolved.msg+`"}`, resolved.status)
		return
	}
	project := resolved.project
	hosted := resolved.hosted
	if tokenGidContradicts(r, h.Database, requestGID, resolved) {
		http.Error(w, `{"error":"el token solo autoriza este proyecto"}`, http.StatusForbidden)
		return
	}
	if tokenProject == 0 {
		if hosted {
			// Camino hosted: exigir memberFor local o remote_project_members
			// aprobada para este caller (F-03/IDOR; gate igual que push
			// hosted, 24.2 D-04/D-05, INV-16). Fail closed: 403.
			memberOK := false
			if member, mErr := h.memberFor(projectID, userID); mErr == nil && member != nil {
				memberOK = true
			}
			if !memberOK {
				memberOK = remoteApprovedMemberForCaller(h.Database, projectID, userID, r)
			}
			if !memberOK {
				http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
				return
			}
		} else if _, err := h.memberFor(projectID, userID); err != nil {
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
	}
	projectDir := projectDirFor(project, h.StorageRoot)

	// pathguard and project-root isolation are kept for every principal,
	// token or Basic Auth — the token only replaces the member lookup.
	// Use pathguard to resolve and validate the path
	_, relPath, err := ResolvePath(projectDir, rel)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	defer root.Close()

	f, err := root.OpenFile(relPath, os.O_RDONLY, 0)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, info.Name()))
	// Wrap the response writer to count the bytes actually streamed to the
	// client. http.ServeContent may write fewer bytes than info.Size() when
	// the client aborts or the network fails mid-download; reporting
	// info.Size() up front would over-report transfer progress (WR-01).
	cw := &countingResponseWriter{ResponseWriter: w}
	// 24.15-11 (S3): report live during streaming (real written bytes
	// only, same composite key as the final report below) so the serving
	// node's UI paints the transfer DURING the stream instead of showing
	// nothing until each file completes. Direction is named from this
	// node's side: bytes served out are an upload here ("subiendo" on the
	// serving UI), for the owner serving a custodian exactly as for a
	// custodian serving a collaborator.
	cw.onWrite = func(written int64) {
		ReportTransferDetailed(
			projectID, "upload", "http", written, info.Size(),
			"sync", "upload", project.Name, "", "", "",
			"", "transfer", "",
			false, false, false,
		)
	}
	http.ServeContent(cw, r, info.Name(), info.ModTime(), f)
	// Serve-side reports are transient progress, mirroring the pull-served
	// clear in handlePull: clear the live composite on completion instead
	// of leaving a static bytes==total entry readable until TTL. (Before
	// the direction rename this final was direction "download", invisible
	// to push/status; as "upload" it collided with receiver upload
	// composites under the same key.)
	clearTransferComposite(projectID, "sync", "upload", "")
}

// handleDecide is definitive in one call: on a still-pending row, approve
// applies the staged bytes first (the retired /api/sync/review step, inlined)
// and reject preserves them as a backup without touching the tree; on an
// already-applied row, approve keeps it and reject restores the snapshot.
// On reject with permanent_refusal=true, creates a standing exclusion
// anchored to the change's content hash.
func (h *SyncHandler) handleDecide(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	var req struct {
		ProjectID              int64  `json:"project_id"`
		ChangeID               int64  `json:"change_id"`
		Decision               string `json:"decision"`                 // approve | reject
		PermanentRefusal       bool   `json:"permanent_refusal"`        // opt-in: make this content permanently refused
		PermanentRefusalReason string `json:"permanent_refusal_reason"` // optional reason for the permanent refusal
		RejectionReason        string `json:"rejection_reason"`         // motivo del rechazo, persistido para el colaborador (24.7-12)
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		http.Error(w, `{"error":"decision must be approve or reject"}`, http.StatusBadRequest)
		return
	}
	// 24.7-08: la fila virtual transfer_ownership (ChangeID: -1) no es un
	// cambio real de pending_changes y nunca llega a /api/sync/decide desde
	// la UI (solo accept, gestionado por /api/projects/transfer-ownership).
	// Si alguien intenta reject en -1, devolvemos un error honesto en español
	// en vez del 404 de "change not found" (INV-13: no botón muerto).
	if req.ChangeID == -1 && req.Decision == "reject" {
		http.Error(w, `{"error":"No se puede rechazar esta acción"}`, http.StatusBadRequest)
		return
	}
	// Hardening (G-22.12-2-4 / T-22.12-11-01): ownership/entitlement guard
	// runs BEFORE any change lookup. An incoming-shaped or foreign id is
	// rejected before pending_changes is ever read, so no wrong-apply is
	// possible under id collision.
	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil || project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can decide changes"}`, http.StatusForbidden)
		return
	}
	change, err := h.Database.GetPendingChange(req.ChangeID)
	if err != nil || change.ProjectID != req.ProjectID {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	if change.Status != "pending" && change.Status != "applied" {
		http.Error(w, `{"error":"change is not pending or applied"}`, http.StatusConflict)
		return
	}

	// Hosted changes reach this row through the existing bridge forward:
	// the custodian parks the collaborator push and forwards it to the
	// owner's /api/sync/push, which stages the bytes HERE as a normal local
	// pending row. The authority therefore decides on its own tree and the
	// custodian mirror updates on its next pull — the custodian executes no
	// approval of its own (INV-01/02/04). One decision core, no relay route.
	canonicalState, execErr := h.executePendingDecision(project, change, req.Decision, userID, pendingDecisionOptions{
		rejectionReason:        req.RejectionReason,
		permanentRefusal:       req.PermanentRefusal,
		permanentRefusalReason: req.PermanentRefusalReason,
	})
	if execErr != nil {
		slog.Error("sync/decide: decision failed", "change_id", req.ChangeID, "error", execErr)
		http.Error(w, `{"error":`+strconv.Quote(execErr.Error())+`}`, http.StatusInternalServerError)
		return
	}
	// 23.17.1-12 (D-23/INV-12): publish the canonical state alongside the
	// legacy message so the UI can name the real backend outcome. Additive:
	// no existing field is removed. Other decide routes stay unchanged.
	json.NewEncoder(w).Encode(map[string]string{
		"message": "change " + req.Decision + "d",
		"status":  canonicalState,
	})
}

type pendingDecisionOptions struct {
	rejectionReason        string
	permanentRefusal       bool
	permanentRefusalReason string
}

// executePendingDecision runs one authority decision over a local parking
// row behind the gate-cookie owner route (/api/sync/decide). Hosted
// collaborator changes arrive here as ordinary local pending rows (the
// custodian forwards them with the existing bridge drain), so there is one
// semantics for "the authority decided": parked→approved→applied on
// approve, parked→rejected on reject — never executed on the custodian.
//
// A row still `pending` was never applied to the tree: approving applies its
// staged bytes first (the retired /api/sync/review step, inlined here so
// decide is definitive in one call), and rejecting never reverts — there is
// nothing to restore — it preserves the staged version as a safety backup
// and records the rejection. A row already `applied` (resolve/theirs path)
// keeps the historical keep/restore semantics.
func (h *SyncHandler) executePendingDecision(project *db.Project, change *db.PendingChange, decision string, reviewerID int64, opts pendingDecisionOptions) (string, error) {
	projectDir := projectDirFor(project, h.StorageRoot)
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	cleanupDir := ""
	if strings.TrimSpace(change.SnapshotPath) != "" {
		cleanupDir = filepath.Join(dataRoot, filepath.FromSlash(change.SnapshotPath))
	}

	if decision == "approve" && change.Status == "pending" {
		projectName := filepath.Base(projectDir)
		if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
			projectName = project.Name
		}
		snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", fmt.Sprintf("%d", change.ID))
		if err := h.applyChange(projectDir, change, snapshotDir, project.ID, reviewerID); err != nil {
			return "", fmt.Errorf("no se pudo aplicar el cambio: %w", err)
		}
		relSnapshot := filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", fmt.Sprintf("%d", change.ID)))
		if err := h.Database.MarkPendingChangeApplied(change.ID, relSnapshot); err != nil {
			return "", fmt.Errorf("failed to update status")
		}
		change.Status = "applied"
		change.SnapshotPath = relSnapshot
		cleanupDir = snapshotDir
	}

	if decision == "reject" {
		if change.Status == "applied" {
			if err := h.revertChange(projectDir, change); err != nil {
				return "", fmt.Errorf("failed to revert: %w", err)
			}
		} else {
			// Pending rows never touched the tree: preserve the staged
			// version as a safety backup (same posture as resolve/mine),
			// then drop the staged copy. The collaborator keeps its own
			// workspace copy either way (INV-07).
			backupRel := h.preserveStagedAsBackup(projectDir, change)
			_ = backupRel
			if err := h.removeStaged(projectDir, change); err != nil {
				slog.Warn("sync/decide: staged cleanup failed", "change_id", change.ID, "error", err)
			}
		}
		err := h.Database.WithTx(func(tx *sql.Tx) error {
			if err := h.Database.RejectPendingChange(change.ID, reviewerID, opts.rejectionReason, tx); err != nil {
				return err
			}
			// If the owner asked for permanent refusal, create the exclusion.
			if opts.permanentRefusal {
				if change.ContentHash == "" {
					return fmt.Errorf("content hash is empty: cannot create permanent refusal for this change")
				}
				outcome, err := h.Database.AddProjectExclusionIfAbsent(project.ID, change.ContentHash, change.TargetPath, opts.permanentRefusalReason, reviewerID, tx)
				if err != nil {
					return err
				}
				// Write audit row only for created or reactivated (not for already_active no-op).
				// Use a distinct action name for the review-screen permanent refusal,
				// separate from the manual exclusion_created in exclusions.go.
				if outcome == db.ExclusionCreated || outcome == db.ExclusionReactivated {
					action := "permanent_refusal"
					details := fmt.Sprintf("Rechazo definitivo desde revisión: %s", change.TargetPath)
					if opts.permanentRefusalReason != "" {
						details += fmt.Sprintf(" (%s)", opts.permanentRefusalReason)
					}
					if outcome == db.ExclusionReactivated {
						details = fmt.Sprintf("Rechazo definitivo restaurado desde revisión: %s", change.TargetPath)
						if opts.permanentRefusalReason != "" {
							details += fmt.Sprintf(" (%s)", opts.permanentRefusalReason)
						}
					}
					if err := h.Database.LogActivity(reviewerID, action, change.TargetPath, details, tx); err != nil {
						return err
					}
				}
			}
			details := fmt.Sprintf("Tu cambio fue rechazado: %s", change.TargetPath)
			if opts.rejectionReason != "" {
				details += fmt.Sprintf(" Motivo: %s", opts.rejectionReason)
			}
			return h.Database.LogActivity(change.UserID, "rejected", change.TargetPath, details, tx)
		})
		if err != nil {
			return "", fmt.Errorf("failed to update status")
		}
	} else {
		// Approve: ignore any permanent_refusal fields — approving and refusing
		// are opposite intents; a request carrying both is a client bug.
		err := h.Database.WithTx(func(tx *sql.Tx) error {
			// Escribir el estado intermedio observable `approved` en la fila
			// de parking ANTES de pasar a `applied` (estado real de cambio,
			// fase intermedia honesta entre parked y applied) (24.7-05,
			// D-24.7-05).
			if err := h.Database.SetParkingStateApproved(change.ID, tx); err != nil {
				return err
			}
			if err := h.Database.ApproveAppliedChange(change.ID, reviewerID, tx); err != nil {
				return err
			}
			return h.Database.LogActivity(change.UserID, "accepted", change.TargetPath,
				fmt.Sprintf("Tu cambio fue aceptado: %s", change.TargetPath), tx)
		})
		if err != nil {
			return "", fmt.Errorf("failed to update status")
		}
	}
	// Stamp last_ping_at so collaborators see there are new changes
	h.Database.UpdateProjectLastPingAt(project.ID)
	if cleanupDir != "" {
		os.RemoveAll(cleanupDir)
	}
	canonicalState := "rejected"
	if decision == "approve" {
		canonicalState = "applied"
	}
	return canonicalState, nil
}

// preserveStagedAsBackup copies a pending row's staged bytes into the
// project's .espejosync/backups/<timestamp>/ tree (the same safety net
// resolveMine uses), so rejecting a never-applied change costs the owner
// nothing they cannot undo. Best-effort: returns "" when nothing is staged
// or the copy fails — a failed copy never blocks the owner's decision.
func (h *SyncHandler) preserveStagedAsBackup(projectDir string, change *db.PendingChange) string {
	staged := stagedPendingPath(h.StorageRoot, projectDir, h.TempDir, change)
	info, err := os.Stat(staged)
	if err != nil {
		return ""
	}
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	projectName := filepath.Base(projectDir)
	if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
		projectName = fmt.Sprintf("project-%d", change.ProjectID)
	}
	targetRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))
	if targetRel == "." || targetRel == "" {
		return ""
	}
	ts := time.Now().Format("20060102-150405")
	backupRel := filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "backups", ts, targetRel))
	backupAbs := filepath.Join(dataRoot, filepath.FromSlash(backupRel))

	contentHash := ""
	stored := false
	if h.Database != nil {
		cs := sync.NewContentStore(dataRoot, h.Database)
		if hash, _, storeErr := cs.StoreContentByHash(staged); storeErr == nil && hash != "" {
			contentHash = hash
			storePath := filepath.Join(dataRoot, "storage", "content", contentHash[:2], contentHash)
			if mkErr := os.MkdirAll(filepath.Dir(backupAbs), 0o755); mkErr == nil {
				if linkErr := os.Link(storePath, backupAbs); linkErr == nil {
					stored = true
				} else if copyErr := h.copyFileSafe(dataRoot, storePath, backupAbs); copyErr == nil {
					stored = true
				}
			}
		} else if storeErr != nil {
			slog.Warn("sync/decide: content store failed for staged backup, falling back to physical copy", "change_id", change.ID, "error", storeErr)
		}
	}
	if !stored {
		if err := h.copyFileSafe(dataRoot, staged, backupAbs); err != nil {
			slog.Warn("sync/decide: could not preserve staged version before rejecting", "change_id", change.ID, "path", change.TargetPath, "error", err)
			return ""
		}
	}

	// Best-effort metadata row (links content_hash when available).
	if h.Database != nil {
		if _, err := h.Database.CreateLocalBackupWithHash(change.ProjectID, targetRel, backupRel, "proyecto", "overwrite", info.Size(), nil, contentHash); err != nil {
			slog.Warn("sync/decide: could not record staged backup row", "change_id", change.ID, "error", err)
		}
	}
	return backupRel
}

// applyChange snapshots the current state and applies the change to the tree.
// Uses pathguard for canonical root boundary and post-open identity verification.
func (h *SyncHandler) applyChange(projectDir string, change *db.PendingChange, snapshotDir string, projectID int64, userID int64) error {
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}

	// Gap 24-gap-02: create a safety backup before applying if the owner has
	// local modifications (file exists on disk and hash differs from incoming change).
	// This backup lives under data_root/projects/<name>/.espejosync/backups/.
	targetRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
	targetRel = filepath.Clean(targetRel)
	if err := h.createSafetyBackupIfNeeded(projectDir, projectID, targetRel, change.ContentHash); err != nil {
		// Log but don't fail the apply — backup is best-effort safety net.
		slog.Warn("sync/apply: safety backup creation failed", "path", targetRel, "error", err)
	}

	switch change.Action {
	case "upload", "move":
		finalRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
		finalRel = filepath.Clean(finalRel)

		// Snapshot the current state (if exists) under data_root (snapshotDir).
		if err := h.copyFileSafe(dataRoot, filepath.Join(projectDir, finalRel), filepath.Join(snapshotDir, filepath.FromSlash(change.TargetPath))); err != nil {
			return err
		}

		// Apply the change: copy from wherever the push staged the bytes (the
		// project's .pending when it was writable, otherwise the app-owned
		// staging dir) to the final location.
		pendingPath, err := stagedFile(change.ProjectID, projectDir, h.StorageRoot, h.TempDir, change.UserID, change.TargetPath, change.StagedKey)
		if err != nil {
			return fmt.Errorf("locate staged file: %w", err)
		}
		finalPath := filepath.Join(projectDir, filepath.FromSlash(finalRel))
		finalPath = filepath.Clean(finalPath)

		// D-23.12-05: si la carpeta del proyecto (raíz) no existe, no crearla
		// automáticamente; devolver error claro para confirmación del usuario.
		if _, err := os.Stat(projectDir); os.IsNotExist(err) {
			return fmt.Errorf("No se ha detectado la carpeta del proyecto %s. ¿Aún así quieres continuar?", projectDir)
		}

		// Validate final path stays under projectDir.
		if _, _, err := ResolvePath(projectDir, finalRel); err != nil {
			return fmt.Errorf("resolve final path: %w", err)
		}

		parentDir := filepath.Dir(finalPath)
		clearReadOnlyAttr(projectDir)
		clearReadOnlyAttr(parentDir)
		clearReadOnlyAttr(finalPath)
		if err := os.MkdirAll(parentDir, 0o755); err != nil {
			return fmt.Errorf("create parent dir: %w", err)
		}
		// Windows: quitar el atributo solo lectura si el archivo de destino
		// ya existe (por ejemplo, de un intento previo o de un ZIP), para que
		// pueda sobrescribirlo sin fallar con Access is denied.
		clearReadOnlyAttr(parentDir)
		clearReadOnlyAttr(finalPath)

		// C-04/D-24.3-03: stream the staged bytes into a temporal in the
		// destination directory, accumulate SHA-256 during the copy, verify
		// against change.ContentHash, fsync and atomically rename into place.
		// A hash mismatch aborts without touching the destination and leaves
		// the change pending. No full-file in-memory read/write. Same volume
		// renames the verified staged file directly (see applyStagedContent).
		if err := h.applyStagedContent(projectDir, pendingPath, finalRel, change.ContentHash, change.ID); err != nil {
			return err
		}

		// Remove staged file. In same-volume rename mode the staged file has
		// already been moved into place; a missing source is not an error.
		if err := os.Remove(pendingPath); err != nil && !os.IsNotExist(err) {
			return err
		}

		if change.Action == "move" && change.SourcePath != "" {
			oldRel := filepath.ToSlash(filepath.FromSlash(change.SourcePath))
			oldRel = filepath.Clean(oldRel)
			oldPath := filepath.Join(projectDir, filepath.FromSlash(oldRel))
			if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	case "delete":
		targetRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
		targetRel = filepath.Clean(targetRel)
		if err := h.copyFileSafe(dataRoot, filepath.Join(projectDir, targetRel), filepath.Join(snapshotDir, filepath.FromSlash(change.TargetPath))); err != nil {
			return err
		}
		// Owner delete: move to owner's trash (not hard delete).
		// The trash lives in <projectDir>/.espejosync/trash/ and is recorded
		// with the owner's user_id so only the owner can see/restore it.
		tf, err := sync.TrashFile(projectDir, targetRel)
		if err != nil {
			return fmt.Errorf("trash %s: %w", targetRel, err)
		}
		if tf != nil {
			// Record the trash item for the owner.
			item := db.TrashItem{
				ProjectID:       projectID,
				UserID:          userID, // owner
				RemoteProjectID: 0,      // owner's trash is not tied to a remote project
				OriginalPath:    tf.OriginalPath,
				TrashPath:       filepath.Join(projectDir, filepath.FromSlash(tf.TrashPath)),
				OriginalHash:    "", // hash not readily available here; could be added later
				Size:            tf.Size,
			}
			if _, err := h.Database.AddTrashItem(item); err != nil {
				slog.Warn("sync/review: failed to record trashed file", "path", tf.OriginalPath, "error", err)
			}
		}
	}
	return nil
}

// applyChangeBeforeRename is an injected-failure seam (C-04/D-24.3-03,
// T-24.3-15). When non-nil it is invoked once, after the staged content has
// been verified and the destination is untouched, immediately before the
// atomic rename. Returning an error aborts the apply: any temporal is removed,
// the destination is left byte-for-byte unchanged, and the change stays
// pending. nil in production.
var applyChangeBeforeRename func() error

// applyChangeSameVolumeFn reports whether two paths live on the same volume so
// a verified staged file can be renamed directly instead of re-copied. It is a
// test seam; production uses platformSameVolume.
var applyChangeSameVolumeFn = platformSameVolume

// applyStagedContent places staged content at finalRel under projectDir
// atomically (C-04/D-24.3-03).
//
// Verified-content contract: the SHA-256 of the staged bytes (accumulated
// during the copy in the streaming path, or read with a bounded buffer in the
// rename path) must equal contentHash when a historical hash is present. On
// mismatch nothing is written to the destination and an error is returned; the
// caller leaves the change pending. When contentHash is empty there is no
// historical hash to verify against: the hash is computed, recorded on the
// change (existing column, no schema change, no new reconciliation), and a
// log entry notes it was verified a posteriori.
//
// Same-volume path: verify staged hash, then os.Rename the staged file
// directly onto the destination. Cross-volume path: stream-copy staged -> a
// temporal created in the destination directory accumulating SHA-256, verify,
// fsync, then root.Rename the temporal onto the destination. The temporal is
// always cleaned up; the destination is untouched on any failure before the
// rename, and os.Rename itself is atomic.
func (h *SyncHandler) applyStagedContent(projectDir, stagedAbs, finalRel, contentHash string, changeID int64) error {
	canonRoot, err := filepath.EvalSymlinks(projectDir)
	if err != nil {
		return fmt.Errorf("canonicalize project root: %w", err)
	}
	absFinal, relFinal, err := ResolvePath(projectDir, finalRel)
	if err != nil {
		return fmt.Errorf("resolve final path: %w", err)
	}
	relFinal = filepath.ToSlash(relFinal)
	parentAbs := filepath.Dir(absFinal)

	clearReadOnlyAttr(canonRoot)
	clearReadOnlyAttr(parentAbs)
	clearReadOnlyAttr(absFinal)
	if err := os.MkdirAll(parentAbs, 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	root, err := os.OpenRoot(canonRoot)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	if applyChangeSameVolumeFn(stagedAbs, parentAbs) {
		// Verify staged content with a bounded streaming read, then rename
		// directly. No temporal is created on this path.
		stagedHash, err := sync.HashFile(stagedAbs)
		if err != nil {
			return fmt.Errorf("hash staged file: %w", err)
		}
		if err := verifyAppliedContentHash(stagedHash, contentHash); err != nil {
			return err
		}
		h.recordVerifiedContentHash(changeID, stagedHash, contentHash)
		if applyChangeBeforeRename != nil {
			if err := applyChangeBeforeRename(); err != nil {
				return fmt.Errorf("apply aborted before rename: %w", err)
			}
		}
		if err := os.Rename(stagedAbs, absFinal); err != nil {
			// Cross-device or other rename failure: fall back to verified
			// streaming copy. The staged source is still intact; the
			// destination has not been touched.
			return h.applyStagedCopy(root, canonRoot, stagedAbs, relFinal, absFinal, contentHash, changeID)
		}
		// Post-open identity verification (T-24.3-14) on the published file.
		applied, openErr := root.OpenFile(relFinal, os.O_RDONLY, 0)
		if openErr != nil {
			return fmt.Errorf("open applied file for verification: %w", openErr)
		}
		ok := VerifyHandleIdentity(root, applied, canonRoot, relFinal)
		applied.Close()
		if !ok {
			return fmt.Errorf("post-open identity mismatch on applied file")
		}
		return nil
	}

	return h.applyStagedCopy(root, canonRoot, stagedAbs, relFinal, absFinal, contentHash, changeID)
}

// applyStagedCopy streams stagedAbs into a temporal created in the destination
// directory, accumulating SHA-256 during the copy, verifies the accumulated
// hash, fsyncs, then atomically renames the temporal onto absFinal through
// root. The temporal is removed on every failure path; absFinal is untouched
// until the rename.
func (h *SyncHandler) applyStagedCopy(root *os.Root, canonRoot, stagedAbs, relFinal, absFinal, contentHash string, changeID int64) error {
	parentAbs := filepath.Dir(absFinal)
	clearReadOnlyAttr(parentAbs)
	clearReadOnlyAttr(absFinal)

	tmp, err := os.CreateTemp(parentAbs, ".espejosync-apply-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporal: %w", err)
	}
	tmpName := tmp.Name()
	// Always clean up the temporal; after a successful rename it no longer
	// exists at tmpName.
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()

	in, err := os.Open(stagedAbs)
	if err != nil {
		return fmt.Errorf("open staged file: %w", err)
	}
	hasher := sha256.New()
	// 8 MiB pooled buffer (sync.CopyLarge); the full file is never held in
	// memory, so a multi-GB sparse file applies with bounded heap.
	if _, err := sync.CopyLarge(io.MultiWriter(tmp, hasher), in); err != nil {
		in.Close()
		return fmt.Errorf("copy staged file: %w", err)
	}
	if err := in.Close(); err != nil {
		return fmt.Errorf("close staged file: %w", err)
	}

	gotHash := hex.EncodeToString(hasher.Sum(nil))
	if err := verifyAppliedContentHash(gotHash, contentHash); err != nil {
		return err
	}
	h.recordVerifiedContentHash(changeID, gotHash, contentHash)

	// fsync the temporal before publishing it.
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("fsync temporal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporal: %w", err)
	}

	// relative path of the temporal under canonRoot for os.Root.Rename.
	relTmp, err := filepath.Rel(canonRoot, tmpName)
	if err != nil {
		return fmt.Errorf("rel temporal: %w", err)
	}
	relTmp = filepath.ToSlash(relTmp)

	if applyChangeBeforeRename != nil {
		if err := applyChangeBeforeRename(); err != nil {
			return fmt.Errorf("apply aborted before rename: %w", err)
		}
	}

	if err := root.Rename(relTmp, relFinal); err != nil {
		return fmt.Errorf("rename temporal into place: %w", err)
	}

	// Post-open identity verification (T-24.3-14): the published handle
	// resolves to the expected path under the canonical root.
	applied, err := root.OpenFile(relFinal, os.O_RDONLY, 0)
	if err != nil {
		return fmt.Errorf("open applied file for verification: %w", err)
	}
	ok := VerifyHandleIdentity(root, applied, canonRoot, relFinal)
	applied.Close()
	if !ok {
		return fmt.Errorf("post-open identity mismatch on applied file")
	}
	return nil
}

// verifyAppliedContentHash checks accumulated/read staged SHA-256 against the
// declared ContentHash. Empty declared hash means no historical hash to verify
// against (verified a posteriori); nothing to reject.
func verifyAppliedContentHash(got, declared string) error {
	if declared == "" {
		return nil
	}
	if got != declared {
		return fmt.Errorf("content hash mismatch: staged bytes do not match ContentHash (got %s, want %s)", got, declared)
	}
	return nil
}

// recordVerifiedContentHash records a verified hash on a change that had no
// historical ContentHash. Best-effort: a persistence failure is logged, never
// fails the apply. When declaredHash is already set there is nothing new to
// record. No schema change, no new reconciliation; uses the existing
// parking.content_hash column (R05/D-24.3-03).
func (h *SyncHandler) recordVerifiedContentHash(changeID int64, verifiedHash, declaredHash string) {
	if declaredHash != "" {
		return
	}
	slog.Info("sync/apply: no historical content hash; verified a posteriori",
		"change_id", changeID, "content_hash", verifiedHash)
	if h.Database == nil || changeID == 0 {
		return
	}
	if _, err := h.Database.Exec(
		`UPDATE parking SET content_hash = ? WHERE id = ? AND source = 'pending_changes' AND content_hash = ''`,
		verifiedHash, changeID); err != nil {
		slog.Warn("sync/apply: failed to record verified content hash", "change_id", changeID, "error", err)
	}
}

// revertChange restores the pre-review snapshot for an applied change.
// Snapshots live under data_root (D-23.12-04); final files under projectDir.
func (h *SyncHandler) revertChange(projectDir string, change *db.PendingChange) error {
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	snapshotDir := filepath.Join(dataRoot, filepath.FromSlash(change.SnapshotPath))

	root, err := OpenRoot(projectDir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	// helper to copy a snapshot file back into projectDir
	restore := func(snapPath, dstRel string) error {
		if _, err := os.Stat(snapPath); err != nil {
			return nil
		}
		_, dstRelPath, err := ResolvePath(projectDir, dstRel)
		if err != nil {
			return err
		}
		dstAbs := filepath.Join(projectDir, filepath.FromSlash(dstRelPath))
		clearReadOnlyAttr(projectDir)
		clearReadOnlyAttr(filepath.Dir(dstAbs))
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return err
		}
		clearReadOnlyAttr(dstAbs)
		data, err := os.ReadFile(snapPath)
		if err != nil {
			return err
		}
		return os.WriteFile(dstAbs, data, 0o644)
	}

	switch change.Action {
	case "upload":
		targetRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
		targetRel = filepath.Clean(targetRel)
		if err := root.Remove(targetRel); err != nil && !os.IsNotExist(err) {
			return err
		}
		snapPath := filepath.Join(snapshotDir, filepath.FromSlash(change.TargetPath))
		return restore(snapPath, targetRel)
	case "move":
		newRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
		newRel = filepath.Clean(newRel)
		if err := root.Remove(newRel); err != nil && !os.IsNotExist(err) {
			return err
		}
		if change.SourcePath != "" {
			oldRel := filepath.ToSlash(filepath.FromSlash(change.SourcePath))
			oldRel = filepath.Clean(oldRel)
			snapPath := filepath.Join(snapshotDir, filepath.FromSlash(change.SourcePath))
			return restore(snapPath, oldRel)
		}
	case "delete":
		targetRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
		targetRel = filepath.Clean(targetRel)
		snapPath := filepath.Join(snapshotDir, filepath.FromSlash(change.TargetPath))
		return restore(snapPath, targetRel)
	}
	return nil
}

// CopyFile copies a file from src to dst, creating parent directories as needed.
// This is a package-level function for use by other handlers.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := sync.CopyLarge(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (h *SyncHandler) copyFile(src, dst string) error {
	return CopyFile(src, dst)
}

// copyFileGuarded copies a file from srcRel to dstRel within the project root,
// using the provided os.Root for all operations.
// Post-open identity verification is performed on the destination.
func (h *SyncHandler) copyFileGuarded(root *os.Root, projectDir, srcRel, dstRel string) error {
	// Validate source path
	_, srcRelPath, err := ResolvePath(projectDir, srcRel)
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}

	// Validate destination path
	dstAbs, dstRelPath, err := ResolvePath(projectDir, dstRel)
	if err != nil {
		return fmt.Errorf("resolve dest path: %w", err)
	}

	// Create parent directories for destination. Use os.MkdirAll on the
	// validated absolute path: os.Root.MkdirAll can fail with "Access is
	// denied" on Windows (read-only root handle).
	parentRel := filepath.Dir(dstRelPath)
	if parentRel != "." && parentRel != "" {
		clearReadOnlyAttr(projectDir)
		clearReadOnlyAttr(filepath.Dir(dstAbs))
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return err
		}
	}

	// Open source through root
	srcFile, err := root.OpenFile(srcRelPath, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	// Open destination through root
	dstFile, err := root.OpenFile(dstRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	// Post-open identity verification for critical write
	if !VerifyHandleIdentity(root, dstFile, projectDir, dstRelPath) {
		dstFile.Close()
		return fmt.Errorf("post-open identity mismatch")
	}

	if _, err := sync.CopyLarge(dstFile, srcFile); err != nil {
		dstFile.Close()
		return err
	}
	return dstFile.Close()
}

// copyFileSafe copies src into dstRoot (for snapshots). Snapshot file paths
// come from DB and are validated to stay within projectDir.
// Uses pathguard for canonical root boundary.
func (h *SyncHandler) copyFileSafe(projectDir, src, dst string) error {
	dstRel, err := filepath.Rel(projectDir, dst)
	if err != nil {
		return fmt.Errorf("snapshot path rel: %w", err)
	}
	absTarget, relPath, err := ResolvePath(projectDir, filepath.ToSlash(dstRel))
	if err != nil {
		return fmt.Errorf("snapshot path escapes project: %w", err)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil
	}

	// Create parent directories for destination. Use os.MkdirAll on the
	// validated absolute path: os.Root.MkdirAll can fail with "Access is
	// denied" on Windows (read-only root handle).
	parentRel := filepath.Dir(relPath)
	if parentRel != "." && parentRel != "" {
		// Before MkdirAll, verify no existing component of the destination's
		// parent path is a file. On Windows, CreateDirectoryW returns
		// ERROR_ACCESS_DENIED ("Access is denied") when a file with that
		// name already exists, blocking directory creation. This can happen
		// if a file named .espejosync exists inside the project folder
		// instead of the expected directory.
		checkDir := filepath.Dir(absTarget)
		for checkDir != projectDir {
			info, err := os.Stat(checkDir)
			if err == nil {
				if !info.IsDir() {
					return fmt.Errorf("cannot create directory %q: a file with that name already exists", checkDir)
				}
			} else if !os.IsNotExist(err) {
				return err
			}
			next := filepath.Dir(checkDir)
			if next == checkDir {
				break // reached filesystem root
			}
			checkDir = next
		}

		// Windows: clear read-only attribute that blocks MkdirAll.
		clearReadOnlyAttr(projectDir)
		clearReadOnlyAttr(filepath.Dir(absTarget))
		if err := os.MkdirAll(filepath.Dir(absTarget), 0o755); err != nil {
			return err
		}
	}

	// Open source and copy through root
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	dstFile, err := root.OpenFile(relPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	// Post-open identity verification for critical write
	if !VerifyHandleIdentity(root, dstFile, projectDir, relPath) {
		return fmt.Errorf("post-open identity mismatch for snapshot")
	}

	if _, err := sync.CopyLarge(dstFile, in); err != nil {
		return err
	}
	return nil
}

// createSafetyBackupIfNeeded creates a timestamped backup of the target file
// if it exists on disk and its content hash differs from the incoming change's
// content hash (the collaborator's version). This is the Gap 24-gap-02 safety
// net: before applying a reviewed change, preserve the owner's local version
// in .espejosync/backups/<timestamp>/<path> so it can be manually restored
// if the merge is unwanted.
func (h *SyncHandler) createSafetyBackupIfNeeded(projectDir string, projectID int64, targetRel string, incomingContentHash string) error {
	// Check if file exists on disk
	targetAbs := filepath.Join(projectDir, filepath.FromSlash(targetRel))
	info, err := os.Stat(targetAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // file doesn't exist, no backup needed
		}
		return fmt.Errorf("stat target: %w", err)
	}
	if info.IsDir() {
		return nil // directories not handled
	}

	// Compute current hash of file on disk (used for dedup decision and content store).
	currentHash, err := sync.HashFile(targetAbs)
	if err != nil {
		// Fallback: if we cannot hash but a conservative backup is needed, proceed without hash.
		if incomingContentHash == "" {
			slog.Warn("sync/review: could not hash target for safety backup, falling back to physical copy", "path", targetRel, "error", err)
			currentHash = ""
		} else {
			return fmt.Errorf("hash current file: %w", err)
		}
	}

	// If hash matches incoming, no local modification — no backup needed.
	if incomingContentHash != "" && currentHash != "" && currentHash == incomingContentHash {
		return nil
	}

	// Hash differs (or no incoming hash / no current hash): owner has local modifications or unknown.
	// Create timestamped backup.
	timestamp := time.Now().Format("20060102-150405")
	// Metadata interna vive bajo data_root/projects/<projectName>/.espejosync/,
	// no dentro de projectDir (D-23.12-01). data_root se deriva de StorageRoot
	// (StorageRoot = <data_root>/storage).
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = projectDir
	}
	projectName := filepath.Base(projectDir)
	if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
		projectName = fmt.Sprintf("project-%d", projectID)
	}
	backupRel := filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "backups", timestamp, targetRel))
	backupRel = filepath.Clean(backupRel)
	backupAbs := filepath.Join(dataRoot, filepath.FromSlash(backupRel))

	// Try content-addressed store first (dedup by hash). On any failure, fall back
	// to the legacy physical copy so the safety net never blocks apply.
	contentHash := ""
	if currentHash != "" && h.Database != nil {
		cs := sync.NewContentStore(dataRoot, h.Database)
		storedHash, _, storeErr := cs.StoreContentByHash(targetAbs)
		if storeErr == nil {
			contentHash = storedHash
			storePath := filepath.Join(dataRoot, "storage", "content", contentHash[:2], contentHash)
			if err := os.MkdirAll(filepath.Dir(backupAbs), 0o755); err == nil {
				// Prefer hard link (no extra bytes). Fallback to copying from the store.
				if linkErr := os.Link(storePath, backupAbs); linkErr != nil {
					if copyErr := h.copyFileSafe(dataRoot, storePath, backupAbs); copyErr != nil {
						// Last resort: legacy path copy.
						if err := h.copyFileSafe(dataRoot, targetAbs, backupAbs); err != nil {
							return fmt.Errorf("copy safety backup: %w", err)
						}
					}
				}
			} else {
				if err := h.copyFileSafe(dataRoot, targetAbs, backupAbs); err != nil {
					return fmt.Errorf("copy safety backup: %w", err)
				}
			}
		} else {
			slog.Warn("sync/review: content store failed, falling back to physical copy", "path", targetRel, "error", storeErr)
			if err := h.copyFileSafe(dataRoot, targetAbs, backupAbs); err != nil {
				return fmt.Errorf("copy safety backup: %w", err)
			}
		}
	} else {
		// No hash or no DB: legacy physical copy.
		if err := h.copyFileSafe(dataRoot, targetAbs, backupAbs); err != nil {
			return fmt.Errorf("copy safety backup: %w", err)
		}
	}

	// Record backup metadata (best-effort; the file backup already exists).
	if h.Database != nil {
		if _, err := h.Database.CreateLocalBackupWithHash(projectID, targetRel, backupRel, "proyecto", "overwrite", info.Size(), nil, contentHash); err != nil {
			slog.Warn("sync/review: could not record safety backup row", "path", targetRel, "error", err)
		}
	}

	slog.Info("sync/review: safety backup created", "path", targetRel, "backup", backupRel, "content_hash", contentHash)
	return nil
}
