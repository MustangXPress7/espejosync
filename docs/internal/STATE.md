# STATE â€” EspejoSync

> **Documento interno (snapshot de trabajo).** No es fuente de verdad pública. Para el usuario final ver [README.md](../../README.md); para el modelo de producto ver [PRODUCT.md](../../PRODUCT.md).
> Estado actual del proyecto: quÃ© funciona, quÃ© falta y los known issues crÃ­ticos. Siempre lee esto junto con `.planning/ROADMAP.md`.

## VersiÃ³n actual: rama `main` (nÃºcleo TLS 0.9.2a + Security Hardening 0.9.4) â€” Versiones 0.1.0â†’0.9.4 completadas; next: Phase 22

### Novedades VersiÃ³n 0.9.4 â€” Security Hardening (Phase 21) â€” **COMPLETADA 2026-09-25**

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|--------------------------------------------------------------------------------------------------------------------------------------------|--------|
| SYM-001 Pathguard | `internal/server/pathguard.go`: `ResolvePath` (EvalSymlinks canon root + rel check), `OpenRoot` (os.Root), `VerifyHandleIdentity` (GetFinalPathNameByHandleW / os.SameFile). Aplicado en **19 entry points**: Files (list/read/write/mkdir/move/delete), WebDAV (GET/PUT/DELETE/MKCOL/COPY/MOVE/PROPFIND), Sync push staging, Review apply, Pending apply, Resumable upload, Pull download, Download resume, WebRTC upload, Bridge push, Manifest hashing, Snapshot ops, Quota walk, Cleanup, Remote project, Backup ops, Network share, Network pair, Project join, Network logs | âœ… |
| Tests SYM-001     | `pathguard_test.go`: matrix 32 sub-tests (traversal + junction por entry point), tracer, edge cases, junction Windows (mklink /J, skip en non-Windows) | âœ… |
| GATE-001 Cookie   | `gate.go:setSessionCookie`: `SameSite=Strict`, `Secure=true` cuando `tls_enabled=1`, `HttpOnly` siempre. Sin token CSRF (SameSite=Strict bloquea cross-site) | âœ… |
| Rate-limit auth   | `internal/server/auth_rate_limit.go`: `AuthLimiter` (fallos + backoff exp por (IP,user) + global IP, TTL pruning). Instancia Ãºnica en `server.go:209`, inyectada en `GateHandler` + `AuthMiddlewareWithLimiter`. Respuesta `429 + Retry-After` JSON | âœ… |
| Client retry 429  | `internal/server/http_retry.go`: `DoWithRetry` (capped 4 intentos, parse Retry-After seconds/RFC1123, default wait, 304 no retry, body replay only idempotent). Usado en **todos** call sites SyncClient/Bridge (grep verificado) | âœ… |
| Identity split    | `db.migrate()`: `ALTER TABLE users ADD COLUMN display_name` (v10). `CreateUser`/`EnsureCollaboratorUser`: validan `^[a-zA-Z0-9_-]{1,32}$`. Username **inmutable**. `handleUpdateProfile`: solo `display_name` (trim, â‰¤64, sin path sep). Fallback lectura: `COALESCE(display_name, username)` | âœ… |
| Tests identity    | Username validation edge cases, display_name validation, UpdateDisplayName, ListUsersVisibleName, UpdateUsernameDeprecated (400), SetupGeneratesOperatorUsername, UpdateProfileCallsUpdateDisplayName, AdminUpdateUserDoesNotTouchUsername, ProfileResponseIncludesDisplayName, ExistingUsernamesPreserved | âœ… |

### Novedades VersiÃ³n 0.9.2a â€” NÃºcleo TLS opcional (sesiÃ³n anterior)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|--------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Config            | SecciÃ³n `tls` en `Config` (`internal/server/server.go`): `enabled`, `auto`, `cert_path`, `key_path`. Defaults `<dir(database)>/certs/{cert,key}.pem` | âœ… |
| Cert autofirmado  | `internal/server/tls.go`: `ensureSelfSignedCert` (RSA 2048, **IsCA=true** â†’ el cert ES la CA raÃ­z), `regenerateSelfSignedCert`, `resolveTLSPaths`. SAN `localhost`/`127.0.0.1`/`::1`, validez 365 dÃ­as, cert 0644 / key 0600 | âœ… |
| Listener HTTPS    | `Start()` rama TLS: `ListenAndServeTLS` usando los paths resueltos; logs de dashboard/webdav usan `https://` | âœ… |
| Estado red        | `NetworkHandler.ConfigureTLS(cert,key,enabled)` (llamado desde `Server.New`) + `SetTLSActive(active)` (flip `ExternalURL` httpâ†’https). **Eliminados los dos clobbers `status.TLS=false`** que el modo LAN reseteaba | âœ… |
| Endpoints (UI 0.9.3 ya los espera) | `GET /api/cert/ca` (sirve el PEM; `404` si TLS no habilitado), `POST /api/network/tls/regenerate` (cert nuevo, `restart_required:true`), `PUT /api/network/tls/custom` (par PEM validado con `tls.X509KeyPair`; invÃ¡lido â†’ 400). Los 3 con gateMW | âœ… |
| Invites           | `s.invites.ServerURL` usa `https://` cuando TLS estÃ¡ habilitado              | âœ… |
| Tests             | 6 tests en `internal/server/tls_test.go`: generaciÃ³n (IsCA/SANs/validez/1 bloque PEM), idempotencia, endpoint CA (200/404), regenerate (bytes cambian + restart_required), custom (vÃ¡lido/invÃ¡lido/habilitado), roundtrip HTTPS real | âœ… |

