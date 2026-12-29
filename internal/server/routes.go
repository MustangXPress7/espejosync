package server

import (
	"fmt"
	"io/fs"
	"net/http"
)

// inboxReadAuth accepts either the owner gate cookie or the existing syncAuth
// Basic Auth on the single /api/sync/inbox pattern. It invents no new scheme:
// both branches delegate to the same middleware already used elsewhere in
// this table (INV-18, T-23.18-11). The handler DID-scopes Basic Auth callers
// and keeps the owner UI's all=1 behaviour on the cookie branch.
func (s *Server) inboxReadAuth(next http.Handler) http.Handler {
	gateHandler := GateMiddleware(s.gate)(next)
	syncHandler := AuthMiddlewareWithLimiter(s.database, s.syncLimiter)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(gateCookieName); err == nil && s.gate.validateGateCookie(cookie.Value) {
			gateHandler.ServeHTTP(w, r)
			return
		}
		syncHandler.ServeHTTP(w, r)
	})
}

// registerRoutes wires every HTTP endpoint onto mux. Extracted from Start()
// (FASE 5) so the full route table lives in one auditable place; it is not a
// separate package because the handlers de-referencing s.* internals (gate,
// sync, webdav…) would require circular imports through a router package.
//
// Rule of thumb when adding an endpoint: register it here, never inside
// Start().
func (s *Server) registerRoutes(mux *http.ServeMux) error {
	// Health/version: públicos para monitoreo (no exponen datos de usuario)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/version", s.handleVersion)

	// Gate + HTML (siempre accesibles)
	mux.HandleFunc("/gate", s.handleGatePage)
	mux.HandleFunc("/api/gate", s.gate.handleStatus)
	mux.HandleFunc("/api/gate/setup", s.gate.handleSetup)
	mux.HandleFunc("/api/gate/validate", s.gate.handleValidate)
	mux.HandleFunc("/api/gate/lock", s.gate.handleLock)
	mux.HandleFunc("/api/gate/status", s.gate.handleStatus)

	// HTML served pages (no requieren gate cookie — el frontend gestiona redir)
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/dashboard", s.handleDashboard)

	// Serve /static/* from the embedded web/static directory.
	// The embed directive in main.go is `//go:embed web`, so inside the
	// embed.FS the files live under "web/static/...". We extract that
	// subtree and strip the "/static/" URL prefix so a request to
	// "/static/style.css" maps to "web/static/style.css" in the FS.
	staticSub, err := fs.Sub(s.webFS, "web/static")
	if err != nil {
		return fmt.Errorf("failed to locate embedded web/static: %w", err)
	}
	// 23.17.1 (bug 4): los bundles y los fragmentos de vista viven en embed.FS
	// y cambian en cada build. Un caché heurístico del navegador deja la UI del
	// servidor parcialmente pintada hasta un Ctrl+F5. Forzar revalidación hace
	// que cada conexión nueva cargue la versión realmente embedida.
	staticFiles := http.StripPrefix("/static/", http.FileServer(http.FS(staticSub)))
	mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		staticFiles.ServeHTTP(w, r)
	}))

	// Todo lo demás requiere gate desbloqueado
	gateMW := GateMiddleware(s.gate)

	// User profile (requiere gate)
	mux.Handle("/api/user/profile", gateMW(http.HandlerFunc(s.gate.handleProfile)))
	mux.Handle("/api/user/profile/update", gateMW(http.HandlerFunc(s.gate.handleUpdateProfile)))

	// Identity (global Ed25519 identity)
	mux.Handle("/api/identity", gateMW(http.HandlerFunc(s.identity.handleIdentity)))
	mux.Handle("/api/identity/public-key", gateMW(http.HandlerFunc(s.identity.handleIdentityPublicKey)))

	// Build external server URL for invite tokens (fallback, recalculated
	// dynamically per invite)
	scheme := "http"
	if s.tlsEnabled {
		scheme = "https"
	}
	s.invites.ServerURL = fmt.Sprintf("%s://localhost:%d", scheme, s.config.Server.Port)

	// APIs de gestión (protegidas por gate)
	mux.Handle("/api/projects", gateMW(s.projects))
	mux.Handle("/api/projects/members", gateMW(s.members))
	// Hub "Conexiones viables" (R22-07): usuarios de otros proyectos del mismo
	// owner que aún no son miembros de este — lectura, owner-only.
	mux.Handle("/api/projects/known-members", gateMW(s.known))
	// "Mis conexiones" (22-20): el mismo hub, agregado sobre todos los
	// proyectos del owner, para pintarlo como sección del dashboard.
	mux.Handle("/api/projects/connections", gateMW(s.connections))
	mux.Handle("/api/projects/invites", gateMW(s.invites))
	mux.Handle("/api/files", gateMW(s.files))
	mux.Handle("/api/files/", gateMW(s.files))
	mux.Handle("/api/users", gateMW(http.HandlerFunc(s.admin.ListUsers)))
	mux.Handle("/api/users/create", gateMW(http.HandlerFunc(s.admin.CreateUser)))
	mux.Handle("/api/users/update", gateMW(http.HandlerFunc(s.admin.UpdateUser)))
	mux.Handle("/api/users/delete", gateMW(http.HandlerFunc(s.admin.DeleteUser)))
	mux.Handle("/api/users/server-admin/grant", gateMW(http.HandlerFunc(s.admin.GrantServerAdmin)))
	mux.Handle("/api/users/server-admin/revoke", gateMW(http.HandlerFunc(s.admin.RevokeServerAdmin)))
	mux.Handle("/api/contacts/", gateMW(s.contacts))
	// Exact bare root (qt5): without it ServeMux 301s POST /api/contacts to
	// /api/contacts/, which a redirect-following client degrades to a GET 200
	// list — a false success that never ran the POST effect (INV-12/13).
	mux.Handle("/api/contacts", gateMW(s.contacts))
	// Contact-request answer (public, token-authorized): the peer that accepted
	// a contact request calls back here so both sides finish with the other's
	// DID and addresses. The exact pattern beats the /api/contacts/ subtree on
	// purpose — requester and peer share no gate cookie.
	mux.Handle(contactRequestAnswerPath, http.HandlerFunc(s.contacts.handleContactRequestAnswer))
	mux.Handle("/api/projects/pending", gateMW(s.pending))
	mux.Handle("/api/projects/persistent", gateMW(s.persistent))
	// Exclusiones permanentes (D-03/D-06): montaje gate para el navegador.
	// Mismo handler que /api/sync/exclusions; el scope check real vive en el
	// handler, no en el middleware.
	mux.Handle("/api/projects/exclusions", gateMW(s.exclusions))
	// Ping status (22-23): gate mount para la UI del colaborador.
	mux.Handle("/api/projects/ping-status", gateMW(http.HandlerFunc(handleProjectPingStatus(s.database))))
	// Papelera (R22-08): lo que un borrado del propietario apartó en vez de
	// destruirlo. El handler distingue listar / restaurar / eliminar por el
	// sufijo de la ruta, y el scope por usuario vive en el propio handler.
	mux.Handle("/api/trash", gateMW(s.trash))
	mux.Handle("/api/trash/restore", gateMW(s.trash))
	mux.Handle("/api/trash/purge", gateMW(s.trash))
	mux.Handle("/api/activity", gateMW(s.activity))
	// Parking: una vista normalizada de las colas que esperan decisión o
	// entrega (pending_changes, pending_inbox, bridge_queues). Primer corte:
	// solo lectura; los writers se unifican en el siguiente.
	mux.Handle("/api/parking", gateMW(http.HandlerFunc(s.handleParking)))
	// Cancelar envío en tránsito (POST {id, source}): autorización por propiedad
	// del proyecto, operador para filas globales, limpia locks de owner_push.
	mux.Handle("/api/parking/cancel", gateMW(http.HandlerFunc(s.handleParkingCancel)))
	// 23.19-10 (Task 5): limpieza de filas ya entregadas en «Pendientes».
	mux.Handle("/api/parking/ack-fulfilled", gateMW(http.HandlerFunc(s.handleParkingAckFulfilled)))

	// Check de integridad de BD (F-23-01, fase 23): report-only, detras de gateMW.
	mux.Handle("/api/db/integrity", gateMW(http.HandlerFunc(s.handleDBIntegrity)))

	// Uniones (join endpoints son públicos — autenticación vía token firmado).
	// D-30/B2: la segunda invitación de proyecto se retiró; la única admisión
	// es conexión aceptada + grant de la autoridad.
	mux.Handle("/api/project/join", http.HandlerFunc(s.join.ServeHTTP))
	mux.Handle("/api/project/join/accept", http.HandlerFunc(s.joinAccept.ServeHTTP))
	mux.Handle("/api/remote-projects", gateMW(http.HandlerFunc(s.handleRemoteProjects)))
	mux.Handle("/api/remote-projects/pending-changes", gateMW(http.HandlerFunc(s.handleRemoteProjectPendingChanges)))
	mux.Handle("/api/remote-projects/{id}/local-changes", gateMW(http.HandlerFunc(s.handleRemoteProjectLocalChanges)))
	mux.Handle("/api/remote-projects/preview-join", gateMW(http.HandlerFunc(s.handleRemoteProjectJoinProxy)))
	mux.Handle("/api/remote-projects/push", gateMW(http.HandlerFunc(s.handleRemoteProjectPush)))
	mux.Handle("/api/remote-projects/pull", gateMW(http.HandlerFunc(s.handleRemoteProjectPull)))
	mux.Handle("/api/remote-projects/push/status", gateMW(http.HandlerFunc(s.handleTransferStatus)))
	// 22.12-01 (D-01/D-02): background accept-pull progress, same shape as
	// push status with phase pull. gateMW like every status route: an
	// unauthenticated poll must never leak transfer state (T-22.12-02,
	// F-UAT-14 lesson — mux-registered and mux-tested).
	mux.Handle("/api/remote-projects/pull/status", gateMW(http.HandlerFunc(s.handlePullStatus)))
	mux.Handle("/api/remote-projects/incoming", gateMW(http.HandlerFunc(s.handleRemoteProjectIncoming)))
	// 23.4-06: project revoke from a server (public, like share-incoming) and
	// local revoke on the owner side (gate-protected).
	mux.Handle("/api/remote-projects/revoke", http.HandlerFunc(s.handleRemoteProjectRevoke))
	mux.Handle("/api/remote-projects/revoke-local", gateMW(http.HandlerFunc(s.handleRemoteProjectRevokeLocal)))
	// 23.4 fix: owner registers its own remote_projects row for toggle state
	mux.Handle("/api/remote-projects/own-register", gateMW(http.HandlerFunc(s.handleRemoteProjectOwnRegister)))
	mux.Handle("/api/remote-projects/incoming/decide", gateMW(http.HandlerFunc(s.handleRemoteProjectIncomingDecide)))
	mux.Handle("/api/remote-projects/incoming/decide-all", gateMW(http.HandlerFunc(s.handleRemoteProjectIncomingDecideAll)))
	mux.Handle("/api/remote-projects/incoming/diff", gateMW(http.HandlerFunc(s.handleRemoteProjectIncomingDiff)))
	// INV-12 / D-24.7-13: download ack real — confirma que el archivo del cambio
	// entrante está disponible en el árbol local antes de afirmar la descarga.
	mux.Handle("/api/remote-projects/incoming/download", gateMW(http.HandlerFunc(s.handleRemoteProjectIncomingDownload)))
	mux.Handle("/api/remote-projects/bridge-register", gateMW(http.HandlerFunc(s.handleRemoteProjectRegisterBridge)))

	// Backup policy endpoints (FASE 8): list/restore/download/delete backups
	mux.Handle("/api/remote-projects/backups", gateMW(http.HandlerFunc(s.handleRemoteProjectBackups)))
	mux.Handle("/api/remote-projects/backups/restore", gateMW(http.HandlerFunc(s.handleRestoreBackup)))
	mux.Handle("/api/remote-projects/backups/download", gateMW(http.HandlerFunc(s.handleDownloadBackup)))
	mux.Handle("/api/remote-projects/backups/delete", gateMW(http.HandlerFunc(s.handleDeleteBackup)))

	// Bridge API (FASE 6): store-and-forward para nodos puente.
	// push/pull son llamados desde otras instancias con Basic Auth del
	// colaborador/miembro; status/enable/disable solo los usa la UI (gate).
	bridgeAuth := AuthMiddlewareWithLimiter(s.database, s.limiter)
	mux.Handle("/api/bridge/push", bridgeAuth(http.HandlerFunc(s.bridge.handleBridgePush)))
	mux.Handle("/api/bridge/push/cancel", bridgeAuth(http.HandlerFunc(s.bridge.handleBridgePushCancel)))
	mux.Handle("/api/bridge/pull", bridgeAuth(http.HandlerFunc(s.bridge.handleBridgePull)))
	mux.Handle("/api/bridge/force-push", bridgeAuth(http.HandlerFunc(s.bridge.handleBridgeForcePush)))
	mux.Handle("/api/bridge/status", gateMW(http.HandlerFunc(s.bridge.handleBridgeStatus)))
	mux.Handle("/api/bridge/enable", gateMW(http.HandlerFunc(s.bridge.handleBridgeEnable)))
	mux.Handle("/api/bridge/disable", gateMW(http.HandlerFunc(s.bridge.handleBridgeDisable)))

	// WebDAV (auth básica del usuario-proyecto)
	mux.Handle("/webdav/", AuthMiddlewareWithLimiter(s.database, s.limiter)(s.webdav))

	// Browse directories (for folder picker UI)
	mux.Handle("/api/browse", gateMW(http.HandlerFunc(s.handleBrowse)))

	// Network config (trailing slash = prefix match in Go 1.22+).
	mux.Handle("/api/network/", gateMW(s.network))
	// Exact bare root (qt5): same 301 POST->GET false-success hazard as
	// /api/contacts — POST /api/network?action=... must reach the handler.
	mux.Handle("/api/network", gateMW(s.network))

	// Firewall status & diagnostics (behind gate)
	mux.Handle("/api/network/firewall-status", gateMW(http.HandlerFunc(s.network.handleFirewallStatus)))

	// Onboarding readiness (behind gate — single-call "am I ready?" for the panel)
	mux.Handle("/api/network/readiness", gateMW(http.HandlerFunc(s.network.handleReadiness)))

	// Unified network health status (27c-gap)
	mux.Handle("/api/network/status", gateMW(http.HandlerFunc(s.network.handleUnifiedStatus)))

	// Modo preferido al arrancar (27d-gap): GET devuelve el valor actual y el
	// último modo correcto; POST {"mode":"auto|lan|tailcat"} lo cambia. El mismo
	// POST también cuelga de /api/network?action=set_preferred_mode para poder
	// reutilizar el helper networkAction() del resto de controles de red.
	mux.Handle("/api/network/preferred-mode", gateMW(http.HandlerFunc(s.network.handlePreferredMode)))

	// LAN peer discovery (behind gate — you must be logged in to see peers)
	mux.Handle("/api/network/peers", gateMW(http.HandlerFunc(s.network.handleListPeers)))
	mux.Handle("/api/network/discovery", gateMW(http.HandlerFunc(s.network.handleDiscoveryStatus)))

	// LAN pairing: share a project with a discovered peer (behind gate)
	mux.Handle("/api/network/share", gateMW(http.HandlerFunc(s.network.handleShare)))

	// LAN share: request / incoming / list / accept / reject
	mux.Handle("/api/network/share-request", gateMW(http.HandlerFunc(s.network.handleShare)))
	mux.Handle("/api/network/share-incoming", http.HandlerFunc(s.network.handleShareIncoming))
	mux.Handle("/api/network/shares", gateMW(http.HandlerFunc(s.network.handleListShares)))
	mux.Handle("/api/network/shares/accept", gateMW(http.HandlerFunc(s.network.handleAcceptShare)))
	mux.Handle("/api/network/shares/reject", gateMW(http.HandlerFunc(s.network.handleRejectShare)))

	// 23.15-03 (D-11/D-12/INV-18): el colaborador NO tiene superficie de hub.
	// Su único camino es esta ruta de sync —reutiliza el botón «Enviar»—, tras
	// Basic Auth y la delegación del propietario. Todas las rutas de hub siguen
	// detrás de gateMW; no se registra ninguna ruta parametrizada por DID de
	// colaborador, así que no puede usar el servidor como hosting gratuito.
	// Capacidades, borrado alojado y decisión siguen siendo exclusivas del
	// propietario/operador en rutas ya existentes (sin panel nuevo).
	// Sincronización entre instancias. Rutas explícitas (sin patrón subtree
	// /api/sync/) para que cada endpoint quede detrás del middleware correcto:
	// push/pull/file usan Basic Auth del colaborador; review/decide usan la
	// cookie de gate del propietario.
	syncAuth := AuthMiddlewareWithLimiter(s.database, s.syncLimiter)
	// B+C (owner decision 2026-12-02): the authority-signed token is no longer
	// read-only. It is accepted on push as well as on pull/file/manifest; a
	// verified token may submit a change, which still waits in parking until
	// the authority decides (INV-01/04). Decide routes stay behind the gate
	// cookie — a token can never approve.
	readTokenAuth := ReadTokenAuth(s.database, syncAuth)
	mux.Handle("/api/sync/push", readTokenAuth(http.HandlerFunc(s.sync.handlePush)))
	mux.Handle("/api/sync/pull", readTokenAuth(http.HandlerFunc(s.sync.handlePull)))
	mux.Handle("/api/sync/file", readTokenAuth(http.HandlerFunc(s.sync.handleFile)))
	mux.Handle("/api/sync/manifest", readTokenAuth(http.HandlerFunc(s.sync.handleManifestGet)))
	mux.Handle("/api/sync/push-to-server", syncAuth(s.inbox))
	// 23.18 WR-06: one pattern, two existing auth paths. The owner UI arrives
	// with a gate cookie; a recipient holding only a DID uses the same Basic
	// Auth as the other /api/sync/* instance routes. No DID query parameter,
	// second endpoint or new handler (T-23.18-11).
	mux.Handle("/api/sync/inbox", s.inboxReadAuth(s.inbox))
	// Exclusiones permanentes (D-03/D-06): montaje Basic Auth para llamadas
	// instancia-a-instancia. El mismo handler sirve el montaje gate
	// (/api/projects/exclusions); las credenciales solo identifican al
	// llamador, el scope check (miembro lee / owner escribe) vive en el handler.
	mux.Handle("/api/sync/exclusions", syncAuth(s.exclusions))
	// Ping status (22-23): dual-mount como exclusiones. Basic Auth para el
	// colaborador que hace polling contra el owner; gate para la UI del
	// colaborador que consulta su propio servidor.
	mux.Handle("/api/sync/ping-status", syncAuth(http.HandlerFunc(s.sync.handlePingStatus)))
	mux.Handle("/api/sync/upload/init", syncAuth(http.HandlerFunc(s.sync.handleUploadInit)))
	mux.Handle("/api/sync/upload/chunk", syncAuth(http.HandlerFunc(s.sync.handleUploadChunk)))
	mux.Handle("/api/sync/upload/status", syncAuth(http.HandlerFunc(s.sync.handleUploadStatus)))
	mux.Handle("/api/sync/upload/complete", syncAuth(http.HandlerFunc(s.sync.handleUploadComplete)))
	// WebRTC señalización (RP-03): mismo nivel de confianza que /api/sync/*
	mux.Handle("/api/transport/offer", syncAuth(http.HandlerFunc(s.sync.handleTransportOffer)))

	// TLS: CA download + certificate management (endpoints expected by the Red tab UI)
	mux.Handle("/api/cert/ca", gateMW(http.HandlerFunc(s.network.handleCertCA)))
	mux.Handle("/api/network/tls/regenerate", gateMW(http.HandlerFunc(s.network.handleTLSRegenerate)))
	mux.Handle("/api/network/tls/custom", gateMW(http.HandlerFunc(s.network.handleTLSCustom)))
	mux.Handle("/api/sync/decide", gateMW(http.HandlerFunc(s.sync.handleDecide)))
	mux.Handle("/api/sync/decision-matrix", gateMW(http.HandlerFunc(s.sync.handleDecisionMatrix)))
	mux.Handle("/api/sync/force-push", gateMW(http.HandlerFunc(s.sync.handleForcePush)))
	// F-UAT-14 (owner UAT 2026-10-13): /api/sync/resolve (+ pending-diff, the
	// owner-modal diff source) were NEVER registered here — explicit patterns
	// mean no subtree fallback, so both 404'd in production while unit tests
	// (which call the handlers directly, bypassing the mux) stayed green.
	// That is why every sentenciador conflict action failed with an empty
	// body the toast could not surface.
	mux.Handle("/api/sync/resolve", gateMW(http.HandlerFunc(s.sync.handleResolve)))
	mux.Handle("/api/sync/pending-diff", gateMW(http.HandlerFunc(s.sync.handlePendingDiff)))
	// D-05/D-06: apertura con la app del sistema del archivo staged/local de un
	// cambio. Ruta explícita tras gateMW (F-UAT-14): sin subtree fallback, la
	// auth real de la cookie y el guard de propiedad viven en el handler.
	mux.Handle("/api/sync/open-external", gateMW(http.HandlerFunc(s.handleOpenChangeExternal)))
	// 23.19-07 (D-05/D-06 matizados por el owner 2026-11-28): vista previa en la
	// app de cualquier archivo renderizable. Misma ruta explícita tras gateMW y
	// el mismo guard de propiedad + pathguard que open-external; 415 para los
	// tipos no renderizables, que caen al botón «Abrir» ya existente.
	mux.Handle("/api/sync/preview", gateMW(http.HandlerFunc(s.handlePreviewChange)))

	// Ubicación física de un proyecto
	mux.Handle("/api/projects/location", gateMW(http.HandlerFunc(s.handleProjectLocation)))

	// Cierre de la app para la reubicación rústica (22.11-05 D-11): el
	// handler es operator-only; gateMW aporta la autenticación.
	mux.Handle("/api/app/close", gateMW(http.HandlerFunc(s.handleAppClose)))

	// Carpeta de datos del servidor (23.2): consulta y movimiento (operator-only).
	mux.Handle("/api/server/data-folder", gateMW(http.HandlerFunc(s.handleServerDataFolder)))
	mux.Handle("/api/server/data-folder/move", gateMW(http.HandlerFunc(s.handleServerDataFolderMove)))
	mux.Handle("/api/server/pick-folder", gateMW(http.HandlerFunc(s.handleServerPickFolder)))
	// 23.15 (D-17/D-18): cuota global del servidor, operator-only. El aviso
	// persistente se consume en el panel «añadir a servidor» ya existente, sin
	// pantalla ni ruta de UI nueva (INV-18). Tras gateMW, igual que pull/status.
	mux.Handle("/api/server/capacity", gateMW(http.HandlerFunc(s.handleServerCapacity)))
	// Reset de instancia (23.2): salir del modo servidor (operator-only).
	mux.Handle("/api/server/reset", gateMW(http.HandlerFunc(s.handleResetInstance)))

	// Toggle de silenciar toasts de sync (23.2 D-17): operator-only.
	mux.Handle("/api/settings/sync-toast-silenced", gateMW(http.HandlerFunc(s.handleSyncToastSilenced)))
	// Configuración de TTL del parking (GET/POST): solo operador, clamp 1-30.
	mux.Handle("/api/settings/parking-ttl", gateMW(http.HandlerFunc(s.handleParkingTTLEndpoint)))
	// Intervalo de auto-sync del servidor (GET/POST): solo operador, segundos.
	mux.Handle("/api/settings/autosync-interval", gateMW(http.HandlerFunc(s.handleAutoSyncIntervalEndpoint)))
	// Idioma de la UI (GET/POST): solo operador. Selector reusa settings-general (INV-18), sin superficie nueva.
	mux.Handle("/api/settings/language", gateMW(http.HandlerFunc(s.handleLanguageSetting)))
	// 23.19-10 (owner): el ajuste de ámbito del filtro se retira; la regla por
	// extensión es global y el proyecto la sobreescribe archivo por archivo.
	// 23.19-10 (Task 1): reglas por extensión de toda la aplicación, solo operador.
	mux.Handle("/api/settings/extension-rules", gateMW(http.HandlerFunc(s.handleExtensionRulesSettingsEndpoint)))
	// 24.21-rectificacion: escaneo global de extensiones en todos los proyectos
	// para poblar la política global de extensión (recicla ScanProjectExtensions
	// de la version por proyecto retirada en 24.21). Solo operador.
	mux.Handle("/api/settings/extension-rules/scan", gateMW(http.HandlerFunc(s.handleExtensionRulesScanEndpoint)))
	// 24-02 (Q24-03): arranque con el sistema vía HKCU Run, solo operador.
	// Detrás de gateMW, nunca como ruta pública tipo /api/health.
	mux.Handle("/api/settings/autostart", gateMW(http.HandlerFunc(s.handleAutostart)))
	// Comprobación manual de actualizaciones (check-only, sin apply).
	mux.Handle("/api/update/check", gateMW(http.HandlerFunc(s.handleUpdateCheck)))

	// Abrir carpeta del proyecto en el explorador del SO
	mux.Handle("/api/projects/open-folder", gateMW(http.HandlerFunc(s.handleProjectOpenFolder)))

	// Lock/Force-sync for owner-collaborator sync control (22.5-I1)
	// Project-level: lock/force-sync all collaborators at once
	mux.Handle("/api/projects/lock", gateMW(http.HandlerFunc(s.handleProjectLock)))
	mux.Handle("/api/projects/unlock", gateMW(http.HandlerFunc(s.handleProjectUnlock)))
	mux.Handle("/api/projects/force-sync", gateMW(http.HandlerFunc(s.handleProjectForceSync)))
	// Transfer ownership (22.7-D1): atomic owner swap + audit log
	mux.Handle("/api/projects/transfer-ownership", gateMW(http.HandlerFunc(s.projects.handleTransferOwnership)))
	// Remote-project-level: lock/force-sync a single collaborator (22.6-D1)
	mux.Handle("/api/remote-projects/lock", gateMW(http.HandlerFunc(s.handleRemoteProjectLock)))
	mux.Handle("/api/remote-projects/force-sync", gateMW(http.HandlerFunc(s.handleRemoteProjectForceSync)))
	// Abrir carpeta local del proyecto remoto en el explorador de archivos (22.12-17, G-22.12-3-6)
	mux.Handle("/api/remote-projects/open-folder", gateMW(http.HandlerFunc(s.handleRemoteProjectOpenFolder)))

	// Cuota y modo de almacenamiento por proyecto (FASE 0.10.0). Retirados de
	// la beta: el handler sigue para post-beta, pero la superficie devuelve 410.
	mux.Handle("/api/projects/quota", gateMW(http.HandlerFunc(handleProjectQuotaRetired)))

	// Snapshots del árbol canónico (FASE 5): create/list/restore/delete
	mux.Handle("/api/projects/snapshot", gateMW(http.HandlerFunc(s.snapshotCreate)))
	mux.Handle("/api/projects/snapshots", gateMW(http.HandlerFunc(s.snapshotList)))
	mux.Handle("/api/projects/snapshot/restore", gateMW(http.HandlerFunc(s.snapshotRestore)))
	mux.Handle("/api/projects/snapshot/delete", gateMW(http.HandlerFunc(s.snapshotDelete)))

	// LAN pairing: receive a shared project reference from another instance.
	// This is intentionally NOT behind gate middleware so that another
	// EspejoSync on the LAN can push project references to us without
	// requiring the user to be logged in. The caller needs to know our
	// LAN IP:port, which is already restricted by network topology.
	mux.Handle("/api/network/pair", http.HandlerFunc(s.network.handlePair))

	mux.HandleFunc("/join", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.webFS, "web/join.html")
	})

	return nil
}
