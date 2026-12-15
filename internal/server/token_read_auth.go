package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"espejosync/internal/db"
)

// ReadTokenAuth accepts the authority-signed invitation token as a single-
// project credential on the sync routes (pull/file/manifest and, since the
// B+C product decision, push as well). The token is now a write grant: a
// verified bearer may submit changes, which are still parked until the
// authority decides (INV-01/04). It never replaces Basic Auth: a request
// without a bearer token goes to the existing middleware untouched.
//
// The Ed25519 signature proves the token was signed by the key named in its
// own `iss` field — that alone is NOT proof that this key owns the project.
// The custodian therefore corroborates `iss` against the owner DID bound at
// join/accept time (GetHostedProjectOwnerDID) and fails closed when the binding
// is missing, unreadable or different. No join secret and no second credential
// are involved (INV-10/16). On success the project id and the addressed
// recipient DID are put in the request context; handlers use them only to
// scope reads and to skip member lookups that would otherwise reject a
// DID-only principal.
func ReadTokenAuth(database *db.Database, fallback func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fallbackHandler := fallback(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := readTokenFromRequest(r)
			if token == "" {
				fallbackHandler.ServeHTTP(w, r)
				return
			}
			reject := func() {
				http.Error(w, `{"error":"token de invitación inválido o caducado"}`, http.StatusUnauthorized)
			}
			// Single central grant validation (C-03/D-24.3-05): `iss`, `aud`,
			// expiración y alcance vía ValidateGrant, con el DID del llamador
			// cuando lo presenta. `aud` debe igualar la identidad esperada, no
			// sólo no estar vacío; `aud` ajeno -> 403.
			payload, err := validateReadTokenGrant(database, token, readCallerDID(r))
			if err != nil {
				if errors.Is(err, ErrGrantAudienceMismatch) {
					// Denial logging (24.15-15/G-24.15-5B): principal type,
					// failed check and path — never the token itself.
					slog.Warn("sync/token-auth: denial", "principal", "token", "check", "audience_mismatch", "path", r.URL.Path)
					http.Error(w, `{"error":"la invitación está dirigida a otro destinatario"}`, http.StatusForbidden)
					return
				}
				slog.Warn("sync/token-auth: denial", "principal", "token", "check", "grant_validation_failed", "path", r.URL.Path, "error", err.Error())
				reject()
				return
			}
			if payload == nil || payload.ProjectID <= 0 {
				projectID := int64(0)
				if payload != nil {
					projectID = payload.ProjectID
				}
				slog.Warn("sync/token-auth: denial", "principal", "token", "check", "missing_project", "path", r.URL.Path, "project_id", projectID)
				reject()
				return
			}
			// qt5 Task 3b: a DID the owner revoked (custodian membership row
			// revoked, incl. tombstones drained from the hub revoke_member
			// order) is fenced here, before any handler can register or
			// auto-approve it. An unknown DID with no custodian row keeps
			// the existing flow: the aud-bound token is the authority
			// grant and the first push registers the member.
			if tokenMemberRevoked(database, payload.ProjectID, payload.Audience) {
				slog.Warn("sync/token-auth: denial", "principal", "token", "check", "member_revoked", "path", r.URL.Path, "project_id", payload.ProjectID)
				http.Error(w, `{"error":"acceso denegado: la membresía fue revocada"}`, http.StatusForbidden)
				return
			}
			ctx := context.WithValue(r.Context(), TokenProjectKey, payload.ProjectID)
			ctx = context.WithValue(ctx, TokenUserKey, payload.Audience)
			ctx = context.WithValue(ctx, TokenAccessKey, payload.Access)
			ctx = context.WithValue(ctx, TokenFolderKey, payload.FolderPath)
			ctx = context.WithValue(ctx, TokenGlobalProjectKey, strings.TrimSpace(payload.GlobalProjectID))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// validateReadTokenGrant runs the single central grant validation
// (ValidateGrant) for a sync token, then corroborates `iss` against the owner
// DID bound at join/accept time (GetHostedProjectOwnerDID), failing closed
// when the binding is missing, unreadable or different (INV-10/16). No join
// secret and no second credential are involved.
func validateReadTokenGrant(database *db.Database, token, callerDID string) (*JoinTokenPayload, error) {
	payload, err := ValidateJoinTokenGrant(token, callerDID, 0)
	if err != nil {
		return nil, err
	}
	if payload.ProjectID <= 0 {
		return nil, errors.New("la invitación no tiene proyecto")
	}
	ownerDID := ""
	if database != nil {
		// SC3: a token carrying a global project identity binds its owner
		// by that identity first. Rows bound before the global key existed
		// (owner-node direct mode, pre-v65 accept rows) keep only the int
		// binding, so on a global miss the signed (projectID, gid) pair is
		// corroborated against this DB — the local project at that int
		// carrying the gid, or the remote row named by the gid — and only
		// then may the int binding be read. An uncorroborated pair still
		// fails closed and can never name a same-int homonym. Legacy
		// tokens without gid keep the exact int binding.
		if gid := strings.TrimSpace(payload.GlobalProjectID); gid != "" {
			ownerDID, err = database.GetHostedProjectOwnerDIDGlobal(gid)
			if err != nil && tokenProjectPairMatches(database, payload.ProjectID, gid) {
				ownerDID, err = database.GetHostedProjectOwnerDID(payload.ProjectID)
			}
		} else {
			ownerDID, err = database.GetHostedProjectOwnerDID(payload.ProjectID)
		}
	} else {
		err = errors.New("sin base de datos para verificar la autoridad")
	}
	if err != nil || strings.TrimSpace(ownerDID) == "" ||
		!strings.EqualFold(strings.TrimSpace(payload.Issuer), strings.TrimSpace(ownerDID)) {
		return nil, errors.New("la autoridad no corresponde al proyecto")
	}
	return payload, nil
}

// tokenProjectPairMatches reports whether this DB corroborates a token's
// signed (projectID, gid) pair: the local project at projectID carries
// exactly that global identity, or the remote row named by the gid points
// at projectID. Either way the pair cannot name a same-int homonym.
func tokenProjectPairMatches(database *db.Database, projectID int64, gid string) bool {
	if database == nil || projectID <= 0 {
		return false
	}
	gid = strings.TrimSpace(gid)
	if gid == "" {
		return false
	}
	if localGID, err := database.GlobalIDForProject(projectID); err == nil &&
		strings.EqualFold(strings.TrimSpace(localGID), gid) {
		return true
	}
	if rp, err := database.GetRemoteProjectByGlobalID(gid); err == nil && rp != nil &&
		rp.ProjectID == projectID {
		return true
	}
	return false
}

// readCallerDID extracts the calling identity when the request carries Basic
// Auth in addition to the token (e.g. a query token plus sync credentials);
// it is correlation for `aud` matching, never access proof. Empty otherwise.
func readCallerDID(r *http.Request) string {
	if username, _, ok := r.BasicAuth(); ok {
		return normalizeInviteDID(strings.TrimSpace(username))
	}
	return ""
}

// readTokenFromRequest prefers the Authorization header. The query parameter
// is a fallback for /api/sync/file, whose GET cannot always be issued by a
// client that needs to inject a header (e.g. a bare link or a media downloader).
func readTokenFromRequest(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if token := strings.TrimSpace(auth[7:]); token != "" {
			return token
		}
	}
	return strings.TrimSpace(r.URL.Query().Get("invite_token"))
}

// tokenMemberRevoked reports whether the custodian membership row for
// (projectID, did) is revoked — including a revoked tombstone persisted by
// drainRevokeMember for a DID that never registered here. The DID is the
// verified token audience (payload.Audience) or, in handlers, the context
// equivalent (GetTokenUser). Unknown DIDs (no row) return false: the
// aud-bound token remains the authority grant and first-push registration
// keeps working (qt5 Task 3b).
func tokenMemberRevoked(database *db.Database, projectID int64, did string) bool {
	if database == nil || projectID <= 0 {
		return false
	}
	did = normalizeInviteDID(strings.TrimSpace(did))
	if did == "" || !db.IsDIDShape(did) {
		return false
	}
	m, err := database.GetRemoteProjectMember(projectID, did)
	return err == nil && m != nil && strings.EqualFold(strings.TrimSpace(m.Status), "revoked")
}

// GetTokenProject returns the project id granted by a verified read token,
// or 0 when the request was authenticated by Basic Auth.
func GetTokenProject(r *http.Request) int64 {
	if id, ok := r.Context().Value(TokenProjectKey).(int64); ok {
		return id
	}
	return 0
}

// GetTokenUser returns the recipient DID addressed by a verified token, or an
// empty string when the request was authenticated by Basic Auth.
func GetTokenUser(r *http.Request) string {
	if did, ok := r.Context().Value(TokenUserKey).(string); ok {
		return did
	}
	return ""
}

// GetTokenAccess returns the rw/ro scope granted by a verified token. An empty
// value means the request came from Basic Auth and the member row decides.
func GetTokenAccess(r *http.Request) string {
	if access, ok := r.Context().Value(TokenAccessKey).(string); ok {
		return access
	}
	return ""
}

// GetTokenGlobalProject returns the stable global project identity signed
// inside a verified token, or "" when the token carries none (pre-gid
// tokens) or the request used Basic Auth.
func GetTokenGlobalProject(r *http.Request) string {
	if gid, ok := r.Context().Value(TokenGlobalProjectKey).(string); ok {
		return strings.TrimSpace(gid)
	}
	return ""
}

// GetTokenFolder returns the folder scope granted by a verified token.
func GetTokenFolder(r *http.Request) string {
	if folder, ok := r.Context().Value(TokenFolderKey).(string); ok {
		return folder
	}
	return ""
}