### Novedades VersiÃ³n 0.9.1 â€” Bridge store-and-forward completo (esta sesiÃ³n)

| Ãrea                     | Cambio                                                                                                                                     | Estado |
|--------------------------|--------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Bridge pull real         | `pullBridgeManifests()` implementado (`internal/server/client.go`): itera `ListRemoteProjects()`, fetch del manifest del owner con ETag/`If-None-Match` y 304 short-circuit, actualiza `bridge_state.last_owner_manifest` + `last_sync_at` solo si cambiÃ³, e invalida `project_manifest_cache` | âœ… |
| Forward loop real        | `forwardBridgeQueues()` re-construye el multipart desde `.pending/<userID>/` y POSTea al **`/api/sync/push` real del owner** con las credenciales de la cuenta puente; `200` â†’ forwarded, error â†’ incremento de intentos | âœ… |
| Store-and-forward push   | `BridgePush` (client): `PushChanges` bifurca a `/api/bridge/push` multipart (Basic Auth, miembro `rw`); `handleBridgePush` valida `bridge_node_id` + membresÃ­a rw, hace stage en `.pending/<userID>/` y encola en `bridge_queues`. **Eliminados** `handleBridgeForward` y `/api/bridge/forward` (stub muerto, la UI nunca lo usÃ³) | âœ… |
| Espejo refrescado        | `pullBridgeMirrors()` refresca el mirror con `PullChanges` (auto-apply) en el `BridgePullLoop`; `RegisterBridgeMirror`; cachÃ© invalidada tambiÃ©n para `bridge_state.local_project_id` | âœ… |
| ActivaciÃ³n de nodo       | `POST /api/remote-projects/bridge-register` (gate): marca un remote project como mirror de bridge respaldado por un proyecto local (mueve `RegisterBridgeMirror` a la capa DB; `SyncClient` es wrapper) | âœ… |
| Limite archivo > 64 MiB  | Rechazo en `BridgePush` con error claro (el chunked reanudable queda para push directo al owner en LAN)                                       | âœ… |
| MigraciÃ³n DB v20         | `remote_projects.is_bridge`, `remote_projects.bridge_instance_id`, `bridge_state.local_project_id`; `SetRemoteProjectBridge`                 | âœ… |
| Runtime                  | `Start()` lanza `BridgeForwardLoop` + `BridgePullLoop` (60s) vÃ­a `bridgeCtx`/`bridgeStop`; `Stop()` los cancela; no-op sin rps de bridge        | âœ… |
| Rutas                    | `/api/bridge/push` + `/api/bridge/pull` tras `AuthMiddleware` (Basic); `/api/bridge/forward` eliminado; status/enable/disable siguen con gateMW | âœ… |
| Tests                    | 13 tests bridge: enqueue multipart + staging, rechazos (no-miembro, >64 MiB, unsafe path), delete sin archivo, forwardâ†’owner real (`TestBridgeForwardUsesOwnerPush`), stale, pull-loop (manifest/304/backoff/cache) | âœ… |
| E2E hub-bridge-spoke     | `TestBridgeStoreForwardE2E`: 3 instancias in-process (owner + bridge + colaborador) cubren offlineâ†’pushâ†’forwardâ†’review+approveâ†’refresh espejoâ†’pull+accept | âœ… |
| Manual (usuario)         | `MANUAL-TASKS.md`: TLS trust del cert autofirmado del bridge + validaciÃ³n 2 PCs (push offline, cola, reenvÃ­o, mirror)                        | ðŸ“‹ |

### Novedades VersiÃ³n 0.9.0 â€” Transacciones DB atÃ³micas (sesiÃ³n anterior)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|--------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Helpers Tx        | `BeginTx`/`CommitTx`/`RollbackTx`/`WithTx` (rollback automÃ¡tico en error/panic) en `db/sqlite.go`                                          | âœ… |
| MigraciÃ³n variadic| 11 mÃ©todos crÃ­ticos aceptan `tx ...*sql.Tx` (cero cambio para llamadores existentes): bridge queue, incoming changes, manifest cache, pending, upload sessions | âœ… |
| Handlers atÃ³micos | `handleDecide` (reject+approve) + `commitUploadSession` usan `WithTx`; `handleReview`/`forwardBridgeQueues`/`AcceptIncomingChanges` documentados como single-write | âœ… |
| Fix preexistente  | DSN modernc: `_journal_mode=WAL` (sintaxis go-sqlite3, ignorada silenciosamente) â†’ `_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate`. WAL y busy_timeout **nunca se habÃ­an aplicado antes** | âœ… |
| Tests             | 4 tests concurrencia/atomicidad: `TestTxAtomicity`, `TestConcurrentPendingBridge`, `TestWithTxRollbackNoPartial`, `TestConcurrentIncomingChanges` | âœ… |

