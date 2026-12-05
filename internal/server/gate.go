package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"espejosync/internal/db"
)

const gateCookieName = "espejosync_gate"

// setupTokenKey stores a one-time setup token in the existing settings KV.
// No migration, no new visible surface.
const setupTokenKey = "setup_token"

// minSetupPasswordLength is the strengthened minimum for the initial master
// password (was len < 4). Spanish message returned to the user.
const minSetupPasswordLength = 8

// errMasterPasswordSet signals a concurrent setup already created the master.
var errMasterPasswordSet = errors.New("master password already set")

// errSetupTokenConsumed signals the one-time setup token is missing/used.
var errSetupTokenConsumed = errors.New("setup token consumed")

// isLoopbackAddr reports whether ip is a loopback address (verifiable local
// interaction). "localhost" is treated as loopback.
func isLoopbackAddr(ip string) bool {
	if strings.EqualFold(strings.TrimSpace(ip), "localhost") {
		return true
	}
	p := net.ParseIP(strings.TrimSpace(ip))
	return p != nil && p.IsLoopback()
}

// constantTimeEqual compares two strings in constant time.
func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// recordSetupFailure counts a failed setup attempt on the shared "gate" key.
func (g *GateHandler) recordSetupFailure(ip string) {
	if g.limiter != nil {
		g.limiter.RecordFailure(ip, "gate")
	}
}

// recordSetupSuccess resets the shared "gate" key after a successful setup.
func (g *GateHandler) recordSetupSuccess(ip string) {
	if g.limiter != nil {
		g.limiter.RecordSuccess(ip, "gate")
	}
}

// EnsureSetupToken returns the current one-time setup token, generating and
// storing one if absent. Only meaningful before the master password exists.
func (g *GateHandler) EnsureSetupToken() (string, error) {
	if existing, err := g.database.GetSetting(setupTokenKey); err == nil && existing != "" {
		return existing, nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	if err := g.database.SetSetting(setupTokenKey, token); err != nil {
		return "", err
	}
	return token, nil
}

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

// handleSetup: POST /api/gate/setup {password, display_name, enable_https, setup_token}
// (only when no master password exists yet). Setup always configures LAN
// automatically; Internet access is an explicit later step from the Red tab.
//
// C-02 / D-24.3-02 hardening:
//   - initial setup is reachable only from a loopback address OR with a
//     one-time token shown at startup (stored in the settings KV, no migration,
//     no new visible surface); no remote registration without it;
//   - it shares the same auth limiter key as handleValidate ("gate");
//   - the strengthened minimum password is enforced;
//   - SetMasterPassword + operator creation + operator id + instance name +
//     tls preference + token consumption run in ONE transaction, so two
//     concurrent setups produce exactly one winner and no partial state.
func (g *GateHandler) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"método no permitido"}`, http.StatusMethodNotAllowed)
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
		SetupToken  string `json:"setup_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "" {
		ip = r.RemoteAddr
	}

	// C-02: initial setup requires verifiable local interaction OR a one-time
	// token shown at startup. A remote address without the token is rejected
	// with 403 and creates no user and no master password.
	loopback := isLoopbackAddr(ip)
	if !loopback {
		token, _ := g.database.GetSetting(setupTokenKey)
		if token == "" || !constantTimeEqual(req.SetupToken, token) {
			g.recordSetupFailure(ip)
			http.Error(w, `{"error":"alta inicial solo desde este equipo o con token de un solo uso"}`, http.StatusForbidden)
			return
		}
	}

	// Strengthened minimum password (was len < 4). Spanish message.
	if len(req.Password) < minSetupPasswordLength {
		g.recordSetupFailure(ip)
		http.Error(w, fmt.Sprintf(`{"error":"la contraseña debe tener al menos %d caracteres"}`, minSetupPasswordLength), http.StatusBadRequest)
		return
	}

	displayName := req.DisplayName
	if displayName == "" {
		displayName = "Operador"
	}
	typedName := strings.TrimSpace(req.DisplayName)
	instanceName := ""
	if typedName != "" && typedName != "operator" {
		instanceName = typedName
	}
	tlsValue := "0"
	if req.EnableHTTPS {
		tlsValue = "1"
	}

	errSetup := g.database.WithTx(func(tx *sql.Tx) error {
		// Re-check inside the transaction: another concurrent setup may have
		// committed first. SQLite immediate-lock serializes writers; the recheck
		// makes exactly one winner regardless of interleaving.
		if _, err := g.database.GetSettingTx(tx, "master_password_hash"); err == nil {
			return errMasterPasswordSet
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !loopback {
			token, _ := g.database.GetSettingTx(tx, setupTokenKey)
			if token == "" || !constantTimeEqual(req.SetupToken, token) {
				return errSetupTokenConsumed
			}
			if err := g.database.SetSettingTx(tx, setupTokenKey, ""); err != nil {
				return err
			}
		}
		if err := g.database.SetMasterPasswordTx(tx, req.Password); err != nil {
			return err
		}
		user, err := g.database.CreateUserWithDisplayNameTx(tx, "operator", displayName, req.Password, "user", 107374182400)
		if err != nil {
			return err
		}
		if err := g.database.SetSettingTx(tx, "operator_user_id", fmt.Sprintf("%d", user.ID)); err != nil {
			return err
		}
		// Seed instance name (never the machine username; empty when untyped).
		if err := g.database.SetSettingTx(tx, "instance_name", instanceName); err != nil {
			return err
		}
		if err := g.database.SetSettingTx(tx, "tls_enabled", tlsValue); err != nil {
			return err
		}
		return nil
	})
	if errSetup != nil {
		switch {
		case errors.Is(errSetup, errMasterPasswordSet):
			slog.Warn("gate setup: master password already configured")
			http.Error(w, `{"error":"master password already configured"}`, http.StatusConflict)
		case errors.Is(errSetup, errSetupTokenConsumed):
			g.recordSetupFailure(ip)
			http.Error(w, `{"error":"alta inicial solo desde este equipo o con token de un solo uso"}`, http.StatusForbidden)
		default:
			slog.Error("gate setup: failed to complete atomic setup", "error", errSetup)
			http.Error(w, `{"error":"failed to save password"}`, http.StatusInternalServerError)
		}
		return
	}
	g.recordSetupSuccess(ip)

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
