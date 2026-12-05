package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCookieFlags verifies the gate cookie flags per D-05:
// - SameSite=Strict always
// - Secure=true only when TLS is enabled (tlsEnabled=true)
// - HttpOnly=true always
func TestCookieFlags(t *testing.T) {
	tests := []struct {
		name        string
		tlsEnabled  bool
		wantSecure  bool
		wantSameSite string
	}{
		{
			name:        "TLS enabled - cookie has Secure flag",
			tlsEnabled:  true,
			wantSecure:  true,
			wantSameSite: "Strict",
		},
		{
			name:        "TLS disabled - cookie has NO Secure flag",
			tlsEnabled:  false,
			wantSecure:  false,
			wantSameSite: "Strict",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a fresh database
			d := newTestDB(t)
			defer d.Close()

			// Create network handler (nil is fine for gate tests)
			h := newTestNetworkHandler(t, d)
			defer func() {
				if h.tunnelLogFile != nil {
					h.tunnelLogFile.Close()
				}
			}()

			// Create GateHandler with tlsEnabled
			secret := []byte("test-secret-0123456789abcdef0123456789abcdef")
			g := NewGateHandler(d, secret, h, nil, tt.tlsEnabled)

			// First, run setup to create the operator user
			setupBody := `{"password":"password123","display_name":"Test User","enable_https":false}`
			setupReq := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(setupBody))
			setupReq.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
			setupRec := httptest.NewRecorder()
			g.handleSetup(setupRec, setupReq)
			if setupRec.Code != http.StatusOK {
				t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
			}

			// Now validate (login) to get the cookie
			loginBody := `{"password":"password123"}`
			loginReq := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(loginBody))
			loginRec := httptest.NewRecorder()
			g.handleValidate(loginRec, loginReq)
			if loginRec.Code != http.StatusOK {
				t.Fatalf("validate failed: %d %s", loginRec.Code, loginRec.Body.String())
			}

			// Extract Set-Cookie header
			cookieHeader := loginRec.Header().Get("Set-Cookie")
			if cookieHeader == "" {
				t.Fatal("no Set-Cookie header in response")
			}

			// Verify HttpOnly is present
			if !strings.Contains(cookieHeader, "HttpOnly") {
				t.Errorf("cookie missing HttpOnly flag: %s", cookieHeader)
			}

			// Verify SameSite=Strict
			if !strings.Contains(cookieHeader, "SameSite=Strict") {
				t.Errorf("cookie missing SameSite=Strict: %s", cookieHeader)
			}

			// Verify Secure flag presence based on tlsEnabled
			hasSecure := strings.Contains(cookieHeader, "Secure")
			if hasSecure != tt.wantSecure {
				t.Errorf("cookie Secure flag mismatch: want %v, got %v (header: %s)", tt.wantSecure, hasSecure, cookieHeader)
			}

			// Verify cookie name
			if !strings.HasPrefix(cookieHeader, "espejosync_gate=") {
				t.Errorf("cookie name mismatch: %s", cookieHeader)
			}
		})
	}
}

// TestCookieFlagsOnLock verifies that the lock endpoint also sets correct cookie flags
func TestCookieFlagsOnLock(t *testing.T) {
	tests := []struct {
		name        string
		tlsEnabled  bool
		wantSecure  bool
	}{
		{
			name:        "TLS enabled - lock cookie has Secure flag",
			tlsEnabled:  true,
			wantSecure:  true,
		},
		{
			name:        "TLS disabled - lock cookie has NO Secure flag",
			tlsEnabled:  false,
			wantSecure:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestDB(t)
			defer d.Close()

			h := newTestNetworkHandler(t, d)
			defer func() {
				if h.tunnelLogFile != nil {
					h.tunnelLogFile.Close()
				}
			}()

			secret := []byte("test-secret-0123456789abcdef0123456789abcdef")
			g := NewGateHandler(d, secret, h, nil, tt.tlsEnabled)

			// Lock endpoint clears the cookie
			lockReq := httptest.NewRequest("POST", "/api/gate/lock", strings.NewReader("{}"))
			lockRec := httptest.NewRecorder()
			g.handleLock(lockRec, lockReq)
			if lockRec.Code != http.StatusOK {
				t.Fatalf("lock failed: %d %s", lockRec.Code, lockRec.Body.String())
			}

			cookieHeader := lockRec.Header().Get("Set-Cookie")
			if cookieHeader == "" {
				t.Fatal("no Set-Cookie header in lock response")
			}

			// Verify HttpOnly is present
			if !strings.Contains(cookieHeader, "HttpOnly") {
				t.Errorf("lock cookie missing HttpOnly flag: %s", cookieHeader)
			}

			// Verify SameSite=Strict
			if !strings.Contains(cookieHeader, "SameSite=Strict") {
				t.Errorf("lock cookie missing SameSite=Strict: %s", cookieHeader)
			}

			// Verify Secure flag presence based on tlsEnabled
			hasSecure := strings.Contains(cookieHeader, "Secure")
			if hasSecure != tt.wantSecure {
				t.Errorf("lock cookie Secure flag mismatch: want %v, got %v (header: %s)", tt.wantSecure, hasSecure, cookieHeader)
			}

			// Verify cookie is being cleared (Max-Age=0 or Max-Age=-1 or Expires in past)
			if !strings.Contains(cookieHeader, "Max-Age=0") && !strings.Contains(cookieHeader, "Max-Age=-1") && !strings.Contains(cookieHeader, "Expires=") {
				t.Errorf("lock cookie should be cleared: %s", cookieHeader)
			}
		})
	}
}

// TestCookieFlagsNoCSRFToken verifies that no CSRF double-submit token is used
// SameSite=Strict is sufficient for SPA same-origin with Basic Auth separate.
func TestCookieFlagsNoCSRFToken(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	h := newTestNetworkHandler(t, d)
	defer func() {
		if h.tunnelLogFile != nil {
			h.tunnelLogFile.Close()
		}
	}()

	secret := []byte("test-secret-0123456789abcdef0123456789abcdef")
	g := NewGateHandler(d, secret, h, nil, false)

	// Setup
	setupBody := `{"password":"password123","display_name":"Test User","enable_https":false}`
	setupReq := httptest.NewRequest("POST", "/api/gate/setup", strings.NewReader(setupBody))
	setupReq.RemoteAddr = "127.0.0.1:1234" // loopback: no one-time token needed
	setupRec := httptest.NewRecorder()
	g.handleSetup(setupRec, setupReq)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}

	// Login
	loginBody := `{"password":"password123"}`
	loginReq := httptest.NewRequest("POST", "/api/gate/validate", strings.NewReader(loginBody))
	loginRec := httptest.NewRecorder()
	g.handleValidate(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("validate failed: %d %s", loginRec.Code, loginRec.Body.String())
	}

	// Verify no X-CSRF-Token or similar header is set
	if loginRec.Header().Get("X-CSRF-Token") != "" {
		t.Errorf("unexpected X-CSRF-Token header: %s", loginRec.Header().Get("X-CSRF-Token"))
	}

	// Verify no custom CSRF cookie
	cookieHeader := loginRec.Header().Get("Set-Cookie")
	if strings.Contains(cookieHeader, "csrf") || strings.Contains(cookieHeader, "CSRF") {
		t.Errorf("unexpected CSRF cookie: %s", cookieHeader)
	}
}