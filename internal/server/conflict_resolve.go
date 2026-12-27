package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Owner-side conflict resolution (22-28-gap).
//
// The collaborator side already had a complete conflict flow: an incoming
// change whose fingerprint differs from the local file is flagged by
// Server.hasConflict and resolved through /api/remote-projects/incoming/decide
// with conflict_resolution = overwrite | keep_both | cancel. That flow is
// untouched here.
//
// The OWNER side had no equivalent. A collaborator's push lands in
// pending_changes plus a staged file under .pending/<userID>/<path>; the only
// actions were "apply it" (which overwrites the owner's local edit) and, once
// applied, "reject and restore" inside the auto-revert window. Keeping the
// owner's own version therefore cost a full apply → wait → reject round trip.
// That is the dead-end this file removes.
//
// Conflict is computed live from the owner's current bytes on disk. Nothing is
// stored: a persisted flag would go stale the moment the owner edits the file
// after the push, and a stale "no conflict" is the answer that loses data.

// maxMergedContentBytes caps the merged payload a manual merge may write. A
// merge is a text edit in a review modal, not a file transfer; anything larger
// belongs on the chunked upload path.
const maxMergedContentBytes = 8 << 20 // 8 MiB

// validConflictResolution reports whether s is one of the three resolutions the
// incoming side accepts. Anything else is refused rather than defaulted: an
// unrecognised value used to reach AcceptIncomingChanges, which backs the local
// file up only for overwrite/keep_both and then applies the delta anyway.
func validConflictResolution(s string) bool {
	switch s {
	case "overwrite", "keep_both", "cancel":
		return true
	}
	return false
}

// stagedPendingPath is where handlePush parked the collaborator's bytes for a
// change: <stagingRoot>/<userID>/<target_path>. The bytes may live in the
// project's .pending or in the app-owned staging dir (see stagingRoots), so the
// lookup searches both; the primary candidate is returned when neither holds the
// file so error messages still name the expected location.
func stagedPendingPath(storageRoot, projectDir, tempDir string, change *db.PendingChange) string {
	if p, err := stagedFile(change.ProjectID, projectDir, storageRoot, tempDir, change.UserID, change.TargetPath, change.StagedKey); err == nil {
		return p
	}
	dataRoot := filepath.Dir(storageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	projectName := filepath.Base(projectDir)
	if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
		projectName = fmt.Sprintf("project-%d", change.ProjectID)
	}
	return filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", change.UserID), filepath.FromSlash(change.TargetPath))
}

// ownerConflict reports whether the owner's current bytes at
// change.TargetPath differ from the version the collaborator pushed, and
// returns the owner's current content hash ("" when no local file exists).
//
// Only upload/move carry incoming content to compare, so a delete can never be
// a content conflict. A change with no local counterpart is not a conflict
// either: there is nothing of the owner's to lose.
func ownerConflict(storageRoot, projectDir, tempDir string, change *db.PendingChange, defaultCat string) (conflict bool, localHash string) {
	if change.Action != "upload" && change.Action != "move" {
		return false, ""
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))
	if rel == "." || rel == "" {
		return false, ""
	}
	localHash, _, localSize := localFileFingerprintAt(projectDir, rel)
	if localHash == "" {
		return false, "" // no local file = nothing to overwrite
	}

	// The collaborator's hash is the one its manifest vouched for. Fall back to
	// hashing the staged file for changes pushed before content-hash tracking,
	// then to size, so a legacy row still resolves to an honest answer instead
	// of silently reading as "no conflict".
	incomingHash := change.ContentHash
	staged := stagedPendingPath(storageRoot, projectDir, tempDir, change)
	if incomingHash == "" {
		if h, err := sync.HashFile(staged); err == nil {
			incomingHash = h
		} else if info, serr := os.Stat(staged); serr == nil {
			// No hash available on either side: size is the only signal left.
			return info.Size() != localSize, localHash
		} else {
			return false, localHash
		}
	}
	if incomingHash == "" {
		return false, localHash
	}
	return incomingHash != localHash, localHash
}

