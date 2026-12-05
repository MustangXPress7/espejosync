package server

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestAuthLimiterTracer exercises the tracer happy path:
// create limiter with fake clock, simulate Basic Auth failure/success cycle
// via AuthMiddlewareWithLimiter, assert 429 + Retry-After on threshold,
// assert success resets counter.
func TestAuthLimiterTracer(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	// Create a test user
	_, err := d.CreateUser("testuser", "password123", "user", 0)
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	handler := AuthMiddlewareWithLimiter(d, limiter)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	wrapped := handler(next)

	// Helper to make a request with Basic Auth
	makeReq := func(user, pass string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/sync/push", strings.NewReader("{}"))
		req.Header.Set("Authorization", "Basic "+basicAuth(user, pass))
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		return rec
	}

	// Initial state: 0 failures
	rec := makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on first failure, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on first failure")
	}

	// 2nd failure
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on second failure, got %d", rec.Code)
	}

	// 3rd failure
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on third failure, got %d", rec.Code)
	}

	// 4th failure
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on fourth failure, got %d", rec.Code)
	}

	// 5th failure - should be blocked with 429
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on fifth failure (threshold), got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429 response")
	}

	// Success should reset the counter
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "password123")
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 on success after block, got %d: %s", rec.Code, rec.Body.String())
	}

	// Now failures should work again (counter reset)
	now = now.Add(time.Minute)
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 after success reset, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header after reset")
	}
}

// TestAuthLimiterGlobalLimit tests the loose global per-IP limit.
func TestAuthLimiterGlobalLimit(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	// Create multiple test users
	for i := 0; i < 35; i++ {
		username := fmt.Sprintf("user%d", i)
		_, err := d.CreateUser(username, "pass", "user", 0)
		if err != nil {
			t.Fatalf("failed to create test user %d: %v", i, err)
		}
	}

	handler := AuthMiddlewareWithLimiter(d, limiter)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := handler(next)

	makeReq := func(user, pass string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/sync/push", strings.NewReader("{}"))
		req.Header.Set("Authorization", "Basic "+basicAuth(user, pass))
		req.RemoteAddr = "10.0.0.50:12345"
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		return rec
	}

	// Make 30 failures across different users (all from same IP) within the same window
	for i := 0; i < 30; i++ {
		// Advance by 10 seconds each to stay within 15-minute window
		now = now.Add(10 * time.Second)
		rec := makeReq(fmt.Sprintf("user%d", i), "wrongpass")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("request %d: expected 401, got %d", i, rec.Code)
		}
	}

	// 31st request from same IP should be globally blocked (429)
	now = now.Add(10 * time.Second)
	rec := makeReq("user0", "wrongpass")
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on global limit (31st request), got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on global 429")
	}
}

// TestAuthLimiterSuccessReset tests that RecordSuccess resets the failure counter.
func TestAuthLimiterSuccessReset(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// Record 3 failures
	for i := 0; i < 3; i++ {
		retryAfter, blocked := limiter.RecordFailure("192.168.1.1", "user1")
		if blocked {
			t.Errorf("failure %d should not be blocked yet", i+1)
		}
		if retryAfter <= 0 {
			t.Errorf("failure %d should have positive retryAfter", i+1)
		}
		now = now.Add(time.Minute)
	}

	// Record success
	limiter.RecordSuccess("192.168.1.1", "user1")

	// Next failure should be treated as first failure again
	now = now.Add(time.Minute)
	retryAfter, blocked := limiter.RecordFailure("192.168.1.1", "user1")
	if blocked {
		t.Error("failure after success should not be blocked")
	}
	// Should have the base backoff (2 minutes for 1st failure)
	if retryAfter != 120 {
		t.Errorf("expected retryAfter=120 after reset, got %d", retryAfter)
	}
}

