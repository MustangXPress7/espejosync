package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"espejosync/internal/db"
)

const gateCookieName = "espejosync_gate"

type GateHandler struct {
	database  *db.Database
	secret    []byte
	network   *NetworkHandler
	limiter   *AuthLimiter
	tlsEnabled bool
}

func NewGateHandler(database *db.Database, secret []byte, network *NetworkHandler, limiter *AuthLimiter, tlsEnabled bool) *GateHandler {
	return &GateHandler{database: database, secret: secret, network: network, limiter: limiter, tlsEnabled: tlsEnabled}
}

// gateSessionCookie builds a signed cookie value: base64(random_token || hmac)
func (g *GateHandler) gateSessionCookie() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, g.secret)
	mac.Write(raw)
	sig := mac.Sum(nil)
	payload := append(raw, sig...)
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

// validateGateCookie verifies the signed cookie and returns true if valid.
func (g *GateHandler) validateGateCookie(cookieValue string) bool {
	if cookieValue == "" {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil {
		return false
	}
	if len(payload) != 64 {
		return false
	}
	raw := payload[:32]
	sig := payload[32:]
	mac := hmac.New(sha256.New, g.secret)
	mac.Write(raw)
	expected := mac.Sum(nil)
	return hmac.Equal(sig, expected)
}

// handleStatus: GET /api/gate/status -> {configured, unlocked}
func (g *GateHandler) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	_, err := g.database.GetMasterPassword()
	configured := err == nil
	cookie, _ := r.Cookie(gateCookieName)
	unlocked := cookie != nil && g.validateGateCookie(cookie.Value)
	slog.Info("gate status", "configured", configured, "unlocked", unlocked, "cookie_present", cookie != nil)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{
		"configured": configured,
		"unlocked":   unlocked,
	})
}

// handleSetup: POST /api/gate/setup {password, display_name, enable_https}
	// (only when no master password exists yet). Setup always configures LAN
	// automatically; Internet access is an explicit later step from the Red tab.
	func (g *GateHandler) handleSetup(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		if _, err := g.database.GetMasterPassword(); err == nil {
			slog.Warn("gate setup: master password already configured")
			http.Error(w, `{"error":"master password already configured"}`, http.StatusConflict)
			return
		}
		var req struct {
			Password    string `json:"password"`
			DisplayName string `json:"display_name"`
			EnableHTTPS bool   `json:"enable_https"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if len(req.Password) < 4 {
			http.Error(w, `{"error":"password too short (min 4 chars)"}`, http.StatusBadRequest)
			return
		}
		if err := g.database.SetMasterPassword(req.Password); err != nil {
			slog.Error("gate setup: failed to save password", "error", err)
			http.Error(w, `{"error":"failed to save password"}`, http.StatusInternalServerError)
			return
		}

		// Create operator user with fixed ASCII username "operator" and provided display_name
		// Username is immutable (login, WebDAV root, sync keys); display_name is mutable visible name
		displayName := req.DisplayName
		if displayName == "" {
			displayName = "Operador"
		}
		user, err := g.database.CreateUserWithDisplayName("operator", displayName, req.Password, "user", 107374182400)
		if err != nil {
			slog.Warn("gate setup: could not create default operator user", "error", err)
		} else {
			// Store operator user ID in settings for GateMiddleware
			g.database.SetSetting("operator_user_id", fmt.Sprintf("%d", user.ID))
		}

		// Seed the instance name with the human display name typed at setup —
		// never the fixed machine username "operator" (22.12-10, G-22.12-1-2:
		// the old seed travelled as share from_name and landed verbatim as the
		// peer's owner-contact name, rendering as a short DID). When no real
		// human name was typed the setting stays empty so send sites omit
		// from_name instead of sending a machine string; GetInstanceName keeps
		// its hostname fallback for display-only uses.
		if typedName := strings.TrimSpace(req.DisplayName); typedName != "" && typedName != "operator" {
			g.database.SetInstanceName(typedName)
		} else {
			g.database.SetInstanceName("")
		}

		// Persist the HTTPS preference chosen in the setup form (default off for
		// old clients). The listener keeps serving HTTP through the setup — no
		// hot-swap — and the toggle applies on the next boot.
		v := "0"
		if req.EnableHTTPS {
			v = "1"
		}
		g.database.SetSetting("tls_enabled", v)

		// Setup always configures LAN automatically (D-09); the network_mode choice
		// was removed from the setup contract (D-08). Internet access is configured
		// later from the Red tab.
		if g.network != nil {
			go g.network.EnableLANInternal()

			// Auto-attempt firewall rules server-side. This is best-effort: the setup
			// response never fails because of it (needs_admin is a UI hint, not an
			// error). Persist the outcome so the post-setup UI and the network
			// diagnostic checklist can surface the admin hint later.
			rulesAdded, needsAdmin, fwErr := g.network.ensureFirewallRules()
			switch {
			case fwErr != nil:
				slog.Error("gate setup: firewall rules attempt failed", "error", fwErr)
				g.database.SetSetting("firewall_setup_result", "error")
			case rulesAdded:
				g.database.SetSetting("firewall_setup_result", "ok")
			case needsAdmin:
				g.database.SetSetting("firewall_setup_result", "needs_admin")
			default:
				g.database.SetSetting("firewall_setup_result", "skipped_existing")
			}
		}

		g.setSessionCookie(w)
		slog.Info("gate setup complete", "username", "operator", "display_name", displayName)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "master password configured"})
	}

// handleValidate: POST /api/gate/validate {password} -> set cookie if correct
func (g *GateHandler) handleValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "" {
		ip = r.RemoteAddr
	}

	if !g.database.CheckMasterPassword(req.Password) {
		slog.Info("gate validate: incorrect password")
		if g.limiter != nil {
			retryAfter, blocked := g.limiter.RecordFailure(ip, "gate")
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			if blocked {
				http.Error(w, `{"error":"too many requests"}`, http.StatusTooManyRequests)
				return
			}
		}
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}

	if g.limiter != nil {
		g.limiter.RecordSuccess(ip, "gate")
	}
	g.setSessionCookie(w)
	slog.Info("gate validate: password correct, cookie set")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "unlocked"})
}

// handleLock: POST /api/gate/lock -> clears cookie
func (g *GateHandler) handleLock(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     gateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   g.tlsEnabled,
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "locked"})
}

// handleProfile: GET /api/user/profile -> current user info
func (g *GateHandler) handleProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	operatorID, err := g.database.GetOperatorUserID()
	if err != nil {
		http.Error(w, `{"error":"operator not configured"}`, http.StatusInternalServerError)
		return
	}
	user, err := g.database.GetUserByID(operatorID)
	if err != nil {
		http.Error(w, `{"error":"user not found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":            user.ID,
		"username":      user.Username,
		"display_name":  user.DisplayName.String,
		"visible_name":  user.VisibleName,
	})
}