// handlePendingDiff renders the owner's local file against the collaborator's
// staged version for one pending change. Response shape is deliberately
// identical to /api/remote-projects/incoming/diff ({"is_text","diff"} nested
// under "diff") so the browser has exactly one diff renderer.
func (h *SyncHandler) handlePendingDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("change_id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid change_id"}`, http.StatusBadRequest)
		return
	}
	change, err := h.Database.GetPendingChange(id)
	if err != nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	project, err := h.Database.GetProjectByID(change.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != GetUserID(r) {
		http.Error(w, `{"error":"only owner can inspect a pending diff"}`, http.StatusForbidden)
		return
	}

	projectDir := projectDirFor(project, h.StorageRoot)
	category := sync.CategorizeExtension(change.TargetPath, h.Database.GetDefaultFingerprintCategory())
	localRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))

	localPath := filepath.Join(projectDir, filepath.FromSlash(localRel))
	localExists := false
	var localInfo struct {
		size  int64
		mtime int64
		hash  string
	}
	if info, err := os.Stat(localPath); err == nil {
		localExists = true
		localInfo.size = info.Size()
		localInfo.mtime = info.ModTime().Unix()
		localInfo.hash, _ = sync.HashFile(localPath)
	}

	stagedPath := stagedPendingPath(h.StorageRoot, projectDir, h.TempDir, change)
	diffMaxBytes := h.Database.GetConflictDiffMaxBytes()
	if diffMaxBytes == 0 {
		diffMaxBytes = 1048576
	}

	var diff interface{}
	switch {
	case !localExists:
		// Nothing local to diff against: report both sides as metadata so the
		// UI shows "no local file" rather than an empty diff.
		diff = map[string]interface{}{
			"is_text": false,
			"diff": map[string]interface{}{
				"local":    map[string]interface{}{"exists": false},
				"incoming": incomingMeta(change, stagedPath),
			},
		}
	default:
		incomingSize := stagedFileSize(change, stagedPath)
		if incomingSize > diffMaxBytes {
			diff = map[string]interface{}{
				"is_text": false,
				"diff": map[string]interface{}{
					"local": map[string]interface{}{
						"exists": true, "size": localInfo.size, "mtime": localInfo.mtime, "hash": localInfo.hash,
					},
					"incoming": incomingMeta(change, stagedPath),
				},
			}
			break
		}
		var incomingContent, localContent string
		if b, err := os.ReadFile(stagedPath); err == nil {
			incomingContent = string(b)
		}
		if b, err := os.ReadFile(localPath); err == nil {
			localContent = string(b)
		}
		diff = map[string]interface{}{
			"is_text": true,
			"diff":    sync.ComputeLineDiff(localContent, incomingContent),
		}
	}

	// The merge editor seeds itself from the owner's current text, so the text
	// side of the diff carries it. Only for text diffs: a metadata diff has no
	// content to seed and the payload would be megabytes of binary.
	localContent := ""
	if d, ok := diff.(map[string]interface{}); ok {
		if isText, _ := d["is_text"].(bool); isText {
			if b, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(localRel))); err == nil {
				localContent = string(b)
			}
		}
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"change_id": change.ID,
		"path":      change.TargetPath,
		"category":  category,
		"conflict":  ownerConflictFingerprint(h.StorageRoot, projectDir, h.TempDir, change, h.Database.GetDefaultFingerprintCategory()),
		// local_content lets the UI open the merge editor on the owner's actual
		// bytes. Empty string when absent, so it is never a missing key.
		"local_content": localContent,
		"diff":          diff,
	})
}

// ownerConflictFingerprint is ownerConflict reduced to the boolean the response
// payload carries, so the UI can badge without recomputing anything.
func ownerConflictFingerprint(storageRoot, projectDir, tempDir string, change *db.PendingChange, defaultCat string) bool {
	conflict, _ := ownerConflict(storageRoot, projectDir, tempDir, change, defaultCat)
	return conflict
}

// incomingMeta describes the collaborator's version for the metadata-diff table.
func incomingMeta(change *db.PendingChange, stagedPath string) map[string]interface{} {
	m := map[string]interface{}{"action": change.Action, "hash": change.ContentHash}
	if info, err := os.Stat(stagedPath); err == nil {
		m["size"] = info.Size()
		m["mtime"] = info.ModTime().Unix()
	}
	return m
}

// stagedFileSize is the staged file's size, or the change's recorded hash as a
// last resort. Returns 0 when nothing is staged, which keeps small-file diffing.
func stagedFileSize(change *db.PendingChange, stagedPath string) int64 {
	if info, err := os.Stat(stagedPath); err == nil {
		return info.Size()
	}
	return 0
}

// handleResolve applies one owner-side conflict decision to one pending change:
//
//	theirs  — apply the collaborator's version and mark it applied (safety
//	          backup included)
//	mine    — keep the owner's file, do not apply, do not wait for the review
//	          clock; the collaborator's staged bytes are preserved as a
//	          timestamped safety backup instead of being discarded
//	merged  — write the owner's merged text to the target path, after a safety
//	          backup of the current local file
func (h *SyncHandler) handleResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	var req struct {
		ProjectID       int64  `json:"project_id"`
		ChangeID        int64  `json:"change_id"`
		Resolution      string `json:"resolution"`     // theirs | mine | merged
		MergedContent   string `json:"merged_content"` // required when resolution=merged
		RejectionReason string `json:"rejection_reason"` // motivo del rechazo, persistido para el colaborador (24.7-12)
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ProjectID == 0 || req.ChangeID == 0 {
		http.Error(w, `{"error":"project_id and change_id are required"}`, http.StatusBadRequest)
		return
	}
	switch req.Resolution {
	case "theirs", "mine", "merged":
	default:
		http.Error(w, `{"error":"resolution debe ser theirs, mine o merged"}`, http.StatusBadRequest)
		return
	}

	change, err := h.Database.GetPendingChange(req.ChangeID)
	if err != nil || change.ProjectID != req.ProjectID {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil || project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can resolve changes"}`, http.StatusForbidden)
		return
	}
	// Only an unapplied change can be resolved. Once applied, the existing
	// approve/reject window owns the outcome; letting resolve race it would
	// give two paths to the same state.
	if change.Status != "pending" {
		http.Error(w, `{"error":"el cambio ya fue aplicado; apruébalo o recházalo desde decide"}`, http.StatusConflict)
		return
	}

	projectDir := projectDirFor(project, h.StorageRoot)
	targetRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))
	if targetRel == "." || targetRel == "" {
		http.Error(w, `{"error":"invalid target path"}`, http.StatusBadRequest)
		return
	}

	switch req.Resolution {
	case "theirs":
		h.resolveTheirs(w, project, change, projectDir, targetRel, userID)
	case "mine":
		h.resolveMine(w, project, change, projectDir, targetRel, userID, req.RejectionReason)
	case "merged":
		h.resolveMerged(w, r, project, change, projectDir, targetRel, userID, req.MergedContent)
	}
}

