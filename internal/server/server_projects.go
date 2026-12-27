package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// appExit is os.Exit behind a variable so tests can stub the process exit
// and assert the close contract without dying.
var appExit = os.Exit

// appCloseDelay lets the 200 flush before the process dies; tests shrink it.
var appCloseDelay = 800 * time.Millisecond

// handleAppClose powers the last step of the D-11 rustic relocation flow:
// after the new location is stored and the mandatory app-close warning is
// confirmed, the UI POSTs here and the process exits so the user can move
// the folder by hand with no open handles or mid-flight sync. Guarded:
// POST-only, operator-only (a collaborator account must never be able to
// kill someone else's instance over the network).
func (s *Server) handleAppClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador puede cerrar la aplicación"}`, http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "cerrando la aplicación...",
	})
	go func() {
		time.Sleep(appCloseDelay)
		appExit(0)
	}()
}

// checkSavePath is the fail-closed validation for hand-typed location
// fields (22.11-05 D-10 rollout, T-22.11-09): containment under the value's
// own volume root first (ResolvePath — symlink/junction escapes fail closed),
// then, unless relocate, the leaf must exist and be a directory.
// Relocation (D-11) stores the destination BEFORE the manual move (the app
// closes right after the PUT), so relocate:true skips the leaf-exists check
// but still refuses unresolvable or escaping values. errJSON carries the
// UI-SPEC rejection copy verbatim for the save-time toast.
func checkSavePath(raw string, relocate bool) (abs string, errJSON string, ok bool) {
	const invalidJSON = `{"error":"No se guardó: la ruta no es válida en este equipo."}`
	absValue, err := filepath.Abs(raw)
	if err != nil {
		return "", invalidJSON, false
	}
	root := browseVolumeRoot(absValue)
	rel, err := filepath.Rel(root, absValue)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", invalidJSON, false
	}
	absTarget, _, err := ResolvePath(root, rel)
	if err != nil {
		return "", invalidJSON, false
	}
	if !relocate {
		fi, err := os.Stat(absTarget)
		if err != nil || !fi.IsDir() {
			return "", `{"error":"No se guardó: la ruta no existe en el servidor."}`, false
		}
	}
	return absTarget, "", true
}

func (s *Server) handleProjectLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != "PUT" && r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID int64  `json:"project_id"`
		Location  string `json:"location"`
		// Relocate marks the D-11 rustic flow: the destination is stored
		// before the manual move (app closes right after), so leaf
		// existence is not required — containment still is.
		Relocate bool `json:"relocate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 || req.Location == "" {
		http.Error(w, `{"error":"project_id and location required"}`, http.StatusBadRequest)
		return
	}
	project, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can change the project location"}`, http.StatusForbidden)
		return
	}

	// 22.11-05 (D-10/D-11): fail-closed re-check, never trust the field. No
	// MkdirAll: relocation stores a destination the user creates by hand
	// after the close; plain saves require an existing directory.
	abs, errJSON, ok := checkSavePath(req.Location, req.Relocate)
	if !ok {
		http.Error(w, errJSON, http.StatusBadRequest)
		return
	}

	if err := s.database.SetProjectStoragePath(req.ProjectID, abs); err != nil {
		http.Error(w, `{"error":"failed to save location"}`, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "ubicación actualizada",
		"storage_path": abs,
	})
}

// handleProjectOpenFolder opens the project's storage folder in the OS file
// explorer when possible (to match remote project behavior) and returns the path.
func (s *Server) handleProjectOpenFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		projectIDStr = r.FormValue("project_id")
	}
	if projectIDStr == "" {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	project, err := s.database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Allow owner and members with rw access to open the folder
	member, err := s.database.GetProjectMember(projectID, userID)
	if err != nil || (project.OwnerID != userID && (member == nil || member.Access != "rw")) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	if project.StoragePath == "" {
		http.Error(w, `{"error":"project has no storage path configured"}`, http.StatusBadRequest)
		return
	}

	abs, err := filepath.Abs(project.StoragePath)
	if err != nil {
		http.Error(w, `{"error":"invalid storage path"}`, http.StatusInternalServerError)
		return
	}

	resp := map[string]interface{}{
		"path":     abs,
		"file_url": "file://" + filepath.ToSlash(abs),
	}

	// Same UX as remote projects: open the local explorer when supported.
	if runtime.GOOS == "windows" {
		if err := exec.Command("explorer.exe", abs).Start(); err == nil {
			resp["opened"] = true
			resp["message"] = "Carpeta abierta en el explorador de archivos"
		} else {
			slog.Warn("project-open-folder: failed to launch explorer", "project_id", projectID, "path", abs, "error", err)
			resp["opened"] = false
			resp["message"] = "No se pudo abrir el explorador de archivos automáticamente"
		}
	} else {
		resp["opened"] = false
		resp["message"] = "Abrir carpeta en el explorador"
	}

	json.NewEncoder(w).Encode(resp)
}