// handleUpdateProfile: PUT /api/user/profile {display_name}
func (g *GateHandler) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != "PUT" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	operatorID, err := g.database.GetOperatorUserID()
	if err != nil {
		http.Error(w, `{"error":"operator not configured"}`, http.StatusInternalServerError)
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.DisplayName == "" {
		http.Error(w, `{"error":"display_name required"}`, http.StatusBadRequest)
		return
	}
	if err := g.database.UpdateDisplayName(operatorID, req.DisplayName); err != nil {
		http.Error(w, `{"error":"failed to update display name"}`, http.StatusInternalServerError)
		return
	}
	// Return updated profile info
	user, err := g.database.GetUserByID(operatorID)
	if err != nil {
		http.Error(w, `{"error":"user not found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":       "profile updated",
		"display_name":  user.DisplayName.String,
		"visible_name":  user.VisibleName,
	})
}

func (g *GateHandler) setSessionCookie(w http.ResponseWriter) {
	value, err := g.gateSessionCookie()
	if err != nil {
		http.Error(w, `{"error":"failed to generate session"}`, http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     gateCookieName,
		Value:    value,
		Path:     "/",
		// 23.19-10 (Task 4): a long-lived session keeps the UI unlocked while
		// the node works unattended as a custodian. An 8h expiry made the
		// browser fall back to the login screen after a quiet night and asked
		// for the password again. HttpOnly/SameSite/Secure are unchanged.
		MaxAge: 365 * 24 * 60 * 60,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   g.tlsEnabled,
	})
}

// GateMiddleware blocks the request unless a valid gate cookie is present.
// It injects the operator user ID into the context.
func GateMiddleware(gate *GateHandler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(gateCookieName)
			if err != nil || !gate.validateGateCookie(cookie.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			operatorID, err := gate.database.GetOperatorUserID()
			if err != nil {
				operatorID = 1 // fallback
			}
			ctx := context.WithValue(r.Context(), gateContextKey, true)
			ctx = context.WithValue(ctx, UserIDKey, operatorID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

const gateContextKey contextKey = "gate_session"

// IsGateUnlocked reports whether the request passed the gate middleware.
func IsGateUnlocked(r *http.Request) bool {
	v, ok := r.Context().Value(gateContextKey).(bool)
	return ok && v
}

// hasGatePathPrefix reports whether path belongs to gate endpoints or static assets
// (which must remain accessible without the gate cookie).
func hasGatePathPrefix(path string) bool {
	return strings.HasPrefix(path, "/api/gate") || path == "/gate" || strings.HasPrefix(path, "/static/")
}