// resolveTheirs applies the collaborator's version and marks the change
// applied. Taking someone else's version over the owner's own edit is an
// owner decision: it is final, with no auto-revert window.
func (h *SyncHandler) resolveTheirs(w http.ResponseWriter, project *db.Project, change *db.PendingChange, projectDir, targetRel string, userID int64) {
	dataRoot := filepath.Dir(h.StorageRoot)
	if dataRoot == "" || dataRoot == "." {
		dataRoot = filepath.Dir(projectDir)
	}
	projectName := filepath.Base(projectDir)
	if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
		projectName = project.Name
	}
	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", fmt.Sprintf("%d", change.ID))
	if err := h.applyChange(projectDir, change, snapshotDir, project.ID, userID); err != nil {
		// The apply failure used to be invisible: /sync/review logs it, but this
		// path returned a bare (and, with Windows paths, unparseable) body, so
		// the log stopped after the safety backup and the UI showed only
		// "Error al ejecutar acción". Log it here and answer with real JSON so
		// the operator sees what actually failed.
		slog.Error("sync/resolve: apply failed", "change_id", change.ID, "path", change.TargetPath, "project_dir", projectDir, "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo aplicar el cambio: "+err.Error())
		return
	}
	relSnapshot := filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", fmt.Sprintf("%d", change.ID)))
	if err := h.Database.MarkPendingChangeApplied(change.ID, relSnapshot); err != nil {
		slog.Error("sync/resolve: failed to mark change applied", "change_id", change.ID, "error", err)
	}
	h.Database.UpdateProjectLastPingAt(project.ID)
	if err := h.Database.LogActivity(userID, "conflict_resolved_theirs", change.TargetPath,
		fmt.Sprintf("Conflicto resuelto a favor del colaborador: %s", change.TargetPath)); err != nil {
		slog.Warn("sync/resolve: failed to audit theirs resolution", "change_id", change.ID, "error", err)
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Se aplicó la versión del colaborador",
		"resolution": "theirs",
	})
}

