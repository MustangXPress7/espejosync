# Architecture — EspejoSync

> Documento de arquitectura (visión de alto nivel). Para el mapa de módulos en
> formato Mermaid-friendly y procesos, ver `.planning/codebase/architecture.md`
> (material interno de planificación).
> Este archivo se centra en decisiones de diseño y trade-offs.
>
> **Estado:** hist?rico/parcialmente desfasado. La referencia normativa del producto es PRODUCT.md + INVARIANTS.md + docs/internal/DELETE.md; la fuente de verdad de rutas es internal/server/routes.go. Algunas secciones (p. ej. D3, D5, D8, D14) describen decisiones o flujos que han evolucionado.

## Decisiones clave

### D1 — Hub-and-spoke estricto

El propietario es la **fuente de verdad autoritativa**. Los colaboradores
tienen una copia local que intenta sincronizar contra esa fuente.

**Por qué**: el dominio (vídeo) tiene archivos muy grandes donde el
"último que escribe gana" no es aceptable. El propietario necesita veto.

**Implicaciones**:
- El árbol canónico vive en la BD + disco del propietario.
- El workflow de aprobación es obligatorio: nada del colaborador entra sin
  que el propietario lo vea.
- No hay merge automático: si dos colaboradores modifican el mismo archivo,
  el segundo push genera un nuevo `pending_change` que el propietario decide.

### D2 — SQLite puro Go (sin CGO)

`modernc.org/sqlite` en lugar de `mattn/go-sqlite3`.

**Por qué**:
- Binario portable (un `.exe` que corre en cualquier Windows sin DLLs ni
  compiladores).
- Build cruzado sin CGO toolchain.
- `go:embed web` solo funciona si el binario es totalmente Go.

**Implicaciones**: algo menos de performance que SQLite CGO, pero irrelevante
para el tamaño de datasets esperado (decenas de miles de filas).

### D3 — Frontend vanilla (sin framework)

`web/static/app.js` con ~91 funciones a mano, sin React/Vue/Svelte.

**Por qué**:
- Reduce el tamaño del binario (no hay node_modules ni build step).
- Reducir el "supply chain" de dependencias.
- El frontend es pequeño (6 vistas, 1 SPA) — la complejidad de un framework
  no compensa.

**Implicaciones**: si el frontend crece (más vistas, estado complejo),
conviene migrar a un mini-framework (Preact, Alpine, htmx). Por ahora es
**deliberada** la simplicidad.

### D4 — Cookies para UI, Basic Auth para API inter-instancia

`/api/gate/*` y la mayoría de `/api/...` usan cookie `espejosync_gate`
(HMAC firmada con `gate_secret`). `/api/sync/*` y `/webdav/*` usan HTTP
Basic Auth contra `users.password_hash`.

**Por qué**:
- La UI es navegador-y-humano; las cookies funcionan bien con CSRF mitigado
  por SameSite=Lax.
- Sync y WebDAV son máquina-a-máquina; Basic Auth es estándar y simple.

**Implicaciones**:
- Nunca mezclar los dos en el mismo endpoint.
- El cookie expira a 8h (`gate.go:247`).
- No hay refresh token: si expira, el usuario se relogea.

### D5 -- Invitacion firmada por la autoridad (Ed25519) + compatibilidad local de entrada

El token vigente es una invitacion firmada por la autoridad con Ed25519
(<payload_b64>.<hmac_b64>.<ed25519_sig_b64>). El payload firmado lleva iss,
ud, proyecto, expiracion y la direccion del custodio; la firma se verifica
con la identidad Ed25519 de la autoridad (sin compartir join_secret).

El HMAC historico de dos segmentos queda confinado a la entrada local
(join/ccept) y no concede permisos nuevos ni amplia payload.Access; su
retirada queda documentada (decision del owner 2026-12-05, D-24.3-05).

**Por que**:
- La verificacion no depende de un secreto compartido en el receptor.
- La autoridad firma; el custodio parka y sirve; el colaborador verifica.
- Una sola credencial (el grant firmado), sin delegacion paralela.

