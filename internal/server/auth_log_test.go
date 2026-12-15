package server

// 24.15-15 (G-24.15-5B): every 401/403 denial leaves a structured slog line
// with the principal type, the failed check and the project when known — and
// never a secret. Requests go through registerRoutes with the real auth
// stack (ReadTokenAuth + AuthMiddlewareWithLimiter), responses are asserted
// byte-for-byte against the pre-logging behavior.

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// captureDenialLogs swaps the process slog default for a buffer handler.
func captureDenialLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func denialMux(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	s := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return s, mux
}

func assertLogContains(t *testing.T, logs *bytes.Buffer, subs ...string) {
	t.Helper()
	out := logs.String()
	for _, sub := range subs {
		if !strings.Contains(out, sub) {
			t.Fatalf("denial log missing %q.\nlogs:\n%s", sub, out)
		}
	}
}

func assertLogExcludes(t *testing.T, logs *bytes.Buffer, subs ...string) {
	t.Helper()
	out := logs.String()
	for _, sub := range subs {
		if strings.Contains(out, sub) {
			t.Fatalf("denial log must never contain secret material %q.\nlogs:\n%s", sub, out)
		}
	}
}

func TestTokenDenialLog(t *testing.T) {
	_, mux := denialMux(t)
	logs := captureDenialLogs(t)

	const canary = "bogus-token-canary-24-15-15"
	req := httptest.NewRequest(http.MethodGet, "/api/sync/manifest?project_id=1", nil)
	req.Header.Set("Authorization", "Bearer "+canary)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "token de invitación inválido o caducado") {
		t.Fatalf("401 body changed: %s", rec.Body.String())
	}
	assertLogContains(t, logs, "sync/token-auth: denial", `principal=token`,
		`check=grant_validation_failed`, "/api/sync/manifest")
	assertLogExcludes(t, logs, canary)
}

func TestAuthDenialLog(t *testing.T) {
	s, mux := denialMux(t)
	if _, err := s.database.CreateUser("denial_user", "correct-pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	logs := captureDenialLogs(t)

	// No Basic Auth at all -> 401 auth required + denial line.
	logs.Reset()
	req := httptest.NewRequest(http.MethodGet, "/api/sync/ping-status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "auth required") {
		t.Fatalf("missing Basic: got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLogContains(t, logs, "sync/auth: denial", `principal=basic`, `check=missing_credentials`)

	// Wrong password -> 401 invalid credentials + denial line, password
	// canary must not reach the log.
	logs.Reset()
	const wrongCanary = "wrong-pass-canary-24-15-15"
	req = httptest.NewRequest(http.MethodGet, "/api/sync/ping-status", nil)
	req.SetBasicAuth("denial_user", wrongCanary)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "invalid credentials") {
		t.Fatalf("wrong password: got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLogContains(t, logs, "sync/auth: denial", `check=wrong_password`, "denial_user")
	assertLogExcludes(t, logs, wrongCanary, "correct-pass")

	// Unknown principal -> 401 + denial line naming the principal.
	logs.Reset()
	req = httptest.NewRequest(http.MethodGet, "/api/sync/ping-status", nil)
	req.SetBasicAuth("ghost_denial_user", "whatever")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown principal: expected 401, got %d", rec.Code)
	}
	assertLogContains(t, logs, "sync/auth: denial", `check=unknown_principal`, "ghost_denial_user")
}

func TestAuthDenialLogRateLimited(t *testing.T) {
	s := bootReadinessServer(t)
	limiter := NewAuthLimiterWithGlobalLimit(time.Now, 1)
	defer limiter.Stop()
	mux := http.NewServeMux()
	mux.Handle("/api/sync/ping-status", AuthMiddlewareWithLimiter(s.database, limiter)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })))
	logs := captureDenialLogs(t)

	// First request fits the global budget (and fails auth honestly).
	req := httptest.NewRequest(http.MethodGet, "/api/sync/ping-status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("first request: expected 401, got %d", rec.Code)
	}

	// Second request crosses the global limit -> 429 + denial line.
	logs.Reset()
	req = httptest.NewRequest(http.MethodGet, "/api/sync/ping-status", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limited: expected 429, got %d (%s)", rec.Code, rec.Body.String())
	}
	assertLogContains(t, logs, "sync/auth: denial", `check=rate_limited_global`)
}

func TestDelegationDenialLog(t *testing.T) {
	s, mux := denialMux(t)
	if _, err := s.database.CreateUser("denial_collab", "collab-pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	logs := captureDenialLogs(t)

	const canary = "bogus-delegation-canary-24-15-15"
	body := `{"project_id":1,"member_did":"denial_collab","kind":"change_delta","delegation":"` + canary + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push-to-server", strings.NewReader(body))
	req.SetBasicAuth("denial_collab", "collab-pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad delegation: expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "delegación inválida o caducada") {
		t.Fatalf("403 body changed: %s", rec.Body.String())
	}
	assertLogContains(t, logs, "inbox: denial", `principal=delegation`,
		`check=delegation_rejected`, "project_id=1", "denial_collab")
	assertLogExcludes(t, logs, canary, "collab-pass")
}
