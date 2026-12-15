package server

// SC3 Task 3 — dead-button fences through the real mux and the real gate
// cookie (DeleteUser guard + backups payload workspace_copies split).
// The guard validates the REAL gate cookie and injects the caller id,
// mirroring capacityGateMux: production GateMiddleware always injects
// the operator, so a non-operator caller can only be exercised this way.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"espejosync/internal/db"
)

func sc3DeadButtonsMux(t *testing.T, srv *Server, callerID int64) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, callerID))
		})
	}
	mux.Handle("/api/users/delete", guard(http.HandlerFunc(srv.admin.DeleteUser)))
	mux.Handle("/api/remote-projects/backups", guard(http.HandlerFunc(srv.handleRemoteProjectBackups)))
	return mux
}

func sc3GateCookie(t *testing.T, srv *Server) *http.Cookie {
	t.Helper()
	v, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: gateCookieName, Value: v}
}

func sc3DeadButtonsRig(t *testing.T) (*Server, int64, int64, int64) {
	t.Helper()
	srv, opID, collabID, _ := capacityTestServer(t)
	victim, err := srv.database.CreateUser("victim_user", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	return srv, opID, collabID, victim.ID
}

func sc3DeleteUserCall(t *testing.T, srv *Server, callerID, targetID int64) *httptest.ResponseRecorder {
	t.Helper()
	mux := sc3DeadButtonsMux(t, srv, callerID)
	req := httptest.NewRequest("DELETE", fmt.Sprintf("/api/users/delete?id=%d", targetID), nil)
	req.AddCookie(sc3GateCookie(t, srv))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func sc3UserExists(t *testing.T, srv *Server, id int64) bool {
	t.Helper()
	_, err := srv.database.GetUserByID(id)
	return err == nil
}

func TestSc3DeleteUserNonOperatorForbidden(t *testing.T) {
	srv, _, collabID, victimID := sc3DeadButtonsRig(t)
	rec := sc3DeleteUserCall(t, srv, collabID, victimID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-operator delete: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "solo el operador") {
		t.Fatalf("non-operator delete: want Spanish operator error, got %s", rec.Body.String())
	}
	if !sc3UserExists(t, srv, victimID) {
		t.Fatalf("non-operator delete removed the target row")
	}
	if !sc3UserExists(t, srv, collabID) {
		t.Fatalf("non-operator delete removed the caller row")
	}
}

func TestSc3DeleteUserOperatorDeletesNormal(t *testing.T) {
	srv, opID, _, victimID := sc3DeadButtonsRig(t)
	rec := sc3DeleteUserCall(t, srv, opID, victimID)
	if rec.Code != http.StatusOK {
		t.Fatalf("operator delete: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if sc3UserExists(t, srv, victimID) {
		t.Fatalf("operator delete left the target row in place")
	}
}

func TestSc3DeleteUserSelfRefused(t *testing.T) {
	srv, opID, collabID, _ := sc3DeadButtonsRig(t)
	for _, caller := range []int64{opID, collabID} {
		rec := sc3DeleteUserCall(t, srv, caller, caller)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
			t.Fatalf("self delete (caller %d): want 400/403, got %d (%s)", caller, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "propia cuenta") {
			t.Fatalf("self delete (caller %d): want self-refusal message, got %s", caller, rec.Body.String())
		}
		if !sc3UserExists(t, srv, caller) {
			t.Fatalf("self delete (caller %d) removed the row", caller)
		}
	}
}

func TestSc3DeleteUserOperatorRefused(t *testing.T) {
	srv, opID, collabID, _ := sc3DeadButtonsRig(t)
	rec := sc3DeleteUserCall(t, srv, collabID, opID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("delete operator account: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "cuenta del operador") {
		t.Fatalf("delete operator account: want operator-row message, got %s", rec.Body.String())
	}
	if !sc3UserExists(t, srv, opID) {
		t.Fatalf("delete operator account removed the operator row")
	}
}

func TestSc3BackupsPayloadCarriesWorkspaceCopies(t *testing.T) {
	srv, opID, _, _ := sc3DeadButtonsRig(t)
	if err := srv.database.AddRemoteProject("http://127.0.0.1:9", "proj", 77, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProjectByProjectID(77)
	if err != nil {
		t.Fatal(err)
	}
	cancelID, err := srv.database.CreateLocalBackup(int64(rp.ID), "scene.prproj", ".espejosync/backups/copia-scene", "proyecto", "cancel", 12, nil)
	if err != nil {
		t.Fatal(err)
	}
	overwriteID, err := srv.database.CreateLocalBackup(int64(rp.ID), "clip.mp4", ".espejosync/backups/clip-old", "recurso", "overwrite", 34, nil)
	if err != nil {
		t.Fatal(err)
	}

	mux := sc3DeadButtonsMux(t, srv, opID)
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/remote-projects/backups?id=%d", rp.ID), nil)
	req.AddCookie(sc3GateCookie(t, srv))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("backups payload: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var payload struct {
		Backups         []db.LocalBackup `json:"backups"`
		WorkspaceCopies []db.LocalBackup `json:"workspace_copies"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("backups payload: invalid JSON %v (%s)", err, rec.Body.String())
	}
	if len(payload.WorkspaceCopies) != 1 || payload.WorkspaceCopies[0].ID != cancelID ||
		payload.WorkspaceCopies[0].OriginalPath != "scene.prproj" || payload.WorkspaceCopies[0].Decision != "cancel" {
		t.Fatalf("workspace_copies: want exactly the cancel Copia %d, got %+v", cancelID, payload.WorkspaceCopies)
	}
	if len(payload.Backups) != 1 || payload.Backups[0].ID != overwriteID || payload.Backups[0].Decision != "overwrite" {
		t.Fatalf("backups: want exactly the overwrite row %d, got %+v", overwriteID, payload.Backups)
	}
}
