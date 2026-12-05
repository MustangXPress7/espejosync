# Batida previa a beta pública 0.1.0 — diagnóstico

> Fecha: 2026-12-03 · HEAD analizado: `9bea370ba4b4f4e9155fdff06ec05f99ffbc1555`
> Herramientas: `graphify update .` (AST, sin LLM) + 3 diagramas `archify` anclados a ese HEAD.
> Normativa mandatoria: `PRODUCT.md`, `INVARIANTS.md`, `DELETE.md`. Este documento es
> diagnóstico y protocolo de trabajo; **no** redefine el producto.

## Veredicto

El núcleo de custodia está en pie y es coherente con la tesis: **un solo objeto cambio,
una sola cola `parking`, token firmado como grant, decisiones tras la cookie de la
autoridad**. La deuda no es tanto funcional como de *superficie*: queda código de
features retiradas conviviendo con el modelo nuevo, un gate rojo, un botón que devuelve
404 y un estado canónico (`approved`) que la UI nombra pero el backend nunca persiste.

**Recomendación:** publicar la beta cerrando primero los tres ítems P0 de abajo. El resto
puede entrar como trabajo de recepción de bugs con el protocolo de este documento.

## 1. Lo que dice el grafo

- `graphify-out/graph.json`: **4.424 nodos · 12.630 aristas · 217 comunidades** (antes
  4.227/12.242/191; el grafo estaba congelado en `491d35dc` y se refrescó hoy).
- Hubs arquitectónicos: `Database` (grado 438), `newTestDB()` (331), `api()` (118),
  `reqWithUser()` (111), `GetUserID()` (92), `DOM_ACTIONS` (70), `RemoteProject` (68),
  `showToast()` (95), `ResolvePath()` (34), `HashFile()` (33).
- Lectura: el grafo está dominado por la capa de datos y por *fixtures de test*, no por
  la UI. Eso es sano para un producto de custodia, pero significa que un cambio en
  `internal/db/sqlite.go` tiene un radio de impacto enorme: cualquier migración merece
  E2E de tres nodos.
- Aviso del AST: 3 archivos (`.js` con sintaxis TypeScript) se extrajeron parcialmente.
  `web/esbuild.config.js:46-48` fija `loader: {'.ts':'ts', '.js':'ts'}`, así que es una
  limitación del parser de graphify, **no** un error de compilación.

## 2. Seis primitivas → código

| Primitiva | Implementación real | Nota |
|---|---|---|
| Nodo | `crypto.Identity` + tabla `users` | No hay un tipo `Node` único; identidad criptográfica y cuenta de operador están separadas |
| Conexión | `contacts` + solicitudes pendientes en `incoming_shares` | `verified_at` es el único sello de mutuo acuerdo |
| Grant | `JoinTokenPayload` firmado + filas `project_members` / `remote_project_members` | El token es el grant; `ReadTokenAuth` corrobora `iss` con el owner atado |
| Proyecto | `db.Project` / tabla `projects` | Cadena de custodia |
| Cambio | `db.PendingChange` / tabla `parking` con columna `source` | Los nombres legacy sobreviven como valores de `source`, no como tablas (v57 las dropea) |
| Parking | `parking` + `parking.go` (vistas `parking` / `alerts`) | Una sola cola, un solo estado canónico |

## 3. Diagramas (archify, `quality_profile: showcase`)

Todos pasaron `validate`, `deliver`, `check` y `browser-check`, con `meta.repository`
anclado al HEAD de arriba. La revisión *perceptual* no fue ejecutada; dos receptores
sugieren inspeccionar rutas en pantalla (3 cruces en el ciclo, 2 desvíos en el workflow).

| Diagrama | HTML | Qué muestra |
|---|---|---|
| Arquitectura | `.archify/architecture-espejosync-custodia-20261203-155435/espejosync-custodia.html` | Autoridad / custodio / parking / token / pathguard / un solo dialer |
| Ciclo del cambio | `.archify/lifecycle-cambio-20261203-155435/ciclo-cambio.html` | `draft → parked → approved → applied` + `rejected` / `expired`; incluye el aviso de que `approved` no se persiste |
| Operación beta | `.archify/workflow-beta-20261203-155435/operacion-beta.html` | Reporte → reproducción → primitiva/invariante → rebanada con poda → gates → entrega |

