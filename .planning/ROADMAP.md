# ROADMAP ÃƒÂ¯Ã‚Â¿Ã‚Â½ EspejoSync

> Fases, milestones y prÃƒÂ¯Ã‚Â¿Ã‚Â½ximos hitos. El estado actual del producto estÃƒÂ¯Ã‚Â¿Ã‚Â½ en
> `docs/STATE.md`. Este roadmap se enfoca en **hacia dÃƒÂ¯Ã‚Â¿Ã‚Â½nde vamos**.

## Versiones de la aplicaciÃƒÂ¯Ã‚Â¿Ã‚Â½n

| VersiÃƒÂ¯Ã‚Â¿Ã‚Â½n | Nombre                              | Estado |
|---------|-------------------------------------|--------|
| **0.1.0** | Hardening inicial                   | ? |
| **0.2.0** | Grandes archivos (RP-01/RP-02)      | ? |
| **0.3.0** | WebRTC / Pion (RP-03)               | ? |
| **0.4.0** | UX y robustez                       | ? |
| **0.5.0** | Mantenimiento                       | ? |
| **0.6.0** | Puente (Bridge)                     | ? |
| **0.7.0** | Descarga bajo demanda (RP-06)       | ? |
| **0.8.0** | Conflict Policy (RP-05)             | ? |
| **0.9.0** | Transacciones DB atÃƒÂ¯Ã‚Â¿Ã‚Â½micas           | ? |
| **0.9.1** | Bridge Pull Loop real + E2E         | ? store-and-forward completo + E2E in-process |
| **0.9.2** | TLS opcional + WebDAV E2E           | ? |
| **0.9.3** | UI Fixes                            | ? |
| **0.10.0** | EspejoSync Server: hosting + cuotas | ?? viabilidad estudiada |
| **0.10.1** | FRP: identidad estable por usuario  | ? |
| **0.10.2** | FRP relay embebido (modo servidor en-app) | ? nÃƒÂ¯Ã‚Â¿Ã‚Â½cleo+E2E+UI |
| **0.10.3** | Overlay Tailcat embebido: conexiÃƒÂ¯Ã‚Â¿Ã‚Â½n sin puertos/VPS/dominio/cuenta | ? nÃƒÂ¯Ã‚Â¿Ã‚Â½cleo+UI+tests |
| **0.11.0** | Relay gestionado EspejoSync | ?? idea |
| **1.0.0** | Lanzamiento a GitHub                | ?? objetivo |

## Marco (owner, 2026-12-08)

- **<= 24.x (hacia atras hasta 23.x): PRE-BETA** - trabajo previo a hacerlo publico.
- **24 (24.x): BETA PUBLICA** - fase de refinamiento de la beta publica y de los problemas que genere en uso real.
- **> 24 (26+): POST-BETA** - sin rumbo concreto ni fecha para 1.0; backlog direccionado, no compromiso.
- **Gate de beta (normativo, `PRODUCT.md`):** 3 nodos, autoridad desconectada, cambio enviado y parkado, la autoridad vuelve y aprueba, el colaborador conserva su copia. Sin admin de servidor en el medio. Ademas: suites verdes repetibles (`go test ./...`, `npm test`, e2e 3 nodos), UAT humana registrada, re-auditoria security antes de 1.0.
- **Regla:** el ROADMAP es secuencia/historia, no constitucion. Si contradice `PRODUCT.md`/`INVARIANTS.md`/`docs/internal/DELETE.md`, no manda.

## Orden de ejecucion (resumen)

| Bloque | Fases | Estado |
|---|---|---|
| PRE-BETA (cerrado en su mayoria) | 23.10-23.20 (+ 21/22/22.7/22.8/22.9 historicas) | completado / ver notas por fase |
| BETA PUBLICA (refinamiento) | 24, 24.1-24.20 | 24/24.1/24.2/24.4 cerradas; 24.3 ejecutada con gate/UAT pendiente; 24.5 ejecutada/verificaciÃƒÂ³n automÃƒÂ¡tica OK, UAT humana pendiente (5 items); 24.6/24.7/24.8/24.9/24.10/24.11/24.12/24.13/24.14/24.15/24.16/24.17/24.18 en ejecuciÃƒÂ³n o completadas; 24.19 en ejecuciÃƒÂ³n (03/08 completado Ã¢â‚¬â€ watcher local, media preflight y nota envÃƒÂ­o/rechazo); 24.20 planificada |
| POST-BETA | 26-35 | backlog (sin fecha/1.0) |

Detalle historico de la tabla original: ver historial git de este archivo (se simplifica para legibilidad).

## Fases pre-beta (<= 23.20)

### Phase 23.10: contactos-autonomos-did

**Goal:** Contactos con DID-first matching + merge de bases de datos + name guard + union match.

**Status:** PLAN.md existe (23.10-02-PLAN.md, 23.10-01-SUMMARY.md)

---

### Phase 23.11: organizacion-datos-almacenamiento

**Goal:** Centralizar la base de datos y todo lo que genere EspejoSync bajo una carpeta de datos raÃƒÂ¯Ã‚Â¿Ã‚Â½z controlada, separando metadatos (DB SQLite), storage de proyectos, logs y temporales, para que entornos de prueba y producciÃƒÂ¯Ã‚Â¿Ã‚Â½n sean predecibles, respaldables y aislados.

**Requirements:** (capturadas en `.planning/REQUIREMENTS.md` ÃƒÂ¯Ã‚Â¿Ã‚Â½ RF-01..RF-08, RNF-01..RNF-04)

**Depends on:** Phase 23.8 (push-inbox-drain, completada); alimenta a Phase 24 (release beta, binario portable)

**Plans:** 1/1 ÃƒÂ¯Ã‚Â¿Ã‚Â½ completed

**Plan list:**

- [x] 23.11-01-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ data_root CLI flag + settings persist + derive DB/logs/temp/storage paths + stagingDir uses <data-root>/temp/ + iniciar.bat derived paths + unit tests

**Status:** completed

---

### Phase 23.12: fix-permisos-propietario

**Goal:** Mover metadata interna (safety backups, snapshots de review, staging de push) bajo `data_root` para que el servidor nunca necesite crear carpetas dentro de carpetas de proyecto del propietario con StoragePath absoluto, eliminando el error "Access is denied" en `os.MkdirAll`.

**Requirements:** (capturadas en `.planning/REQUIREMENTS.md` ÃƒÂ¯Ã‚Â¿Ã‚Â½ RF-01..RF-08, RNF-01..RNF-04)

**Depends on:** Phase 23.11 (organizacion-datos-almacenamiento, completada); alimenta a Phase 24 (release beta)

**Plans:** 1/1 ÃƒÂ¯Ã‚Â¿Ã‚Â½ planned

**Plan list:**

- [ ] 23.12-01-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ mover safety backups bajo data_root/backups/, snapshots de review bajo data_root/reviews/, eliminar projectDir/.pending como staging root, archivos finales de usuario solo si carpeta padre existe

**Status:** planned

---

### Phase 23.13: parking-efimero-alertas

**Goal:** borrar filas al decidir; parking (en trÃƒÂ¯Ã‚Â¿Ã‚Â½nsito) y alertas (atenciÃƒÂ¯Ã‚Â¿Ã‚Â½n) como paneles complementarios sin mezclar.

**Requirements:** (none ÃƒÂ¯Ã‚Â¿Ã‚Â½ phase_req_ids is null; no requirements mapped to this phase in ROADMAP.md)

**Depends on:** Phase 23.12 (fix-permisos-propietario, completada); alimenta a Phase 24 (release beta).

**Plans:** 13/13 ÃƒÂ¯Ã‚Â¿Ã‚Â½ 10 complete (01-10); 3 gap closure added (11-13)

- [x] 23.13-15-PLAN.md
- [x] 23.13-16-PLAN.md
- [x] 23.13-14-PLAN.md

**Plan list:**

- [x] 23.13-01-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ tracer: ApproveAppliedChange + RejectPendingChange delete parking row atomically with state UPDATE (same sql.Tx); unit tests prove row absence
- [x] 23.13-02-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ AcceptPendingChange + SetIncomingChangeStatus delete parking row atomically; pending.go and server_remote.go wrap callers in WithTx
- [x] 23.13-03-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ parking.go split handleParking into ?view=parking (in-transit) and ?view=alerts (needs attention); filtered reads tests
- [x] 23.13-04-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ web/static/app.js two panels: parking (in-transit) and alerts (needs attention), each polling its own ?view
- [x] 23.13-05-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestDecideAllIncoming to expect row deletion after decide-all accept/reject (delete-on-decision)
- [x] 23.13-06-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestConflictPolicyFullFlow to expect 0 incoming changes after decide accept (row deleted)
- [x] 23.13-07-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestOwnerConflictDetectedOnLocalEdit + TestResolveMineNoReviewWindow to expect pending_change row deletion after resolve-to-mine
- [x] 23.13-08-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestResolveMinePreservesCollaboratorVersion + TestResolveMergedWritesAndBacksUp + TestIncomingDecideCancelDoesNotOverwrite to expect row deletion after decision
- [x] 23.13-09-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestIncomingDecideFlow to assert GetIncomingChange returns sql.ErrNoRows after decide accept/reject (row deleted on decision)
- [x] 23.13-10-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: update TestSyncPushReviewDecidePullHTTP to assert GetPendingChange returns sql.ErrNoRows after decide approve (row deleted on decision, eliminates nil-pointer panic)
- [x] 23.13-11-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: retroactive cleanup of old resolved parking rows via DeleteResolvedParkingRows() + migration v51 (Issue 1)
- [x] 23.13-12-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: fix alerts panel badge classes for rejected/expired + count badge from data.counts (Issue 2)
- [x] 23.13-13-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ gap closure: ?view=pending-delivery filter for bridge_queues to_collaborator parked rows (Issue 4)

**Status:** completed ÃƒÂ¯Ã‚Â¿Ã‚Â½ all 8 production plans executed (4 production + 4 gap closure); plans 09-10 closed Gap A; plans 11-13 are new gap closure plans addressing user-reported Issues 1, 2, and 4 (retroactive cleanup, alerts panel fix, pending-delivery view)

---

### Phase 23.14: Parking 2.0

**Goal:** Convertir el parking en una cola persistente de envÃƒÂ¯Ã‚Â¿Ã‚Â½os pendientes de confirmaciÃƒÂ¯Ã‚Â¿Ã‚Â½n: cualquier acciÃƒÂ¯Ã‚Â¿Ã‚Â½n entre usuarios genera una entrada que se reintenta en bucle hasta ack o TTL (7ÃƒÂ¯Ã‚Â¿Ã‚Â½30 dÃƒÂ¯Ã‚Â¿Ã‚Â½as configurable), con botÃƒÂ¯Ã‚Â¿Ã‚Â½n "Cancelar" por envÃƒÂ¯Ã‚Â¿Ã‚Â½o y expiraciÃƒÂ¯Ã‚Â¿Ã‚Â½n a alertas. DiseÃƒÂ¯Ã‚Â¿Ã‚Â½o capturado en 23.13-19.

**Requirements:** (none ÃƒÂ¯Ã‚Â¿Ã‚Â½ phase_req_ids is null; no requirements mapped to this phase in ROADMAP.md)

**Depends on:** Phase 23.13 (parking-efimero-alertas, completada); alimenta a Phase 24 (release beta).

**Plans:** 14/14 plans complete (01-12B all executed)

**Plan list:**

- [x] 23.14-01-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ DB foundation: migraciÃƒÂ¯Ã‚Â¿Ã‚Â½n v52 (normalizaciÃƒÂ¯Ã‚Â¿Ã‚Â½n timestamps + origin_local), parking_ttl_days setting, GetParkingRowRef/DeleteParkingRow
- [x] 23.14-02-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Retry selectors + backoff (parkingBackoff 30s?1h) + expiry job + InboxWorker tick (sin dead-letter a 5)
- [x] 23.14-03-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Bridge forward respeta next_retry_at + owner_push ack en PullChanges (200 y 304)
- [x] 23.14-04-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ CancelaciÃƒÂ¯Ã‚Â¿Ã‚Â½n (POST /api/parking/cancel) + TTL endpoint (GET/POST /api/settings/parking-ttl)
- [x] 23.14-05-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Frontend botÃƒÂ¯Ã‚Â¿Ã‚Â½n Cancelar + parking-view.js helper testeable (vitest)
- [x] 23.14-06-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Tests de integraciÃƒÂ¯Ã‚Â¿Ã‚Â½n + ajuste de tests existentes
- [x] 23.14-07-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Gap closure: wire configurable TTL (parkingExpiry helper replaces hardcoded 30-day sites)
- [x] 23.14-08-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Gap closure: origin_local=0 for received rows + migration backfill
- [x] 23.14-09-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Gap closure: Pendientes como ventana flotante (sin Parking inline), vista `pending` con todos los envÃƒÂ¯Ã‚Â¿Ã‚Â½os y badge real
- [x] 23.14-10-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Gap closure: Enviar encola owner_push marker + force_push_intent; ack server-side en pull/manifest 304; cancel borra ambos; Pendientes se refresca
- [x] 23.14-11A-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Bridge Infra: force-push handler (multipart), pull serves force_push_paths, GetDueBridge excludes to_collaborator, parking projection
- [x] 23.14-11B-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Owner Side: detect bridge in Enviar, POST to bridge, server_pending + retry ticker with parkingBackoff (30s?1h), UI + E2E
- [x] 23.14-12A-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Collaborator Push: server_pending local ? bridge push returns bridge_queue_id (mandatory), pull includes review_status, bridge.go correlation forwarded_change_id
- [x] 23.14-12B-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ Collaborator Pipeline UI: 4 estados (Enviando ? En servidor ? Preparado revisiÃƒÂ¯Ã‚Â¿Ã‚Â½n ? Aprobado/Rechazado), cancel by stage, E2E

**Status:** 23.14-12B completed; all 14 plans executed. Phase ready for verification.

---

### Phase 23.15: reserva-bugs-parking-servidor

**Goal:** Custodio imparcial 24/7: una sola cola durable `parking` por destinatario (proyecto + DID) que guarda y sirve cambios de propietarios y colaboradores sin decidir sobre el contenido; la autoridad sigue siendo el ÃƒÆ’Ã‚Âºnico ÃƒÆ’Ã‚Â¡rbitro y el servidor solo decide admisiÃƒÆ’Ã‚Â³n/capacidad. Alcance real definido en `23.15-CONTEXT.md` (D-01..D-23); el nombre "reserva-bugs" se conserva solo como etiqueta.

**Requirements:** (derivadas de `23.15-RESEARCH.md` ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â PH15-R1..PH15-R10; no IDs canÃƒÆ’Ã‚Â³nicos en REQUIREMENTS.md, que pertenece al milestone 23.11)

**Depends on:** Phase 23.14 (Parking 2.0, completada); alimenta a Phase 24 (release beta).

**Plans:** 5/5 plans complete

**Plan list:**

**Wave 1**

- [x] 23.15-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â tracer: cola ÃƒÆ’Ã‚Âºnica v57 con direcciÃƒÆ’Ã‚Â³n proyecto+DID, writer ÃƒÆ’Ã‚Âºnico `EnqueueChange`, ack en confirmaciÃƒÆ’Ã‚Â³n del destinatario, backfill de pendientes y DROP de 4 tablas legacy

**Wave 2** *(dependen de Wave 1)*