### Novedades VersiÃ³n 0.8.0 â€” Conflict Policy (sesiÃ³n anterior)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|--------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Conflict policy   | Rollback de D-08 real (`saveLocalConflictBackup` en `client.go`) + modal de resoluciÃ³n (`overwrite`/`keep_both`/`cancel`) al aceptar entrantes | âœ… |
| Backup UI         | Panel "Copias" en proyecto-detail + endpoints de listado/restauraciÃ³n del backup del conflicto                                             | âœ… |
| Consistencia      | `local_backups.project_id = rp.ID` (antes `project.ID` del owner)                                                                        | âœ… |
| Tests             | 7 tests en `conflict_e2e_test.go`                                                                                                        | âœ… |

### Novedades FASE 5 â€” Mantenimiento (esta sesiÃ³n)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|-------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Migraciones SQL   | `PRAGMA user_version` + slice `migrations` (v1 esquema base, v2 columnas tempranas, v3 sync instancias, v4 manifest cache + incoming_shares). Helper `execM` tolera solo "duplicate column"/"already exists". `SchemaVersion()` expuesto. Tests: fresh + replay idempotente. | âœ… |
| CLI admin         | Subcomando `espejosync.exe admin <db> <cmd>` en `internal/admincli/`. Comandos: `schema`, `usuarios`, `proyectos`, `miembros`, `pendientes`, `remotos`, `settings`, `actividad [n]`. Lee DB sin levantar servidor. | âœ… |
| Enrutado          | `internal/server/routes.go` con `registerRoutes(mux)` extraÃ­do de `Start()` (~140 lÃ­neas). DecisiÃ³n: **no** paquete `internal/router` (ciclo de imports). | âœ… |
| Desacople WebDAV  | Campo `Database` sin uso removido de `WebDAVHandler`; constructor en server.go actualizado; import `db` eliminado. FilesHandler y WebDAVHandler comparten solo `isUnderRoot` (ya en mismo paquete). | âœ… |
| Snapshots proyecto| `internal/server/snapshots.go`: create/list/restore/delete bajo `/api/projects/snapshot*` (gate, owner-only). Create copia Ã¡rbol (salta `.espejosync`, `.pending`) con `CopyLargeFile`; restore hace safety snapshot `pre-restore-<ts>` primero, reemplaza Ã¡rbol e invalida `project_manifest_cache`. Tests: CRUD + permisos/nombres. | âœ… |
| Tests nuevos      | `internal/db/sqlite_test.go` (migraciones), `internal/server/snapshots_test.go` (snapshots), fix flakoso `TestWebRTCFallbackToHTTP` (fakeOwner usa `upload_id` determinista). | âœ… |

### Novedades FASE 3 â€” WebRTC/Pion RP-03 (sesiÃ³n anterior)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|-------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Transporte P2P    | `webRTCTransport` (Pion v4, puro Go): DataChannel "espejosync" ordenado/fiable para pushes > 64 MiB; controles JSON por `SendText`, frames binarios `[8B offset][chunk 64 KiB]` | âœ… |
| SeÃ±alizaciÃ³n      | `POST /api/transport/offer` (Basic Auth): offerâ†’answer con ICE no-trickle (timeout 10 s), sin STUN ni broker externo. Peer owner con watchdog 10 min y cierre en `OnClose` | âœ… |
| Control de flujo  | Ventana â‰¤64 chunks en vuelo Y `BufferedAmount() < 4 MiB`; ack/nack por chunk tras write+fsync; resume vÃ­a `ready{offset}` sobre el MISMO registro de sesiones que HTTP | âœ… |
| Fallback          | Modo `auto`: handshake fallido antes del primer byte (`ErrHandshakeFailed`) â†’ HTTP chunked reanudable. A mitad de transferencia no hay fallback (ambos caminos son reanudables) | âœ… |
| Modo configurable | Setting `transport_mode` (`auto`|`http`) + `GET/PUT /api/network/transport` (gate); selector en tab Red                                     | âœ… |
| UI                | Toast muestra "(P2P)" segÃºn campo `transport` de `/api/remote-projects/push/status`                                                         | âœ… |
| Refactor compartido | `upload.go`: `startUploadSession` + `commitUploadSession(via)` usados por HTTP y WebRTC; janitorio de sesiones >24 h                      | âœ… |
| Tests             | 4 tests nuevos en `internal/server/webrtc_test.go`: transferencia WebRTC real loopback (offerâ†’answerâ†’DCâ†’stagedâ†’pending), fallback a HTTP con seÃ±alizaciÃ³n 503, modo http no seÃ±aliza, sweep de sesiones | âœ… |

### Novedades FASE 2 â€” Grandes archivos RP-01/RP-02 (sesiÃ³n anterior)

