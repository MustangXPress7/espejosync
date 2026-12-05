package server

import (
	"encoding/json"
	"net/http"
)

// handleRemoteProjectOwnRegister lets the OWNER of a project register its
// own tracking row in remote_projects when sending the project to a server.
// This fixes the 23.4 toggle state: the owner needs a remote_projects row
// pointing to the server to show "En servidor" / enable revoke.
func (s *Server) handleRemoteProjectOwnRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	if userID == 0 {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		ProjectID int64  `json:"project_id"`
		ServerURL string `json:"server_url"`
		ServerName string `json:"server_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProjectID == 0 || req.ServerURL == "" {
		http.Error(w, `{"error":"project_id and server_url required"}`, http.StatusBadRequest)
		return
	}

	// Ensure user owns the project
	if !s.database.IsProjectOwner(req.ProjectID, userID) {
		http.Error(w, `{"error":"solo el propietario"}`, http.StatusForbidden)
		return
	}

	proj, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Create/update remote_projects row for owner -> server
	if err := s.database.AddRemoteProject(req.ServerURL, proj.Name, req.ProjectID, "/", "rw", req.ServerName, "", "", 0); err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "project_name": proj.Name})
}