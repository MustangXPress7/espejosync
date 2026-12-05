package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/tailscale/tailcat"

	"espejosync/internal/db"
)

// handleRemoteProjectJoinProxy runs the invite join handshake through the
// owner's tailcat tunnel on behalf of the browser (browsers can't dial tc...
// addresses). The local instance neither validates the token (it lacks the
// owner's join secret) nor sees the handshake: it forwards the two calls over
// the embedded tunnel and relays the outcome, so the owner remains the source
// of truth. Only used when the invite carries a tailcat address the direct
// HTTP URL can't reach.
func (s *Server) handleRemoteProjectJoinProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Token     string `json:"token"`
		TcAddr    string `json:"tc_addr"`
		TcPort    int    `json:"tc_port"`
		ServerURL string `json:"server_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.Token == "" || req.ServerURL == "" {
		http.Error(w, `{"error":"token y server_url son obligatorios"}`, http.StatusBadRequest)
		return
	}
	// tc_addr es opcional: una invitación LAN no lo trae y el proxy diala el
	// server_url del propietario por red directa (clientFor lo decide).
	// Solo se valida cuando viene presente.
	if req.TcAddr != "" {
		if _, err := tailcat.ParseAddr(tailcat.Addr(req.TcAddr)); err != nil {
			http.Error(w, `{"error":"direccion tailcat no valida"}`, http.StatusBadRequest)
			return
		}
	}

	c := s.syncClient
	if c == nil {
		c = &SyncClient{Database: s.database}
	}
	rp := &db.RemoteProject{ServerURL: req.ServerURL, TailcatAddr: req.TcAddr, TailcatPort: req.TcPort}
	hc := c.clientFor(rp, false)
	joinerDID := proxyJoinerDID(s)

	// Step 1: /api/project/join (validates the signed token on the owner).
	joinURL := req.ServerURL + "/api/project/join?token=" + url.QueryEscape(req.Token)
	joinResp, err := hc.Get(joinURL)
	if err != nil {
		// The authority may be offline while its custodian is alive. The
		// token IS the authority-signed grant: verify it here (no join_secret
		// and no second credential) and address the remote project to the
		// custodian named in the signed claims. This is the same offline
		// fallback handleAcceptShare already uses for parked invitations;
		// the token-join entry (Nuevo > Proyecto Remoto) must not report a
		// dead authority when the project is being served 24/7 (INV-12/14).
		if projID, issuer, custURL, tcAddr, tcPort, ok := offlineJoinGrant(s, req.Token, joinerDID); ok {
			slog.Info("remote-project-join-proxy: authority offline; accepted with the signed invitation token",
				"project_id", projID, "owner_did", issuer, "custodian_url", custURL)
			// 23.19-fix (owner bug 4): the live accept writes the owner contact
			// on the joiner at line 193. The offline branch returned before
			// that write, so the owner never appeared in Conexiones and the
			// contact card had no projects to show. The signed token already
			// carries the authority DID and the owner's own triple; write the
			// same contact here, with no new endpoint or credential.
			joinWarnings := []string{
				"El propietario no estaba disponible; la invitación firmada se verificó localmente y el proyecto se sirve desde el custodio.",
			}
			if claims, cerr := ValidateJoinTokenByDID(req.Token); cerr == nil && claims != nil {
				writeJoinerOwnerContact(s, claims.Issuer, "", claims.ServerURL, claims.TcAddr, "", joinWarnings)
			}
			writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
				"project_id":   projID,
				"project_name": "", // the browser falls back to payload.project_name
				"folder_path":  "/",
				"access":       "rw",
				"server_url":   custURL,
				"tc_addr":      tcAddr,
				"tc_port":      tcPort,
				"warnings": []string{
					"El propietario no estaba disponible; la invitación firmada se verificó localmente y el proyecto se sirve desde el custodio.",
				},
			})
			return
		}
		// El error del dial va con JSON escapado: si el string del error
		// contiene comillas, http.Error interpola y rompe el body, y el
		// front solo muestra el código (p. ej. "502") sin la causa real.
		writeJSONError(w, http.StatusBadGateway, "no se pudo contactar al propietario por tailcat: "+err.Error())
		return
	}
	defer joinResp.Body.Close()
	if joinResp.StatusCode != http.StatusOK {
		http.Error(w, `{"error":"el propietario rechazo el token"}`, joinResp.StatusCode)
		return
	}
	var invite struct {
		Valid       bool   `json:"valid"`
		ProjectID   int64  `json:"project_id"`
		ProjectName string `json:"project_name"`
		FolderPath  string `json:"folder_path"`
		Access      string `json:"access"`
		ExpiresAt   string `json:"expires_at"`
	}
	if err := json.NewDecoder(joinResp.Body).Decode(&invite); err != nil {
		http.Error(w, `{"error":"respuesta inesperada del propietario"}`, http.StatusBadGateway)
		return
	}

	// Step 2: /api/project/join/accept (creates the collaborator user on the
	// owner and returns the credentials for the delta sync). Register the
	// local operator identity as the display_name so the owner's member list
	// shows this machine instead of a faceless collab_<id>_<ts> username.
	// The joiner tunnel pair rides along for the owner-side contact fill
	// (22.11-01, D-15); network may be nil in unit tests.
	// 22.12-08 (G-22.12-1-5): the joiner's TRUE DID rides along too,
	// resolved server-side via GetOrCreateIdentity on THIS instance (the
	// joiner). A client-supplied joiner_did is never read — the proxy
	// request struct above carries no such field, so the JSON decoder drops
	// unknown keys and no client value can influence identity. The DID is
	// correlation-only (D-07): it unifies the inviter-side contact row,
	// never grants access (the bearer-token check above is the auth).
	// Best-effort like the tunnel pair: empty is tolerated by the accept.
	var joinerTailcat, joinerServerURL string
	if s.network != nil {
		joinerTailcat = s.network.GetTailcatAddr()
		joinerServerURL = s.network.GetExternalURL()
	}
	acceptBody, _ := json.Marshal(map[string]string{
		"token":        req.Token,
		"display_name": collaboratorIdentityName(s.database),
		"tailcat_addr": joinerTailcat,
		"server_url":   joinerServerURL,
		"joiner_did":   joinerDID,
	})
	acceptResp, err := hc.Post(req.ServerURL+"/api/project/join/accept", "application/json", bytes.NewReader(acceptBody))
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "no se pudo completar el alta: "+err.Error())
		return
	}
	defer acceptResp.Body.Close()
	if acceptResp.StatusCode != http.StatusOK {
		http.Error(w, `{"error":"el propietario rechazo el alta del colaborador"}`, acceptResp.StatusCode)
		return
	}
	var accepted struct {
		ProjectID   int64  `json:"project_id"`
		ProjectName string `json:"project_name"`
		FolderPath  string `json:"folder_path"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		// 22.12-12 (G-22.12-2-1): the owner's DID and tunnel triple plus the
		// warn-only step list ride in the accept response (already produced
		// by ProjectJoinAcceptHandler, projects.go:1240-1259). This decode
		// is the server-side point that holds them — correlation-only, never
		// relayed onward to the browser (T-22.12-12-01).
		// 22.12-17 (G-22.12-3-5): the owner's true display name rides here
		// so the joiner can write the owner contact with the real name
		// immediately instead of the DID-tail default.
		OwnerDID           string   `json:"owner_did"`
		OwnerName          string   `json:"owner_name"`
		ServerURL          string   `json:"server_url"`
		TailcatAddr        string   `json:"tailcat_addr"`
		TailcatPort        int      `json:"tailcat_port"`
		CustodianServerURL string   `json:"custodian_server_url"`
		CustodianTcAddr    string   `json:"custodian_tc_addr"`
		CustodianTcPort    int      `json:"custodian_tc_port"`
		Warnings           []string `json:"warnings"`
	}
	if err := json.NewDecoder(acceptResp.Body).Decode(&accepted); err != nil {
		http.Error(w, `{"error":"respuesta inesperada del propietario"}`, http.StatusBadGateway)
		return
	}

	if accepted.ProjectID == 0 {
		accepted.ProjectID = invite.ProjectID
	}
	if accepted.ProjectName == "" {
		accepted.ProjectName = invite.ProjectName
	}
	if accepted.FolderPath == "" {
		accepted.FolderPath = invite.FolderPath
	}

	// 22.12-12 (G-22.12-2-1): the joiner-side owner-contact write runs HERE,
	// inside the server-side join request that holds the decoded owner accept
	// response — before the outcome is relayed. The registration handler
	// (server_remote.go) never sees owner_did, so the write cannot live there;
	// the write targets only the joiner's own DB, DID-first with the D-06
	// name guard, and owner_did never crosses onward to the browser.
	writeJoinerOwnerContact(s, accepted.OwnerDID, accepted.OwnerName, accepted.ServerURL, accepted.TailcatAddr, accepted.ProjectName, accepted.Warnings)

	// The owner returns the owner's triple for the contact vault and, for
	// hosted projects, a separate custodian triple for the remote row. A
	// share link minted before hosting carries the authority's own URL; use
	// the custodian fields when present (PRODUCT cadena de custodia).
	joinServerURL := req.ServerURL
	if strings.TrimSpace(accepted.CustodianServerURL) != "" {
		joinServerURL = accepted.CustodianServerURL
	}
	joinTcAddr := req.TcAddr
	if strings.TrimSpace(accepted.CustodianTcAddr) != "" {
		joinTcAddr = accepted.CustodianTcAddr
	}
	joinTcPort := req.TcPort
	if accepted.CustodianTcPort > 0 {
		joinTcPort = accepted.CustodianTcPort
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"project_id":   accepted.ProjectID,
		"project_name": accepted.ProjectName,
		"folder_path":  accepted.FolderPath,
		"access":       invite.Access,
		"username":     accepted.Username,
		"password":     accepted.Password,
		"server_url":   joinServerURL,
		"tc_addr":      joinTcAddr,
		"tc_port":      joinTcPort,
	})
}