// TestAuthLimiterWindowExpiry tests that the failure window expires.
func TestAuthLimiterWindowExpiry(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// Record 3 failures
	for i := 0; i < 3; i++ {
		limiter.RecordFailure("192.168.1.1", "user1")
		now = now.Add(time.Minute)
	}

	// Advance past the failure window
	now = now.Add(failureWindow + time.Minute)

	// Next failure should be treated as first failure (window expired)
	retryAfter, blocked := limiter.RecordFailure("192.168.1.1", "user1")
	if blocked {
		t.Error("failure after window expiry should not be blocked")
	}
	if retryAfter != 120 {
		t.Errorf("expected retryAfter=120 after window expiry, got %d", retryAfter)
	}
}

// TestAuthLimiterTTLPruning tests that expired entries are pruned.
func TestAuthLimiterTTLPruning(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// Record some failures
	limiter.RecordFailure("192.168.1.1", "user1")
	limiter.RecordFailure("192.168.1.2", "user2")
	now = now.Add(time.Minute)

	// Advance past 2*failureWindow
	now = now.Add(failureWindow * 2 + time.Minute)

	// Trigger prune manually (since the ticker won't fire in test)
	limiter.prune()

	// Verify entries are gone by checking that new failures start fresh
	retryAfter, blocked := limiter.RecordFailure("192.168.1.1", "user1")
	if blocked {
		t.Error("pruned entry should not be blocked")
	}
	if retryAfter != 120 {
		t.Errorf("expected retryAfter=120 after prune, got %d", retryAfter)
	}
}

// basicAuth creates a Basic Auth header value.
func basicAuth(username, password string) string {
	auth := username + ":" + password
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

// TestAuthMiddlewareWithLimiterErrorMessages tests unified error messages.
func TestAuthMiddlewareWithLimiterErrorMessages(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	// Create a test user
	_, err := d.CreateUser("testuser", "password123", "user", 0)
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	handler := AuthMiddlewareWithLimiter(d, limiter)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := handler(next)

	makeReq := func(user, pass string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/sync/push", strings.NewReader("{}"))
		req.Header.Set("Authorization", "Basic "+basicAuth(user, pass))
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		return rec
	}

	// Test non-existent user - should return "invalid credentials" not "invalid user"
	rec := makeReq("nonexistent", "anypass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for nonexistent user, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid credentials") {
		t.Errorf("expected 'invalid credentials' for nonexistent user, got: %s", rec.Body.String())
	}

	// Test wrong password - should return "invalid credentials" not "invalid password"
	rec = makeReq("testuser", "wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong password, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid credentials") {
		t.Errorf("expected 'invalid credentials' for wrong password, got: %s", rec.Body.String())
	}
}

// TestAuthLimiterRecordFailureReturnValues tests the return values of RecordFailure.
func TestAuthLimiterRecordFailureReturnValues(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// Failure 1: retryAfter=120 (2 min), blocked=false
	ra, blocked := limiter.RecordFailure("1.2.3.4", "user")
	if ra != 120 || blocked {
		t.Errorf("failure 1: expected (120, false), got (%d, %v)", ra, blocked)
	}
	now = now.Add(time.Minute)

	// Failure 2: retryAfter=240 (4 min), blocked=false
	ra, blocked = limiter.RecordFailure("1.2.3.4", "user")
	if ra != 240 || blocked {
		t.Errorf("failure 2: expected (240, false), got (%d, %v)", ra, blocked)
	}
	now = now.Add(time.Minute)

	// Failure 3: retryAfter=300 (5 min, capped at maxBackoff), blocked=false
	ra, blocked = limiter.RecordFailure("1.2.3.4", "user")
	if ra != 300 || blocked {
		t.Errorf("failure 3: expected (300, false), got (%d, %v)", ra, blocked)
	}
	now = now.Add(time.Minute)

	// Failure 4: retryAfter=300 (5 min, capped at maxBackoff), blocked=false
	ra, blocked = limiter.RecordFailure("1.2.3.4", "user")
	if ra != 300 || blocked {
		t.Errorf("failure 4: expected (300, false), got (%d, %v)", ra, blocked)
	}
	now = now.Add(time.Minute)

	// Failure 5: retryAfter=300 (5 min, capped), blocked=true
	ra, blocked = limiter.RecordFailure("1.2.3.4", "user")
	if ra != 300 || !blocked {
		t.Errorf("failure 5: expected (300, true), got (%d, %v)", ra, blocked)
	}
	now = now.Add(time.Minute)

	// Failure 6: still blocked, retryAfter=300 (capped)
	ra, blocked = limiter.RecordFailure("1.2.3.4", "user")
	if ra != 300 || !blocked {
		t.Errorf("failure 6: expected (300, true), got (%d, %v)", ra, blocked)
	}
}

// TestAuthLimiterConcurrency tests concurrent access to the limiter.
func TestAuthLimiterConcurrency(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				limiter.RecordFailure("192.168.1.1", "user")
				limiter.RecordSuccess("192.168.1.1", "user")
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	// Should not panic or deadlock
	retryAfter, blocked := limiter.RecordFailure("192.168.1.1", "user")
	if blocked {
		t.Error("should not be blocked after concurrent test")
	}
	if retryAfter != 120 {
		t.Errorf("expected retryAfter=120, got %d", retryAfter)
	}
}

// TestAuthMiddlewareWithLimiterContextValues tests that user context is set correctly.
func TestAuthMiddlewareWithLimiterContextValues(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	user, err := d.CreateUser("ctxuser", "password123", "user", 0)
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	handler := AuthMiddlewareWithLimiter(d, limiter)
	var capturedUser string
	var capturedUserID int64
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUser = GetUsername(r)
		capturedUserID = GetUserID(r)
		w.WriteHeader(http.StatusOK)
	})
	wrapped := handler(next)

	req := httptest.NewRequest("POST", "/api/sync/push", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Basic "+basicAuth("ctxuser", "password123"))
	req.RemoteAddr = "192.168.1.100:12345"
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if capturedUser != "ctxuser" {
		t.Errorf("expected username 'ctxuser', got '%s'", capturedUser)
	}
	if capturedUserID != user.ID {
		t.Errorf("expected userID %d, got %d", user.ID, capturedUserID)
	}
}