## 4. Hallazgos rankeados

### P0 — cerrar antes de publicar

1. **Botón de cesión que devuelve 404.** La fila virtual de `transfer_ownership` usa
   `ChangeID: -1` pero ofrece `accept`/`reject`; `reject` llama a `/api/sync/decide` con
   `change_id=-1` y `GetPendingChange(-1)` falla. Evidencia: `internal/db/sqlite.go:4387-4401`,
   `web/static/features/sync/changes.js:1109-1118`, `internal/server/sync.go:1537-1540`.
   Es un bug funcional aunque INV-13 esté levantado para acciones del owner.
2. **Posible salto de pertenencia en pushes alojados (requiere prueba HTTP).**
   `handlePush` omite `memberFor` cuando `hosted` (`internal/server/sync.go:218-230`) y
   Basic Auth solo valida un usuario local. **Hipótesis a confirmar:** cualquier usuario
   local válido podría escribir en un `remote_projects` id. No hay test que lo cubra;
   antes de publicar hay que reproducirlo por HTTP real o demostrar que otro gate lo cubre.
3. **`approved` es un estado conceptual, no persistido.** `PRODUCT.md:76-90` lo define,
   `web/static/features/sync/parking-view.js:160-167` lo etiqueta, pero ningún handler
   escribe `state='approved'`: `/api/sync/decide` pasa a `applied` en la misma transacción
   (`internal/server/sync.go:1511-1545`, `internal/db/sqlite.go:7808-7825`). Decidir: o se
   persiste el estado, o se documenta como fase lógica dentro de `apply` y se deja de
   mostrarlo como estado observable.

### P1 — deuda de modelo (workflow de recepción)

4. **Ámbito `folder_path` del token no aplicado en lectura.** Se usa al registrar el primer
   push (`sync.go:198`) pero no filtra `pull`/`manifest`/`file` (`sync.go:769-804, 1250-1275,
   1352-1389`). `access` sí se comprueba en push. Riesgo de lectura fuera de la carpeta
   firmada dentro del proyecto.
5. **Aplicación temporal y auto-revert siguen vivos** aunque `DELETE.md:33-34` los retira:
   `/api/sync/review` (`routes.go:282`), `SetPendingChangeApplied`, `RevertExpiredLoop`
   (`sync.go:1423-1506, 1809-1840`).
6. **Feature flags y matriz del sentenciador siguen siendo el motor de permisos UI**
   (`routes.go:209,284`; `feature_flags.go:17-68`; `sentenciador.go:29-124`). `DELETE.md:35,47`
   los da por retirados; es una migración a medias, no una fusión cerrada.
7. **Transporte no coincide con la letra de INV-14.** No existe `Dial(node)`; el punto único
   es `SyncClient.clientFor` (`client.go:288-360`) y con URLs IP literal sondea LAN antes
   que Tailcat. Siguen vivos el selector `auto|lan|tailcat` y WebRTC (`routes.go:273-275`).
   Es *un* camino, pero el orden documentado no es el implementado.
8. **Superficie retirada aún embarcada.** Envoltorios 410 en `beta_surface.go` pero los
   módulos `features/network/{tunnel,relay}.js` y ramas viejas de `app.js` siguen presentes.
   La visibilidad real en runtime es incierta: requiere prueba de navegador.

### P2 — higiene y documentación

9. **Gate rojo en la suite frontend.** `web/static/settings-mosaic.gate.test.ts:157`
   congela 19 `data-action`; el HTML tiene 20 desde `6a8dce5` (`act_autosync_interval_slide`).
   `npm test`: **477/478 tests pasan; 1 falla**. Hay que actualizar el congelado a 20 (o
   retirar la acción) antes de declarar verde la beta.
10. `HasActiveRemoteProject` sobrevive fuera de `handlePull` (`sentenciador.go:75`,
    `server_data.go:811`); comentario obsoleto en `routes.go:127-129`; cuota retirada en HTTP
    pero todavía aplicada en push (`sync.go:270-275`).
