package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
)

// handleRemoteProjectRevoke (public) lets an owner revoke a project that was
// previously sent to this server. The server matches the remote_project by
// (owner_url, project_id), deletes its local folder and marks the row revoked.
// Consistent with the share-incoming trust model (LAN topology).
func (s *Server) handleRemoteProjectRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		OwnerURL  string `json:"owner_url"`
		ProjectID int64  `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	// Find matching remote_project rows.
	projects, err := s.database.ListRemoteProjects()
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	var targets []db.RemoteProject
	for _, rp := range projects {
		if rp.ProjectID != req.ProjectID {
			continue
		}
		if req.OwnerURL != "" && rp.ServerURL != req.OwnerURL {
			continue
		}
		targets = append(targets, rp)
	}
	if len(targets) == 0 {
		// Nothing to revoke; report success (idempotent).
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"message": "nada que revocar", "revoked": 0})
		return
	}

	revoked := 0
	for _, rp := range targets {
		if rp.LocalPath != "" {
			if err := os.RemoveAll(rp.LocalPath); err != nil {
				slog.Warn("revoke: failed to remove folder", "path", rp.LocalPath, "error", err)
			}
		}
		if err := s.database.RevokeRemoteProject(int64(rp.ID)); err != nil {
			slog.Warn("revoke: failed to mark revoked", "id", rp.ID, "error", err)
			continue
		}
		revoked++
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "revocado", "revoked": revoked})
}

// handleRemoteProjectRevokeLocal (gate-protected) revokes all remote_projects
// for a given owner project_id on THIS instance (proprietor side) and returns
// the server_urls that were revoked so the caller can notify each server.
func (s *Server) handleRemoteProjectRevokeLocal(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	// Collect server_urls before revoking.
	projects, _ := s.database.ListRemoteProjects()
	urlSet := map[string]bool{}
	for _, rp := range projects {
		if rp.ProjectID == req.ProjectID && rp.RevokedAt == nil {
			urlSet[rp.ServerURL] = true
		}
	}
	n, err := s.database.RevokeRemoteProjectsByProjectID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	// 24.15-06 (G-24.15-3c): supersede this project's hosted credentials to
	// empty so the custodian's confirmation signal (hosted_confirmed on
	// GET /api/remote-projects) cannot resurrect on a tracking row recreated
	// by a later re-send. Best-effort like the server notice below: a failure
	// is logged, never fatal to the already-applied revoke. Re-acceptance
	// rewrites both settings via the join/accept callback before
	// hosted_confirmed can read true again. Custodian-side revoke
	// (handleRemoteProjectRevoke) deliberately does not touch settings.
	if err := s.database.SetSetting(hostedSyncUserKey(req.ProjectID), ""); err != nil {
		slog.Warn("revoke-local: failed to supersede hosted sync user setting", "project_id", req.ProjectID, "error", err)
	}
	if err := s.database.SetSetting(hostedSyncPassKey(req.ProjectID), ""); err != nil {
		slog.Warn("revoke-local: failed to supersede hosted sync pass setting", "project_id", req.ProjectID, "error", err)
	}
	// The pair minted after v64 lives under the global key; clearing only the
	// legacy local key would let hosted_confirmed resurrect on re-send.
	if gid := globalProjectIDFor(s.database, req.ProjectID); gid != "" {
		if err := s.database.SetSetting(hostedSyncUserKeyGlobal(gid), ""); err != nil {
			slog.Warn("revoke-local: failed to supersede hosted sync user setting (global)", "project_id", req.ProjectID, "error", err)
		}
		if err := s.database.SetSetting(hostedSyncPassKeyGlobal(gid), ""); err != nil {
			slog.Warn("revoke-local: failed to supersede hosted sync pass setting (global)", "project_id", req.ProjectID, "error", err)
		}
	}

	// D-23.5-04: for each revoked project, delete the local folder when
	// LocalPath is set (guarded so the owner's own-register row, whose
	// local_path is '', never deletes real data), then perform a best-effort
	// server→owner notice via the owner's public /api/remote-projects/revoke.
	// Notice errors are swallowed — no retry (23.6 owns the queue).
	for _, rp := range projects {
		if rp.ProjectID != req.ProjectID || rp.RevokedAt != nil {
			continue
		}
		if rp.LocalPath != "" {
			if err := os.RemoveAll(rp.LocalPath); err != nil {
				slog.Warn("revoke-local: failed to remove folder", "path", rp.LocalPath, "error", err)
			}
		}
		if rp.ServerURL != "" {
			ownerNotifyDo(rp.ServerURL, req.ProjectID, s.ownServerURL())
		}
	}

	urls := make([]string, 0, len(urlSet))
	for u := range urlSet {
		urls = append(urls, u)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"revoked": n, "server_urls": urls})
}

// ownServerURL returns this instance's public URL (http://host:port) for the
// owner_url field of the best-effort notice. Empty when not configured.
func (s *Server) ownServerURL() string {
	if s.config.Server.Host != "" && s.config.Server.Port != 0 {
		scheme := "http"
		if s.tlsEnabled {
			scheme = "https"
		}
		return scheme + "://" + s.config.Server.Host + ":" + strconv.Itoa(s.config.Server.Port)
	}
	return ""
}

// ownerNotifyDo performs the server→owner best-effort revoke notice: a Go
// HTTP client POST to the owner's public /api/remote-projects/revoke. Errors
// are swallowed (no retry — 23.6 owns the queue). It is a variable so tests
// can replace it with a capturing or failing stub.
var ownerNotifyDo = func(ownerURL string, projectID int64, ownURL string) error {
	body, _ := json.Marshal(map[string]interface{}{
		"owner_url":  ownURL,
		"project_id": projectID,
	})
	u := strings.TrimSuffix(ownerURL, "/") + "/api/remote-projects/revoke"
	req, err := http.NewRequest("POST", u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}