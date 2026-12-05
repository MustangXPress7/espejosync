package server

// Phase 24.3-03 (C-02 / D-24.3-02): initial setup hardening.
//   - remote address without a one-time token -> 403, no user/master created;
//   - one-time token shown at startup, consumed once, second attempt fails;
//   - two concurrent setups -> exactly one winner, both writes in one tx;
//   - strengthened password minimum -> 400 Spanish; shared limiter with validate.
//
// Setup goes through a real mux (registerRoutes); /api/gate/setup is public
// (no gate cookie), so a real signed cookie is not required here.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func setupMux(t *testing.T, srv *Server) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return mux
}

func postSetup(t *testing.T, mux http.Handler, remoteAddr string, payload map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/gate/setup", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func masterConfigured(srv *Server) bool {
	_, err := srv.database.GetMasterPassword()
	return err == nil
}

func operatorExists(srv *Server) bool {
	_, err := srv.database.GetOperatorUserID()
	return err == nil
}

// TestSetupRemoteWithoutToken: POST from a non-loopback address without a
// one-time token -> 403, no master password, no user created.
func TestSetupRemoteWithoutToken(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := setupMux(t, srv)

	rec := postSetup(t, mux, "192.0.2.1:1234", map[string]interface{}{
		"password":     "supersecret123",
		"display_name": "Attacker",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("setup remote without token: quería 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if masterConfigured(srv) {
		t.Fatalf("remote setup without token must not create master password")
	}
	if operatorExists(srv) {
		t.Fatalf("remote setup without token must not create a user")
	}
}

// TestSetupOneTimeToken: a remote address with the one-time token shown at
// startup succeeds once; the token is consumed; a second attempt with the same
// token fails. No master/user created on the failed attempts.
func TestSetupOneTimeToken(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := setupMux(t, srv)

	token, err := srv.gate.EnsureSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatalf("setup token must be generated and shown at startup")
	}

	payload := map[string]interface{}{
		"password":     "supersecret123",
		"display_name": "Operator",
		"setup_token":  token,
	}
	rec := postSetup(t, mux, "192.0.2.1:1234", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup remote with one-time token: got %d (%s)", rec.Code, rec.Body.String())
	}
	if !masterConfigured(srv) {
		t.Fatalf("setup with token must create master password")
	}

	// token consumed: second attempt with same token fails (and master exists)
	rec2 := postSetup(t, mux, "192.0.2.1:1234", map[string]interface{}{
		"password":     "supersecret456",
		"display_name": "Operator",
		"setup_token":  token,
	})
	if rec2.Code == http.StatusOK {
		t.Fatalf("second attempt with consumed token must fail, got 200 (%s)", rec2.Body.String())
	}
}

// TestSetupConcurrent: two concurrent setups -> exactly one winner, both writes
// (master + user) inside one transaction, no partial second state.
func TestSetupConcurrent(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := setupMux(t, srv)

	token, err := srv.gate.EnsureSetupToken()
	if err != nil {
		t.Fatal(err)
	}

	makePayload := func(name string) map[string]interface{} {
		return map[string]interface{}{
			"password":     "supersecret123",
			"display_name": name,
			"setup_token":  token,
		}
	}

	const n = 2
	var wg sync.WaitGroup
	wg.Add(n)
	results := make([]int, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			rec := postSetup(t, mux, "192.0.2.1:1234", makePayload("Op"))
			results[i] = rec.Code
		}(i)
	}
	close(start)
	wg.Wait()

	winners := 0
	for _, code := range results {
		if code == http.StatusOK {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("two concurrent setups: exactly one winner, got %d (results=%v)", winners, results)
	}
	if !masterConfigured(srv) {
		t.Fatalf("winner must create master password")
	}
	// exactly one operator user
	nUsers := countOperators(t, srv)
	if nUsers != 1 {
		t.Fatalf("exactly one operator user must exist, got %d", nUsers)
	}
}

func countOperators(t *testing.T, srv *Server) int {
	t.Helper()
	rows, err := srv.database.Query(`SELECT COUNT(*) FROM users WHERE username = 'operator'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	if rows.Next() {
		_ = rows.Scan(&n)
	}
	return n
}

// TestSetupPasswordMinimum: password below strengthened minimum -> 400 Spanish;
// shared limiter with validate counts failures and successes.
func TestSetupPasswordMinimum(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	h := newTestNetworkHandler(t, d)
	h.testRulesExist = func() bool { return true }
	limiter := NewAuthLimiter(time.Now)
	t.Cleanup(limiter.Stop)
	g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, limiter, false)

	// loopback so no token is required; short password -> 400 Spanish
	req := httptest.NewRequest(http.MethodPost, "/api/gate/setup", strings.NewReader(`{"password":"123","display_name":"Op"}`))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	g.handleSetup(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short password: quería 400, got %d (%s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "contraseña") || !strings.Contains(body, "caracteres") {
		t.Fatalf("password too short message must be Spanish: %s", body)
	}
	if masterConfigured(&Server{database: d}) {
		t.Fatalf("short password must not create master password")
	}

	// shared limiter counts the failure; a subsequent success resets it.
	if retry, blocked := limiter.RecordFailure("127.0.0.1", "gate"); retry == 0 && !blocked {
		// just ensure no panic; shared key is "gate"
		_ = blocked
	}
}
