---
gsd_state_version: 1.0
milestone: 23.12-fix-permisos-propietario
milestone_name: milestone
current_phase: 25.3
current_phase_name: formularios-y-controles
current_plan: 2
status: phase-complete
stopped_at: Completed 25.3-02-PLAN.md
last_updated: "2026-12-25T12:56:00.000Z"
last_activity: 2026-12-25
last_activity_desc: Completed 25.3-02 (buttons/chips contract)
progress:
  total_phases: 49
  completed_phases: 29
  total_plans: 256
  completed_plans: 244
state_head: fec573e
created: 2026-11-05
---

Total Phases: 45

# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-12-12)

**Core value:** Plataforma de colaboraciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n para equipos audiovisuales
**Current focus:** Phase 25.3 — formularios-y-controles

## Current Position

phase: 25.3 (formularios-y-controles) — EXECUTING
Current Plan: 2
Total Plans in Phase: 2
Status: Ready to execute
Last activity: 2026-12-25 — Phase 25.3 execution started

Progress: [██████████] 96%
**EjecuciÃ³n 24.19-07 (2026-12-19):** content store direccionable por hash SHA-256 (migraciÃ³n v66, `content_store` + `content_hash` en `local_backups`/`trash_items`) integrado en `createSafetyBackupIfNeeded` y `preserveStagedAsBackup` con dedup y fallback fÃ­sico (nunca bloquea). GC best-effort de blobs con `ref_count=0` (loop periÃ³dico 24h + funciÃ³n on-demand). Commits `de272e9`, `c8d1f06`, `c3ab6db`, `f93cb0b`, `c7b9846`; SUMMARY `24.19-07-SUMMARY.md`. Verde: `go test ./internal/db -run ContentStore`, `go test ./internal/sync -run ContentStore|HashFile`, `go test ./internal/server -run TestCreateSafetyBackup|TestSafetyBackup|TestPreserveStagedAsBackupUsesContentStore`, `go build ./...`, `go vet ./...`. `go test ./...` completo: FAIL `internal/server` (600s, volcado goroutines tailscale/derp/magicsock, preexistente/ajeno al plan); resto de paquetes en verde. No se tocÃ³ `docs/internal/DELETE.md` ni `tmp_patch3.ps1`.
**EjecuciÃ³n 24.19-06 (2026-12-19):** vista previa de archivos en pestaÃ±a del owner (modal para imagen/texto/PDF; vÃ­deo con metadatos+descarga sin reproducciÃ³n) y miniaturas locales Go sin ffmpeg (imagen escalada, placeholder de vÃ­deo) servidas por /api/files?action=thumbnail sobre endpoint existente (sin ruta/cola/estado nuevo). Commits `7f53bfa`, `5346431`, `a6fc3d0`; SUMMARY `24.19-06-SUMMARY.md`. Verde: `go test ./internal/sync/... -count=1`, `go build ./...`, vitest `files.test.ts` (10/10), `npm run build`. `npm test` completo: 1 fallo preexistente/ajeno (inbox-parking `collectLocalChanges` x2 desde 24.19-03). `go test ./internal/server/...` lanzado (suite larga; paquete compila). Cambios ajenos 24.19-07 intactos y sin stagear.
**EjecuciÃƒÂ³n 24.19-05 (2026-12-19):** `internal/sync/diff.go` reescrito con algoritmo de Myers O((N+M)D) (traza + backtracking) manteniendo la firma `ComputeLineDiff` y la forma de salida `equal/insert/delete/replace`; las inserciones al principio ya no marcan el resto como `replace`. Regresiones aÃƒÂ±adidas en `internal/sync/diff_test.go` (inicio/fin, borrado inicio, mixto, idÃƒÂ©ntico, vacÃƒÂ­o, maxDiffLines). Commits `060b713`, `8b5b44f`; SUMMARY `24.19-05-SUMMARY.md`. Verde: `go test ./internal/sync/... -count=1`, `go vet ./internal/sync/...`, `go build ./...`. `TestSyncPushReviewDecidePullHTTP` y `TestProjectFileForcesReviewAndBackup` fallan tambiÃƒÂ©n en baseline limpio (preexistentes, ajenos al diff).
**Ejecuci?n 24.19-04 (2026-12-19):** escaneo de extensiones del proyecto (`ScanProjectExtensions`) y `view=scan` en el endpoint existente `/api/projects/exclusions` (sin endpoint nuevo); pantalla Reglas ampliada con contador por extensi?n, selector persistente/proyecto/excluir, "Aplicar a todas" y plantilla Adobe (ES/EN). Patrones por defecto de nombre/carpeta (Thumbs.db, .DS_Store, desktop.ini, ~$*, cach?s Adobe/Media Cache) aplicados en `ComputeManifestCached` y `WorkspaceWatcher`. Sin migraci?n, sin superficie nueva. Commits `22c011f`, `b7983f9`, `68eab55`, `767f146`, `9ed3253`; SUMMARY `24.19-04-SUMMARY.md`. Verde: `go test ./internal/db/... ./internal/sync/... -count=1`, `go build ./...`, vitest reglas (19). `go test ./internal/server/...` completo agot? timeout 600s; dirigido `-run TestExclusion` ok y `TestRejectWithoutExclusionUnchanged` falla por 405 `/api/sync/review` preexistente (documentado en 24.19-03).

**EjecuciÃƒÂ³n 24.19-03 (2026-12-19):** nota opcional al enviar (colaborador) persistida en details del parking y motivo de rechazo verificado en 
ejection_reason (INV-07). Sin endpoint nuevo ni estado nuevo: el push remoto acepta 
ote (JSON) y el handler de sync la guarda en details (cap 500 runas); uploads por chunks tambiÃƒÂ©n la propagan. UI: ConfirmationModal soporta 
oteField y el envÃƒÂ­o de cambios muestra "Nota (opcional)"; la fila/detalle de cambios muestra "Nota de envÃƒÂ­o" y "Motivo de rechazo". Commits e7abaed, 89391fc, c5c7f06, 56d1395, 4ff6904, 2ed7733; SUMMARY 24.19-03-SUMMARY.md. Verde: go test ./internal/db/... ./internal/sync/..., go test ./internal/server/... -run Change|Reject (casos del plan), 
pm test (1088/1097; 9 fallos preexistentes/ajenos: review retirado, static gate 24.3 y single-home collectLocalChanges), go build ./..., 
pm run build.

**EjecuciÃƒÂ³n 24.19-01 (2026-12-19):** watcher local puro Go (size+mtime, sin fsnotify/CGO) fusionado en el `AutoSyncLoop` de `client_mirror.go` (detecciÃƒÂ³n + pull en un ÃƒÂºnico ciclo); drafts solo en memoria, sin envÃƒÂ­o automÃƒÂ¡tico; contador "Tienes N cambios sin enviar" desde el endpoint existente `/api/remote-projects/{id}/local-changes` (sin endpoint/cola/estado nuevo). Commits `5ff129f`, `83e473d`, `b65ae56`, `7e12c83`; SUMMARY en `24.19-01-SUMMARY.md` con self-check PASSED. Verde: `go test ./internal/sync/... -run Watcher`, `go test ./internal/server/... -run AutoSync`, `go test ./internal/server/... -run 'AutoSync|NoAutomaticSend'`, `npm test` (1090/1090), `go build ./...`. Dos bugs de fixture corregidos en la propia tarea (Rule 1): `LocalPath` sin fijar y pull 200 que rebaseaba el outgoing manifest. Cambios ajenos (`docs/internal/DELETE.md`, `internal/db/*`, `internal/sync/content_store.go`) intactos y no stageados.

**Cierre de la 24.15 (owner, 2026-12-16):** fase cerrada por decision del owner tras ejecutar los planes 01Ã¢â‚¬â€œ10 y 14Ã¢â‚¬â€œ15, mas las quick tasks de identidad global/revocacion/sentenciador (qt5/sc3/u5o) y la higiene de release qt8 (`6c1ea5e`; clon limpio: build + 81 ficheros/1073 tests en verde; `espejosync.exe` reconstruido en ese HEAD). La verificacion automatica quedo `human_needed` 46/46 en codigo; la UAT humana tests 2Ã¢â‚¬â€œ4 de `24.15-UAT.md` NO se da por pasada: queda diferida y, si un sintoma reaparece, se atiende en la rebanada que lo provoque sin reabrir la fase (mismo patron que el cierre 24.2). Siguiente fase: 24.16.

**Cierre de la 24.16 (owner, 2026-12-16):** fase cerrada por decision del owner tras ejecutar los planes 01-04, publicar la `beta-0.2.3` (tag `2ace615`, run `49741395626` en verde tras reintento por ENOSPC en darwin/arm64; release con 26 assets, manifest de 5 payloads exactos y notas con Ã‚Â«Cambios respecto a beta-0.2.2Ã‚Â»), bumpear el cask en el tap (`8ec8878` en `origin/main`, digests byte-exactos vs SHA256SUMS+sidecars) y re-auditar seguridad (SECURED 8/8, T-24.16-04 cerrado). Verificacion final `human_needed` 14/17 sin fallos; la UAT de dispositivo (items 2-5 de `24.16-UAT.md`) NO se da por pasada: queda diferida post-release para betatesters segun la enmienda del owner del 2026-12-16; si un sintoma reaparece, se atiende en la rebanada que lo provoque sin reabrir la fase (mismo patron que 24.15). Siguiente fase: 24.17.

**Orden decidido (owner, 2026-12-15):** la siguiente fase es la **24.16 Ã¢â‚¬â€ paquetes de escritorio con doble clic** (macOS `EspejoSync.app` en `.dmg` primero, objetivo: Mac usable miÃƒÂ©/jue 16-17 dic 2026; Linux AppImage como segunda rebanada de la misma fase) y la **24.17** pasa a ser el **idioma inglÃƒÂ©s de la interfaz** (sin urgencia). Contextos escritos: `.planning/phases/24.16-paquetes-doble-clic-macos-linux/24.16-CONTEXT.md` y `.planning/phases/24.17-idioma-ingles-de-la-interfaz/24.17-CONTEXT.md`; entradas aÃƒÂ±adidas al ROADMAP tras la 24.15. Sin planes todavÃƒÂ­a: el siguiente paso es `/gsd-plan-phase 24.16` cuando el owner lo ordene. La UAT humana de la 24.15 (tests 2-4) quedo DIFERIDA al cerrar la fase por decision del owner el 2026-12-16 (no pasada ni aprobada en silencio; si reaparece un sintoma se atiende en la rebanada que lo provoque). El owner confirmÃƒÂ³ el 2026-12-15 que no tiene certificado Apple Developer: en la 24.16 no habrÃƒÂ¡ notarizaciÃƒÂ³n; el canal Mac serÃƒÂ¡ un cask en su tap `MustangXPress7/homebrew-tap` con firma ad-hoc (verificado en GitHub: el tap existe y ya publica casks).

**PlanificaciÃƒÂ³n 24.16 (2026-12-15):** creados `24.16-RESEARCH.md` + 4 planes tracer-first (`24.16-01`, Wave 1: tracer Mac/.dmg/CI + publicaciÃƒÂ³n `beta-0.2.3`; `24.16-02`, Wave 2: cask en el tap Ã¢â‚¬â€ repo separado, bump manual; `24.16-03`, Wave 2: gate del actualizador sin endpoints; `24.16-04`, Wave 3: AppImage amd64) + `24.16-VALIDATION.md`. Plan-checker: PASS tras 2 revisiones (3 bloqueantes + 6 avisos corregidos; cross-builds headless `CGO_ENABLED=0 -tags headless` ejecutados en verde por GOOS). Commits `6001aa5`, `c92e5dc`, `28ab277` (solo `.planning/phases/24.16-Ã¢â‚¬Â¦/` vÃƒÂ­a `git add -f`). Lista para `/gsd-execute-phase 24.16` cuando el owner lo ordene. **Enmienda del owner (2026-12-16):** ningun plan se detiene en pruebas en Mac/Linux real; las UAT de doble clic (Mac 01-T4/02-T3, Linux 04-T3, amd64/arm64) quedan DEFERRED-POST-RELEASE para betatesters tras publicar la `beta-0.2.3`, y cada plan acaba solo cuando compila/paqueta y verifica en verde en CI.

**EjecuciÃƒÂ³n 24.16-01 (2026-12-16):** plan 01 ejecutado en secuencial sobre `develop` (commits `0595e01` tracer data-root fuera del bundle/AppImage con fix de boot pre-DB y tests TDD, `d48a555` build-macos .app/.dmg ad-hoc + smoke sin escrituras en el bundle, `59a8d94` skip-set .dmg/.AppImage en ambos bloques python del manifest + guarda len==5 + SHA256SUMS/notas/bloque cask; SUMMARY `32af8af`). VerificaciÃƒÂ³n local verde: tests dirigidos `TestResolveDataRoot|TestPlatformDefaultRoot`, `go build ./...`, vet y cross-builds headless windows/darwin/linux; python real del YAML sobre dist sintÃƒÂ©tico (manifest=5, verify verde). **Pendiente del owner (no ejecutado por el executor):** pushear develop + tag `beta-0.2.3` y leer ese run CI (plutil/codesign/hdiutil/smoke + manifest/notas publicadas) Ã¢â‚¬â€ hasta entonces la clÃƒÂ¡usula CI de los must-haves NO se da por cumplida. UAT de doble clic en Mac registrada DEFERRED-POST-RELEASE en el SUMMARY (la traslada el orquestador a `24.16-UAT.md`), jamÃƒÂ¡s pasada. Siguiente: planes 02 (cask, consume el bloque sha del job summary del run del tag) y 03 (gate del actualizador).

**Cierre de gaps de 24.15 (2026-12-14):** ejecutados 24.15-04 (commits `42bcdea`..`5431112`: clave compuesta por direcciÃƒÂ³n en `transfer.go` + reporte vivo en receptor con rpID resuelto y clear exacto/TTL en sync/upload/inbox/bridge), 24.15-06 (`f305a6e`..`80ff6c6`: discriminador own-register por `local_path` vacÃƒÂ­o + `hosted_confirmed` aditivo; revocaciÃƒÂ³n supersede los settings hosted), 24.15-05 (`120b9da`..`6158cc0`: `resolvedStatus` como ÃƒÂºnica fuente terminal post-refresh en `tick()`, `sync_completed`/`sync_push_completed` reconocidos con pins Go de writer real, direcciÃƒÂ³n desde el reporte vivo, semilla de proyectos locales alojados en el custodio) y 24.15-07 (`bdba221`..`ddd88d1`: `MarkInboxDelivered` del `member_added` servido al propietario + exclusiÃƒÂ³n delivered en `parkingViewFilter` pending). Verifies: `npm test` 1025/1025 (en 24.15-05), `go test -run 'TestTransfer|TestMemberAdded'` y `go build ./...` en verde en HEAD (`ddd88d1`). Hallazgo registrado en 24.15-04: 5 fallos de regresiÃƒÂ³n amplia (`TestSyncTracer`, `TestSyncPushReviewDecidePullHTTP`, 3Ãƒâ€” Hosted invite) ya fallan igual en la base `8d9d3f9` Ã¢â‚¬â€ preexistentes, ajenos a estos planes. Re-verificaciÃƒÂ³n de la fase ejecutada tras los gaps (commit `35366b3`): `24.15-VERIFICATION.md` = **human_needed, 33/33 must-haves verificados en cÃƒÂ³digo** (18 de 01Ã¢â‚¬â€œ03 re-chequeados + 15 truths de gaps 04Ã¢â‚¬â€œ07 contra HEAD); `npm test` 1025/1025 en la pasada del verificador. ÃƒÅ¡nico pendiente: reanudar la UAT humana con dos nodos reales en navegador (tests 2Ã¢â‚¬â€œ4 de `24.15-UAT.md`). Los 5 fallos preexistentes en la base `8d9d3f9` quedan registrados en la verificaciÃƒÂ³n como deuda ajena de `develop`.

