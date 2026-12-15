package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"espejosync/internal/db"
)

type AdminHandler struct {
	Database *db.Database
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.Database.ListUsers()
	if err != nil {
		http.Error(w, `{"error":"failed to list users"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(users)
}

func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		QuotaGB  int    `json:"quota_gb"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Username == "" || req.Password == "" {
		http.Error(w, `{"error":"username and password required"}`, http.StatusBadRequest)
		return
	}

	quotaBytes := int64(req.QuotaGB) * 1073741824
	if quotaBytes == 0 {
		quotaBytes = 107374182400
	}

	user, err := h.Database.CreateUser(req.Username, req.Password, "user", quotaBytes)
	if err != nil {
		http.Error(w, `{"error":"failed to create user"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(user)
}

func (h *AdminHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		Password string `json:"password"`
		QuotaGB  int    `json:"quota_gb"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	quotaBytes := int64(req.QuotaGB) * 1073741824
	if err := h.Database.UpdateUser(id, req.Password, "user", quotaBytes); err != nil {
		http.Error(w, `{"error":"failed to update user"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "user updated"})
}

func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid user id"}`, http.StatusBadRequest)
		return
	}

	// SC3 (INV-11): only the operator may delete another user; nobody can
	// delete their own account or the operator account through this
	// endpoint. Order matters: when the operator targets themself the
	// self-delete refusal fires first.
	caller := GetUserID(r)
	operatorID, _ := h.Database.GetOperatorUserID()
	if caller != 0 && id == caller {
		http.Error(w, `{"error":"no puedes eliminar tu propia cuenta"}`, http.StatusBadRequest)
		return
	}
	if operatorID != 0 && id == operatorID {
		http.Error(w, `{"error":"no se puede eliminar la cuenta del operador"}`, http.StatusForbidden)
		return
	}
	if operatorID == 0 || caller != operatorID {
		http.Error(w, `{"error":"solo el operador puede eliminar usuarios"}`, http.StatusForbidden)
		return
	}

	if err := h.Database.DeleteUser(id); err != nil {
		http.Error(w, `{"error":"failed to delete user"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "user deleted"})
}

// GrantServerAdmin delegates server-admin rights to target user. Operator-only
// (enforced by database.GrantServerAdmin). T-23-01: caller == operator.
func (h *AdminHandler) GrantServerAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	caller := GetUserID(r)
	if err := h.Database.GrantServerAdmin(caller, req.UserID); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "granted"})
}

// RevokeServerAdmin revokes server-admin rights from target user. Operator-only;
// the operator cannot revoke themselves (enforced by database.RevokeServerAdmin).
func (h *AdminHandler) RevokeServerAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	caller := GetUserID(r)
	if err := h.Database.RevokeServerAdmin(caller, req.UserID); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "revoked"})
}

func (h *AdminHandler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetFolder string `json:"target_folder"`
		ExpiresDays  int    `json:"expires_days"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.ExpiresDays == 0 {
		req.ExpiresDays = 7
	}

	createdBy := GetUserID(r)
	expiresAt := time.Now().AddDate(0, 0, req.ExpiresDays)

	invite, err := h.Database.CreateInviteToken(createdBy, req.TargetFolder, expiresAt)
	if err != nil {
		http.Error(w, `{"error":"failed to create invite"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(invite)
}

func (h *AdminHandler) ListInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := h.Database.ListInviteTokens()
	if err != nil {
		http.Error(w, `{"error":"failed to list invites"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(invites)
}