// proxyJoinerDID resolves this instance's real Ed25519 DID server-side. It is
// correlation-only: the browser never supplies it (T-22.12-12-01).
func proxyJoinerDID(s *Server) string {
	if s == nil || s.database == nil {
		return ""
	}
	ident, err := NewIdentityHandler(s.database).GetOrCreateIdentity()
	if err != nil || ident == nil {
		slog.Warn("remote-project-join-proxy: failed to resolve joiner identity", "error", err)
		return ""
	}
	return ident.UserID
}

// offlineJoinGrant verifies the authority-signed invitation token locally and
// returns the custodian triple it names. It runs only when the authority hop is
// unreachable but the custodian is still serving (PRODUCT "entrega diferida").
// The predicate mirrors handleAcceptShare's offline branch: valid Ed25519
// signature, issuer, addressed recipient, live project and no revocation. It
// never mints a credential or approves anything — the token is the grant
// (INV-01/02/10). Fail closed on any uncertainty.
func offlineJoinGrant(s *Server, token, joinerDID string) (projectID int64, issuer, custURL, tcAddr string, tcPort int, ok bool) {
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil || strings.TrimSpace(claims.Issuer) == "" ||
		claims.ProjectID <= 0 || strings.TrimSpace(claims.Audience) == "" {
		return 0, "", "", "", 0, false
	}
	if s == nil || s.database == nil {
		return 0, "", "", "", 0, false
	}
	if joinerDID != "" && !strings.EqualFold(normalizeInviteDID(claims.Audience), normalizeInviteDID(joinerDID)) {
		return 0, "", "", "", 0, false
	}
	revoked, revokeErr := hostedCopyRevoked(s.database, claims.ProjectID)
	if revokeErr != nil || revoked {
		return 0, "", "", "", 0, false
	}
	custURL = strings.TrimSpace(claims.CustodianURL)
	if custURL == "" {
		custURL = strings.TrimSpace(claims.ServerURL)
	}
	if custURL == "" {
		return 0, "", "", "", 0, false
	}
	tcAddr = strings.TrimSpace(claims.CustodianTcAddr)
	if tcAddr == "" {
		tcAddr = strings.TrimSpace(claims.TcAddr)
	}
	tcPort = claims.CustodianTcPort
	if tcPort == 0 {
		tcPort = claims.TcPort
	}
	return claims.ProjectID, claims.Issuer, custURL, tcAddr, tcPort, true
}

