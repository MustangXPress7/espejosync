package server

import (
	"context"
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

func (s *Server) handleRemoteProjectPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	pushNote := strings.TrimSpace(body.Note)
	rp, err := s.database.GetRemoteProjectByID(id)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	defer clearTransferKeyed(int64(rp.ID), strconv.FormatInt(int64(rp.ID), 10))
	// Transfer trace (R22-02): the start marker is written before the client
	// runs, so a transfer that hangs or dies is distinguishable from one that
	// never started. Attributed to the principal that triggered it.
	userID := GetUserID(r)
	s.database.LogActivity(userID, "sync_push_started", rp.ProjectName,
		fmt.Sprintf("Envío de cambios iniciado (%s)", rp.ProjectName))
	// Compute real bytes to be pushed for detailed transfer reporting.
	// This mirrors the delta PushChanges will compute internally so the
	// report reflects actual bytes at the real wire boundary.
	base, _ := sync.LoadManifest(rp.OutgoingManifest)
	localManifest, lerr := sync.ComputeManifestCached(rp.LocalPath, base)
	var pushBytes int64
	if lerr == nil {
		for _, op := range sync.ComputeDelta(localManifest, base) {
			if op.Type == "upload" || op.Type == "move" {
				if meta, ok := localManifest[op.Path]; ok {
					pushBytes += meta.Size
				}
			}
		}
	}
	count, err := s.syncClient.PushChangesWithNote(rp, pushNote)
	transportUsed := "direct"
	if err != nil {
		// A cancellation the user triggered is not a transfer failure.
		if !errors.Is(err, context.Canceled) {
			s.database.LogActivity(userID, "sync_push_failed", rp.ProjectName,
				fmt.Sprintf("Envío de cambios fallido: %v", err))
		}
		// clientFor already falls back to the tunnel inside the dial when the
		// LAN/DID route is dead. Do not dial it a second time and do not log a
		// spurious error when the LAN path healed: only a non-dial failure
		// without an attempted tunnel justifies the explicit retry here.
		if errors.Is(err, errTunnelExhausted) {
			slog.Info("remote-push: tunnel fallback already tried; LAN unavailable",
				"rp_id", id, "error", err, "transport", transportUsed)
		} else if !errors.Is(err, context.Canceled) && rp.TailcatAddr != "" && isDialFailure(err) {
			slog.Info("remote-push: direct dial failed, retrying via Tailcat tunnel", "rp_id", id, "tailcat_addr", rp.TailcatAddr)
			count, err = s.syncClient.PushChangesWithTunnelWithNote(rp, pushNote)
			transportUsed = "tailcat"
			if err == nil {
				slog.Info("remote-push: Tailcat fallback succeeded", "rp_id", id, "count", count)
			} else {
				slog.Error("remote-push: Tailcat fallback failed after direct dial", "rp_id", id, "error", err)
				// A cancellation the user triggered is not a transfer failure.
				if !errors.Is(err, context.Canceled) {
					s.database.LogActivity(userID, "sync_push_failed", rp.ProjectName,
						fmt.Sprintf("Envío de cambios fallido (Tailcat): %v", err))
				}
			}
		} else {
			slog.Error("remote-push failed", "rp_id", id, "error", err, "transport", transportUsed)
		}

		// 23.6 R2d: si el owner está offline, encolar en inbox para reintento
		// persistente en vez de devolver 502. El inbox worker drenará cuando
		// el owner reconecte.
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Info("remote-push: owner unreachable, enqueuing in inbox for retry", "rp_id", id, "transport_tried", transportUsed)
			// Compute the actual delta locally to store in the inbox payload
			var changes []map[string]interface{}
			if rp.LocalPath != "" && rp.OutgoingManifest != "" {
				base, _ := sync.LoadManifest(rp.OutgoingManifest)
				localManifest, dErr := sync.ComputeManifestCached(rp.LocalPath, base)
				if dErr == nil {
					ops := sync.ComputeDelta(localManifest, base)
					if len(ops) > 0 {
						changes = make([]map[string]interface{}, len(ops))
						for i, op := range ops {
							changes[i] = map[string]interface{}{
								"type":        op.Type,
								"path":        op.Path,
								"target_path": op.TargetPath,
								"size":        op.Size,
							}
						}
					} else {
						slog.Warn("remote-push: delta computation yielded zero ops", "rp_id", id)
					}
				} else {
					slog.Warn("remote-push: delta computation failed", "rp_id", id, "error", dErr)
				}
			} else {
				slog.Warn("remote-push: cannot compute delta (missing LocalPath or OutgoingManifest)", "rp_id", id)
			}
			if len(changes) == 0 {
				// 23.14: si no hay cambios computables, no es un error fatal.
				// Informar al frontend que no hay nada que encolar, pero sin
				// mostrar error. El parking ya tiene la entrada si existía.
				slog.Warn("remote-push: no changes to enqueue", "rp_id", id)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"message": "No hay cambios locales que enviar — ya todo está sincronizado con el propietario",
					"count":   0,
					"status":  "queued",
				})
				return
			}
			// Encolar en inbox como change_delta para reintento posterior
			expires := s.database.ParkingExpiry().Format(time.RFC3339)
			callerDID := GetUsername(r)
			payload := map[string]interface{}{
				"project_id":  rp.ProjectID,
				"member_did":  callerDID,
				"changes":     changes,
				"from_member": callerDID,
			}
			payloadJSON, _ := json.Marshal(payload)
			if _, qerr := s.database.EnqueueInbox(rp.ProjectID, callerDID, "change_delta", string(payloadJSON), expires); qerr != nil {
				slog.Warn("remote-push: failed to enqueue in inbox", "rp_id", id, "error", qerr)
			} else {
				slog.Info("remote-push: enqueued in inbox for retry", "rp_id", id, "changes_count", len(changes), "transport_tried", transportUsed)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"message": "Cambios encolados en el servidor para entrega cuando el propietario se conecte",
					"count":   len(changes),
					"status":  "queued",
				})
				return
			}
		}
		if err != nil {
			http.Error(w, `{"error":`+strconv.Quote(err.Error())+`}`, http.StatusBadGateway)
			return
		}
	}
	// 24.15-05 (G-24.15-3b): durable emitter-side success row. Reaching here
	// means PushChanges (or the Tailcat fallback) succeeded — the queued-202
	// owner-offline path returned above and must NOT log success: enqueued
	// is not completed. Vocabulary the panel already recognizes as push
	// success (phaseNames in transfer-panel.js).
	s.database.LogActivity(userID, "sync_push_completed", rp.ProjectName,
		fmt.Sprintf("Envío de cambios completado (%s)", rp.ProjectName))
	// Report transfer at the real byte boundary after a successful push.
	// Only real bytes are reported: pushBytes > 0 means actual bytes crossed
	// the wire. real_ack=false because canonical apply happens on the owner
	// side when the change is accepted (not at push time).
	if err == nil && pushBytes > 0 {
		instanceID, _ := s.database.GetOrCreateInstanceID()
		ReportTransferDetailed(
			int64(rp.ID), "push", transportUsed, pushBytes, pushBytes,
			"remote_projects", "push", rp.ProjectName, "", "", rp.ServerURL,
			strconv.FormatInt(int64(rp.ID), 10), "transfer", instanceID,
			false, false, false,
		)
	}
	msg := fmt.Sprintf("%d cambio(s) enviados para revisión (%s)", count, transportUsed)
	if count == 0 {
		msg = "No hay cambios locales que enviar — ya todo está sincronizado con el propietario"
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": msg,
		"count":   count,
	})
}

