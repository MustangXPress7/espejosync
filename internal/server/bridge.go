package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// BridgeHandler manages the store-and-forward API for bridge nodes.
type BridgeHandler struct {
	Database      *db.Database
	StorageRoot   string
	TempDir       string
	BridgeEnabled bool // whether THIS instance acts as a bridge for some projects
}

// BridgePullRequest is the payload from a collaborator pulling from a bridge.
type BridgePullRequest struct {
	ProjectID    int64  `json:"project_id"`
	LastManifest string `json:"last_manifest"`
	InstanceID   string `json:"instance_id"`
}

// BridgeStatusResponse represents the bridge status for a project.
type BridgeStatusResponse struct {
	ProjectID        int64          `json:"project_id"`
	BridgeNodeID     *int64         `json:"bridge_node_id,omitempty"`
	BridgeInstanceID string         `json:"bridge_instance_id,omitempty"`
	QueueStats       map[string]int `json:"queue_stats,omitempty"`
	LastSyncAt       *time.Time     `json:"last_sync_at,omitempty"`
	IsBridgeActive   bool           `json:"is_bridge_active"`
}

// handleBridgePush receives a multipart push (same format as /api/sync/push)
// from a collaborator whose owner is offline. It stages the files under the
// local mirror project's .pending/<userID>/ and enqueues the change so the
// forward loop can push it to the owner when reachable.
// Auth: Basic Auth of a write member of the bridged (mirror) project.
func (h *BridgeHandler) handleBridgePush(w http.ResponseWriter, r *http.Request) {
	startTotal := time.Now()
	slog.Info("push pipeline", "stage", "bridge_push_start", "method", r.Method)

	if r.Method != "POST" {
		slog.Info("push pipeline", "stage", "bridge_push_end", "duration_ms", time.Since(startTotal).Milliseconds(), "error", "method not allowed")
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	if userID == 0 {
		jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid form data or payload too large")
		return
	}

	projectID, err := strconv.ParseInt(r.FormValue("project_id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "project_id required")
		return
	}
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}
	if project.BridgeNodeID == nil {
		jsonError(w, http.StatusBadRequest, "project is not bridged")
		return
	}
	member, err := h.Database.GetProjectMember(projectID, userID)
	if err != nil {
		jsonError(w, http.StatusForbidden, "access denied")
		return
	}
	if member.Access != "rw" {
		jsonError(w, http.StatusForbidden, "read-only member cannot submit changes")
		return
	}

	var ops []sync.Op
	if err := json.Unmarshal([]byte(r.FormValue("ops")), &ops); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid ops payload")
		return
	}
	manifestJSON := r.FormValue("manifest")
	if _, err := sync.LoadManifest(manifestJSON); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid manifest payload")
		return
	}
	instanceID := r.FormValue("instance_id")
	if instanceID == "" {
		instanceID = "unknown"
	}
	instanceName := r.FormValue("instance_name")

	// Normalize and validate paths, then stage upload/move content under the
	// local mirror so the forward loop can rebuild the multipart for the owner.
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to access project")
		return
	}
	for i := range ops {
		op := &ops[i]
		op.Path = strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
		op.TargetPath = strings.TrimPrefix(filepath.ToSlash(op.TargetPath), "/")
		if !safeRelPath(op.Path) {
			jsonError(w, http.StatusBadRequest, "invalid op path")
			return
		}
		if op.Type == "move" && !safeRelPath(op.TargetPath) {
			jsonError(w, http.StatusBadRequest, "invalid move target_path")
			return
		}
		if op.Type != "upload" && op.Type != "move" && op.Type != "delete" {
			jsonError(w, http.StatusBadRequest, "unknown op type: "+op.Type)
			return
		}
		if op.Type == "upload" || op.Type == "move" {
			if err := StagePendingFile(r, project.ID, projectDir, h.StorageRoot, h.TempDir, userID, op.Path); err != nil {
				slog.Warn("bridge/push: stagePendingFile failed", "path", op.Path, "error", err)
				jsonError(w, http.StatusBadRequest, "no se pudo preparar "+op.Path+": "+err.Error())
				return
			}
		}
	}
	opsJSON, _ := json.Marshal(ops)

	payload, err := json.Marshal(map[string]interface{}{
		"manifest":      manifestJSON,
		"ops":           string(opsJSON),
		"instance_id":   instanceID,
		"instance_name": instanceName,
		"pending_user":  fmt.Sprintf("%d", userID),
		// SC3: pass the request gid (when the client sent one) through to
		// the forwarder so it can resolve the owner row by gid.
		"global_project_id": strings.TrimSpace(r.FormValue("global_project_id")),
		"pushed_at":         time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to build payload")
		return
	}

	if err := h.Database.EnqueueBridgePush(projectID, instanceID, fmt.Sprintf("%d", userID), string(payload), userID); err != nil {
		slog.Error("bridge: failed to enqueue push", "project", projectID, "error", err)
		jsonError(w, http.StatusInternalServerError, "failed to enqueue")
		return
	}

	// Get the bridge_queue_id (lastInsertID from parking)
	var bridgeQueueID int64
	err = h.Database.QueryRow(
		`SELECT id FROM parking WHERE source = 'bridge_queues' AND direction = 'to_authority' AND project_id = ? AND legacy_id = ? ORDER BY id DESC LIMIT 1`,
		projectID, userID,
	).Scan(&bridgeQueueID)
	if err != nil {
		slog.Warn("bridge: push enqueued but failed to get queue ID", "error", err)
		bridgeQueueID = 0
	}

	slog.Info("push pipeline", "stage", "bridge_push_end", "project_id", projectID, "user_id", userID, "instance_id", instanceID, "ops", len(ops), "duration_ms", time.Since(startTotal).Milliseconds())
	slog.Info("bridge: push enqueued", "project", projectID, "from_instance", instanceID, "ops", len(ops), "bridge_queue_id", bridgeQueueID)

	// Report transfer at the real byte boundary: staged bytes crossed into
	// the bridge staging area. real_ack=false (staged, not yet applied by
	// the authority).
	var bridgeBytes int64
	for _, op := range ops {
		if op.Type == "upload" || op.Type == "move" {
			if parts := r.MultipartForm.File[op.Path]; len(parts) > 0 {
				bridgeBytes += parts[0].Size
			}
		}
	}
	if bridgeBytes > 0 {
		ReportTransferDetailed(
			projectID, "push", "http", bridgeBytes, bridgeBytes,
			"bridge", "push", project.Name, "", "", "",
			"", "transfer", instanceID,
			false, false, false,
		)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":         "push enqueued for forwarding",
		"status":          "queued",
		"pending":         len(ops),
		"bridge_queue_id": bridgeQueueID,
		"staged_paths":    extractPathsFromOps(ops),
	})
}