- [x] 23.15-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â flujo AÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢hubÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢autoridadÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢hubÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢B con hub transportador; rechazo propio de B conservado en Ãƒâ€šÃ‚Â«CopiasÃƒâ€šÃ‚Â» y reenviado como cambio nuevo; INV-08 actualizada
- [x] 23.15-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â delegaciÃƒÆ’Ã‚Â³n Ed25519 con alcance por proyecto, revokeÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢park+backoff, sin superficie de hub para el colaborador y toast Ãƒâ€šÃ‚Â«enviadoÃƒâ€šÃ‚Â»

**Wave 3** *(dependen de Wave 1/2)*

- [x] 23.15-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â admisiÃƒÆ’Ã‚Â³n ÃƒÆ’Ã‚Âºnica, cuota global projects+staging con aviso persistente, borrado alojado como cambio en la cola con pathguard e IDOR
- [x] 23.15-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â transporte chunked de ~35 GB bajo `data_root` con reanudaciÃƒÆ’Ã‚Â³n por Range y guard 64 MiB condicionado; toasts honestos y aviso de capacidad en el panel existente

**Status:** completed (2026-11-20) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â 5/5 plans executed; custodio imparcial 24/7 con cola parking unificada, delegaciÃƒÆ’Ã‚Â³n firmada, admisiÃƒÆ’Ã‚Â³n/capacidad global, borrado alojado y transporte chunked >64 MiB con UI honesta (D-01..D-23 cubiertas)

---

### Phase 23.16: ui-compactacion-reorganizacion

**Goal:** Compactar y reorganizar espacio y posicion de elementos de la UI (sin cambios esteticos).

**Status:** completed (2026-11-11) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â 4/4 plans executed

---

### Phase 23.17: ui-html-css-a11y-baseline

**Goal:** Baseline reutilizable de accesibilidad/HTML/CSS con quick wins verificables y tracks derivados 23.17-02..05 (diÃƒÆ’Ã‚Â¡logos, formularios, CSS/inline y estructura).

**Plans:** 1/5 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â 1 complete, 4 planned (gap closure 02..05)

**Plan list:**

**Wave 1**

- [x] 23.17-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â auditorÃƒÆ’Ã‚Â­a priorizada y backlog derivado; semÃƒÆ’Ã‚Â¡ntica nativa y skip link; formularios/IDs; `color-scheme`, fuentes no bloqueantes y contrato de modales

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 23.17-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â diÃƒÆ’Ã‚Â¡logos nativos: migrar modales bloqueantes a `<dialog>`/`showModal()`, `::backdrop`, eventos `cancel`/`close` y paneles flotantes; backstop de foco

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 23.17-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â formularios e IDs: unicidad global, reparaciÃƒÆ’Ã‚Â³n de IN-03, `name`/`autocomplete`/`inputmode`, errores asociados y nombres accesibles sin romper Label in Name

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 23.17-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â CSS, tokens e inline: extraer estilos inline a utilidades, `prefers-contrast`, auditorÃƒÆ’Ã‚Â­a global de `prefers-reduced-motion` y deuda de fuentes para LAN

**Wave 5** *(blocked on Wave 4 completion)*

- [x] 23.17-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â estructura y verificaciÃƒÆ’Ã‚Â³n: partir `index.html`, pestaÃƒÆ’Ã‚Â±as ARIA con teclado, dropdowns con `popover`, migrar handlers inline y documentar la brecha a11y

**Cross-cutting constraints:**

- Enfoque: `:focus-visible` = contorno de 2px con acento y offset 2px; `Highlight` en forced-colors; `.skip-link` visible al foco con anillo.
- Teclado: skip link aterriza en `#main-content` (`tabindex=-1`); los controles de acciÃƒÆ’Ã‚Â³n son `<button>` nativos; todo diÃƒÆ’Ã‚Â¡logo ofrece foco inicial dentro y cierre con Escape.
- Error: feedback no bloqueante `role="status"`/`aria-live="polite"` en lugar de `alert()`; contenedores de error `role="alert"`; pistas asociadas con `aria-describedby`.
- Populado: campos etiquetados por `for`/`id` y metadatos de entrada (`spellcheck=false`, `autocapitalize=off`, `autocorrect=off`, `inputmode=numeric` en puertos).
- Theming: `color-scheme: dark` y re-resoluciÃƒÆ’Ã‚Â³n de tokens en `prefers-color-scheme: light`; anillo de foco visible en forced-colors.
- Carga: sin `@import` en CSS; `<link rel="preconnect">` y hoja en `<head>`; `font-size-adjust: from-font` limita el salto de layout.
- El skip link y los landmarks permiten navegaciÃƒÆ’Ã‚Â³n por teclado predecible: visible al foco, Enter aterriza en `#main-content` (`tabindex=-1`), anillo visible y orden Tab/Shift+Tab sin trampas.
- Contrato de foco de los diÃƒÆ’Ã‚Â¡logos con el bundle real: tÃƒÆ’Ã‚Â­tulo por instancia, foco inicial dentro, retorno al disparador y cierre con Escape/backdrop sin estado colgado; repetir tras regenerar `dist` cuando el build estÃƒÆ’Ã‚Â© reparado.

**Status:** 01 complete; 02ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“05 planned ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â listo para ejecutar (gap closure)

---

### Phase 23.17.1: UI consistencia de modelo y layout (INSERTED)

**Goal:** La interfaz refleja el modelo normativo: una sola ruta de red publicada por el backend, el servidor como custodio que guarda/sirve/parka, sin superficie legacy, estados y toasts honestos, dashboard anclado a 75vh y admisiÃƒÆ’Ã‚Â³n de servidor corregida tambiÃƒÆ’Ã‚Â©n en backend.
**Requirements**: sin IDs canÃƒÆ’Ã‚Â³nicos (`phase_req_ids` es null); cobertura = decisiones D-01..D-30 + inventario A1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“A10 / B1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“B15 / C1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“C8 / D1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“D9 / E1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“E5 / F1ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“F9 / H1
**Depends on:** Phase 23.17
**Plans:** 12/12 plans executed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gap closure completada (2026-11-25; `/gsd-ui-review` y UAT pendientes)

Plans:
**Wave 1**

- [x] 23.17.1-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â traza del contrato de red aditivo (`active_route`/`available_routes`/`addresses`) y render ÃƒÆ’Ã‚Âºnico; poda de los cinco decididores

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 23.17.1-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â capacidad del hub con motivo honesto y objeto `capabilities` en la matriz de decisiÃƒÆ’Ã‚Â³n
- [x] 23.17.1-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â guard 403 de admisiÃƒÆ’Ã‚Â³n y borrado selectivo de la segunda invitaciÃƒÆ’Ã‚Â³n (`/api/invites/*`)
- [x] 23.17.1-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â servidor como custodio: poda del panel, capacidad del hub, guard de UI y toggle de rol

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 23.17.1-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â permisos de botones desde `allowed_actions ÃƒÂ¢Ã‹â€ Ã‚Â© can_*`, sin `isOwner` en Actions

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 23.17.1-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â mapa ÃƒÆ’Ã‚Âºnico de seis estados canÃƒÆ’Ã‚Â³nicos y poda de Ãƒâ€šÃ‚Â«sentenciadorÃƒâ€šÃ‚Â»
- [x] 23.17.1-07-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â toasts solo tras ack, una sola decisiÃƒÆ’Ã‚Â³n, una sola alerta y una sola vista Ãƒâ€šÃ‚Â«CopiasÃƒâ€šÃ‚Â»

**Wave 5** *(blocked on Wave 4 completion)*

- [x] 23.17.1-08-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â poda de `.beta-retired`, cuota muerta, Puente y entry points legacy; `dist` regenerado
- [x] 23.17.1-09-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â dashboard anclado a 75vh, ARIA intacto y cierre de fase con `/gsd-ui-review 23.17.1`

**Wave 6 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gap closure de `VERIFICATION.md`** *(CR-01/WR-01/WR-02/WR-03/WR-04)*

- [x] 23.17.1-10-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â admisiÃƒÆ’Ã‚Â³n de custodio en el endpoint correcto: guard retirado de `handleCreateByDID` y aÃƒÆ’Ã‚Â±adido a `handleShare`, tests por mux + cookie real
- [x] 23.17.1-11-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â `server_url` escapado y rename de contacto condicionado al 2xx/ack
- [x] 23.17.1-12-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â `status` canÃƒÆ’Ã‚Â³nico en `/api/sync/decide` y toast de decisiÃƒÆ’Ã‚Â³n derivado del estado real

### Phase 23.17.2: Dashboard: columnas centradas, espacio vacÃƒÆ’Ã‚Â­o arriba, crecimiento hasta 75vh y verificaciÃƒÆ’Ã‚Â³n UAT pendiente (INSERTED)

**Goal:** Cerrar los ÃƒÆ’Ã‚Â­tems pendientes de la UAT de 23.17.1 (E16 simplificado ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â 25% vacÃƒÆ’Ã‚Â­o arriba, flujo hacia abajo y scroll al superar 75%; E19 pendientes visibles en servidor; EXTRA2 toggle de pendiente sin recarga; EXTRA3 estados lila/amarillo mutuamente excluyentes; E17 etiqueta Ãƒâ€šÃ‚Â«Conectado (Tailcat)Ãƒâ€šÃ‚Â» solo si el tÃƒÆ’Ã‚Âºnel estÃƒÆ’Ã‚Â¡ realmente activo) y aÃƒÆ’Ã‚Â±adir las mejoras de interfaz acordadas (D-31 claves e identidad ocultas con copia y ojo; D-32 Ãƒâ€šÃ‚Â«Mi identidadÃƒâ€šÃ‚Â» ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ Ãƒâ€šÃ‚Â«ConectarÃƒâ€šÃ‚Â» como superficie independiente; D-33 recolocaciÃƒÆ’Ã‚Â³n de ajustes en mosaico), sin reintroducir superficies retiradas.
**Requirements**: D-31, D-32, D-33, E16, E17, E19, EXTRA2, EXTRA3 (tokens del `23.17.2-CONTEXT.md`; el ROADMAP declaraba TBD)
**Depends on:** Phase 23.17.1
**Plans:** 8/8 plans complete (UAT humana pendiente)

Plans:
**Wave 1**

- [x] 23.17.2-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â E17: retirar la promociÃƒÆ’Ã‚Â³n de rutas y dejar la etiqueta honesta (tracer)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 23.17.2-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â E19 + EXTRA2: resumen de pendientes en servidor y refresco sin recarga

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 23.17.2-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â EXTRA3: acentos lila/amarillo mutuamente exclusivos

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 23.17.2-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â E16: hueco fijo 25% arriba, flujo hacia abajo y tope 75vh
- [x] 23.17.2-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â D-32: Ãƒâ€šÃ‚Â«Mi identidadÃƒâ€šÃ‚Â» ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ Ãƒâ€šÃ‚Â«ConectarÃƒâ€šÃ‚Â» fusionado con compartir contacto

**Wave 5** *(blocked on Wave 4 completion)*

- [x] 23.17.2-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â D-31: credenciales ocultas con ojo y copiador ÃƒÆ’Ã‚Âºnico

**Wave 6** *(blocked on Wave 5 completion)*

- [x] 23.17.2-07-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â D-33: mosaico de ajustes reordenado y compactado

**Wave 7** *(blocked on Wave 6 completion)*

- [x] 23.17.2-08-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ReconstrucciÃƒÆ’Ã‚Â³n de dist/exe, suites completas y dossier de UAT humano (2026-11-26; veredicto humano pendiente en `23.17.2-UAT.md`)

### Phase 23.18: Invitaciones de proyecto alojado diferidas en el custodio

**Goal:** Custodio guarda y sirve invitaciones/solicitudes firmadas por la autoridad sin decidir; colaborador acepta y baja el proyecto sin propietario vivo.
**Requirements**: D-01..D-07 (23.18-CONTEXT.md)
**Depends on:** Phase 23.15
**Plans:** 16/16 plans complete

- [x] 23.18-14-PLAN.md
- [x] 23.18-15-PLAN.md
- [x] 23.18-16-PLAN.md

**Wave 1**

- [x] 23.18-01-PLAN.md

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 23.18-02-PLAN.md

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 23.18-03-PLAN.md

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 23.18-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â tracer: deferred rows stay parked through real worker ticks and are served (CR-01/T-23.18-02/IN-01/IN-02)
- [x] 23.18-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â owner-offline hosted accept: one-way owner decision then implementation (CR-02)

**Wave 5** *(blocked on Wave 4 completion)*

- [x] 23.18-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â importer recipient fidelity, per-row dedupe and DID-scoped read auth (WR-01/02/05/06)
- [x] 23.18-07-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â revoke boundary fails closed and retries a lost notice (WR-03/04/05)

**Wave 6** *(blocked on Wave 5 completion)*

- [x] 23.18-08-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â combined verification and disposition/security/validation ledger closure

**Wave 7** *(blocked on Wave 6 completion)*

- [x] 23.18-09-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â UAT-01: connect the Conexiones invite action to the custodio's parked `project_invite` with delegation (no direct peer POST as primary delivery)

**Wave 8** *(blocked on Wave 7 completion)*

- [x] 23.18-10-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ CR-09-02: primera invitaciÃƒÂ¯Ã‚Â¿Ã‚Â½n aparcada con el DID de autoridad vinculado desde la firma (sin siembra manual)

**Wave 9** *(blocked on Wave 8 completion)*

- [x] 23.18-11-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ CR-09-01: TTL de la delegaciÃƒÂ¯Ã‚Â¿Ã‚Â½n alineado con la retenciÃƒÂ¯Ã‚Â¿Ã‚Â½n del parking; despertar tardÃƒÂ¯Ã‚Â¿Ã‚Â½o con autoridad apagada

**Wave 10** *(blocked on Wave 9 completion)*

- [x] 23.18-12-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ WR-09-02: Basic Auth y delegaciÃƒÂ¯Ã‚Â¿Ã‚Â½n solo al custodio verificado (sin fuga a peers LAN)

**Wave 11** *(blocked on Wave 10 completion)*

- [x] 23.18-13-PLAN.md ÃƒÂ¯Ã‚Â¿Ã‚Â½ WR-09-03/01: segunda entrada de Conexiones aparca y credenciales por identidad para contactos solo-Tailcat

### Phase 23.19: Features pre-beta intermedia (reglas por extension, preview de cambios, conexiones)

**Goal:** Rebanada intermedia post-23.18 y pre-beta con las features de producto anotadas por el owner para la beta, fuera de la consolidaciÃƒÆ’Ã‚Â³n de la aplicaciÃƒÆ’Ã‚Â³n y de las versiones Mac/Linux/Android. El buzÃƒÆ’Ã‚Â³n general quedÃƒÆ’Ã‚Â³ diferido (entrega por tokens firmados, 23.18) y el wizard de creaciÃƒÆ’Ã‚Â³n/cesiÃƒÆ’Ã‚Â³n se moviÃƒÆ’Ã‚Â³ a post-beta como plan propio.
**Requirements**: D-05..D-11 (23.19-CONTEXT.md)
**Depends on:** Phase 23.18
**Plans:** 7/7 planes ejecutados + plan 10 pendiente (ajustes pedidos por el owner tras el cierre: menÃƒÆ’Ã‚Âº de reglas por extensiÃƒÆ’Ã‚Â³n, rigor de contactos y desplegable persistente, Ãƒâ€šÃ‚Â«AbrirÃƒâ€šÃ‚Â» para ambos roles en la columna del archivo, sesiÃƒÆ’Ã‚Â³n persistente y limpieza de Ãƒâ€šÃ‚Â«PendientesÃƒâ€šÃ‚Â» en servidor). Norma de botones levantada por decisiÃƒÆ’Ã‚Â³n del owner (2026-11-28): se amplÃƒÆ’Ã‚Â­an superficies donde la feature lo requiera.

