package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
)

// qt5 Task 2: remote-project revoke is fenced by the stable global identity
// (global_project_id), never by a bare local integer id. The public endpoint
// additionally requires the sync Basic credentials stored on the matched
// remote row; revoke-local keeps the operator gate and resolves any legacy
// integer id to its gid server-side, then matches by gid exactly like the
// public path. Both fail closed (400/401/404) and delete nothing on failure,
// and every filesystem delete is pathguard-validated under the data root
// before any os.RemoveAll (INV-16).

type remoteProjectRevokeRequest struct {
	OwnerURL        string `json:"owner_url"`
	OwnerDID        string `json:"owner_did"`
	ProjectID       int64  `json:"project_id"`
	GlobalProjectID string `json:"global_project_id"`
}

// revokeMatchesByGID returns the remote rows whose stable identity is gid,
// additionally fenced by owner_url / owner_did when supplied. An owner_did
// fence compares against the hosted owner binding recorded for the gid
// (fail closed when no binding exists to fence against).
func revokeMatchesByGID(database *db.Database, gid, ownerURL, ownerDID string) []db.RemoteProject {
	gid = strings.TrimSpace(gid)
	if gid == "" {
		return nil
	}
	projects, err := database.ListRemoteProjects()
	if err != nil {
		return nil
	}
	boundOwnerDID := ""
	if strings.TrimSpace(ownerDID) != "" {
		boundOwnerDID, _ = database.GetSetting(db.HostedProjectOwnerDIDKeyGlobal(gid))
	}
	var matches []db.RemoteProject
	for _, rp := range projects {
		if !strings.EqualFold(strings.TrimSpace(rp.GlobalProjectID), gid) {
			continue
		}
		if strings.TrimSpace(ownerURL) != "" &&
			!strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(rp.ServerURL), "/"), strings.TrimSuffix(strings.TrimSpace(ownerURL), "/")) {
			continue
		}
		if strings.TrimSpace(ownerDID) != "" {
			if boundOwnerDID == "" || !strings.EqualFold(strings.TrimSpace(boundOwnerDID), strings.TrimSpace(ownerDID)) {
				continue
			}
		}
		matches = append(matches, rp)
	}
	return matches
}

// revokeCredsValid reports whether the presented Basic credentials equal the
// sync credentials stored on the matched remote row (constant-time compare).
// Empty stored credentials never validate: fail closed.
func revokeCredsValid(r *http.Request, rp db.RemoteProject) bool {
	username, password, ok := r.BasicAuth()
	if !ok || strings.TrimSpace(rp.Username) == "" || rp.Password == "" {
		return false
	}
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(rp.Username)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(rp.Password)) == 1
	return userOK && passOK
}

// validateRevokePaths pathguard-checks every non-empty LocalPath before any
// delete happens. Empty paths are skipped (never RemoveAll an empty path).
func (s *Server) validateRevokePaths(targets []db.RemoteProject) error {
	dataRoot := s.serverDataRoot()
	for _, rp := range targets {
		if strings.TrimSpace(rp.LocalPath) == "" {
			continue
		}
		if err := validateHostedDeletePath(dataRoot, hostedRel(dataRoot, rp.LocalPath)); err != nil {
			return err
		}
	}
	return nil
}

func writeRevokeError(w http.ResponseWriter, status int, msg string) {
	http.Error(w, `{"error":"`+msg+`"}`, status)
}