11. **`PUBLIC_BETA_PLAN.md` es historia, no constitución.** Dice que no hay auto-update,
    pero `internal/server/autoupdate.go:74-200` ya hace manifest + SHA-256 + apply desde el
    tray; sigue siendo cierto que no hay MSI/firma EV, landing, telemetría ni restore completo.
    Conviene convertirlo en runbook operativo o archivarlo para que no contradiga a los
    documentos normativos.
12. Credencial de delegación paralela en `verifyPushDelegation` (`inbox_handler.go:48-69`)
    frente a `DELETE.md:60`. **Incierto:** el flujo de invitación ya no la transporta; puede
    ser una credencial distinta y sancionada. Marcar como ambiguo, no como violación probada.

### Estado de tests al cierre

- `npm test`: 477/478 (un gate rojo, ver #9). `npm run build` verde.
- `go test ./...`: **rojo**. `internal/sync` y `internal/tray` OK; `internal/server` agota el
  timeout (601 s en la corrida completa; 45/60/90 s en las reproducciones) en
  **`TestCleanStateOfflineJoinCanPushToCustodian`**. El test aislado pasa en ~2 s, y también
  pasa con un subconjunto de sus vecinos (`CardInvite*`, `TailcatOnly*`, `ChangePreview*`),
  así que es **dependiente del orden / estado global acumulado**, no un fallo funcional
  demostrado del flujo. Sospecha: múltiples instancias de Tailcat/netstack arrancadas por
  tests anteriores. Acción: bisecar con `-shuffle=on` / `-run` sobre la suite completa y
  aislar el test que deja el estado global colgando; mientras tanto, la suite completa no
  sirve como gate verde de release.

## 5. Protocolo de trabajo durante la beta

### Entrada de un bug

1. Reproducir por **HTTP real** (mux + auth), nunca solo llamando al handler. Si es de red,
   mirar `network*.go` y firewall de Windows.
2. Nombrar la **primitiva** y el **estado canónico** del cambio (`draft`, `parked`, `approved`,
   `applied`, `rejected`, `expired`). No usar `pending`/`accepted` legacy.
3. Comprobar los tres lados: autoridad, custodio y colaborador. Un toast que miente o un
   botón muerto se trata como **bug de modelo** (INV-12/13), no como CSS.

### Entrada de una feature

1. Localizar la primitiva en `PRODUCT.md`. Si no sirve a ninguna, no es de la app.
2. Mirar `DELETE.md`: si está en "se retira" o "se aparca", hace falta decisión explícita.
   La autorización global del owner permite crearla, pero aun así conviene nombrar qué
   se borra o fusiona para no aumentar la superficie.
3. Implementar la rebanada vertical más pequeña; verificar por mux + auth reales; añadir
   caso E2E. Si cambia el modelo, actualizar los tres documentos normativos en el mismo PR.

### Definition of Done

- [ ] `go test ./...` y `npm test` en verde, **incluidos los gates congelados**.
- [ ] E2E de tres nodos con autoridad desconectada: pull 200, push parkado, decisión, copia conservada.
- [ ] Botones visibles = capacidades calculadas en backend; sin 403/404 por diseño.
- [ ] Toasts derivados del estado real devuelto; ningún "aplicado" sin ack.
- [ ] Primitive + borrado/fusión + invariante nombrados en el PR.
- [ ] `dist/` y `espejosync.exe` regenerados desde fuente (`npm run build`, `go build`).
- [ ] UAT humana registrada; el veredicto lo pone una persona, no el agente.

### Ritmo sugerido (primeros 7 días)

1. Gate rojo #9 y botón 404 #1 (son corrections pequeñas y desbloquean la señal de "verde").
2. Prueba HTTP del hosted push #2; si se confirma, parche con test de IDOR.
3. Decisión sobre `approved` #3: persistir o quitar de la UI; documentar en `PRODUCT.md`.
4. Publicar un issue template que pida primitiva, estado canónico y reproducción por HTTP.
5. Reescribir `PUBLIC_BETA_PLAN.md` como runbook: qué falta de verdad (MSI/firma, landing,
   telemetría, restore) y qué ya está congelado (auto-update manual desde tray, Android
   post-beta, macOS headless).
6. Solo entonces, abrir la recepción amplia de bugs.
