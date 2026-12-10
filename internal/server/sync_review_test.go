package server

// Phase 24.3-03 (C-13 / D-24.3-02): /api/sync/review becomes POST-only and no
// longer auto-reverts. Every assertion goes through a real mux and the real gate
// cookie (registerRoutes + gateSessionCookie + gateCookieName); handlers are
// never called directly, so a hidden 404/401 cannot pass (CLAUDE.md invariant).
// reqWithUser-style context injection is NOT used; a real signed gate cookie is.

import (
	"bytes"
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

// TestMutatingRoutesRejectGet: every audited state-changing route rejects GET
// with 405; no GET applies a change.
func TestMutatingRoutesRejectGet(t *testing.T) {
	_, mux, cookie, _ := reviewTestServer(t)

	routes := []string{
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