- [x] 23.19-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â reglas por extensiÃƒÆ’Ã‚Â³n
- [x] 23.19-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â preview con app externa
- [x] 23.19-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â conexiones pertenencia/propiedad + dedup
- [x] 23.19-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â cierre de G-23.19-1 (UI de reglas)
- [x] 23.19-07-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â previsualizador de archivos a revisiÃƒÆ’Ã‚Â³n (cualquier archivo abrible)
- [x] 23.19-08-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â filtro persistente/proyecto por aplicaciÃƒÆ’Ã‚Â³n con setting
- [x] 23.19-09-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â proyectos en comÃƒÆ’Ã‚Âºn con contactos para colaboradores y servidor
- [x] 23.19-11-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â clasificaciÃƒÆ’Ã‚Â³n `project_file` transportada al custodio en el payload existente y Ãƒâ€šÃ‚Â«Guardar copiaÃƒâ€šÃ‚Â» segÃƒÆ’Ã‚Âºn la clasificaciÃƒÆ’Ã‚Â³n efectiva
- [x] 23.19-10-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ajustes pedidos por el owner: menÃƒÆ’Ã‚Âº de extensiones, rigor de contactos + desplegable persistente, Ãƒâ€šÃ‚Â«AbrirÃƒâ€šÃ‚Â» para ambos roles en la columna del archivo (sin Ãƒâ€šÃ‚Â«VerÃƒâ€šÃ‚Â»), sesiÃƒÆ’Ã‚Â³n persistente y limpieza de Ãƒâ€šÃ‚Â«PendientesÃƒâ€šÃ‚Â» en servidor

### Phase 23.20: Consolidacion pre-beta: pulir la aplicacion y documentar que tocar y que no borrar (INSERTED)

**Goal:** Dejar la aplicaciÃƒÆ’Ã‚Â³n consistente antes del empaquetado BETA cerrando regresiones que solo aparecen con BD limpia, documentando los caminos intocables y evitando que una correcciÃƒÆ’Ã‚Â³n rompa lo ya arreglado; sin capacidades nuevas (fase 24 fuera de alcance).
**Requirements**: sin REQ-IDs canÃƒÆ’Ã‚Â³nicos (TBD); cobertura por decisiones D-01..D-10 de 23.20-CONTEXT.md
**Depends on:** Phase 23.19
**Plans:** 3/3 plans complete

Plans:
**Wave 1**

- [x] 23.20-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Replay de BD limpia: alta con token y primera copia al alojar por mux/auth reales
- [x] 23.20-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ReconexiÃƒÆ’Ã‚Â³n sin par sembrado y verificaciÃƒÆ’Ã‚Â³n del token de solo lectura

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 23.20-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Documento de lÃƒÆ’Ã‚Â­mites, tests supporting y gates de cierre de fase

## Fase 24 - Beta publica (refinamiento)

> Criterio de salida de beta: gate normativo de PRODUCT.md (3 nodos, autoridad off, cambio aparcado->aplicado, copia conservada, sin admin en medio) + suites verdes + UAT humana + re-auditoria security para 1.0.

### Phase 24: Release beta ÃƒÂ¯Ã‚Â¿Ã‚Â½ bandeja del sistema, arranque con el sistema y logo

**Goal:** PresentaciÃƒÂ¯Ã‚Â¿Ã‚Â½n de la beta tipo Syncthing: icono en bandeja del sistema, opciÃƒÂ¯Ã‚Â¿Ã‚Â½n de arranque al iniciar el sistema, y logo conceptual "espejo pixelado".

**Requirements:** (sin IDs canÃƒÆ’Ã‚Â³nicos en REQUIREMENTS.md; `phase_req_ids` es null) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â cobertura por Q24-01..Q24-05 y D-24-06..D-24-12 de `24-CONTEXT.md`.

**Depends on:** Phase 23.20 (consolidaciÃƒÆ’Ã‚Â³n pre-beta, completada).

**Plans:** 6/6 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â 6 planned

**Plan list:**

**Wave 1**

- [x] 24-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â tracer: icono en bandeja Win32 sin cgo -> menÃƒÆ’Ã‚Âº Abrir interfaz/Acerca de -> `beta 0.1.0` en tooltip y `/api/version`; estados normal/alerta y `.ico` del logo (Q24-01/02/04/05, D-24-06/07/08)

**Wave 2** *(blocked on Wave 1)*

- [x] 24-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â autostart HKCU sin elevaciÃƒÆ’Ã‚Â³n + toggle en pestaÃƒÆ’Ã‚Â±a Red + indicador en el menÃƒÆ’Ã‚Âº del tray, bajo `gateMW` (Q24-03)
- [x] 24-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â targets dev/release: `-H windowsgui` + `--console`, `slog` siempre en `<data-root>/logs/`, versiÃƒÆ’Ã‚Â³n por `ldflags` (D-24-06/08/09/10)

**Wave 3** *(blocked on Wave 2)*

- [x] 24-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â checkpoint de contrato one-way + auto-actualizaciÃƒÆ’Ã‚Â³n vÃƒÆ’Ã‚Â­a GitHub Releases con SHA-256 fail-closed, confirmaciÃƒÆ’Ã‚Â³n y reinicio; sin actualizaciÃƒÆ’Ã‚Â³n silenciosa (D-24-11)
- [x] 24-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â favicon y tÃƒÆ’Ã‚Â­tulo del logo en index/gate/join + `web/static/icon.png` generado con `tools/makeico` (Q24-05); separado del plan 01 por presupuesto de archivos

**Wave 4** *(blocked on Wave 3)*

- [x] 24-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â matrix de release (Windows tray; Linux/macOS/Docker headless) con manifiesto y SHA-256 + research gate de Android escrito (D-24-08/12)

**Status:** ready for execution

---

### Phase 24.1: Ports multiplataforma: tray nativo Linux/macOS, Android diferido a post-beta, GitHub branches (INSERTED)

**Goal:** Cerrar la brecha de adopciÃƒÆ’Ã‚Â³n multiplataforma de la beta: tray nativo (icono en barra de menÃƒÆ’Ã‚Âºs/notificaciones con menÃƒÆ’Ã‚Âº Abrir/Acerca/Salir/Update) en Linux y macOS, documentar la decisiÃƒÆ’Ã‚Â³n de diferir Android a post-beta (por decisiÃƒÆ’Ã‚Â³n del owner), y organizar GitHub por branches de desarrollo.
**Requirements:** Sin IDs canÃƒÆ’Ã‚Â³nicos en REQUIREMENTS.md; cobertura por D-24.1-01..D-24.1-10 de `24.1-CONTEXT.md`.
**Depends on:** Phase 24
**Plans:** 5/5 plans executed

**Plan list:**

**Wave 1**

- [x] 24.1-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â tracer: extraer el bucle compartido de `internal/tray` y backend Linux systray (getlantern/systray, cgo) con los cuatro entries, estado normal/alerta, salidaÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢`srv.Stop()` y update; gate humano de legitimidad del paquete (D-24.1-01/04/06)

**Wave 2** *(blocked on Wave 1)*

- [x] 24.1-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â backend macOS (binario plano) sobre el bucle compartido + generalizaciÃƒÆ’Ã‚Â³n del constructor de autostart sin tocar el handler (D-24.1-01/05/08)

**Wave 3** *(blocked on Wave 2)*

- [x] 24.1-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â autostart systemd `--user` y LaunchAgent + tests de bytes exactos + hint neutro y regeneraciÃƒÆ’Ã‚Â³n de `dist` (D-24.1-05/08)
- [x] 24.1-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â release con CGO por target y lane arm64 con tray + triggers a `develop` + ramas (D-24.1-03/06/07/08/09)

**Wave 4** *(blocked on Wave 3)*

- [x] 24.1-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gate de Android + seed 24.2/24.3 + documento de branches + UAT pendiente (D-24.1-01/02/03/05/08/09/10)

### Phase 24.2: Estabilidad beta: suites, cesion, push alojado y approved (INSERTED)

**Goal:** Estabilidad beta: las suites pasan de forma repetible (`go test ./...` + `npm test` + E2E tres nodos autoridad desconectada), no hay botones que terminen en 404, se comprueba por HTTP real la sospecha de salto de pertenencia en pushes alojados, y el vocabulario deja de usar `approved` para dos cosas distintas (estado de cambio vs miembro).
**Requirements**: Sin IDs canonicos en REQUIREMENTS.md; cobertura por D-01..D-08 de `24.2-CONTEXT.md`.
**Depends on:** Phase 24
**Plans:** 7 total - 5 executed + 2 gap closure diferidos por cierre del owner
**Status:** cerrada por decision del owner (2026-12-08). Los gaps 06-07 quedan como deuda tecnica no bloqueante de beta.

Plans:
**Wave 1**

- [x] 24.2-01-PLAN.md - D-01 `approved` reservado miembro; fuera de `CHANGE_STATE_LABELS` + filtro `history`; `applied` canonico; `en aplicacion` transitorio (D-02); `PRODUCT.md`/`CLAUDE.md`; sin migracion
- [x] 24.2-03-PLAN.md - D-04 reproducir IDOR push `hosted` por HTTP real; D-05 parche minimo pertenencia/grant `hosted`; sin Bearer obligatorio; sin auto-heal; test regresion

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.2-02-PLAN.md - D-03 fila virtual `transfer_ownership` solo `accept`; `reject` retirado; sin `change_id=-1`->`/api/sync/decide`
- [x] 24.2-04-PLAN.md - D-07 arreglar hang orden `TestCleanStateOfflineJoinCanPushToCustodian` en su causa; `tailcat.Stop`; `srv.Stop()`; bisect `-shuffle`/`-run`; sin `skip`/timeout

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 24.2-05-PLAN.md - D-08 mosaico 19->20; D-06 verde `go test ./...`+`npm test`+E2E 3 nodos autoridad desconectada; `dist`+`espejosync.exe` regenerados; UAT humana posterior

**Gap closure de `24.2-VERIFICATION.md`** *(diferidos por decision del owner 2026-12-08; deuda, no bloquea beta)*

- [ ] 24.2-06-PLAN.md - D-06 green `go test ./... -count=1`: re-mint idempotente de `EnsureCollaboratorUser`, contrato write-grant de los tokens, fila `delivered` hasta ack del destinatario, sinks de timeout; sin skip ni subida de timeout
- [ ] 24.2-07-PLAN.md - D-06 green `npm --prefix e2e test`: corregir creacion del data-root en `main.go` y el webServer de Playwright hasta `/api/health` 200; UAT humana `TEST-3NODES.md` como handoff posterior

### Phase 24.3: Endurecimiento de integridad y confianza (INSERTED)

**Goal:** Cerrar los riesgos confirmados por las consultorÃƒÆ’Ã‚Â­as 0.1.0 sobre una beta ya publicada: que nadie pueda hacerse pasar por otro para alojar proyectos, que un archivo grande no se corrompa al aplicarse, que dos cambios del mismo archivo no se mezclen, que el alta inicial no pueda ser tomada por otro, y que los permisos caducados o antiguos no den acceso. Termina con una beta estable verificable.
**Requirements:** Sin IDs canÃƒÆ’Ã‚Â³nicos en `REQUIREMENTS.md`; cobertura por D-24.3-01..D-24.3-08 de `24.3-CONTEXT.md` y por los cÃƒÆ’Ã‚Â³digos C-01..C-23 de `.planning/CONSULTORIA 0.1.0/SINTESIS-Y-PLAN-ROADMAP.md`.
**Depends on:** Phase 24.2 (cerrada por decisiÃƒÆ’Ã‚Â³n del owner 2026-12-05).
**Plans:** 8/8 plans executed

Plans:
**Wave 1**

- [x] 24.3-01-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â lÃƒÆ’Ã‚Â­nea base: gates `go vet`/`-race`, PRAGMAs al arranque y helper sparse (wave 1; C-01, D-24.3-08)
- [x] 24.3-02-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â share-incoming firmado (tracer): payload canÃƒÆ’Ã‚Â³nico Ed25519, nonce con purga, sin auto-host ni descarga de URL ajena (wave 1; C-07, D-24.3-01)
- [x] 24.3-03-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â setup con token local, atÃƒÆ’Ã‚Â³mico y limitado; rutas mutantes a POST y frontend alineado (wave 1; C-02/C-13, D-24.3-02)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.3-04-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â apply en streaming con SHA-256, `fsync` y rename atÃƒÆ’Ã‚Â³mico; doble revert y regresiÃƒÆ’Ã‚Â³n C-11 (wave 2; C-04/C-11, D-24.3-03)
- [x] 24.3-06-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â validaciÃƒÆ’Ã‚Â³n central de `iss`/`aud`/exp/alcance, HMAC confinado a entrada local y matriz IDOR 2x2 (wave 2; C-03/C-08, D-24.3-05)

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 24.3-05-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â `staged_key` por cambio, multipart exacto, GC de huÃƒÆ’Ã‚Â©rfanos y estado honesto tras reinicio (wave 3; C-05/C-12, D-24.3-04)
- [x] 24.3-07-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â huella del certificado en la invitaciÃƒÆ’Ã‚Â³n firmada, guard de logs, documentaciÃƒÆ’Ã‚Â³n reconciliada y ADR de cifrado diferido (wave 3; C-09/C-10/C-19/C-15, D-24.3-06/07)

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 24.3-08-PLAN.md ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gate de beta estable: tres suites, E2E de tres nodos con archivo ÃƒÂ¢Ã¢â‚¬Â°Ã‚Â¥10 GB, re-auditorÃƒÆ’Ã‚Â­a y UAT humana (wave 4; C-01/C-14/C-18, D-24.3-08)

**Cross-cutting constraints:**

- Las tres suites (`go test ./... -count=1`, `npm test`, `npm --prefix e2e test`) pasan de forma repetible y sus cÃƒÂ³digos de salida quedan registrados.
- La UAT queda registrada por una persona; el agente no emite el veredicto.

**Decisiones del owner ya cerradas:**

- Cifrado de datos dentro del programa: estudiar mÃƒÆ’Ã‚Â¡s adelante (ADR en fase 30/35), no en esta fase.
- Equipos con versiÃƒÆ’Ã‚Â³n anterior: corte limpio; sin compatibilidad ni fecha de corte.
- Enlaces antiguos: solo sirven para entrar, sin permisos nuevos.
- Certificado del navegador: huella atada a la invitaciÃƒÆ’Ã‚Â³n.

**Status:** executed (8/8 plans; gate 24.3-08 registrado: go vet/npm test PASS, go test ./... y Playwright E2E FAIL por causas ambientales/offline preexistentes documentadas en 24.3-GATE-REPORT.md; SECURITY consolidado; UAT humana pendiente de veredicto en 24.3-UAT.md)

---

### Phase 24.4: Servidor con token: registrar miembro real y reparar entrega (INSERTED)

**Goal:** En proyecto server-hosted con token firmado por la autoridad + contacto ya verificado + servidor y colaborador ON, el colaborador queda registrado automÃƒÂ¡ticamente como miembro real en el custodio keyed `projectID` + DID normalizado y un cambio real llega como `parked`, no `hosted-non-member`/403; sin segunda invitaciÃƒÂ³n, sin `applied`, sin `approved` como cambio, sin self-heal approval, sin schema/route/surface, sin `HasActiveRemoteProject`, sin credencial paralela, sin debilitar `hosted-non-member`. Converge redemption + push + conexiÃƒÂ³n existente en el mismo registro reusando `handlePush`, `tokenScoped`, `ReadTokenAuth`, `ValidateGrant`, `registerRedeemedTokenMember`, `EnsureCollaboratorUser`, `AddProjectMember`, `AddRemoteProjectMember`, `UpsertContactByDID`, `MarkContactVerified`, `GetHostedProjectOwnerDID`, `setReadAuth`, `EnqueueBridgePush`, `parking`. `memberOK`/`member_did==callerDID` con DID `did_ed25519_`Ã¢â€ â€`did:ed25519:` normalizado + `strings.EqualFold`. No toca `handlePushToServer` member-self-heal `project_invite`. Conectividad noise separada, no afirmada.
**Requirements**: `24.4-SERVER-TOKEN-MEMBERSHIP`
**Depends on:** Phase 24
**Plans:** 3/3 plans complete

