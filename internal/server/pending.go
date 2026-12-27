package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type PendingHandler struct {
	StorageRoot string
	TempDir     string
	Database    *db.Database
}

// pendingPreviewMeta projects the metadata the review preview needs using the
// exact same helpers handlePendingDiff uses: incomingMeta supplies action/hash
// and the staged size, CategorizeExtension supplies the category. Both endpoints
// therefore describe path, type and size the same way (D-05/D-06), and no
// absolute path is ever returned to the browser (INV-16). can_open is a pure
// path-safety verdict; the ownership gate lives in handleOpenChangeExternal.
func (h *PendingHandler) pendingPreviewMeta(project *db.Project, change *db.PendingChange) map[string]interface{} {
	projectDir := projectDirFor(project, h.StorageRoot)
	staged := stagedPendingPath(h.StorageRoot, projectDir, h.TempDir, change)
	meta := incomingMeta(change, staged)
	meta["change_id"] = change.ID
	meta["path"] = change.TargetPath
	meta["category"] = sync.CategorizeExtension(change.TargetPath, h.Database.GetDefaultFingerprintCategory())
	meta["can_open"] = safeRelPath(change.TargetPath)
	return meta
}

func (h *PendingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleAction(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *PendingHandler) handleList(w http.ResponseWriter, r *http.Request) {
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

	// Check if user is owner
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	isOwner := project.OwnerID == userID

	changes, err := h.Database.GetPendingChanges(projectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	if changes == nil {
		changes = []db.PendingChange{}
	}

	// If not owner, only show their own changes
	if !isOwner {
		filtered := []db.PendingChange{}
		for _, c := range changes {
			if c.UserID == userID {
				filtered = append(filtered, c)
			}
		}
		changes = filtered
	}

	// Owner-only: flag each change whose staged content differs from the
	// owner's current bytes on disk (22-28-gap). Recomputed per read, never
	// stored — a persisted flag would lie the moment the owner edits the file.
	if isOwner {
		projectDir := projectDirFor(project, h.StorageRoot)
		defaultCat := h.Database.GetDefaultFingerprintCategory()
		for i := range changes {
			if changes[i].Status != "pending" {
				continue // an applied change is no longer the owner's to resolve
			}
			changes[i].Conflict, _ = ownerConflict(h.StorageRoot, projectDir, h.TempDir, &changes[i], defaultCat)
		}
	}

	// Additive preview metadata, aligned by index with `changes`. It reuses the
	// handlePendingDiff shape so the sentenciador and the open-external endpoint
	// resolve the same staged/local file without a second diff implementation.
	preview := make([]map[string]interface{}, 0, len(changes))
	for i := range changes {
		preview = append(preview, h.pendingPreviewMeta(project, &changes[i]))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"changes": changes,
		"is_owner": isOwner,
		"preview": preview,
	})
}

func (h *PendingHandler) handleAction(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		Action         string `json:"action"` // "accept" or "reject"
		ChangeID       int64  `json:"change_id"`
		ProjectID      int64  `json:"project_id"`
		RejectionReason string `json:"rejection_reason"` // motivo del rechazo, persistido para el colaborador (24.7-12)
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Action != "accept" && req.Action != "reject" {
		http.Error(w, `{"error":"action must be accept or reject"}`, http.StatusBadRequest)
		return
	}

	// Get the change
	change, err := h.Database.GetPendingChange(req.ChangeID)
	if err != nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}

	// Verify project ownership
	project, err := h.Database.GetProjectByID(change.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can review changes"}`, http.StatusForbidden)
		return
	}

	if req.Action == "accept" {
		// Move file from .pending/ to final location
		if err := h.movePendingToFinal(change, project); err != nil {
			http.Error(w, `{"error":"failed to accept: `+err.Error()+`"}`, http.StatusInternalServerError)
			return
		}

		if err := h.Database.WithTx(func(tx *sql.Tx) error {
			if err := h.Database.AcceptPendingChange(req.ChangeID, userID, tx); err != nil {
				return err
			}
			return h.Database.LogActivity(change.UserID, "accepted", change.TargetPath, fmt.Sprintf("Tu cambio fue aceptado: %s", change.TargetPath), tx)
		}); err != nil {
			http.Error(w, `{"error":"failed to update status"}`, http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(map[string]string{"message": "change accepted"})
	} else {
		// Delete from .pending/ using pathguard
		projectDir := project.StoragePath
		if projectDir == "" {
			projectDir = filepath.Join(h.StorageRoot, "projects", project.Name)
		}

		root, err := OpenRoot(projectDir)
		if err != nil {
			http.Error(w, `{"error":"failed to open project root"}`, http.StatusInternalServerError)
			return
		}
		defer root.Close()

		pendingRel := filepath.ToSlash(filepath.Join(".pending", fmt.Sprintf("%d", change.UserID), filepath.FromSlash(change.TargetPath)))
		pendingRel = filepath.Clean(pendingRel)
		_, pendingRelPath, err := ResolvePath(projectDir, pendingRel)
		if err != nil {
			http.Error(w, `{"error":"resolve pending path failed"}`, http.StatusInternalServerError)
			return
		}

		if err := root.Remove(pendingRelPath); err != nil && !os.IsNotExist(err) {
			http.Error(w, `{"error":"failed to remove pending file"}`, http.StatusInternalServerError)
			return
		}

		// Clean up empty dirs
		h.cleanEmptyDirs(root, projectDir, filepath.Dir(pendingRelPath), filepath.ToSlash(filepath.Join(".pending", fmt.Sprintf("%d", change.UserID))))

		if err := h.Database.RejectPendingChange(req.ChangeID, userID, req.RejectionReason); err != nil {
			http.Error(w, `{"error":"failed to update status"}`, http.StatusInternalServerError)
			return
		}

		// Notify user
		details := fmt.Sprintf("Tu cambio fue rechazado: %s", change.TargetPath)
		if req.RejectionReason != "" {
			details += fmt.Sprintf(" Motivo: %s", req.RejectionReason)
		}
		h.Database.LogActivity(change.UserID, "rejected", change.TargetPath, details)

		json.NewEncoder(w).Encode(map[string]string{"message": "change rejected"})
	}
}

func (h *PendingHandler) movePendingToFinal(change *db.PendingChange, project *db.Project) error {
	projectDir := project.StoragePath
	if projectDir == "" {
		projectDir = filepath.Join(h.StorageRoot, "projects", project.Name)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	stagedPath, err := stagedFile(change.ProjectID, projectDir, h.StorageRoot, h.TempDir, change.UserID, change.TargetPath, change.StagedKey)
	if err != nil {
		return fmt.Errorf("staged file not found: %w", err)
	}

	finalRel := filepath.ToSlash(filepath.FromSlash(change.TargetPath))
	finalRel = filepath.Clean(finalRel)
	_, finalRelPath, err := ResolvePath(projectDir, finalRel)
	if err != nil {
		return fmt.Errorf("resolve final path: %w", err)
	}

	// Create target directory
	parentRel := filepath.Dir(finalRelPath)
	if parentRel != "." && parentRel != "" {
		if err := root.MkdirAll(parentRel, 0755); err != nil {
			return err
		}
	}

	src, err := os.Open(stagedPath)
	if err != nil {
		return err
	}
	dst, err := root.OpenFile(finalRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		src.Close()
		return err
	}
	if !VerifyHandleIdentity(root, dst, projectDir, finalRelPath) {
		dst.Close()
		src.Close()
		return fmt.Errorf("post-open identity mismatch on moved file")
	}
	if _, err := sync.CopyLarge(dst, src); err != nil {
		dst.Close()
		src.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		src.Close()
		return err
	}
	src.Close()
	_ = os.Remove(stagedPath)

	return nil
}

func (h *PendingHandler) cleanEmptyDirs(root *os.Root, projectDir, dir, rootRel string) {
	for {
		absDir := filepath.Join(projectDir, dir)
		entries, err := os.ReadDir(absDir)
		if err != nil || len(entries) > 0 || dir == rootRel {
			break
		}
		root.Remove(dir)
		dir = filepath.Dir(dir)
	}
}