**Segunda ronda de gaps de 24.15 (2026-12-14, re-UAT del owner + DBs/logs de dos sesiones):** diagnosticados G-24.15-4A..4E (`.planning/debug/uat-rerun-*.md` + evidencia runtime saneada en `uat-rerun-evidence.md`) y ejecutados 24.15-08 (`f9548af`..`73d3c9c`: filas por direcciÃƒÂ³n en tick + auto-retiro de completadas, reportes de receptor bajo el projectID verificado sin resolve polimÃƒÂ³rfico, `ListAllProjects` para server_admin en el custodio, fuera re-reporte post-upload), 24.15-09 (`785123b`..`95b22c2`: serve+ack de `member_added` al propietario hosted vÃƒÂ­a resolver DID fail-closed, pull solo-diferido own-register con fallback de credenciales hosted, `hosted_confirmed` completo Ã¢â‚¬â€ emisiÃƒÂ³n en todo accept que completa hosting + reconciliaciÃƒÂ³n en pull + flag `own_register` que distingue la fila propia con workspace de la unida Ã¢â‚¬â€ e integridad namespace-aware para las filas del auto-host) y 24.15-10 (`b7fb0f4`, `92be056`: cura LAN para filas sin Tailcat Ã¢â‚¬â€ race IP-literal desacoplada de `TailcatAddr` con persistencia de la direcciÃƒÂ³n ganadora y firewall exe+puerto re-asegurado Ã¢â‚¬â€ y raÃƒÂ­z de datos determinista vÃƒÂ­a `os.Executable()`/`ResolveDataRoot` como hardening; la evidencia degradÃƒÂ³ la hipÃƒÂ³tesis B1: los 15 arranques de ambas sesiones resolvieron el mismo `data_dir` por instancia). Re-verificaciÃƒÂ³n tras la segunda ronda (commit `232fe65`): `24.15-VERIFICATION.md` = **human_needed, 46/46 must-haves en cÃƒÂ³digo** (33 previos re-chequeados + 13 nuevos de 08Ã¢â‚¬â€œ10); `npm test` 1034/1034; sets Go dirigidos en verde. Los 5 fallos preexistentes siguen idÃƒÂ©nticos (incl. el quinto, `TestHostedAcceptBindsOwnerAndReusesSignedToken`, comprobado en worktree temporal en `b07e224` por el verificador: misma aserciÃƒÂ³n y mismo 502) Ã¢â‚¬â€ deuda de fixtures ajena, clasificada con corroboraciÃƒÂ³n runtime (los flujos cubiertos funcionaron en las sesiones reales del owner). Riesgos residuales anotados: vigilancia DID de custodio en topologÃƒÂ­a partida (la cura clavea por DID de autoridad), parking `orphan_incoming` 559 document-only, y el degradado de 4B con receta close/reopen como ÃƒÂ­tem de UAT. **ÃƒÅ¡nico pendiente para cerrar la fase: UAT humana tests 2Ã¢â‚¬â€œ4 con exe nuevo en dos nodos reales** (incluida la receta de 4B).

**Tercera ronda de gaps de 24.15 (2026-12-15, contraste del anÃƒÂ¡lisis de Claude contra el cÃƒÂ³digo de `develop`):** ejecutados 24.15-14 (`c4db26d`, `573a8ad`, `b29dbc3`: identidad global de proyecto UUID en `projects.global_id`/`remote_projects.global_project_id`, migraciones append-only v64+v65, claves hosted/usuario/cachÃƒÂ©/aud por identidad global, reconexiÃƒÂ³n fail-closed con global vacÃƒÂ­o; tests `TestHostedProjectIdentity_*` en verde, set dirigido idÃƒÂ©ntico al baseline `28ab277` en worktree limpio) y 24.15-15 (`028ec72`, `3d22194`: log de motivo en todo 401/403 sin secretos con respuestas byte-idÃƒÂ©nticas, tests de espejo/papelera/ÃƒÂ³rdenes diferidas, texto normativo del espejo en PRODUCT/INVARIANTS/DELETE y correcciones de `approved` en CLAUDE.md). Exe reconstruido; la build anterior queda invalidada para UAT. Pendiente ÃƒÂºnico: reanudar la UAT humana tests 2Ã¢â‚¬â€œ4 de `24.15-UAT.md` con el exe nuevo. Detalle en `24.15-14-SUMMARY.md` y `24.15-15-SUMMARY.md`.

Phase 24.5 execution complete (24.5-01/02/03). Automated verification: 13/13 must-haves, status human_needed (`24.5-VERIFICATION.md`). Gates: REVIEW fixed (CR-01..CR-03, WR-01..WR-05; CR-03 dismissed-toast fixed in c7f10df), SECURITY verified (0 open), VALIDATION nyquist_compliant true (post-audit blocker fixed). `npm test` 62/601 green; dist rebuilt; phase-scoped Go checks green; full `go test ./...` pre-existing/foreign `internal/server` failures only.

**Cierre 24.2 (2026-12-08):** cerrada por decision del owner. Gaps 06-07 diferidos como deuda tecnica no bloqueante de beta (no reabrir la fase; si regresan, se atienden en la rebanada que los provoque).
**Fase 24.3 abierta:** endurecimiento de integridad y confianza (8 rebanadas). Decisiones del owner (2026-12-05): cifrado de datos estudiado mÃƒÂ¡s adelante; corte limpio sin compatibilidad con equipos anteriores; enlaces antiguos solo para entrar; huella del certificado atada a la invitaciÃƒÂ³n.

**Cierre 24.10 (2026-12-12):** ejecutados 24.10-01..04 + gap-closure 24.10-05 (G-01: modales de proyecto/remoto, detectado en la primera verificaciÃƒÂ³n 17/18). VerificaciÃƒÂ³n final 18/18 passed (`24.10-VERIFICATION.md`, threats open 0); reviews corregidos (WR-01/02/03 en 01Ã¢â‚¬â€œ04; WR-01/02 en 05). Extracciones: `app.js` 11,317Ã¢â€ â€™10,765 lÃƒÂ­neas (366Ã¢â€ â€™352 funciones top-level); mÃƒÂ³dulos nuevos `app-tabs.js`, `app-modals.js`, `server-dashboard.js`, `auth-session.js`. `npm test` 819/819. Backlog diferido: IN-01 (exports muertos preexistentes `navigateTo`/`loadPageData`/`getCurrentUserName`). Nota para planificar 24.11: 24.10-03 ya extrajo el dashboard servidor y `decideJoinMode` venÃƒÂ­a extraÃƒÂ­do Ã¢â‚¬â€ reconciliar alcance (queda p.ej. `renderConnectionBlocks`).

**Cierre 24.11 (2026-12-12):** ejecutados 24.11-01..03 (alcance completo reconciliado por el owner: dashboard+conexiones, plumbing modo servidor+alta por enlace, compartir/enviar a servidor). VerificaciÃƒÂ³n final 12/12 passed (`24.11-VERIFICATION.md`, threats open 0, Nyquist compliant); regresiÃƒÂ³n `npm test` 887/887. Extracciones: `app.js` 10.765Ã¢â€ â€™9.750 lÃƒÂ­neas (352Ã¢â€ â€™350 funciones top-level); bloque servidor cerrado en `server-dashboard.js` (completado), `server-connections.js` y `server-share.js` (nuevos), con wrappers de 1 lÃƒÂ­nea y estado de modo con ÃƒÂºnico hogar en `app.js` (getters/setters vivos). Backlog diferido del code review de cierre: WR-01..04 + IN-01..03 abiertos en `24.11-REVIEW-DISPOSITION.md` (triaje con `/gsd-code-review 24.11 --fix`); warning de `phase.complete` por `dist/app.js` citado en key-files de 24.11-02 (benigno, dist regenerado por build).

**Cierre 24.13 (2026-12-12):** ejecutado 24.13-01 (commit `bd08617`): el Bloque 1 Auth/sesiÃƒÂ³n ya estaba extraÃƒÂ­do single-home en `auth-session.js` desde 24.10-04, asÃƒÂ­ que la fase borrÃƒÂ³ el ÃƒÂºnico residuo sin llamantes de `app.js` Ã¢â‚¬â€ wrapper + alias `_getAuthHeader` (reversiÃƒÂ³n de D-24.10-04c con cero llamantes re-verificados), comentario guÃƒÂ­a stale y asignaciÃƒÂ³n duplicada de `window.lock` Ã¢â‚¬â€ y aÃƒÂ±adiÃƒÂ³ el gate estÃƒÂ¡tico D-24.13 (4 its) en `auth-session.test.ts`; `auth-session.js` intacto byte a byte. `app.js` 10.420Ã¢â€ â€™10.414 lÃƒÂ­neas / 347Ã¢â€ â€™346 funciones (mÃƒÂ©todo node; grafo graphify stale @ b0d9b42, 393 nodos, no regenerado por decisiÃƒÂ³n registrada). VerificaciÃƒÂ³n final 8/8 passed (`24.13-VERIFICATION.md`, threats open 0, Nyquist compliant); review de cierre WR-01..04 + IN-01..02 corregidos en el gate (commits `6a64eaf`Ã¢â‚¬â€œ`831ab69`), disposiciÃƒÂ³n en `24.13-REVIEW-DISPOSITION.md`. RegresiÃƒÂ³n `npm test` 922/922; `go build ./...` + `go vet ./internal/server/...` en verde. Serie 24.x de desacoplamiento de `app.js` cerrada (24.10Ã¢â‚¬â€œ24.13); puntero en fase 26 (post-beta).

**Cierre de gaps de 24.3 (2026-12-07):** 11 planes en disco (8 originales + `24.3-09`, `24.3-10`, `24.3-11`, todos `gap_closure: true` y revisados sin bloqueos). Listos para `/gsd-execute-phase 24.3 --gaps-only`; no ejecutados, no commiteados. El puntero global sigue en fase 26. Override registrado: la compuerta de cobertura de decisiones no pudo parsear el formato preexistente de `24.3-CONTEXT.md` (`### D-24.3-NN` en vez de viÃƒÂ±etas `- **D-NN:**`); el owner eligiÃƒÂ³ seguir y anotar sin modificar ese documento. Los planes originales ya citan D-24.3-01..D-24.3-08.

## Milestone Goals

Mover metadata interna (safety backups, snapshots de review, staging de push) bajo `data_root` para que el servidor nunca necesite crear carpetas dentro de carpetas de proyecto del propietario con StoragePath absoluto, eliminando el error "Access is denied" en `os.MkdirAll`.

Requirements (RF-01..RF-08, RNF-01..RNF-04) captured in `.planning/REQUIREMENTS.md`.
Context in `.planning/phases/23.12-fix-permisos-propietario/23.12-CONTEXT.md`.
Research in `.planning/phases/23.12-fix-permisos-propietario/23.12-RESEARCH.md`.

## Completed Work

Phase 23.11 (organizacion-datos-almacenamiento) completed previously. Phase 23.13 complete ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â all 8 plans executed:

- Plan 01: ApproveAppliedChange + RejectPendingChange delete parking row atomically with state UPDATE (same sql.Tx)
- Plan 02: AcceptPendingChange + SetIncomingChangeStatus delete atomically; pending.go and server_remote.go wrap callers in WithTx
- Plan 03: handleParking split into ?view=parking (in-transit) and ?view=alerts (needs attention) with parkingViewFilter helper
- Plan 04: Two frontend panels ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â parking (in-transit) and alerts (needs attention), each polling its own ?view
- Plan 05: TestDecideAllIncoming updated to assert row deletion after decide-all accept and reject (gap closure)
- Plan 06: TestConflictPolicyFullFlow updated to assert row deletion after decide accept (gap closure)
- Plan 07: TestOwnerConflictDetectedOnLocalEdit + TestResolveMineNoReviewWindow updated to assert row deletion after resolve-to-mine (gap closure)
- Plan 08: TestResolveMinePreservesCollaboratorVersion, TestResolveMergedWritesAndBacksUp, TestIncomingDecideCancelDoesNotOverwrite updated to assert row deletion after decision (gap closure)
- Plan 23.14-02: retry selectors (GetDueInbox/GetDueBridge/GetDueOwnerPush), parkingBackoff (30sÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â ÃƒÂ¢Ã¢â€šÂ¬Ã¢â€žÂ¢1h, no attempt cap), ExpireParkingShipments TTL job (send-source allow-list only), InboxWorker tick replacing dead-letter-at-5 with backoff rescheduling + delete-on-deliver
- Plan 23.14-03: Bridge forward loop respeta next_retry_at via GetDueBridge, sin cap attempts<10; PullChanges ackea owner_push en 200 y 304 via ClearOwnerPush; AutoSyncLoop propaga el ack en background
- Plan 23.14-04: POST /api/parking/cancel (handleParkingCancel: borra fila scoped id+source, idempotente {ok:true}, autorizaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n por OwnerID / operador para filas globales, suelta locks SetRemoteProjectLock+SetProjectLock al cancelar owner_push) + GET/POST /api/settings/parking-ttl (solo operador, GET devuelve parking_ttl_days, POST valida clamp 1ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ30 vÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a SetParkingTTLDays); rutas en gateMW, go build verde
- Plan 23.14-05: botÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n Cancelar en la UI del parking con helper puro testeable (parking-view.js): isCancellableParkingEntry (true solo pending_inbox/bridge_queues/owner_push ÃƒÆ’Ã†â€™ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â parked/delivered), renderCancelButton con data-id/data-source y escapeHtml; integraciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n en app.js renderParkingEntry + cancelParkingEntry (POST /api/parking/cancel y loadParkingInTransitPanel tras cancelar); vitest tests verdes (17); npm run build verde
- Plan 23.14-06: Tests de integraciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n para Parking 2.0: inbox_worker_test.go ajustado a backoff/expiry con expires_at futuro (tick procesa due rows, backoff aplicado, expiry marca expired); bridge_test.go ajustado a assert attempts vÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a query directa (backoff 30s) + TestBridgeForwardRespectsNextRetryAt; sqlite_test.go con tests de ClearOwnerPush, IncrementParkingAttempt, MarkParkingExpired; suite completa verde (Gap B pre-existentes documentados).

## Decisions

