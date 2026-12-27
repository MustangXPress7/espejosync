package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"espejosync/internal/db"
	"golang.org/x/crypto/bcrypt"
)

type contextKey string

const (
	UserKey   contextKey = "user"
	UserIDKey contextKey = "user_id"
	// TokenProjectKey carries the single project an authority-signed token
	// grants. TokenUserKey carries the addressed recipient DID; TokenAccessKey
	// and TokenFolderKey carry the granted scope. They are set only by
	// ReadTokenAuth; Basic Auth callers keep using UserIDKey.
	TokenProjectKey contextKey = "token_project"
	TokenUserKey    contextKey = "token_user"
	TokenAccessKey  contextKey = "token_access"
	TokenFolderKey  contextKey = "token_folder"
	// TokenGlobalProjectKey carries the stable global project identity
	// (projects.global_id / remote_projects.global_project_id) signed inside
	// a verified invite token, when the minting authority included one. It
	// fences same-int local homonyms on a colliding custodian (SC3).
	TokenGlobalProjectKey contextKey = "token_global_project"
)

func AuthMiddleware(database *db.Database) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "OPTIONS" && strings.HasPrefix(r.URL.Path, "/webdav/") {
				next.ServeHTTP(w, r)
				return
			}

			username, password, ok := r.BasicAuth()
			if !ok {
				slog.Warn("sync/auth: denial", "principal", "basic", "check", "missing_credentials", "path", r.URL.Path)
				w.Header().Set("WWW-Authenticate", `Basic realm="EspejoSync"`)
				http.Error(w, `{"error":"auth required"}`, http.StatusUnauthorized)
				return
			}

			user, err := database.GetUser(username)
			if err != nil {
				// 23.19-fix: name the principal that failed so a stale hosted
				// credential after re-hosting is diagnosable from the log.
				slog.Warn("sync/auth: unknown Basic Auth principal", "path", r.URL.Path, "username", username)
				http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
				return
			}

			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
				slog.Warn("sync/auth: wrong Basic Auth password", "path", r.URL.Path, "username", username)
				http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UserKey, user.Username)
			ctx = context.WithValue(ctx, UserIDKey, user.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// AuthMiddlewareWithLimiter wraps AuthMiddleware with rate limiting checks.
// It checks the global IP limit first, then on auth failure records the failure
// with the limiter and returns 429 when blocked. On success, it records success.
func AuthMiddlewareWithLimiter(database *db.Database, limiter *AuthLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "OPTIONS" && strings.HasPrefix(r.URL.Path, "/webdav/") {
				next.ServeHTTP(w, r)
				return
			}

			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			if ip == "" {
				ip = r.RemoteAddr
			}

			// Check global IP limit first
			if retryAfter, blocked := limiter.CheckGlobal(ip); blocked {
				slog.Warn("sync/auth: denial", "principal", "basic", "check", "rate_limited_global", "path", r.URL.Path, "remote", ip)
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				http.Error(w, `{"error":"too many requests"}`, http.StatusTooManyRequests)
				return
			}

			username, password, ok := r.BasicAuth()
			if !ok {
				slog.Warn("sync/auth: denial", "principal", "basic", "check", "missing_credentials", "path", r.URL.Path, "remote", ip)
				w.Header().Set("WWW-Authenticate", `Basic realm="EspejoSync"`)
				http.Error(w, `{"error":"auth required"}`, http.StatusUnauthorized)
				return
			}

			user, err := database.GetUser(username)
			if err != nil {
				slog.Warn("sync/auth: denial", "principal", "basic", "check", "unknown_principal", "path", r.URL.Path, "username", username)
				// Record failure before responding (account enumeration mitigation)
				retryAfter, blocked := limiter.RecordFailure(ip, username)
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				if blocked {
					slog.Warn("sync/auth: denial", "principal", "basic", "check", "rate_limited_auth_failures", "path", r.URL.Path, "username", username)
					http.Error(w, `{"error":"too many requests"}`, http.StatusTooManyRequests)
					return
				}
				http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
				return
			}

			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
				slog.Warn("sync/auth: denial", "principal", "basic", "check", "wrong_password", "path", r.URL.Path, "username", username)
				// Record failure before responding (account enumeration mitigation)
				retryAfter, blocked := limiter.RecordFailure(ip, username)
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				if blocked {
					slog.Warn("sync/auth: denial", "principal", "basic", "check", "rate_limited_auth_failures", "path", r.URL.Path, "username", username)
					http.Error(w, `{"error":"too many requests"}`, http.StatusTooManyRequests)
					return
				}
				http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
				return
			}

			// Success - reset failure counter
			limiter.RecordSuccess(ip, username)

			ctx := context.WithValue(r.Context(), UserKey, user.Username)
			ctx = context.WithValue(ctx, UserIDKey, user.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUsername(r *http.Request) string {
	if username, ok := r.Context().Value(UserKey).(string); ok {
		return username
	}
	return ""
}

func GetUserID(r *http.Request) int64 {
	if id, ok := r.Context().Value(UserIDKey).(int64); ok {
		return id
	}
	return 0
}

func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Browser-based cross-instance flows (paste invite token on the
		// collaborator's own instance targeting the owner's tunnel URL) need
		// CORS. We echo the Origin without Allow-Credentials, so cookie-auth
		// gate routes stay same-origin safe. WebDAV clients handle their own
		// auth and don't need CORS.
		origin := r.Header.Get("Origin")
		if origin != "" && !strings.HasPrefix(r.URL.Path, "/webdav/") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			if r.Method == "OPTIONS" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Max-Age", "86400")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/webdav/") {
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr)
		}
		next.ServeHTTP(w, r)
	})
}