// TestAuthLimiterCheckGlobalReturnValues tests CheckGlobal return values.
func TestAuthLimiterCheckGlobalReturnValues(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// First 30 requests should not be blocked
	for i := 0; i < 30; i++ {
		ra, blocked := limiter.CheckGlobal("1.2.3.4")
		if blocked {
			t.Errorf("request %d: should not be blocked globally", i+1)
		}
		if ra != 0 {
			t.Errorf("request %d: expected retryAfter=0, got %d", i+1, ra)
		}
		// Advance by 10 seconds to stay within 15-minute window
		now = now.Add(10 * time.Second)
	}

	// 31st request should be blocked
	ra, blocked := limiter.CheckGlobal("1.2.3.4")
	if !blocked {
		t.Error("31st request should be blocked globally")
	}
	if ra <= 0 {
		t.Errorf("expected positive retryAfter on global block, got %d", ra)
	}
}

// TestAuthLimiterDifferentKeys tests that different (IP, user) keys are tracked separately.
func TestAuthLimiterDifferentKeys(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)

	// Fail user1 3 times
	for i := 0; i < 3; i++ {
		limiter.RecordFailure("1.2.3.4", "user1")
		now = now.Add(time.Minute)
	}

	// Fail user2 3 times
	for i := 0; i < 3; i++ {
		limiter.RecordFailure("1.2.3.4", "user2")
		now = now.Add(time.Minute)
	}

	// user1 should have 3 failures, user2 should have 3 failures
	ra1, _ := limiter.RecordFailure("1.2.3.4", "user1")
	ra2, _ := limiter.RecordFailure("1.2.3.4", "user2")

	// Both should be on failure 4 (retryAfter=300, capped at maxBackoff)
	if ra1 != 300 || ra2 != 300 {
		t.Errorf("expected both users at failure 4 (300), got user1=%d user2=%d", ra1, ra2)
	}

	// Different IP should be separate
	ra3, _ := limiter.RecordFailure("5.6.7.8", "user1")
	if ra3 != 120 {
		t.Errorf("expected different IP to start fresh (120), got %d", ra3)
	}
}