| Ãrea              | Cambio                                                                                                                                     | Estado |
|-------------------|-------------------------------------------------------------------------------------------------------------------------------------------|--------|
| Subida chunked    | `/api/sync/upload/{init,chunk,status,complete}` (Basic Auth): blob en `.espejosync/uploads/`, offsets secuenciales, resume vÃ­a 409+`received`. Archivos > 64 MiB van por aquÃ­; el multipart de 512 MB queda para los pequeÃ±os | âœ… |
| Integridad        | SHA-256 por chunk (`X-Chunk-Sha256`, verificado en streaming) **y** hash total verificado en `complete`; mismatch â†’ 400 y el offset no avanza | âœ… |
| Descarga reanudable | `/api/sync/file` ya servÃ­a Range (206); el cliente ahora escribe `<dst>.part`, continÃºa desde el byte recibido y verifica el hash del manifiesto antes del rename | âœ… |
| Pull barato       | Nuevo `GET /api/sync/manifest` con `ETag`/`If-None-Match` â†’ **304** salta todo el pull cuando el Ã¡rbol del propietario no cambiÃ³             | âœ… |
| Memoria           | `sync.CopyLarge` con pool de buffers de 8 MiB en `HashFile`, copias de staging, apply y descargas                                            | âœ… |
| Progreso UI       | Registro de transferencias + `GET /api/remote-projects/push/status?id=`; toast fijo con barra (% y bytes formateados) durante push/pull      | âœ… |
| Tests             | 6 tests nuevos en `internal/server/upload_test.go`: flujo chunk completo (hash maloâ†’400, resume), traversal/miembro ajeno rechazados, ETag 304, Range 206, push grande e2e contra owner falso, pull que se salta con 304 | âœ… |

### Novedades FASE 4 â€” UX: reestructuraciÃ³n de navegaciÃ³n (sesiÃ³n anterior)

| Ãrea         | Cambio                                                                                                    | Estado |
|--------------|-----------------------------------------------------------------------------------------------------------|--------|
| NavegaciÃ³n   | Sidebar de 6 â†’ 3 items: Dashboard, Proyectos, AdministraciÃ³n                                              | âœ… |
| Dashboard    | Integra feed "Actividad Reciente" (con botÃ³n marcar todo visto); badge global de no leÃ­dos en el nav       | âœ… |
| Proyectos    | PÃ¡gina unificada: proyectos + remotos + secciÃ³n Invitaciones Pendientes (oculta si vacÃ­a)                  | âœ… |
| AdministraciÃ³n | Nueva pÃ¡gina con tabs Usuarios / Red (`role="tab"`, `aria-selected`)                                     | âœ… |
| MÃ³vil        | **Fix estructural**: `body{display:flex;align-items:center}` global + `height:100%` convertÃ­an al body en scroll container; la sidebar fija heredaba `top:0` y se estiraba a pantalla completa interceptando clicks. En mÃ³vil body vuelve a flujo normal | âœ… |
| Tests E2E    | Nuevo `e2e/nav.spec.ts`: 3 pÃ¡ginas, tabs admin, pÃ¡ginas antiguas ausentes, bottom bar mÃ³vil 375px          | âœ… |

### Novedades FASE 1 â€” Hardening de M1 (sesiÃ³n anterior)

| Ãrea                | Cambio                                                                                  | Estado |
|---------------------|-----------------------------------------------------------------------------------------|--------|
| Logging             | `log.Printf` â†’ `log/slog` en todo `main.go` + `internal/server`. JSON con `LOG_FORMAT=json`, nivel debug con `LOG_LEVEL=debug` | âœ… |
| Observabilidad      | `GET /api/health` (`{status,version,db_ok}`) y `GET /api/version` (`{version,commit,build_date}`), pÃºblicos, version inyectable por ldflags | âœ… |
| Seguridad sync      | Guard de path traversal endurecido en `/api/sync/push`: `safeRelPath()` rechaza `a/../../x`, rutas absolutas y valida tambiÃ©n `TargetPath` de moves | âœ… |
| Tests regresiÃ³n     | `TestComputeDeltaRename`, `TestApplyDeltaPathTraversal`, `TestSyncHandlerInvalidPath` (server) | âœ… |
| E2E                 | Esqueleto Playwright ejecutable en `e2e/lan.spec.ts`: setupâ†’crear proyectoâ†’invitarâ†’subir. Ver `e2e/README.md` | âœ… |
| Routing             | `/api/sync/*` explÃ­cito por endpoint (push/pull/file Basic Auth; review/decide gate). Sin patrÃ³n subtree ambiguo | âœ… |
| UX sync             | `instance_name` del colaborador visible en el modal Pendientes (columna `source_instance_name` + fallback a hostname) | âœ… |

### Funcionalidades âœ… QUE FUNCIONAN (end-to-end en LAN)

