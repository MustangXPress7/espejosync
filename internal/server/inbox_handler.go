package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// InboxHandler serves the persistent inbox (pending_inbox) endpoints.
type InboxHandler struct {
	Database *db.Database
	// RevokedDelegations holds explicitly revoked owner delegation tokens.
	// Revocation is a hub-layer act: drop the credential and let parkingBackoff
	// keep any already-in-flight change parked (D-13). Nil means no explicit
	// revocations; expiry is still verified from the token itself.
	RevokedDelegations map[string]bool
}

// bindHostedProjectOwner records the authoritative owner DID for a hosted
// project at join/accept time. It is the single production path used by the
// accept handler and by tests, so the delegation gate always reads exactly what
// the join wrote. An empty DID is a no-op: a hub must never bind an identity it
// did not actually receive from the owner.
func bindHostedProjectOwner(database *db.Database, projectID int64, ownerDID string, globalID ...string) {
	ownerDID = strings.TrimSpace(ownerDID)
	if database == nil || projectID <= 0 || ownerDID == "" {
		return
	}
	if len(globalID) > 0 && strings.TrimSpace(globalID[0]) != "" {
		gid := strings.TrimSpace(globalID[0])
		if err := database.SetHostedProjectOwnerDIDGlobal(gid, ownerDID); err != nil {
			slog.Warn("inbox: could not bind hosted project owner by global id", "global_id", gid, "error", err)
		}
		return
	}
	if err := database.SetHostedProjectOwnerDID(projectID, ownerDID); err != nil {
		slog.Warn("inbox: could not bind hosted project owner", "project_id", projectID, "error", err)
	}
}

// globalProjectIDFor resolves the stable identity for a hosted project. It
// prefers the remote row's global id, then the local project's, so verification
// keys off the global identity whenever the data is available.
func globalProjectIDFor(database *db.Database, projectID int64) string {
	if database == nil || projectID <= 0 {
		return ""
	}
	if rp, err := database.GetRemoteProjectByProjectID(projectID); err == nil && rp != nil && strings.TrimSpace(rp.GlobalProjectID) != "" {
		return rp.GlobalProjectID
	}
	if gid, err := database.GlobalIDForProject(projectID); err == nil && strings.TrimSpace(gid) != "" {
		return gid
	}
	return ""
}

// verifyPushDelegation gates a collaborator push on the owner's project-scoped
// delegation. The hub only ever sees the signed token; the owner's private key
// never leaves the owner node (D-10/D-14). Because the token's public key is
// derived from its own `iss`, a valid signature alone proves nothing: the issuer
// is also compared against the owner DID bound at join time (CR-01). False
// means: missing, malformed, expired, revoked, wrong-project, wrong-scope or
// foreign-issuer credential, or a project without a bound owner.
func (h *InboxHandler) verifyPushDelegation(projectID int64, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" || h == nil || h.Database == nil {
		return false
	}
	if h.RevokedDelegations != nil && h.RevokedDelegations[token] {
		return false
	}
	// The delegation audience is bound to the global project identity when
	// known (G-24.15-5A); the legacy local-id audience is accepted only as a
	// fallback for tokens minted before the migration.
	globalID := globalProjectIDFor(h.Database, projectID)
	audiences := []string{}
	if globalID != "" {
		audiences = append(audiences, crypto.DelegationAudienceForGlobalProject(globalID))
	}
	audiences = append(audiences, crypto.DelegationAudienceForProject(projectID))
	var claims *crypto.DelegationClaims
	var err error
	for _, audience := range audiences {
		claims, err = crypto.VerifyDelegationScoped(token, audience, "send", "receive")
		if err == nil {
			break
		}
	}
	if err != nil {
		return false
	}
	// Fail closed: a hosted project with no recorded owner cannot authorize
	// anyone. Compare case-insensitively (DIDs are canonical but storage may
	// mix case) against the trusted owner received at accept time.
	ownerDID, err := h.Database.GetHostedProjectOwnerDID(projectID)
	if globalID != "" {
		if globalOwner, gerr := h.Database.GetHostedProjectOwnerDIDGlobal(globalID); gerr == nil && strings.TrimSpace(globalOwner) != "" {
			ownerDID, err = globalOwner, nil
		}
	}
	if err != nil || strings.TrimSpace(ownerDID) == "" {
		return false
	}
	return strings.EqualFold(claims.Issuer, ownerDID)
}