func (s *Server) handleRemoteProjectPull(w http.ResponseWriter, r *http.Request) {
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
	// 23.19-fix: an explicit "Recibir cambios" / "Forzar sincronización" must
	// not be short-circuited by a stale cached manifest (ETag 304). Clearing
	// it in memory makes ComputeDelta emit the whole tree again, which is the
	// recovery path for a custodian whose folder was left empty by a failed
	// initial pull. No new endpoint or parameter surface in the UI.
	if r.URL.Query().Get("force") == "1" && rp.LastManifest != "" {
		slog.Info("remote-pull: forcing a full pull, ignoring cached manifest", "rp_id", id)
		rp.LastManifest = ""
	}
	defer clearTransferKeyed(int64(rp.ID), strconv.FormatInt(int64(rp.ID), 10))
	// Transfer trace (R22-02): start marker before the client runs, failed
	// marker on the error return. Attributed to the triggering principal.
	userID := GetUserID(r)
	s.database.LogActivity(userID, "sync_pull_started", rp.ProjectName,
		fmt.Sprintf("Descarga de cambios iniciada (%s)", rp.ProjectName))
	// Snapshot the collaborator's previous record of the owner's tree before
	// PullChanges overwrites OutgoingManifest with the post-pull local state.
	// It is the baseline against which we measure what this pull actually
	// delivered (upload/move bytes), mirroring sync.go handlePull.
	prePullOutgoing := rp.OutgoingManifest
	count, err := s.syncClient.PullChanges(rp, userID)
	if err != nil {
		// A cancellation the user triggered is not a transfer failure.
		if !errors.Is(err, context.Canceled) {
			s.database.LogActivity(userID, "sync_pull_failed", rp.ProjectName,
				fmt.Sprintf("Descarga de cambios fallida: %v", err))
		}
		slog.Error("remote-pull failed", "rp_id", id, "error", err)
		http.Error(w, `{"error":`+strconv.Quote(err.Error())+`}`, http.StatusBadGateway)
		return
	}
	// Report transfer at the real byte boundary after a successful pull.
	// Byte total derived from manifest file sizes for upload/move ops (real
	// bytes served), not the op count. Only report when pullBytes > 0.
	// real_ack=false: pull serves content; canonical apply happens client-side.
	if err == nil && count > 0 {
		var pullBytes int64
		base, _ := sync.LoadManifest(prePullOutgoing)
		localManifest, lerr := sync.ComputeManifestCached(rp.LocalPath, base)
		if lerr == nil {
			for _, op := range sync.ComputeDelta(localManifest, base) {
				if op.Type == "upload" || op.Type == "move" {
					if meta, ok := localManifest[op.Path]; ok {
						pullBytes += meta.Size
					}
				}
			}
		}
		if pullBytes > 0 {
			instanceID, _ := s.database.GetOrCreateInstanceID()
			ReportTransferDetailed(
				int64(rp.ID), "pull", "http", pullBytes, pullBytes,
				"remote_projects", "pull", rp.ProjectName, "", "", rp.ServerURL,
				strconv.FormatInt(int64(rp.ID), 10), "transfer", instanceID,
				false, false, false,
			)
		}
	}
	collabChanges := s.syncClient.lastCollaboratorChanges
	// 23.19-fix (owner bug 3): a custodian with an EMPTY tree has nothing to
	// deliver. Saying "Proyecto actualizado" here was a dishonest success
	// toast (INV-12) and hid the real cause of "el colaborador no baja nada".
	message := "Proyecto actualizado desde el propietario"
	if count == 0 {
		dir := projectDirFor(&db.Project{StoragePath: rp.LocalPath, Name: rp.ProjectName}, s.config.Storage.RootPath)
		if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
			message = "El custodio todavía no tiene archivos del proyecto. El propietario debe estar disponible para entregarlos."
			slog.Warn("remote-pull: custodian tree is empty", "rp_id", id, "dir", dir)
			_ = s.database.LogActivity(userID, "sync_pull_empty_custodian", rp.ProjectName,
				"El custodio no tiene archivos que entregar; el propietario no ha enviado los datos.")
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":              message,
		"count":                count,
		"collaborator_changes": collabChanges,
	})
}

// localFileFingerprintAt computes the owner fingerprint for a file under
// projectDir. Returns empty hash and 0 mtime if the file doesn't exist.
// Package-level so both conflict surfaces (incoming changes and the owner's
// pending review) compare against the same fingerprint definition.
func localFileFingerprintAt(projectDir, rel string) (hash string, mtime int64, size int64) {
	fullPath := filepath.Join(projectDir, filepath.FromSlash(rel))
	info, err := os.Stat(fullPath)
	if err != nil {
		return "", 0, 0 // file doesn't exist
	}
	size = info.Size()
	mtime = info.ModTime().Unix()
	hash, _ = sync.HashFile(fullPath)
	return hash, mtime, size
}

// localFileFingerprint computes the owner fingerprint for a local file.
// Returns empty hash and 0 mtime if file doesn't exist.
func (s *Server) localFileFingerprint(projectDir, rel string) (hash string, mtime int64, size int64) {
	return localFileFingerprintAt(projectDir, rel)
}