Plans:
**Wave 1**

- [x] 24.4-01-PLAN.md Ã¢â‚¬â€ Wave-0 regresiÃƒÂ³n real-mux 3-nodo `mintInviteForProject` producciÃƒÂ³n reproduce `hosted-non-member`; contrato `parked` + miembro real keyed `projectID`+DID (tracer; sin producciÃƒÂ³n)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.4-02-PLAN.md Ã¢â‚¬â€ `handlePush` registrar miembro real en custodio + matching DID normalizado; `GetRemoteProjectMember` normalize + `EqualFold`; `hosted-non-member` intacto (tracer + expansiÃƒÂ³n)

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 24.4-03-PLAN.md Ã¢â‚¬â€ reparar entrega `handlePushToServer` `member_did==callerDID` DID normalizado + sin self-heal + `project_invite` intacto; no `applied`; suites `go test ./...` + `go vet` + `go build`; no schema/route/surface (tracer + expansiÃƒÂ³n)

### Phase 24.5: Progreso visible de transferencias (UX) (INSERTED)

**Goal:** que el usuario sepa siempre si un archivo se estÃƒÂ¡ subiendo/bajando, cuÃƒÂ¡nto lleva y en quÃƒÂ© estado estÃƒÂ¡ (sin quedarse a ciegas), incluso con archivos grandes (>>10 GB).
**Requirements**: Sin IDs canÃƒÂ³nicos en REQUIREMENTS.md; cobertura por D-24.5-01..D-24.5-10 de `24.5-CONTEXT.md`.
**Depends on:** Phase 24.4
**Palia problemas de:** 24.2/24.3 (flujo grande invisible; reintentos silenciosos), 23.17/23.17.2/27/28 (UX/ergonomÃƒÂ­a de estado de transferencia).
**Plans:** 3/3 originales completos + 24.5-GAP (oleadas 1-4 automÃƒÂ¡ticas completas; UAT humana pendiente)

Plans:

- [x] 24.5-01-PLAN.md Ã¢â‚¬â€ panel global con una fila viva (status Ã¢â€ â€™ helper Ã¢â€ â€™ render), fusiÃƒÂ³n del progreso pull ad-hoc y gate de superficie ÃƒÂºnica (tracer + expansiÃƒÂ³n; D-24.5-01/02/04/05)
- [x] 24.5-02-PLAN.md Ã¢â‚¬â€ recuperaciÃƒÂ³n tras refresco, fallo/reintentando con causa breve, Reintentar reusa el flujo de sync y Descartar solo oculta (tracer + expansiÃƒÂ³n; D-24.5-03/06/07/08/09)
- [x] 24.5-03-PLAN.md Ã¢â‚¬â€ velocidad honesta con Ã‚Â«Ã¢â‚¬â€Ã‚Â», accesibilidad y responsive, `dist/` regenerado y gates completos (tracer + expansiÃƒÂ³n; D-24.5-10); `npm test` + `npm run build` verdes; full `go test ./...` con fallos `internal/server` pre-existentes/ajenos registrados saneados en `24.5-03-SUMMARY.md`
- [x] 24.5-04-PLAN.md Ã¢â‚¬â€ direcciÃƒÂ³n push/pull explÃƒÂ­cita (coloreada en azul en su momento; luego corregida por el GAP-UI-SPEC)
- [x] 24.5-05-PLAN.md Ã¢â‚¬â€ U2/U3: lÃƒÂ­mite de upload y resoluciÃƒÂ³n de custodio en invitaciÃƒÂ³n hosted
- [x] 24.5-GAP-PLAN.md Ã¢â‚¬â€ cierre de gaps: sin azul (UI-SPEC manda), direcciÃƒÂ³n Ã¢â€ â€˜/Ã¢â€ â€œ + etiqueta espaÃƒÂ±ola, verificaciÃƒÂ³n de CR-01..03/WR-01..05; commit 1256ee1; `npm test` 65/626 verde, Go gate verde; **Wave 5 UAT humana pendiente** en `24.5-VERIFICATION.md` (estado `human_needed`)

---

### Phase 24.6: AtribuciÃƒÂ³n real de invitaciones/cambios con servidor (INSERTED)

**Goal:** que un cambio enviado a travÃƒÂ©s del servidor se atribuya al colaborador real y que los tokens/invitaciones tengan un ciclo de vida claro (consumidos, trazables) sin cascadas opacas.
**Requirements**: Sin IDs canÃƒÂ³nicos en REQUIREMENTS.md; cobertura por D-24.6-01..D-24.6-05 de `24.6-CONTEXT.md`.
**Depends on:** Phase 24.4
**Palia problemas de:** 22.7 (sentenciador-identidad), 23.7/23.8/24.4 (flujo servidor/token/miembro real), 23.18 (invitaciones alojadas diferidas), 30 (hosting completo).
**Plans:** 3/3 plans

Plans:
**Wave 1**

- [ ] 24.6-01-PLAN.md Ã¢â‚¬â€ tracer: `author_did` del colaborador real y consumo de token por fingerprint en `handlePush`/join, proyectado en el sentenciador; migraciÃƒÂ³n v62 y traza sin secreto (D-24.6-01/02/06/07/12)

**Wave 2** *(blocked on Wave 1)*

- [ ] 24.6-02-PLAN.md Ã¢â‚¬â€ reparaciÃƒÂ³n sin self-heal (`pending`), vÃƒÂ­nculo de contacto, resoluciÃƒÂ³n Incluir/No incluir en superficies existentes, contador desde `parking` y `author_did` por bridge (D-24.6-03/04/05/08/09/10/11)

**Wave 3** *(blocked on Wave 2)*

- [ ] 24.6-03-PLAN.md Ã¢â‚¬â€ slice directo, matriz de no-regresiÃƒÂ³n 24.3/24.4 en ambos modos, gates estÃƒÂ¡ticos, `dist/` regenerado y fallos preexistentes documentados (D-24.6-05/06/12/13)

**Alcance (decisiones del owner, 2026-12-07):**

- AtribuciÃƒÂ³n real del emisor (DID/miembro) cuando el cambio llega vÃƒÂ­a custodio; sentenciador/parking muestra al autor real, no "el servidor".
- Token de invitaciÃƒÂ³n de un solo uso: al usarse queda consumido (no disponible) y se sabe de dÃƒÂ³nde viene; reintento legÃƒÂ­timo => nueva invitaciÃƒÂ³n.
- Contacto nuevo: solicitud de conexiÃƒÂ³n automÃƒÂ¡tica **vinculada** al cambio/miembro pendiente; rechazar la conexiÃƒÂ³n **no** rechaza en cascada el cambio (decisiones separadas, mostradas juntas).
- Cambio con token usado pero contacto no registrado en proyecto: pendiente/notificaciÃƒÂ³n que lleve a la pestaÃƒÂ±a de proyecto a resolver inclusiÃƒÂ³n de miembro (incluir/no incluir), sin cola paralela.

---

### Phase 24.7: bugs-seed-24 (INSERTED Ã¢â‚¬â€ correcciÃƒÂ³n de toasts con ack real)

**Goal:** Eliminar toasts que afirman ÃƒÂ©xito sin confirmaciÃƒÂ³n real del custodio; que los toasts de "Cambio aceptado" y "Descarga completada" solo se disparen tras ack real del ÃƒÂ¡rbol canÃƒÂ³nico, cumpliendo INV-12 (cierra U-04).

**Requirements:** sin IDs canÃƒÂ³nicos en REQUIREMENTS.md; cobertura por D-24.7-13 de `24.7-CONTEXT.md` / `24.7-DISCUSSION-LOG.md`.

**Depends on:** Phase 24.6

**Plans:** 16/15 plans complete

- [x] 24.7-01-PLAN.md
- [x] 24.7-02-PLAN.md
- [x] 24.7-03-PLAN.md
- [x] 24.7-04-PLAN.md
- [x] 24.7-05-PLAN.md
- [x] 24.7-06-PLAN.md
- [x] 24.7-07-PLAN.md
- [x] 24.7-08-PLAN.md
- [x] 24.7-09-PLAN.md
- [x] 24.7-10-PLAN.md
- [x] 24.7-11-PLAN.md
- [x] 24.7-12-PLAN.md
- [x] 24.7-13-PLAN.md
- [x] 24.7-14-PLAN.md
- [x] 24.7-15-PLAN.md

**Status:** completed Ã¢â‚¬â€ 24.7-13 (ÃƒÂºltimo plan de la fase) ejecutado: `decideIncoming` y `downloadIncoming` esperan ack real antes del toast de ÃƒÂ©xito.

---

### Phase 24.8: descoplamiento de god nodes (descoplamiento Database, app.js)

**Goal:** Reducir el acoplamiento de los god nodes identificados por graphify (`Database` con 461 aristas, `app.js` con cohesiÃƒÂ³n 0.022, `showToast()` con 95 aristas, `newTestDB()` con 335 edges INFERED) para que los cambios de fase futuros tengan menor blast radius y el frontend sea mantenible.

**Requirements:** sin IDs canÃƒÂ³nicos en REQUIREMENTS.md; cobertura por decisiones D-24.8-01..D-24.8-NN de `24.8-CONTEXT.md`.

**Depends on:** Phase 24.7

**Plans:** 8 plans

Plans:

- [ ] 24.8-01-PLAN.md Ã¢â‚¬â€ tracer: checkpoint:decision gate + split types.go + users.go out of sqlite.go (D-24.8-01)
- [ ] 24.8-02-PLAN.md Ã¢â‚¬â€ split projects/members/parking/changes/shares/contacts/activity CRUD out of sqlite.go (D-24.8-01)
- [ ] 24.8-03-PLAN.md Ã¢â‚¬â€ split settings/extension_rules/exclusions/validation/trash/bridge/remote_projects + migrations.go + thin sqlite.go entry (D-24.8-01)
- [ ] 24.8-04-PLAN.md Ã¢â‚¬â€ split transfer code out of app.js into transfer-actions.js (D-24.8-02)
- [ ] 24.8-05-PLAN.md Ã¢â‚¬â€ extract toast logic to ui/toast.js (D-24.8-03)
- [ ] 24.8-06-PLAN.md Ã¢â‚¬â€ review ~335 INFERED edges of newTestDB(); confirmed/false-positive list (D-24.8-04)
- [ ] 24.8-07-PLAN.md Ã¢â‚¬â€ tunnel abstraction + i18n base, build-tag gated, zero runtime surface (D-24.8-05)
- [ ] 24.8-08-PLAN.md Ã¢â‚¬â€ full go test ./..., npm test, npm run build phase gate (all D-24.8-01..05)

**Status:** planned

---

### Phase 24.9: app.js + transferencias + reparaciÃƒÂ³n Tailcat (gaps de 24.8 + cierre 24.5 + guardia de cierre)

**Goal:** Cerrar el trabajo pendiente de refactorizaciÃƒÂ³n y los bugs/features acordados antes de pasar a la prÃƒÂ³xima fase:

1. **Desacoplar `app.js` por completo lo razonable:** recoger lo pendiente de G-24.8-06 (`app.js` god node), extraer bloques cohesionados restantes (inbox/parking, tabs de proyecto, dashboard servidor, modales de proyecto/proyecto remoto, etc.), revisar tests que aÃƒÂºn slican `app.js`, remover o fusionar cÃƒÂ³digo legacy muerto (candidato verificado `my-users-grid` / `all-users-grid` + `showCreateUserModal` + `createUser` + `deleteUser`, `server-config-placeholder`, `diag-discovery`, `diag-elevated`, etc.), y regenerar graphify para verificar reducciÃƒÂ³n real de grado/cohesiÃƒÂ³n. Sin superficie nueva sin borrado (INV-18).
2. **Reparar bug real en modo directo por Tailcat:** diagnosticar y corregir la conexiÃƒÂ³n que no funciona. Evidencia inicial de logs: `clientFor`/`Dial` LAN intenta `192.168.1.40:9595`, LAN no responde; `clientFor: custodian tunnel identity unreachable (timeout), evicting cached client for next dial`, `error="context deadline exceeded"`, `custodian tunnel identity unreachable`, `Post "http://192.168.1.40:9595/api/sync/pull": tailcat tunnel fallback exhausted`, `auto-sync: pull failed`, `retry_in`. Reproducir con dos nodos en modo directo/Tailcat; verificar `remote_projects.tailcat_addr`, `remote_projects.tailcat_port`, `server_url`, `h.port`, `tc_port` firmado en invitaciÃƒÂ³n, `tailcatDialPort()`, `ServedTCPPorts`, `forwardTailcatConn`, `DialTCPPort`, DERP/region reachability, puerto correcto, si remote escucha `127.0.0.1`/LAN, y si `clientFor` sigue dialando una URL LAN muerta en lugar de destino Tailcat. Confirmar si `TailcatPort=0` cae a `9091` mientras remote real escucha p.ej. `9595`, si `ServedTCPPorts` rechaza puerto, o si `client.DialTCPPort` no conecta por DERP/identidad obsoleta. No marcar fixed sin test E2E por mux/transporte real; logs y mensajes honestos (INV-12/14).
3. **Cerrar todo lo pendiente de Fase 24.5 (transferencias), con bugs concretos reportados:** **PuntualizaciÃƒÂ³n del usuario:** lo anterior era en general, pero los bugs concretos que encuentra son: **no poder ver representada una subida de archivos en la interfaz**, **no ver cualquier transferencia que se haga en o desde un servidor**, y por eso **el indicador solo sirve para modo directo; hace falta expandir su utilidad hacia la totalidad**. 

   **Causa tÃƒÂ©cnica inicial confirmada en cÃƒÂ³digo (no solo UAT):** `transferStore` (`web/static/app.js`) es un mapa por `rpId`; `tick()` solo consulta `queryTransferStatus('push', id)` + `queryTransferStatus('pull', id)`, que llaman `GET /api/remote-projects/push/status?id=` y `/api/remote-projects/pull/status?id=`. `renderTransferPanelState`, `renderTransferToastState`, `renderConnectionBlocksState` renderizan `push`/`pull`, `subiendo`/`bajando`, bytes/total/pct/speed/cause desde ese store. `renderConnectionBlocks` incluye `#dash-projects`, `#servidor-projects`, owner/remote pills, pero `storeKey=null` para owner y `storeKey=rpId` para remote; no hay canal para transferencias server-only, bridge, parking, inbox, server-pending, `drainToRecipient`, `BridgeForwardLoop`, `EnqueueServerPending`, `EnqueueCollabServerPending`, `EnqueueBridge*`, `handleBridgePush`, `handleBridgePull`, `handleRemoteProjectRegisterBridge`, `sync.push-to-server`, `incoming`, `hosted`, `server_mode`, `role=custodio`, etc. `ReportTransfer` se llama sÃƒÂ³lo desde `SyncClient.OnProgress`; `notifyProgress` actualmente alimenta progreso chunked `push` (`client_sync.go` `httpChunkTransport`) + `httpChunkSender` + `conflict_resolved`, pero no `scanProjectTree`, `pull`, `download`, `restore`, `bridge`, `parking`, `inbox`, `server`, `webdav`, `push-to-server`, ni transferencias de app en modo servidor. `renderTransferToastState` sÃƒÂ³lo muestra si `activeToastTransferId` fue puesto por `showTransferToast(id, phase)` local; transferencias descubiertas por servidor pueden renderizar panel pero no toast/per-proyecto. `handleTransferStatus` devuelve activo para cualquier `Phase` en `transfers[id]` (no filtra `push`); `handlePullStatus` sÃƒÂ­ filtra `pull`. `TransferState` es una sola entrada por `rpID`, no por source/direcciÃƒÂ³n; no hay name/source/origin/destination/server/project owner fields mÃƒÂ¡s allÃƒÂ¡ de `project_name` para remote projects. `parking-view.js`, `renderParkingEntry`, `parkingForProject`, `findParkingEntry`, `renderPendingInboxEntries`, `renderParking`, `renderServerDashboard`, `renderServerDashboardState`, `renderPendingProjectShares`, `renderPendingSharesInConexiones`, `renderPendingShares` no son necesariamente progreso de bytes. 

   **Requisito:** matriz por origen/destino (proyecto local directo; colaborador remoto push/pull; servidor alojado; servidorÃ¢â€ â€™owner; ownerÃ¢â€ â€™servidor; bridge; inbox/parking; webdav; `/api/sync/*`; `/api/remote-projects/*`; `/api/bridge/*`; `/api/sync/push-to-server`; `/api/sync/inbox`; `/api/parking`; `/api/remote-projects/incoming`; `/api/remote-projects/backups/download`; `/api/remote-projects/incoming/download`; `/api/files`; `/api/sync/file`; `/api/sync/upload`; `download`; `upload`; `push`; `pull`; `send`; `receive`; `restore`; `delete copy`; etc.) y por tipo de transferencia (subida/carga `push`/`upload`/`send`; bajada `pull`/`download`/`receive`; incoming; outgoing; server; bridge; staged; parked; pending; hosted; local). **Una subida de archivos debe verse**, no solo subidas `push` chunked si hay otros caminos; **cualquier transferencia hecha en o desde servidor debe verse**, no solo remote projects del modo directo. 

   **ImplementaciÃƒÂ³n:** reutilizar `transferStore` + `renderTransferPanelState` + `renderTransferToastState` + `renderConnectionBlocksState` + `buildTransferRows` + `renderTransferPanelRow` + `formatSpeed` + `renderRetry` + `renderCancelButton`; no panel ni cola paralela. Si hace falta, extender `TransferState`, `buildTransferRows`, `ReportTransfer`, `handleTransferStatus`, `handlePullStatus` con `source`, `direction`, `phase`, `transport`, `project_name`, `origin`, `destination`, `server`, `id`, `kind`, `session_id`, `staged`, `parked`, `real ack`; emitir eventos `ReportTransfer`/progreso reales en puntos de entrada/salida server + bridge + parking + parkingÃ¢â€ â€™applied + remote push/pull + file upload/download + `httpChunkTransport` + `scanProjectTree` si corresponde. No inventar bytes/success; mostrar `iniciando`, `subiendo`, `bajando`, `reintentando`, `fallido`, `completado`, `parked`, `applied`, etc. sÃƒÂ³lo con evidencia real (INV-12). No confundir `parked` con `applied`, `subida` con `aprobaciÃƒÂ³n`, `proyecto en servidor` con `cambio aprobado`. 

   **AdemÃƒÂ¡s cerrar restos verificados de Fase 24.5:** revisar `24.5-VERIFICATION.md`, `24.5-GAP-PLAN.md`, `24.5-REVIEW-DISPOSITION.md`, `24.5-REVIEW-FIX.md`, `docs/internal/TRANSFER-UX-NOTES.md`, `docs/internal/MANUAL-TASKS.md`, `transfer-panel.js`, `transfer-actions.js`, `transfer-panel-review-fixes.test.ts`, `transfer-panel-gate.test.ts`, `transfer-panel.test.ts`, `api-timeout.test.ts`, `changes.js`, progreso por proyecto, `renderConnectionBlocks`, `renderConnectionBlocksState`, `renderTransferToast`, `showTransferToast`, `hideTransferToast`, `settleTransfer`, `trackBackgroundSync`, `pushResponseIndicatesCompletion`, `fetchWithTimeout(timeout=0)`, `push`/`pull` remotos `timeout:0`, `POST` push sin timeout / conexiÃƒÂ³n interrumpida durante upload, `POST` de push sin timeout, `dismissed`, `retry`, `cancel`, `download`, `restore`, `delete`, `active`, `inProgress`, `retry`, `transferDismissed`. Las 5 verificaciones humanas ya listadas (transferencia real grande ~16 GB; teclado+lector; mÃƒÂ³vil+contraste; reduced-motion; velocidad/estado real) siguen, pero el bug concreto exige test E2E/real con **subida** + **servidor** + **modo directo** + **progreso inicial** + **sin inventar ÃƒÂ©xito**. No reabrir lo ya cerrado verificado; cerrar restos abiertos. INV-12/13 + UAT humana si no puede automatizarse. 

4. **Feature: aviso antes de cerrar con transferencias en curso:** la aplicaciÃƒÂ³n debe lanzar un aviso antes de cerrar si hay una descarga o carga en curso, para permitir interrumpirla. Detectar transferencias activas desde `transferStore` / push+pull `/api/remote-projects/{id}/...`, `queryTransferStatus`, `buildTransferRows`, `resolveRowStatus`, `active`, `phase`, `bytes`, `total`, `started`, `updated`, `subiendo`, `bajando`, `reintentando`, etc.; distinguir subidas/descargas; no bloquear cierre por `parked`/`applied`/`rejected`/`expired`, ni por `completado`/`fallido`/`dismissed`; no contar meramente `Ocultar aviso`. Al confirmar cierre, permitir interrumpir la transferencia en curso (cancelaciÃƒÂ³n real por transferencia: verificar `handleParkingCancel`, `handleBridgePushCancel`, `handleUpload*`, `cancelParkingEntry`, `/api/parking/cancel`, `/api/bridge/push/cancel`, `/api/bridge/push` cancelaciÃƒÂ³n remota si existe, `/api/sync/upload/*`, `/api/remote-projects/push/cancel` si se registra; no inventar cancelaciÃƒÂ³n que backend no soporta) o al menos abortar peticiÃƒÂ³n local + informar honestamente si backend sigue; mostrar aviso en espaÃƒÂ±ol, confirmaciÃƒÂ³n explÃƒÂ­cita, no toast de ÃƒÂ©xito. Cubrir `beforeunload`, `pagehide`, `window.close`, `handleAppClose`, `/api/app/close`, cierre de app/navegador, tray/windows app close si aplica; decidir `beforeunload` nativo + `ConfirmationModal` propio vs guard backend; no hacer toast si usuario cancela; no inventar cancelaciÃƒÂ³n que backend no soporta.
5. **Bug: creaciÃƒÂ³n lenta de proyecto queda atrapada por error de conexiÃƒÂ³n:** Al crear un proyecto, si tarda mÃƒÂ¡s de lo esperado en recolectar los archivos del mismo, genera un error de conexiÃƒÂ³n, aunque luego el proyecto genere bien; no parece querer salir de la ventana de generaciÃƒÂ³n de proyecto. Causa inicial confirmada en cÃƒÂ³digo: `createProject()` (`web/static/app.js`) llama `POST /api/projects` con `api()`, cuyo `API_TIMEOUT_MS` es `30000`; si el servidor no responde en 30s, `AbortController` aborta, `catch` muestra `Error de conexiÃƒÂ³n`, pero `closeModal('create-project-modal')`, limpieza de campos, `markProjectStorageExists(null)`, `loadDashboard()` y `closeModal` solo se ejecutan en `response.ok`. Backend `ProjectsHandler.handleCreate` ya crea la fila de proyecto + membership, luego `scanProjectTree()` recolecta `ComputeManifestCached` sÃƒÂ­ncronamente antes `201`, con errores de `scanProjectTree` marcados fail-soft; el proyecto puede terminar de crearse aunque el cliente ya haya recibido error. `finally` restaura el botÃƒÂ³n `Crear`, pero no reconcilia contra servidor. Reproducir proyecto sobre ÃƒÂ¡rbol grande/recolecciÃƒÂ³n lenta; verificar si `scanProjectTree` sigue despuÃƒÂ©s de abort del cliente; distinguir error real vs timeout. Fix propuesto: `timeout` adecuado sin inventar ÃƒÂ©xito; en timeout/error de red reconciliar `GET /api/projects`, localizar proyecto real creado por `name` + `storage_path` (o respuesta servidor si llega), y si servidor confirma proyecto, cerrar `create-project-modal`, limpiar, refrescar dashboard y mostrar mensaje honesto de creaciÃƒÂ³n lenta; si no confirma, mantener modal con error real. No cerrar por tiempo local sin ack servidor (INV-12); no duplicar proyecto; conservar in-flight guard `btn.disabled`; restaurar siempre `btn`/`CreandoÃ¢â‚¬Â¦`; cubrir test slow-scan eventual success, failure real, abort + reconciliation, `create-project-btn`, modal close. Sin superficie nueva sin borrar/fusionar (INV-18); no aÃƒÂ±adir panel ni endpoint salvo reemplazar flujo existente.

**Requirements:** sin IDs canÃƒÂ³nicos en REQUIREMENTS.md; cobertura por decisiones D-24.9-01..D-24.9-NN de `24.9-CONTEXT.md`. 

**Depends on:** Phase 24.8; Fase 24.5; repara G-24.8-06; relevant INV-12, INV-13, INV-14, INV-18; PRODUCT/INVARIANTS/DELETE revisados. Toca primitiva **Cambio** (+ Parking/Proyecto) y feature de aplicaciÃƒÂ³n; no aÃƒÂ±ade credencial nueva ni estado de cambio nuevo. Si la guardia de cierre exige nuevo estado/endpoint, debe borrar/fusionar superficie o actualizar normativa con razÃƒÂ³n (INV-18).

**Plans:** 15/14 plans complete

Plans:

- [x] 24.9-09-PLAN.md
- [x] 24.9-10-PLAN.md
- [x] 24.9-11-PLAN.md
- [x] 24.9-12-PLAN.md Ã¢â‚¬â€ gap closure: WR-02/IN-01 compound-key cancel/interrupt via row.id + rpId storage (2026-12-12)
- [x] 24.9-13-PLAN.md Ã¢â‚¬â€ gap closure: WR-03 ClearTransferByKey call site + WR-04 compound-key status lookup (2026-12-12)
- [x] 24.9-14-PLAN.md Ã¢â‚¬â€ gap closure: WR-05 reconcileCreatedProject server-error vs unreachable (2026-12-12)
- [x] 24.9-01-PLAN.md Ã¢â‚¬â€ tracer: extract inbox/parking block from app.js into inbox-parking.js; rewire app.js coordination (D-24.9-01/08/10/11/14)
- [x] 24.9-02-PLAN.md Ã¢â‚¬â€ Tailcat direct-mode diagnosis: two-node repro + root cause + failing regression test (D-24.9-03)
- [x] 24.9-03-PLAN.md Ã¢â‚¬â€ extend TransferState + ReportTransferDetailed + transferStore additive keys (D-24.9-04/15/18)
- [x] 24.9-04-PLAN.md Ã¢â‚¬â€ minimal Tailcat fix per diagnosis; regression test GREEN (D-24.9-03)
- [x] 24.9-05-PLAN.md Ã¢â‚¬â€ wire ReportTransferDetailed at real transfer matrix points (backend) (D-24.9-04/18)
- [x] 24.9-06-PLAN.md Ã¢â‚¬â€ transfer rendering extension (ver todo + indeterminado) + close guard with per-transfer cancellation (D-24.9-05/16/17/20/21/22/23/24)
- [x] 24.9-07-PLAN.md Ã¢â‚¬â€ slow project creation: server reconciliation on timeout instead of Error de conexiÃƒÂ³n (D-24.9-06/26/27/28/29/30)
- [x] 24.9-08-PLAN.md Ã¢â‚¬â€ remove/fuse verified dead legacy; regenerate graphify; verify app.js cohesion reduction (D-24.9-01/02/09/10/11)

**Status:** completed (all 8 plans executed; phase ready for verification)

---

### Phase 24.10: app.js desacoplamiento UI/UX Shell (tabs y modales)

**Goal:** Extraer de `app.js` los bloques de UI/UX Shell (tabs de proyecto y modales/diÃƒÂ¡logos) a mÃƒÂ³dulos dedicados, reduciendo el god node de `app.js`. Primera fase de desacoplaciÃƒÂ³n post-24.9. No aÃƒÂ±adir superficie nueva sin borrado/fusiÃƒÂ³n verificada (INV-18).

**Bloques de esta fase:**

- **UI/UX Shell - Tabs de proyecto:** `openProjectTab`, `openRemoteProjectTab`, `closeTab`, `saveTabs`, `loadTabs`, `addTabToBar`, `removeTabFromBar`, `createProjectTabContent`, `createRemoteProjectTabContent`, `renderRemoteProjectTab`, `loadTabData`, `loadProjectExtensionRules`, `switchTab`, `navigateTo`, `loadPageData`. Extraer a `web/static/features/ui/app-tabs.js`.
- **UI/UX Shell - Modales y diÃƒÂ¡logos:** `showProfileModal`, `bindDialogClose`, `handleDialogBackdropClick`, `toggleMobileUserMenu`, `closeMobileUserMenu`, `handleMobileUserMenuClose`, `getCurrentUserName`, `updateUserDisplay`, `showCreateProjectModal`, `setupProjectStoragePicker`, `markProjectStorageExists`. Extraer a `web/static/features/ui/app-modals.js`.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona.
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- No aÃƒÂ±adir credenciales, estados de cambio, transportes o colas paralelas.
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.
- Cada plano toca `app.js` Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano).

**Depends on:** Phase 24.9 completada (ejecutada y verificada).

- [x] 24.10-01-PLAN.md Ã¢â‚¬â€ tabs de proyecto y navegaciÃƒÂ³n Ã¢â€ â€™ `features/ui/app-tabs.js`
- [x] 24.10-02-PLAN.md Ã¢â‚¬â€ modales y diÃƒÂ¡logos ligeros Ã¢â€ â€™ `features/ui/app-modals.js`
- [x] 24.10-03-PLAN.md Ã¢â‚¬â€ dashboard servidor Ã¢â€ â€™ `features/server/server-dashboard.js`
- [x] 24.10-04-PLAN.md Ã¢â‚¬â€ autenticaciÃƒÂ³n/sesiÃƒÂ³n Ã¢â€ â€™ `features/auth/auth-session.js`
- [x] 24.10-05-PLAN.md Ã¢â‚¬â€ gap closure G-01: modales de proyecto/proyecto remoto Ã¢â€ â€™ `features/ui/app-modals.js`

**Status:** completed (5 planes ejecutados; verificaciÃƒÂ³n 18/18 passed Ã¢â‚¬â€ `24.10-VERIFICATION.md`, threats open 0)

---

### Phase 24.11: app.js servidor - dashboard y conexiones

**Goal:** Extraer de `app.js` la lÃƒÂ³gica de dashboard y panel de servidor a mÃƒÂ³dulos dedicados en `web/static/features/server/`, continuando la desacoplaciÃƒÂ³n iniciada en 24.10. No aÃƒÂ±adir superficie nueva sin borrado/fusiÃƒÂ³n verificada (INV-18).

**Bloques de esta fase:**