**Implicaciones**:
- iss y ud se comprueban en la validacion central; ud ajeno se rechaza.
- El enlace HMAC antiguo solo sirve para entrar al proyecto local.
- No hay segunda credencial de invitacion.
### D6 — Delta-sync basado en manifests SHA-256

`internal/sync/manifest.go` produce un mapa `path → {hash, size, mtime}`.
`ComputeDelta` compara dos manifests y emite ops (`upload`, `delete`,
`move`).

**Por qué**:
- El estándar para sync de árboles (similar a rsync, syncthing, etc.).
- Permite detección de renames (hash+size match → move, no upload).
- Permite hashing incremental (`ComputeManifestCached` reusa hashes si
  size+mtime no cambian).

**Implicaciones**:
- La primera vez que el colaborador hace pull contra un proyecto grande,
  tiene que recorrer todo el árbol y hashear. Las siguientes veces son
  rápidas.
- El servidor del propietario cachea el manifest (`project_manifest_cache`)
  para no re-hashear en cada pull.

### D7 — Inbox de revisión (pull revisado por defecto)

`auto_apply=0` por defecto en `remote_projects`. Los uploads/moves del
propietario bajan a `<localPath>/.espejosync/inbox/` y esperan decisión
del receptor en la UI. Solo los `delete` aplican inmediato.

**Por qué**:
- Un vídeo de 35 GB del propietario no debe sobrescribir automáticamente
  la versión local del colaborador. El coste de aceptar algo no deseado es
  enorme.
- Mover de `inbox/` a la carpeta final al aceptar es local (no
  re-transfiere).

**Implicaciones**:
- Es el default. Los usuarios que quieran el comportamiento clásico
  (auto-apply) lo activan con `PUT /api/remote-projects/auto-apply`.
- La UX debe explicar claramente qué hay en el inbox.

### D8 -- Revision de cambios (auto-revert retirado)

El flujo de revision conserva snapshot y decision explicita de la autoridad.
El auto-revert automatico queda retirado del modelo vigente descrito por esta
arquitectura; la decision sobre un cambio aplicado no se delega a un temporizador
silencioso.

**Implicaciones**:
- El snapshot sirve para revision/reversion explicita cuando corresponde.
- La documentacion anterior que describia auto-revert queda como historia.
### D9 — Discovery LAN compatible con LocalSend

`discovery.go` habla el mismo JSON que LocalSend (`app: localsend`,
`alias`, `port`) en multicast UDP :53318.

**Por qué**:
- Si un usuario tiene LocalSend en el móvil o PC, aparece automáticamente
  en "PCs detectados".
- Reduce el coste de adopción: no requiere configurar IPs a mano.

**Implicaciones**:
- El HTTP scan fallback (`discovery.go:305`) usa `/api/localsend/v2/register`
  como URL, así un peer LocalSend también responde.

### D10 — Path traversal siempre validado

Cada handler que toca disco usa `ResolvePath` + `OpenRoot` + `VerifyHandleIdentity` (can?nico en `internal/sync`; `internal/server` delega).

**Por qué**:
- El frontend podría (por bug o por usuario malicioso) mandar `path=../../etc/passwd`.
- Defensa en profundidad.

**Implicaciones**:
- Tests con paths maliciosos son obligatorios si añades un nuevo handler
  que toca disco.

### D11 — Conflict policy: fingerprint por categoría + backup local

Cuando un cambio entrante llega a un colaborador cuyo archivo local difiere,
el sistema detecta conflicto con `Server.hasConflict` y exige decisión explícita.
La huella comparada depende de la categoría del archivo:

- **proyecto** (`.prproj`, `.drp`, `.xml`, sin extensión, …): SHA-256.
  Si el hash local ≠ hash entrante → conflicto.
- **recurso** (`.mp4`, `.mov`, `.png`, `.pdf`, …): size + mtime.
  Si size ó mtime difiere → conflicto (evita hashear vídeos de GB en cada sync).

La categoría se deriva de la extensión con `categorizeExtension`, configurable
vía el setting `default_fingerprint_category` (comportamiento para extensiones
desconocidas).