// handleBridgePushCancel cancels a bridge queue item (deletes row + staged files).
// Payload: {bridge_queue_id}. Auth: Basic Auth bridge user. Idempotent.
func (h *BridgeHandler) handleBridgePushCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	if userID == 0 {
		jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req struct {
		BridgeQueueID int64 `json:"bridge_queue_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BridgeQueueID <= 0 {
		jsonError(w, http.StatusBadRequest, "invalid request")
		return
	}

	// Get the bridge queue entry to verify ownership and get project
	var projectID int64
	var sourceInstanceID string
	err := h.Database.QueryRow(
		`SELECT project_id, origin FROM parking WHERE id = ? AND source = 'bridge_queues' AND direction = 'to_authority'`,
		req.BridgeQueueID,
	).Scan(&projectID, &sourceInstanceID)
	if err != nil {
		// Idempotent: if row doesn't exist, return cancelled=false
		writeJSON(w, http.StatusOK, map[string]interface{}{"cancelled": false})
		return
	}

	// Verify the authenticated user is the bridge node for this project
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil || project.BridgeNodeID == nil || *project.BridgeNodeID != userID {
		jsonError(w, http.StatusForbidden, "only bridge node can cancel")
		return
	}

	// Delete staged files for this queue item
	// Staged files are under .pending/<pending_user>/ for the project
	projectDir := projectDirFor(project, h.StorageRoot)
	pendingDir := filepath.Join(projectDir, ".pending", sourceInstanceID)
	if _, err := os.Stat(pendingDir); err == nil {
		_ = os.RemoveAll(pendingDir)
	}

	// Delete the parking row
	_, err = h.Database.Exec(
		`DELETE FROM parking WHERE id = ? AND source = 'bridge_queues'`,
		req.BridgeQueueID,
	)
	if err != nil {
		slog.Error("bridge: failed to delete queue item", "id", req.BridgeQueueID, "error", err)
		jsonError(w, http.StatusInternalServerError, "failed to cancel")
		return
	}

	slog.Info("bridge: push cancelled", "bridge_queue_id", req.BridgeQueueID, "project", projectID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"cancelled": true})
}

// extractPathsFromOps extracts unique paths from ops for the response.
func extractPathsFromOps(ops []sync.Op) []string {
	pathSet := make(map[string]bool)
	for _, op := range ops {
		if op.Type == "upload" || op.Type == "move" || op.Type == "delete" {
			pathSet[op.Path] = true
		}
	}
	paths := make([]string, 0, len(pathSet))
	for p := range pathSet {
		paths = append(paths, p)
	}
	return paths
}

// handleBridgePull serves a pull request from a collaborator when the owner is offline.
// The bridge serves the latest known manifest from its cache, plus any force-push
// paths/ops queued for this collaborator (bridge_queues/to_collaborator).
// Also includes review_status for the collaborator's own push items (bridge_queues/to_authority).
func (h *BridgeHandler) handleBridgePull(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	if userID == 0 {
		jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	projectID, err := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if err != nil || projectID == 0 {
		jsonError(w, http.StatusBadRequest, "project_id required")
		return
	}
	_ = r.URL.Query().Get("instance_id") // reserved for future use

	if _, err := h.Database.GetProjectMember(projectID, userID); err != nil {
		jsonError(w, http.StatusForbidden, "access denied")
		return
	}

	// Get bridge state (cached manifest from owner). Row-scope aware
	// (22.11-02/F-04): a bridge node serves from its mirror registration,
	// an owner from its own unscoped row.
	state, err := h.Database.GetBridgeStateForServing(projectID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			jsonError(w, http.StatusInternalServerError, "failed to get bridge state")
			return
		}
		// No cached manifest yet: the bridge still serves queued force-push
		// paths/ops from parking, so an empty state is not a server error.
		state = nil
	}

	// Collect force_push_paths + ops from bridge_queues/to_collaborator for this collaborator
	var forcePushPaths []string
	var forcePushOps []sync.Op
	entries, err := h.Database.ListBridgeToCollaborator(projectID)
	if err == nil {
		for _, e := range entries {
			if e.MemberUserID == userID && e.State == "parked" {
				forcePushPaths = append(forcePushPaths, e.Paths...)
				if e.OpsJSON != "" {
					var ops []sync.Op
					if err := json.Unmarshal([]byte(e.OpsJSON), &ops); err == nil {
						forcePushOps = append(forcePushOps, ops...)
					}
				}
				// Mark as delivered (state transition: parked -> delivered)
				_, _ = h.Database.Exec(
					`UPDATE parking SET state = 'delivered', raw_status = 'delivered', updated_at = CURRENT_TIMESTAMP WHERE id = ? AND source = 'bridge_queues'`,
					e.ID,
				)
			}
		}
	}

	// Collect review_status for this collaborator's bridge_queues/to_authority items
	reviewStatus := h.buildReviewStatus(projectID, userID)

	manifestToServe := "{}"
	if state != nil && state.LastOwnerManifest != "" {
		manifestToServe = state.LastOwnerManifest
	}

	resp := map[string]interface{}{
		"manifest":      manifestToServe,
		"ops":           []interface{}{}, // bridge doesn't have ops, serves as passthrough
		"stale":         state == nil || state.LastSyncAt == nil || time.Since(*state.LastSyncAt) > 24*time.Hour,
		"bridge":        true,
		"review_status": reviewStatus,
	}
	if len(forcePushPaths) > 0 {
		resp["force_push_paths"] = forcePushPaths
	}
	if len(forcePushOps) > 0 {
		resp["ops"] = forcePushOps
	}

	writeJSON(w, http.StatusOK, resp)
}

// buildReviewStatus builds the review_status array for a collaborator's
// bridge_queues/to_authority items. For each item with forwarded_change_id,
// looks up the owner's pending_changes status.
func (h *BridgeHandler) buildReviewStatus(projectID, userID int64) []map[string]interface{} {
	var reviewStatus []map[string]interface{}

	// Get all bridge_queues/to_authority items for this collaborator
	rows, err := h.Database.Query(
		`SELECT id, forwarded_change_id, path, payload FROM parking
		  WHERE source = 'bridge_queues' AND direction = 'to_authority'
		    AND project_id = ? AND legacy_id = ?`,
		projectID, userID,
	)
	if err != nil {
		return reviewStatus
	}
	defer rows.Close()

	for rows.Next() {
		var queueID int64
		var forwardedChangeID sql.NullInt64
		var path, payload string
		if err := rows.Scan(&queueID, &forwardedChangeID, &path, &payload); err != nil {
			continue
		}

		status := "pending"
		var changeID int64

		if forwardedChangeID.Valid {
			changeID = forwardedChangeID.Int64
			// Look up the owner's pending_changes status
			var pcStatus string
			err := h.Database.QueryRow(
				`SELECT raw_status FROM parking WHERE id = ? AND source = 'pending_changes'`,
				changeID,
			).Scan(&pcStatus)
			if err == nil {
				switch pcStatus {
				case "pending":
					status = "pending"
				case "applied", "accepted":
					status = "accepted"
				case "rejected":
					status = "rejected"
				case "superseded":
					status = "superseded"
				default:
					status = pcStatus
				}
			}
		}

		reviewStatus = append(reviewStatus, map[string]interface{}{
			"bridge_queue_id": queueID,
			"change_id":       changeID,
			"status":          status,
			"action":          "upload", // default, could be enhanced from payload
			"path":            path,
		})
	}

	return reviewStatus
}

// handleBridgeStatus returns the bridge status for a project.
func (h *BridgeHandler) handleBridgeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	if userID == 0 {
		jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	projectID, err := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if err != nil || projectID == 0 {
		jsonError(w, http.StatusBadRequest, "project_id required")
		return
	}

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}

	// Only owner or bridge node can query status
	isOwner := project.OwnerID == userID
	isBridge := project.BridgeNodeID != nil && *project.BridgeNodeID == userID
	if !isOwner && !isBridge {
		jsonError(w, http.StatusForbidden, "not authorized")
		return
	}

	state, _ := h.Database.GetBridgeStateForServing(projectID)
	stats, _ := h.Database.GetBridgeQueueStats(projectID)

	resp := BridgeStatusResponse{
		ProjectID:    projectID,
		BridgeNodeID: project.BridgeNodeID,
		QueueStats:   stats,
	}
	if state != nil {
		resp.BridgeInstanceID = state.BridgeInstanceID
		resp.LastSyncAt = state.LastSyncAt
	}
	resp.IsBridgeActive = project.BridgeNodeID != nil

	respMap := map[string]interface{}{
		"project_id":         resp.ProjectID,
		"bridge_node_id":     resp.BridgeNodeID,
		"bridge_instance_id": resp.BridgeInstanceID,
		"queue_stats":        resp.QueueStats,
		"last_sync_at":       resp.LastSyncAt,
		"is_bridge_active":   resp.IsBridgeActive,
		"bridge_enabled":     h.BridgeEnabled,
	}
	writeJSON(w, http.StatusOK, respMap)
}

// RelayInvitationToken marks that the bridge is ready to route invitation tokens
// when enabled. The actual routing uses the bridge paths already present; this
// is a no-op hook that makes BridgeEnabled a real consumer.
func (h *BridgeHandler) RelayInvitationToken(projectID int64) bool {
	return h != nil && h.BridgeEnabled
}

// handleBridgeEnable enables bridge mode for a project (owner only).
func (h *BridgeHandler) handleBridgeEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID    int64 `json:"project_id"`
		BridgeNodeID int64 `json:"bridge_node_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProjectID == 0 {
		jsonError(w, http.StatusBadRequest, "project_id and bridge_node_id required")
		return
	}

	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}

	if project.OwnerID != userID {
		jsonError(w, http.StatusForbidden, "only owner can enable bridge")
		return
	}

	// Verify the bridge node exists and is an admin/user
	bridgeUser, err := h.Database.GetUserByID(req.BridgeNodeID)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "bridge node user not found")
		return
	}

	// Set bridge node on project
	if err := h.Database.SetProjectBridgeNode(req.ProjectID, req.BridgeNodeID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to set bridge node")
		return
	}

	// Initialize bridge state
	instanceID := fmt.Sprintf("bridge-%d-%d", req.BridgeNodeID, time.Now().Unix())
	state := &db.BridgeState{
		ProjectID:          req.ProjectID,
		BridgeInstanceID:   instanceID,
		LastOwnerManifest:  "{}",
		LastBridgeManifest: "{}",
		LastSyncAt:         nil,
	}
	h.Database.SetBridgeState(state)

	slog.Info("bridge: enabled", "project", req.ProjectID, "bridge_node", bridgeUser.Username, "instance", instanceID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":        "bridge enabled",
		"project_id":     req.ProjectID,
		"bridge_node_id": req.BridgeNodeID,
		"instance_id":    instanceID,
	})
}