// handleRemoteProjectOpenFolder launches Windows Explorer at the remote
// project's local_path (G-22.12-3-6). The collaborator clicks the remote
// project card on the dashboard and the OS file explorer opens at the synced
// local folder instead of a redundant configuration tab. The path is the one
// this instance itself stored when joining the project, so launching explorer
// with it is a local-only, user-owned operation.
func (s *Server) handleRemoteProjectOpenFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(id)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"remote project has no local path configured"}`, http.StatusBadRequest)
		return
	}
	abs, err := filepath.Abs(rp.LocalPath)
	if err != nil {
		http.Error(w, `{"error":"invalid local path"}`, http.StatusInternalServerError)
		return
	}
	// explorer.exe is a standard Windows binary; the argument is the locally
	// stored path, not user-supplied shell input.
	if err := exec.Command("explorer.exe", abs).Start(); err != nil {
		slog.Error("remote-open-folder: failed to launch explorer", "rp_id", id, "path", abs, "error", err)
		http.Error(w, `{"error":"no se pudo abrir el explorador de archivos"}`, http.StatusInternalServerError)
		return
	}
	slog.Info("remote-open-folder: opened explorer at remote project local path", "rp_id", id, "path", abs)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"path":    abs,
		"message": "Carpeta abierta en el explorador de archivos",
	})
}

// pushBlockedByLock is the D-14 principal-aware push gate (22.12-03): a
// non-owner principal pushing to a locked project is refused, while the
// owner path is never blocked. It reuses the locked_until_synced flag on the
// owner's own projects row (BL-01: read through IsProjectLocked — the same
// flag SetProjectLock writes, no new permission table or system). A lookup
// failure is reported so the caller can fail closed (same posture as the
// exclusion lookup in handlePush).
func pushBlockedByLock(database *db.Database, project *db.Project, userID int64) (bool, error) {
	if project.OwnerID == userID {
		return false, nil
	}
	return database.IsProjectLocked(project.ID)
}

// handleProjectLock allows the owner to lock a project until the collaborator
// pulls and applies the latest changes. Only the owner can call this.
func (s *Server) handleProjectLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	project, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can lock the project"}`, http.StatusForbidden)
		return
	}

	// Lock all collaborators' remote_projects for this project
	if err := s.database.SetProjectLock(req.ProjectID, true); err != nil {
		http.Error(w, `{"error":"failed to lock project"}`, http.StatusInternalServerError)
		return
	}

	s.database.LogActivity(userID, "project_locked", project.Name, "Proyecto bloqueado hasta sincronizar")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Proyecto bloqueado hasta sincronizar",
		"locked":  true,
	})
}

// handleProjectUnlock clears the D-14 lock (BL-01 unlock path): without it a
// set flag would hold forever, since no pull path clears it. Only the owner
// can call this; the response mirrors handleProjectLock.
func (s *Server) handleProjectUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	project, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can unlock the project"}`, http.StatusForbidden)
		return
	}

	if err := s.database.SetProjectLock(req.ProjectID, false); err != nil {
		http.Error(w, `{"error":"failed to unlock project"}`, http.StatusInternalServerError)
		return
	}

	// Unlock must not leave queued collaborator changes parked behind a stale
	// backoff slot (a 423 rejection rescheduled them up to an hour out).
	requeued, requeueErr := s.database.RequeueBridgeForProject(req.ProjectID)
	if requeueErr != nil {
		slog.Warn("project/unlock: could not requeue bridge items", "project_id", req.ProjectID, "error", requeueErr)
	} else if requeued > 0 {
		slog.Info("project/unlock: bridge items made immediately due", "project_id", req.ProjectID, "items", requeued)
	}

	s.database.LogActivity(userID, "project_unlocked", project.Name, "Proyecto desbloqueado")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":  "Proyecto desbloqueado",
		"locked":   false,
		"requeued": requeued,
	})
}