**Resolución (modal en la UI, endpoint `POST /api/remote-projects/incoming/decide`)**:
- `overwrite`: el local se mueve a `.espejosync/backup/<ts>/<rel>` (solo
  si existía), se registra en `local_backups` y el entrante se aplica.
- `keep_both`: igual que overwrite, pero además el local re-nombrado se
  mueve a `<base>_local_<ts><ext>` junto al entrante.
- `cancel`: rechaza el entrante sin crear backup.

**Por qué**:
- El coste de sobrescribir un vídeo local editado sin copia de seguridad es
  enorme; la política garantiza que nunca se pierde la versión local.
- Proyectos de NLE pierden el hilo si se mergean a ciegas — la decisión es
  siempre humana.

**Implicaciones**:
- Los backups viven en `.espejosync/backup/` y se lister/restauran/descargan/
  borran vía `/api/remote-projects/backups*` (panel "Copias" en la UI).
- Política de retención: `backup_max_age_days` (default) y
  `backup_max_per_path`; `PruneLocalBackups` corre en la goroutine de
  mantenimiento. `backup_max_bytes` limita el diff en la UI.
- D-08/rollback: si `ApplyDelta` falla al aceptar, el local se restaura desde
  el backup y el registro se elimina (nunca se deja el archivo "a medias").
- El registro `keep_both` original (`.espejosync/backup/…`) se elimina al
  re-nombrarlo a `*_local_*` para no dejar entradas huérfanas.
- `local_backups.project_id` referencia el `remote_projects` **local**
  (`rp.ID`), no el `project_id` del servidor del propietario.

### D12 — Transacciones DB atómicas con helpers Tx opcionales

Operaciones multi-paso que mutan varias tablas (bridge queue, incoming changes,
manifest cache, pending changes, sesiones de upload) se agrupan en transacciones
SQLite bajo la "single-write law" (un solo handler escribe por secuencia).

**Implementación** (`db/migrate` v5+, `internal/db/sqlite.go`):
- Helpers `BeginTx` / `CommitTx` / `RollbackTx` / `WithTx(ctx, fn)` — `WithTx`
  hace rollback automático en error o panic (`defer recover`).
- Los métodos que pueden participar en una tx aceptan un variadic
  `tx ...*sql.Tx`: `nil` → autocommit en el pool (cero cambio para llamadores
  existentes); si pasas tx, usan `db.execTx`.
- **Fix preexistente**: el DSN original (`_journal_mode=WAL&_busy_timeout=5000`)
  era sintaxis de `go-sqlite3` que `modernc.org/sqlite` ignora silenciosamente.
  Corregido a `_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate`.
  Hasta ese cambio, WAL y busy_timeout **nunca se habían aplicado**.

**Handlers atómicos**: `handleDecide` (aprobación/rechazo) y
`commitUploadSession` usan `WithTx`; `handleReview`,
`AcceptIncomingChanges` y `forwardBridgeQueues` quedan documentados como
single-write (autocommit).

**Por qué**:
- El dashboard lee `pending_changes`/`inbox` mientras el loop de revert y los
  accepts escriben; sin transacciones un fallo a medias dejaba estados
  inconsistentes (p.ej. cambio applied pero bridge no actualizado).
- `_txlock=immediate` convierte todo `BeginTx` en `BEGIN IMMEDIATE`, evitando
  escaladas de deadlock entre writers.

### D13 — Bridge pull periódico (bridge_state fresco)

El nodo bridge mantiene `bridge_state.last_owner_manifest` como caché del árbol
del owner para colaboradores offline. Para que no caduque, `SyncClient.BridgePullLoop`
invoca `pullBridgeManifests()` cada **60 s** (intervalo pasado desde
`Server.Start()`, igual que `BridgeForwardLoop`).

**Implementación** (`internal/server/client.go`):
- Fuente: `ListRemoteProjects()` — el nodo bridge descubre sus proyectos como
  remote_projects hacia el owner (`bridge_node_id` solo existe en la DB del owner).
- `fetchOwnerManifest`: GET `/api/sync/manifest?project_id=` con BasicAuth y
  `If-None-Match` (`sync.ShortHash`); el owner responde 304 sin cambios.