// handleBridgeDisable disables bridge mode for a project (owner only).
func (h *BridgeHandler) handleBridgeDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProjectID == 0 {
		jsonError(w, http.StatusBadRequest, "project_id required")
		return
	}

	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}

	if project.OwnerID != userID {
		jsonError(w, http.StatusForbidden, "only owner can disable bridge")
		return
	}

	if err := h.Database.ClearProjectBridgeNode(req.ProjectID); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to clear bridge node")
		return
	}

	slog.Info("bridge: disabled", "project", req.ProjectID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "bridge disabled"})
}

// handleBridgeForcePush receives a multipart force-push from the owner
// (server-to-server Basic Auth). It stages the files and enqueues a
// bridge_queues/to_collaborator entry so the collaborator can pull them.
// Auth: Basic Auth of the bridge user (same as /api/bridge/push).
func (h *BridgeHandler) handleBridgeForcePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Basic Auth validation - same as handleBridgePush
	userID := GetUserID(r)
	if userID == 0 {
		jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid form data or payload too large")
		return
	}

	projectID, err := strconv.ParseInt(r.FormValue("project_id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "project_id required")
		return
	}
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}

	// Verify the authenticated user is the bridge node for this project
	if project.BridgeNodeID == nil || *project.BridgeNodeID != userID {
		jsonError(w, http.StatusForbidden, "only bridge node can force-push")
		return
	}

	targetUserID, err := strconv.ParseInt(r.FormValue("target_user_id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "target_user_id required")
		return
	}

	manifest := r.FormValue("manifest")
	if manifest == "" {
		jsonError(w, http.StatusBadRequest, "manifest required")
		return
	}
	if _, err := sync.LoadManifest(manifest); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid manifest payload")
		return
	}

	opsJSON := r.FormValue("ops")
	var ops []sync.Op
	if opsJSON != "" {
		if err := json.Unmarshal([]byte(opsJSON), &ops); err != nil {
			jsonError(w, http.StatusBadRequest, "invalid ops payload")
			return
		}
	}

	// Validate paths against target user's access
	for i := range ops {
		op := &ops[i]
		op.Path = strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
		op.TargetPath = strings.TrimPrefix(filepath.ToSlash(op.TargetPath), "/")
		if !safeRelPath(op.Path) {
			jsonError(w, http.StatusBadRequest, "invalid op path")
			return
		}
		if op.Type == "move" && !safeRelPath(op.TargetPath) {
			jsonError(w, http.StatusBadRequest, "invalid move target_path")
			return
		}
		if op.Type != "upload" && op.Type != "move" && op.Type != "delete" {
			jsonError(w, http.StatusBadRequest, "unknown op type: "+op.Type)
			return
		}
		// CheckProjectAccess validates the target user has access to this path
		if !h.Database.CheckProjectAccess(targetUserID, projectID, op.Path, op.Type == "upload" || op.Type == "move") {
			jsonError(w, http.StatusForbidden, "target user does not have access to path: "+op.Path)
			return
		}
	}

	// Stage files for upload/move ops
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to access project")
		return
	}
	for i := range ops {
		op := &ops[i]
		if op.Type == "upload" || op.Type == "move" {
			if err := StagePendingFile(r, project.ID, projectDir, h.StorageRoot, h.TempDir, targetUserID, op.Path); err != nil {
				slog.Warn("bridge/force-push: stagePendingFile failed", "path", op.Path, "error", err)
				jsonError(w, http.StatusBadRequest, "no se pudo preparar "+op.Path+": "+err.Error())
				return
			}
		}
	}

	// Build paths list from ops (for the queue payload)
	paths := make([]string, 0, len(ops))
	for _, op := range ops {
		if op.Type == "upload" || op.Type == "move" || op.Type == "delete" {
			paths = append(paths, op.Path)
		}
	}

	// Enqueue bridge queue entry for collaborator pull
	if err := h.Database.EnqueueBridgeToCollaborator(projectID, targetUserID, paths, manifest, opsJSON); err != nil {
		slog.Error("bridge: failed to enqueue force-push", "project", projectID, "target", targetUserID, "error", err)
		jsonError(w, http.StatusInternalServerError, "failed to enqueue")
		return
	}

	// Get the bridge queue ID for response
	var bridgeQueueID int64
	err = h.Database.QueryRow(
		`SELECT id FROM parking WHERE source = 'bridge_queues' AND direction = 'to_collaborator' AND project_id = ? AND legacy_id = ? ORDER BY id DESC LIMIT 1`,
		projectID, targetUserID,
	).Scan(&bridgeQueueID)
	if err != nil {
		slog.Warn("bridge: force-push enqueued but failed to get queue ID", "error", err)
		bridgeQueueID = 0
	}

	slog.Info("bridge: force-push enqueued", "project", projectID, "target_user", targetUserID, "paths", len(paths), "bridge_queue_id", bridgeQueueID)

	// Report transfer at the real byte boundary: force-push bytes staged for
	// collaborator delivery. real_ack=false (staged, not yet pulled/applied).
	var forcePushBytes int64
	var man sync.Manifest
	if err := json.Unmarshal([]byte(manifest), &man); err == nil {
		for _, op := range ops {
			if op.Type == "upload" || op.Type == "move" {
				if fi, ok := man[op.Path]; ok {
					forcePushBytes += fi.Size
				}
			}
		}
	}
	if forcePushBytes > 0 {
		ReportTransferDetailed(
			projectID, "push", "http", forcePushBytes, forcePushBytes,
			"bridge", "push", project.Name, "", "", "",
			"", "transfer", "",
			false, false, false,
		)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"bridge_queue_id": bridgeQueueID,
		"message":         "force-push enqueued for collaborator",
	})
}
