package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"espejosync/internal/db"
)

type PersistentHandler struct {
	Database *db.Database
}

func (h *PersistentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleMark(w, r)
	case "DELETE":
		h.handleUnmark(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *PersistentHandler) handleList(w http.ResponseWriter, r *http.Request) {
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

	// 261215-u5o: the list is project-scoped — owner, an admin-role user, or
	// a project member may read it; anyone else gets 403. (Mark/unmark stay
	// owner-only below.)
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	userID := GetUserID(r)
	if project.OwnerID != userID {
		allowed := false
		if u, uerr := h.Database.GetUserByID(userID); uerr == nil && u.Role == "admin" {
			allowed = true
		} else if _, merr := h.Database.GetProjectMember(projectID, userID); merr == nil {
			allowed = true
		}
		if !allowed {
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
	}

	resources, err := h.Database.ListPersistent(projectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	if resources == nil {
		resources = []db.PersistentResource{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resources)
}

func (h *PersistentHandler) handleMark(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		ProjectID    int64  `json:"project_id"`
		ResourcePath string `json:"resource_path"`
		Kind         string `json:"kind"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.ResourcePath == "" {
		http.Error(w, `{"error":"resource_path required"}`, http.StatusBadRequest)
		return
	}

	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Owner-only gate first: marking is an owner decision, so the check
	// precedes all handling of the kind — a non-owner cannot flip it by
	// sending the field (T-22-05-04).
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can mark as persistent"}`, http.StatusForbidden)
		return
	}

	// Kind is optional: absent keeps the ordinary mark, so an older client
	// that sends neither field keeps today's behaviour. An unknown value is
	// refused rather than stored as an arbitrary string. auto_sync is not
	// accepted anymore: persisting always implies auto-sync (22-14/R22-04).
	if req.Kind == "" {
		req.Kind = db.PersistentKindOrdinary
	}
	if !db.ValidPersistentKind(req.Kind) {
		http.Error(w, `{"error":"tipo de persistente no valido"}`, http.StatusBadRequest)
		return
	}

	if err := h.Database.MarkPersistentWithKind(req.ProjectID, req.ResourcePath, req.Kind, true, userID); err != nil {
		http.Error(w, `{"error":"failed to mark persistent"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "marked as persistent"})
}

func (h *PersistentHandler) handleUnmark(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	resourcePath := r.URL.Query().Get("resource_path")

	if projectIDStr == "" || resourcePath == "" {
		http.Error(w, `{"error":"project_id and resource_path required"}`, http.StatusBadRequest)
		return
	}

	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"only owner can unmark"}`, http.StatusForbidden)
		return
	}

	if err := h.Database.UnmarkPersistent(projectID, resourcePath); err != nil {
		http.Error(w, `{"error":"failed to unmark"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "unmarked"})
}