- [Phase 25]: 25-01: Wave-0 contract gates (tokens/layout-portrait) lock 25-UI-SPEC foundation; --touch-min wired to .mobile-user-trigger; light MED-02 re-resolution enforced; backdrop-filter baseline=6 frozen for 25.2.
- [Phase 24.19]: 24.19-04: escaneo de extensiones v?a `view=scan` en endpoint existente (sin endpoint nuevo); opciones reales del modelo (persistent/project/exclude) cubren persistente-recurso/proyecto/ignorar. Exclusiones por patr?n/carpeta por defecto en manifest+watcher (higiene local, no lista negra de hosting); plantilla Adobe en UI sobre POST existente.
- [Phase 24.19]: 24.19-01: watcher en Go puro con instantÃƒÂ¡neas size+mtime (sin `fsnotify`, sin CGO, sin hashear media de decenas de GB); integrado en el `AutoSyncLoop` real de `internal/server/client_mirror.go` antes del pull, sin segundo temporizador. Drafts solo en memoria; el contador de UI lee el endpoint existente `/local-changes` y muestra 0 si la lectura falla (INV-12). NingÃƒÂºn draft pasa a `parked` sin el botÃƒÂ³n Enviar (INV-04/13); sin cola, endpoint ni estado de cambio nuevos (INV-18).
- [Phase 24.5 GAP]: el UI-SPEC posterior manda sobre el literal azul del GAP-PLAN/plan-04: se retira `#3b82f6` y la direcciÃƒÂ³n se lleva con glyph Ã¢â€ â€˜/Ã¢â€ â€œ + etiqueta espaÃƒÂ±ola `subiendo`/`bajando` en fila, pastilla y lÃƒÂ­nea de conexiÃƒÂ³n; pista secundaria solo con `--accent-soft`/`--warning-soft` existentes, sin tokens nuevos (commit 1256ee1).
- [Phase 24.5 GAP]: Waves 2-4 solo verificaciÃƒÂ³n (CR-01..03, WR-01..05 y `timeout:0`/`onCompleteOnce` ya implementados en 65f961f/281910d/fdd038a); sin reimplementaciÃƒÂ³n ni cambios en `internal/server/projects.go` (24.6/24.7 gobiernan esa ruta).
- [Phase 24.5]: 24.5-GAP: correcciÃƒÂ³n tras rechazo del owner: `#btn-transferencias` es la ÃƒÂºnica pastilla (topbar), el detalle es un desplegable compacto bajo la topbar y la caja flotante de 380px se retira; `Eliminar` en filas `completado` quita fila y limpia `transferStore.state` (persistido, sin tocar archivos ni endpoints); `transferFailureCause` usa `cause/error/message` real del payload antes del genÃƒÂ©rico; sin endpoint ni cola nueva (INV-12/13/18).
- [Phase 24.5]: 24.5-GAP: correcciÃƒÂ³n 2Ã‚Âº rechazo: `renderConnectionBlocksState` solo pinta `Enviando/Recibiendo` si `isActivePhase` (active + fase push/pull + !idle); en inactivo dice `Sin actividad`. El sondeo retira como `idle:true` las filas inactivas sin fallo de intento actual (`isCurrentAttemptFailure` exige fecha dentro del intento), `settleTransfer` vacÃƒÂ­a callbacks antes de retirar y `resolveTransferRowStatus` trata filas retiradas como `neutral` para no falsos toasts de fallo. `resolveRowStatus` puro queda intacto.
- [Phase 24.5]: 24.5-01: panel global fijo `#transfer-panel` bajo `<body>` hermano de `#transfer-toast`; una fila por rpID con `project_name`, direcciÃƒÂ³n, bytes/total, `pct` (`null` con `total<=0`), `STATUS_LABELS` y render seguro por `textContent`; nombres nunca rutas absolutas; ningÃƒÂºn dato del backend por `innerHTML`.
- [Phase 24.5]: 24.5-01: tercer suscriptor `renderTransferPanelState` de `transferStore`; ÃƒÂºnico `setInterval` de progreso sigue siendo `transferStore` (500 ms); helper puro `web/static/features/sync/transfer-panel.js` (`buildTransferRows`, `resolveRowStatus`, `formatSpeed` firma, `STATUS_LABELS`, `NEUTRAL_SPEED`, `_resetTransferPanelForTests`); sin endpoint/ruta/estado nuevo; `dist/` no se edita en este plan (se regenera en 24.5-03).
- [Phase 24.5]: 24.5-01: `pollAcceptPullProgress` conserva registro/start (`transferStore.startPolling(remoteId,'pull')`) y limpieza/recargas de completion vÃƒÂ­a `transferStore.onCompleteOnce`, pero retira presentaciÃƒÂ³n ad-hoc (`conn-*`, `showToast` "SincronizaciÃƒÂ³n en segundo plano terminada", `showSyncCompletedToast`, pintado `active:false`, segundo `setInterval`); `pollAcceptPullProgress` no consulta `pull/status`.
- [Phase 24.5]: 24.5-01: acciÃƒÂ³n ÃƒÂºnica `act_136` registrada en `DOM_ACTIONS` (`act_135` intacto); `data-op` `toggle|retry|dismiss`, `data-id` numÃƒÂ©rico validado; `toggle` conmuta `aria-expanded` + `detail.hidden`; `retry` reusa `pullRemoteChanges`/`pushRemoteChanges` por direcciÃƒÂ³n; `dismiss` solo oculta en UI; sin POST/fetch/`setInterval` propio.
- [Phase 24.5]: 24.5-01: CSS `.transfer-panel`, `.transfer-panel-pill`, `.transfer-panel-detail`, `.transfer-panel-row` con `--surface`, `--border`, `--accent`, `--text-secondary`, `position:fixed`, z-index, detalle scroll + responsive mÃƒÂ³vil; `.transfer-panel.hidden`; sin animaciones nuevas; reduced-motion heredado; `<progress max=100>` nativo con `aria-label`, `value` solo con `pct` real; una sola `role="status" aria-live="polite"`.
- [Phase 24.5]: 24.5-03: `formatSpeed(current, previous, nowMs)` puro honesto; `(current.bytes-previous.bytes)/((current.updatedMs-previous.updatedMs)/1000)`; `NEUTRAL_SPEED='Ã¢â‚¬â€'`; real `0 B/s`; nunca negativo; `dt<=0`, sample ausente, `delta<0`, `phase`/`started` change => `'Ã¢â‚¬â€'` + reset; `delta<0` reset por byte regression `.part` / `progressWriter.sent:start`; per-rpID windows independent; source real `bytes`,`started`,`updated`,`phase`; no `Date.now()` in helper; `_resetTransferPanelForTests()`.
- [Phase 24.5]: 24.5-03: render velocidad fila + pastilla desde `formatSpeed`; `Velocidad`; sin ETA; sin porcentaje inventado; no segundo poll/fetch/timer/endpoint/state/dependency; speed summary + responsive/contraste con tokens existentes; reduced-motion; single live; `progress` indeterminado `value` omitido; aria nombres con proyecto; `Reintentar`, `Ocultar aviso`; disabled + `aria-describedby`; no `Descartar` promises deletion.
- [Phase 24.5]: 24.5-03: `web/static/dist/` regenerado solo `npm run build`; no hand edit; no entry point; `npm test` 61/554 + pretest + build verde; `go test ./internal/server -run "TestRemoteProjectsPullProgress|TestPullStatus" -count=1` verde; full `go test ./...` FAIL pre-existing/foreign `internal/server` + `panic test timed out after 10m0s`, output saneado en SUMMARY.
- [Phase 24.5]: 24.5-03: `dist/features/sync/changes.js`,map generated by full build; pre-existing uncommitted `web/static/features/sync/changes.js`, `changes.js`,map + `change-preview.test.ts`, `changes-open-conflict.test.ts`, `package.json` BOM, `internal/server`, `internal/db`, untracked tests not attributed/reverted/clobbered; phase committed only plan-scope + generated dist; `.planning` gitignored `commit_docs=false`; no `git add -f`; no `git add .`/`git add -A`.
- [Phase 24.3]: 24.3-02 (C-07/D-24.3-01): POST /api/network/share-incoming exige payload canÃƒÂ³nico firmado Ed25519 verificado en internal/crypto antes de persistir; from_did derivado de la firma; to_did local; ts Ã‚Â±5min; nonce single-use PK(nonce,from_did) migraciÃƒÂ³n append-only v60 share_nonce TTL+purga; server_url corroborado vs contacto verificado; ajeno->pending sin descarga sin auto-host; no auto-alojamiento sin contacto verificado; camino sin firma retirado; sin credencial nueva; producers handleShare+deliverContactRequest firman; INV-09/10/16
- D-23.12-01: Safety backups bajo <data-root>/backups/<projectID>/<timestamp>/<archivo>
- D-23.12-02: Snapshots de review bajo <data-root>/reviews/<projectID>/<changeID>/
- D-23.12-03: Staging sin projectDir/.pending; solo data_root/storage/staging/ y data_root/temp/espejosync-staging/
- D-23.12-04: RevertChange lee snapshots desde data_root
- D-23.12-05: Archivos finales de usuario en projectDir solo si carpeta padre existe
- D-23.14-02: parkingBackoff es tabla pura (30s,60s,2m,5m,15m,30m,1h tope) sin cap de intentos; GetDue* filtran origin_local=1 y state parked/delivered; ExpireParkingShipments expira solo fuentes de envÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­o (pending_inbox, bridge_queues, owner_push); InboxWorker borra al entregar y re-programa con backoff al fallo; dead-letter a 5 eliminado
- D-23.14-03-01: forwardBridgeQueues usa GetDueBridge() en lugar de GetQueuedBridgeItems(10) para respetar next_retry_at y eliminar el cap de attempts < 10
- D-23.14-03-02: Fallo en forward usa parkingBackoff(attempts) + IncrementParkingAttempt para re-programar con next_retry_at, sin tope de intentos, expira por TTL
- D-23.14-03-03: PullChanges llama ClearOwnerPush(rp.ID) tanto en 304 (owner inalterado) como en 200 (delta aplicado), borrando filas owner_push en la misma transaccion
- D-23.14-03-04: AutoSyncLoop ya llamaba PullChanges; con Task 2 el ack de owner_push ocurre automaticamente sin intervention manual
- D-23.14-04-01: handleParkingCancel cancela filas source IN (pending_inbox, bridge_queues, owner_push) scoped id+source; projectID>0 exige OwnerID==userID (403), projectID==0 exige operador; idempotente {ok:true}; owner_push suelta SetRemoteProjectLock(false)+SetProjectLock(false) (Pitfall 7)
- D-23.14-04-02: handleParkingTTLEndpoint copia patrÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n handleSyncToastSilenced: operador vÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a GetOperatorUserID; GET devuelve {parking_ttl_days}; POST valida 1ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ30 (fuera de rango 400, sin permiso 403)
- [Phase 23.14]: handleParkingCancel: cancel source IN (pending_inbox, bridge_queues, owner_push) scoped id+source; projectID>0 exige OwnerID==userID (403), projectID==0 exige operador; idempotente {ok:true}; owner_push suelta locks
- [Phase 23.14]: handleParkingTTLEndpoint: copia patron handleSyncToastSilenced; operador via GetOperatorUserID; GET devuelve {parking_ttl_days}; POST valida 1-30 (400 fuera de rango, 403 sin permiso)
- [Phase 23.17]: 23.17-01: Los IDs ya eran unicos en los tres HTML (401/13/6); se documento en la auditoria en vez de renombrar campos sin necesidad
- [Phase 23.17]: 23.17-01: Patron ARIA de tabs/menus documentado para 23.17-05; no se implementa en el baseline para no acoplar cambios de JS
- [Phase 23.17]: 23.17-01: Modales custom conservados en 23.17-01; se corrige id de titulo duplicado y retorno de foco global, migracion a <dialog> nativo delegada a 23.17-02
- [Phase 23.17]: 23.17-01: Fuentes via preconnect + link en el head; self-hosting diferido a 23.17-04 por uso LAN sin Internet
- [Phase 23.17]: 23.17-01: No se regenero web/static/dist: build roto por migracion TS ajena y dist ya tiene cambios no relacionados
- [Phase 23.17]: 23.17-02: el modal helper crea <dialog> nativo con showModal()/close() y eventos cancel/close; se retiran aria-modal, trapFocus, __returnFocusTo y el listener global de Escape
- [Phase 23.17]: 23.17-02: notifyClose por instancia conserva la semantica de onClose (solo cierre de usuario); closeModal/closeAllModals no notifican para confirm.ts
- [Phase 23.17]: 23.17-02: los tres paneles flotantes usan el mismo contrato nativo; la clase hidden se retira al abrir porque .hidden display:none !important gana a dialog[open]
- [Phase 23.17]: 23.17-02: ::backdrop con overscroll-behavior contain sustituye el bloqueo global de scroll; dist no se regenera (build roto por migracion TS ajena) y la runtime queda como backstop humana
- [Phase 23.17]: 23.17-03: los IDs ya eran unicos (401/13/6); no se renombro ninguno, solo se anadio setup-confirm-hint para cerrar IN-03 (gate 14/14)
- [Phase 23.17]: 23.17-03: aria-describedby de data-folder-error queda en el markup y app.js alterna aria-invalid/aria-describedby solo ante errores reales, con mensajes por textContent
- [Phase 23.17]: 23.17-03: se completaron name/autocomplete/inputmode en campos de host/token/ruta/IP/dominio/puerto sin inventar parametros de API
- [Phase 23.17]: 23.17-03: se retiraron aria-label redundantes de botones con texto visible; aria-label queda para controles solo-icono y WR-02 sigue intacto
- [Phase 23.17]: 23.17-03: no se regenero dist (build roto por migracion TS ajena); la verificacion en runtime queda como backstop humana
- [Phase 23.17]: 23.17-04: 210 estilos inline (194/8/8) extraidos a 93 utilidades u-* con tokens; literales repetidos promovidos a --space-half y --warning-ink en :root
- [Phase 23.17]: 23.17-04: utilidades al final de style.css sin !important nuevo; u-js-hidden:not([style]) preserva los style.display='' de app.js sin tocar JS
- [Phase 23.17]: 23.17-04: prefers-contrast: more re-resuelve bordes/texto secundario via --text y anade delimitador --error sin cambiar acento ni anillo de foco
- [Phase 23.17]: 23.17-04: tres bloques prefers-reduced-motion consolidados en una regla global con scroll-behavior; changes.css conserva regla local mas especifica
- [Phase 23.17]: 23.17-04: deuda de Google Fonts documentada (WOFF2 OFL + @font-face + retirada de enlaces); enlaces LOCKED de 23.17-01 intactos y dist sin regenerar (build roto)
- [Phase 23.17]: 23.17-05: la barra de vistas es un tablist ARIA y no <nav aria-current>, porque switchTab conmuta paneles en el mismo documento sin cambio de ruta; la alternativa descartada queda documentada junto a switchTab
- [Phase 23.17]: 23.17-05: un envoltorio con nombre por manejador unico (136) preserva this/event y literales; los valores data-action solo seleccionan claves de un Map, sin interpolacion en codigo ni HTML
- [Phase 23.17]: 23.17-05: delegacion a nivel de document como unica estrategia de enlace; view-loader.bindActions solo valida y marca cada montaje para no duplicar listeners
- [Phase 23.17]: 23.17-05: index.html queda como cascara con tres fragments servidos por /static/views sin cambios Go; dialogos y paneles flotantes se quedan para preservar el contrato de foco de 23.17-02
- [Phase 23.15]: 23.15-01: La direcciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n del cambio es proyecto+DID fija al crear el parked; origen/destino/actor se guardan y source queda como auditorÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a (D-01/02/23)
- [Phase 23.15]: 23.15-01: El borrado de la fila de parking ocurre en la confirmaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n del destinatario, nunca al aceptar el POST (D-07)
- [Phase 23.15]: 23.15-01: v57 hace backfill transaccional de solo parked/delivered y DROP de 4 tablas legacy en el mismo paso, autorizado por el usuario con 'autorizar-drop' tras verificar 0 filas en trÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡nsito y backups SHA-256
- [Phase 23.15]: 23.15-01: PRAGMA user_version es len(migrations)=45, no la etiqueta v57; las etiquetas vNN tienen huecos
- [Phase 23.15]: 23.15-01: backups pre-v57 verificados por SHA-256: database/espejosync.db.pre-v57-20261120-184814.bak y data-test/database/espejosync.db.pre-v57-20261120-184814.bak
- [Phase 23.15]: D-05/D-08: drainToRecipient es solo transporte; sin decisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de la autoridad la fila sigue parked y el ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡rbol canÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³nico no cambia
- [Phase 23.15]: Open Q6: el auto-apply de IsServerMode es el espejo posterior a la decisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de la autoridad, no una aprobaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n encubierta
- [Phase 23.15]: D-06: el rechazo propio se conserva como ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«CopiaÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» del workspace y se reenvÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a con EnqueueChange como cambio nuevo con origin/dest frescos
- [Phase 23.15]: INV-08 se actualiza en el mismo PR con acato, ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«CopiaÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â», cambio nuevo y la razÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n literal
- [Phase 23.15]: El valor de decision de local_backups para una copia rechazada es ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«cancelÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» (CHECK de la BD: overwrite/keep_both/cancel/restored)
- [Phase 23.15]: 23.15-03: DelegationClaims es tipo nuevo (no InvitationClaims): iss=DID propietario, aud=DID proyecto derivado por DelegationAudienceForProject, sub=delegation, exp corto, scope send,receive; la clave privada nunca sale del propietario
- [Phase 23.15]: 23.15-03: VerifyDelegation valida firma/EdDSA/iss/aud/exp; VerifyDelegationScoped aÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±ade el scope y el gate exige send+receive (D-10)
- [Phase 23.15]: 23.15-03: revoke = borrar credencial en el hub; los cambios en vuelo quedan parked y reintentan con el parkingBackoff existente, sin segundo worker (D-13)
- [Phase 23.15]: 23.15-03: el handshake porta solo la credencial del propietario; sin hub_did/hub_url/hub_ip (D-14)
- [Phase 23.15]: 23.15-03: sin superficie de hub para el colaborador; ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«EnviarÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» reutilizado devuelve 202 ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«enviadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â», nunca ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«aplicadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» (D-11/D-12/INV-12)
- [Phase 23.15]: 23.15-04: la admisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n se decide una sola vez al aceptar la conexiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n (autoHostOperator); un DID aceptado aloja todos los proyectos sin nueva aprobaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n y la capacidad nunca re-pregunta la admisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n (D-15/D-16)
- [Phase 23.15]: 23.15-04: cuota global server_capacity_projects en el KV existente, operator-only; cuenta ListProjects + staging bajo data_root, sin DB ni logs; sin settings por feature (D-17)
- [Phase 23.15]: 23.15-04: agotar la cuota devuelve 200 con capacity_warning=true/can_host=false y aviso persistente en espaÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±ol, nunca 4xx ni cola de espera (D-18)
- [Phase 23.15]: 23.15-04: delete_hosted_copy emitido por el propietario en /api/projects y ejecutado por el hub con pathguard (DB+archivos+staging, radio un proyecto); DeleteProject cancela el parking en vuelo (D-09/D-19)
- [Phase 23.15]: D-22: el guard de 64 MiB del bridge sigue presente pero se condiciona a un probe de solo lectura de /api/sync/upload/status; un bridge sin la ruta mantiene el rechazo literal (fail-closed)
- [Phase 23.15]: El streaming de archivos grandes por bridge usa 8 MiB chunks, SHA-256 por chunk y total y reanudaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n por offset bajo data_root; WebRTC/Pion intacto
- [Phase 23.15]: sync.BoundedString evita introducir lecturas de cuerpo completas en client_bridge.go, acotando memoria del probe
- [Phase 23.15]: D-12/INV-12: el toast del colaborador se construye localmente con ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«enviadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â»; un 202 nunca afirma ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«aplicadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» aunque el backend cambie su mensaje
- [Phase 23.15]: D-18/INV-18: el aviso de capacidad se fusiona en el modal sendToServer existente y el borrado alojado en revokeFromServer vÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a /api/projects; sin modal ni endpoint nuevos
- [Phase 23.17.1]: 23.17.1-01: active_route singular y available_routes plural salen del mismo switch que unifiedMode, con un solo Snapshot() para ambos endpoints (D-08/D-12)
- [Phase 23.17.1]: 23.17.1-01: el health de loopback de Tailcat se rotula comprobado localmente, nunca tunel remoto verificado (D-09)
- [Phase 23.17.1]: 23.17.1-01: activeRouteView y escapeHtml concentran el render de la etiqueta; se retiran buildStatusDetailsHtml y los decididores DERP/direct
- [Phase 23.17.1]: 23.17.1-01: transport desaparece del modelo de colaboradores en vez de reemplazar el clasificador regex por otra inferencia (D-08/INV-14)
- [Phase 23.17.1]: 23.17.1-02: el motivo de capacidad del hub deja la decision a la autoridad (D-13, PRODUCT.md:109-110)
- [Phase 23.17.1]: 23.17.1-02: capabilities{can_exclude,can_host,can_manage_rules} se calculan en servidor y se publican en la matriz sin quitar role/user_id/changes (D-03/D-22/INV-11)
- [Phase 23.17.1]: 23.17.1-02: can_host reutiliza el objeto de capacidad del hub en proceso; sin llamada al endpoint operator-only (Pitfall 4)
- [Phase 23.17.1]: 23.17.1-03: kind=server suministrado por el cliente exige contacto de custodio con VerifiedAt no vacÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­o y Kind==ContactKindServer en la libreta del operador; 403 en espaÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±ol sin efectos en BD (D-29/INV-09)
- [Phase 23.17.1]: 23.17.1-03: el guard reutiliza resolveLocalOperator/GetContactByDID/VerifiedAt, las mismas primitivas de autoHostOperator; sin segundo deciding path ni validaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n DID propia
- [Phase 23.17.1]: 23.17.1-03: D-30 se resuelve como tres handlers/rutas /api/invites/* retirados; join proxy y sus tres helpers conservados; la regresiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de auto-aceptaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n pasa a mux + cookie real
- [Phase 23.17.1]: 23.17.1-04: el panel describe al custodio como ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«guarda, sirve y parka; decide la autoridadÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â»; sin segunda invitaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n, token, ID remoto, clave peer ni ruta local (D-16/INV-16)
- [Phase 23.17.1]: 23.17.1-04: el literal espejo de capacidad dice ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Sin capacidad: la autoridad elige destino.ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» y `renderCapacityWarning` escapa `info.message` antes de inyectarlo (D-13, Pitfall 5)
- [Phase 23.17.1]: 23.17.1-04: ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«aÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±adir a servidorÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» solo sobre custodio con `verified_at` y `kind=server`; `can_host===false` deshabilita con motivo; sin llamada del cliente al endpoint operator-only (D-28/T-09)
- [Phase 23.17.1]: 23.17.1-04: toggle de rol en General/ConexiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de Nodo, sin `#server-config-reveal`; `syncServerMode()` corre tras `loadViews()` y no se re-llama desde `loadNetwork()` (D-15/D-17)
- [Phase 23.17.1]: 23.17.1-04: un ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnico estado ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«autoridad sin seÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±al ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â cambios en parkingÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â»; toast ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Cambio guardado: reinicia para aplicarÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» sin anunciar el modo antes del reinicio (D-14/INV-12)
- [Phase 23.17.1]: 23.17.1-04: el motivo del rechazo reutiliza `capacity.message` del hub; el bloque ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Carpeta de datosÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» muestra uso/limit sin modal ni encabezado nuevo (D-13/INV-18)
- [Phase 23.17.1]: 23.17.1-05: botones de fila = allowed_actions ÃƒÆ’Ã‚Â¢Ãƒâ€¹Ã¢â‚¬Â Ãƒâ€šÃ‚Â© capabilities; sin can_decide inventado, las acciones sin mapeo siguen gobernadas por allowed_actions calculado en servidor
- [Phase 23.17.1]: 23.17.1-05: el veredicto del backend (matriz role=owner con 200) sustituye a la comparaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n local de propiedad para la visibilidad de acciones de proyecto
- [Phase 23.17.1]: 23.17.1-05: can_manage_rules es isElevated() (firewall), no autorÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a de proyecto; no se usa para ocultar Invitar/Eliminar/Corona
- [Phase 23.17.1]: 23.17.1-05: cancel no es botÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n; se conserva guarda NON_EXECUTABLE_ACTIONS para no convertirlo en approve
- [Phase 23.17.1]: 23.17.1-05: changes.js y app.js consumen el mismo objeto capabilities de /api/sync/decision-matrix
- [Phase 23.17.1]: 23.17.1-06: CHANGE_STATE_LABELS concentra los seis estados canÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³nicos; delivered es solo calificador de transporte, nunca sustituto de parked/applied
- [Phase 23.17.1]: 23.17.1-06: direcciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n + estado sustituyen a las seis etiquetas de origen; se retira PARKING_STATE_LABELS y el filtro por accepted
- [Phase 23.17.1]: 23.17.1-06: la corona emite PROJECT_OWNERSHIP_TRANSFERRED y la suscripciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n recarga la matriz; sin reloads sin argumentos
- [Phase 23.17.1]: 23.17.1-06: statusLabel ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnico en changes.js, toast derivado del status real del backend tras 2xx
- [Phase 23.17.1]: 23.17.1-07: un solo mapa de estados en app.js: parkingStateLabel/Class y BALL_STATE_LABELS/CLASSES se retiran en favor de getParkingStateLabel
- [Phase 23.17.1]: 23.17.1-07: ningÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºn toast de ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â©xito sin 2xx/ack; 202 sin estado canÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³nico se rotula parked, nunca ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«enviadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â»; ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«SincronizadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» desaparece
- [Phase 23.17.1]: 23.17.1-07: executeAction es la ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnica decisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n; copyToClipboard el ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnico copiador; el puente window.showToast se sustituye por un renderizador registrado
- [Phase 23.17.1]: 23.17.1-07: una sola superficie de Alertas (bus) y una sola Copias (diÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡logo nativo del workspace); storage_path se muestra por nombre final y escapado
- [Phase 23.17.1]: 23.17.1-07: el gate literal del plan para alertas es autocontadictorio; se verificÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³ con el predicado equivalente corregido
- [Phase 23.17.1]: 23.17.1-08: los siete bloques `.beta-retired`, el modal ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Solo Modo LANÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â», el asistente Cloudflare y la secciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«AvanzadoÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» se borran del markup con sus `data-action`, funciones y exports; nada se oculta con CSS (DELETE.md, INV-18)
- [Phase 23.17.1]: 23.17.1-08: cuota muerta y Puente retirados en la misma rebanada; el bridge queda interno del parking y el endpoint `/api/projects/quota` no se toca
- [Phase 23.17.1]: 23.17.1-08: feature flags, ui/toast, incoming y outgoing dejan de cargarse en el navegador; el endpoint `/api/settings/feature-flags` queda huÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â©rfano por D-02 y esbuild congela los entry points
- [Phase 23.17.1]: 23.17.1-08: las opciones de revocaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n se renombran a espaÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±ol canÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³nico en vez de borrarse porque son actions vivas con query params del backend (F2 admite renombrar)
- [Phase 23.17.1]: 23.17.1-09: el scroll y el tope de 75vh viven en #panel-dashboard; .dash-column pierde su max-height:60vh y se retira la regla .beta-retired ya sin nodos (D-04/D-26/INV-18)
- [Phase 23.17.1]: 23.17.1-09: #dash-greeting sigue siendo la banda superior del tabpanel; sin <h2> nuevo ni reestructuraciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de #dashboard-server-mode, contrato ARIA de 23.17 intacto (T-23.17.1-22)
- [Phase 23.17.1]: 23.17.1-09: cierre de oleada en verde (npm test 333, go test ./..., gate D-21, dist sin diff); UI-REVIEW.md queda para el paso de cierre de fase con /gsd-ui-review 23.17.1 (D-01)
- [Phase 23.17.1]: 23.17.1-10: el guard 403 se retira de handleCreateByDID para que ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Agregar servidorÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» abra la solicitud DID en un nodo limpio (CR-01/INV-13)
- [Phase 23.17.1]: 23.17.1-10: el guard de custodio mutuo vive en handleShare antes de AddShareInvite y reutiliza GetOperatorUserID/GetContacts/VerifiedAt/ContactKindServer de autoHostOperator (WR-01)
- [Phase 23.17.1]: 23.17.1-10: coincidencia de destino por peer_server_url (sin barra final, case-insensitive) o peer_tailcat_addr; sin segundo deciding path ni validaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n DID propia
- [Phase 23.17.1]: 23.17.1-10: TestAdmissionGuard sin siembra en BD; el 200 se obtiene ejercitando handleContactRequestAnswer por la ruta pÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºblica del mux (D-29/INV-09)
- [Phase 23.17.1]: 23.17.1-11: safeServerUrl devuelve la cadena original recortada, nunca url.href, para que el escape del sumidor se ejerza sobre el markup exacto del enlace (T-23.17.1-26/D-25)
- [Phase 23.17.1]: 23.17.1-11: addServerFromLink rechaza esquemas ajenos a http/https antes de sondear o persistir y envÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a en POST el valor validado; serverOptionHtml reutiliza escapeText/escapeAttr sin tercer escaper (INV-18)
- [Phase 23.17.1]: 23.17.1-11: updateContactName calcula hasCustodian antes de cualquier mutaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n y solo escribe la fila tras confirmedByServer; un no-2xx deja la fila intacta (INV-12)
- [Phase 23.17.1]: 23.17.1-11: contactRenameOutcome concentra ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Nombre actualizado en el custodioÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» y ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Nombre guardado localmenteÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â», sin prometer sincronizaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n futura; bundles dist regenerados solo con los cambios esperados (F5)
- [Phase 23.17.1]: 23.17.1-12: se publica status: applied|rejected en /api/sync/decide (opciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n A del gap) en vez de derivarlo de la acciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n local; D-23 exige que el toast nombre el estado devuelto
- [Phase 23.17.1]: 23.17.1-12: el campo status es aditivo y message se conserva byte-identico, incluido el legado change rejectd (D-03)
- [Phase 23.17.1]: 23.17.1-12: backendResult.status se valida con hasOwnProperty.call(CHANGE_STATE_LABELS, returnedState); sin segundo mapa ni segundo statusLabel (INV-18)
- [Phase 23.17.1]: 23.17.1-12: /api/sync/resolve e incoming-decide no publican status; su toast cae al texto genÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â©rico sin inventar un estado (INV-12)
- [Phase 23.17.1]: 23.17.1-12: ACTION_CAPABILITIES queda vacÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­o como ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnico punto de extensiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n; allowed_actions es el gate de fila y can_* siguen en la matriz para nodo/hub (IN-01)
- [Phase 23.17.2]: D-23.17.2-01-01: loadUnifiedStatus passes the raw /api/network/status payload to updateNetworkStatusIndicator; publishedRouteStatus is removed with no replacement (INV-14).
- [Phase 23.17.2]: D-23.17.2-01-02: E17 tests assert honest outcomes and a static gate forbids reintroducing route promotion in source or bundle.
- [Phase 23.17.2]: D-23.17.2-02-01: server-mode Pendientes reads /api/sync/inbox?all=1 (the custodian panel's own source) through renderPendingInboxEntries(entries, 'pending-shipments-list'); no endpoint, dialog or data-action added (E19/INV-18).
- [Phase 23.17.2]: D-23.17.2-02-02: setPendingShipmentsSummary accepts both project_id and ProjectID so parking and inbox rows collapse to the same project count.
- [Phase 23.17.2]: D-23.17.2-02-03: refreshPendingState unconditionally awaits parking and dashboard reloads after 2xx; the activeTabId guard is deleted, never replaced with a timer or reload (EXTRA2/INV-12).
- [Phase 23.17.2]: D-23.17.2-03-01: btn-warning marks the locked lock and btn-secondary the unlocked one; dash-send-accent is added to send toggles only while unlocked, both toggled inside the single syncLockedUi hydrator.
- [Phase 23.17.2]: D-23.17.2-03-02: the CSS reuses --warning-soft/--warning for the locked lock and --accent-soft/--accent/--accent-glow for the unlocked send toggle; an explicit neutralizer stops an inherited btn-warning from painting an unlocked lock yellow. No new colour tokens and no second state map.
- [Phase 23.17.2]: D-23.17.2-03-03: both transition directions are driven by real clicks on #lock-dash, and a source guard forbids classList manipulation of lock/send state in the test.
- [Phase 23.17.2]: D-23.17.2-04-01: a fixed ::before flex spacer (25vh) replaces margin-top:auto; the panel starts right below it and content flows downward in natural DOM sequence in client and server mode
- [Phase 23.17.2]: D-23.17.2-04-02: #panel-dashboard drops min-height:75vh and keeps max-height:75vh + overflow-y:auto as the single scroll container; scroll appears only past the cap
- [Phase 23.17.2]: D-23.17.2-04-03: the Vitest static gate slices dashboard rule bodies by selector, asserts the 25vh/75vh end state and DOM order, and forbids order, margin-block:auto and justify-content:safe center without touching markup or ARIA
- [Phase 23.17.2]: D-23.17.2-05-01: act_15 calls showContactShareModal() and the former switchTab('conexion') settings shortcut is retired; the two dashboard buttons read Conectar and merge into #contact-share-modal with no new action or dialog (D-32, INV-18).
- [Phase 23.17.2]: D-23.17.2-06-01: the six credential fields render as password inputs with a delegated Ver/Ocultar eye; the value lives only in .value and the eye never reads or logs it (D-31, T-23.17.2-12/14).
- [Phase 23.17.2]: D-23.17.2-06-02: copyIdentityToken reads #identity-token.value and passes through copyToClipboard; success only after resolution, error on rejection; the token is never printed in a toast (INV-12, T-23.17.2-13).
- [Phase 23.17.2]: D-23.17.2-06-03: act_131 was already the live conflict-modal Sobrescribir action, so the eye uses the free act_133 with an explicit data-action on each button; the single delegated registry stays the only listener (Rule 3 deviation).
- [Phase 23.17.2]: D-23.17.2-06-04: the pre-existing direct clipboard call in openProjectFolder is unified into copyToClipboard so app.js has zero direct clipboard API calls (Rule 2 deviation; single-copier gate).
- [Phase 23.17.2]: D-23.17.2-07-01: the eight existing settings sections are direct children of the Conexion tabpanel in General, Conexion, Rol, Red, Alertas, Almacenamiento, Seguridad, Acerca order; nesting is removed instead of being reordered with CSS (D-33, INV-18).
- [Phase 23.17.2]: D-23.17.2-07-02: Conexion receives the explicit closing tag it lacked; the gate separates the eight sections and their title ids from the pre-existing settings-alerts-filter control id, so no new settings surface can hide in the same prefix (T-23.17.2-15).
- [Phase 23.17.2]: D-23.17.2-07-03: h2 and direct-child section margins are zeroed while the auto-fit grid, 10px gap and align-items:start are untouched; #identity-token keeps type=password, act_23/act_24 and its eye (T-23.17.2-16).
- [Phase 23.17.2]: D-23.17.2-08-01: dist y exe se regeneran desde la fuente con `npm run build` y `go build -o espejosync.exe .`; el bundle contiene ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«ConectarÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» y `dash-send-accent` y ya no contiene `publishedRouteStatus` ni ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â«Mi identidadÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â» (T-23.17.2-17).
- [Phase 23.17.2]: D-23.17.2-08-02: `23.17.2-UAT.md` deja los ocho escenarios en `[pending]`; el veredicto lo registra una persona tras clicks reales en el exe reconstruido, sin resultado anticipado (T-23.17.2-18).
- [Phase 23.17.2]: D-23.17.2-08-03: las suites completas (47 archivos / 397 tests de Vitest y `go test ./...`) y los nueve gates de regresiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n pasan antes de abrir la UAT; sin instalaciones nuevas (T-23.17.2-SC).
- [Phase 23.18]: The custodian parks and serves signed project_invite/contact_request without approving, deciding capacity or minting credentials (INV-01/02/10).
- [Phase 23.18]: Direct contact_request delivery stays in deliverContactRequestAsync; the parked worker case no longer pushes to a peer (D-02).
- [Phase 23.18]: Delegation and membership gates unchanged for all three kinds; unknown kinds still return 400.
- [Phase 23.18]: New deferred kinds only normalize to Spanish labels in the single renderParkingEntry, with no new DOM id, modal or button (INV-18).
- [Phase 23.18]: The collaborator accepts a hosted invite with the authority-signed token; handleAcceptShare binds the owner DID for the 23.15 delegation gate and mints no new credential or second invitation (INV-10).
- [Phase 23.18]: A contact request that exhausts direct delivery is parked as contact_request in the single queue; the client importer folds fetched rows into the local pending panel idempotently through a settings marker, with no new endpoint or pull loop (INV-05/06/18).
- [Phase 23.18]: 23.18-03: revocation is read from the custodian revoked remote_projects row; the worker skips recipient-directed rows as a terminal success so no push and no retry storm occur (T-23.18-05).
- [Phase 23.18]: 23.18-03: delete_hosted_copy execution is unchanged and exempt from the skip; revoke only adds a hosted_copy_revoked notice with project id, owner DID and reason, no content (D-06/D-09/D-19).
- [Phase 23.18]: 23.18-03: the notice is stored project_id=0 and origin_local=0 so it stays parked, reaches the collaborator DID after the hosted row is purged, and dedupes by payload hash without a signed token.
- [Phase 23.18]: 23.18-03: TTL-expired inbox rows already project to state expired and are admitted by parkingViewFilter(alerts); only a comment and a mux gate were added, no new view or endpoint (D-05).
- [Phase 23.18]: 23.18-03: renderParkingEntry normalizes hosted_copy_revoked to Copia alojada revocada; expired rows keep the canonical state label. No DOM id, modal or button (INV-18).
- [Phase 23.18]: Fixed CR-01 in the deliverer/worker pair instead of widening GetQueuedInbox: the single state=parked predicate and GetDueInbox stay byte-unchanged (INV-05/06).
- [Phase 23.18]: contact_request removed from the remote push allow-list but kept in IsDeferredInboxKind; production enqueues it locally with project_id=0 behind unchanged delegation and membership gates (IN-02).
- [Phase 23.18]: TestDeferredKindsParked now enqueues contact_request locally and asserts the parked row instead of a 400 on an unreachable push shape.
- [Phase 23.18]: D-03 was already recorded by the owner as custodian-verify on 2026-11-26, so no execution-time checkpoint and no alternative route were introduced.
- [Phase 23.18]: The delegation is read from the parked project_invite payload by matching the share token; the accept request and handshake gain no new field (D-04/INV-18).
- [Phase 23.18]: The live authority POST, its retries and its Tailcat fallback remain the primary path; the local fallback runs only when the hop cannot be completed.
- [Phase 23.18]: PRODUCT.md Entrega diferida en el custodio now states that the parked payload carries a custodian-verifiable authority signature.
- [Phase 23.18]: WR-01 fixed in the importer: origin_did to payload did to member_did priority with EqualFold against identity_user_id; sync.go serve path unchanged
- [Phase 23.18]: Deferred dedupe identity is payload hash plus custodian row id (fallback created_at), so two revoke notices for one project are both delivered
- [Phase 23.18]: One /api/sync/inbox pattern reuses gate cookie and syncAuth; Basic Auth callers are DID-scoped via GetUsername and the cookie path keeps owner all=1
- [Phase 23.18]: DID-only recipients use the repo underscore username form in tests so CreateUser validation accepts the Basic Auth principal
- [Phase 23.18]: Revocation read errors propagate as errors and cause terminal skips at the destructive boundary ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â A missing revocation status is not evidence of a live grant; fail closed without a retry storm
- [Phase 23.18]: Only the already-purged hosted row gates the destructive steps; parking cancellation stays unconditional ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â Notice retries must never repeat os.RemoveAll while the original command contract stays intact
- [Phase 23.18]: Already-parked notices count as satisfied and are deduped per project_id plus recipient DID ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â A partially successful retry converges without duplicating the revoke signal
- [Phase 23.18]: Revoke pull tests use an underscore DID username with registerRoutes and SetBasicAuth ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â CreateUser validation rejects colon DIDs and real syncAuth must be exercised
- [Phase 23.18]: No new endpoint, queue, worker, renderer or approval surface for revoke notifications ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â INV-05/06/18: the custodian only parks and serves already-signed decisions
- [Phase 23.18]: Task 1 ran the authored && chain as four sequential commands because the host is PowerShell 5.1; all four exited 0, preserving the combined command semantics.
- [Phase 23.18]: T-23.18-02 was closed by mitigation evidence only (plan 04 single IsDeferredInboxKind guard plus skipped MarkParkingDelivered); no high threat became an accepted risk.
- [Phase 23.18]: The environmental full-suite row was resolved for the phase gate via targeted green server/db suites and release build, keeping the CI/Linux full-suite re-run as a ship-time backstop.
- [Phase 23.18]: The flagged-unverified prohibitions of plans 04-07 remain human-reviewed in 23.18-VERIFICATION.md; no descriptor-less check_* was invented to auto-pass them.
- [Phase 23.18]: Task 1 was verification-only and produced no file change, so no artifact commit exists for it; its commands and exit codes are recorded in the SUMMARY.
- [Phase 23.18]: 23.18-09: Conexiones card invites park an authority-signed project_invite in the custodian over the authenticated sync hop instead of POSTing to the peer share-incoming endpoint.
- [Phase 23.18]: 23.18-09: The invitation delegation is minted locally with the authority key and travels beside the stored share token, so offline accept verifies it by token match with no handshake field.
- [Phase 23.18]: 23.18-09: Re-invites dedupe by project and addressed DID because each invite mints a fresh token; change_delta delegation and membership gates remain unchanged.
- [Phase 23.18]: 23.18-10: first project_invite binds the authority DID from the verified delegation plus the custodian's approved owner membership; no manual seed, no second binding path
- [Phase 23.18]: 23.18-10: admission check is additive and kind-scoped; verifyPushDelegation and the change_delta membership gate stay byte-identical, foreign issuer stays 403
- [Phase 23.18]: 23.18-11: the deferred credential's TTL derives from ParkingExpiry with a 24 h positive floor; normal 15-minute push delegations and internal/crypto/delegation.go stay byte-identical
- [Phase 23.18]: 23.18-11: the single injectable clock `delegationNowFn` drives both TTL derivation and the offline `custodian-verify` fallback; the parked row's `expires_at` bounds only that credential
- [Phase 23.18]: 23.18-11: signature, EdDSA method, project audience, `send,receive` scopes, `hostedCopyRevoked` fail-closed check and the plan-10 owner-DID binding remain mandatory in the late-wake accept
- [Phase 23.18]: 23.18-12: custodianSyncCredentials returns the exact remote_projects-validated URL with the credential pair; the authenticated hop builds a single target from it and never forwards peerPostTargets
- [Phase 23.18]: 23.18-12: postJSONToTargetsWithAuth refuses any target list other than one; the anonymous postJSONToTargets and handleShareIncoming stay byte-identical
- [Phase 23.18]: 23.18-12: no verified custodian URL means zero POSTs and an honest Spanish manual-link fallback, with no credential or delegation in the owner response or the logs (INV-12)
- [Phase 23.18]: 23.18-12: T-23.18-22/23 registered high/mitigate in the plan threat_model; 23.18-SECURITY.md consolidation stays at phase closure
- [Phase 23.18]: 23.18-13: handleShare with card_invite=true parks through parkCardInviteInCustodian with the addressed joiner_did; zero share-incoming POSTs and an honest manual-link backstop
- [Phase 23.18]: 23.18-13: custodianSyncCredentials resolves by verified server URL or Tailcat address from remote_projects; peer_ip:peer_port is never reassembled into a credential URL
- [Phase 23.18]: 23.18-13: the single authenticated target keeps the verified URL and switches only the client to the tunnel for Tailcat-only contacts; tailcatHTTPClientFn is the only test seam
- [Phase 23.18]: 23.18-13: both card-invite entries say "enviado al custodio" only when parked===true, with no new endpoint, modal, button or renderer (INV-18)
- [Phase 23.18]: una invitaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de contacto contra un proyecto alojado sin identidad Tailcat NO se rechaza: se firma con la `custodian_url` verificada (URL-only), se aparca y el toast dice que el colaborador la verÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡ al despertar (INV-12/14). Tailcat es preferencia de transporte, no requisito de emisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n; `clientFor` usa HTTP plano cuando `TailcatAddr` estÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡ vacÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­o. Nunca se firma la direcciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n de la autoridad.
- [Phase 23.18]: `preview-join` con la autoridad apagada ya no devuelve 502: verifica el token firmado en local (`offlineJoinGrant`, mismo predicado que `handleAcceptShare`) y apunta el proyecto remoto a la triple del custodio firmada. `POST /api/remote-projects` ahora guarda el token cuando su proyecto firmado coincide con la fila, para que `setReadAuth` lo envÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­e como Bearer en manifest/pull/file (INV-12/14). Sin coincidencia o firma invÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡lida, no se guarda.
- [Phase 23.18]: `GetHostedProjectOwnerDID` cae en lectura al miembro `owner` aprobado en `remote_project_members` cuando falta el setting `hosted_owner_did:<id>` (filas alojadas creadas antes de que se escribiera). Sin mutar la BD: la fila aprobada la escribiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³ el mismo handshake de alta, asÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­ que `ReadTokenAuth` puede corroborar el token sin fiarse solo del `iss` (CR-01). Sin miembro aprobado, falla cerrado.
- [Phase 23.18]: D-23.18-14-01: the signed invite names the custodian with URL, Tailcat identity and exact port in dedicated claims; tc_addr/tc_port now describe the address the collaborator dials
- [Phase 23.18]: D-23.18-14-02: fail-closed is keyed to a live hosting row on a DISTINCT node, not to an empty triple, so no-row and self-hosted projects keep the local behaviour
- [Phase 23.18]: D-23.18-14-03: one mint helper for the four invite entries; GenerateAuthorityJoinToken stays as the local-case wrapper and the HMAC join segment is untouched
- [Phase 23.18]: D-23.18-15-01: la fila remota usa primero la triple de preview-join, luego las claims custodian_* firmadas y solo en ultimo termino tc_addr/tc_port; nunca la identidad del propietario.
- [Phase 23.18]: D-23.18-15-02: el control muerto se borra del markup y de sus dos manejadores en vez de ocultarse; el texto de Conexion describe la ruta automatica, sin superficie nueva (INV-13/14).
- [Phase 23.18]: D-23.18-15-03: el fallback offline rellena CustodianTcAddr/CustodianTcPort desde claims verificadas, nunca desde share.TcAddr; firma, audiencia, caducidad y revocacion siguen obligatorias.
- [Phase 23.18]: D-23.18-16-01: el tunel usa exclusivamente rp.TailcatAddr (identidad firmada del custodio); la sonda DID/LAN se conserva como ruta al mismo proyecto y no como segundo destino
- [Phase 23.18]: D-23.18-16-02: deadline/timeout en el primer intento = identidad inalcanzable, un solo intento con errTunnelExhausted; cualquier otro error conserva eviccion y reintento con cliente fresco
- [Phase 23.18]: D-23.18-16-03: la regresion E2E usa mint de produccion por mux real, parking syncAuth, autor apagado antes de aceptar y pull Bearer real sin handlers directos ni contexto inyectado
- [Phase 23.19]: D-09: buildCollaboratorModel agrupa por tailcat_addr (luego owner_did/contacto) con hostedCount; nunca por server_url.
- [Phase 23.19]: D-10: la ausencia de proyectos se dice explicitamente con Sin proyectos, fusionando los dos mensajes vacios anteriores en un solo renderizador.
- [Phase 23.19]: D-11: verified_at vacio impide presentar al contacto como miembro/propietario en el modelo, el endpoint shared-projects y el dashboard.
- [Phase 23.19]: D-23.19-03-01: project_extension_rules (v59) is a project-level policy with rule in {include,exclude,persistent}; rules persist across restart and live in Proyecto, never in feature settings (INV-15).
- [Phase 23.19]: D-23.19-03-02: the already-mounted /api/projects/exclusions endpoint serves rules via ?view=rules, POST ext/rule and DELETE ?ext=; no new route or settings surface (INV-18).
- [Phase 23.19]: D-23.19-03-03: a persistent rule auto-applies the existing persistent_resources mark; CategorizeExtension derives project_file vs persistent kind, reusing the file-selection policy.
- [Phase 23.19]: D-23.19-04-01: la preview abre el archivo staged/local con la app del sistema; change_id se valida contra BD y pathguard antes de exec.Command.
- [Phase 23.19]: D-23.19-04-02: boton Abrir fuera de data-action; video grande indica inclusion condicionada a la aceptacion y se abre para decidir (D-05/D-06).
- [Phase 23.19]: 23.19-06: los chips de reglas por extension se funden en la .pd-sidebar existente del detalle de proyecto; sin ruta, modal ni settings por feature (INV-15/INV-18).
- [Phase 23.19]: 23.19-06: detail.js usaba api.projects.*, inexistente en core/api.ts; se importa projectsApi para que el modulo huerfano cargue datos reales.
- [Phase 23.19]: 23.19-06: ningun texto de exito antes del ack 2xx; la seleccion durable se pinta tras recargar reglas y se revierte con error en espanol si falla (INV-12/INV-13).
- [Phase 23.19]: Preview real en la app para cualquier archivo renderizable; video y binarios devuelven 415 y conservan el boton Abrir como backstop (D-05/D-06 matizados por el owner 2026-11-28).
- [Phase 23.19]: Mismo guard que open-external via reviewTarget: gate cookie, propiedad, safeRelPath, ResolvePath + os.Root + VerifyHandleIdentity; sin ruta absoluta al frontend y sin mutar el cambio (INV-04/12/16).
- [Phase 23.19]: El ajuste de ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡mbito del filtro vive en la configuraciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n del Nodo permitida por INV-15; owner levantÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³ la norma de botones en 23.19 y lo pidiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³ explÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­citamente.
- [Phase 23.19]: application une las reglas y exclusiones existentes de todos los proyectos del nodo y el proyecto activo hace de override; sin tabla, endpoint ni renderizador duplicado.
- [Phase 23.19]: 23.19-09: GetContactSharedProjects aÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±ade la perspectiva de colaborador (miembro aprobado + contacto por DID/remote id/owner) y la de contacto servidor (remote_projects con grant vÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡lido, por tailcat/DID) con dedup por proyecto+identidad
- [Phase 23.19]: 23.19-09: el desplegable contact-extra existente muestra proyectos en comÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºn a colaboradores; se amplÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­a sin pestaÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±a ni modal bajo la norma de botones levantada por el owner en 23.19
- [Phase 23.19]: 23.19-09: D-09/D-10/D-11 se aplican sin grouping por server_url, con 'Sin proyectos' explÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­cito y contacto pendiente oculto
- [Phase 23.20]: Clean-state join replay anchors on bootHostedTransportRig and a fresh collaborator mux; AddRemoteProject starts with empty credentials and the hosted pair arrives only on the Bearer pull.
- [Phase 23.20]: First hosted copy is proved with the authority offline: the hosted pair is idempotent, the empty first pull schedules RequestImmediatePull, and the custodian parks without approving.
- [Phase 23.20]: Clean-DB reconnect replay anchors on bootHostedTransportRig plus a fresh collaborator mux; POST stores the signed grant and the Bearer pull delivers the custodian-issued hosted pair.
- [Phase 23.20]: Production returns 201 on create and retarget; the plan 200 expectation was corrected to the real contract without changing production (D-05).
- [Phase 23.20]: Read-token scope and write-route rejection reuse token_read_auth_test.go bearer helper and route table; the hosted Basic push goes through SyncClient.PushChanges over the real mux.
- [Phase 23.20]: 23.20-03 has no own clean-DB test; the boundaries table says so and points to plans 01 and 02 instead of inventing a probe predicate
- [Phase 23.20]: Owner global authorization in CLAUDE.md:3-8 is owner-only; agents do not invoke it to skip the deletion requirement (D-05)
- [Phase 23.20]: Four seeded/direct-handler tests kept alive and tagged 23.20 supporting-only; no assertion, import or literal rewritten (D-04)
- [Phase 23.20]: No new surface, route, migration, dependency or dist edit; dist regenerated only with npm run build (D-05/D-06/D-09)
- [Phase 24]: 24-01: the tray consumes the existing //go:embed web FS instead of a second embed in internal/tray (Go forbids .. in embed paths)
- [Phase 24]: 24-01: Buscar actualizaciones stays MF_DISABLED with a visible PrÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³ximamente reason; plan 04 owns D-24-11
- [Phase 24]: 24-01: makeico uses the standard library only; x/image is absent from the module cache so no package install or new dependency was added
- [Phase 24]: 24-01: srv.Stop() is wrapped in an idempotent closure because tray Salir and main defer can both reach it
- [Phase 24]: 24-02: HKCU Run is the single source of truth; the gate-authenticated handler and server.AutostartEnabled() both read it, with no in-memory cache and no HTTP poll from the tray
- [Phase 24]: 24-02: the autostart checkbox is merged into #settings-red and the indicator into the existing tray menu; registry operations sit behind defaults so tests never mutate the host HKCU hive
- [Phase 24]: Release GUI build moves -H=windowsgui inside -ldflags because Go 1.27 has no -H go build flag; PE subsystem verified
- [Phase 24]: consoleAttach detects an existing dev console and only --console reattaches one in the GUI build; slog always logs under data_root
- [Phase 24]: The favicon is emitted by tools/makeico --png already delivered in plan 01; tools/makeico/main.go was not edited and both tray ICO assets regenerated byte-identically.
- [Phase 24]: The stale .gitignore rule for web/static/icon.png was removed so the generated favicon is tracked and future regeneration shows as a diff, preserving T-24-14 traceability.
- [Phase 24]: Titles keep page identity after the Espejos que se miran brand and omit beta 0.1.0, which stays in tooltip, Acerca de and /api/version (D-24-08).
- [Phase 24]: No endpoint was added: the existing /static/ embed mount serves the icon, confirmed by a live headless 200 image/png probe (INV-18).
- [Phase 24]: D-24-11 one-way: auto-update contract frozen (owner 'Congelar propuesto' 2026-11-30): canal latest + manifest {version,assets[{os,arch,url,sha256}]} + SHA-256 fail-closed before exe replace + activation only from tray menu with confirmation/restart, no silent startup update.
- [Phase 24]: 24-05: Android deferred with written reason (gomobile needs native wrapper + second channel); macOS headless in beta (native tray out of scope)
- [Phase 24.1]: Linux tray uses getlantern/systray v1.2.2 behind linux && !headless with CGO_ENABLED=1
- [Phase 24.1]: Alert reason on Linux travels via SetTitle because SetTooltip is a no-op there
- [Phase 24.1]: Autostart indicator uses AddMenuItemCheckbox (mandatory on Linux) as disabled informational entry
- [Phase 24.1]: Native menu clicks bridged into runLoop as msgMenuAction messages
- [Phase 24.1]: macOS ships as flat binary (no .app bundle, no LSUIElement); Dock icon and soft menu-bar icon are documented known limitations for plan 05 UAT (D-24.1-08)
- [Phase 24.1]: autostartCommand (neutral, no quotes) lives in platform-agnostic facade; only autostart_windows.go may add HKCU Run quoting (D-24.1-05)
- [Phase 24.1]: 24.1-04: checkpoint:decision (gate blocking) resuelto como `push-develop` por el usuario; SHA inicial anotado b55fdee7f4def18af766893d7c802575ac1a8ad6 antes de cualquier operacion.
- [Phase 24.1]: 24.1-04: `develop` creada desde HEAD local y publicada en origin (git push -u origin develop, sin --force, sin git reset); desde develop creadas y publicadas feature/tray-linux, feature/tray-macos, feature/ports-ci. No reescritura de historia ni force-push.
- [Phase 24.1]: Android sigue diferido a post-beta: frase de decision intacta en 24.1-ANDROID-GATE.md y seed creado para 24.2/24.3 sin implementar codigo movil (D-24.1-02, D-24.1-10)
- [Phase 24.1]: Topologia de branches documentada: main + develop + feature/*, PRs a develop, tags beta* desde main, develop desde head local sin reset ni force-push, sin branch protection (HTTP 403) (D-24.1-03, D-24.1-09)
- [Phase 24.1]: UAT deja todos los escenarios en [pending], sin veredicto anticipado; el veredicto lo registra una persona sobre el exe reconstruido (D-24.1-01, D-24.1-05, D-24.1-08)
- [Phase 24.2]: D-02: transient APPLYING_QUALIFIER='en aplicaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n' appended ' ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â· ' when isApplyingAck (canonicalState==='applied' AND real ack applied_at/appliedAt|appliedAck===true|applying===true|applied===true); not canonical; separate constant; not second map; DELIVERY_QUALIFIER 'enviado' kept; plain applied unchanged
- [Phase 24.2]: D-01: approved reserved member status remote_project_members.status; removed approved change-state from CHANGE_STATE_LABELS (5 canonical draft/parked/applied/rejected/expired), canonicalState, getParkingSourceBadge, getParkingStateLabel, history filter; backend never persists approved; approved logical phase inside apply not observable; no DB migration
- [Phase 24.2]: D-04/D-05 24.2-03: hosted /api/sync/push membership gate; minimal if hosted require scoped rw token OR project_members rw OR remote_project_members approved; fail closed 403; no Bearer mandate; no self-heal; no new credential; no schema; parked not applied; canonical unchanged INV-01/04; approved member status name unchanged; B+C + memberFor + ReadTokenAuth + push-to-server unchanged; real-mux IDOR repro + matrix; no migration
- [Phase 24.2]: D-03: virtual transfer_ownership crown row (ChangeID=-1, Type=transfer_ownership, Status=offered, Source=pending, IsMine=false, DefaultAction=accept, owner+rw collaborator) offers only accept; reject removed from crownChange.AllowedActions (internal/db/sqlite.go); frontend executeAction transfer_ownership reject branch deleted (no change_id=-1 POST /api/sync/decide, no 404); accept -> projectsApi.transferOwnership -> POST /api/projects/transfer-ownership gateMW; no endpoint; no migration; no new state; no data-action; VIRTUAL_CROWN_CHANGE_ID=-1 + corona + NON_EXECUTABLE_ACTIONS cancel + ProjectCapabilities + sentenciador unchanged; regular-change reject on real change_id untouched; approved reserved member status remote_project_members.status; not a change-state; no approved change-state; INV-11/12/13/18
- [Phase 24.2]: D-07: order-dependent TestCleanStateOfflineJoinCanPushToCustodian hang fixed at root cause; Server.stop calls s.network.tailcat.Stop() (nil-safe) before database.Close; stopOnce; bootReadinessServer/newTestServerWithWiring/bootHostedTransportRig t.Cleanup srv.Stop; tunnelLogFile once; inboxWorker/retryServerPending/discovery/tailcat stopped; no t.Skip; no timeout bump; no t.Parallel; no double database.Close; no schema; approved member untouched
- [Phase 24.2]: D-08 frozen settings gate data-action=20 and input=6 from shipped control; no surface added; npm test 483 green
- [Phase 24.2]: D-06 full green unmet: go test ./... pre-existing reds and Playwright webServer access error; no skip, no timeout bump; three-node Go gate green
- [Phase 24.3]: 24.3-01: gates go vet + go test -race ejecutables en scripts/gates-baseline.ps1; PRAGMAs WAL+busy_timeout=5000 con test sobre db.New; helper sparse testutil.CreateSparseFile (SetFileInformationByHandle/ftruncate) con gate ESPEJOSYNC_WEBDAV_E2E_MB; sin superficie nueva, sin DSN/migrations, sin dependencias
- [Phase 24.4]: Verified-token registration + push converge on project_members + remote_project_members.approved keyed projectID + normalized DID; parked, no applied; member_did==callerDID normalized EqualFold; project_invite member-self-heal intact; hosted-non-member preserved; no schema/route/surface.
- [Phase 24.5]: 24.5-02: resolveRowStatus returns honest {status,cause}; active:false requires ack/2xx or sync_*_received; sync_*_started after sync_*_failed => reintentando; sync_*_failed without later started => fallido; short cause from details.
- [Phase 24.5]: 24.5-02: boot seeds rpIDs from /api/remote-projects; polls push/status + pull/status with ?id=; active:false retained; sync activity /api/activity?type=sync once per rpID; network errors keep last state.
- [Phase 24.5]: 24.5-02: per-row Reintentar reuses pullRemoteChanges/pushRemoteChanges by transferStore phase; pull force=1; push confirmation preserved; retry disabled with visible reason unless fallido + known phase; dismiss only hides UI.
- [Phase 24.5]: 24.5-02: dismissed is in-memory UI-only; failed persists until retry/dismiss; no ClearTransfer, no db/activity/change-state mutation, no api from dismiss; no dist/backend/package changes.
- [Phase 24.7]: D-24.7-01 (OpciÃƒÂ³n A): mostrar siempre el nombre de la persona; si no se encuentra, 'Colaborador' en vez del DID crudo; author_display_name resuelto en backend y preferido en frontend
- [Phase 24.7]: D-24.7-02 (OpciÃƒÂ³n A): avisar siempre al propietario cuando un colaborador se registra por primera vez en su proyecto (kind `member_added` en parking/alertas); se genera en primer push con token (`sync.go`) y en canje de token (`network_readiness.go`), idempotente por miembro+proyecto; se renderiza en espaÃƒÂ±ol en alertas y parking; PRODUCT.md e INVARIANTS.md actualizadas.
- [Phase 24.7]: Opcion A con estudio de Opcion B (D-24.7-03): token ligado al DID del destinatario (aud), sin corte limpio de tokens bearer legacy; cuando no hay holder ni destinatario identificado no se rechaza por audiencia (compatibilidad equipos anteriores)
- [Phase 24.7]: Vinculacion estricta solo cuando holder y aud son conocidos; tokens legacy HMAC-only confinados a entrada local (ValidateJoinToken), nunca aceptados por el camino central de grant (ValidateJoinTokenGrant)
- [Phase 24.7]: D-24.7-04 (OpciÃƒÂ³n A): pedir contacto primero cuando un titular no conocido use un cÃƒÂ³digo de invitaciÃƒÂ³n; se dispara contact_request y fail-closed hasta que el propietario apruebe o rechace.
- [Phase 24.7]: D-24.7-05: guardar 'approved' como estado real de cambio en parking.state (OpciÃƒÂ³n A), fase intermedia entre parked y applied; persistido por handleDecide antes de applied
- [Phase 24.7]: D-24.7-06 OpciÃƒÂ³n B: grant de invitaciÃƒÂ³n de proyecto completo; folder_path no restringe lectura (solo se registra en el primer push); access se comprueba en push
- [Phase 24.7]: D-24.7-07 OpciÃƒÂ³n A: verificar que quien accede a un proyecto remoto alojado pertenece a ese proyecto antes de permitir push/manifest/file; gate memberFor aÃƒÂ±adido en rutas hosted (sync.go: handlePull, handleManifestGet, handleFile), 403 fail-closed. IDOR F-03 confirmado por prueba E2E por HTTP real.
- [Phase 24.7]: auth.go sin cambios funcionales para 24.7-07: Basic Auth ya vincula el usuario local (GetUserID) que consume el gate; la comprobaciÃƒÂ³n de membresÃƒÂ­a vive en los handlers de sync donde se conoce project_id (consistente con push hosted, fase 24.2 D-04/D-05).
- [Phase 24.7]: D-24.7-08: OpciÃƒÂ³n B Ã¢â‚¬â€ retirar reject de la fila virtual transfer_ownership (ChangeID -1); accept sigue funcionando vÃƒÂ­a /api/projects/transfer-ownership; no se conecta ruta real de cesiÃƒÂ³n (fase futura, Phase 29). Regla nueva INV-13: no botÃƒÂ³n muerto.
- [Phase 24.7]: D-24.7-09 OpciÃƒÂ³n A: una sola forma de conectar (Tailcat primero, LAN como alternativa); un ÃƒÂºnico Dial(node) sin selector de modos; WebRTC retirado como modo expuesto; INV-14 actualizada.
- [Phase 24.7]: OpciÃƒÂ³n A (D-24.7-10): retirar /api/sync/review, SetPendingChangeApplied y RevertExpiredLoop; /api/sync/decide es el punto de decisiÃƒÂ³n ÃƒÂºnico y final (sin auto-revert).
- [Phase 24.7]: D-24.7-11: una sola lista de permisos (can_* fuente de verdad); allowed_actions se deriva por fila y no se elimina de golpe para no romper clientes en uso
- [Phase 24.7]: D-24.7-12 (OpciÃƒÂ³n C): solo registrar el motivo del rechazo, sin crear cambio nuevo observable; el colaborador vuelve a plantear el cambio.
- [Phase 24.7]: D-24.7-13 (OpciÃƒÂ³n A): toasts honestos con ack real (INV-12) Ã¢â‚¬â€ decideIncoming y downloadIncoming esperan confirmaciÃƒÂ³n real de aplicaciÃƒÂ³n/descarga en el ÃƒÂ¡rbol canÃƒÂ³nico antes del toast de ÃƒÂ©xito, no al mero 2xx; cierra U-04.
- [Phase 24.7]: D-24.7-13 OpciÃƒÂ³n A: esperar ack real del ÃƒÂ¡rbol canÃƒÂ³nico antes del toast de ÃƒÂ©xito de downloadIncoming (cumple INV-12, cierra U-04)
- [Phase 24.7]: Handler usa pathguard.ResolvePath(rp.LocalPath, change.Path) y os.Stat; 404 si el archivo no estÃƒÂ¡ disponible (nunca falso positivo de descarga)
- [Phase 24.7-bugs-seed-24]: D-24.7-13 OpciÃƒÂ³n A: esperar ack real del ÃƒÂ¡rbol canÃƒÂ³nico antes del toast de ÃƒÂ©xito (cumple INV-12, cierra U-04)
- [Phase 24.9]: Inbox/parking slice extracted to inbox-parking.js with a call-time dependency bag; app.js keeps only coordination wrappers, window.* re-exposure and unchanged startup order; cancelParkingEntry fused into the single transfer-actions implementation.
- [Phase 24.9]: dialTailcat evicts timed-out cached client and retries once fresh before errTunnelExhausted; single Dial preserved
- [Phase 24.9-app-js-transferencias-tailcat]: createProject reconciles via GET /api/projects after local timeout instead of Error de conexiÃƒÂ³n; confirmation only after server match (id or normalized name+storage_path); honest EstÃƒÂ¡ tardandoÃ¢â‚¬Â¦ / Proyecto creado; ha tardado mÃƒÂ¡s de lo esperado / Error de conexiÃƒÂ³n; no new endpoint (INV-18)
- [Phase 24.9]: transferStore map key stays String(rpId) for legacy compatibility; compound key id|source|direction|session_id used only when detailed fields are available
- [Phase 24.9]: ReportTransferDetailed stores real verified byte events only; real_ack requires canonical-tree ack (no fabricated progress/success)
- [Phase 24.9]: No new endpoint or route (D-24.9-18); existing push/pull status routes emit the extended transfer-state fields
- [Phase 24.9]: dialTailcat evicts timed-out cached client and retries once fresh before errTunnelExhausted (confirmed root cause D-24.9-03)
- [Phase 24.9]: assumption_delta_decision: noun=transport, decision=no-change Ã¢â‚¬â€ single Dial with Tailcat tunnel fallback remains the only route
- [Phase 24.9]: Retargeted TestCustodianIdentitySingleDialer + selfheal timeout test to attempts == 2 (evict + fresh retry), superseding D-23.18-16-02 single-attempt reading
- [Phase 24.9]: No new package/selector/hardcoded port/force-Tailcat-always; tailcatDialPort/probeDirect/ServedTCPPorts/forwardTailcatConn/DERP byte-unchanged
- [Phase 24.9]: Removed only showCreateUserModal: full scan proved zero call sites; graphify node web_static_app_showcreateusermodal degree 2, zero incoming calls; kept createUser/deleteUser/renderMyUsers/renderAllUsers (referenced via DOM_ACTIONS act_77 + loadUsers chain) per plan key_links
- [Phase 24.9]: Kept my-users-grid/all-users-grid/server-config-placeholder/diag-elevated/diag-discovery: null-checked DOM-id refs with no matching HTML element, not removable blocks
- [Phase 24.9]: Removed showCreateUserModal window.* re-exposures with the symbol to avoid load-time ReferenceError; dist regenerated via npm run build (never hand-edited); graphify-out gitignored, not committed
- [Phase 24.9-app-js-transferencias-tailcat]: ReportTransferDetailed wired at real byte boundaries across the matrix (remote-projects push/pull, bridge push/force-push, upload chunk/complete, sync push/pull/file, push-to-server/inbox, incoming/download); real bytes only, no new endpoints (D-24.9-18); real_ack=false at push/pull/upload stage, real_ack=true only at incoming/download tree confirmation
- [Phase 24.9]: No new endpoint or route (D-24.9-18): cancellation reuses existing /api/parking/cancel and local AbortController; /api/remote-projects/push/cancel confirmed absent and never invented.
- [Phase 24.9]: Tray Salir always confirms via Windows MessageBox; message states honestly that the server and any in-course transfer will be stopped (tray cannot observe browser transferStore).
- [Phase 24.9]: beforeunload/pagehide abort in-flight requests and set returnValue; controlled close (closeApp / doRelocate) uses requestAppClose with ConfirmationModal + real interruption, no toast on user cancel.
- [Phase 24.9]: doRelocate keeps its relocation warning (no double prompt when idle) but never skips the close-guard before POST /api/app/close.
- [Phase 24.9-app-js-transferencias-tailcat]: CR-01: replaced int64(count) sent/total with pullBytes summed from ComputeDelta(localTree, prePullOutgoing) over upload/move op sizes; report only when pullBytes > 0
- [Phase 24.9-app-js-transferencias-tailcat]: Capture rp.OutgoingManifest before PullChanges because PullChanges overwrites it with the post-pull local tree; otherwise the delta vs baseline would be empty and report 0 bytes
- [Phase 24.9-app-js-transferencias-tailcat]: real_ack=false, transport='http', phase=direction='pull', source='remote_projects' Ã¢â‚¬â€ matches sync.go handlePull and the existing push-side contract
- [Phase 24.9]: CR-02: handlePushToServer reports 0 bytes (not len(req.Changes)) to ReportTransferDetailed for push-to-server; no new endpoints/queues/transports (INV-18); regression tests added
- [Phase 24.9]: WR-01 gap closure (24.9-11): handleFile wraps ResponseWriter with countingResponseWriter and reports cw.written (bytes actually streamed) after http.ServeContent completes, instead of pre-declaring info.Size(); no over-report on client abort. Regression tests added. Commit 89740aa.
- [Phase 24.9-app-js-transferencias-tailcat]: Wired ClearTransferByKey into the transfer cleanup path via clearTransferKeyed alongside legacy ClearTransfer (push/pull/purge/orphan/accept-pull-tail) to resolve WR-03.
- [Phase 24.9-app-js-transferencias-tailcat]: Status endpoints fall back to a compound-key scan (<rpID>|source|direction|session_id) when the legacy rpID key is missing, keeping pull/status phase gating, to resolve WR-04.
- [Phase 24.9-app-js-transferencias-tailcat]: WR-05 Ã¢â‚¬â€ reconcileCreatedProject sets serverReachable=true as soon as any HTTP response is received (api() rejection carrying a numeric .status => server answered, even non-2xx). Server answered with error => 'No se pudo confirmar; revisa si se creÃƒÂ³'; only a true network failure => 'Error de conexiÃƒÂ³n'. In-flight guard, button restore, and slow-scan reconciliation preserved. Commits d5656ac (fix) + 05ab14a (test).
- [Phase 24.9-app-js-transferencias-tailcat]: WR-02/IN-01 gap closure: transferStore.state entries now store rpId in startPolling; cancelTransfer looks up via row.id (full compound store key) instead of row.rpId; interruptTransfers resolves the parking id from the stored entry's rpId. Compound keys are latent (no call site produces them yet) so the fix is additive with no current breakage.
- [Phase 24.11]: 24.11-01: server dashboard completed in server-dashboard.js (loadServerDashboard/loadServerDataFolder/renderConnectionBlocks/State verbatim behind serverDashboardDeps with WR-01 live getters + WR-03 fail-fast); app.js 10765->10334 lines, 352->351 functions; operator gate composed inside loader unchanged (T-24.11-01)
- [Phase 24.11]: 24.11-02: mode state (serverMode/serverModeKnown) keeps single home in app.js; module writes via live setters in serverConnectionsDeps() so dashboard/tabs readers see flips (WR-01 flip test)
- [Phase 24.11]: 24.11-02: parseServerShareLink has no app.js wrapper (sole caller moved, INV-18); SERVER_SHARE_PREFIX/encode/decode single-homed in server-connections.js and imported back, dist exports unchanged
- [Phase 24.11]: 24.11-03: share/send flows in server-share.js; pollForServerAcceptAndSync + sendToServerFromProjectTab live only in module (no wrapper, INV-18); state crosses via live getters/setters, timers optional bag seams with real globals in prod
- [Phase 24.12]: 24.12-01: pushResponseIndicatesCompletion importado de vuelta sin alias; collectLocalChanges module-local tras deps con WR-03, sin wrapper; loadBackupList DEFERRED-DECISION en app.js
- [Phase 24.12]: 24.12-02: refreshInboxBadge(deps) importado de vuelta sin alias; tabsDeps() usa adaptador zero-arg refreshInboxBadge: () => refreshInboxBadge({ api }) porque app-tabs.js:130 invoca deps.refreshInboxBadge() sin argumentos ni catch; app-tabs.js intacto
- [Phase 24.12]: 24.12-02: call sites internos llaman a la copia local refreshInboxBadge(deps) con .catch(() => {}); entrada fuera de inboxParkingDeps() y sin wrapper en app.js (grep web/static: ÃƒÂºnicos llamantes los tres cableados)
- [Phase 24.12]: 24.12-02: WR-01 tolerante en renderPendingSharesInConexiones/renderPendingProjectShares (getters vivos + fallback dataset/[]); sin guarda dura nueva en renderizadores existentes
- [Phase 24.13]: 24.13-01: getAuthHeader app.js wrapper DELETED Ã¢â‚¬â€ reversal of D-24.10-04c with zero production callers re-verified at execution HEAD; module export and its fresh-{} contract test retained as single home
- [Phase 24.13]: 24.13-01: duplicate window.lock assignment DELETED Ã¢â‚¬â€ main exposure block retained verbatim, behavior-identical
- [Phase 24.13]: 24.13-01: lock() / init boot gate / updateProfile y auth-session.js intactos byte a byte (D-24.10-04a/b/d)
- [Phase 24.14]: 24.14-01: app-shell budget ratchet created at Q7 baseline and lowered row-by-row in-commit (api-local 1->0 task 1, escapeHtml 6->1 task 2, lines/functions 10414/346->10364/344 task 3); raising any budget is red
- [Phase 24.14]: 24.14-01: escapeHtml single complete variant in lib/escape.js; JS-string-in-attribute patches retargeted to &#39; entity (HTML parser decodes &#39; to ' before JS), attribute-only quote patches removed as redundant
- [Phase 24.14]: 24.14-01: apiRaw in core/api.ts with verbatim former local api semantics (raw Response, 401 redirect+throw, timeout<=0 disables, external signal chained); app.js 119 await sites mechanically renamed, parsed apiFetch untouched
- [Phase 24.14]: files is the first complete vertical domain migrated without wrapper, validating delegateActions (checkbox-once, ev.target intact, idempotent start) before P3-P6 replication
- [Phase 24.14]: currentProject joins filesCurrentPath in app-state.js as a live binding + setter, so moved bodies and shell tab-loading share one state home with no deps bag and no import of app.js
- [Phase 24.14]: manual-transfer store/panel stay in the shell until P5; files.js crosses via the espejo:manual-transfer CustomEvent instead of importing app.js or moving P5 code early
- [Phase 24.14]: tab state stays owned by app-tabs.js; the same-bundle app-tabs <-> projects-dashboard cycle is function-declaration-only and verified by build+tests
- [Phase 24.14]: shared residents lowered to app-state.js (currentUser, serverMode/serverModeKnown, dashboard/contacts/connections caches + setters); shell writes go through setters, never a rebuilt deps bag
- [Phase 24.14]: changes/crown cross bundles only via document CustomEvents (espejo:open-changes/crown-transfer); receiver in changes.js this plan, closeChangesModal stays shell-resident until P6
- [Phase 24.14]: Contacts/users bodies live in new features/users/users-contacts.js (not contacts.js, the separate store bundle); shell callees cross via espejo:* CustomEvent bridges that die in P6
- [Phase 24.14]: authDeps dead: auth-session.js imports app-state live bindings and owns lock() verbatim (bare location.href to keep windowFeatures ratchet at 7); logout() delegates with observables intact
- [Phase 24.14]: Pure contact format helpers single home in ui/render-helpers.js; network poller handles single-owned in network-polling.js with verbatim intervals
- [Phase 24.14]: 24.14-05: transfer panel lives in transfer-panel-actions.js (initTransferActions registers act_109/136/137 + backup rows; subscriptions/manual bridge top-level verbatim); transfer-actions.js and the scoped inbox chain are bag-free; close guard in close-guard.js with idempotent installCloseGuard(), window.closeApp deleted
- [Phase 24.14]: 24.14-05: 17 verified-dead window.* exposures deleted from app.js (zero web/e2e callers); app.js 3856 lines / 128 functions / 52 windowApp; residual otros 14 handed to 24.14-06
- [Phase 24.14]: 24.14-06: cross-bundle bridges are document espejo:* CustomEvents only (names duplicated per bundle, never core bus): changes refresh-surfaces after ack+toast, open/crown/close/destroy consolidated, conflict keep-both/overwrite receivers at evaluation; LEGACY_INIT_KEY and window.on* deleted
- [Phase 24.14]: 24.14-06: five *_Deps bags dead (inboxParking/serverConnections/serverDashboard/serverShare/modals); consumers import owners directly, _revokeTarget state in members-trash.js, server-share on data-action with 0 on*=
- [Phase 24.14]: 24.14-06: only windowApp survivors are the toast pair (window.showToast + window.__espejoToastRenderer) handed to 24.14-07 espejo:toast; residual otros 4 to P07 (waitForBackendReady/updateSubsystemStatus to backend-ready.js, dispatchDomEvent/setupNavigation to core/dom-helpers.js) plus 1 dead on*= in projects-dashboard.js:627; E2E smoke unrun in sandbox (WINDOWS #84 open)
- [Phase 24.14]: 24.14-07: app.js pure bootstrap closed - 448 lines / 0 fns / window+on* zero; setupNavigation deleted (literal no-op); closeChangesModal in features/shell/changes-close.js (not changes.js, separate entry); DOM_ACTIONS registry in features/shell/dom-actions.js; dispatchDomEvent in core/dom-helpers.js; residual otros = 0
- [Phase 24.15]: 24.15-01: periodic reseed every 20 ticks on the single store timer; idle ids probed without startPolling; dismissed/cleared never resurrect; seed arms timer even with zero projects
- [Phase 24.15]: 24.15-02: background pull failures (autoSyncSweep/autoSyncOne/pullBridgeMirrors) write durable sync_pull_failed via eventPrincipal in client_mirror.go; cause lives in activity_log, not transfer.go payload
- [Phase 24.15]: 24.15-03 (D-24.15-03): fallido row shows name + honest cause + exactly one primary action (enabled Reintentar with known direction, Ocultar aviso without); Eliminar completado-only, terminal Interrumpir/reasons and retry+dismiss coexistence pruned as named INV-18 deletion; orphan cancel-reason span pruned on terminal transition
- [Phase 24.16]: 24.16-01: data root leaves the package via pure-core platformDefaultRoot + pre-DB boot resolution; CFBundleIdentifier fixed io.github.mustangxpress7.espejosync; manifest skip-set in both python blocks + len==5 guard (T-24.16-01)
- [Phase 24.16]: 24.16-02: cask espejosync escrito en el clon hermano del tap con sha256 placeholder de ceros (beta-0.2.3 no publicada); bump/commit/push en el tap pendientes del run del tag del owner Ã¢â‚¬â€ nada inventado, nada pusheado
- [Phase 24.16]: [Phase 24.16-03]: packaged-install gate in Apply after confirmed/URL guards and before dataRootFn; packagedInstall seam fed by os.Executable()+$APPIMAGE, brew guidance for .app/Caskroom and AppImage-download guidance surfaced via existing tray showAbout (zero new surface, INV-18/D-24.16-06)
- [Phase 24.16]: [Phase 24.16-03]: single bundle-scan home inAppBundleMacOS shared by Wave 1 platformDefaultRoot and packagedGuidance; Caskroom/espejosync marker independent of the .app marker; AppImage signal is the $APPIMAGE env, never the ephemeral mount path
- [Phase 24.16]: 24.16-04: autostartExecutable seam returns $APPIMAGE when set (never the ephemeral /tmp/.mount mount); autostart units written from an AppImage point at the real .AppImage file and survive logout/login; old dead-mount units repair by toggling autostart off/on (no migration)
- [Phase 24.16]: 24.16-04: build-linux .AppImage (amd64) built by appimagetool 1.9.1 pinned by literal sha256 ed4ce84f...384eb0 verified before execution (moving 'continuous' tag rejected); arm64 AppImage deferred to Slice 5 despite the aarch64 asset existing in 1.9.1; host GTK3/AppIndicator v1 + FUSE fallback declared honestly in release notes (INV-12), tar.gz degraded to advanced/server on Linux too (D-24.16-07)
- [Phase ?]: 24.21: OpciÃ³n A confirmada - no migraciÃ³n de datos de reglas de proyecto a global; DROP TABLE directo; usuarios reconfiguran en settings-general (INV-18)
- [Phase 25]: 25-02 soft-approved: portrait-first shell accepted; server-mode toast-silence vertical reach deferred (non-blocking)
- [Phase 25.1]: 25.1-01 D-02/D-03: #mobile-user-trigger relocated inside header.topbar as in-flow avatar trigger (fusion with .topbar-user rejected; IDs/act_0/menu behavior untouched)
- [Phase 25.1]: 25.1-01: sr-only compact labels via clip-path inset(50%) in base, restored position:static + clip-path:none in the existing 769px block; plan-canonical selectors .brand-label/.tab-action-label/.tab-action-icon/.net-status-text
- [Phase 25.1]: 25.1-01: e2e playwright webServer switched dead -storage/-db flags to -data-root ./data-e2e (ResolveDataRoot wins); harness isolation restored, gate login works

## Next Step

Plan 24-01 completado: el tracer de la bandeja estÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡ demostrado (icono Win32 sin cgo, menÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âº de cuatro entradas, `beta 0.1.0` en tooltip/Acerca de//api/version, guard de instancia ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºnica y snapshot normal/alerta con sondeo de 5 s). Siguiente: ejecutar el plan 24-02 (autostart HKCU sin elevaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n, toggle en la pestaÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â±a Red e indicador en el menÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âº del tray bajo `gateMW`). La UAT manual de bandeja/explorer/doble arranque sigue pendiente en `24-VALIDATION.md`; los hallazgos fuera de alcance estÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡n en `deferred-items.md`.

## Session Continuity

Last session: 2026-12-25T11:42:54.716Z
Stopped at: Phase 25.3 UI-SPEC approved
Resume file: .planning/phases/25.3-formularios-y-controles/25.3-UI-SPEC.md

## Performance Metrics

| Plan | Duration | Tasks | Files |
|------|----------|-------|-------|
| Phase 23.14 P01 | 10 | 3 tasks | 2 files |
| Phase 23.14 P02 | ~20 | 3 tasks | 7 files |
| Phase 23.14 P04 | ~3 | 3 tasks | 2 files |
| Phase 23.14 P04 | 3min | 3 tasks | 2 files |
| Phase 23.17 P01 | 9min | 4 tasks | 8 files |
| Phase 23.17 P02 | 4min | 3 tasks | 4 files |
| Phase 23.17 P03 | 6min | 3 tasks | 4 files |
| Phase 23.17 P04 | 3min | 4 tasks | 6 files |
| Phase 23.17 P05 | ~25min | 4 tasks | 7 files |
| Phase 23.15 P01 | 35min | 4 tasks | 12 files |
| Phase 23.15 P02 | 8min | 2 tasks | 10 files |
| Phase 23.15 P03 | 10min | 3 tasks | 7 files |
| Phase 23.15 P04 | 14min | 2 tasks | 10 files |
| Phase 23.15 P05 | 22min | 2 tasks | 11 files |
| Phase 23.17.1 P01 | 26min | 3 tasks | 14 files |
| Phase 23.17.1 P02 | 11min | 2 tasks | 4 files |
| Phase 23.17.1 P03 | 10min | 2 tasks | 5 files |
| Phase 23.17.1 P04 | ~20min | 3 tasks | 7 files |
| Phase 23.17.1 P05 | 10min | 3 tasks | 6 files |
| Phase 23.17.1 P06 | 16min | 3 tasks | 8 files |
| Phase 23.17.1 P07 | 21min | 3 tasks | 6 files |
| Phase 23.17.1 P08 | 18min | 3 tasks | 8 files |
| Phase 23.17.1 P09 | 3min | 2 tasks | 2 files |
| Phase 23.17.1 P10 | 19min | 3 tasks | 5 files |
| Phase 23.17.1 P11 | 5min | 2 tasks | 10 files |
| Phase 23.17.1 P12 | 12min | 2 tasks | 6 files |
| Phase 23.17.2 P01 | 3min | 2 tasks | 4 files |
| Phase 23.17.2 P02 | 5min | 2 tasks | 5 files |
| Phase 23.17.2 P03 | 5min | 2 tasks | 6 files |
| Phase 23.17.2 P04 | 3min | 2 tasks | 2 files |
| Phase 23.17.2 P05 | 3min | 2 tasks | 4 files |
| Phase 23.17.2 P06 | 3min | 2 tasks | 6 files |
| Phase 23.17.2 P07 | 9min | 2 tasks | 3 files |
| Phase 23.17.2 P08 | 3min | 2 tasks | 1 file |
| Phase 23.18 P01 | 31min | 3 tasks | 8 files |
| Phase 23.18 P02 | 12min | 2 tasks | 3 files |
| Phase 23.18 P03 | 12min | 3 tasks | 9 files |
| Phase 23.18 P04 | 23min | 2 tasks | 6 files |
| Phase 23.18 P05 | 10min | 2 tasks | 3 files |
| Phase 23.18 P06 | 21min | 3 tasks | 4 files |
| Phase 23.18 P07 | 12min | 2 tasks | 2 files |
| Phase 23.18 P08 | 9min | 2 tasks | 4 files |
| Phase 23.18 P09 | 30 min | 3 tasks | 10 files |
| Phase 23.18 P10 | 7 min | 2 tasks | 2 files |
| Phase 23.18 P11 | 8 min | 2 tasks | 3 files |
| Phase 23.18 P12 | 7 min | 2 tasks | 2 files |
| Phase 23.18 P13 | 8 min | 2 tasks | 7 files |
| Phase 23.18 P14 | 30 min | 2 tasks | 8 files |
| Phase 23.18 P15 | 12min | 2 tasks | 7 files |
| Phase 23.18 P16 | 12min | 2 tasks | 2 files |
| Phase 23.19 P05 | 14min | 3 tasks | 10 files |
| Phase 23.19 P03 | 17 | 3 tasks | 8 files |
| Phase 23.19 P04 | 17min | 3 tasks | 10 files |
| Phase 23.19 P06 | 5min | 2 tasks | 7 files |
| Phase 23.19 P07 | 5min | 3 tasks | 9 files |
| Phase 23.19 P08 | 8min | 3 tasks | 10 files |
| Phase 23.19 P09 | 9min | 3 tasks | 8 files |
| Phase 23.20 P01 | 14min | 2 tasks | 2 files |
| Phase 23.20 P2 | 13min | 2 tasks | 1 files |
| Phase 23.20 P03 | 11min | 3 tasks | 6 files |
| Phase 24 P01 | 19min | 2 tasks | 11 files |
| Phase 24 P02 | 18min | 2 tasks | 10 files |
| Phase 24 P03 | 20min | 2 tasks | 6 files |
| Phase 24 P06 | 3min | 2 tasks | 5 files |
| Phase 24 P04 | 45 | 4 tasks | 5 files |
| Phase 24 P05 | 15 | 2 tasks | 2 files |
| Phase 24.1 P01 | 0 | 2 tasks | 6 files |
| Phase 24.1 P02 | 15 | 2 tasks | 3 files |
| Phase 24.1 P02 | 15 | 2 tasks | 3 files |
| Phase 24.1 P03 | 25 | 3 tasks | 12 files |
| Phase 24.1 P04 | ~15min | 2 tasks | 0 files (git branch ops only) |
| Phase 24.1 P05 | 3min | 3 tasks | 4 files |
| Phase 24.2 P01 | 18min | 3 tasks | 5 files |
| Phase 24.2 P03 | ~29min | 3 tasks | 5 files |
| Phase 24.2 P02 | 21min | 2 tasks | 4 files |
| Phase 24.2 P24.2-04 | ~35min | 3 tasks | 4 files |
| Phase 24.2 P05 | 25min | 3 tasks | 3 files |
| Phase 24.3 P01 | 36 min | 3 tasks | 6 files |
| Phase 24.3 P04 | 30m | 3 tasks | 4 files |
| Phase 24.5 P02 | ~35min | 3 tasks | 4 files |
| Phase 24.7 P01 | 6min | 2 tasks | 7 files |
| Phase 24.7 P02 | ~55min | 3 tasks | 11 files |
| Phase 24.7 P03 | 32 | 3 tasks | 6 files |
| Phase 24.7 P04 | 30 | 3 tasks | 4 files |
| Phase 24.7 P05 | 11min | 3 tasks | 8 files |
| Phase 24.7 P06 | 17min | 3 tasks | 3 files |
| Phase 24.7 P07 | 15 | 2 tasks | 2 files |
| Phase 24.7 P08 | 7min 44s | 3 tasks | 2 files |
| Phase 24.7 P09 | 25 | 3 tasks | 5 files |
| Phase 24.7 P10 | 45 | 3 tasks | 6 files |
| Phase 24.7 P11 | 11min | 3 tasks | 4 files |
| Phase 24.7 P12 | 13 | 3 tasks | 10 files |
| Phase 24.7 P13 | 11min | 2 tasks | 2 files |
| Phase 24.7 P14 | 180 | 2 tasks | 4 files |
| Phase 24.7-bugs-seed-24 P15 | 4min | 1 tasks | 1 files |
| Phase 24.9 P01 | 12min | 2 tasks | 7 files |
| Phase 24.9 P02 | 12min | 2 tasks | 2 files |
| Phase 24.9-app-js-transferencias-tailcat P07 | ~30min | 2 tasks | 8 files |
| Phase 24.9 P24.9-03 | 5min | 2 tasks | 6 files |
| Phase 24.9 P04 | ~17.5min | 2 tasks | 4 files |
| Phase 24.9 P08 | 25min | 2 tasks | 3 files |
| Phase 24.9-app-js-transferencias-tailcat P05 | ~15min | 2 tasks | 7 files |
| Phase 24.9 P06 | 16 | 2 tasks | 10 files |
| Phase 24.9-app-js-transferencias-tailcat P09 | ~6min | 2 tasks | 2 files |
| Phase 24.9 P10 | 45 | 2 tasks | 2 files |
| Phase 24.9-app-js-transferencias-tailcat P11 | ~15min | 2 tasks | 2 files |
| Phase 24.9-app-js-transferencias-tailcat P14 | 4min | 2 tasks | 4 files |
| Phase 24.9-app-js-transferencias-tailcat P12 | 6min | 2 tasks | 5 files |
| Phase 24.11 P01 | 40min | 2 tasks | 8 files |
| Phase 24.11 P02 | 15min | 2 tasks | 5 files |
| Phase 24.11 P03 | 25min | 2 tasks | 7 files |
| Phase 24.12 P01 | 20min | 3 tasks | 6 files |
| Phase 24.12 P02 | 6min | 3 tasks | 5 files |
| Phase 24.13 P01 | 8min | 3 tasks | 4 files |
| Phase 24.14 P01 | 20min | 3 tasks | 20 files |
| Phase 24.14 P02 | 20m | 3 tasks | 13 files |
| Phase 24.14 P03 | 64m | 3 tasks | 29 files |
| Phase 24.14 P04 | 45m | 3 tasks | 22 files |
| Phase 24.14 P05 | 50m | 3 tasks | 18 files |
| Phase 24.14 P06 | 42m | 3 tasks | 36 files |
| Phase 24.14 P07 | 2 sessions | 3 tasks | 20 files |
| Phase 24.15 P01 | 12min | 3 tasks | 4 files |
| Phase 24.15 P02 | 17min | 2 tasks | 3 files |
| Phase 24.15 P03 | 26min | 3 tasks | 5 files |
| Phase 24.16 P01 | 11min | 4 tasks | 9 files |
| Phase 24.16 P02 | 4min | 3 tasks | 1 files |
| Phase 24.16 P03 | 10 min | 2 tasks | 4 files |
| Phase 24.16 P04 | 10min | 3 tasks | 3 files |
| Phase 24.21 P24.21 | 54 | 12 tasks | 20 files |
| Phase 25 P01 | 15min | 2 tasks | 3 files |
| Phase 25.1 P01 | 55min | 3 tasks | 7 files |
| Phase 25.2 P01 | 10min | 2 tasks | 2 files |
| Phase 25.2 P02 | 13min | 3 tasks | 2 files |

### Quick Tasks Completed

| # | Description | Date | Commit | Directory |
|---|-------------|------|--------|-----------|
| 261205-fjc | Preparar superficie pÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºblica de docs (OpciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n A): SECURITY/CONTRIBUTING, README/CHANGELOG pÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Âºblico, docs internas a docs/internal | 2026-12-05 | 4783c33 | [261205-fjc-preparar-superficie-p-blica-de-docs-opci](./quick/261205-fjc-preparar-superficie-p-blica-de-docs-opci/) |
| 261205-frk | Reubicar docs internos de raÃƒÆ’Ã‚Â­z a docs/internal, marcar CLAUDE.md como interno y alinear cabecera de STATE interno (OpciÃƒÆ’Ã‚Â³n A) | 2026-12-05 | 28ce684 | [261205-frk-reubicar-docs-internos-de-ra-z-a-docs-in](./quick/261205-frk-reubicar-docs-internos-de-ra-z-a-docs-in/) |
| 261215-qt5 | fix critical trio: 301 POST-to-GET false success in network/contacts, public remote-project revoke auth+gid fencing, custodian token fence for revoked members plus owner-only parked-queue ack in hosted pull | 2026-12-15 | 518884a | [261215-qt5-fix-critical-trio-301-post-to-get-false-](./quick/261215-qt5-fix-critical-trio-301-post-to-get-false-/) |
| 261215-sc3 | gid end-to-end hot path (client sends gid, sync/upload/token resolve by gid, manifest cache by gid, bridge/parking/drain fenced) + wire copia resend as new change + guard user deletion | 2026-12-15 | 3a87268 | [261215-sc3-gid-end-to-end-hot-path-client-sends-glo](./quick/261215-sc3-gid-end-to-end-hot-path-client-sends-glo/) |
| 261215-u5o | honest surface: snapshots UI with fixed contract, expiry alert visible, invite-link QR in existing modal, minor dead buttons removed/gated, docs alignment | 2026-12-15 | 9871fe8 | [261215-u5o-honest-surface-snapshots-ui-with-fixed-c](./quick/261215-u5o-honest-surface-snapshots-ui-with-fixed-c/) |
| 261215-wcz | qt8 release hygiene from fresh clone: scoped .gitignore to root projects/, tracked projects frontend modules, fixed detail.js persistent contract, fused helper for legacy absolute backup paths, fresh-clone proof green | 2026-12-15 | 6c1ea5e | [261215-wcz-qt8-release-hygiene-from-fresh-clone-sco](./quick/261215-wcz-qt8-release-hygiene-from-fresh-clone-sco/) |

## Accumulated Context

### Roadmap Evolution

- Phase 23.17.1 inserted after Phase 23.17: UI consistencia de modelo y layout (URGENT)
- Phase 23.17.2 inserted after Phase 23.17.1: Dashboard: columnas centradas, espacio vacÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â­o arriba, crecimiento hasta 75vh y verificaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n UAT pendiente (URGENT)
- Phase 23.17.3 inserted after Phase 23.17.2: E16 avanzado aparcado: columnas centradas, crecimiento arriba/abajo hasta 75vh y saludo centrado en el hueco (URGENT) ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â **retirada el 2026-11-26 por decisiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n del owner**; su contenido y las animaciones post-beta viven en `.planning/seeds/seed-dashboard-centrado-avanzado-y-animaciones-post-beta.md`
- Phase 23.17.2.1 inserted after Phase 23.17.2: Invitaciones de proyecto alojado diferidas en el custodio (URGENT)
- Phase 23.18 added: Renombrada desde 23.17.2.1 a peticiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n del owner ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬ÃƒÂ¢Ã¢â€šÂ¬Ã‚Â invitaciones de proyecto alojado diferidas en el custodio
- Phase 23.20 inserted after Phase 23.19: Consolidacion pre-beta: pulir la aplicacion y documentar que tocar y que no borrar (URGENT)
- Phase 28 added (post-beta): Transferencia de propiedad en modo servidor con token diferido
- 2026-12-03 Post-beta renumbered/reordered by user decision (platforms -> UI -> integrity -> features): 26=PB-G Plataformas/paridad, 27=PB-E UI visual, 28=PB-E1 UI funcional, 29=PB-H Integridad/verificaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n datos, 30=PB-A Servidor hosting completo (ex-26), 31=PB-B Transferencia propiedad y cesiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n (ex-28), 32=PB-C Onboarding, 33=PB-D Reglas por extensiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n, 34=PB-F Sharing/review, 35=PB-I InvestigaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n. Backlog canÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³nico: `.planning/POST-BETA-BACKLOG.md`.
- Phase 24.2 inserted after Phase 24: Estabilidad beta: suites verdes, cesiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n sin 404, push alojado y estado approved (URGENT)
- Phase 24.4 inserted after Phase 24: Servidor con token: registrar miembro real y reparar entrega (URGENT)
- Phase 24.8 added after Phase 24.7: descoplamiento de god nodes (Database, app.js) Ã¢â‚¬â€ reducir acoplamiento y blast radius para fases futuras
- Phase 24.15 inserted after Phase 24.14: Transferencias visibles de extremo a extremo (cierre de 24.5/24.9) (URGENT)
- Phase 25.1 inserted after Phase 25: Shell y navegación real (bottom bar móvil, topbar desktop) — contrato 25-UI-SPEC (URGENT)
- Phase 25.2 inserted after Phase 25.1: Superficies: tarjetas, paneles, tablas/listas, modales, dashboard y ventana de proyecto (+ glass diferido por 25-UI-SPEC) (URGENT)

### Recent Decisions (Phase 23.20)

- D-01/D-04: las tres replays de BD limpia montan el mux real con auth real; sin handler directo, contexto inyectado ni par `hosted_*` sembrado.
- D-02: el token firmado es de solo lectura y estÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¡ limitado a un proyecto; el par `hosted_*` llega solo en el pull con Bearer.
- D-05: `POST /api/remote-projects` devuelve 201 en create y retarget; el test se ajusta al contrato real sin cambiar producciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n.
- D-03/D-06..D-10: `23.20-BOUNDARIES.md` registra primitiva, borrado/fusiÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n e invariante por plan; cero superficie nueva, cero cambios normativos, de dependencias o de `dist/`.

### Recent Decisions (Phase 24.7 Ã¢â‚¬â€ bugs-seed-24)

- D-24.7-01: `author_display_name` resuelto en backend (`GetDecisionMatrix`/`GetPendingChanges`) y frontend (`resolveAuthorLabel` prefiere nombre real; "Colaborador" fallback; nunca DID crudo visible).
- D-24.7-03: token de invitaciÃƒÂ³n ligado al DID del destinatario (`aud`); canje rechaza 403 si holder Ã¢â€°Â  destinatario, sin consumir el token.
- D-24.7-05: `state='approved'` persistido como estado intermedio real entre `parked` y `applied`.
- D-24.7-07: gate `memberFor` en rutas hosted (pull/manifest/file) tras confirmar IDOR F-03; 403 fail-closed.
- D-24.7-13: toasts honestos con ack real del ÃƒÂ¡rbol canÃƒÂ³nico (INV-12, cierra U-04); `decideIncoming` espera `data.count > 0`, `downloadIncoming` espera `data.downloaded === true`.

### Recent Decisions (Phase 24.12 - app.js transfer/sync)

- Bloque 1: `pushResponseIndicatesCompletion` y `collectLocalChanges` single-home en `web/static/features/sync/transfer-actions.js` tras deps con guarda WR-03; `loadBackupList` diferido con decision registrada en `app.js`.
- Bloque 2: `refreshInboxBadge(deps)` single-home en `inbox-parking.js` con adaptador zero-arg en `tabsDeps()` (`app-tabs.js` intacto); `inboxParkingDeps` alineada a getters vivos WR-01.
- Metrica operativa dual-baseline: `app.js` lineas + funciones top-level (10477/350 -> 10420/347); conteo graphify 393 @ b0d9b42 declarado stale, grafo no regenerado.

### Blockers

- UAT-01: la invitaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n desde Conexiones usa handleAddCrossMachine (POST directo al par) y no parquea project_invite con delegaciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n; no hay emisor de producciÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â³n hacia la cola del custodio. Cierre en 23.18-09.
- (2026-12-08, reportado por owner) InvitaciÃƒÂ³n de colaborador a proyecto alojado en servidor: sigue fallando el flujo de invitaciÃƒÂ³n (colaborador no puede ser invitado vÃƒÂ­a invitaciÃƒÂ³n). Pendiente de depurar en otra pasada.
- [Phase 24.12] Code review: 0 critical, 10 warning + 5 info open en `24.12-REVIEW-DISPOSITION.md`; defectos latentes de contrato (WR-01 caller sin catch, WR-02/06 guardas de `transfer-actions`, WR-03..05 alineacion WR-01 incompleta), ninguno probado sobre el wiring productivo actual. Suite 918/918 verde.

## Planning Override (2026-12-01)

Decision-coverage gate (check.decision-coverage-plan) could not parse CONTEXT.md decision IDs D-24.1-NN (dotted sub-phase prefix is outside the parser's ID grammar). Coverage was verified manually by the plan checker: all 10 decisions D-24.1-01..D-24.1-10 are claimed by at least one plan's 
equirements and implemented by concrete tasks. No coverage gap. Gate failure is a format/parsing limitation, not a missing decision.