// resolveMine keeps the owner's file and closes the change without applying it.
// The 24h review clock never starts, which is the whole point: the owner is not
// forced to apply the collaborator's bytes just to get them out of the way.
//
// D-23-17: conflicto policy scoping. Las copias ('Copias'/backups) de conflict
// policy solo aplican a proyectos que el servidor aloja (su propio almacenamiento
// en projectDir). En modo servidor este poder no se usa para controlar los datos
// locales de los colaboradores; el alcance per-project existente ya satisface
// esto. Un proyecto remoto (no alojado) no genera copia en el servidor.
//
// The staged collaborator version is NOT discarded. It is copied into the same
// .espejosync/backups/<timestamp>/ tree createSafetyBackupIfNeeded uses, so
// "keep mine" costs the owner nothing they cannot undo.
func (h *SyncHandler) resolveMine(w http.ResponseWriter, project *db.Project, change *db.PendingChange, projectDir, targetRel string, userID int64, rejectionReason string) {
	staged := stagedPendingPath(h.StorageRoot, projectDir, h.TempDir, change)
	backupRel := ""
	if _, err := os.Stat(staged); err == nil {
		dataRoot := filepath.Dir(h.StorageRoot)
		if dataRoot == "" || dataRoot == "." {
			dataRoot = filepath.Dir(projectDir)
		}
		projectName := filepath.Base(projectDir)
		if projectName == "" || projectName == "." || projectName == string(filepath.Separator) {
			projectName = project.Name
		}
		ts := time.Now().Format("20060102-150405")
		backupRel = filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "backups", ts, targetRel))
		backupAbs := filepath.Join(dataRoot, filepath.FromSlash(backupRel))
		if err := h.copyFileSafe(dataRoot, staged, backupAbs); err != nil {
			// Best-effort safety net, same posture as createSafetyBackupIfNeeded:
			// a failed copy must not block the decision the owner already made.
			slog.Warn("sync/resolve: could not preserve the collaborator version", "path", change.TargetPath, "error", err)
			backupRel = ""
		}
	}
	if err := h.removeStaged(projectDir, change); err != nil {
		slog.Warn("sync/resolve: staged file cleanup failed", "change_id", change.ID, "error", err)
	}
	// "mine" rechaza la versión del colaborador: se registra el motivo de
	// rechazo en la fila de parking y se conserva (no se crea un cambio nuevo
	// observable) en vez de borrarla como antes (24.7-12, Opción C).
	if err := h.Database.RejectPendingChange(change.ID, userID, rejectionReason); err != nil {
		slog.Error("sync/resolve: failed to record rejection", "change_id", change.ID, "error", err)
	}
	details := fmt.Sprintf("Conflicto resuelto a favor del propietario: %s", change.TargetPath)
	if backupRel != "" {
		details += fmt.Sprintf(" (versión del colaborador conservada en %s)", backupRel)
	}
	if rejectionReason != "" {
		details += fmt.Sprintf(" Motivo: %s", rejectionReason)
	}
	if err := h.Database.LogActivity(userID, "conflict_resolved_mine", change.TargetPath, details); err != nil {
		slog.Warn("sync/resolve: failed to audit mine resolution", "change_id", change.ID, "error", err)
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Se conservó tu versión local",
		"resolution": "mine",
		"backup":     backupRel,
	})
}