// handleProjectForceSync allows the owner to force a sync on the collaborator.
// This triggers a pull on the collaborator's next sync interval.
// If the project has a bridge configured, pushes changes to the bridge via force-push.
func (s *Server) handleProjectForceSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	project, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can force sync"}`, http.StatusForbidden)
		return
	}

	// Force sync: lock the project (the collaborator's push stays blocked
	// until they pull) and fan out one real delivery intent plus one UI/TTL
	// marker per member. The owner keeps no remote_projects row for its own
	// projects, so members are enumerated from project_members
	// (22.10-GAP-GHOST-REMOTE).
	if err := s.database.SetProjectLock(req.ProjectID, true); err != nil {
		http.Error(w, `{"error":"failed to force sync"}`, http.StatusInternalServerError)
		return
	}

	members, err := s.database.GetProjectMembers(project.ID, userID)
	if err != nil {
		slog.Warn("force-sync: member lookup failed", "project_id", project.ID, "error", err)
	}
	var allPaths []string
	if s.sync != nil {
		resolved, rerr := s.sync.resolveNonPersistentPaths(project)
		if rerr != nil {
			// A broken tree read must not strand the marker: the row still
			// represents an in-flight "Enviar", and the next pull recomputes
			// the manifest anyway.
			slog.Warn("force-sync: path resolution failed", "project_id", project.ID, "error", rerr)
		} else {
			allPaths = resolved
		}
	}

	// Check if project has a bridge configured
	hasBridge := project.BridgeNodeID != nil
	var bridgeRP *db.RemoteProject
	if hasBridge && s.syncClient != nil {
		// Find the bridge remote project for this project (is_bridge=1)
		bridgeRPs, err := s.database.ListRemoteProjectsByOwner(project.OwnerID, 1)
		if err == nil {
			for _, rp := range bridgeRPs {
				if rp.ProjectID == project.ID && rp.RevokedAt == nil {
					bridgeRP = &rp
					break
				}
			}
		}
		if bridgeRP == nil {
			slog.Warn("force-sync: bridge configured but no bridge remote project found", "project_id", project.ID)
			hasBridge = false
		}
	}

	enqueued := 0
	serverPendingCount := 0
	for _, m := range members {
		if m.UserID == project.OwnerID {
			continue
		}
		// Restrict to the member's sections, same entitlement rule as
		// handleForcePush (T-22-05-01).
		allowed := make([]string, 0, len(allPaths))
		for _, p := range allPaths {
			if s.database.CheckProjectAccess(m.UserID, project.ID, p, false) {
				allowed = append(allowed, p)
			}
		}

		// If bridge is configured, push to bridge via force-push
		if hasBridge && bridgeRP != nil && s.syncClient != nil && len(allowed) > 0 {
			// Build manifest and ops for the allowed paths
			projectDir := projectDirFor(project, s.config.Storage.RootPath)
			baseStr, _ := s.database.GetProjectManifestCache(project.ID)
			baseline, _ := sync.LoadManifest(baseStr)
			manifest, merr := sync.ComputeManifestCached(projectDir, baseline)
			if merr != nil {
				slog.Warn("force-sync: manifest compute failed", "project_id", project.ID, "error", merr)
			} else {
				s.database.SetProjectManifestCache(project.ID, manifest.Marshal())
			}
			ops := sync.ComputeDelta(manifest, baseline)
			// Filter ops to only allowed paths
			allowedSet := make(map[string]bool, len(allowed))
			for _, p := range allowed {
				allowedSet[p] = true
			}
			filteredOps := make([]sync.Op, 0, len(ops))
			for _, op := range ops {
				if allowedSet[op.Path] {
					filteredOps = append(filteredOps, op)
				}
			}

			if len(filteredOps) > 0 {
				// Prepare multipart request to bridge
				opsJSON, _ := json.Marshal(filteredOps)
				manifestJSON := manifest.Marshal()

				// Build multipart body
				var body bytes.Buffer
				mw := multipart.NewWriter(&body)
				mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
				mw.WriteField("target_user_id", strconv.FormatInt(m.UserID, 10))
				mw.WriteField("manifest", manifestJSON)
				mw.WriteField("ops", string(opsJSON))

				// Stage files for upload/move ops
				for _, op := range filteredOps {
					if op.Type == "upload" || op.Type == "move" {
						src := filepath.Join(projectDir, filepath.FromSlash(op.Path))
						f, ferr := os.Open(src)
						if ferr != nil {
							slog.Warn("force-sync: failed to open file for bridge push", "path", op.Path, "error", ferr)
							continue
						}
						part, perr := mw.CreateFormFile(op.Path, filepath.Base(op.Path))
						if perr != nil {
							f.Close()
							slog.Warn("force-sync: failed to create form part", "path", op.Path, "error", perr)
							continue
						}
						if _, cerr := io.Copy(part, f); cerr != nil {
							f.Close()
							slog.Warn("force-sync: failed to copy file for bridge push", "path", op.Path, "error", cerr)
							continue
						}
						f.Close()
					}
				}
				mw.Close()

				// Send to bridge
				url := strings.TrimSuffix(bridgeRP.ServerURL, "/") + "/api/bridge/force-push"
				reqFactory := func() (*http.Request, error) {
					req, err := http.NewRequest("POST", url, bytes.NewReader(body.Bytes()))
					if err != nil {
						return nil, err
					}
					req.Header.Set("Content-Type", mw.FormDataContentType())
					req.SetBasicAuth(bridgeRP.Username, bridgeRP.Password)
					return req, nil
				}

				client := s.syncClient.clientFor(bridgeRP, false)
				resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
				if err != nil {
					slog.Error("force-sync: bridge force-push failed", "project_id", project.ID, "user_id", m.UserID, "error", err)
				} else {
					respBody, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						var bridgeResp struct {
							BridgeQueueID int64 `json:"bridge_queue_id"`
						}
						if err := json.Unmarshal(respBody, &bridgeResp); err == nil && bridgeResp.BridgeQueueID > 0 {
							// Create server_pending entry with bridge_queue_id
							serverPayload, _ := json.Marshal(map[string]interface{}{
								"bridge_queue_id": bridgeResp.BridgeQueueID,
								"paths":           allowed,
							})
							if err := s.database.EnqueueServerPending(project.ID, m.UserID, string(serverPayload)); err != nil {
								slog.Warn("force-sync: enqueue server_pending failed", "project_id", project.ID, "user_id", m.UserID, "error", err)
							} else {
								serverPendingCount++
							}
						}
					} else {
						slog.Warn("force-sync: bridge force-push rejected", "project_id", project.ID, "user_id", m.UserID, "status", resp.StatusCode, "body", string(respBody))
					}
				}
			}
		}

		if s.sync != nil {
			if err := s.database.EnqueueForcePush(project.ID, m.UserID, allowed); err != nil {
				slog.Warn("force-sync: enqueue intent failed", "project_id", project.ID, "user_id", m.UserID, "error", err)
				continue
			}
		}
		payload := fmt.Sprintf(`{"paths":%d}`, len(allowed))
		if err := s.database.EnqueueOwnerPush(project.ID, m.UserID, payload); err != nil {
			slog.Warn("force-sync: enqueue marker failed", "project_id", project.ID, "user_id", m.UserID, "error", err)
			continue
		}
		enqueued++
	}

	s.database.LogActivity(userID, "project_force_sync", project.Name, "Sincronización forzada iniciada")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":        "Sincronización forzada — el colaborador recibirá los cambios en su próxima sincronización",
		"forced":         true,
		"enqueued":       enqueued,
		"server_pending": serverPendingCount,
	})
}

// handleRemoteProjectLock locks a single remote project (one collaborator)
// until they sync. Only the owner of the project can call this.
func (s *Server) handleRemoteProjectLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	var req struct {
		RemoteProjectID int64 `json:"remote_project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.RemoteProjectID == 0 {
		http.Error(w, `{"error":"remote_project_id required"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(req.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	// Verify the caller is the owner of the project this remote project points to
	project, err := s.database.GetProjectByID(rp.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can lock the project"}`, http.StatusForbidden)
		return
	}
	if err := s.database.SetRemoteProjectLock(req.RemoteProjectID, true); err != nil {
		http.Error(w, `{"error":"failed to lock remote project"}`, http.StatusInternalServerError)
		return
	}
	s.database.LogActivity(userID, "project_locked", project.Name, "Colaborador bloqueado hasta sincronizar (RP:"+strconv.FormatInt(req.RemoteProjectID, 10)+")")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Colaborador bloqueado hasta sincronizar",
		"locked":  true,
	})
}

