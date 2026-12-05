package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"espejosync/internal/db"
)

// handleTransferOwnership transfers project ownership to another collaborator.
// POST /api/projects/transfer-ownership
// Requires: gate middleware (owner only)
func (h *ProjectsHandler) handleTransferOwnership(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)

	var req struct {
		ProjectID         int64  `json:"project_id"`
		NewOwnerUserID    string `json:"new_owner_user_id"`    // Global User ID (did:ed25519:...)
		NewOwnerLocalID   int64  `json:"new_owner_local_id"`   // Legacy: local user ID (for backward compat)
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	if req.NewOwnerUserID == "" && req.NewOwnerLocalID == 0 {
		http.Error(w, `{"error":"new_owner_user_id or new_owner_local_id required"}`, http.StatusBadRequest)
		return
	}

	// Verify requester is the owner
	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can transfer ownership"}`, http.StatusForbidden)
		return
	}

	// Resolve new owner's local user ID
	var newOwnerLocalID int64

	if req.NewOwnerUserID != "" {
		// Look up by global User ID in project_members
		// Pass userID as viewerID for GetProjectMembers
		members, err := h.Database.GetProjectMembers(req.ProjectID, userID)
		if err != nil {
			http.Error(w, `{"error":"failed to get project members"}`, http.StatusInternalServerError)
			return
		}

		found := false
		for _, m := range members {
			// Check if member has a global User ID that matches
			// For now, we match by username or check if there's a user_id column
			// The global User ID would be stored in a new column or derived
			if m.Username == req.NewOwnerUserID || m.DisplayName == req.NewOwnerUserID {
				newOwnerLocalID = m.UserID
				found = true
				break
			}
		}

		if !found {
			http.Error(w, `{"error":"target user is not a collaborator on this project"}`, http.StatusBadRequest)
			return
		}
	} else {
		newOwnerLocalID = req.NewOwnerLocalID
	}

	// Verify target is a collaborator with rw access
	members, err := h.Database.GetProjectMembers(req.ProjectID, userID)
	if err != nil {
		http.Error(w, `{"error":"failed to get project members"}`, http.StatusInternalServerError)
		return
	}

	var targetMember *db.ProjectMember
	for _, m := range members {
		if m.UserID == newOwnerLocalID {
			targetMember = &m
			break
		}
	}

	if targetMember == nil {
		http.Error(w, `{"error":"target user is not a project member"}`, http.StatusBadRequest)
		return
	}

	if targetMember.Access != "rw" {
		http.Error(w, `{"error":"target user must have read-write access"}`, http.StatusBadRequest)
		return
	}

	if targetMember.UserID == userID {
		http.Error(w, `{"error":"cannot transfer ownership to yourself"}`, http.StatusBadRequest)
		return
	}

	// Perform atomic ownership transfer
	previousOwnerName := ""

	// Get previous owner's display name
	if prevOwner, err := h.Database.GetUserByID(userID); err == nil {
		previousOwnerName = prevOwner.VisibleName
	}

	newOwnerName := targetMember.DisplayName
	if newOwnerName == "" {
		newOwnerName = targetMember.Username
	}

	err = h.Database.TransferProjectOwnership(req.ProjectID, userID, newOwnerLocalID)
	if err != nil {
		http.Error(w, `{"error":"failed to transfer ownership: ` + err.Error() + `"}`, http.StatusInternalServerError)
		return
	}

	// Log activity
	h.Database.LogActivity(userID, "ownership_transferred", strconv.FormatInt(req.ProjectID, 10),
		"Propiedad transferida a "+newOwnerName+" (was: "+previousOwnerName+")")

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"message": "Propiedad transferida a " + newOwnerName,
		"new_owner": map[string]any{
			"user_id":         targetMember.Username, // Legacy: local username
			"global_user_id":  req.NewOwnerUserID,    // New: global User ID
			"display_name":    newOwnerName,
		},
		"previous_owner": map[string]any{
			"user_id":      project.OwnerID,
			"display_name": previousOwnerName,
		},
	})
}