// TestGateValidateRateLimit tests the gate validate endpoint rate limiting with "gate" key.
func TestGateValidateRateLimit(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	// Set master password
	if err := d.SetMasterPassword("master123"); err != nil {
		t.Fatalf("failed to set master password: %v", err)
	}

	h := newTestNetworkHandler(t, d)
	g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, limiter, false)

	makeReq := func(password string) *httptest.ResponseRecorder {
		body := `{"password":"` + password + `"}`
		req := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		g.handleValidate(rec, req)
		return rec
	}

	// Initial state: 0 failures
	rec := makeReq("wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on first failure, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on first failure")
	}
	if !strings.Contains(rec.Body.String(), "invalid credentials") {
		t.Errorf("expected 'invalid credentials' error, got: %s", rec.Body.String())
	}

	// 2nd failure
	now = now.Add(time.Minute)
	rec = makeReq("wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on second failure, got %d", rec.Code)
	}

	// 3rd failure
	now = now.Add(time.Minute)
	rec = makeReq("wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on third failure, got %d", rec.Code)
	}

	// 4th failure
	now = now.Add(time.Minute)
	rec = makeReq("wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on fourth failure, got %d", rec.Code)
	}

	// 5th failure - should be blocked with 429
	now = now.Add(time.Minute)
	rec = makeReq("wrongpass")
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on fifth failure (threshold), got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429 response")
	}
	if !strings.Contains(rec.Body.String(), "too many requests") {
		t.Errorf("expected 'too many requests' error, got: %s", rec.Body.String())
	}

	// Success should reset the counter
	now = now.Add(time.Minute)
	rec = makeReq("master123")
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 on success after block, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "unlocked") {
		t.Errorf("expected 'unlocked' message, got: %s", rec.Body.String())
	}

	// Now failures should work again (counter reset)
	now = now.Add(time.Minute)
	rec = makeReq("wrongpass")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 after success reset, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header after reset")
	}
}

