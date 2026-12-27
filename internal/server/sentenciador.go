package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"espejosync/internal/db"
)

// projectCanExclude reuses PendingChange.CanExclude (content_hash != "") as a
// project-level capability: a change can only be permanently excluded when the
// backend actually tracked its content hash. No permission is inferred on the
// client (D-22/INV-11).
// computePendingMemberships (24.6 D-24.6-04/10/11) derives, in read time,
// parked changes whose real author DID has no `approved` membership, grouped
// by normalized DID. It scans the EXISTING parking rows; it writes nothing,
// adds no kind, no queue, no `remote_project_members.status='pending'`. The
// authority resolves each entry with `resolve_membership` include/exclude.
func computePendingMemberships(database *db.Database, projectID int64) []map[string]interface{} {
	out := []map[string]interface{}{}
	if database == nil || projectID <= 0 {
		return out
	}
	normKey := func(s string) string {
		return strings.ToLower(strings.TrimSpace(normalizeInviteDID(s)))
	}
	approved := map[string]bool{}
	if members, err := database.GetRemoteProjectMembers(projectID); err == nil {
		for _, m := range members {
			if m.Status == "approved" && strings.TrimSpace(m.DID) != "" {
				approved[normKey(m.DID)] = true
			}
		}
	}
	type acc struct {
		did string
		ids []int64
	}
	byDID := map[string]*acc{}
	order := []string{}
	rows, err := database.Query(
		`SELECT id, COALESCE(author_did,'') FROM parking
		 WHERE project_id = ? AND source = 'pending_changes' AND raw_status = 'pending' AND COALESCE(author_did,'') != ''
		 ORDER BY created_at ASC`, projectID,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var did string
			if err := rows.Scan(&id, &did); err != nil {
				continue
			}
			k := normKey(did)
			if k == "" {
				continue
			}
			a, ok := byDID[k]
			if !ok {
				a = &acc{did: strings.TrimSpace(did)}
				byDID[k] = a
				order = append(order, k)
			}
			a.ids = append(a.ids, id)
		}
	}
	for _, k := range order {
		if approved[k] {
			continue
		}
		a := byDID[k]
		ids := a.ids
		if ids == nil {
			ids = []int64{}
		}
		out = append(out, map[string]interface{}{
			"did":           a.did,
			"change_ids":    ids,
			"pending_count": len(ids),
		})
	}
	return out
}

func projectCanExclude(database *db.Database, projectID int64) bool {
	pending, err := database.GetPendingChanges(projectID)
	if err != nil {
		return false
	}
	for _, change := range pending {
		if change.CanExclude {
			return true
		}
	}
	return false
}

// handleDecisionMatrix returns the decision matrix for a project.
// GET /api/sync/decision-matrix?project_id=<id>&role=owner|collaborator
func (h *SyncHandler) handleDecisionMatrix(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	role := r.URL.Query().Get("role")
	if role != "owner" && role != "collaborator" {
		http.Error(w, `{"error":"role must be owner or collaborator"}`, http.StatusBadRequest)
		return
	}

	// The panel opens by stable project identity whenever the caller knows
	// it: global_project_id resolves the LOCAL scope on this node (the
	// project row for owners, the remote row for collaborators), so two
	// projects whose local integers collide across nodes can never open
	// each other's queue. Absent, the legacy numeric path applies.
	globalProjectID := strings.TrimSpace(r.URL.Query().Get("global_project_id"))

	// Verify user has access to this project
	if role == "owner" {
		if globalProjectID != "" {
			var resolved int64
			if qerr := h.Database.QueryRow(`SELECT id FROM projects WHERE global_id = ?`, globalProjectID).Scan(&resolved); qerr == nil {
				projectID = resolved
			} else {
				http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
				return
			}
		}
		project, err := h.Database.GetProjectByID(projectID)
		if err != nil {
			http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
			return
		}
		if project.OwnerID != userID {
			http.Error(w, `{"error":"not project owner"}`, http.StatusForbidden)
			return
		}
	} else {
		// Collaborator entitlement comes from this machine's own
		// remote_projects row (created at accept time with machine
		// credentials), never from the local project_members table: the owner
		// mints member rows only on its own DB, so a local-membership check
		// can never pass here (G-22.12-1-1). joiner_did and the client-sent
		// role are identity correlation only, never access proof
		// (T-22.12-06-01).
		if globalProjectID != "" {
			rp, rerr := h.Database.GetRemoteProjectByGlobalID(globalProjectID)
			if rerr != nil || rp == nil || rp.RevokedAt != nil {
				http.Error(w, `{"error":"not a project member"}`, http.StatusForbidden)
				return
			}
			projectID = rp.ProjectID
		} else {
			entitled, err := h.Database.HasActiveRemoteProject(projectID)
			if err != nil {
				http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
				return
			}
			if !entitled {
				http.Error(w, `{"error":"not a project member"}`, http.StatusForbidden)
				return
			}
		}
	}

	// Get requester's global User ID
	requesterIdentity, err := h.Database.GetUserByID(userID)
	requesterUserID := ""
	if err == nil {
		// For now, use username as User ID; in future this would be the global Ed25519 ID
		requesterUserID = requesterIdentity.Username
	}

	matrix, err := h.Database.GetDecisionMatrix(projectID, userID, role, globalProjectID)
	if err != nil {
		slog.Error("decision matrix query failed", "project_id", projectID, "role", role, "user_id", userID, "error", err)
		_ = h.Database.LogActivity(userID, "decision_matrix_failed", strconv.FormatInt(projectID, 10), "No se pudo cargar la matriz de decisión")
		http.Error(w, `{"error":"failed to generate decision matrix"}`, http.StatusInternalServerError)
		return
	}

	// Capabilities are computed here, in the backend (D-22/INV-11): the client
	// never infers them from role or ownership. can_manage_rules reuses the
	// FirewallStatus rule, can_host reads the hub capacity object in process,
	// and can_exclude reuses the pending-change content-hash rule. The
	// operator-only hub capacity endpoint is never called from here.
	capabilities := db.ProjectCapabilities{
		CanExclude:     projectCanExclude(h.Database, projectID),
		CanHost:        computeServerCapacityInfo(h.Database, resolveServerDataRoot(h.Database, h.StorageRoot)).CanHost,
		CanManageRules: isElevated(),
	}

	// Build response (additive: role, user_id and changes are untouched)
	response := map[string]any{
		"project_id":         projectID,
		"role":               role,
		"user_id":            requesterUserID,
		"changes":            matrix,
		"capabilities":       capabilities,
		"pending_memberships": computePendingMemberships(h.Database, projectID),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}