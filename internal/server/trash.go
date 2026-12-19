package server

import (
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

// TrashRetentionDays is how long an owner-deleted file stays recoverable in the
// owner's Papelera. A week is long enough to notice and undo a mistaken delete,
// short enough that the trash is not a second backup.
const TrashRetentionDays = 7

// TrashPurgeInterval is how often expired trash entries are swept.
const TrashPurgeInterval = 24 * time.Hour

// ContentStorePurgeInterval is how often unreferenced content-store blobs are swept.
const ContentStorePurgeInterval = 24 * time.Hour

// TrashPurgeLoop sweeps expired trash entries at startup and once a day after.
// The startup pass is not an optimization: a machine that was off for a week
// comes back with a full trash, and a daily-only loop would keep every one of
// those files for another seven days.
func TrashPurgeLoop(database *db.Database) {
	runTrashPurge(database)
	ticker := time.NewTicker(TrashPurgeInterval)
	defer ticker.Stop()
	for range ticker.C {
		runTrashPurge(database)
	}
}

func runTrashPurge(database *db.Database) {
	n, err := database.PurgeExpiredTrash(TrashRetentionDays)
	if err != nil {
		slog.Warn("trash/purge: sweep failed", "error", err)
		return
	}
	if n > 0 {
		slog.Info("trash/purge: expired entries purged", "count", n, "retention_days", TrashRetentionDays)
	}
}

// ContentStorePurgeLoop sweeps unreferenced content-addressed blobs (ref_count=0)
// at startup and once a day after. Best-effort: never blocks user operations.
func ContentStorePurgeLoop(database *db.Database, dataRoot string) {
	runContentStorePurge(database, dataRoot)
	ticker := time.NewTicker(ContentStorePurgeInterval)
	defer ticker.Stop()
	for range ticker.C {
		runContentStorePurge(database, dataRoot)
	}
}

func runContentStorePurge(database *db.Database, dataRoot string) {
	if database == nil || dataRoot == "" {
		return
	}
	n, err := sync.GarbageCollectUnreferencedContent(dataRoot, database)
	if err != nil {
		slog.Warn("content-store/gc: sweep failed", "error", err)
		return
	}
	if n > 0 {
		slog.Info("content-store/gc: unreferenced entries purged", "count", n)
	}
}

// TrashHandler serves the Papelera: the list of files the OWNER deleted,
// parked in the owner's project folder, plus the two ways out of it — restore
// the file, or delete it for good before the 7-day window closes.
//
// Every operation is scoped to the PROJECT OWNER in SQL. The entries belong
// to the owner who deleted the file, so only the owner can see/restore/purge them.
// A collaborator requesting trash gets an empty list (never a 403 — the endpoint
// exists but returns empty for non-owners).
type TrashHandler struct {
	Database    *db.Database
	StorageRoot string
}

func (h *TrashHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The handler is mounted three times (list / restore / purge); ServeMux
	// strips the mount prefix, so the suffix is what distinguishes the action.
	// Suffix matching also keeps direct handler calls in tests honest.
	switch {
	case strings.HasSuffix(r.URL.Path, "/restore"):
		h.handleRestore(w, r)
	case strings.HasSuffix(r.URL.Path, "/purge"):
		h.handlePurge(w, r)
	default:
		h.handleList(w, r)
	}
}

func (h *TrashHandler) handleList(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)

	// Trash is scoped to the PROJECT OWNER. Only the owner can see their trash.
	// If project_id is provided, verify ownership and return that project's trash.
	// Otherwise, return all trash for projects the user owns.
	var items []db.TrashItem
	var err error
	switch {
	case r.URL.Query().Get("project_id") != "":
		projectID, perr := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
		if perr != nil {
			http.Error(w, `{"error":"project_id invalido"}`, http.StatusBadRequest)
			return
		}
		// Verify ownership
		project, perr := h.Database.GetProjectByID(projectID)
		if perr != nil || project.OwnerID != userID {
			// Not the owner: return empty list (not 403, endpoint exists)
			items = []db.TrashItem{}
			err = nil
		} else {
			items, err = h.Database.ListTrashItemsForOwner(projectID)
		}
	case r.URL.Query().Get("remote_project_id") != "":
		// Collaborator asking for trash via remote project id: they don't see owner's trash
		items = []db.TrashItem{}
		err = nil
	default:
		// Return all trash for projects the user owns
		items, err = h.Database.ListAllTrashForOwner(userID)
	}
	if err != nil {
		http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.TrashItem{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"items":          items,
		"retention_days": TrashRetentionDays,
	})
}

// trashItemRequest is the body both mutating endpoints accept.
type trashItemRequest struct {
	ID int64 `json:"id"`
}