- Solo actualiza `bridge_state` si el ETag difiere del cacheado y entonces
  invalida `project_manifest_cache` (la del owner `rp.ProjectID` y, si está
  seteado, la del espejo local `bridge_state.local_project_id`) para que los
  consumidores recomputen.
- Backoff exponencial por proyecto en errores: 1m→2m→4m→…→30m cap, reset en
  éxito. Estado en memoria, solo tocado desde la goroutine del loop.
- Además del manifest, `BridgePullLoop` ejecuta `pullBridgeMirrors()`: para cada
   remote project con `is_bridge=1` y auto-apply, corre `PullChanges` normal para
   refrescar el árbol del espejo local.
- La activación operativa del mirror se hace con
  `POST /api/remote-projects/bridge-register` (gate, `{id, project_id}`), que
  marca el rp como `is_bridge` + auto-apply y siembra `bridge_state`; el helper
  `SyncClient.RegisterBridgeMirror` es un wrapper de `Database.RegisterBridgeMirror`.

### D14 — Bridge store-and-forward (Mk1)

El flujo offline se resuelve por **cola asíncrona** en el puente, no por relay
bajo demanda:

1. `SyncClient.PushChanges` detecta `rp.IsBridge` y llama `BridgePush`
   (multipart idéntico a `/api/sync/push` pero contra `/api/bridge/push`).
2. `handleBridgePush` valida autorización y **stages** los bytes bajo
   `<espejo>/.pending/<userID>/<rel>` y encola un payload `{manifest, ops,
   instance_id, instance_name, pending_user}` en la cola local del puente (histórica; no vigente en beta).
3. `BridgeForwardLoop` (60 s, máx 10 items) reconstruye el multipart desde el
   `.pending/` local y hace POST al **`/api/sync/push` real del owner** con las
   credenciales de la cuenta puente. Así el owner recibe un push normal que
   alimenta `pending_changes`/review/decide sin código paralelo.

**Reglas**: el llamante del push debe ser miembro `rw` de un proyecto con
`bridge_node_id` configurado; archivos > 64 MiB se rechazan en `BridgePush`
(el chunked reanudable queda para el push directo en LAN). En `0.9.1` se
eliminó el endpoint `/api/bridge/forward` y su handler (`handleBridgeForward`):
era un stub que la UI jamás llamaba y el único camino forward es ahora el loop
del cliente.

## Componentes en una frase

| Componente              | Una frase                                                                                     |
|-------------------------|------------------------------------------------------------------------------------------------|
| `Server`                | Compone todos los handlers y arranca el mux HTTP.                                              |
| `GateHandler`           | Maneja setup/login/lock de la UI con cookie HMAC.                                              |
| `AuthMiddleware`        | Basic Auth contra `users.password_hash` para sync y WebDAV.                                    |
| `ProjectsHandler`       | CRUD de proyectos + miembros + invites + join + contactos.                                     |
| `FilesHandler`          | Explorador de archivos por proyecto (list, download, mkdir, upload, move, delete).             |
| `PendingHandler`        | Workflow de aprobación (`.pending/` → final location).                                          |
| `SyncHandler`           | Servidor de delta-sync: push, pull, file (Basic Auth) + review, decide (Gate).                  |
| `SyncClient`            | Lado colaborador: push, pull, accept/reject incoming changes + conflict resolution (overwrite/keep_both/cancel con backup local y rollback). En un nodo puente: `BridgePush`, `forwardBridgeQueues`, `pullBridgeManifests` + `pullBridgeMirrors` (loops 60 s). |
| `BridgeHandler`          | Endpoints de puente (role store-and-forward): `/api/bridge/push` (multipart + stage + cola), `/pull` (manifest cacheado), `/status`, `/enable`, `/disable`. |
| `PersistentHandler`     | Marca/desmarca archivos como protegidos contra borrado.                                        |
| `ActivityHandler`       | Log de actividad + no-leídos.                                                                  |
| `AdminHandler`          | CRUD de usuarios (crear, listar, actualizar quota/password, borrar).                            |
| `WebDAVHandler`         | Servidor WebDAV class-1 (OPTIONS, GET, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND).             |
| `NetworkHandler`        | Estado de red (LAN/Internet) + firewall rules + share a peer LAN.                              |
| `DiscoveryManager`      | 4 vías de discovery: multicast UDP, broadcast UDP, subnet broadcast, HTTP scan.                 |
| `internal/sync`         | Manifest + ComputeDelta + ApplyDelta (núcleo del delta-sync, sin dependencias del paquete server). |
| `internal/db`           | SQLite CRUD + migraciones ad-hoc + secrets (gate_secret, join_secret) + local_backups CRUD/prune. |