// hasConflict checks if an incoming change conflicts with the local file.
// Returns true if the local file exists and differs in fingerprint.
func (s *Server) hasConflict(projectDir string, change *db.IncomingChange) bool {
	hash, mtime, size := s.localFileFingerprint(projectDir, change.Path)
	if hash == "" {
		return false // no local file = no conflict
	}
	category := sync.CategorizeExtension(change.Path, s.database.GetDefaultFingerprintCategory())
	switch category {
	case sync.CategoryProyecto:
		return hash != change.Hash
	default: // recurso
		return size != change.Size || mtime != change.MTime
	}
}

// handleRemoteProjectIncoming lists changes received from the owner that await
// local acceptance (any path that was not auto-syncable, or forced).
func (s *Server) handleRemoteProjectIncoming(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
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
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}
	projectDir := rp.LocalPath
	isProjectFile := func(remoteProjectID int64, path string) bool {
		marked, err := s.database.IsProjectFileMarked(remoteProjectID, path)
		return err == nil && marked
	}
	changes, err := s.database.ListIncomingChanges(id)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	// Add conflict status for each change
	changesWithConflict := make([]map[string]interface{}, len(changes))
	for i, c := range changes {
		cm := map[string]interface{}{
			"id":                c.ID,
			"remote_project_id": c.RemoteProjectID,
			"action":            c.Action,
			"path":              c.Path,
			"target_path":       c.TargetPath,
			"size":              c.Size,
			"mtime":             c.MTime,
			"hash":              c.Hash,
			"status":            c.Status,
			"received_at":       c.ReceivedAt,
			"conflict":          s.hasConflict(projectDir, &c),
			// 23.19-11: report the effective classification transported from
			// the owner, not a guess from the extension.
			"is_project_file": isProjectFile(id, c.Path),
		}
		changesWithConflict[i] = cm
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"project_name": rp.ProjectName,
		"changes":      changesWithConflict,
	})
}