// 22.12-12 (G-22.12-2-1): fixed Spanish templates for the joiner-side
// owner-contact step — never raw err text (T-22.12-12-03), never fatal.
const (
	joinOwnerDIDMissingWarning = "No se pudo guardar el contacto del propietario: la respuesta de alta no incluía su identidad (DID), así que el contacto no se creó."
	joinOperatorWarning        = "No se pudo guardar el contacto del propietario: esta instancia no tiene un usuario operador configurado."
	joinContactFailedWarning   = "No se pudo guardar el contacto del propietario; el proyecto se unió correctamente, pero el contacto no aparecerá en Conexiones."
)

// writeJoinerOwnerContact is the joiner-side owner-contact write for the
// token/proxy leg (22.12-12, G-22.12-2-1). It runs server-side inside
// handleRemoteProjectJoinProxy — the only point that holds the decoded owner
// accept response (owner DID + tunnel triple). The write targets the joiner's
// OWN database via UpsertContactByDID, DID-first with the D-06 name guard;
// owner_did is correlation-only and is never relayed onward to the browser
// (T-22.12-12-01). Every dropped step emits an English slog plus a Spanish
// activity row so the loss surfaces in Alertas instead of vanishing
// (T-22.12-12-03). Best-effort: a failure never fails the join.
// Root cause hypothesis (D-19): writeJoinerOwnerContact is best-effort and the
// operator id can be unresolved on some joiner instances (GetOperatorUserID
// returns 0/err), which silently skips the owner contact write. Even when a
// warning is logged, attributing it to user_id 0 makes GetActivity hide it (its
// INNER JOIN on users drops user_id 0), so the failure vanished from Alertas.
// Fix: keep best-effort, but never attribute a warning to user_id 0 — fall
// back to the first available user so the activity row stays visible, and
// always emit slog.Warn + an activity row naming the failed step.
func writeJoinerOwnerContact(s *Server, ownerDID, ownerName, ownerServerURL, ownerTailcatAddr, projectName string, warnings []string) {
	if s == nil || s.database == nil {
		return
	}
	operatorID, err := s.database.GetOperatorUserID()
	// Resolve a usable id for logging even when the operator is unresolved,
	// so the warning is not attributed to user_id 0 (which GetActivity hides).
	logUserID := operatorID
	if err != nil || logUserID <= 0 {
		if users, uerr := s.database.ListUsers(); uerr == nil && len(users) > 0 {
			logUserID = users[0].ID
			// Fall back to the first available user so the contact write is
			// not silently skipped when operator_user_id is unset.
			operatorID = users[0].ID
			err = nil
		}
	}
	if err != nil || operatorID <= 0 {
		slog.Warn("remote-project-join-proxy: operator unresolved; skipping owner contact",
			"error", err, "project", projectName)
		_ = s.database.LogActivity(logUserID, "join_warning", projectName, joinOperatorWarning)
		persistJoinWarnings(s, logUserID, projectName, warnings)
		return
	}
	persistJoinWarnings(s, operatorID, projectName, warnings)
	if strings.TrimSpace(ownerDID) == "" {
		slog.Warn("remote-project-join-proxy: owner DID absent; skipping owner contact", "project", projectName)
		_ = s.database.LogActivity(operatorID, "join_warning", projectName, joinOwnerDIDMissingWarning)
		return
	}
	name := joinerOwnerContactName(s.database, operatorID, ownerDID, ownerName)
	if _, cerr := s.database.UpsertContactByDID(operatorID, ownerDID, name, ownerTailcatAddr, ownerServerURL); cerr != nil {
		slog.Warn("remote-project-join-proxy: failed to store owner contact",
			"error", cerr, "project", projectName)
		_ = s.database.LogActivity(operatorID, "join_contact_failed", projectName, joinContactFailedWarning)
	}
}