- **Dashboard completo:** `renderConnectionBlocks`, `renderConnectionBlocksState`, `loadServerDashboard`, `loadServerDataFolder` Ã¢â€ â€™ `web/static/features/server/server-dashboard.js` (plan 24.11-01). Nota: `renderServerDashboardState` ya extraÃƒÂ­do en 24.10-03; `renderServerDashboard` nunca existiÃƒÂ³ como funciÃƒÂ³n separada.
- **Modo y alta de servidor:** `setServerMode`, `syncServerMode`, `probeServerHealth`, `parseServerShareLink`, `setupServerPathPicker`, `showAddServerModal`, `addServerFromLink` Ã¢â€ â€™ `web/static/features/server/server-connections.js` (nuevo, plan 24.11-02). Nota: `serverPanelForbidden/Allowed`, `toggleClientSurfaces`, `updateServerModeUI` ya extraÃƒÂ­dos en 24.10-03; `decideJoinMode` ya vivÃƒÂ­a en `join-mode-check.js`.
- **Compartir/enviar a servidor:** toggle por proyecto, revoke, enlaces de shares y flujo send/confirm/poll Ã¢â€ â€™ `web/static/features/server/server-share.js` (nuevo, plan 24.11-03).

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona.
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- No aÃƒÂ±adir credenciales, estados de cambio, transportes o colas paralelas.
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.
- Cada plano toca `app.js` Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano).

**Depends on:** Phase 24.10 completada.
**Status:** planned

---

### Phase 24.12: app.js transfer/sync - desacoplamiento transferencias

**Goal:** Extraer de `app.js` la lÃƒÂ³gica de transferencias y sincronizaciÃƒÂ³n a mÃƒÂ³dulos dedicados en `web/static/features/sync/`, continuando la desacoplaciÃƒÂ³n iniciada en 24.10 y 24.11. No aÃƒÂ±adir superficie nueva sin borrado/fusiÃƒÂ³n verificada (INV-18).

**Bloques de esta fase:**

- **Transfer actions:** `transferActionDeps`, `pushRemoteChanges`, `pullRemoteChanges`, `restoreBackup`, `downloadBackup`, `deleteBackup`. Extraer a `web/static/features/sync/transfer-actions.js`.
- **Transfer rendering/polling:** `inboxParkingDeps`, `renderPendingInboxEntries`, `startInboxPolling`, `startParkingInTransitPolling`, `openPendingPanel`, `closePendingPanel`, `openParkingPanel`. Extraer a mÃƒÂ³dulo dedicado en `web/static/features/sync/`.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona.
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- No aÃƒÂ±adir credenciales, estados de cambio, transportes o colas paralelas.
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.
- Cada plano toca `app.js` Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano).

**Plans:** 2/2 plans complete

Plans:
**Wave 1**

- [x] 24.12-01-PLAN.md Ã¢â‚¬â€ Bloque 1: helpers restantes de transferencias a transfer-actions.js + transfer-actions.test.ts (Wave 0)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.12-02-PLAN.md Ã¢â‚¬â€ Bloque 2: badge del inbox a inbox-parking.js, WR-01 getters, pins de polling y gate de migraciÃƒÂ³n

**Depends on:** Phase 24.11 completada.
**Status:** planned

---

### Phase 24.13: app.js auth/session - desacoplamiento autenticaciÃƒÂ³n

**Goal:** Extraer de `app.js` las funciones de autenticaciÃƒÂ³n y sesiÃƒÂ³n a un mÃƒÂ³dulo dedicado en `web/static/features/auth/`, completando la desacoplaciÃƒÂ³n de `app.js` iniciada en 24.10, 24.11 y 24.12. Tras esta fase, `app.js` deberÃƒÂ­a quedar como shell de arranque mÃƒÂ­nimo (imports + coordinaciÃƒÂ³n + `window.*` estrictamente necesario para compatibilidad). No aÃƒÂ±adir superficie nueva sin borrado/fusiÃƒÂ³n verificada (INV-18).

**Bloques de esta fase:**

- **Auth y sesiÃƒÂ³n:** `checkAuth`, `logout`, `getAuthHeader`, `updateUserDisplay`. Extraer a `web/static/features/auth/auth-session.js`.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona.
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- No aÃƒÂ±adir credenciales, estados de cambio, transportes o colas paralelas.
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.
- Cada plano toca `app.js` Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano).

**Depends on:** Phase 24.12 completada.
**Status:** planned

---

### Phase 24.14: app.js shell bootstrap - adelgazamiento total

**Goal:** Cerrar la desacoplaciÃƒÂ³n de `app.js` iniciada en 24.10Ã¢â‚¬â€œ24.13 dejando el fichero como bootstrap puro (imports + init + polling + activaciÃƒÂ³n del registro `data-action`), tras retirar la regla de compatibilidad heredada (Ã‚Â«extraer cuerpos conservando wrappers y `window.*` para handlers inlineÃ‚Â») Ã¢â‚¬â€ hoy obsoleta: `index.html` no tiene handlers inline (0) y la delegaciÃƒÂ³n `data-action` ya existe. Objetivo medible de salida: `app.js` <600 lÃƒÂ­neas, <25 funciones top-level, `window.*`=0, `onclick=`=0 (fuera de `dist/`), una sola definiciÃƒÂ³n de `api` y de `escapeHtml`, con ratchet decreciente en tests que solo pueda bajar. Sin superficie nueva (INV-18): cada plano nombra la superficie que borra o fusiona.

**Bloques de esta fase:**

- **Habilitadores core + data-action:** unificar `api` (hoy `api()` local en `app.js` convive con `core/api.ts`) y `escapeHtml` (5 definiciones) en `core/`; migrar los 42 `onclick=` de templates JS a `data-action` registrado por el mÃƒÂ³dulo de cada feature; partir el registro central (`dispatchDomEvent`, `app.js:611-1128`) por feature.
- **Dominios restantes:** extraer los cuerpos que quedan en `app.js` por dominio (explorador de archivos, network/readiness, contactos/usuarios, proyectos/tabs/dashboard, render del panel de transferencias, decisiÃƒÂ³n/conflicto/miembros/papelera), cada uno a su mÃƒÂ³dulo en `features/`, sin dejar wrapper en `app.js`.
- **Barrido de compatibilidad:** borrar los wrappers finos y *deps bags* (~43, `*_Deps()`), las asignaciones `window.*` (~180) y el acoplamiento inverso (mÃƒÂ³dulos que llaman a `window.loadDashboard()` y similares), sustituido por el bus de eventos del core.
- **Ratchet anti-regresiÃƒÂ³n:** test Vitest de presupuesto sobre `app.js` (lÃƒÂ­neas, funciones top-level, `window.*`, `onclick=`) inicializado en la baseline post-24.13 (10.414 lÃƒÂ­neas / 346 funciones / 172 `window.*` / 66 `on*=`) y decreciente por plano; congelaciÃƒÂ³n: ninguna funciÃƒÂ³n nueva entra en `app.js`.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona en cada plano.
- INV-13: si un botÃƒÂ³n se renderiza, funciona; el barrido final se verifica con smoke E2E de botones visibles.
- INV-12: cero cambios semÃƒÂ¡nticos en toasts/acks durante la migraciÃƒÂ³n (mismo texto, mismo momento: solo tras ack).
- No renombrar estados de cambio (`draft/parked/applied/rejected/expired`; `approved` es estado de miembro). Sin credenciales, transportes ni colas nuevas.
- Preservar el escape en cada frontera `innerHTML` al unificar `escapeHtml` (frontera XSS: ni una definiciÃƒÂ³n menos segura).
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano. UI en espaÃƒÂ±ol; cÃƒÂ³digo/comentarios en inglÃƒÂ©s.
- Cada plano toca `app.js` Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano), igual que 24.10Ã¢â‚¬â€œ24.13.

**Depends on:** Phase 24.13 completada.
**Plans:** 7/7 plans complete (secuenciales, una onda por plano Ã¢â‚¬â€ todos tocan `app.js`)
Plans:
**Wave 1**

- [x] 24.14-01-PLAN.md Ã¢â‚¬â€ Tracer habilitadores: ratchet Wave 0 en rojo + `apiRaw` verbatim en core (rename mecÃƒÂ¡nico) + `escapeHtml` ÃƒÂºnica completa

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.14-02-PLAN.md Ã¢â‚¬â€ Mecanismo `delegateActions` (guarda checkbox verbatim) + `app-state.js` + dominio files tracer

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 24.14-03-PLAN.md Ã¢â‚¬â€ Projects/tabs/dashboard: `app-tabs.js` a 0 inline, puentes CustomEvent mÃƒÂ­nimos a changes

**Wave 4** *(blocked on Wave 3 completion)*

- [x] 24.14-04-PLAN.md Ã¢â‚¬â€ Network/readiness/TLS + contactos/usuarios; `authDeps` muere con el cuerpo refactorizado a imports

**Wave 5** *(blocked on Wave 4 completion)*

- [x] 24.14-05-PLAN.md Ã¢â‚¬â€ Panel de transferencias (incl. `onCancel` verbatim) + guardia de cierre sin global

**Wave 6** *(blocked on Wave 5 completion)*

- [x] 24.14-06-PLAN.md Ã¢â‚¬â€ Resto de dominios + puentes cross-bundle solo-DOM + humo E2E (tarea escalonada 1a/1b)

**Wave 7** *(blocked on Wave 6 completion)*

- [x] 24.14-07-PLAN.md Ã¢â‚¬â€ Bootstrap final <600/<25 + `checkpoint:decision` Ã¢â€ â€™ barrido `window.*`=0 + spec E2E sustituido

**Status:** planned

---

### Phase 24.15: Transferencias visibles de extremo a extremo (cierre de 24.5/24.9) (INSERTED)

**Goal:** Toda transferencia real (push/pull, directa o en modo servidor, manual o de fondo/autosync) se ve en la interfaz desde que empieza, con progreso y, si falla, con la causa legible. Cierra lo pendiente de 24.5/24.9 confirmado en UAT 2026-12-13: (1) las subidas en modo directo no aparecen en el panel (solo llegan el aviso/toast); (2) las bajadas no muestran progreso hasta recargar la pÃƒÂ¡gina y, al fallar, la fila amontona Ã‚Â«No se puede interrumpir esta transferencia desde aquÃƒÂ­Ã‚Â» + Ã‚Â«Ocultar avisoÃ‚Â» + Ã‚Â«EliminarÃ‚Â» + Ã‚Â«fallidoÃ‚Â» sin la causa (INV-12/13).

**Causa tÃƒÂ©cnica confirmada en cÃƒÂ³digo:** el frontend solo hace polling de los ids ya presentes en `transferStore`; esos ids entran ÃƒÂºnicamente en el seed de arranque (`seedTransferPollingFromRemoteProjects`, una vez en `app.js`) o al disparar la acciÃƒÂ³n en la misma sesiÃƒÂ³n. Un id resuelto como inactivo sale del conjunto y nunca se vuelve a consultar Ã¢â‚¬â€ por eso al recargar Ã‚Â«apareceÃ‚Â». Agravantes backend: un ÃƒÂºnico `TransferState` por rpID compartido push/pull que se sobrescribe, y caminos no-chunked sin reporte de progreso.

**Requirements**: D-24.15-01, D-24.15-02, D-24.15-03, INV-12, INV-13, INV-18 (cobertura por decisiones en `24.15-CONTEXT.md`)
**Depends on:** Phase 24.14
**Plans:** 3/3 plans executed + 4/4 gap-closure plans (24.15-04..07) + 3/3 second-round gap plans (24.15-08..10) executed (2026-12-14); re-verified 46/46 human_needed; third-round gap plans (24.15-14..15) executed (2026-12-15). Cerrada por decision del owner el 2026-12-16 (ver Status)

Plans:

**Wave 1**

- [x] 24.15-01-PLAN.md Ã¢â‚¬â€ Tracer D-24.15-01: timer ÃƒÂºnico vivo tras el primer seed + resembrado cada 20 ciclos (10 s) con sonda sin reset y anti-resurrecciÃƒÂ³n; transferencia de fondo visible sin recargar (rojoÃ¢â€ â€™verde)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 24.15-02-PLAN.md Ã¢â‚¬â€ Causa durable de fondo: `sync_pull_failed` con `eventPrincipal` en autoSyncSweep, autoSyncOne y pullBridgeMirrors (casos loop-driven en activity/presence tests); sin endpoint ni campo nuevo

**Wave 3** *(blocked on Wave 1 + Wave 2 completion)*

- [x] 24.15-03-PLAN.md Ã¢â‚¬â€ Fila fallida legible D-24.15-03 (nombre + causa honesta + una acciÃƒÂ³n primaria) con la poda nombrada INV-18 (Eliminar-en-fallido y motivos terminales retirados)

**Gap closure (UAT 2026-12-14, 7 gaps diagnosticados en `24.15-UAT.md`)**

**Wave 1 (gap closure)**

- [x] 24.15-04-PLAN.md Ã¢â‚¬â€ NÃƒÂºcleo receptor: clave compuesta rpID|source|direction|session_id + lectura direction-aware en transfer.go, reporte en vivo con rpID resuelto y clear/TTL en sync/upload/inbox/bridge (G-24.15-2, G-24.15-3d, G-24.15-3e backend)
- [x] 24.15-06-PLAN.md Ã¢â‚¬â€ Identidad: discriminador own-register vs unido (local_path vacÃƒÂ­o + server_url) en dashboard y toggle En servidor; own-register solo tras aceptaciÃƒÂ³n real (G-24.15-3a, G-24.15-3c)

**Wave 2** *(blocked on 24.15-04 completion; sync.go es compartido)*

- [x] 24.15-05-PLAN.md Ã¢â‚¬â€ Panel: resolveRowStatus consume resolvedStatus y acepta *_received; direcciÃƒÂ³n desde el reporte vivo; semilla con /api/projects para proyectos locales alojados (G-24.15-3b, G-24.15-3d, G-24.15-3e frontend)
- [x] 24.15-07-PLAN.md Ã¢â‚¬â€ member_added: MarkInboxDelivered tras servir al propietario por pull, mismo patrÃƒÂ³n que collaborator_changes (G-24.15-3f)

**Segunda ronda de gaps (re-UAT 2026-12-14, gaps G-24.15-4AÃ¢â‚¬â€œ4E diagnosticados en `.planning/debug/uat-rerun-*.md`)**

- [x] 24.15-08-PLAN.md Ã¢â‚¬â€ Panel/direcciÃƒÂ³n: filas por direcciÃƒÂ³n en tick (claves compuestas) + auto-retiro de completadas (fallidas manuales, INV-12); reportes de receptor bajo el projectID verificado (fuera resolve polimÃƒÂ³rfico); custodio visible para server_admin (`ListAllProjects` acotado) (G-24.15-4D + re-ejecuciÃƒÂ³n tests 2/3)
- [x] 24.15-09-PLAN.md Ã¢â‚¬â€ Hosted: serve+ack de member_added al propietario hosted (resolver DID fail-closed sobre proyecto sintÃƒÂ©tico OwnerID=0); pull solo-diferido own-register con fallback de credenciales; hosted_confirmed completo (emisiÃƒÂ³n en todo accept que completa hosting + reconciliaciÃƒÂ³n en pull + flag own_register con la forma proyeserverrr; integridad namespace-aware) (G-24.15-4C, G-24.15-4E)
- [x] 24.15-10-PLAN.md Ã¢â‚¬â€ LAN/raÃƒÂ­z: cura de IP stale en filas sin Tailcat (race desacoplada, direcciÃƒÂ³n ganadora persistida, firewall exe+puerto re-asegurado) y raÃƒÂ­z de datos determinista vÃƒÂ­a os.Executable() como hardening (evidencia degradÃƒÂ³ B1) (G-24.15-4A, G-24.15-4B)

**Tercera ronda de gaps (contraste con el anÃƒÂ¡lisis de Claude, 2026-12-15)**