// trashRootFor resolves the local folder a trash entry lives in and re-derives
// the entry's path relative to it. The stored path is absolute because the purge
// job runs without knowing project roots; restore goes the other way, through
// the owner's project directory, and every hop is re-validated by sync.ResolvePath.
func (h *TrashHandler) trashRootFor(item *db.TrashItem) (root, trashRel string, err error) {
	// Trash is now in the owner's project directory. Get the project to find its path.
	project, err := h.Database.GetProjectByID(item.ProjectID)
	if err != nil {
		return "", "", errors.New("proyecto no encontrado")
	}
	projectDir := projectDirFor(project, h.StorageRoot)

	// A row pointing outside a trash is refused before it can be moved: this
	// endpoint writes bytes back into the project folder, so a tampered
	// trash_path must not become a way to place a file anywhere.
	if !sync.IsTrashPath(item.TrashPath) {
		return "", "", errors.New("ruta de papelera invalida")
	}

	// TrashPath is absolute; make it relative to projectDir
	rel, err := filepath.Rel(projectDir, item.TrashPath)
	if err != nil {
		return "", "", errors.New("la papelera esta en otra unidad de disco")
	}
	// CR-01: filepath.Rel yields a ".."-prefixed relative path when the trash row
	// points outside the project folder. ResolvePath only validates the restore
	// target, never the trash source, so refuse the traversal here.
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", errors.New("ruta de papelera invalida: traversal detectado")
	}
	return projectDir, filepath.ToSlash(rel), nil
}

func (h *TrashHandler) handleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	var req trashItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		http.Error(w, `{"error":"peticion invalida"}`, http.StatusBadRequest)
		return
	}

	userID := GetUserID(r)
	// Owner-only: verify the trash item belongs to a project they own
	item, err := h.Database.GetTrashItemByID(req.ID)
	if err != nil {
		http.Error(w, `{"error":"elemento no encontrado en la papelera"}`, http.StatusNotFound)
		return
	}
	project, err := h.Database.GetProjectByID(item.ProjectID)
	if err != nil || project.OwnerID != userID {
		http.Error(w, `{"error":"elemento no encontrado en la papelera"}`, http.StatusNotFound)
		return
	}

	root, trashRel, err := h.trashRootFor(item)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}

	// The returned path is the truth: on a collision the file lands beside the
	// original rather than over it, and the UI must show where it actually went.
	restoredPath, err := sync.RestoreFromTrash(root, trashRel, item.OriginalPath)
	if errors.Is(err, os.ErrNotExist) {
		// The purge job (or a manual purge) already removed the file since the
		// list was rendered: nothing to restore, and the entry is gone anyway.
		http.Error(w, `{"error":"el archivo ya no esta en la papelera"}`, http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Warn("trash/restore: failed", "id", item.ID, "path", item.OriginalPath, "error", err)
		http.Error(w, `{"error":"no se pudo restaurar el archivo"}`, http.StatusInternalServerError)
		return
	}

	if err := h.Database.MarkTrashItemRestored(item.ID); err != nil {
		slog.Warn("trash/restore: could not close entry", "id", item.ID, "error", err)
	}
	_ = h.Database.LogActivity(userID, "trash_restored", restoredPath,
		fmt.Sprintf("Restaurado desde la papelera: %s", restoredPath))

	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":       "archivo restaurado",
		"id":            item.ID,
		"restored_path": restoredPath,
	})
}

func (h *TrashHandler) handlePurge(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	var req trashItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		http.Error(w, `{"error":"peticion invalida"}`, http.StatusBadRequest)
		return
	}

	userID := GetUserID(r)
	// Owner-only: verify the trash item belongs to a project they own
	item, err := h.Database.GetTrashItemByID(req.ID)
	if err != nil {
		http.Error(w, `{"error":"elemento no encontrado en la papelera"}`, http.StatusNotFound)
		return
	}
	project, err := h.Database.GetProjectByID(item.ProjectID)
	if err != nil || project.OwnerID != userID {
		http.Error(w, `{"error":"elemento no encontrado en la papelera"}`, http.StatusNotFound)
		return
	}

	// PurgeFromTrash refuses anything outside a trash itself; a row that fails
	// the guard is closed anyway, because the alternative is an entry the user
	// cannot delete and the sweep job keeps retrying.
	if err := sync.PurgeFromTrash(item.TrashPath); err != nil {
		slog.Warn("trash/purge: could not delete file", "id", item.ID, "path", item.OriginalPath, "error", err)
	}
	if err := h.Database.MarkTrashItemPurged(item.ID); err != nil {
		http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
		return
	}
	_ = h.Database.LogActivity(userID, "trash_purged", item.OriginalPath,
		fmt.Sprintf("Eliminado definitivamente de la papelera: %s", item.OriginalPath))

	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "archivo eliminado definitivamente",
		"id":      item.ID,
	})
}