// joinerOwnerContactName applies the D-06 name guard on the joiner side: a
// non-empty stored name is never clobbered, so the DID-suffix default is
// passed only when the row has no name yet (an empty incoming value makes the
// upsert's COALESCE keep the stored name). Without this guard the
// `Usuario <últimos 8>` default — neither username- nor DID-shaped — would win
// over a customized stored name through effectiveDisplayName's
// most-recent-wins branch. Read-only scan; the only writer stays the upsert.
// joinerOwnerContactName resolves the name to store for the owner contact on
// the joiner's DB. The relayed owner_name (the owner's true human display
// name from the accept response) wins on a fresh row; only when it is absent
// does the DID-tail "Usuario <tail>" default apply. A non-empty stored name is
// never clobbered (the upsert's D-06 COALESCE guard preserves it).
func joinerOwnerContactName(d *db.Database, operatorID int64, ownerDID, ownerName string) string {
	if ownerName = strings.TrimSpace(ownerName); ownerName != "" && !db.IsUsernameShaped(ownerName) && !db.IsDIDShape(ownerName) {
		return ownerName
	}
	if d == nil || len(ownerDID) < 8 {
		return ""
	}
	if contacts, err := d.GetContacts(operatorID); err == nil {
		for _, c := range contacts {
			if c.DID == ownerDID && strings.TrimSpace(c.DisplayName) != "" {
				return ""
			}
		}
	}
	return "Usuario " + ownerDID[len(ownerDID)-8:]
}

// persistJoinWarnings mirrors the owner's warn-only step list onto the joiner's
// own DB as activity rows (22.12-12, task 2): an owner-side step that failed
// (contact, invite marking, activity logging) stays visible in the joiner's
// Alertas instead of vanishing with the relayed response. Best-effort, never
// fatal, never raw err text (the strings come from the owner's fixed Spanish
// templates).
func persistJoinWarnings(s *Server, userID int64, projectName string, warnings []string) {
	if s == nil || s.database == nil || len(warnings) == 0 {
		return
	}
	for _, w := range warnings {
		if strings.TrimSpace(w) == "" {
			continue
		}
		if err := s.database.LogActivity(userID, "join_warning", projectName, w); err != nil {
			slog.Warn("remote-project-join-proxy: failed to persist join warning", "error", err)
		}
	}
}