- [x] 24.15-14-PLAN.md Ã¢â‚¬â€ Identidad global de proyecto: UUID estable en proyectos y filas remotas (migraciones append-only v64+v65), claves hosted/usuario/cachÃƒÂ©/`aud` por identidad global y reconexiÃƒÂ³n fail-closed (G-24.15-5A)
- [x] 24.15-15-PLAN.md Ã¢â‚¬â€ Log de denegaciones 401/403 sin secretos (respuestas byte-idÃƒÂ©nticas), pins de espejo/papelera/ÃƒÂ³rdenes diferidas y texto normativo del espejo (G-24.15-5B)

**Status: CERRADA por decision del owner el 2026-12-16.** Segunda ronda ejecutada y re-verificada 2026-12-14 Ã¢â‚¬â€ `24.15-VERIFICATION.md` human_needed 46/46 en cÃƒÂ³digo (commit `232fe65`; npm test 1034/1034; los 5 fallos preexistentes de fixtures siguen idÃƒÂ©nticos y clasificados como deuda ajena). Tercera ronda ejecutada 2026-12-15 (`c4db26d`..`3d22194`; sets dirigidos idÃƒÂ©nticos a baseline en worktrees limpios; exe reconstruido, build anterior invalidada), mas las quick tasks posteriores de identidad/revocacion/sentenciador y la higiene de release qt8 (`6c1ea5e`, clon limpio verde 81 ficheros/1073 tests). La UAT humana tests 2Ã¢â‚¬â€œ4 de `24.15-UAT.md` (incl. receta close/reopen de 4B) queda DIFERIDA Ã¢â‚¬â€ no aprobada ni pasada en silencio: si reaparece un sintoma, se atiende en la rebanada que lo provoque, sin reabrir la fase. La fase siguiente es la 24.16.

---

### Phase 24.16: Paquetes de escritorio con doble clic Ã¢â‚¬â€ macOS primero, Linux AppImage (INSERTED)

**Goal:** Que la aplicaciÃƒÂ³n se abra con doble clic en macOS y Linux, sin terminal. Hoy la release `beta-0.2.2` compila en las tres plataformas, pero el paquete para personas es un `.tar.gz` con el binario pelado (vÃƒÂ­a soportada: `./espejosync` en terminal). Objetivo con fecha: **app Mac usable el miÃƒÂ©rcoles/jueves 16-17 dic 2026** (decisiÃƒÂ³n del owner, 2026-12-15).

**Alcance mÃƒÂ­nimo:** macOS `EspejoSync.app` en `.dmg` (arrastrar a Aplicaciones y doble clic), distribuida ademÃƒÂ¡s como cask en el tap del owner `MustangXPress7/homebrew-tap` (`brew install --cask mustangxpress7/tap/espejosync`); el owner no tiene certificado Apple Developer (2026-12-15), asÃƒÂ­ que firma ad-hoc y sin notarizaciÃƒÂ³n en esta fase Ã¢â‚¬â€ nunca afirmarla sin tenerla (INV-12); datos fuera del paquete (`~/Library/Application Support/EspejoSync`), nunca dentro del bundle; actualizador consciente del paquete (actualiza el paquete completo o se niega con guÃƒÂ­a honesta; en Mac, el canal es `brew upgrade --cask`). Linux AppImage con `.desktop` como segunda rebanada de la misma fase, sin bloquear la entrega Mac. El `.tar.gz` y el binario crudo quedan como formato avanzado/servidor y payload del actualizador Ã¢â‚¬â€ esa es la fusiÃƒÂ³n que nombra INV-18. Helpers nativos Unix de `cloudflared`/`frpc`: fuera de alcance (deuda previa registrada; `frps` ya es nativo). Detalle y decisiones D-24.16-01..07 en `24.16-CONTEXT.md`. Esta fase adelanta solo el mÃƒÂ­nimo de escritorio de la fase 26 post-beta; no la sustituye.

**Requirements**: D-24.16-01, D-24.16-02, D-24.16-03, D-24.16-04, D-24.16-05, D-24.16-06, D-24.16-07, INV-12, INV-18 (cobertura por decisiones en `24.16-CONTEXT.md`)
**Depends on:** Phase 24.15 (base: release `beta-0.2.2`)
**Plans:** 4/4 plans executed (tracer-first) + `24.16-RESEARCH.md` + `24.16-VALIDATION.md` Ã¢â‚¬â€ planificados 2026-12-15, verificados por plan-checker (PASS tras 2 revisiones; commits `6001aa5`, `c92e5dc`, `28ab277`)

Plans:

**Wave 1**

- [x] 24.16-01-PLAN.md Ã¢â‚¬â€ Tracer Mac + CI: detecciÃƒÂ³n pura de raÃƒÂ­z por plataforma + fix de boot en `main.go` + tests TDD; bundle `.app` Ã¢â€ â€™ `codesign --sign -` Ã¢â€ â€™ `.dmg`Ãƒâ€”2 en `build-macos` con smoke (DB bajo Application Support, cero escrituras en el bundle); skip-set doble en el manifest; publicaciÃƒÂ³n con tag `beta-0.2.3`; UAT en Mac real DEFERRED-POST-RELEASE (betatesters), sin bloquear el cierre por compilacion

**Wave 2** *(blocked on 24.16-01; 02 y 03 en paralelo entre sÃƒÂ­ Ã¢â‚¬â€ tap vs este repo, sin solape de ficheros)*

- [x] 24.16-02-PLAN.md Ã¢â‚¬â€ Cask `espejosync` en el tap `MustangXPress7/homebrew-tap` (repo separado): authoring + bump manual de version/sha256; audit/`brew install/upgrade --cask` en Mac real DEFERRED-POST-RELEASE (betatesters), sin bloquear el cierre
- [x] 24.16-03-PLAN.md Ã¢â‚¬â€ Gate del actualizador: `packagedInstall()` + rechazo honesto en `Apply` con guÃƒÂ­a a `brew upgrade --cask` (cero endpoints nuevos)

**Wave 3** *(blocked on 24.16-01 + 24.16-03; `release.yml` compartido)*

- [x] 24.16-04-PLAN.md Ã¢â‚¬â€ Linux AppImage amd64 (arm64 solo si entra sin plumbing extra; appimagetool pineado) + seam `$APPIMAGE` en autostart; UAT en Linux real DEFERRED-POST-RELEASE (betatesters amd64/arm64), sin bloquear el cierre

**Status: CERRADA por decision del owner el 2026-12-16.** Planes 01-04 ejecutados; publicacion `beta-0.2.3` realizada (tag `2ace615`, run `49741395626` en verde tras reintento por ENOSPC en darwin/arm64; release con 26 assets, manifest de 5 payloads exactos y notas con Ã‚Â«Cambios respecto a beta-0.2.2Ã‚Â»); cask bumpeado en el tap (`8ec8878`, digests byte-exactos vs SHA256SUMS+sidecars); seguridad SECURED 8/8 (T-24.16-04 cerrado). Verificacion final `human_needed` 14/17 sin fallos: la UAT de dispositivo (items 2-5 de `24.16-UAT.md`: doble clic Mac, canal brew completo, dialogo del tray, Linux real) queda DEFERIDA post-release para betatesters, no pasada. Siguiente fase: 24.17.

---

### Phase 24.17: Idioma inglÃƒÂ©s en la interfaz (INSERTED)

**Goal:** Que toda la interfaz sea usable en inglÃƒÂ©s sin restos en espaÃƒÂ±ol en los flujos principales (HTML, strings JS, aria, toasts y errores visibles), con el espaÃƒÂ±ol como idioma por defecto y el inglÃƒÂ©s persistido desde un ajuste existente de Settings. Sin pantalla nueva (INV-18) y con un ÃƒÂºnico mecanismo i18n (diccionarios `es`/`en` con paridad testeada). CÃƒÂ³digo, logs y documentaciÃƒÂ³n del repo no se traducen. Decidida por el owner el 2026-12-15, despuÃƒÂ©s de la 24.16: el empaquetado para Mac era urgente y el idioma no. Detalle y decisiones D-24.17-01..04 en `24.17-CONTEXT.md`; la decisiÃƒÂ³n clave abierta para el plan es cÃƒÂ³mo se localizan los errores `{"error":...}` del backend en espaÃƒÂ±ol.

**Requirements**: D-24.17-01, D-24.17-02, D-24.17-03, D-24.17-04, INV-18 (cobertura por decisiones en `24.17-CONTEXT.md`)
**Depends on:** Phase 24.16
**Plans:** 11 plans (7 original + 4 gap closure)

Plans:

- [ ] 24.17-01-PLAN.md - Tracer: i18n module + persisted language selector (General settings) + gate/index shell localized
- [ ] 24.17-02-PLAN.md - Shared UI sinks + static SPA views (dashboard/actividad/conexion) + server/ui-misc settings + backend error map
- [ ] 24.17-03-PLAN.md - Projects/sync/transfer main-flow JS localization
- [ ] 24.17-04-PLAN.md - Join + network main-flow localization
- [ ] 24.17-05-PLAN.md - Files + users/contacts main-flow localization
- [ ] 24.17-06-PLAN.md - Auth/shell + shared UI helper localization
- [ ] 24.17-07-PLAN.md - i18n audit script + full verification gates
- [x] 24.17-08-PLAN.md - Gap closure: fix 49 Vitest failures from i18n localization drift (tests/fixtures to localized contract, alerts-view tTime bug)
- [x] 24.17-09-PLAN.md - Gap closure: burn down projects/sync allowlist (projects-dashboard, changes, sync-actions, transfer-panel, transfer-panel-actions)
- [x] 24.17-10-PLAN.md - Gap closure: burn down server/ui/users allowlist + resolve narrow `no tiene archivos` entry
- [x] 24.17-11-PLAN.md - Gap closure: EN/ES manual UAT checklist + evidence path
- [x] 24.17-12-PLAN.md - Gap closure: remaining main-flow i18n wiring/keys reported in manual review
- [x] 24.17-13-PLAN.md - Gap closure: remaining reported changes/connection/contacts/extension-rules i18n leftovers

**Status:** executed (2026-12-17) - 13 plans complete (01-07 main-flow localization, 08-13 gap closure). Human UAT pending (24.17-UAT.md).

---

### Phase 24.18: Poda FRPC/Cloudflare, limpieza de bugs/caminos viejos y revisi?n Docker (INSERTED)

**Goal:** Reducir ruido y riesgo quitando del binario/superficie FRPC/Cloudflare y restos de t?neles retirados (integraci?n completa aplazada a la fase de servidor), revisar bugs restantes y caminos viejos para podarlos/fusionarlos, y revisar el port/config de Docker de paso. Al terminar, volver a 24.17 para cierre de gaps i18n (tests/UAT/allowlist) con evidencia limpia.

**Requirements**: TBD (poda alineada con `docs/internal/DELETE.md` + INV-18; revisar `PRODUCT.md`/`INVARIANTS.md` al planificar)
**Depends on:** Phase 24.17
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 24.18 to break down)

**Context:** `.planning/phases/24.18-poda-frpc-cloudflare-bugs-docker/24.18-CONTEXT.md` (capturado 2026-12-16, owner)

---

### Phase 24.19: Experiencia de trabajo con media (INSERTED)

**Goal:** Mejorar la experiencia de trabajar con archivos de vÃƒÂ­deo y proyectos de postproducciÃƒÂ³n en EspejoSync, respetando "lectura 24/7, escritura con ÃƒÂ¡rbitro" e INV-18 (sin superficie nueva sin borrado/fusiÃƒÂ³n; no se aÃƒÂ±ade credencial, estado de cambio, transporte ni cola paralela).

**Requirements**: D-24.19-01..D-24.19-NN (cobertura por decisiones en `24.19-CONTEXT.md`)
**Depends on:** Phase 24.18
**Plans:** 8/8 plans complete (24.19-01, 24.19-02, 24.19-03, 24.19-04, 24.19-05, 24.19-06, 24.19-07, 24.19-08)

**Plans:**

**Wave 1**

- [x] 24.19-01-PLAN.md Ã¢â‚¬â€ Watcher de cambios locales: detecciÃƒÂ³n de ficheros en el espacio de trabajo, cambios "listos para enviar" sin envÃƒÂ­o automÃƒÂ¡tico (el usuario pulsa el botÃƒÂ³n). Fusionar con `AutoSyncLoop` existente (hoy pull-only) en un ÃƒÂºnico bucle de detecciÃƒÂ³n local + pull; sin nueva cola, sin endpoint nuevo, sin envÃƒÂ­o automÃƒÂ¡tico (respeto a custodia / INV-04). **Completado 2026-12-19** Ã¢â‚¬â€ `24.19-01-SUMMARY.md`; commits `5ff129f`..`7e12c83`; watcher Go puro + contador desde `/local-changes` + E2E sin envÃƒÂ­o.

- [x] 24.19-02-PLAN.md Ã¢â‚¬â€ Comprobar medios faltantes antes del push (parseo .prproj/.fcpxml/.kdenlive + aviso UI). **Completado 2026-12-19** Ã¢â‚¬â€ 24.19-02-SUMMARY.md; commits `ab4d020`, `f7d1ac2`, `97bc866`.

- [x] 24.19-03-PLAN.md Ã¢â‚¬â€ Nota al enviar y nota al rechazar: campo de nota/metadata en el cambio al enviarse, reutilizando el mismo campo de motivo del rechazo que ya exige INV-07 (no es estado nuevo, es ampliaciÃƒÂ³n de la misma superficie). **Completado 2026-12-19** Ã¢â‚¬â€ `24.19-03-SUMMARY.md`; commits `e7abaed`, `89391fc`, `c5c7f06`, `56d1395`, `4ff6904`, `2ed7733`.

- [x] 24.19-04-PLAN.md Ã¢â‚¬â€ Exclusiones por carpeta y patrÃƒÂ³n con escaneo masivo de extensiones: escanear todas las extensiones presentes en el proyecto, generar una lista, y que el usuario ajuste cÃƒÂ³modamente las opciones (persistente/proyecto/recurso/ignorar) que deben cumplir los archivos. Mismo endpoint de reglas de extensiÃƒÂ³n existentes (23.19-03); sin superficie nueva. Plantillas por programa (cachÃƒÂ©s de Adobe, `Thumbs.db`, `.DS_Store`, `~$*`). **Aplazado:** "blacklist" o reglas especÃƒÂ­ficas por colaborador (no entra en esta fase; queda para decisiÃƒÂ³n posterior). **Completado 2026-12-19** ? `24.19-04-SUMMARY.md`; commits `22c011f`..`9ed3253`; view=scan en endpoint existente + UI Reglas con contador/selector/bulk/plantilla Adobe + patrones por defecto en manifest/watcher.

- [x] 24.19-05-PLAN.md Ã¢â‚¬â€ Arreglo `internal/sync/diff.go` (algoritmo de Myers): reemplazar el diff de una-lÃƒÂ­nea-por-delante por Myers para que dos lÃƒÂ­neas insertadas al principio no salgan como "reemplazado". Sin superficie de usuario; puede ir tambiÃƒÂ©n en 24.18. **Completado 2026-12-19** â€” `24.19-05-SUMMARY.md`; commits `060b713`, `8b5b44f`; Myers O((N+M)D) con coalescido a replace, firma/forma conservadas.

- [x] 24.19-06-PLAN.md — Abrir archivos y miniaturas en la pestaña del owner: la lista de archivos permite abrir/vista previa; miniaturas ligeras para imagen y vídeo sin ffmpeg. **Completado 2026-12-19** — `24.19-06-SUMMARY.md`; commits `7f53bfa`, `5346431`, `a6fc3d0`.