// verifyInviteToken admits a parked project_invite using the invitation token
// itself as the grant. The token carries the authority's Ed25519 signature,
// the recipient DID, the project and the custodian address; it is verified
// without the authority's join_secret and without any second credential. The
// signature alone is not enough: the issuer must still match the owner this
// custodian recorded when it accepted the hosted project, so a token signed by
// a foreign key is rejected (fail closed).
func (h *InboxHandler) verifyInviteToken(projectID int64, recipient, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" || h == nil || h.Database == nil || projectID <= 0 {
		return false
	}
	if h.RevokedDelegations != nil && h.RevokedDelegations[token] {
		return false
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil || claims.ProjectID != projectID {
		return false
	}
	globalID := globalProjectIDFor(h.Database, projectID)
	if globalID != "" && strings.TrimSpace(claims.GlobalProjectID) != "" &&
		!strings.EqualFold(strings.TrimSpace(claims.GlobalProjectID), globalID) {
		return false
	}
	if !strings.EqualFold(normalizeInviteDID(claims.Audience), normalizeInviteDID(recipient)) {
		return false
	}
	ownerDID, err := h.Database.GetHostedProjectOwnerDID(projectID)
	if globalID != "" {
		if globalOwner, gerr := h.Database.GetHostedProjectOwnerDIDGlobal(globalID); gerr == nil && strings.TrimSpace(globalOwner) != "" {
			ownerDID, err = globalOwner, nil
		}
	}
	if err != nil || strings.TrimSpace(ownerDID) == "" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(claims.Issuer), strings.TrimSpace(ownerDID))
}

// normalizeInviteDID maps the underscore spelling used for DID-only sync
// principals back to the canonical DID form before comparing audience claims.
func normalizeInviteDID(value string) string {
	value = strings.TrimSpace(value)
	const underscorePrefix = "did_ed25519_"
	const canonicalPrefix = "did:ed25519:"
	if len(value) >= len(underscorePrefix) && strings.EqualFold(value[:len(underscorePrefix)], underscorePrefix) {
		return canonicalPrefix + value[len(underscorePrefix):]
	}
	if len(value) >= len(canonicalPrefix) && strings.EqualFold(value[:len(canonicalPrefix)], canonicalPrefix) {
		return canonicalPrefix + value[len(canonicalPrefix):]
	}
	return value
}

// tokenFromParkedPayload reads the single authority-signed grant out of the
// parked invitation. No `delegation` field is read any more.
func tokenFromParkedPayload(payload string) string {
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		return ""
	}
	token, _ := fields["token"].(string)
	return strings.TrimSpace(token)
}

// invitedRecipientFromPayload binds the recipient of a deferred invitation
// from the authority-signed payload. The addressed DID (to_did, falling back
// to did/recipient) is the only accepted form: a local numeric id or the
// legacy "owner" literal can never become a recipient (T-23.18-16, WR-01).
func invitedRecipientFromPayload(payload string) string {
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		return ""
	}
	for _, key := range []string{"to_did", "did", "recipient"} {
		value, ok := fields[key].(string)
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		// The repo stores DID-only sync principals in the underscore spelling
		// (colons are rejected by CreateUser), so both canonical forms are
		// accepted. A local numeric id or "owner" never passes either check.
		if db.IsDIDShape(normalizeInviteDID(value)) {
			return value
		}
	}
	return ""
}

// existingParkedInvite finds the already-parked project_invite addressed to a
// recipient. A re-invite mints a fresh token, so the stable identity of an
// invitation is its (project, addressed DID) pair, not the token (UAT-01).
func existingParkedInvite(database *db.Database, projectID int64, recipient string) (int64, bool) {
	entries, err := database.GetInboxForProject(projectID)
	if err != nil {
		return 0, false
	}
	recipientNorm := normalizeInviteDID(recipient)
	sameDID := func(value string) bool {
		value = normalizeInviteDID(value)
		return value != "" && recipientNorm != "" && strings.EqualFold(value, recipientNorm)
	}
	for _, entry := range entries {
		if entry.Kind != "project_invite" {
			continue
		}
		if sameDID(entry.OriginDID) || sameDID(entry.MemberDID) || sameDID(entry.DestDID) {
			return entry.ID, true
		}
		// The legacy received-row writer keeps "owner" as dest, so also check
		// the signed payload's addressed DID.
		var parked struct {
			ToDID     string `json:"to_did"`
			DID       string `json:"did"`
			Recipient string `json:"recipient"`
		}
		if err := json.Unmarshal([]byte(entry.Payload), &parked); err == nil &&
			(sameDID(parked.ToDID) || sameDID(parked.DID) || sameDID(parked.Recipient)) {
			return entry.ID, true
		}
	}
	return 0, false
}