// handleRemoteProjectRevoke (public) lets an authenticated owner revoke a
// project previously sent to this server. It matches exactly by
// global_project_id (fenced by owner_url/owner_did when supplied), verifies
// the caller against the sync Basic credentials stored on the matched row,
// pathguard-validates every LocalPath under the data root, and only then
// deletes folders and marks rows revoked. Fail-closed: 400 without gid, 401
// on bad/missing credentials, 404 when no row matches; nothing is deleted on
// any failure. A repeat call for an already-revoked gid is an idempotent
// success with revoked=0.
func (s *Server) handleRemoteProjectRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeRevokeError(w, http.StatusMethodNotAllowed, "método no permitido")
		return
	}
	var req remoteProjectRevokeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRevokeError(w, http.StatusBadRequest, "solicitud inválida")
		return
	}
	gid := strings.TrimSpace(req.GlobalProjectID)
	if gid == "" {
		// An integer project_id alone never matches and never deletes.
		writeRevokeError(w, http.StatusBadRequest, "global_project_id requerido")
		return
	}

	targets := revokeMatchesByGID(s.database, gid, req.OwnerURL, req.OwnerDID)
	if len(targets) == 0 {
		writeRevokeError(w, http.StatusNotFound, "proyecto remoto no encontrado")
		return
	}

	authed := false
	for _, rp := range targets {
		if revokeCredsValid(r, rp) {
			authed = true
			break
		}
	}
	if !authed {
		w.Header().Set("WWW-Authenticate", `Basic realm="EspejoSync"`)
		writeRevokeError(w, http.StatusUnauthorized, "credenciales inválidas")
		return
	}

	if err := s.validateRevokePaths(targets); err != nil {
		slog.Warn("revoke: refusing unsafe local path", "global_project_id", gid, "error", err)
		writeRevokeError(w, http.StatusBadRequest, "ruta local fuera de la raíz de datos")
		return
	}

	revoked := 0
	alreadyRevoked := true
	for _, rp := range targets {
		wasRevoked := rp.RevokedAt != nil
		if !wasRevoked {
			alreadyRevoked = false
		}
		if strings.TrimSpace(rp.LocalPath) != "" {
			if err := os.RemoveAll(rp.LocalPath); err != nil {
				slog.Warn("revoke: failed to remove folder", "path", rp.LocalPath, "error", err)
			}
		}
		if err := s.database.RevokeRemoteProject(int64(rp.ID)); err != nil {
			slog.Warn("revoke: failed to mark revoked", "id", rp.ID, "error", err)
			continue
		}
		if !wasRevoked {
			revoked++
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":         "revocado",
		"revoked":         revoked,
		"already_revoked": alreadyRevoked && revoked == 0,
	})
}