- [x] 24.19-07-PLAN.md Ã¢â‚¬â€ Snapshots incrementales por hash SHA-256 (content-addressable store): almacÃƒÂ©n de contenido direccionable por hash bajo `data_root/storage/content/<hash>/`. Al guardar una versiÃƒÂ³n (backup/snapshot), se calcula el SHA-256; si el hash ya existe, no se copia el archivo de nuevo, solo se crea una referencia. Las tablas de backups (`local_backups`, `trash_items`) referencian el hash. MigraciÃƒÂ³n de BD para la nueva tabla. Fuera del workflow de review (no es "snapshots automÃƒÂ¡ticos del review" que `DELETE.md:36` retira). Sin estado de cambio nuevo, sin cola nueva.

- [x] 24.19-08-PLAN.md — Restricciones de sincronización por colaborador (vinculado al watcher 24.19-01): el propietario define qué puede sincronizar cada colaborador (extensiones prohibidas, tamaños máximos, carpetas prohibidas). Se evalúa antes de que un cambio pase de `draft` a `parked`. **Completado 2026-12-19** — `24.19-08-SUMMARY.md`; commits `ef6f83a`..`43e8d33`; migración v67 `project_collaborator_rules` + evaluación server-side (push/chunked upload, 403 legible) + UI en reglas del proyecto (endpoint reutilizado) + contador watcher con bloqueados.

---

### Phase 24.20: Reserva de archivos / Lock por colaborador (INSERTED)

**Goal:** Permitir que un colaborador reserve un archivo ("lo estoy editando yo") para evitar conflictos en binarios no fusionables como `.prproj` o `.psd`. Materializado como "estado de cambio reservado" dentro de la polÃƒÂ­tica del proyecto, no como feature nueva de WebDAV.

**Requirements:** D-24.20-01..D-24.20-NN (cobertura por decisiones en `24.20-CONTEXT.md`)
**Depends on:** Phase 24.19
**Plans:** 4/4 plans

**Plans:**

**Wave 1**

- [ ] 24.20-01-PLAN.md Ã¢â‚¬â€ Estado de cambio "reservado": un colaborador puede marcar un archivo como reservado; otros colaboradores ven el aviso pero no pueden sobrescribirlo hasta que se libere. La reserva expira por TTL o al liberar explÃƒÂ­citamente.
- [ ] 24.20-02-PLAN.md Ã¢â‚¬â€ Backend: validar al recibir un push que el archivo destino no estÃƒÂ© reservado por otro colaborador; si lo estÃƒÂ¡, devolver 403 con motivo ("archivo reservado por X, ediciÃƒÂ³n en curso").
- [ ] 24.20-03-PLAN.md Ã¢â‚¬â€ UI: indicador visual de reserva en la lista de archivos del proyecto (candado, nombre del colaborador, tiempo restante). BotÃƒÂ³n "Liberar reserva" para el propietario de la reserva y para el owner del proyecto.
- [ ] 24.20-04-PLAN.md Ã¢â‚¬â€ IntegraciÃƒÂ³n con exclusiones y reglas de proyecto: la reserva respeta las reglas de blacklist por colaborador (24.19-08); no se puede reservar un archivo que un colaborador no tiene permiso para tocar.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n. El lock se implementa como estado/marca dentro de la polÃƒÂ­tica del cambio existente; no se aÃƒÂ±ade credencial, estado de cambio nuevo, transporte ni cola paralela.
- `DELETE.md:38` se actualiza en el mismo PR: el lock deja de estar retirado y pasa a ser "estado de cambio reservado dentro de la polÃƒÂ­tica del proyecto".
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.

---

### Phase 24.21: Cohesión de reglas de extensión: retirar versión por proyecto, madurar la global (INSERTED)

**Goal:** Unificar las reglas de extensión (persistent / proyecto / exclude / include) en una única superficie de aplicación (nivel global, settings `extension_rules`), retirando la versión por proyecto (`project_extension_rules`) que duplica superficie y genera desajuste entre la UI de proyecto y la UI de nodo.

**Requirements:** sin IDs canÃ³nicos en REQUIREMENTS.md; cobertura por decisiones D-24.21-01..D-24.21-NN de `24.21-CONTEXT.md`.

**Depends on:** Phase 24.20

**Plans:** 1/1 plans executed (24.21-01 a 24.21-10)

- [x] 24.21-PLAN.md

**Plans:**

**Wave 1**

- [x] 24.21-01-PLAN.md Ã¢â‚¬â€ Tracer: inventario completo de lecturas/escrituras de `project_extension_rules` y `persistent_resources` en backend y frontend

**Wave 2** *(blocked on Wave 1)*

- [ ] 24.21-02-PLAN.md Ã¢â‚¬â€ Backend: `loadExtensionRulesForScope` lee solo reglas globales (quita merge con `project_extension_rules` y `nodeProjects`)
- [ ] 24.21-03-PLAN.md Ã¢â‚¬â€ Backend: retirar endpoint `view=rules` de `/api/projects/exclusions`
- [ ] 24.21-04-PLAN.md Ã¢â‚¬â€ DB: DROP TABLE `project_extension_rules` en migración nueva; borrar CRUD `GetProjectExtensionRules`/`SetProjectExtensionRule`/`DeleteProjectExtensionRule`/`ReplaceProjectExtensionRules`

**Wave 3** *(blocked on Wave 2)*

- [ ] 24.21-05-PLAN.md Ã¢â‚¬â€ Backend: `client_sync.go` deja de replicar `project_extension_rules` en pull del custodio
- [ ] 24.21-06-PLAN.md Ã¢â‚¬â€ UI: retirar panel "Reglas por extensión" de `detail.js` y CSS muerto de `.ext-rules`

**Wave 4** *(blocked on Wave 3)*

- [ ] 24.21-07-PLAN.md Ã¢â‚¬â€ UI: madurar bloque global en `settings-general` (aceptar `include`/`exclude` además de `persistent`/`project`, labels consistentes)
- [ ] 24.21-08-PLAN.md Ã¢â‚¬â€ Tests: actualizar/borrar tests que usen `project_extension_rules`; añadir prueba de que push usa solo reglas globales

**Wave 5** *(blocked on Wave 4)*

- [ ] 24.21-09-PLAN.md Ã¢â‚¬â€ Documentación: actualizar PRODUCT.md, INVARIANTS.md, DELETE.md, API.md reflejando la retirada de reglas por proyecto
- [ ] 24.21-10-PLAN.md Ã¢â‚¬â€ Gate: `go test ./...`, `npm test`, `npm run build`, `dist/` regenerado, suites verdes

**Reglas aplicables:**

- INV-18: cada superficie retirada se nombra; no se añade superficie sin borrar otra. Aquí se borra la tabla `project_extension_rules`, su endpoint y su UI de proyecto.
- INV-16: aislamiento por proyecto. Las reglas de extensión dejan de ser per-proyecto; el custodio sirve bajo grant válido y las reglas globales aplican uniformemente.
- INV-15: no settings por feature; las reglas globales viven en `settings-general` (ya es así).
- INV-12: toasts solo tras ack real (ya aplica al endpoint global).
- No renombrar estados de cambio (`draft/parked/applied/rejected/expired`).
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.

**Status:** planificado

---

**Items sujetos a decisiÃƒÂ³n del owner (documentados con matiz, no omitidos):**

- **Proxies con ffmpeg:** El owner no quiere meterse con ffmpeg en esta fase. Queda como **seed** para aÃƒÂ±adir en cualquier momento que se pida (no hay plan concreto).
- **Comentarios con cÃƒÂ³digo de tiempo:** Queda como **seed** para aÃƒÂ±adir en cualquier momento que se pida (no hay plan concreto).
- **Webhooks y notificaciones push:** Confirmado como **post-beta** (`DELETE.md:75`). Aparecen en el backlog post-beta (fases 30+), no en la familia 24.

**Reglas aplicables:**

- INV-18: sin superficie nueva sin borrado/fusiÃƒÂ³n; nombrar quÃƒÂ© se elimina o fusiona en cada plan.
- No renombrar estados de cambio (`draft/parked/approved/applied/rejected/expired`).
- No aÃƒÂ±adir credenciales, estados de cambio, transportes o colas paralelas.
- Probar por mux y auth reales; no handler-only.
- Rebuild `dist/` con `npm run build`, nunca editar `dist/` a mano.
- Cada plano toca `app.js` o backend Ã¢â€ â€™ ejecuciÃƒÂ³n secuencial (una onda por plano).

---

## Post-beta (> 24, sin rumbo/fecha para 1.0)

### Phase 26: Plataformas, empaquetado y paridad multiplataforma (post-beta)

**Goal:** Consolidar soporte multiplataforma antes de nuevas features: Android gate/reevaluaciÃƒÆ’Ã‚Â³n, Docker/NAS, Termux, paridad/packaging y matriz de soporte.
**Requirements**: TBD (ver PB-G en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 24.1
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 26 to break down)

---

### Phase 27: UI base visual y consistencia (post-beta)

**Goal:** Mejorar el aspecto con base estable: UI-SPEC, tema/consistencia visual, layout avanzado y pulido, sin estados falsos.
**Requirements**: TBD (ver PB-E en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 26
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 27 to break down)

---

### Phase 28: UI funcional y ergonomÃƒÆ’Ã‚Â­a (post-beta)

**Goal:** Completar la base UX funcional: estados de sync por proyecto, ergonomÃƒÆ’Ã‚Â­a de proyecto y cleanup/command palette ÃƒÆ’Ã‚Âºtil.
**Requirements**: TBD (ver PB-E1 en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 27
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 28 to break down)

---

### Phase 29: Integridad y verificaciÃƒÆ’Ã‚Â³n de entrega de datos (post-beta)

**Goal:** Dar seguridad/integridad comprobada de llegada de datos, con evidencia verificable para la industria.
**Requirements**: TBD (ver PB-H en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 28
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 29 to break down)

---

### Phase 30: Servidor hosting completo ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â cuotas, modos de conexiÃƒÆ’Ã‚Â³n y solicitudes (post-beta)

**Goal:** Solicitudes de conexiÃƒÆ’Ã‚Â³n de externos, vista de dos columnas, jerarquÃƒÆ’Ã‚Â­a de modos de conexiÃƒÆ’Ã‚Â³n, cuotas por usuario; G4 completo/admin remoto, sesiÃƒÆ’Ã‚Â³n segura, ruta Servidor wizard.
**Requirements**: TBD (ver PB-A en `.planning/POST-BETA-BACKLOG.md`; antiguo Phase 26)
**Depends on:** Phase 29
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 30 to break down)

---

### Phase 31: Transferencia de propiedad y cesiÃƒÆ’Ã‚Â³n de proyectos (post-beta)

**Goal:** Definir e implementar transferencia de propiedad separando autoridad y custodia, con modalidad elegida al iniciar (solo autoridad / autoridad+retirada de custodia) y token diferido aprobado por el propietario cuando el destinatario no estÃƒÆ’Ã‚Â¡ conectado; incluye wizard crear/ceder.
**Requirements**: TBD (ver PB-B en `.planning/POST-BETA-BACKLOG.md`; antiguo Phase 28)
**Depends on:** Phase 30
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 31 to break down)

---

### Phase 32: Onboarding e identidad de nuevos usuarios (post-beta)

**Goal:** Facilitar alta de usuarios nuevos sin romper el modelo de autoridad/custodia.
**Requirements**: TBD (ver PB-C en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 31
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 32 to break down)

---

### Phase 33: Reglas por extensión y clasificación de contenido (post-beta)

**Goal:** Revisar y ampliar las reglas de extensión ya unificadas en fase 24.21 (única fuente global en `settings.extension_rules`). La mayor parte del alcance original (configurar reglas de extensión sin romper auto-sync) queda cubierto por 24.21. Esta fase se reduce a semillas post-beta: import/export JSON de reglas globales, detección de tipos de archivo en wizard de creación, y verificación de que la extensión "proyecto" no se sobrescribe sin supervisión en auto-sync. Si no se pide, queda como backlog no comprometido.
**Requirements**: TBD (ver PB-D en `.planning/POST-BETA-BACKLOG.md`; parcial ya cubierto por 24.21)
**Depends on:** Phase 32
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 33 to break down; revisar contra 24.21 antes de ejecutar)

---

### Phase 34: Sharing pÃƒÆ’Ã‚Âºblico y review web (post-beta)

**Goal:** Exponer entrega/revisiÃƒÆ’Ã‚Â³n externa con seguridad, solo sobre base de hosting sÃƒÆ’Ã‚Â³lido.
**Requirements**: TBD (ver PB-F en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 30
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 34 to break down)

---

### Phase 35: InvestigaciÃƒÆ’Ã‚Â³n estratÃƒÆ’Ã‚Â©gica / reserva (post-beta)

**Goal:** Mantener una lÃƒÆ’Ã‚Â­nea ligera de investigaciÃƒÆ’Ã‚Â³n para decisiones de posicionamiento/packaging.
**Requirements**: TBD (ver PB-I en `.planning/POST-BETA-BACKLOG.md`)
**Depends on:** Phase 34
**Plans:** 0 plans

Plans:

- [ ] TBD (run /gsd-plan-phase 35 to break down)

---

## Backlog priorizado

1. ~~VersiÃƒÂ¯Ã‚Â¿Ã‚Â½n 0.9.1 ÃƒÂ¯Ã‚Â¿Ã‚Â½ Bridge store-and-forward~~ ? cerrada
2. ~~VersiÃƒÂ¯Ã‚Â¿Ã‚Â½n 0.9.0 ÃƒÂ¯Ã‚Â¿Ã‚Â½ Transacciones DB atÃƒÂ¯Ã‚Â¿Ã‚Â½micas~~ ? cerrada
3. ~~VersiÃƒÂ¯Ã‚Â¿Ã‚Â½n 0.9.2 ÃƒÂ¯Ã‚Â¿Ã‚Â½ TLS opcional~~ ? cerrada
4. **Pull por WebRTC** (hoy solo push) + STUN/TURN opcional.
5. **Auto-apply toggle** ya existe ÃƒÂ¯Ã‚Â¿Ã‚Â½ verificar UI.
6. **Prueba real 35 GB** midiendo throughput P2P vs HTTP.
7. **Wizard de creaciÃƒÆ’Ã‚Â³n/cesiÃƒÆ’Ã‚Â³n de proyecto** ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â plan propio post-beta, movido desde 23.19 por decisiÃƒÆ’Ã‚Â³n del owner (2026-11-28). Alcance completo en `.planning/seeds/SEED-261128-wizard-crear-y-ceder-proyecto-post-beta.md`; dos caminos (A: proyecto para mÃƒÆ’Ã‚Â­ + pre-invitar; B: crear y ceder), cesiÃƒÆ’Ã‚Â³n materializa propiedad al aplicar, sin buzÃƒÆ’Ã‚Â³n general.

## Convenciones para abrir fases

Cada fase nueva:

1. Crea `.planning/phases/XX-name/` con `PLAN.md` (quÃƒÂ¯Ã‚Â¿Ã‚Â½ cambia y por quÃƒÂ¯Ã‚Â¿Ã‚Â½) y `RESEARCH.md` (decisiones de implementaciÃƒÂ¯Ã‚Â¿Ã‚Â½n si las hay).
2. Actualiza este ROADMAP.md con el check `[x]` cuando estÃƒÂ¯Ã‚Â¿Ã‚Â½ completa.
3. Actualiza `docs/STATE.md` (quÃƒÂ¯Ã‚Â¿Ã‚Â½ funciona, quÃƒÂ¯Ã‚Â¿Ã‚Â½ falta, known issues).
4. Conventional Commits. No mezclar fases en un mismo commit.
