# Changelog

## beta 0.2.7 - 2026-12-30

Pulido de UI, hardening de sync/TLS y limpieza interna.

### Cambios

- **Explorador de archivos:** subida por chunks reanudable, vista previa de v?deo inline en el navegador, acci?n de copiar ruta y mejoras de vistas/acciones.
- **Modales/ventanas:** unificaci?n a `<dialog>` top-layer (evita ventanas por detr?s), correcci?n de la X/cierre en modales est?ticos (incl. Exclusiones/Sentenciador), confirmaciones/file-browser como modales top-layer, normalizaci?n de `aria-labelledby` y botones de cierre.
- **Reglas:** ?Reglas de extensi?n general?, ?Reglas de extensi?n selectiva? y ?Restricciones por colaborador? abren ventanas separadas (selectiva abre Archivos protegidos; general abre reglas de extensi?n).
- **Cuenta/contacto:** el men? de cuenta elimina la copia directa del DID y sustituye la copia directa del enlace de contacto por **Conectar**, que abre el flujo seguro (opt-in + generar + copiar).
- **Sync/TLS:** retry por esquema y fallback de cliente TLS-aware, pinning/probe local de cert, endurecimiento de `move`, cancelaci?n de parking y refresco de estado/auto-sync.
- **Calidad interna:** consolidaci?n de pathguard can?nico, limpieza de incoherencias de la fase 25.9, inventario de modales (`docs/internal/MODALS.md`) y gate de consistencia.
- **Distribuci?n:** release por tag `beta-*` genera assets Windows/macOS/Linux (raw + `.dmg` + `.AppImage`) y checksums v?a `.github/workflows/release.yml`.


## beta 0.2.6 - 2026-12-27

Pulido de interfaz y correcciones de i18n.

### Cambios

- **Tarjetas de proyecto (propietario/remoto):** estructura alineada (nombre, rol y estado a la izquierda; acciones a la derecha), iconos SVG normalizados y men? de acciones de la tarjeta remota corregido (desplegable flotante, sin recorte).
- **Estado de sincronizaci?n:** el chip de la pesta?a de proyecto refleja el estado real (alineado con el dashboard), sin quedarse en ?Comprobando?.
- **Pesta?a de proyecto:** distribuci?n horizontal ajustada (bloque de opciones 2/3 y miembros 1/3) y acciones secundarias reorganizadas.
- **Cuenta y topbar:** bot?n de usuario alineado con la topbar; men? de cuenta centrado con opci?n de cambiar nombre y estilo de cristal recuperado.
- **i18n:** a?adidas claves faltantes (p. ej. dialog.confirm_title / ?Forzar env?o?), corregidos textos con acentos rotos y eliminadas mezclas de idioma en avisos de actividad (incl. clave projects.backups).
- **Explorador y avisos:** columna de tipo de archivo aclarada y cabecera del panel de alertas con m?s respiro.

## beta 0.2.5 - 2026-12-23

Correcciones de uso diario y descarga Linux ARM64.

### Cambios

- **Invitaciones en LAN:** al invitar a un contacto conectado en la red local, la solicitud llega de inmediato al otro equipo (antes pod?a quedarse pendiente y mostrar el enlace manual).
- **Idioma:** se corrigen textos que aparec?an sin traducir o con claves internas visibles.
- **Selector de idioma:** ahora aparece solo en la configuraci?n inicial (al crear la contrase?a maestra y el usuario), en la esquina superior derecha.
- **Interfaz:** corregidos iconos da?ados en tarjetas de proyectos/contactos.
- **Reglas de extensiones:** la ventana de reglas guarda y vuelve a mostrar correctamente las reglas globales.

### Descargas y plataforma

- **Linux ARM64:** ya disponible como AppImage.
- **Docker:** imagen multi-arch (md64/rm64) con la versi?n correcta embebida.

## beta 0.2.1 - 2026-12-11

**Resumen:** Release de estabilización y corrección de errores semilla (fase 24.7 "bugs-seed-24"). 15 planes ejecutados (13 originales + 2 de cierre de brechas), verificación completa 17/17 must-haves (`passed`). No se añaden nuevas rutas de usuario ni superficie de cambio; solo correcciones de comportamiento y seguridad.