// ServeHTTP routes /api/sync/push-to-server and /api/sync/inbox.
func (h *InboxHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/sync/")
	switch path {
	case "push-to-server":
		h.handlePushToServer(w, r)
	case "inbox":
		h.handleInboxList(w, r)
	default:
		http.NotFound(w, r)
	}
}

// handlePushToServer receives an authority-signed kind (change_delta,
// project_invite or contact_request) and enqueues it in the unified parking
// queue. Caller is authenticated via syncAuth (Basic Auth of the collaborator);
// admission additionally requires the owner's short-lived, project-scoped
// delegation token (D-10). The hub only parks and serves the signed payload;
// it never decides admission, capacity or content (23.18, INV-01/02/10). Only
// the "enviado" acknowledgement is returned (D-12/INV-12).
// applyExtensionRulesToParkedChanges classifies the files of a parked
// change_delta with the custodian's own extension rules and persists the
// result in persistent_resources. That table is the single source that
// handlePull later projects into project_file_paths, so an offline-authority
// collaborator receives the classification without asking the owner.
// Best-effort: a policy read failure must not reject an otherwise valid push.
func (h *InboxHandler) applyExtensionRulesToParkedChanges(projectID int64, payload string, rawChanges []interface{}, userID int64) {
	rules, err := loadExtensionRulesForScope(h.Database, projectID)
	if err != nil || len(rules) == 0 {
		return
	}
	defaultCat := h.Database.GetDefaultFingerprintCategory()
	changes := rawChanges
	if len(changes) == 0 {
		var envelope map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &envelope); err == nil {
			if embedded, ok := envelope["changes"].([]interface{}); ok {
				changes = embedded
			}
		}
	}
	for _, raw := range changes {
		item, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		path, _ := item["path"].(string)
		if path == "" {
			path, _ = item["target_path"].(string)
		}
		if path == "" {
			continue
		}
		decision := extensionRuleDecision(defaultCat, rules, path)
		if decision.Skip || !decision.Persistent {
			continue
		}
		if err := h.Database.MarkPersistentWithKind(projectID, path, decision.PersistentKind, true, userID); err != nil {
			slog.Warn("push-to-server: extension rule mark failed", "project_id", projectID, "path", path, "error", err)
		}
	}
}