// handleRemoteProjectIncomingDecide accepts or rejects one received change.
// For conflicts, conflict_resolution can be: overwrite | keep_both | cancel.
// - overwrite: accept and overwrite local file
// - keep_both: accept and keep local file in backup
// - cancel: reject the incoming change
func (s *Server) handleRemoteProjectIncomingDecide(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID                 int64  `json:"id"`
		Decision           string `json:"decision"`            // accept | reject
		ConflictResolution string `json:"conflict_resolution"` // overwrite | keep_both | cancel
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.Decision != "accept" && req.Decision != "reject" {
		http.Error(w, `{"error":"decision must be accept or reject"}`, http.StatusBadRequest)
		return
	}

	change, err := s.database.GetIncomingChange(req.ID)
	if err != nil {
		http.Error(w, `{"error":"incoming change not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(int64(change.RemoteProjectID))
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}

	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}

	projectDir := rp.LocalPath

	// Check for conflict
	hasConflict := s.hasConflict(projectDir, change)
	conflictResolution := req.ConflictResolution
	if conflictResolution == "" {
		if hasConflict {
			conflictResolution = "keep_both" // default for conflicts
		} else {
			conflictResolution = "overwrite" // default no conflict
		}
	} else if !validConflictResolution(conflictResolution) {
		// An unknown resolution used to fall through to AcceptIncomingChanges,
		// which backs the local file up only for overwrite/keep_both and then
		// applies the delta anyway — an unrecognised value silently overwrote
		// local bytes with no backup at all. Refuse it instead.
		http.Error(w, `{"error":"conflict_resolution debe ser overwrite, keep_both o cancel"}`, http.StatusBadRequest)
		return
	}

	var n int
	switch {
	case req.Decision == "accept" && conflictResolution == "cancel":
		// cancel means "reject the incoming change" (documented contract):
		// nothing is written to the local tree.
		n, err = s.syncClient.RejectIncomingChanges(rp, []int64{req.ID})
	case req.Decision == "accept":
		n, err = s.syncClient.AcceptIncomingChanges(rp, []int64{req.ID}, conflictResolution)
	default:
		n, err = s.syncClient.RejectIncomingChanges(rp, []int64{req.ID})
	}
	if err != nil {
		slog.Error("incoming decision failed", "rp_id", rp.ID, "change", req.ID, "error", err)
		http.Error(w, `{"error":`+strconv.Quote(err.Error())+`}`, http.StatusBadGateway)
		return
	}
	accepted := n > 0 && req.Decision == "accept" && conflictResolution != "cancel"
	// The status write must follow the decision that actually ran. It used to be
	// unconditional "accepted", so a rejected (or cancelled) change was recorded
	// in the activity log as accepted and its status overwritten to accepted.
	newStatus := "rejected"
	if accepted {
		newStatus = "accepted"
	}
	verb, activity := "incoming_rejected", fmt.Sprintf("Cambio rechazado: %s", change.Path)
	if accepted {
		verb, activity = "incoming_accepted", fmt.Sprintf("Cambio aceptado: %s (%s)", change.Path, conflictResolution)
	}
	if err := s.database.WithTx(func(tx *sql.Tx) error {
		if err := s.database.SetIncomingChangeStatus(req.ID, newStatus, tx); err != nil {
			return err
		}
		// Pass tx explicitly: LogActivity otherwise opens its own statement on
		// the shared connection while this write tx is live -> SQLITE_BUSY.
		return s.database.LogActivity(int64(rp.ID), verb, rp.ProjectName, activity, tx)
	}); err != nil {
		// INV-12: the change was applied but its durable status was not
		// recorded. A 2xx here would make the UI toast success while the next
		// repaint shows the row still pending (the SQLITE_BUSY symptom).
		slog.Error("failed to mark incoming change "+newStatus, "id", req.ID, "error", err)
		http.Error(w, `{"error":"el cambio se aplicó pero no se pudo registrar su estado; vuelve a intentarlo"}`, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": fmt.Sprintf("cambio %s (%s)", req.Decision, conflictResolution),
		"count":   n,
	})
}

// handleRemoteProjectIncomingDownload confirma que el archivo de un cambio
// entrante está realmente disponible en el árbol local del proyecto y devuelve
// { downloaded: true } como ack de descarga real (INV-12 / D-24.7-13). Fail
// closed: cualquier problema de ruta o archivo ausente devuelve error, nunca un
// falso positivo de descarga.
func (s *Server) handleRemoteProjectIncomingDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        int64 `json:"id"`
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	change, err := s.database.GetIncomingChange(req.ID)
	if err != nil {
		http.Error(w, `{"error":"incoming change not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(change.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}
	// pathguard: fail-closed — el archivo resuelto debe quedar bajo LocalPath.
	absTarget, _, err := ResolvePath(rp.LocalPath, change.Path)
	if err != nil {
		http.Error(w, `{"error":"invalid file path"}`, http.StatusBadRequest)
		return
	}
	if info, err := os.Stat(absTarget); err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"file not available in local tree"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"storage error"}`, http.StatusInternalServerError)
		return
	} else {
		// Real download ack: the file is confirmed available in the local tree.
		// real_ack=true because canonical-tree confirmation just happened.
		instanceID, _ := s.database.GetOrCreateInstanceID()
		ReportTransferDetailed(
			int64(rp.ID), "download", "http", info.Size(), info.Size(),
			"remote_projects", "download", rp.ProjectName, "", "", rp.ServerURL,
			strconv.FormatInt(int64(rp.ID), 10), "transfer", instanceID,
			false, false, true,
		)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"downloaded": true,
		"message":    "Descarga confirmada",
	})
}

// handleRemoteProjectIncomingDecideAll accepts or rejects every pending
// incoming change of one remote project in a single call — the first-sync and
// flood-cleanup convenience. Conflicts default to keep_both so no local
// content is ever dropped; non-conflicting changes are written through.
func (s *Server) handleRemoteProjectIncomingDecideAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RemoteProjectID    int64  `json:"remote_project_id"`
		Decision           string `json:"decision"`
		ConflictResolution string `json:"conflict_resolution"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.RemoteProjectID == 0 {
		http.Error(w, `{"error":"remote_project_id required"}`, http.StatusBadRequest)
		return
	}
	if req.Decision != "accept" && req.Decision != "reject" {
		http.Error(w, `{"error":"decision must be accept or reject"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(req.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}

	changes, err := s.database.ListIncomingChanges(req.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	// Only pending changes are decisionable (their content is already in the
	// inbox). Statuses like accepted/rejected are skipped by construction.
	var ids []int64
	for _, c := range changes {
		if c.Status == "pending" {
			ids = append(ids, c.ID)
		}
	}

	resolution := req.ConflictResolution
	if resolution == "" {
		resolution = "keep_both" // never drop local content on a bulk accept
	} else if !validConflictResolution(resolution) {
		http.Error(w, `{"error":"conflict_resolution debe ser overwrite, keep_both o cancel"}`, http.StatusBadRequest)
		return
	}
	// cancel is a per-change resolution; in a batch it can only mean "reject
	// them all", which is what decision=reject already does.
	accept := req.Decision == "accept" && resolution != "cancel"

	var n int
	if accept {
		n, err = s.syncClient.AcceptIncomingChanges(rp, ids, resolution)
	} else {
		n, err = s.syncClient.RejectIncomingChanges(rp, ids)
	}
	if err != nil {
		slog.Error("incoming decision-all failed", "rp_id", rp.ID, "decision", req.Decision, "error", err)
		http.Error(w, `{"error":`+strconv.Quote(err.Error())+`}`, http.StatusBadGateway)
		return
	}
	verb := "rechazados"
	activityVerb := "incoming_rejected_all"
	if accept {
		verb = "aceptados"
		activityVerb = "incoming_accepted_all"
	}
	s.database.LogActivity(int64(rp.ID), activityVerb, rp.ProjectName,
		fmt.Sprintf("%d cambio(s) %s en lote", n, verb))
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": fmt.Sprintf("%d cambio(s) %s", n, verb),
		"count":   n,
	})
}

func (s *Server) handleRemoteProjectIncomingDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	change, err := s.database.GetIncomingChange(id)
	if err != nil {
		http.Error(w, `{"error":"incoming change not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(int64(change.RemoteProjectID))
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured"}`, http.StatusBadRequest)
		return
	}

	category := sync.CategorizeExtension(change.Path, s.database.GetDefaultFingerprintCategory())
	diffMaxBytes := s.database.GetConflictDiffMaxBytes()
	if diffMaxBytes == 0 {
		diffMaxBytes = 1048576
	}

	localPath := filepath.Join(rp.LocalPath, filepath.FromSlash(change.Path))
	localInfo, localExists := struct {
		exists bool
		size   int64
		mtime  int64
		hash   string
	}{}, false

	if info, err := os.Stat(localPath); err == nil {
		localExists = true
		localInfo.size = info.Size()
		localInfo.mtime = info.ModTime().Unix()
		localInfo.hash, _ = sync.HashFile(localPath)
	}

	var diff interface{}
	if !localExists {
		diff = map[string]interface{}{
			"is_text": false,
			"diff": map[string]interface{}{
				"local":  map[string]interface{}{"exists": false},
				"remote": map[string]interface{}{"size": change.Size, "hash": change.Hash, "action": change.Action},
			},
		}
	} else if change.Size > diffMaxBytes {
		diff = map[string]interface{}{
			"is_text": false,
			"diff": map[string]interface{}{
				"local":  map[string]interface{}{"exists": true, "size": localInfo.size, "mtime": localInfo.mtime, "hash": localInfo.hash},
				"remote": map[string]interface{}{"size": change.Size, "hash": change.Hash, "action": change.Action},
			},
		}
	} else {
		inboxPath := filepath.Join(rp.LocalPath, ".espejosync", "inbox", filepath.FromSlash(change.Path))
		var incomingContent, localContent string
		if b, err := os.ReadFile(inboxPath); err == nil {
			incomingContent = string(b)
		}
		if b, err := os.ReadFile(localPath); err == nil {
			localContent = string(b)
		}

		diffLinesResp := sync.ComputeLineDiff(localContent, incomingContent)
		diff = map[string]interface{}{
			"is_text": true,
			"diff":    diffLinesResp,
		}
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"change_id": id,
		"path":      change.Path,
		"category":  category,
		"diff":      diff,
	})
}

// handleRemoteProjectRegisterBridge marks a remote project as this node's
// bridge mirror towards its owner, backed by the local project project_id
// (POST /api/remote-projects/bridge-register).
func (s *Server) handleRemoteProjectRegisterBridge(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        int64 `json:"id"`
		ProjectID int64 `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ID <= 0 || req.ProjectID <= 0 {
		http.Error(w, `{"error":"id and project_id are required"}`, http.StatusBadRequest)
		return
	}
	if _, err := s.database.GetRemoteProjectByID(req.ID); err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if _, err := s.database.GetProjectByID(req.ProjectID); err != nil {
		http.Error(w, `{"error":"local project not found"}`, http.StatusNotFound)
		return
	}
	instanceID, err := s.database.RegisterBridgeMirror(req.ID, req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"bridge registration failed"}`, http.StatusInternalServerError)
		return
	}
	slog.Info("bridge: mirror registered", "rp", req.ID, "local_project", req.ProjectID, "instance", instanceID)
	json.NewEncoder(w).Encode(map[string]string{"instance_id": instanceID})
}

// handleRemoteProjectBackups lists backups for a remote project.
func (s *Server) handleRemoteProjectBackups(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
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
	backups, err := s.database.ListLocalBackups(int64(rp.ID))
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	// SC3 (INV-07/08): a preserved rejected Copia persists as a
	// decision='cancel' local_backups row. It travels in workspace_copies
	// (the panel renders it with the resend action) and is EXCLUDED from
	// backups here so the same Copia is never rendered twice.
	safetyBackups := make([]db.LocalBackup, 0, len(backups))
	workspaceCopies := make([]db.LocalBackup, 0)
	for _, b := range backups {
		if b.Decision == "cancel" {
			workspaceCopies = append(workspaceCopies, b)
		} else {
			safetyBackups = append(safetyBackups, b)
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"project_id":       rp.ID,
		"project_name":     rp.ProjectName,
		"backups":          safetyBackups,
		"workspace_copies": workspaceCopies,
	})
}

// resolveStoredBackupPath resolves a stored local_backups.BackupPath under
// the project root. Normal producers store a relative path, but legacy
// keep_both rows can hold an ABSOLUTE path (the producer TrimPrefix on a
// backslash LocalPath failed on Windows, qt8). Absolute-under-root values
// are relativized and still resolved through ResolvePath; relative values
// keep the sc3 behaviour. Anything escaping the root (including Rel errors
// on other volumes) fails closed before any copy, serve or remove.
func resolveStoredBackupPath(projectDir, stored string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(stored))
	if filepath.IsAbs(clean) {
		rel, err := filepath.Rel(projectDir, clean)
		if err != nil {
			return "", fmt.Errorf("stored backup path outside project root: %w", err)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("stored backup path escapes project root")
		}
		abs, _, err := ResolvePath(projectDir, filepath.ToSlash(rel))
		return abs, err
	}
	abs, _, err := ResolvePath(projectDir, filepath.ToSlash(stored))
	return abs, err
}

