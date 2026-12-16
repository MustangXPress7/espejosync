package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func betaSurfaceMux(t *testing.T) (*http.ServeMux, string) {
	t.Helper()
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return mux, cookie
}

func TestBetaQuotaTombstoneThroughMux(t *testing.T) {
	mux, cookie := betaSurfaceMux(t)

	// Unauthenticated request must hit the gate, not the tombstone handler.
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/api/projects/quota?project_id=1", nil)
	recNoAuth := httptest.NewRecorder()
	mux.ServeHTTP(recNoAuth, reqNoAuth)
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("quota without gate cookie: got %d, want 401 (%s)", recNoAuth.Code, recNoAuth.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/projects/quota?project_id=1", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone {
		t.Fatalf("quota with gate cookie: got %d, want 410 (%s)", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("quota response is not JSON: %v (%s)", err, rec.Body.String())
	}
	if body["error"] == nil || !strings.Contains(body["error"].(string), "cuotas") {
		t.Fatalf("quota tombstone error = %v, want cuotas message", body["error"])
	}
	if body["hint"] == nil || body["hint"] == "" {
		t.Fatalf("quota tombstone hint missing: %v", body)
	}
}

func TestLiveNetworkRoutesThroughMuxAuthBoundary(t *testing.T) {
	mux, cookie := betaSurfaceMux(t)

	for _, path := range []string{"/api/network/status", "/api/network/readiness"} {
		t.Run(path+"/unauth", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s without cookie: got %d, want 401 (%s)", path, rec.Code, rec.Body.String())
			}
		})
		t.Run(path+"/auth", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s with gate cookie: got %d, want 200 (%s)", path, rec.Code, rec.Body.String())
			}
			var body map[string]interface{}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s response is not JSON: %v (%s)", path, err, rec.Body.String())
			}
		})
	}
}

func TestRetiredTunnelActionDoesNotPanicThroughMux(t *testing.T) {
	mux, cookie := betaSurfaceMux(t)

	// Retired tunnel action must not reach a deleted tunnel implementation.
	// Natural 400/404/405 from the pruned handler is acceptable.
	req := httptest.NewRequest(http.MethodPost, "/api/network?action=internet", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	switch rec.Code {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed:
		// acceptable natural result from pruned handler
	default:
		t.Fatalf("retired tunnel action: got %d, want natural 400/404/405 (body: %s)", rec.Code, rec.Body.String())
	}
	// Must not be a 200 "started" style response.
	if rec.Code == http.StatusOK {
		t.Fatalf("retired tunnel action unexpectedly returned 200: %s", rec.Body.String())
	}
}