func (h *InboxHandler) handlePushToServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if h.Database == nil {
		http.Error(w, `{"error":"no database"}`, http.StatusInternalServerError)
		return
	}
	var req struct {
		ProjectID  int64         `json:"project_id"`
		MemberDID  string        `json:"member_did"`
		Kind       string        `json:"kind"`
		Payload    string        `json:"payload"`
		FromName   string        `json:"from_name"`
		Changes    []interface{} `json:"changes"`
		FromMember string        `json:"from_member"`
		Delegation string        `json:"delegation"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.Kind == "" {
		req.Kind = "change_delta"
	}
	// 23.18: file changes and the authority-signed project_invite share this
	// one queue (INV-05/06). The custodian parks and serves them; it never
	// approves them. contact_request is DID-addressed with project_id=0 and is
	// enqueued locally in projects.go, so it has no reachable remote-push
	// caller here; it stays a deferred kind in IsDeferredInboxKind. Any other
	// kind keeps the existing 400.
	switch req.Kind {
	case "change_delta", "project_invite":
	default:
		http.Error(w, `{"error":"unknown kind"}`, http.StatusBadRequest)
		return
	}
	if req.Kind == "change_delta" {
		callerDID := GetUsername(r)
		callerDIDNorm := normalizeInviteDID(callerDID)
		memberDIDNorm := normalizeInviteDID(req.MemberDID)
		if strings.TrimSpace(req.MemberDID) == "" {
			memberDIDNorm = callerDIDNorm
		} else if !strings.EqualFold(memberDIDNorm, callerDIDNorm) {
			slog.Warn("inbox: denial", "principal", "basic", "check", "member_did_mismatch", "project_id", req.ProjectID, "member_did", req.MemberDID)
			http.Error(w, `{"error":"member_did does not match authenticated caller"}`, http.StatusForbidden)
			return
		}
		req.MemberDID = memberDIDNorm
	} else {
		// 23.18-09 (T-23.18-16/WR-01): a first-time invite has no approved
		// member row yet. Bind the recipient from the authority-signed payload,
		// never from the Basic Auth username, a local numeric id or "owner".
		recipient := invitedRecipientFromPayload(req.Payload)
		if recipient == "" {
			http.Error(w, `{"error":"destinatario inválido"}`, http.StatusBadRequest)
			return
		}
		req.MemberDID = recipient
	}
	if req.ProjectID <= 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	// A deferred invitation is admitted by its own authority-signed token —
	// the single grant, with no parallel delegation and no hand-seeded member
	// row. change_delta keeps its byte-identical delegation gate below.
	if req.Kind == "project_invite" {
		token := tokenFromParkedPayload(req.Payload)
		if !h.verifyInviteToken(req.ProjectID, req.MemberDID, token) {
			slog.Warn("inbox: denial", "principal", "invite_token", "check", "invite_token_rejected", "project_id", req.ProjectID, "member_did", req.MemberDID)
			http.Error(w, `{"error":"invitación no válida o caducada"}`, http.StatusForbidden)
			return
		}
	} else if !h.verifyPushDelegation(req.ProjectID, req.Delegation) {
		// D-10/D-13: require the owner's project-scoped delegation BEFORE any
		// enqueue. The hub only presents the signed token; no private key ever
		// reaches it. A missing, expired, revoked, wrong-project or wrong-scope
		// credential is rejected with a single Spanish JSON error and queues nothing.
		slog.Warn("inbox: denial", "principal", "delegation", "check", "delegation_rejected", "project_id", req.ProjectID, "member_did", req.MemberDID)
		http.Error(w, `{"error":"delegación inválida o caducada"}`, http.StatusForbidden)
		return
	}
	// Membership is the authority's grant (INV-10): the hub is a custodian, not
	// a gatekeeper, and must NEVER manufacture an approved member row on first
	// contact. That gate is byte-identical for change_delta. A project_invite
	// is the first contact itself, so the project-scoped signature above is its
	// only admission check; the recipient was bound from the signed payload.
	if req.Kind == "change_delta" {
		m, err := h.Database.GetRemoteProjectMember(req.ProjectID, req.MemberDID)
		if err != nil || m == nil || m.Status != "approved" {
			slog.Warn("inbox: denial", "principal", "basic", "check", "not_approved_member", "project_id", req.ProjectID, "member_did", req.MemberDID)
			http.Error(w, `{"error":"not an approved member of this project"}`, http.StatusForbidden)
			return
		}
	}
	// Idempotence: a re-invite of the same signed token must not create a
	// second parked row (UAT-01). Count stays at one in the single queue.
	if req.Kind == "project_invite" {
		if existingID, found := existingParkedInvite(h.Database, req.ProjectID, req.MemberDID); found {
			slog.Info("inbox: duplicate project_invite ignored", "id", existingID, "project_id", req.ProjectID)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id": existingID, "status": "queued", "count": 0, "message": "enviado",
			})
			return
		}
	}
	expires := h.Database.ParkingExpiry().Format(time.RFC3339)
	payload := req.Payload
	if payload == "" {
		if len(req.Changes) > 0 {
			m := map[string]interface{}{
				"changes": req.Changes,
			}
			if req.FromMember != "" {
				m["from_member"] = req.FromMember
			}
			if req.FromName != "" {
				m["from_name"] = req.FromName
			}
			if b, err := json.Marshal(m); err == nil {
				payload = string(b)
			} else {
				payload = "{}"
			}
		} else {
			payload = "{}"
		}
	}
	// embed from_name into payload if provided
	if req.FromName != "" && payload != "{}" {
		var m map[string]interface{}
		if json.Unmarshal([]byte(payload), &m) == nil {
			m["from_name"] = req.FromName
			if b, err := json.Marshal(m); err == nil {
				payload = string(b)
			}
		}
	}
	count := len(req.Changes)
	if count == 0 {
		// best-effort: count changes embedded in payload
		var m map[string]interface{}
		if json.Unmarshal([]byte(payload), &m) == nil {
			if c, ok := m["changes"].([]interface{}); ok {
				count = len(c)
			}
		}
	}
	// 23.19-10: the custodian that parks a change also owns the
	// persistent_resources table that the offline pull reads. Apply its local
	// extension rules now so a later pull can tell the collaborator which
	// files are project_file/persistent without the authority being online.
	if req.Kind == "change_delta" && req.ProjectID > 0 {
		h.applyExtensionRulesToParkedChanges(req.ProjectID, req.Payload, req.Changes, GetUserID(r))
	}

	id, err := h.Database.EnqueueInboxReceived(req.ProjectID, req.MemberDID, req.Kind, payload, expires)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "enqueue failed: "+err.Error())
		return
	}
	// Report real bytes received via push-to-server (inbox push).
	// The change count is NOT a byte count: report 0 until a real byte count
	// is available (INV-12 / transfer.go contract: no fabricated bytes).
	// real_ack=false (parked in inbox; authority applies at review).
	if count > 0 {
		var projectName string
		if p, perr := h.Database.GetProjectByID(req.ProjectID); perr == nil && p != nil {
			projectName = p.Name
		}
		ReportTransferDetailed(
			req.ProjectID, "push", "http", 0, 0,
			"inbox", "push", projectName, "", "", "",
			"", "transfer", "",
			false, false, false,
		)
	}
	if req.Kind == "change_delta" && req.MemberDID != "" {
		// 24.6-01 real author: member_did was verified against the
		// authenticated caller; persist it on the parking row separate from
		// transport. Failure logs; a valid change is never failed for
		// attribution bookkeeping.
		if aerr := h.Database.SetParkingAuthorDID(id, req.MemberDID); aerr != nil {
			slog.Warn("inbox: failed to set author_did", "id", id, "project_id", req.ProjectID, "error", aerr)
		}
	}
	if req.Kind == "project_invite" {
		// The shared received-row writer keeps the legacy "owner" marker in
		// recipient/dest. An invitation is addressed to the signed recipient,
		// so record that DID on this one kind only — change_delta rows stay
		// byte-identical (INV-05/06, T-23.18-16).
		if _, uerr := h.Database.Exec(
			`UPDATE parking SET recipient = ?, dest_did = ? WHERE id = ? AND source = 'pending_inbox' AND kind = 'project_invite'`,
			req.MemberDID, req.MemberDID, id); uerr != nil {
			jsonError(w, http.StatusInternalServerError, "enqueue failed: "+uerr.Error())
			return
		}
	}
	slog.Info("inbox: enqueued", "id", id, "kind", req.Kind, "project_id", req.ProjectID, "member_did", req.MemberDID, "count", count)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":     id,
		"status": "queued",
		"count":  count,
		// D-12/INV-12: the collaborator is only told "enviado" (handed to the
		// hub). Never claim "aplicado"/"aprobado": the authority has not decided.
		"message": "enviado",
	})
}

// handleInboxList returns queued inbox entries for a project (owner view),
// or a global queued count when ?count=1.
func (h *InboxHandler) handleInboxList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if h.Database == nil {
		http.Error(w, `{"error":"no database"}`, http.StatusInternalServerError)
		return
	}
	// 23.18 WR-06: a Basic Auth caller is a recipient, not the owner. Scope
	// the read to the deferred rows addressed to its authenticated username
	// (DID). The gate-cookie branch below keeps the owner UI's all=1, count
	// and project_id behaviour byte-unchanged (T-23.18-11).
	if caller := strings.TrimSpace(GetUsername(r)); caller != "" {
		h.handleInboxListForDID(w, caller)
		return
	}
	if r.URL.Query().Get("all") == "1" {
		entries, err := h.Database.GetQueuedInbox(200)
		if err != nil {
			http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
			return
		}
		slog.Debug("inbox: global list", "count", len(entries))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(entries)
		return
	}
	if r.URL.Query().Get("count") == "1" {
		// total queued across all projects
		entries, err := h.Database.GetQueuedInbox(1000)
		if err != nil {
			http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"count": len(entries)})
		return
	}
	pidStr := r.URL.Query().Get("project_id")
	pid, err := strconv.ParseInt(pidStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}
	entries, dbErr := h.Database.GetInboxForProject(pid)
	if dbErr != nil {
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}

// handleInboxListForDID is the Basic Auth half of the single /api/sync/inbox
// read path. It serves only deferred rows addressed to the authenticated DID
// (origin_did, payload did or member_did — the same priority as the pull serve
// path), so a recipient with no project row can reach its parked contact
// request without exposing another recipient's signed row (T-23.18-11).
func (h *InboxHandler) handleInboxListForDID(w http.ResponseWriter, caller string) {
	entries, err := h.Database.GetQueuedInbox(200)
	if err != nil {
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	scoped := make([]db.InboxEntry, 0)
	for _, e := range entries {
		if !IsDeferredInboxKind(e.Kind) {
			continue
		}
		// member_added is addressed to the project owner; its origin_did /
		// member_did name the SUBJECT (the new member), so the DID targets
		// below would hand the owner's notice to the member it describes.
		// Never serve it on this path.
		if e.Kind == "member_added" {
			continue
		}
		var signed struct {
			DID string `json:"did"`
		}
		_ = json.Unmarshal([]byte(e.Payload), &signed)
		for _, target := range []string{e.OriginDID, e.MemberDID, signed.DID} {
			if target = strings.TrimSpace(target); target != "" && strings.EqualFold(target, caller) {
				scoped = append(scoped, e)
				break
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(scoped)
}