| Ãrea                    | Funcionalidad                                                                 | Estado |
|-------------------------|-------------------------------------------------------------------------------|--------|
| Setup inicial           | ContraseÃ±a maestra, nombre operador, modo LAN                                | âœ…     |
| Proyectos               | Crear, listar, eliminar, cambiar ubicaciÃ³n                                   | âœ…     |
| Invitar colaboradores   | Token HMAC, unirse automÃ¡tico `collab_*`                                      | âœ…     |
| Archivos                | Listar, crear carpetas, upload a `.pending/`                                 | âœ…     |
| Pendientes (approval)   | Accept/reject en UI, mover a destino final o borrar                         | âœ…     |
| Recursos persistentes   | Marcar/desmarcar, protege contra borrado no-owner                           | âœ…     |
| Actividad               | Log con contador no-leÃ­dos, marca como visto                                | âœ…     |
| WebDAV                  | Explorer/files via `/webdav/<user>/` (Basic Auth)                          | âœ…     |
| LAN Discovery           | Multicast + broadcast + HTTP scan (peers visibles)                          | âœ…     |
| Firewall                | BotÃ³n Agregar Regla (admin required)                                         | âœ…     |
| Tunnel Internet         | Iniciar/Detener `cloudflared` (opcional)                                     | âœ…     |
| Sync push/pull entre instancias | Delta SHA-256, manifest, ops, staging `.pending/`; grandes archivos por chunks reanudables; pull con ETag 304 | âœ…     |
| Bridge store-and-forward | Colaborador offline â†’ push al puente (`/api/bridge/push`) â†’ cola â†’ forward al owner (`/api/sync/push` real) â†’ accept â†’ mirror refresh â†’ pull desde el puente | âœ…     |
| Review + auto-revert    | `POST /api/sync/review` + `POST /api/sync/decide` + loop cada 5 min        | âœ…     |
| Inbox de revisiÃ³n       | Pull `auto_apply=0`: deletes inmediatos, uploads/moves a `.espejosync/inbox/` | âœ…     |
| Progreso de transferencia | Toast con barra (%/bytes) durante push/pull vÃ­a polling                  | âœ…     |
| Share LAN a peer        | `POST /api/network/share` â†’ guarda incoming share, accept/reject              | âœ…     |
| Join from LAN peer      | `handleAcceptShare`: inicial pull automÃ¡tico                                | âœ…     |
| UI                      | 3 pÃ¡ginas: dashboard (actividad), projects (invites), admin (usuarios/red)   | âœ…     |
|                         | Dark theme, modals, navegaciÃ³n sidebar                                       | âœ…     |

### Funcionalidades âŒ QUE FALTAN O SON LIMITADAS

| Ãrea                    | Falta / LimitaciÃ³n                                                                 | Prioridad |
|-------------------------|------------------------------------------------------------------------------------|-----------|
| TLS                     | **Cerrado en 0.9.2**: HTTPS auto (cert autofirmado IsCA), cloudflared managed (health loop), WebDAV E2E sobre TLS, CI y trust E2E web (`e2e/tls_trust_e2e.py` 7/7). Resta solo el paso manual opcional del usuario: instalar la CA en el navegador | Baja     |
| Test E2E bridge         | âœ… `TestBridgeStoreForwardE2E` (3 instancias in-process) cubre offlineâ†’pushâ†’forwardâ†’approveâ†’mirrorâ†’pull+accept. Resta la validaciÃ³n fÃ­sica en 2 PCs (manual, `MANUAL-TASKS.md`) | Baja     |
| Webhooks / notificaciones | Ninguno. Notificaciones solo por polling de la UI.                              | Baja      |
| Plugin API (extensibilidad) | Ninguno â€” decisiÃ³n de plataforma documentada en `PLUGINS.md` (plugins = procesos externos: eventos + artefactos en el workflow de aprobaciÃ³n; Whisper, reportes). Sin implementar | Baja      |
| Indicador transporte    | UI muestra "(P2P)"/URL; sin selector global P2P vs tÃºnel vs LAN salvo modo auto/http | Baja      |
| User consent / GDPR     | No hay polÃ­tica de retenciÃ³n explÃ­cita.                                          | Baja      |
| Test de carga           | No hay benchmark de throughput bajo carga real (varios GB).                      | Media     |
| Pull por WebRTC         | Solo push por P2P (FASE 3); el pull sigue por HTTP.                              | Media     |

### Known Issues (bugs conocidos / limitaciones)

| ID | DescripciÃ³n | Impacto | Workaround |
|----|-------------|---------|------------|
| KI-01 | ~~Push HTTP 512 MB~~ **Resuelto (FASE 2)**: archivos > 64 MiB van por `/api/sync/upload/*` chunked reanudable; el lÃ­mite de 512 MB solo aplica al multipart de archivos pequeÃ±os | â€” | â€” |
| KI-02 | ~~Sin rate limiting en `/api/gate/validate`~~ **Resuelto (Phase 21)**: `AuthLimiter` con backoff exponencial + global IP, `429 + Retry-After` en gate validate + Basic Auth endpoints | â€” | â€” |
| KI-03 | ~~WebDAV: username con caracteres extraÃ±os~~ **Resuelto (Phase 21)**: username validado `^[a-zA-Z0-9_-]{1,32}$` + inmutable; `display_name` para UI | â€” | â€” |
| KI-04 | `cloudflared` stdout/stderr reenviados al server log: ruidoso en producciÃ³n. | Bajo | Redirigir a archivo (`--logfile`). |
| KI-05 | ~~Drop de interrupciones de subida~~ **Resuelto (FASE 2)**: upload chunked reanudable (resume vÃ­a 409+`received`), descargas `.part` con Range 206 | â€” | â€” |
| KI-06 | Race condition `RevertExpiredLoop` vs `decide approve`: raro pero posible. | Bajo | Documentado en `Concerns 15`. |
| KI-07 | `pending_changes` y `incoming_changes` crecen indefinidamente sin cleanup. | Bajo | Script de mantenimiento manual. |