### Cambios destacados

**Toasts honestos con confirmación real (INV-12, cierra U-04)**
- "Cambio aceptado" y "Descarga completada" solo se muestran cuando el custodio confirma que el cambio se aplicó o el archivo se descargó realmente en el árbol canónico, no ante cualquier respuesta HTTP 2xx.
- Endpoint `POST /api/remote-projects/incoming/download` añadido con handler que verifica existencia real del archivo antes de devolver `{downloaded: true}`.

**Estado de cambio `approved` como intermedio real (D-24.7-05)**
- `state='approved'` se persiste como estado intermedio observable entre `parked` y `applied`, proyectado en `GetDecisionMatrix` y `GetPendingChanges`.

**Token de invitación vinculado al DID del destinatario (D-24.7-03)**
- El canje de invitación rechaza con 403 si el `holder` no coincide con el destinatario (`aud`), sin consumir el token. `ReadTokenAuth` verifica holder==destinatario de forma pasiva.

**Contact request por canje de token (D-24.7-04)**
- Si el holder no es contacto verificado del propietario, se dispara un `contact_request` y se rechaza el canje 403 sin consumir el token (fail-closed: sin push/pull/member hasta aprobación del owner).

**Rechazo honesto de `transfer_ownership` (D-24.7-08, INV-13)**
- La fila virtual `transfer_ownership` (ChangeID -1) solo ofrece `accept`; `reject` devuelve 400 honesto en lugar de 404 "change not found".

**Puerta de membresía en rutas hosted (D-24.7-07, IDOR F-03)**
- Gate `memberFor` añadido a rutas de lectura hosted (pull/manifest/file): 403 fail-closed para usuarios que no son miembros del proyecto remoto. IDOR confirmado empíricamente mediante test E2E con mux real y Basic Auth real.

**Dial único de transporte (D-24.7-09, INV-14)**
- Un único `Dial(node)` decide la ruta de transporte (Tailcat primero, LAN como proveedor fallback). Retirado selector de modos visible al usuario y WebRTC como modo de transporte expuesto.

**Retirada del camino temporal de revisión (D-24.7-10)**
- Eliminada la ruta duplicada `/api/sync/review`, junto con `SetPendingChangeApplied`, `RevertExpiredLoop` y sus funciones asociadas. `/api/sync/decide` queda como único punto de decisión del propietario.

**Única fuente de verdad de permisos (D-24.7-11)**
- `can_*` (ProjectCapabilities) declarada como fuente única de verdad para permisos. Endpoint de feature flags retirado de la superficie de usuario.

**Motivo de rechazo persistido (D-24.7-12)**
- El motivo del rechazo se persiste en `rejection_reason` en la fila de parking; la fila se conserva como `rejected` en lugar de borrarse; la UI muestra el motivo al colaborador.

**Nombre real del autor (D-24.7-01)**
- `author_display_name` resuelto desde contactos/miembros por DID normalizado en `GetDecisionMatrix` y `GetPendingChanges`. El frontend prefiere el nombre real, con "Colaborador" como fallback cuando no se encuentra; nunca se muestra el DID crudo como texto principal.

**Notificación `member_added` (D-24.7-02)**
- El propietario recibe una notificación `member_added` cuando un colaborador se registra por primera vez en su proyecto, renderizada en alertas y parking.

**Grant de invitación de proyecto completo (D-24.7-06)**
- `folder_path` deja de filtrar lectura en las rutas pull/manifest/file; el grant da acceso al proyecto completo. `access` sigue comprobándose en push.

### Seguridad
- **IDOR en rutas hosted cerrado:** gate `memberFor` devuelve 403 fail-closed para no-miembros del proyecto remoto en rutas de lectura (pull/manifest/file).
- **Token de invitación vinculado a DID:** el canje rechaza si holder ≠ destinatario; no se consumen tokens de canje no autorizados.
- **`approved` es estado de miembro, no de cambio:** `applied` solo puede ser escrito por la autoridad.

### Verificación
- Fase 24.7 verificada: **17/17 must-haves** (status `passed`).
- `go test ./internal/db` verde; `npm test` verde; `go build` verde.
- Fallos pre-existentes/foreign en `internal/server` (custodian-auth, card-invite, author-attribution) documentados, no atribuidos a esta release.