// TestGateValidateCookieFlags tests that cookie Secure flag respects tlsEnabled.
func TestGateValidateCookieFlags(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	if err := d.SetMasterPassword("master123"); err != nil {
		t.Fatalf("failed to set master password: %v", err)
	}

	// Test with tlsEnabled=true
	h := newTestNetworkHandler(t, d)
	g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, limiter, true)

	req := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(`{"password":"master123"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.168.1.100:12345"
	rec := httptest.NewRecorder()
	g.handleValidate(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Check cookie has Secure=true
	cookies := rec.Result().Cookies()
	var gateCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "espejosync_gate" {
			gateCookie = c
			break
		}
	}
	if gateCookie == nil {
		t.Fatal("gate cookie not set")
	}
	if !gateCookie.Secure {
		t.Error("expected Secure=true when tlsEnabled=true")
	}
	if gateCookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("expected SameSite=Strict, got %v", gateCookie.SameSite)
	}

	// Test with tlsEnabled=false
	d2 := newTestDB(t)
	defer d2.Close()
	if err := d2.SetMasterPassword("master123"); err != nil {
		t.Fatalf("failed to set master password: %v", err)
	}
	h2 := newTestNetworkHandler(t, d2)
	g2 := NewGateHandler(d2, []byte("test-secret-0123456789abcdef0123456789abcdef"), h2, limiter, false)

	req2 := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(`{"password":"master123"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.RemoteAddr = "192.168.1.100:12345"
	rec2 := httptest.NewRecorder()
	g2.handleValidate(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}

	cookies2 := rec2.Result().Cookies()
	var gateCookie2 *http.Cookie
	for _, c := range cookies2 {
		if c.Name == "espejosync_gate" {
			gateCookie2 = c
			break
		}
	}
	if gateCookie2 == nil {
		t.Fatal("gate cookie not set")
	}
	if gateCookie2.Secure {
		t.Error("expected Secure=false when tlsEnabled=false")
	}
	if gateCookie2.SameSite != http.SameSiteStrictMode {
		t.Errorf("expected SameSite=Strict, got %v", gateCookie2.SameSite)
	}
}

// TestSharedLimiterInstance tests that the same limiter instance is used for gate and auth,
// but with different keys ("gate" for gate, actual username for auth).
func TestSharedLimiterInstance(t *testing.T) {
	var now time.Time
	fakeClock := func() time.Time { return now }

	limiter := NewAuthLimiter(fakeClock)
	d := newTestDB(t)
	defer d.Close()

	// Create a user
	_, err := d.CreateUser("testuser", "password123", "user", 0)
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	// Set master password
	if err := d.SetMasterPassword("master123"); err != nil {
		t.Fatalf("failed to set master password: %v", err)
	}

	h := newTestNetworkHandler(t, d)
	g := NewGateHandler(d, []byte("test-secret-0123456789abcdef0123456789abcdef"), h, limiter, false)

	// Make 3 gate failures (key: "192.168.1.100|gate")
	for i := 0; i < 3; i++ {
		now = now.Add(time.Minute)
		req := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(`{"password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		g.handleValidate(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("gate failure %d: expected 401, got %d", i+1, rec.Code)
		}
	}

	// Gate failures should not affect auth failures (different keys)
	// Auth failures use key "192.168.1.100|testuser"
	handler := AuthMiddlewareWithLimiter(d, limiter)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := handler(next)

	makeAuthReq := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/sync/push", strings.NewReader("{}"))
		req.Header.Set("Authorization", "Basic "+basicAuth("testuser", "wrongpass"))
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		return rec
	}

	// First auth failure - should be failure 1 for this key
	now = now.Add(time.Minute)
	rec := makeAuthReq()
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on 1st auth failure, got %d", rec.Code)
	}

	// Second auth failure
	now = now.Add(time.Minute)
	rec = makeAuthReq()
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on 2nd auth failure, got %d", rec.Code)
	}

	// But global limit should combine both (same IP)
	// Gate: 3 failures, Auth: 2 failures = 5 total for global IP limit
	// Global limit is 30, so not blocked yet
	ra, blocked := limiter.CheckGlobal("192.168.1.100")
	if blocked {
		t.Error("global limit should not be blocked yet (only 5 requests)")
	}
	if ra != 0 {
		t.Errorf("expected global retryAfter=0, got %d", ra)
	}

	// Verify the limiter instance is shared by checking both keys exist independently
	// Gate key should have 3 failures
	ra1, blocked1 := limiter.RecordFailure("192.168.1.100", "gate")
	if blocked1 {
		t.Error("gate key should not be blocked yet (3 failures)")
	}
	// Should be failure 4 for gate key (retryAfter=300 capped)
	if ra1 != 300 {
		t.Errorf("expected gate key retryAfter=300 (failure 4), got %d", ra1)
	}

	// Auth key should have 2 failures
	ra2, blocked2 := limiter.RecordFailure("192.168.1.100", "testuser")
	if blocked2 {
		t.Error("auth key should not be blocked yet (2 failures)")
	}
	// Should be failure 3 for auth key (retryAfter=300 capped)
	if ra2 != 300 {
		t.Errorf("expected auth key retryAfter=300 (failure 3), got %d", ra2)
	}
}