### Decisiones arquitectÃ³nicas clave (relevantes ahora)

1. **LÃ­mite HTTP push de 512 MB** (`sync.go:75`). **Resuelto para archivos grandes (FASE 2)**: > 64 MiB van por chunked `/api/sync/upload/*` reanudable; el multipart de 512 MB queda solo para archivos pequeÃ±os.
2. **Pull revisado por defecto** (`auto_apply=0`). El modelo "colaborador decide quÃ© entra" es crÃ­tico para archivos grandes. Se activÃ³ `auto_apply=1` solo si el usuario lo pide explÃ­citamente.
3. **P2P parcial**: push por WebRTC/Pion implementado (FASE 3) con fallback HTTP; **el pull sigue por HTTP** (WebRTC pull pendiente, ver `P2P-TRANSPORT.md`).
4. **Auth dual sin confusiÃ³n**: Cookie HMAC para UI, Basic Auth para sync/WebDAV. Nunca mezclar.

### Modelo de amenazas consolidado (Phase 21 â€” Security Hardening)

**Fronteras de confianza consolidadas:**

| Frontera | DescripciÃ³n |
|----------|-------------|
| Client â†’ Files API | Gate-auth + project-relative path â†’ project tree (pathguard confined) |
| Client â†’ WebDAV | Basic Auth + URL/Destination â†’ per-user tree (pathguard confined) |
| Sync Client â†’ Server | Basic Auth + manifest â†’ pending/canonical (pathguard + rate limit + retry) |
| Bridge â†’ Owner | Bridge creds + manifest â†’ pending/mirror (pathguard + rate limit + retry) |
| Browser â†’ Gate | Credentials â†’ HMAC cookie (SameSite=Strict, Secure@TLS, HttpOnly) |
| Setup/Profile â†’ DB | Display name â†’ canonical username + display_name (validation + immutability) |

**Registro STRIDE consolidado (mapeado a ASVS):**

| Threat ID | ASVS | CategorÃ­a | Componente | Severidad | DisposiciÃ³n | MitigaciÃ³n |
|-----------|------|-----------|------------|-----------|-------------|------------|
| T-21-01 | V5 | Tampering | Files API / WebDAV | critical | mitigate | pathguard.ResolvePath + os.Root + post-open VerifyHandleIdentity |
| T-21-02 | V5 | Tampering | WebDAV PUT/COPY/MOVE | high | mitigate | O_NOFOLLOW + post-open check; validate both sides independently |
| T-21-03 | V8 | Info Disclosure | Files API list/read | medium | mitigate | Path confinement via os.Root |
| T-21-04 | V7 | DoS | pathguard resolution | low | accept | Fail-closed on unresolvable paths |
| T-21-05 | V5 | Tampering | Sync push staging | critical | mitigate | pathguard + os.Root + post-open verify on staged file |
| T-21-06 | V5 | Tampering | Review apply/revert | critical | mitigate | Multi-root validation; root-scoped operations |
| T-21-07 | V5 | Tampering | Resumable upload | high | mitigate | Blob/pending confined; post-open check per chunk + commit |
| T-21-08 | V5 | Tampering | Pending apply | high | mitigate | Both source/dest validated under canonical root |
| T-21-09 | V5 | Tampering | Snapshots | medium | mitigate | No-follow recursive ops; verified handles |
| T-21-10 | V5 | Tampering | Bridge staging | high | mitigate | Per-project boundary; remote paths validated first |
| T-21-11 | V5 | Tampering | ApplyDelta ensureWithin | critical | mitigate | Replaced with pathguard.ResolvePath canonical logic |
| T-21-12 | V2 | Spoofing | /api/gate/validate | high | mitigate | Failure counter + exp backoff per (IP,"gate"); 429+Retry-After |
| T-21-13 | V2 | Spoofing | AuthMiddleware (Basic) | high | mitigate | Failure counter per (IP,user) + global IP; generic "invalid credentials" |
| T-21-14 | V7 | DoS | AuthLimiter memory | low | mitigate | TTL pruning (lazy/background) |
| T-21-15 | V2 | Info Disclosure | Auth error messages | medium | mitigate | Unified "invalid credentials" for user-not-found/wrong-password |
| T-21-16 | V7 | DoS | SyncClient push/pull | medium | mitigate | Bounded 429 retry with server Retry-After |
| T-21-17 | V7 | DoS | Bridge forwarding | medium | mitigate | Bounded retry ensures eventual forward/fail |
| T-21-18 | V5 | Tampering | Request replay on retry | low | mitigate | Only idempotent GET + replayable POST/PUT retried |
| T-21-19 | V7 | Spoofing | Retry-After parsing | low | mitigate | parseRetryAfter validates seconds/RFC1123; defaults to DefaultWait |
| T-21-20 | V8 | Tampering | Username validation bypass | high | mitigate | Regex at CreateUser/EnsureCollaboratorUser; immutable after creation |
| T-21-21 | V8 | Tampering | WebDAV path via username | critical | mitigate | Username fixed ASCII; WebDAV root StorageRoot/<username>/ immutable |
| T-21-22 | V2 | Spoofing | Display name impersonation | low | accept | Cosmetic only; auth uses canonical username |
| T-21-23 | V2 | Info Disclosure | Username enumeration | low | mitigate | Generic "invalid credentials" (from T-21-15) |
| T-21-24 | V3 | Spoofing | CSRF | medium | mitigate | SameSite=Strict blocks cross-site send; no token needed for SPA |
| T-21-25 | V3 | Info Disclosure | Cookie sniffing HTTP | high | mitigate | Secure flag when TLS; HttpOnly always |
| T-21-26 | V8 | Tampering | Username displayed as identity | low | mitigate | display_name for UI; immutable username for auth/WebDAV |
| T-21-27 | V2 | Spoofing | Display name impersonation | low | accept | Cosmetic only |
| T-21-28 | V7 | Tampering | Test fixture cleanup | low | mitigate | t.Cleanup temp dir removal |
| T-21-29 | V7 | DoS | Junction on non-Windows | low | accept | GOOS check + t.Skip |
| T-21-30 | V8 | Info Disclosure | Test DB fixtures | low | accept | Temp files, no real data |