## Flujos críticos (resumen)

### Setup inicial

```
GET /                  → ServeFileFS(web/index.html)
GET /gate              → ServeFileFS(web/gate.html)   (muestra form setup)
POST /api/gate/setup   → Genera master hash + crea user "Operador"
                         + guarda gate_secret + join_secret
                         + SetCookie(espejosync_gate)
                         + EnableLANInternal
GET /api/user/profile  → Devuelve { id, username }
```

### Push (colaborador)

```
1. SyncClient.PushChanges(rp)
2. LoadManifest(rp.OutgoingManifest)
3. ComputeManifestCached(localPath, base)
4. ComputeDelta(local, base) → ops
5. multipart POST /api/sync/push (Basic Auth)
6. server: 512MB cap, memberFor check, stage en .pending/<uid>/<rel>
7. server: CreatePendingChangeFull(...)
8. client: SetRemoteProjectOutgoingManifest
```

### Revisión de cambios (histórico: auto-revert retirado)

```
1. POST /api/sync/review { project_id, change_ids, hours }
2. Para cada change:
   a. snapshot en .espejosync/review/<id>/
   b. mover de .pending/ a final
   c. SetPendingChangeApplied(id, snapshot, now+hours)
3. (retirado) Auto-revert temporizado: no forma parte del modelo vigente.

   b. revertChange(...) → restaura snapshot

4. POST /api/sync/decide { change_id, decision: "approve"|"reject" }
   a. approve → ApproveAppliedChange (drop snapshot)
   b. reject → revertChange + RejectPendingChange
```

### Inbox (pull revisado)

```
1. SyncClient.PullChanges(rp)
2. POST /api/sync/pull { project_id, since: last_manifest }
3. server: ComputeManifestCached + ComputeDelta(since)
4. client: AutoApply?
   - yes: stage + ApplyDelta all
   - no (default):
     - deletes → ApplyDelta directo
     - uploads/moves → download to .espejosync/inbox/
                      + CreateIncomingChange
5. SetRemoteProjectManifests(last=ownerMarshal, outgoing=localManifest)
6. UI "Entrantes": renderiza cambios entrantes
   - accept → AcceptIncomingChanges → ApplyDelta(inbox → local)
   - reject → RejectIncomingChanges → rm inbox
```

### Conflicto entrante (decide con backup)

```
1. POST /api/remote-projects/incoming/decide
   { id, decision: "accept"|"reject", conflict_resolution }
2. Server.hasConflict(projectDir, change) según categoría:
   - proyecto → hash local != hash entrante
   - recurso  → size ó mtime difiere
3. accept + overwrite|keep_both:
   a. si existe local: rename a .espejosync/backup/<ts>/<rel>
      + INSERT local_backups (project_id = rp.ID local)
   b. ApplyDelta(inbox → local)
   c. fallo de ApplyDelta (D-08 rollback):
      rename backup de vuelta + DELETE local_backups + cambio queda pending
   d. keep_both: rename backup a <base>_local_<ts><ext>
      + nuevo registro de backup + DELETE el registro original
   e. SetIncomingChangeStatus(id, "accepted") + refresco del outgoing manifest
   f. UI: carga diff (texto/metadata) a través de /incoming/diff
4. reject / cancel: rm inbox + SetIncomingChangeStatus(id, "rejected")
5. Panel "Copias": GET /api/remote-projects/backups
   - restore  → copyFile(backup → localPath)
   - download → ServeFile del backup
   - delete   → rm de disco + DELETE local_backups
6. PruneLocalBackups(backup_max_age_days) en la goroutine de mantenimiento
```