// handleRestoreBackup restores a backup file to the local project.
func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        int64  `json:"id"`
		RestoreAs string `json:"restore_as"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	backup, err := s.database.GetLocalBackup(req.ID)
	if err != nil {
		http.Error(w, `{"error":"backup not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(backup.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	projectDir := rp.LocalPath
	if projectDir == "" {
		http.Error(w, `{"error":"no local folder configured"}`, http.StatusBadRequest)
		return
	}
	// SC3: pathguard fail-closed — both the stored backup path and the
	// restore target must resolve under the project root before any byte
	// is copied (a crafted OriginalPath/RestoreAs must not escape).
	restoreRel := backup.OriginalPath
	if req.RestoreAs != "" {
		restoreRel = req.RestoreAs
	}
	restorePath, _, err := ResolvePath(projectDir, filepath.ToSlash(restoreRel))
	if err != nil {
		http.Error(w, `{"error":"invalid file path"}`, http.StatusBadRequest)
		return
	}
	backupFilePath, err := resolveStoredBackupPath(projectDir, backup.BackupPath)
	if err != nil {
		http.Error(w, `{"error":"invalid file path"}`, http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(restorePath), 0o755); err != nil {
		http.Error(w, `{"error":"failed to create restore directory"}`, http.StatusInternalServerError)
		return
	}
	if err := CopyFile(backupFilePath, restorePath); err != nil {
		http.Error(w, `{"error":"failed to restore file: `+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	operatorID, _ := s.database.GetOperatorUserID()
	if operatorID == 0 {
		operatorID = 1
	}
	s.database.LogActivity(operatorID, "backup_restored", backup.OriginalPath, fmt.Sprintf("Restored backup %d", req.ID))
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "backup restored",
		"backup_id":    req.ID,
		"restore_path": backup.OriginalPath,
	})
}

// handleDownloadBackup downloads a backup file.
func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid backup id"}`, http.StatusBadRequest)
		return
	}
	backup, err := s.database.GetLocalBackup(id)
	if err != nil {
		http.Error(w, `{"error":"backup not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(backup.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	projectDir := rp.LocalPath
	if projectDir == "" {
		http.Error(w, `{"error":"no local folder configured"}`, http.StatusBadRequest)
		return
	}
	backupPath, err := resolveStoredBackupPath(projectDir, backup.BackupPath)
	if err != nil {
		http.Error(w, `{"error":"invalid file path"}`, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(backup.OriginalPath)))
	http.ServeFile(w, r, backupPath)
}

// handleDeleteBackup deletes a backup.
func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != "DELETE" && r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	backup, err := s.database.GetLocalBackup(req.ID)
	if err != nil {
		http.Error(w, `{"error":"backup not found"}`, http.StatusNotFound)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(backup.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	projectDir := rp.LocalPath
	if projectDir == "" {
		http.Error(w, `{"error":"no local folder configured"}`, http.StatusBadRequest)
		return
	}
	backupPath, err := resolveStoredBackupPath(projectDir, backup.BackupPath)
	if err != nil {
		http.Error(w, `{"error":"invalid file path"}`, http.StatusBadRequest)
		return
	}
	os.Remove(backupPath)
	if err := s.database.DeleteLocalBackup(req.ID); err != nil {
		http.Error(w, `{"error":"failed to delete backup record"}`, http.StatusInternalServerError)
		return
	}
	operatorID, _ := s.database.GetOperatorUserID()
	if operatorID == 0 {
		operatorID = 1
	}
	s.database.LogActivity(operatorID, "backup_deleted", backup.OriginalPath, fmt.Sprintf("Deleted backup %d", req.ID))
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":   "backup deleted",
		"backup_id": req.ID,
	})
}

// ensureJoinMembership records the two ends of an offline token join in the
// joiner's remote_project_members: the authority (from the signed token) and
// this node's collaborator DID. Before 23.19-fix only the owner row was ever
// written (by the LAN share path), so a token join left no collaborator DID
// for GetContactSharedProjects or the grant checks to resolve — the owner
// contact had no projects and the collaborator could not pull on its own.
// The token is the authority's grant (INV-10): no new approval happens here.
func ensureJoinMembership(s *Server, rp *db.RemoteProject, token string) {
	if s == nil || s.database == nil || rp == nil {
		return
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	// Single central grant validation (C-03/D-24.3-05): `iss`, `aud`, expiración
	// y alcance. No basta con `ProjectID`/`Issuer`; `aud` debe ser este nodo
	// (joiner) y el alcance debe ser este proyecto. Un token con `aud` ajeno no
	// otorga nada (INV-16).
	claims, err := ValidateJoinTokenGrant(token, proxyJoinerDID(s), rp.ProjectID)
	if err != nil || claims == nil {
		return
	}
	// Membership is keyed by project id (not the local remote-projects row
	// id) so it matches the sync membership gate on `remote_project_members`.
	memberProjectID := rp.ProjectID
	if memberProjectID == 0 {
		memberProjectID = claims.ProjectID
	}
	if ownerDID := strings.TrimSpace(claims.Issuer); ownerDID != "" {
		var contactID *int64
		if contact, cerr := s.database.GetContactByDID(0, ownerDID); cerr == nil && contact != nil {
			id := contact.ID
			contactID = &id
		}
		if err := s.database.AddRemoteProjectMember(memberProjectID, contactID, ownerDID, "owner", "approved"); err != nil {
			slog.Warn("remote-projects: failed to record owner membership", "rp_id", rp.ID, "error", err)
		}
	}
	if joinerDID := proxyJoinerDID(s); joinerDID != "" {
		if err := s.database.AddRemoteProjectMember(memberProjectID, nil, joinerDID, "collaborator", "approved"); err != nil {
			slog.Warn("remote-projects: failed to record collaborator membership", "rp_id", rp.ID, "error", err)
		}
	}
}

func (s *Server) handleRemoteProjects(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		// 22.6-B2: ?inspect=<id> previews exactly what a purge would remove so
		// the confirm dialog can show real numbers instead of a vague warning.
		if idStr := r.URL.Query().Get("inspect"); idStr != "" {
			id, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil {
				http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
				return
			}
			rp, err := s.database.GetRemoteProjectByID(id)
			if err != nil {
				http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
				return
			}
			rows, err := s.database.CountRemoteProjectResidue(rp)
			if err != nil {
				http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id":             rp.ID,
				"project_name":   rp.ProjectName,
				"local_path":     rp.LocalPath,
				"rows":           rows,
				"workspace_dirs": remoteWorkspaceDirs,
			})
			return
		}
		projects, err := s.database.ListRemoteProjects()
		if err != nil {
			http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
			return
		}
		// D-23-30: filtrado por rol en la ruta de datos de usuarios conectados.
		// El operador (y admins delegados) ven todos los remote_projects; el
		// propietario solo lee los suyos propios (remote_user == caller), read-only.
		caller := GetUserID(r)
		if !s.database.IsServerAdmin(caller) {
			callerUsername := GetUsername(r)
			filtered := make([]db.RemoteProject, 0, len(projects))
			for _, p := range projects {
				if p.Username == callerUsername {
					filtered = append(filtered, p)
				}
			}
			projects = filtered
		}
		// 23.19-fix (owner): expose whether the custodian actually holds a
		// copy, so the dashboard can warn about an empty hosted folder instead
		// of showing a healthy-looking card. Additive field on the same
		// endpoint — no new route or surface (INV-18).
		type remoteProjectView struct {
			db.RemoteProject
			HasFiles bool `json:"has_files"`
			// 24.15-06 (G-24.15-3c): additive boolean only — whether the
			// custodian independently confirmed hosting for this project.
			// True solely when both hosted credentials are persisted
			// owner-side, which only the custodian's join/accept callback
			// can write; the auto-created own-register tracking row can
			// never produce it. The credential values never serialize.
			HostedConfirmed bool `json:"hosted_confirmed"`
			// 24.15-09 (G-24.15-4C sub-cause): additive boolean — whether
			// this row is the owner's own-register tracking row. Backend
			// computed because the JS discriminator (empty local_path)
			// breaks on the same-node shape: handleAcceptShare writes the
			// accept folder (this node's OWN workspace) into local_path
			// (network_readiness.go UpdateRemoteProjectLocalPath), so the
			// row carries a non-empty local_path yet is still the owner's
			// tracking row. True when server_url is set, project is not
			// revoked, and either local_path is empty OR it equals the
			// local project's own storage_path (same node). A genuinely
			// joined collaborator row (local_path = another node's
			// workspace, never equal to the colliding local project's
			// storage_path) stays false. hosted_confirmed remains the
			// separate, stricter signal for the toggle.
			OwnRegister bool `json:"own_register"`
		}
		views := make([]remoteProjectView, 0, len(projects))
		for _, p := range projects {
			hasFiles := false
			if strings.TrimSpace(p.LocalPath) != "" {
				if entries, err := os.ReadDir(p.LocalPath); err == nil {
					for _, entry := range entries {
						if entry.Name() != ".espejosync" {
							hasFiles = true
							break
						}
					}
				}
			}
			hostedUser, _ := getHostedSyncUserSetting(s.database, &p)
			hostedPass, _ := getHostedSyncPassSetting(s.database, &p)
			hostedConfirmed := hostedUser != "" && hostedPass != ""
			ownRegister := false
			if strings.TrimSpace(p.ServerURL) != "" && p.ProjectID != 0 && p.RevokedAt == nil {
				if strings.TrimSpace(p.LocalPath) == "" {
					ownRegister = true
				} else if lp, err := s.database.GetProject(p.ProjectID); err == nil && lp != nil && lp.StoragePath != "" {
					ownRegister = strings.EqualFold(filepath.Clean(p.LocalPath), filepath.Clean(lp.StoragePath))
				}
			}
			views = append(views, remoteProjectView{RemoteProject: p, HasFiles: hasFiles, HostedConfirmed: hostedConfirmed, OwnRegister: ownRegister})
		}
		json.NewEncoder(w).Encode(views)
	case "POST":
		var req struct {
			ServerURL   string `json:"server_url"`
			ProjectID   int64  `json:"project_id"`
			ProjectName string `json:"project_name"`
			FolderPath  string `json:"folder_path"`
			Access      string `json:"access"`
			Username    string `json:"username"`
			Password    string `json:"password"`
			LocalPath   string `json:"local_path"`
			TailcatAddr string `json:"tailcat_addr,omitempty"`
			TailcatPort int    `json:"tailcat_port,omitempty"`
			// The authority-signed invite token is the read credential for a
			// hosted project while the authority is offline. Without storing
			// it, setReadAuth falls back to empty Basic Auth and the first
			// pull after an offline join 401s (INV-12).
			Token string `json:"token,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		// The same owner project can arrive under a different server URL over
		// time (joined over LAN first, later re-joined through the Tailcat
		// tunnel). Retarget the existing row in place — one remote project per
		// owner project, synced over whichever transport is current — instead
		// of leaving a dead LAN-URL duplicate that can never reach the owner.
		// Legacy tokens carry no signed identity: only pass the variadic
		// when one is present, or the empty-supplied fence would miss the
		// existing row and duplicate it under the new URL.
		var existing *db.RemoteProject
		var findErr error
		tokenGID := globalIDFromShareToken(req.Token)
		if tokenGID != "" {
			existing, findErr = s.database.FindRemoteProjectForReconnect(req.ProjectID, req.ProjectName, tokenGID)
			if findErr != nil || existing == nil {
				// Clean-state / legacy reconnect: the row was created before the
				// signed global id was known, so it has an empty global_project_id
				// and the GID-only lookup misses. Reuse that untagged row only when
				// there is no row already bound to this GID (the GID lookup above
				// already proved that) and the row itself carries no different GID.
				// This preserves the GID fence: a row bound to another global project
				// is never paired.
				legacy, lerr := s.database.FindRemoteProjectForReconnect(req.ProjectID, req.ProjectName)
				if lerr == nil && legacy != nil && strings.TrimSpace(legacy.GlobalProjectID) == "" {
					existing, findErr = legacy, nil
				}
			}
		} else {
			existing, findErr = s.database.FindRemoteProjectForReconnect(req.ProjectID, req.ProjectName)
		}
		var rp *db.RemoteProject
		var err error
		if findErr == nil && existing != nil {
			// 23.19-fix: an offline join returns the signed custodian triple but
			// NO credentials. Never overwrite stored sync credentials with the
			// empty strings from that response — doing so produced the
			// "owner rejected stored credentials" 401 loop seen in the logs.
			if strings.TrimSpace(req.Username) == "" && strings.TrimSpace(req.Password) == "" {
				req.Username = existing.Username
				req.Password = existing.Password
			}
			if err = s.database.UpdateRemoteProjectConnection(int64(existing.ID), req.ServerURL, req.ProjectName, req.FolderPath, req.Access, req.Username, req.Password, req.TailcatAddr, req.TailcatPort); err != nil {
				http.Error(w, `{"error":"failed to update remote project"}`, http.StatusInternalServerError)
				return
			}
			// F-05: same heal as the share-accept path above — fresh
			// credentials were just stored, so drop any stale 401
			// backoff/flag instead of pinning the row for up to 30m.
			if s.syncClient != nil {
				s.syncClient.ResetBridgeAuth(int64(existing.ID))
			}
			rp, err = s.database.GetRemoteProjectByID(int64(existing.ID))
			if err != nil {
				http.Error(w, `{"error":"failed to reload remote project"}`, http.StatusInternalServerError)
				return
			}
		} else {
			if err = s.database.AddRemoteProject(req.ServerURL, req.ProjectName, req.ProjectID, req.FolderPath, req.Access, req.Username, req.Password, req.TailcatAddr, req.TailcatPort); err != nil {
				http.Error(w, `{"error":"failed to save remote project"}`, http.StatusInternalServerError)
				return
			}
			rp, err = s.database.GetRemoteProject(req.ServerURL, req.ProjectID)
			if err != nil {
				http.Error(w, `{"error":"failed to reload remote project"}`, http.StatusInternalServerError)
				return
			}
		}
		// Store the self-verifying grant only when its signed project matches
		// the row being saved: ReadTokenAuth later scopes reads to the token's
		// project, so a mismatched token must never be attached to this row.
		// Single central grant validation (C-03/D-24.3-05): `iss`, `aud`,
		// expiración y alcance, no sólo `ProjectID`. Un token con `aud` ajeno
		// (dirigido a otro nodo) se rechaza; `aud` debe ser este joiner.
		if tok := strings.TrimSpace(req.Token); tok != "" {
			if claims, cerr := ValidateJoinTokenGrant(tok, proxyJoinerDID(s), req.ProjectID); cerr == nil && claims != nil {
				if serr := s.database.SetRemoteProjectInviteToken(int64(rp.ID), tok); serr != nil {
					slog.Warn("remote-projects: failed to store invite token", "error", serr)
				}
				// Bind the signed global project identity so future reconnects match
				// by GID and the row is not left as an untagged legacy row.
				if gid := globalIDFromShareToken(tok); gid != "" {
					if gerr := s.database.SetRemoteProjectGlobalID(int64(rp.ID), gid); gerr != nil {
						slog.Warn("remote-projects: failed to bind global project id", "error", gerr)
					}
				}
				// 23.19-fix: the signed grant also fills the membership rows,
				// so the owner contact lists this project and the collaborator
				// is visible to the custodian's grant checks.
				ensureJoinMembership(s, rp, tok)
			} else {
				slog.Warn("remote-projects: invite token rejected (bad signature, audience or project mismatch)",
					"project_id", req.ProjectID)
			}
		}

		if req.LocalPath != "" {
			// 22.11-05 (D-10): fail-closed re-check, never trust the
			// field. Join-time folders must already exist (the picker
			// guarantees it); nothing is auto-created here anymore.
			abs, errJSON, ok := checkSavePath(req.LocalPath, false)
			if !ok {
				http.Error(w, errJSON, http.StatusBadRequest)
				return
			}
			if err := s.database.UpdateRemoteProjectLocalPath(int64(rp.ID), abs); err != nil {
				http.Error(w, `{"error":"failed to save local folder"}`, http.StatusInternalServerError)
				return
			}
		}

		// 22.6-B1: the caller gets the id back so it can follow the first
		// transfer without re-listing remote projects and matching on
		// server_url+project_id (which silently missed whenever the URL had
		// been normalised differently, leaving the user to press "Actualizar").
		// Unconditional: a project that was just joined should start syncing
		// on its own, exactly like an accepted invite does.
		s.syncClient.RequestImmediatePull(int64(rp.ID))

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":           "remote project saved",
			"id":                rp.ID,
			"remote_project_id": rp.ID,
		})
	case "DELETE":
		idStr := r.URL.Query().Get("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
			return
		}
		// 22.6-B2: removing a remote project now removes everything that only
		// existed to serve it, not just the row. scope=everything additionally
		// moves the local folder aside (quarantine, not delete).
		rp, err := s.database.GetRemoteProjectByID(id)
		if err != nil {
			http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
			return
		}
		scope := PurgeScope(r.URL.Query().Get("scope"))
		if scope != PurgeScopeEverything {
			scope = PurgeScopeWorkspace
		}

		// Nothing in flight for this project: a pull landing after the purge
		// would recreate the rows and files we just removed.
		if !s.syncClient.beginPull(id) {
			writeJSONError(w, http.StatusConflict, "este proyecto se está descargando ahora mismo; espera a que termine y vuelve a quitarlo")
			return
		}
		defer s.syncClient.endPull(id)

		purge, err := s.purgeRemoteProject(rp, scope)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "no se pudo quitar el proyecto: "+err.Error())
			return
		}
		clearTransferKeyed(id, strconv.FormatInt(id, 10))
		slog.Info("remote-purge: remote project removed",
			"rp_id", id, "project", rp.ProjectName, "scope", scope,
			"rows", purge.Rows.Total(), "workspace", purge.WorkspaceRemoved,
			"quarantined_to", purge.QuarantinedTo)

		resp := map[string]interface{}{
			"message":           "remote project removed",
			"scope":             scope,
			"workspace_removed": purge.WorkspaceRemoved,
			"rows":              purge.Rows,
		}
		if purge.QuarantinedTo != "" {
			resp["quarantined_to"] = purge.QuarantinedTo
		}
		json.NewEncoder(w).Encode(resp)
	case "PUT":
		var req struct {
			ID        int64  `json:"id"`
			LocalPath string `json:"local_path"`
			// Relocate marks the D-11 rustic flow: the destination is
			// stored before the manual move (app closes right after),
			// so leaf existence is not required — containment still is.
			Relocate bool `json:"relocate"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if req.ID == 0 || req.LocalPath == "" {
			http.Error(w, `{"error":"id and local_path required"}`, http.StatusBadRequest)
			return
		}
		// 22.11-05 (D-10/D-11): fail-closed re-check, never trust the
		// field. No MkdirAll: relocation stores a destination the user
		// creates by hand after the close; plain saves require an
		// existing directory.
		abs, errJSON, ok := checkSavePath(req.LocalPath, req.Relocate)
		if !ok {
			http.Error(w, errJSON, http.StatusBadRequest)
			return
		}
		if err := s.database.UpdateRemoteProjectLocalPath(req.ID, abs); err != nil {
			http.Error(w, `{"error":"failed to update local folder"}`, http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "local folder updated"})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// handleRemoteProjectPendingChanges returns pending changes for a remote project.
// GET /api/remote-projects/{id}/pending-changes
func (s *Server) handleRemoteProjectPendingChanges(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	// Extract ID from path: /api/remote-projects/{id}/pending-changes
	path := strings.TrimPrefix(r.URL.Path, "/api/remote-projects/")
	idStr := strings.TrimSuffix(path, "/pending-changes")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(id)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	// Get pending changes for the project (the owner's project ID)
	changes, err := s.database.GetPendingChanges(rp.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"changes": changes,
	})
}

// handleRemoteProjectLocalChanges returns the collaborator's real local delta
// for a remote project (GET /api/remote-projects/{id}/local-changes). This is
// a preview/count for the UI; the bytes are sent by
// /api/remote-projects/push via SyncClient.PushChanges.
func (s *Server) handleRemoteProjectLocalChanges(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/remote-projects/")
	idStr := strings.TrimSuffix(path, "/local-changes")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(id)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.RevokedAt != nil {
		http.Error(w, `{"error":"this share was revoked"}`, http.StatusConflict)
		return
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}
	base, _ := sync.LoadManifest(rp.OutgoingManifest)
	localManifest, err := sync.ComputeManifestCached(rp.LocalPath, base)
	if err != nil {
		http.Error(w, `{"error":"failed to compute local changes"}`, http.StatusInternalServerError)
		return
	}
	ops := sync.ComputeDelta(localManifest, base)
	// 24.19-08: evaluar restricciones de sincronización por colaborador cacheadas
	// (recibidas del custodio en el pull) para avisar qué cambios están bloqueados.
	var collabRules []db.CollaboratorRule
	if raw, gerr := s.database.GetSetting(fmt.Sprintf("collaborator_restrictions:%d", id)); gerr == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &collabRules)
	}
	changes := make([]map[string]interface{}, len(ops))
	changedPaths := make([]string, 0, len(ops))
	blockedCount := 0
	for i, op := range ops {
		blockedReason := collaboratorRuleViolation(collabRules, op, localManifest)
		if blockedReason != "" {
			blockedCount++
		}
		changes[i] = map[string]interface{}{
			"type":           op.Type,
			"path":           op.Path,
			"target_path":    op.TargetPath,
			"size":           op.Size,
			"blocked":        blockedReason != "",
			"blocked_reason": blockedReason,
		}
		changedPaths = append(changedPaths, op.Path)
	}
	// Best-effort local validation (INV-04): warn about media referenced by
	// project files that is missing from the workspace. Never blocks the push.
	missingMedia, _ := sync.CheckProjectMediaMissing(rp.LocalPath, changedPaths)
	if missingMedia == nil {
		missingMedia = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"changes":       changes,
		"count":         len(changes),
		"blocked_count": blockedCount,
		"missing_media": missingMedia,
	})
}