// resolveMerged writes the owner's hand-merged text to the target path. The
// current local file is backed up first (the same 22-24-gap safety net the apply
// path uses), then the merge is written through the pathguard root with
// post-open identity verification.
func (h *SyncHandler) resolveMerged(w http.ResponseWriter, _ *http.Request, project *db.Project, change *db.PendingChange, projectDir, targetRel string, userID int64, mergedContent string) {
	if strings.TrimSpace(mergedContent) == "" {
		http.Error(w, `{"error":"merged_content vacío: pega el resultado de la fusión"}`, http.StatusBadRequest)
		return
	}
	if len(mergedContent) > maxMergedContentBytes {
		http.Error(w, `{"error":"la fusión supera el tamaño máximo permitido"}`, http.StatusBadRequest)
		return
	}
	if !utf8.ValidString(mergedContent) {
		http.Error(w, `{"error":"la fusión no es texto UTF-8 válido"}`, http.StatusBadRequest)
		return
	}
	if change.Action != "upload" && change.Action != "move" {
		http.Error(w, `{"error":"una fusión manual solo aplica a cambios de contenido"}`, http.StatusBadRequest)
		return
	}

	// Safety net before the write, exactly as the apply path does it.
	if err := h.createSafetyBackupIfNeeded(projectDir, project.ID, targetRel, change.ContentHash); err != nil {
		slog.Warn("sync/resolve: safety backup creation failed", "path", targetRel, "error", err)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		slog.Error("sync/resolve: open project root failed", "change_id", change.ID, "project_dir", projectDir, "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo abrir la carpeta del proyecto: "+err.Error())
		return
	}
	defer root.Close()

	_, relPath, err := ResolvePath(projectDir, targetRel)
	if err != nil {
		jsonError(w, http.StatusForbidden, "access denied")
		return
	}
	if parentRel := filepath.Dir(relPath); parentRel != "." && parentRel != "" {
		if err := root.MkdirAll(parentRel, 0o755); err != nil {
			slog.Error("sync/resolve: create parent dir failed", "change_id", change.ID, "path", targetRel, "error", err)
			jsonError(w, http.StatusInternalServerError, "no se pudo crear la carpeta destino: "+err.Error())
			return
		}
	}
	f, err := root.OpenFile(relPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		slog.Error("sync/resolve: write merged file failed", "change_id", change.ID, "path", targetRel, "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo escribir la fusión: "+err.Error())
		return
	}
	defer f.Close()
	if _, err := f.WriteString(mergedContent); err != nil {
		slog.Error("sync/resolve: write merged file failed", "change_id", change.ID, "path", targetRel, "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo escribir la fusión: "+err.Error())
		return
	}
	if !VerifyHandleIdentity(root, f, projectDir, relPath) {
		slog.Error("sync/resolve: post-write identity verification failed", "change_id", change.ID, "path", targetRel)
		jsonError(w, http.StatusInternalServerError, "verificación de identidad fallida tras la escritura")
		return
	}

	if err := h.removeStaged(projectDir, change); err != nil {
		slog.Warn("sync/resolve: staged file cleanup failed", "change_id", change.ID, "error", err)
	}
	if err := h.Database.AcceptPendingChange(change.ID, userID); err != nil {
		slog.Error("sync/resolve: failed to close change after merge", "change_id", change.ID, "error", err)
	}
	if err := h.Database.LogActivity(userID, "conflict_resolved_merged", change.TargetPath,
		fmt.Sprintf("Conflicto resuelto con fusión manual: %s", change.TargetPath)); err != nil {
		slog.Warn("sync/resolve: failed to audit merged resolution", "change_id", change.ID, "error", err)
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Se guardó la fusión manual",
		"resolution": "merged",
		"size":       len(mergedContent),
	})
}

// removeStaged deletes the collaborator's staged bytes once a resolution has
// consumed them. A missing file is success: the decision stands either way.
func (h *SyncHandler) removeStaged(projectDir string, change *db.PendingChange) error {
	stagedPath, err := stagedFile(change.ProjectID, projectDir, h.StorageRoot, h.TempDir, change.UserID, change.TargetPath, change.StagedKey)
	if err != nil {
		return nil // nothing staged (already applied or never written): success
	}
	if err := os.Remove(stagedPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	// Drop the now-empty per-path directories above the file, stopping at the
	// per-user staging dir (same cleanup the pending handler performs on reject).
	userDirName := fmt.Sprintf("%d", change.UserID)
	for dir := filepath.Dir(stagedPath); filepath.Base(dir) != userDirName; dir = filepath.Dir(dir) {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil || len(entries) > 0 {
			break
		}
		if removeErr := os.Remove(dir); removeErr != nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return nil
}