// handleRemoteProjectForceSync forces a sync on a single remote project
// (one collaborator). Only the owner of the project can call this.
func (s *Server) handleRemoteProjectForceSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	var req struct {
		RemoteProjectID int64 `json:"remote_project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.RemoteProjectID == 0 {
		http.Error(w, `{"error":"remote_project_id required"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(req.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	project, err := s.database.GetProjectByID(rp.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can force sync"}`, http.StatusForbidden)
		return
	}
	if err := s.database.SetRemoteProjectLock(req.RemoteProjectID, true); err != nil {
		http.Error(w, `{"error":"failed to force sync"}`, http.StatusInternalServerError)
		return
	}
	s.database.LogActivity(userID, "project_force_sync", project.Name, "Sincronización forzada iniciada (RP:"+strconv.FormatInt(req.RemoteProjectID, 10)+")")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Sincronización forzada — el colaborador recibirá los cambios en su próxima sincronización",
		"forced":  true,
	})
}

func (s *Server) handleProjectQuota(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" && r.Method != "PUT" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var req struct {
		ProjectID   int64  `json:"project_id"`
		QuotaGB     int64  `json:"quota_gb"`
		StorageMode string `json:"storage_mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	project, err := s.database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can change quota"}`, http.StatusForbidden)
		return
	}

	if req.StorageMode != "hosted" && req.StorageMode != "passthrough" {
		req.StorageMode = "hosted"
	}
	var quota *int64
	if req.QuotaGB > 0 {
		q := req.QuotaGB * 1073741824
		quota = &q
	}

	if err := s.database.UpdateProjectQuota(req.ProjectID, quota, req.StorageMode); err != nil {
		http.Error(w, `{"error":"failed to update quota"}`, http.StatusInternalServerError)
		return
	}

	projectDir := projectDirFor(project, s.config.Storage.RootPath)
	used, _ := projectUsedBytes(projectDir)
	project.QuotaBytes = quota
	project.StorageMode = req.StorageMode
	project.UsedBytes = used

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "cuota actualizada",
		"project": project,
	})
}

// browseDirEntry is one suggested directory for the folder browser UI
// and the 22.11-01 picker datalist (?current= branch).
type browseDirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// browseSuggestionsCap bounds one picker keystroke flight (22.11-01 D-09,
// T-22.11-01 fan-out mitigation alongside the 180ms debounce +
// AbortController on the client).
const browseSuggestionsCap = 50

// handleBrowse lists subdirectories at the given path for the folder browser UI.
func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// 22.11-01 (D-09/D-10): the Syncthing-style picker field drives this
	// branch with ?current=<keystroke text>. Same gateMW route, no new
	// route. The legacy ?path= branch below is untouched for the
	// BrowseModal used by the relocation flows.
	if _, ok := r.URL.Query()["current"]; ok {
		s.handleBrowseCurrent(w, r.URL.Query().Get("current"))
		return
	}
	rawPath := r.URL.Query().Get("path")

	// Windows: list available drives when no path or at root
	if runtime.GOOS == "windows" && rawPath == "" {
		entries := []browseDirEntry{}
		for letter := 'A'; letter <= 'Z'; letter++ {
			drive := fmt.Sprintf("%c:\\", letter)
			if _, err := os.Stat(drive); err == nil {
				entries = append(entries, browseDirEntry{
					Name: fmt.Sprintf("Unidad %c:", letter),
					Path: drive,
				})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"path":        "",
			"parent":      "",
			"directories": entries,
		})
		return
	}

	absPath, err := filepath.Abs(rawPath)
	if err != nil {
		http.Error(w, `{"error":"invalid path"}`, http.StatusBadRequest)
		return
	}

	parent := filepath.Dir(absPath)
	if parent == absPath {
		parent = ""
	}

	entries := []browseDirEntry{}
	dirFile, err := os.Open(absPath)
	if err == nil {
		defer dirFile.Close()
		if infos, err := dirFile.ReadDir(-1); err == nil {
			for _, info := range infos {
				if !info.IsDir() {
					continue
				}
				name := info.Name()
				if strings.HasPrefix(name, ".") {
					continue
				}
				entries = append(entries, browseDirEntry{
					Name: name,
					Path: filepath.Join(absPath, name),
				})
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"path":        absPath,
		"parent":      parent,
		"directories": entries,
	})
}

// browseVolumeRoot returns the explicit containment root for a browse value
// (22.11-01, T-22.11-01): the volume the value lives on — "C:\" on Windows,
// "/" elsewhere. Whole-disk, dirs-only policy: any local volume is
// listable, but nothing may resolve outside its own volume. Escapes fail
// closed with a 400-class JSON error (never a custom dot-dot regex, never
// file contents).
func browseVolumeRoot(abs string) string {
	if vol := filepath.VolumeName(abs); vol != "" {
		return vol + string(filepath.Separator)
	}
	return string(filepath.Separator)
}

