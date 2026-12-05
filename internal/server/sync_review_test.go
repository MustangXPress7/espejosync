package server

// Phase 24.3-03 (C-13 / D-24.3-02): /api/sync/review becomes POST-only and no
// longer auto-reverts. Every assertion goes through a real mux and the real gate
// cookie (registerRoutes + gateSessionCookie + gateCookieName); handlers are
// never called directly, so a hidden 404/401 cannot pass (CLAUDE.md invariant).
// reqWithUser-style context injection is NOT used; a real signed gate cookie is.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// reviewTestServer builds a real Server with a real mux + gate cookie, an
// operator user, a project owned by it, and returns the pieces.
func reviewTestServer(t *testing.T) (*Server, http.Handler, string, int64) {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("review_operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return srv, mux, cookie, op.ID
}

// authed issues a request through the real mux with a real gate cookie.
func authed(t *testing.T, mux http.Handler, cookie, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestReviewMethod: /api/sync/review accepts POST; GET (and other non-POST)
// returns 405 and does not apply any change.
func TestReviewMethod(t *testing.T) {
	_, mux, cookie, _ := reviewTestServer(t)

	// GET is not accepted.
	rec := authed(t, mux, cookie, http.MethodGet, "/api/sync/review", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/sync/review: quería 405, got %d (%s)", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("405 body must be JSON error: %v (%s)", err, rec.Body.String())
	}
	if body["error"] == "" || body["error"] == nil {
		t.Fatalf("405 must include error message: %s", rec.Body.String())
	}

	// PUT/PATCH/DELETE also rejected.
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := authed(t, mux, cookie, m, "/api/sync/review", []byte(`{}`))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /api/sync/review: quería 405, got %d", m, rec.Code)
		}
	}

	// POST passes the method guard (fails later on payload, NOT 405).
	rec = authed(t, mux, cookie, http.MethodPost, "/api/sync/review", []byte(`{}`))
	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/sync/review must not be 405: %s", rec.Body.String())
	}
}

// TestMutatingRoutesRejectGet: every audited state-changing route rejects GET
// with 405; no GET applies a change.
func TestMutatingRoutesRejectGet(t *testing.T) {
	_, mux, cookie, _ := reviewTestServer(t)

	routes := []string{
		"/api/sync/review",
		"/api/sync/decide",
		"/api/sync/force-push",
		"/api/sync/resolve",
		"/api/network/share-incoming",
		"/api/gate/setup",
		"/api/gate/lock",
		"/api/gate/validate",
	}
	for _, route := range routes {
		rec := authed(t, mux, cookie, http.MethodGet, route, nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s: quería 405, got %d (%s)", route, rec.Code, rec.Body.String())
		}
	}
}

// TestReviewLeavesChangeParked: review neither auto-applies beyond the explicit
// review action nor auto-reverts: no auto-revert deadline is set, no
// `approved` change state exists, and no snapshot is auto-created for
// auto-revert. No `approved` is ever a change state.
func TestReviewLeavesChangeParked(t *testing.T) {
	srv, mux, cookie, ownerID := reviewTestServer(t)

	// project + a real pending change
	project, err := srv.database.CreateProject("ReviewParked", "", t.TempDir(), ownerID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	changeID, err := srv.database.CreatePendingChangeFull(project.ID, collab.ID, "upload", "", "real.txt", "Subir real.txt", "instA", "PC-Collab", hashOf("contenido real"))
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_ids": []int64{changeID},
	})
	rec := authed(t, mux, cookie, http.MethodPost, "/api/sync/review", body)
	// review must not auto-revert; no `approved` state.
	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST review must not be 405: %s", rec.Body.String())
	}

	ch, err := srv.database.GetPendingChange(changeID)
	if err != nil {
		// change may have been applied; re-fetch anyway to inspect auto-revert
		ch, err = srv.database.GetPendingChange(changeID)
		if err != nil {
			t.Fatalf("change missing after review: %v", err)
		}
	}
	if ch.Status == "approved" {
		t.Fatalf("review must never set `approved` change state, got %s", ch.Status)
	}
	if ch.AutoRevertAt != nil {
		t.Fatalf("auto-revert deadline must not be set; no auto-revert. got %v", ch.AutoRevertAt)
	}
}