### Alcance y notas
- **No se añaden** nuevas rutas de usuario, nuevas colas, nuevos estados de cambio ni nueva superficie de cambio.
- **No se añaden** cuotas, modos almacén/alojado/pasarela, plugins ni túneles alternativos a Tailcat (INV-18).
- **No incluido:** Android (diferido a post-beta).

## beta 0.2.0 - 2026-12-10

### Novedades principales
- **Transferencias (fase 24.5):** pastilla compacta en la topbar con detalle desplegable y estado vacío explicado; subida y bajada con la misma claridad; dirección explícita ↑/↓ (sin color exclusivo); progreso por proyecto; **honestidad de estado** — nada muestra `completado`, `fallido` o `reintentando` sin evidencia real; `parked` nunca se anuncia como `applied`.
- **Transferencias: eliminar.** `Eliminar` quita la fila y limpia su estado (completadas y fallidas); no borra archivos; las transferencias inactivas no aparecen como en curso ni fallidas; las fallas antiguas o huérfanas se limpian.
- **Transferencias: causas reales** en lugar del mensaje genérico; velocidad honesta (`—`, `0 B/s`, `< 1 B/s`, tasa real); `Reintentar` solo en fallo real; `Ocultar aviso` solo oculta; accesibilidad (teclado, `aria-live` único, `prefers-reduced-motion`, móvil/contraste).
- **Membresía y atribución (24.4/24.6):** registrar miembros reales con token; redemption de token de un solo uso; verificar token de miembro; `registerRedeemedTokenMember`; matching de miembros por DID normalizado; reparación de entrega parking; resolución de membresía pendiente (incluir/excluir); autoría real en cambios; estado de invitación pendiente.
- **Invitaciones y custodio:** payload canónico firmado Ed25519 para `share-incoming` y `contact_request`; `from_did` derivado de la firma; verificación obligatoria — no se envía ni se acepta si no se puede firmar; entrega de invitación de contacto al custodio correcto; accept `handshake` al propietario; proyectos alojados desde contactos aceptados; rechazo de proyectos auto-dirigidos; rechazo de auto-invitación; `parkCardInviteInCustodian`; entrega directa + re-envío; cola de parking reparada; `direct peer delivery`.
- **Custodio y entrega:** re-encolar transferencias servidor→propietario tras reconexión; `pending server-to-owner transfers`; `bridge` chunked route probe; chunked uploads en proyectos remotos alojados; `staged_key`; `applyChange`; parked incoming change artifacts abiertos para revisión; `/api/sync/review` POST; `setReadAuth`.
- **Borrado y limpieza:** al borrar un proyecto se eliminan copia local, servidor y alojada (hosted); purge hosted copy; sin cascada espuria; no se regenera contenido que no procede.
- **Fase 24.3 (endurecimiento de integridad y confianza):** ver sección Seguridad.

