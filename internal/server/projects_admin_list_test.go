package server

// Tests for 24.15-08 Task 3 (G-24.15-3d rerun test 3, S2): on the custodian,
// GET /api/projects must return hosted projects to the server_admin
// operator so the transfer panel seeds (and polls) their ids, while the
// owner/member filter stays intact for every non-admin caller. All reads
// go through the real mux + gate cookie (GateMiddleware injects the
// operator user id, exactly as in production).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func listProjectIDs(t *testing.T, srv *Server) []int64 {
	t.Helper()
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/projects", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/projects: got %d (%s)", rec.Code, rec.Body.String())
	}
	var projects []struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &projects); err != nil {
		t.Fatalf("GET /api/projects bad JSON: %v (%s)", err, rec.Body.String())
	}
	ids := make([]int64, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
}

// TestProjectsListServerAdminSeesHostedProject: a project owned by user B
// is returned to the server_admin operator (gate caller = operator).
func TestProjectsListServerAdminSeesHostedProject(t *testing.T) {
	srv := bootReadinessServer(t)
	d := srv.database

	operator, err := d.CreateUser("operator-admin", "pass-operator", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", operator.ID)); err != nil {
		t.Fatal(err)
	}
	if !d.IsServerAdmin(operator.ID) {
		t.Fatal("fixture broken: operator must be server admin")
	}
	owner, err := d.CreateUser("hosted-owner", "pass-owner", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("alojado", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	ids := listProjectIDs(t, srv)
	found := false
	for _, id := range ids {
		if id == project.ID {
			found = true
		}
	}
	if !found {
		t.Errorf("server_admin operator GET /api/projects ids=%v, want hosted project %d present", ids, project.ID)
	}
}

// TestProjectsListNonAdminKeepsOwnerFilter: with no operator configured the
// gate fallback caller (user 1) is not a server admin, and a project owned
// by somebody else (not a member either) stays filtered out.
func TestProjectsListNonAdminKeepsOwnerFilter(t *testing.T) {
	srv := bootReadinessServer(t)
	d := srv.database

	caller, err := d.CreateUser("plain-caller", "pass-caller", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if caller.ID != 1 {
		t.Fatalf("fixture broken: gate fallback caller id=%d, want 1", caller.ID)
	}
	if d.IsServerAdmin(caller.ID) {
		t.Fatal("fixture broken: fallback caller must NOT be server admin")
	}
	owner, err := d.CreateUser("other-owner", "pass-owner", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("ajeno", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	ids := listProjectIDs(t, srv)
	for _, id := range ids {
		if id == project.ID {
			t.Errorf("non-admin non-member GET /api/projects ids=%v, want hosted project %d filtered out", ids, project.ID)
		}
	}
}