**Resumen por categorÃ­a ASVS:**
- **V2 Authentication**: T-21-12, T-21-13, T-21-15, T-21-23 â€” rate limiter, generic errors, immutable username
- **V3 Session Management**: T-21-24, T-21-25 â€” SameSite=Strict, Secure@TLS, HttpOnly
- **V5 Validation/Sanitization**: T-21-01 through T-21-11 â€” pathguard canonical root boundary, os.Root, post-open verify, fail-closed
- **V6 Stored Cryptography**: (bcrypt unchanged) â€” golang.org/x/crypto bcrypt retained
- **V7 Error Handling**: T-21-04, T-21-14, T-21-19 â€” fail-closed path resolution, TTL pruning, Retry-After parse fallback
- **V8 Data Protection**: T-21-03, T-21-20, T-21-21, T-21-26 â€” path confinement, username immutable, display_name for UI
- **V14 Configuration**: T-21-15 â€” fixed-in-code constants, no settings/UI for rate limit

Todas las mitigaciones referencian implementaciÃ³n especÃ­fica (pathguard, AuthLimiter, http_retry, identity split, cookie flags) â€” no consejos genÃ©ricos.

### Estado de la documentaciÃ³n

| Documento                  | Completitud | Comentario |
|----------------------------|-------------|------------|
| `CLAUDE.md` (raÃ­z)         | 95%         | Punto de entrada para agentes IA: stacks, roles, flujo, convenios. |
| `README.md`                | 100%        | GuÃ­a de usuario + acceso Internet (tÃºneles). |
| `.planning/PROJECT.md`     | 100%        | VisiÃ³n, objetivos, requisitos, mapa. |
| `.planning/ROADMAP.md`     | 95%         | 0.8.0â€“0.9.3 marcadas âœ…; backlog priorizado con 0.9.x cerradas. |
| `.planning/STATE.md`       | 100%        | Estado dinÃ¡mico de trabajo del agente. |
| `docs/ARCHITECTURE.md`     | 95%         | Componentes, flujo de datos, decisiones (D11 conflicto, transacciones). |
| `docs/API.md`              | 90%         | Referencia de endpoints; source of truth = `server.go:Start`. |
| `docs/STATE.md`            | 90%         | Este documento, reconciliado 2026-09-16. |

### PrÃ³ximos pasos crÃ­ticos â†’ COMPLETADOS en FASE 2 (sesiÃ³n anterior)

1. ~~**Upload chunked + resumible** (RP-01)~~ âœ… `/api/sync/upload/*` + `.partial`/Range en descargas. Resuelve KI-01 y KI-05.
2. ~~**Buffer cap 8 MB**~~ âœ… `sync.CopyLarge`.
3. ~~**Progreso real de push/pull en UI**~~ âœ… toast + polling.
4. ~~**`/api/sync/manifest` condicional**~~ âœ… ETag/If-None-Match (304).

### PrÃ³ximos pasos crÃ­ticos â†’ COMPLETADOS en FASE 3 (esta sesiÃ³n)

5. ~~**WebRTC DataChannel (Pion)** como alternativa a HTTP~~ âœ… push P2P con seÃ±alizaciÃ³n HTTP, control de flujo, resume y fallback automÃ¡tico; modo `auto`|`http`.

### PrÃ³ximos pasos completados (FASE 8 - Conflict Policy)

