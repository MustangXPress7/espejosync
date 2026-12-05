package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"espejosync/internal/db"
)

type ActivityHandler struct {
	Database *db.Database
}

func (h *ActivityHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleGetActivity(w, r)
	case "POST":
		h.handleMarkSeen(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ActivityHandler) handleGetActivity(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := 50
	offset := 0

	if limitStr != "" {
		if v, err := strconv.Atoi(limitStr); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}
	if offsetStr != "" {
		if v, err := strconv.Atoi(offsetStr); err == nil && v >= 0 {
			offset = v
		}
	}

	actorStr := r.URL.Query().Get("user_id")
	pathFilter := r.URL.Query().Get("path")

	var actorUserID int64
	if actorStr != "" {
		if v, err := strconv.Atoi(actorStr); err == nil {
			actorUserID = int64(v)
		}
	}

	var activities []db.Activity
	var err error
	if actorStr != "" || pathFilter != "" {
		activities, err = h.Database.GetActivityCategoryFor(userID, actorUserID, pathFilter, limit, offset, r.URL.Query().Get("type"))
	} else {
		activities, err = h.Database.GetActivityCategory(userID, limit, offset, r.URL.Query().Get("type"))
	}
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	if activities == nil {
		activities = []db.Activity{}
	}

	unread, _ := h.Database.GetUnreadCount(userID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"activities": activities,
		"unread":     unread,
	})
}

func (h *ActivityHandler) handleMarkSeen(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		All         bool    `json:"all"`
		ActivityIDs []int64 `json:"activity_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.All {
		if err := h.Database.MarkAllAsSeen(userID); err != nil {
			http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
			return
		}
	} else if len(req.ActivityIDs) > 0 {
		if err := h.Database.MarkAsSeen(userID, req.ActivityIDs); err != nil {
			http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
			return
		}
	}

	unread, _ := h.Database.GetUnreadCount(userID)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "marked as seen",
		"unread":  unread,
	})
}