### Seguridad
- **Firma e identidad:** payloads canónicos firmados con Ed25519; verificación antes de persistir; rechazos criptográficos; `cert_fp` (SHA-1 DER, formato CA) ligado a la invitación firmada; no se confía con huella discordante; `server_url` solo se corrobora contra direcciones conocidas del contacto verificado; `to_did` local; `from_did` no puede falsificarse.
- **Replay / nonce:** nonce de un solo uso con TTL y purga; `ts` en ventana ±5 min; PK `(nonce, from_did)`; reenvío con mismo nonce rechazado; inicialización con token local de un solo uso; `single-use token redemption`.
- **Autorización:** validación central de grants (`ValidateGrant`); `iss`/`aud`/`exp`/scope; `aud` igual al DID del llamador; separación de permisos; `IDOR`; matching `2x2`; no elevación vía GET; HMAC legacy confinado a join/accept local; legacy HMAC links retirados; `approved` es estado de miembro, no de cambio; ningún `approved_by_custodian`; `applied` solo por la autoridad.
- **Rutas y métodos:** rutas mutantes rechazan GET con `405`; POST en `/api/sync/review`; no auto-revert; `review` protegido; sin alias GET; sin mutaciones sin auth; setup remoto sin token `403`.
- **Setup:** contraseña mínima reforzada; rate limiting; un solo inicio administrativo; transacción atómica; sin dos altas concurrentes; mensaje en español.
- **Integridad de archivos:** `applyChange` copia streaming con SHA-256 acumulado + `ContentHash`; `fsync`; rename atómico; temporal limpiado; destino anterior intacto ante fallo; `pathguard.ResolvePath` / `isUnderRoot`; `pathguard.VerifyHandleIdentity` tras abrir; TOCTOU; colisión de mayúsculas Windows; symlink/path traversal; `staged_key`; staging por clave; multipart exacto; sweep de temporales; revert idempotente; hash con `Content-Hash` cuando aplica; cache `mtime+size` con revalidación.
- **Staging / upload:** subidas chunked reanudables; sesiones; restart honesto; `404` cuando no hay sesión; rechazo `400` sin escritura; sesiones vivas no barridas; `staged_key` output; ficheros sparse seguros; rename atómico mismo volumen.
- **Parking:** staging no crea `.pending` dentro de proyecto; `data_root/storage/staging/` + `data_root/temp/`; no `.espejosync`; parking `parked→applied→rejected→expired`; no cola paralela; `approved` separado.
- **Segretos y logs:** sin tokens, contraseñas, cookies ni enlaces completos en logs; `log_guard`; URLs completas solo donde está acotado; no secretos en notas/releases.
- **Base de datos:** SQLite WAL + `busy_timeout`; `PRAGMA`; integridad; migraciones; `WithTx`; sin CGO; `pathguard`; `harden membership matching and error encoding`.
- **Auto-host / share:** auto-alojar solo con firma válida + contacto verificado + `to_did` local; DID desconocido queda `pending` sin crear carpeta/proyecto; `hostedCopyRevoked`; `hosted-copy revocation`; revoke `delete_hosted_copy`; no auto-alojar sin contacto verificado; no postear share-incoming si no se puede firmar; no enviar contact request si no se puede firmar.

### Riesgos aceptados conocidos
- Cifrado en reposo diferido (fase posterior); riesgo `low` aceptado con decisión explícita del owner (24.3 D-24.3-07); documentado en `docs/internal/ADR-ENCRYPTION-DEFERRED.md`.
- Fase 24.4 registra `1` riesgo `medium` aceptado: ruido de conectividad (Tailcat/LAN/dial/502/backoff/403) separado de la correctness de membresía; no se afirma que la conectividad quede arreglada.
- Sin hallazgos altos/críticos abiertos en la re-auditoría de seguridad de fase 24.3; verificación 24.4 `verified-with-accepted-risk`; fase 24.5 verificación automática; UAT humana de la fase 24.5 sigue pendiente.
- **No incluido:** Android; cuotas; modos almacén/alojado/pasarela; plugins; túneles alternativos a Tailcat; sin superficie nueva (INV-18); sin endpoint nuevo; sin modelo de cambio nuevo.

### Verificación
- `npm test` 65 files / 634 tests; `npm run build`; `go build`; `go test ./internal/server` (pull progress / pull status); gates de fase; build multi-plataforma en CI (`release.yml`, tag `beta-0.2.0`); suite completa `go test ./...`: fallos pre-existentes/foreign documentados, no atribuidos a esta release.

## beta 0.1.0 - 2026-06-04

Primera beta pública de EspejoSync.

### Incluye
- Modelo de custodia: autoridad, custodio y colaborador; cambios con estados `draft`, `parked`, `applied`, `rejected`, `expired`.
- Sincronización por manifiesto SHA-256 con delta (`upload`/`delete`/`move`), subidas por chunks reanudables y soporte WebRTC cuando aplica.
- Interfaz web embebida (`//go:embed web`) con configuración inicial, proyectos, contactos/grants, parking y explorador de archivos.
- Red: LAN, Tailcat (WireGuard embebido) como opción remota recomendada en beta, y opciones avanzadas como Cloudflare Tunnel o FRP según el caso.
- Distribución: Windows (amd64, bandeja), Linux (amd64/arm64, bandeja), macOS (amd64/arm64, bandeja), Docker multi-arch (sin interfaz gráfica).

### Notas
- **Android**: no incluido en esta beta.
- El roadmap y las ideas futuras no tienen fechas comprometidas.