// handleBrowseCurrent serves GET /api/browse?current=<text> for the
// 22.11-01 picker field (D-09/D-10): single-level directories only,
// dotfiles skipped, prefix match on the last typed segment, capped at
// browseSuggestionsCap, empty value listing drive roots on Windows, plus an
// exists boolean for the exact typed value (the live existe/no-existe mark).
// The typed value is contained with the in-package ResolvePath/OpenRoot
// pathguard service under the explicit whole-disk root policy.
func (s *Server) handleBrowseCurrent(w http.ResponseWriter, value string) {
	writeBrowse := func(listDir, parent string, entries []browseDirEntry, exists bool) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"path":        listDir,
			"parent":      parent,
			"directories": entries,
			"exists":      exists,
		})
	}

	// Empty value: drive roots on Windows; filesystem root elsewhere.
	if value == "" {
		if runtime.GOOS == "windows" {
			entries := []browseDirEntry{}
			for letter := 'A'; letter <= 'Z'; letter++ {
				drive := fmt.Sprintf("%c:\\", letter)
				if _, err := os.Stat(drive); err == nil {
					entries = append(entries, browseDirEntry{
						Name: fmt.Sprintf("Unidad %c:", letter),
						Path: drive,
					})
				}
			}
			writeBrowse("", "", entries, false)
			return
		}
		value = string(filepath.Separator)
	}

	absValue, err := filepath.Abs(value)
	if err != nil {
		http.Error(w, `{"error":"invalid path"}`, http.StatusBadRequest)
		return
	}

	// Containment: resolve under the value's own volume root. A ".."
	// escape or a symlink/junction pointing off-volume fails closed here.
	root := browseVolumeRoot(absValue)
	rel, err := filepath.Rel(root, absValue)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		http.Error(w, `{"error":"path escapes root"}`, http.StatusBadRequest)
		return
	}
	absTarget, _, err := ResolvePath(root, rel)
	if err != nil {
		http.Error(w, `{"error":"invalid path"}`, http.StatusBadRequest)
		return
	}
	// Open the volume root through the pathguard service (same
	// resolveAndOpenRoot shape as FilesHandler): the listing below only
	// runs against a contained, openable root.
	browseRoot, err := OpenRoot(root)
	if err != nil {
		http.Error(w, `{"error":"invalid path"}`, http.StatusBadRequest)
		return
	}
	defer browseRoot.Close()

	// Split the keystroke text into the directory to list plus the
	// last-segment prefix to match. A trailing separator means "list this
	// directory, no prefix".
	listDir := absTarget
	prefix := ""
	if !strings.HasSuffix(value, "/") && !strings.HasSuffix(value, `\`) {
		listDir = filepath.Dir(absTarget)
		prefix = filepath.Base(absTarget)
	}
	lowerPrefix := strings.ToLower(prefix)

	// exists answers the live valid/invalid mark: the exact typed value
	// must be a directory (a file path is not a valid project location).
	exists := false
	if fi, err := os.Stat(absTarget); err == nil && fi.IsDir() {
		exists = true
	}

	parent := filepath.Dir(listDir)
	if parent == listDir {
		parent = ""
	}

	entries := []browseDirEntry{}
	if infos, err := os.ReadDir(listDir); err == nil {
		for _, info := range infos {
			if !info.IsDir() {
				continue
			}
			name := info.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if lowerPrefix != "" && !strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
				continue
			}
			entries = append(entries, browseDirEntry{
				Name: name,
				Path: filepath.Join(listDir, name),
			})
			if len(entries) >= browseSuggestionsCap {
				break
			}
		}
	}

	writeBrowse(listDir, parent, entries, exists)
}

// validateHostedDeletePath is the disk entry point for the hosted-copy delete
// (D-19): every target is resolved under data_root and must stay there,
// fail-closed. It is entry point 20 of the pathguard matrix (INV-16).
func validateHostedDeletePath(dataRoot, targetRel string) error {
	if strings.TrimSpace(targetRel) == "" {
		return fmt.Errorf("empty hosted delete target")
	}
	_, _, err := ResolvePath(dataRoot, targetRel)
	return err
}

// hostedRel converts an absolute path into a data_root-relative target for
// pathguard. A path outside data_root yields a ".." relative path, which
// ResolvePath rejects — the fail-closed behaviour the delete needs.
func hostedRel(dataRoot, abs string) string {
	rel, err := filepath.Rel(dataRoot, abs)
	if err != nil {
		return filepath.Join("..", "invalid")
	}
	return rel
}

// hostedCopyRevoked reports whether the custodian has recorded the owner's
// revocation of this hosted copy. A revoked remote_projects row is the
// custodian's view of that decision (D-06); reading it decides no content.
// The error is returned separately so callers can fail closed when the
// revocation status could not be read at all (WR-03/T-23.18-12).
func hostedCopyRevoked(database *db.Database, projectID int64) (bool, error) {
	if database == nil {
		return false, fmt.Errorf("revoke check: no database")
	}
	if projectID <= 0 {
		return false, nil // a global row has no project to revoke
	}
	remotes, err := database.ListRemoteProjects()
	if err != nil {
		return false, err
	}
	for _, rp := range remotes {
		if rp.ProjectID == projectID && rp.RevokedAt != nil {
			return true, nil
		}
	}
	return false, nil
}

// skipRevokedProjectDelivery gates the inbox worker before it hands a parked
// row to a recipient. Hub commands (delete_hosted_copy, revoke_member) are
// exempt so the executor still runs, and the revoke notice itself is exempt
// so it stays parked for the recipient to pull (T-23.18-05: no push, no
// retry storm).
func skipRevokedProjectDelivery(database *db.Database, entry db.InboxEntry) bool {
	if entry.Kind == "delete_hosted_copy" || entry.Kind == "revoke_member" || entry.Kind == "hosted_copy_revoked" {
		return false
	}
	revoked, err := hostedCopyRevoked(database, entry.ProjectID)
	if err != nil {
		// WR-03: unreadable status is not evidence of a live grant. Skip as a
		// terminal result: no delivery to a possibly revoked recipient and no
		// retry storm from a persistent DB read failure.
		slog.Warn("revoke check: status unreadable, skipping delivery",
			"id", entry.ID, "project_id", entry.ProjectID, "kind", entry.Kind, "error", err)
		return true
	}
	return revoked
}

// revokedCopyRecipients returns the collaborator DIDs to notify when a hosted
// copy is deleted. It reads only the member list and the command's own origin:
// no credentials, paths or file content ever enter the notification (T-23.18-06).
func revokedCopyRecipients(database *db.Database, projectID, ownerID int64, ownerDID, origin string) []string {
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	add := func(did string) {
		did = strings.TrimSpace(did)
		key := strings.ToLower(did)
		if did == "" || key == "owner" || key == "hub" || seen[key] {
			return
		}
		if ownerID > 0 && did == fmt.Sprintf("owner:%d", ownerID) {
			return
		}
		if ownerDID != "" && strings.EqualFold(did, ownerDID) {
			return
		}
		seen[key] = true
		out = append(out, did)
	}
	if members, err := database.GetRemoteProjectMembers(projectID); err == nil {
		for _, m := range members {
			if strings.EqualFold(m.Status, "revoked") {
				continue
			}
			add(m.DID)
		}
	}
	add(origin)
	return out
}

// revokeNoticeParked reports whether this recipient already has a revoke
// notice for this project in the single parking queue. It makes the WR-04
// retry idempotent: a recipient parked by a partially successful run is not
// parked a second time when the worker retries the failed recipients.
func revokeNoticeParked(database *db.Database, projectID int64, did string) (bool, error) {
	fragment := `"project_id":` + strconv.FormatInt(projectID, 10)
	var count int
	if err := database.QueryRow(
		`SELECT COUNT(*) FROM parking WHERE kind = 'hosted_copy_revoked' AND origin = ? AND instr(payload, ?) > 0`,
		did, fragment,
	).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// notifyHostedCopyRevoked parks an additional signal for the collaborator in
// the same queue. The delete itself is unchanged; this row only lets the
// recipient see the revoke on wake (D-06). It is stored as a global DID-addressed
// row (project_id=0) so it reaches a collaborator that no longer pulls that
// project, and origin_local=0 keeps it parked until the recipient acks.
// It returns the number of recipients whose notice is parked (including ones
// parked by an earlier attempt) and the first error encountered (WR-04).
func notifyHostedCopyRevoked(database *db.Database, projectID, ownerID int64, ownerDID string, recipients []string) (int, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"project_id": projectID,
		"owner_did":  ownerDID,
		"reason":     "hosted_copy_revoked",
	})
	if err != nil {
		slog.Warn("hosted revoke: could not build notification payload", "project_id", projectID, "error", err)
		return 0, err
	}
	expires := database.ParkingExpiry().Format(time.RFC3339)
	parked := 0
	var firstErr error
	noteErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	for _, did := range recipients {
		already, err := revokeNoticeParked(database, projectID, did)
		if err != nil {
			slog.Warn("hosted revoke: could not check existing notice", "project_id", projectID, "dest_did", did, "error", err)
			noteErr(err)
			continue
		}
		if already {
			parked++
			slog.Info("hosted revoke: notice already parked for recipient pull", "project_id", projectID, "dest_did", did)
			continue
		}
		if _, err := database.EnqueueInboxReceived(0, did, "hosted_copy_revoked", string(payload), expires); err != nil {
			slog.Warn("hosted revoke: could not park notification", "project_id", projectID, "dest_did", did, "error", err)
			noteErr(err)
			continue
		}
		parked++
		slog.Info("hosted revoke: notification parked for recipient pull", "project_id", projectID, "dest_did", did)
	}
	return parked, firstErr
}

// drainHostedDelete executes a delete_hosted_copy command that arrived through
// the parking queue. The command is emitted by the project owner and carried by
// the hub (D-09/D-19). The hub: (1) cancels in-flight changes of the project,
// (2) purges the DB rows and files under data_root, and (3) clears the project's
// staging. Every disk path is validated with pathguard and the damage radius is
// exactly one project (INV-16); no absolute path is ever returned to the UI.
// It also parks a hosted_copy_revoked notice for each collaborator (D-06): an
// additional signal, never a second deletion.
func drainHostedDelete(database *db.Database, entry db.InboxEntry) bool {
	var p struct {
		ProjectID       int64  `json:"project_id"`
		OwnerID         int64  `json:"owner_id"`
		OwnerDID        string `json:"owner_did"`
		GlobalProjectID string `json:"global_project_id"`
	}
	if err := json.Unmarshal([]byte(entry.Payload), &p); err != nil {
		slog.Warn("hosted delete: bad payload", "id", entry.ID, "error", err)
		return false
	}
	// WR-03: only an owner-issued command addressed to the hub may run this
	// destructive executor. Empty fields are tolerated for legacy/queued rows,
	// but a present value that contradicts the contract fails closed.
	if dest := strings.TrimSpace(entry.DestDID); dest != "" && !strings.EqualFold(dest, "hub") {
		slog.Warn("hosted delete: wrong destination", "id", entry.ID, "dest_did", dest)
		return false
	}
	if actor := strings.TrimSpace(entry.Actor); actor != "" && !strings.EqualFold(actor, "owner") {
		slog.Warn("hosted delete: wrong actor", "id", entry.ID, "actor", actor)
		return false
	}
	projectID := p.ProjectID
	if projectID <= 0 {
		projectID = entry.ProjectID
	}
	if projectID <= 0 {
		slog.Warn("hosted delete: missing project id", "id", entry.ID)
		return false
	}
	project, err := database.GetProjectByID(projectID)
	if err != nil || project == nil {
		slog.Warn("hosted delete: project not found", "id", entry.ID, "project_id", projectID, "error", err)
		return false
	}
	// WR-03: the payload's owner_id must match the project's real owner. A
	// forged, replayed or stale command must never purge another project's
	// parking rows, DB rows or files. Missing (0) is a mismatch — fail closed.
	if p.OwnerID <= 0 || p.OwnerID != project.OwnerID {
		slog.Warn("hosted delete: owner mismatch", "id", entry.ID, "payload_owner", p.OwnerID, "project_owner", project.OwnerID)
		return false
	}

	// SC3: a command carrying a global project identity purges ONLY the
	// remote row that gid names (plus the rp.ProjectID == projectID fence).
	// Resolution runs BEFORE any parking cancellation, so a gid that names
	// no live row refuses having purged and cancelled nothing — it never
	// falls back to the arbitrary same-int row. An empty gid (legacy
	// queued/emitted commands) keeps today's path byte-for-byte below.
	gid := strings.TrimSpace(p.GlobalProjectID)
	var gidRP *db.RemoteProject
	if gid != "" {
		rp, rerr := database.GetRemoteProjectByGlobalID(gid)
		if rerr != nil || rp == nil || rp.RevokedAt != nil || rp.ProjectID != projectID {
			slog.Warn("hosted delete: global id fence mismatch, refusing", "id", entry.ID, "project_id", projectID, "global_project_id", gid, "error", rerr)
			return false
		}
		gidRP = rp
	}

	dataRoot, err := ResolveDataRoot("", database, "")
	if err != nil || strings.TrimSpace(dataRoot) == "" {
		dataRoot = "./data"
	}
	_, storageRoot, _, tempDir := resolveDataPaths(dataRoot)

	// 23.18 (D-06): collect the recipients before the parked rows are dropped,
	// then park one revoke notice for each of them after the delete runs.
	recipients := revokedCopyRecipients(database, projectID, p.OwnerID, p.OwnerDID, entry.MemberDID)

	// 1. Cancel and "return to sender": the parked rows are dropped, but the
	//    sender's workspace copy survives (INV-07), so they can re-enqueue.
	//    This step is idempotent and stays outside the retry guard.
	if _, err := database.CancelProjectParking(projectID); err != nil {
		slog.Warn("hosted delete: cancel in-flight changes failed", "id", entry.ID, "error", err)
		return false
	}

	// 2. Purge the hosted remote project: DB rows and its files. A target that
	//    fails pathguard only loses its rows — no disk outside data_root is
	//    touched (fail-closed, single-project radius).
	//    WR-04: a missing remote row means an earlier attempt already purged
	//    this project. A retry after a failed notice must finish the notice
	//    without repeating os.RemoveAll or the purge.
	// SC3: with gid the purge target is the gid-resolved row above; without
	// gid the legacy int lookup picks the row exactly as before.
	purgeRow := gidRP
	if purgeRow == nil {
		if rp, rerr := database.GetRemoteProjectByProjectID(projectID); rerr == nil && rp != nil {
			purgeRow = rp
		}
	}
	if rp := purgeRow; rp != nil {
		localPath := strings.TrimSpace(rp.LocalPath)
		if localPath == "" {
			localPath = projectDirFor(project, storageRoot)
		}
		if vperr := validateHostedDeletePath(dataRoot, hostedRel(dataRoot, localPath)); vperr != nil {
			slog.Warn("hosted delete: refusing unsafe folder, purging rows only",
				"id", entry.ID, "project_id", projectID, "reason", vperr.Error())
		} else if rmerr := os.RemoveAll(localPath); rmerr != nil {
			slog.Warn("hosted delete: could not remove project files", "id", entry.ID, "error", rmerr)
		}
		if _, perr := database.PurgeRemoteProject(rp); perr != nil {
			slog.Warn("hosted delete: purge DB rows failed", "id", entry.ID, "error", perr)
			return false
		}

		// 3. Clear this project's staging under data_root/temp.
		stagingAbs := filepath.Join(tempDir, "espejosync-staging", strconv.FormatInt(projectID, 10))
		if vperr := validateHostedDeletePath(dataRoot, hostedRel(dataRoot, stagingAbs)); vperr != nil {
			slog.Warn("hosted delete: refusing unsafe staging path", "id", entry.ID, "reason", vperr.Error())
		} else if rmerr := os.RemoveAll(stagingAbs); rmerr != nil {
			slog.Warn("hosted delete: could not remove staging", "id", entry.ID, "error", rmerr)
		}
	} else {
		slog.Info("hosted delete: hosted row already purged, skipping destructive steps on retry",
			"id", entry.ID, "project_id", projectID)
	}

	// 4. Notify the collaborators on wake. The delete above is unchanged; this
	//    is only an additional row in the same parking queue (D-06). A short
	//    count or any enqueue error returns false so InboxWorker reschedules
	//    with the existing parkingBackoff instead of losing the signal.
	parked, nerr := notifyHostedCopyRevoked(database, projectID, p.OwnerID, p.OwnerDID, recipients)
	if nerr != nil || parked < len(recipients) {
		slog.Warn("hosted delete: revoke notice not parked for every recipient, worker will retry",
			"id", entry.ID, "project_id", projectID, "parked", parked, "recipients", len(recipients), "error", nerr)
		return false
	}

	slog.Info("hosted delete: executed", "id", entry.ID, "project_id", projectID)
	return true
}

// drainRevokeMember executes a revoke_member command that arrived through
// the parking queue (qt5 Task 3a, delete_hosted_copy precedent). The command
// is emitted by the project owner and carried by the hub; the custodian
// executes it only when the command origin is the project's bound owner DID
// (fail closed otherwise) and it NEVER decides content or membership — it
// marks (gid, member_did) revoked, which is the owner's already-taken
// decision (INV-01/02). When no member row exists yet it persists a revoked
// tombstone through the existing member upsert primitive, so a later first
// push cannot auto-register over it. Idempotent: re-draining leaves the row
// or tombstone revoked.
func drainRevokeMember(database *db.Database, entry db.InboxEntry) bool {
	var p struct {
		GlobalProjectID string `json:"global_project_id"`
		ProjectID       int64  `json:"project_id"`
		MemberDID       string `json:"member_did"`
		OwnerDID        string `json:"owner_did"`
	}
	if err := json.Unmarshal([]byte(entry.Payload), &p); err != nil {
		slog.Warn("revoke member: bad payload", "id", entry.ID, "error", err)
		return false
	}
	// Owner->hub contract (WR-03 mirror): a present dest/actor that
	// contradicts the contract fails closed.
	if dest := strings.TrimSpace(entry.DestDID); dest != "" && !strings.EqualFold(dest, "hub") {
		slog.Warn("revoke member: wrong destination", "id", entry.ID, "dest_did", dest)
		return false
	}
	if actor := strings.TrimSpace(entry.Actor); actor != "" && !strings.EqualFold(actor, "owner") {
		slog.Warn("revoke member: wrong actor", "id", entry.ID, "actor", actor)
		return false
	}
	memberDID := normalizeInviteDID(strings.TrimSpace(p.MemberDID))
	if memberDID == "" || !db.IsDIDShape(memberDID) {
		slog.Warn("revoke member: missing or invalid member_did", "id", entry.ID)
		return false
	}

	// Resolve the custodian-local project by stable global identity first;
	// the payload/entry local id is only a fallback.
	candidateID := p.ProjectID
	if candidateID <= 0 {
		candidateID = entry.ProjectID
	}
	gid := strings.TrimSpace(p.GlobalProjectID)
	if gid == "" && candidateID > 0 {
		gid = globalProjectIDFor(database, candidateID)
	}
	projectID := int64(0)
	if gid != "" {
		if rp, rerr := database.GetRemoteProjectByGlobalID(gid); rerr == nil && rp != nil && rp.ProjectID > 0 {
			projectID = rp.ProjectID
		} else {
			var localID int64
			if lerr := database.QueryRow(`SELECT id FROM projects WHERE global_id = ?`, gid).Scan(&localID); lerr == nil && localID > 0 {
				projectID = localID
			}
		}
	}
	if projectID <= 0 {
		projectID = candidateID
	}
	if projectID <= 0 {
		slog.Warn("revoke member: cannot resolve custodian project", "id", entry.ID, "global_project_id", gid)
		return false
	}

	// Owner-origin fence: the command must originate from the DID bound as
	// this project's owner (global binding preferred, local-key fallback,
	// same overlay as isPullProjectOwner). Missing on either side fails
	// closed — a forged or stale order never fences a member.
	boundOwnerDID := ""
	if gid != "" {
		if v, verr := database.GetHostedProjectOwnerDIDGlobal(gid); verr == nil && strings.TrimSpace(v) != "" {
			boundOwnerDID = v
		}
	}
	if strings.TrimSpace(boundOwnerDID) == "" {
		if v, verr := database.GetHostedProjectOwnerDID(projectID); verr == nil {
			boundOwnerDID = v
		}
	}
	originOwnerDID := strings.TrimSpace(p.OwnerDID)
	if originOwnerDID == "" {
		originOwnerDID = strings.TrimSpace(entry.OriginDID)
	}
	if strings.TrimSpace(boundOwnerDID) == "" || strings.TrimSpace(originOwnerDID) == "" ||
		!strings.EqualFold(normalizeInviteDID(originOwnerDID), normalizeInviteDID(boundOwnerDID)) {
		slog.Warn("revoke member: owner origin mismatch", "id", entry.ID, "project_id", projectID, "global_project_id", gid)
		return false
	}

	// Mark revoked, or persist a tombstone when the DID has no row yet.
	if m, merr := database.GetRemoteProjectMember(projectID, memberDID); merr == nil && m != nil {
		if strings.EqualFold(strings.TrimSpace(m.Role), "owner") {
			slog.Warn("revoke member: refusing to revoke the project owner row", "id", entry.ID, "project_id", projectID)
			return false
		}
		if strings.EqualFold(strings.TrimSpace(m.Status), "revoked") {
			slog.Info("revoke member: already revoked", "id", entry.ID, "project_id", projectID, "member_did", memberDID)
			return true
		}
		matched, rerr := database.RevokeRemoteProjectMember(projectID, memberDID)
		if rerr != nil || !matched {
			// Normalized-DID lookup matched above; fall back to the direct
			// status update so a stored DID variant cannot slip the fence.
			if uerr := database.UpdateRemoteProjectMemberStatus(projectID, m.DID, "revoked"); uerr != nil {
				slog.Warn("revoke member: failed to mark revoked", "id", entry.ID, "project_id", projectID, "error", uerr)
				return false
			}
		}
		slog.Info("revoke member: executed", "id", entry.ID, "project_id", projectID, "member_did", memberDID)
		return true
	}
	if err := database.AddRemoteProjectMember(projectID, nil, memberDID, "collaborator", "revoked"); err != nil {
		slog.Warn("revoke member: failed to persist tombstone", "id", entry.ID, "project_id", projectID, "error", err)
		return false
	}
	slog.Info("revoke member: tombstone persisted", "id", entry.ID, "project_id", projectID, "member_did", memberDID)
	return true
}