1. ~~**Conflict policy (RP-05)**~~ âœ… backup + modal de resoluciÃ³n (`overwrite`, `keep_both`, `cancel`), detecciÃ³n por hash (proyecto) o size+mtime (recurso), endpoint `/api/remote-projects/incoming/decide` y `/api/remote-projects/incoming/diff`.
2. ~~**Migraciones SQLite versionadas**~~ âœ… `PRAGMA user_version` + pasos ordenados, tolerancia a columnas duplicadas.
3. ~~**CLI admin DB**~~ âœ… `espejosync.exe admin <db> <cmd>` (usuarios, proyectos, settings, pendientes, remotos, actividad, schema).
4. ~~**Enrutado extraÃ­to**~~ âœ… `internal/server/routes.go` con `registerRoutes`.
5. ~~**Desacople WebDAV**~~ âœ… campo `Database` sin uso removido.
6. ~~**Snapshots proyecto**~~ âœ… create/list/restore/delete + safety snapshot + invalidaciÃ³n manifest cache.

### PrÃ³ximos pasos completados (VersiÃ³n 0.1.0)

- ~~Ampliar tests~~ âœ… (`internal/sync` + `internal/server` + esqueleto Playwright `e2e/`)
- ~~Logging estructurado (`log/slog`)~~ âœ…
- ~~API `/api/health`~~ âœ… (+ `/api/version`)

### PrÃ³ximos pasos futuros (Roadmap Phase 2+)

1. ~~**Conflict policy (VersiÃ³n 0.8.0)**~~ âœ… (FASE 8): backup + modal de resoluciÃ³n al aceptar entrantes con tres estrategias: `overwrite`, `keep_both`, `cancel`. Detecta conflictos comparando hash (proyecto) o size+mtime (recurso).
2. Descarga bajo demanda âœ… (VersiÃ³n 0.7.0): el pull crea placeholders en inbox, no llena el disco.
3. MigraciÃ³n a tool-based de SQLite (prisma/sqlite, goose) si el proyecto crece. (Ya hay `PRAGMA user_version` versionado, VersiÃ³n 0.5.0).
4. ~~**ValidaciÃ³n fÃ­sica 2 PCs tras NAT con tunnel tailcat**~~ âœ… **COMPLETADO 2026-09-23** (VersiÃ³n 0.10.3): **pull propietarioâ†’colaborador y push colaboradorâ†’propietario** (multipart + review/accept) bidireccional por tÃºnel funcional, validado de extremo a extremo en 2 PCs reales. Bugs crÃ­ticos corregidos: `GetRemoteProjectByID`/`GetRemoteProjectByProjectID` no seleccionaban `tailcat_addr` (el pull/push manual caÃ­a a `dial tcp <LAN IP>`); `extractJoinToken` (pegar el enlace completo); JSON bien escapado + logging en fallos de pull/push; y `ConfirmationModal`/`PromptModal` resolvÃ­an su promesa con `false` al instante (por `this.hide()` al inicio que consumÃ­a el resolver) â†’ todo clic "Confirmar" no hacÃ­a nada, incluido el botÃ³n "Enviar" del push (bug desde 93f5d08, dic-2021). AÃ±adido ademÃ¡s capturador global `error`/`unhandledrejection` en app.js para que cualquier error JS salga como toast, y failsafe de 15s en el modal. Pendiente: pull por WebRTC (hoy solo push) y STUN/TURN opcional fuera de LAN. **Perf conocido (09-2026)**: el tÃºnel re-negocia `magicsock contact cached=false via=derp` en cada conexiÃ³n (~5-15s de setup) y el cuerpo del push multipart se mueve a goteo (~1 KB/15s en la prueba real); peticiones pequeÃ±as (manifest GET) van finas. Investigar cache de contactos DERP antes de tests de 35 GB.
5. Prueba real con vÃ­deo de decenas de GB midiendo throughput P2P vs HTTP. âŒ pendiente.
6. ~~**Transacciones DB atÃ³micas (VersiÃ³n 0.9.0)**~~ âœ… cerrada: helpers Tx + 11 mÃ©todos variadic + handleDecide/commitUploadSession atÃ³micos + fix DSN modernc.
7. ~~**TLS opcional (VersiÃ³n 0.9.2)**~~ âœ… nÃºcleo implementado: HTTPS auto (cert autofirmado IsCA), `GET /api/cert/ca`, `POST /api/network/tls/regenerate`, `PUT /api/network/tls/custom`. Restan cloudflared gestionado + E2E WebDAV.
8. ~~**Bridge store-and-forward (VersiÃ³n 0.9.1)**~~ âœ… pull real (09-01: `pullBridgeManifests` + backoff) + Mk1 completo (09-11: loops en `Start`, forward al `/api/sync/push` real del owner, `BridgePush` client, mirror refresh). E2E de 3 instancias in-process; resta validaciÃ³n fÃ­sica 2 PCs (`MANUAL-TASKS.md`).

### CÃ³mo probar (quick LAN test)

1. Ejecutar `espejosync.exe` en PC A (propietario). Puerto 8080.
2. Configurar: contraseÃ±a `1234`, nombre `Admin`, modo LAN.
3. En PC B (colaborador): abrir `http://IP-A:8080/`.
4. Pegar token generado en "Unirse a Proyecto".
5. Subir un archivo pequeÃ±o desde PC B â†’ verlo en "Pendientes" de PC A.
6. En PC A: aceptar â†’ archivo queda en destino final.
7. En PC B: hacer pull â†’ ver archivo en carpeta local.
