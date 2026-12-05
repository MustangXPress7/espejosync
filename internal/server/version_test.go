package server

// /api/version is public by design (D-24-07): monitoring probes and the tray
// menu read the build version without a gate cookie. This test drives the real
// route table so a missing or mis-gated registration cannot hide here.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestVersion asserts the single beta version literal reaches clients through
// the existing /api/version route with no new endpoint and no authentication.
func TestVersion(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// No gate cookie: the version endpoint must stay unauthenticated.
	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/version without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"version":"beta 0.1.0"`) {
		t.Fatalf("expected the beta version literal in the payload, got %s", rec.Body.String())
	}
}
