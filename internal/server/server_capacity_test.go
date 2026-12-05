package server

// Phase 23.15 plan 04 — server custodian: single admission and global capacity
// with a persistent warning (never a rejection), D-15..D-18.
//
// Every HTTP assertion goes through a real mux and the real gate cookie
// (gateSessionCookie/gateCookieName), because a handler called directly can
// hide a 404/401 (CLAUDE.md invariant).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// capacityGateMux registers the routes behind a gate that validates the REAL
// gate cookie but injects the given user id. Production GateMiddleware always
// injects the operator, so a collaborator session can only be exercised by
// overriding that context value here.
func capacityGateMux(t *testing.T, srv *Server, userID int64) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, userID))
		})
	}
	mux.Handle("/api/server/capacity", guard(http.HandlerFunc(srv.handleServerCapacity)))
	mux.Handle("/api/projects", guard(srv.projects))
	return mux
}

func capacityTestServer(t *testing.T) (*Server, int64, int64, string) {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("collab_one", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()
	if err := srv.database.SetSetting("server_data_dir", dataRoot); err != nil {
		t.Fatal(err)
	}
	return srv, op.ID, collab.ID, dataRoot
}

// TestServerCapacity is the mux+auth contract for the global capacity endpoint:
// 401 without cookie, 403 for a collaborator, 200 for the operator with the
// capacity_warning/can_host fields, and a persistent warning (status 200, never
// a 4xx rejection) once capacity is exhausted.
func TestServerCapacity(t *testing.T) {
	srv, opID, collabID, dataRoot := capacityTestServer(t)

	realMux := http.NewServeMux()
	if err := srv.registerRoutes(realMux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// 1. No cookie -> 401 through the real gateMW.
	rec := httptest.NewRecorder()
	realMux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/server/capacity", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("capacity without cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Operator cookie -> 200 with the capability fields.
	req := httptest.NewRequest("GET", "/api/server/capacity", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	realMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("capacity with operator cookie: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var info serverCapacityInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("invalid capacity JSON: %v (%s)", err, rec.Body.String())
	}
	if info.CapacityWarning {
		t.Fatalf("fresh server must not warn: %+v", info)
	}
	if !info.CanHost {
		t.Fatalf("fresh server must allow hosting: %+v", info)
	}

	// 3. Collaborator session (valid gate cookie, non-operator user) -> 403.
	collabMux := capacityGateMux(t, srv, collabID)
	req = httptest.NewRequest("GET", "/api/server/capacity", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	collabMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("capacity as collaborator: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. Exhaust capacity: limit 1, two hosted projects + staging. The response
	// must still be 200 with capacity_warning=true / can_host=false.
	if err := srv.database.SetSetting("server_capacity_projects", "1"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hosted-a", "hosted-b"} {
		if _, err := srv.database.CreateProject(name, "", filepath.Join(dataRoot, "storage", "projects", name), opID); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dataRoot, "temp", "espejosync-staging", "77"), 0o755); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest("GET", "/api/server/capacity", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	realMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("over-capacity response must be 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	info = serverCapacityInfo{}
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("invalid over-capacity JSON: %v (%s)", err, rec.Body.String())
	}
	if !info.CapacityWarning || info.CanHost {
		t.Fatalf("over-capacity must warn and disallow hosting: %+v", info)
	}
	if info.Used < 3 {
		t.Fatalf("used must count projects + staging (>=3), got %d: %+v", info.Used, info)
	}
	if info.Message == "" {
		t.Fatal("persistent warning message must be present when over capacity")
	}
	if strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("over-capacity response must not carry a rejection code: %s", rec.Body.String())
	}

	// 5. Only the operator may change the setting.
	post := httptest.NewRequest("POST", "/api/server/capacity", strings.NewReader(`{"projects":5}`))
	post.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	collabMux.ServeHTTP(rec, post)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("capacity POST as collaborator: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	post = httptest.NewRequest("POST", "/api/server/capacity", strings.NewReader(`{"projects":5}`))
	post.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec = httptest.NewRecorder()
	realMux.ServeHTTP(rec, post)
	if rec.Code != http.StatusOK {
		t.Fatalf("capacity POST as operator: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if v, _ := srv.database.GetSetting("server_capacity_projects"); v != "5" {
		t.Fatalf("capacity setting = %q, want 5", v)
	}
}

// TestServerAdmissionSingleDecision documents D-15/D-16: admission is decided
// once when the connection is accepted; an accepted DID may host any number of
// projects and capacity never re-asks admission. An unknown DID stays pending.
func TestServerAdmissionSingleDecision(t *testing.T) {
	srv, opID, _, _ := capacityTestServer(t)

	ident, err := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	if err != nil || ident == nil {
		t.Fatalf("identity: %v", err)
	}
	acceptedDID := ident.UserID
	if _, err := srv.database.UpsertContactByDID(opID, acceptedDID, "Alicia", "", "http://127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.MarkContactVerified(opID, acceptedDID); err != nil {
		t.Fatal(err)
	}

	// The same accepted DID may auto-host project after project, with no new
	// per-project admission decision.
	for i := 0; i < 2; i++ {
		got, ok := srv.network.autoHostOperator(acceptedDID)
		if !ok || got != opID {
			t.Fatalf("accepted DID auto-host attempt %d: got (%d,%v), want (%d,true)", i, got, ok, opID)
		}
	}
	// An unknown DID is never admitted.
	if _, ok := srv.network.autoHostOperator("did:ed25519:unknownstranger"); ok {
		t.Fatal("unknown DID must not be admitted")
	}
	// Capacity is advisory: an exhausted quota does not revoke admission.
	if err := srv.database.SetSetting("server_capacity_projects", "1"); err != nil {
		t.Fatal(err)
	}
	if got, ok := srv.network.autoHostOperator(acceptedDID); !ok || got != opID {
		t.Fatalf("admission must survive capacity warning: got (%d,%v)", got, ok)
	}
}