// handleRemoteProjectRevokeLocal (gate-protected, operator-only) revokes the
// remote_projects rows for one global identity on THIS instance and returns
// the server_urls revoked so the caller can notify each server. The match is
// by global_project_id; a legacy integer project_id is resolved to its gid
// server-side first (the operator gate is already the authentication here).
// Every LocalPath is pathguard-validated before anything is deleted.
func (s *Server) handleRemoteProjectRevokeLocal(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeRevokeError(w, http.StatusMethodNotAllowed, "método no permitido")
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		writeRevokeError(w, http.StatusForbidden, "solo el operador")
		return
	}
	var req remoteProjectRevokeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRevokeError(w, http.StatusBadRequest, "solicitud inválida")
		return
	}
	gid := strings.TrimSpace(req.GlobalProjectID)
	if gid == "" && req.ProjectID > 0 {
		gid = globalProjectIDFor(s.database, req.ProjectID)
	}
	if gid == "" {
		writeRevokeError(w, http.StatusBadRequest, "global_project_id requerido")
		return
	}

	targets := revokeMatchesByGID(s.database, gid, req.OwnerURL, req.OwnerDID)
	if len(targets) == 0 {
		writeRevokeError(w, http.StatusNotFound, "proyecto remoto no encontrado")
		return
	}
	if err := s.validateRevokePaths(targets); err != nil {
		slog.Warn("revoke-local: refusing unsafe local path", "global_project_id", gid, "error", err)
		writeRevokeError(w, http.StatusBadRequest, "ruta local fuera de la raíz de datos")
		return
	}

	urlSet := map[string]bool{}
	revoked := 0
	alreadyRevoked := true
	for _, rp := range targets {
		if rp.RevokedAt != nil {
			continue
		}
		alreadyRevoked = false
		if err := s.database.RevokeRemoteProject(int64(rp.ID)); err != nil {
			slog.Warn("revoke-local: failed to mark revoked", "id", rp.ID, "error", err)
			continue
		}
		revoked++
		if rp.ServerURL != "" {
			urlSet[rp.ServerURL] = true
		}
	}

	// 24.15-06 (G-24.15-3c): supersede this project's hosted credentials to
	// empty so the custodian's confirmation signal (hosted_confirmed on
	// GET /api/remote-projects) cannot resurrect on a tracking row recreated
	// by a later re-send. Best-effort like the server notice below: a failure
	// is logged, never fatal to the already-applied revoke. Re-acceptance
	// rewrites both settings via the join/accept callback before
	// hosted_confirmed can read true again. Custodian-side revoke
	// (handleRemoteProjectRevoke) deliberately does not touch settings.
	for _, rp := range targets {
		if rp.ProjectID > 0 {
			if err := s.database.SetSetting(hostedSyncUserKey(rp.ProjectID), ""); err != nil {
				slog.Warn("revoke-local: failed to supersede hosted sync user setting", "project_id", rp.ProjectID, "error", err)
			}
			if err := s.database.SetSetting(hostedSyncPassKey(rp.ProjectID), ""); err != nil {
				slog.Warn("revoke-local: failed to supersede hosted sync pass setting", "project_id", rp.ProjectID, "error", err)
			}
		}
	}
	if err := s.database.SetSetting(hostedSyncUserKeyGlobal(gid), ""); err != nil {
		slog.Warn("revoke-local: failed to supersede hosted sync user setting (global)", "global_project_id", gid, "error", err)
	}
	if err := s.database.SetSetting(hostedSyncPassKeyGlobal(gid), ""); err != nil {
		slog.Warn("revoke-local: failed to supersede hosted sync pass setting (global)", "global_project_id", gid, "error", err)
	}

	// Delete local folders (pathguard-validated above; empty paths skipped)
	// and best-effort notify each server via its public revoke endpoint with
	// the Basic credentials this node uses against that server (from its own
	// remote row). Notice errors are swallowed — no retry (23.6 owns the queue).
	for _, rp := range targets {
		if rp.RevokedAt != nil {
			continue
		}
		if strings.TrimSpace(rp.LocalPath) != "" {
			if err := os.RemoveAll(rp.LocalPath); err != nil {
				slog.Warn("revoke-local: failed to remove folder", "path", rp.LocalPath, "error", err)
			}
		}
		if rp.ServerURL != "" {
			_ = ownerNotifyDo(revokeNotify{
				OwnerURL:        rp.ServerURL,
				OwnURL:          s.ownServerURL(),
				ProjectID:       rp.ProjectID,
				GlobalProjectID: gid,
				Username:        rp.Username,
				Password:        rp.Password,
			})
		}
	}

	urls := make([]string, 0, len(urlSet))
	for u := range urlSet {
		urls = append(urls, u)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"revoked":         revoked,
		"already_revoked": alreadyRevoked && revoked == 0,
		"server_urls":     urls,
	})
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

// revokeNotify carries one best-effort revoke notice to a peer's public
// revoke endpoint: the global identity plus the Basic credentials this node
// uses against that peer (taken from its own remote row for that peer).
type revokeNotify struct {
	OwnerURL        string
	OwnURL          string
	ProjectID       int64
	GlobalProjectID string
	Username        string
	Password        string
}

// ownerNotifyDo performs the server→owner best-effort revoke notice: a Go
// HTTP client POST to the peer's public /api/remote-projects/revoke carrying
// the global identity and Basic credentials. Errors are swallowed by callers
// (no retry — 23.6 owns the queue). It is a variable so tests can replace it
// with a capturing or failing stub.
var ownerNotifyDo = func(n revokeNotify) error {
	body, _ := json.Marshal(map[string]interface{}{
		"owner_url":         n.OwnURL,
		"project_id":        n.ProjectID,
		"global_project_id": n.GlobalProjectID,
	})
	u := strings.TrimSuffix(n.OwnerURL, "/") + "/api/remote-projects/revoke"
	req, err := http.NewRequest("POST", u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(n.Username) != "" {
		req.SetBasicAuth(n.Username, n.Password)
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
