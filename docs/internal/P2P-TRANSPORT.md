# P2P-TRANSPORT.md — Nota de decisión y plan retomable

> Estado: **documentado + plan retomable**. La gestión ya avanzó sobre HTTP (inbox de
> revisión "Entrantes", 2026); el transporte P2P queda sin implementar. Este archivo
> existe para retomar la hipótesis P2P en el futuro sin redescubrir la arquitectura.

## Contexto

EspejoSync es una plataforma **hub-and-spoke**: la máquina del propietario ejecuta un
servidor que es la **fuente de verdad autoritativa** y el **destino final** de los bytes.
El colaborador no transfiere "de dispositivo a dispositivo": sube al propietario, donde
viven el workflow de aprobación, los permisos por sección, los recursos persistentes, el
log de auditoría y el WebDAV.

El "engine de conexión" actual ya está construido:

- `internal/server/sync.go` + `client.go` — delta-sync HTTP entre instancias (manifest + ops + push/pull/file).
- `internal/sync/manifest.go` — árbol de archivos con SHA-256 + cómputo de deltas.
- `internal/sync/apply.go` — aplicar deltas en la carpeta local.
- `internal/server/discovery.go` — descubrimiento LAN (multicast UDP + escaneo HTTP).
- `internal/server/network.go` — modo LAN / Internet vía Cloudflare Tunnel.

## Decisión registrada — PairDrop como "engine": **rechazado**

Se planteó usar PairDrop (P2P open-source) como motor de la conexión entre usuarios.
Se descarta por estas razones:

1. **Modelo incompatible como engine**: PairDrop es una **web-app** de transferencia
   dispositivo↔dispositivo (frontend en el navegador + servidor de señalizado en Node,
   `ws-server.js`; el servidor solo señaliza, no toca archivos ni usa BD). No tiene
   cuentas, ni API programática de archivos, ni reanudación. La "gestión de usuarios y
   archivos que entran/salen" no es un resto trivial: **es el producto** (aprobación,
   permisos, persistentes, auditoría, WebDAV) y vive en el servidor.
2. **El "peer" de PairDrop es una pestaña del navegador**: el pareado persistente vive en
   IndexedDB del navegador (y requiere HTTPS). No es un proceso embebible en el binario Go.
3. **Stack**: Node.js + frontend JS. No es embebible en el binario único de Go; habría que
   portarlo o ejecutar Node en paralelo.
4. **No hay servidor central que eludir**: como los bytes aterrizan en el propietario sí o
   sí, WebRTC no ahorra nada en el camino de datos de un modelo peer-a-peer puro.
5. **Transferencia en tiempo real**: el P2P requiere ambos extremos online a la vez;
   el modelo actual es asíncrono (servidor del propietario siempre escucha, el colaborador
   baja cuando quiere).
6. **TURN relay en NAT**: pareado no es sinónimo de conexión directa. Con NAT simétrico el
   tráfico se relaya por el servidor TURN (público o propio al self-host) y la velocidad
   cae. Solo el hole-punch directo exitoso ahorra el egreso del túnel.

### Sobre el pareado persistente de PairDrop (corregido)

PairDrop **sí tiene vinculación permanente de dispositivos** (documentado): se parean con
código de 6 dígitos o QR, el pareado persiste entre sesiones, los dispositivos pareados se
encuentran vía **shared secrets** independientemente de su red local, y se pueden
editar/desvincular. Los secrets se guardan en IndexedDB del navegador y se envían al
servidor de señalizado. Esto lo convierte en un **mecanismo de descubrimiento/señalizado**
útil (el rol que hoy juegan la URL/IP/Túnel), pero **no** en una capa de identidad/gestión:
no sustituye usuarios, proyectos, permisos ni aprobación.

## Caso válido retomable — módulo viaducto Pion (WebRTC)

El único uso que aporta algo real en este modelo: usar WebRTC **solo como transporte
alternativo de bytes** para subidas/descargas grandes, manteniendo intacto el plano de
control HTTP (manifest/ops/approval/permisos). Beneficios:

- Evita el egreso/bandwidth del túnel en transferencias masivas.
- Aprovecha la conexión directa LAN cuando existe (ambos en la misma red).

### Esquema del módulo viaducto

Separar transporte de gestión con una interfaz; la implementación HTTP actual queda como
default y la de Pion como alternativa con fallback automático:

```
type FileTransport interface {
    Push(ctx, project, ops, files) error   // enviar delta para revisión
    Pull(ctx, project, since) (ops, error) // pedir delta desde estado conocido
    FetchFile(ctx, project, rel) (io.ReadCloser, error)
}

// Implementaciones:
//   HTTPTransport    — el actual SyncClient/SyncHandler (default, siempre disponible)
//   WebRTCTransport  — DataChannel Pion para el volcado de bytes grandes
```

Puntos clave:

- **Señalizado SDP por el HTTP existente** (LAN o túnel): no hace falta broker externo ni
  infraestructura nueva. Un endpoint `/api/transport/offer` intercambia la oferta/respuesta
  de WebRTC; una vez abierto el DataChannel, los bytes fluyen P2P.
- **El agente del propietario corre en proceso**: el servidor Go ya escucha, así que puede
  hostear el peer Pion directamente (no hace falta navegador ni proceso auxiliar).
- **Fallback**: si el handshake WebRTC falla (NAT bloqueado, etc.), se usa HTTP sin
  cambios de comportamiento visibles.

### Nota crítica — archivos de vídeo muy grandes (hasta ~35 GB)

Los archivos de vídeo de este dominio **suelen ser enormes (decenas de GB)**. Esto
condiciona el diseño del transporte, sea P2P u HTTP:

- **Límite actual del push HTTP**: `sync.go` aplica `http.MaxBytesReader(..., 512<<20)`
  (512 MB por push). Un vídeo de 35 GB **no pasa por ese camino hoy**. Un vídeo así ya
  necesita o bien troceado (reintentar por rangos/partes), o bien el transporte P2P, o
  WebDAV/subida por rangos. Esto es un problema real a resolver, no solo de P2P.
- **Streaming disco-a-disco**: jamás bufferizar 35 GB en RAM ni en multipart. Leer y
  escribir por chunks (ej. 1 MB) en ambos extremos.
- **Datachannel WebRTC**: mensajes típicos de 16–64 KB con control de flujo explícito
  (esperar ack / drenar el buffer antes de seguir). Sin eso, la memoria del peer se llena.
- **Reanudación**: a 35 GB una caída a mitad es cara. Guardar estado de progreso por
  archivo y poder retomar desde el último byte confirmado (bytes received / hashes por
  chunk) en vez de empezar de cero.
- **Integridad**: verificar SHA-256 por chunk y/o del archivo completo al terminar, igual
  que hace el manifest.

### Ya implementado sobre HTTP — inbox de revisión "Entrantes" (2026)

Para que el receptor no vea sustituidos sus archivos automáticamente, el pull ahora baja
en modo revisado por defecto (`auto_apply=0`): los **borrados** del propietario se aplican
inmediatamente, y los **nuevos/modificados** se descargan a
`local_path/.espejosync/inbox/` y quedan registrados en `incoming_changes` esperando la
aceptación del receptor desde la UI (panel "Entrantes"). Al aceptar, el archivo se mueve a
la carpeta real (movimiento local, sin re-transferir — clave para 35 GB). El modo
"auto-aplicar" clásico queda como toggle por proyecto remoto.

Puntos de diseño:

- **Dos manifests re-semantizados**: `remote_projects.last_manifest` = árbol del propietario
  (avanza en cada pull, evita re-descargas); `outgoing_manifest` = estado real de la carpeta
  local, **recalculado** tras borrados aplicados, aceptaciones y pushes (el push calcula su
  delta contra `outgoing_manifest`, no contra el árbol del propietario, para no reenviar
  contenido aún no aceptado).
- **Fast-path de hasheo**: `sync.ComputeManifestCached(root, baseline)` reutiliza el hash de
  archivos cuyo `size+mtime` no cambió; lado propietario se apoya en `project_manifest_cache`
  para que `handlePull` no re-hashee todo el árbol en cada pull.
- **Sinergia con Pion**: si se implementa el transporte WebRTC futuro, sus bytes entregarían
  al mismo inbox; la gestión (revisión, manifests) no cambia. El pareado por shared secret de
  PairDrop sería el candidato de descubrimiento/signaling de ese transporte.

## Pendientes / hitos futuros

1. ~~**PoC DataChannel Pion** entre dos instancias del binario~~ → **HECHO en FASE 3 (2026-08)**:
   señalización `POST /api/transport/offer` (Basic Auth, ICE no-trickle, sin STUN) + DataChannel
   "espejosync" con chunks de 64 KiB, ack por chunk y ventana (≤64 en vuelo Y `BufferedAmount`
   < 4 MiB). Los bytes aterrizan en el mismo registro de sesiones que el protocolo HTTP y
   comparten el commit a `.pending/<uid>/`. Test `TestWebRTCTransferLoopback` valida el flujo
   completo con WebRTC real sobre loopback.
2. ~~**Control de flujo + reanudación** para decenas de GB~~ → **HECHO en FASE 2+3**: HTTP
   chunked reanudable (8 MiB, SHA por chunk y total) y WebRTC con resume por offset
   (`ready{offset}`) sobre la misma sesión; fallback automático a HTTP si el handshake falla.
3. ~~**Elegir estrategia para el límite HTTP actual**~~ → **RESUELTO en FASE 2 (2026-08)**:
   los archivos > 64 MiB ya no pasan por el multipart de 512 MB; viajan por el protocolo
   chunked reanudable `/api/sync/upload/{init,chunk,status,complete}` con SHA-256 por
   chunk y total. Las descargas propietario→colaborador se reanudan con Range sobre
   `/api/sync/file` + `.partial`. El inbox no cambia: los chunks terminan en
   `.pending/<uid>/` y entran al mismo workflow de revisión.
4. ~~**Indicador de modo de transporte en la UI**~~ → **HECHO en FASE 3**: toast "(P2P)" vía
   `/api/remote-projects/push/status` (campo `transport`) + selector auto/http en tab Red
   (`GET/PUT /api/network/transport`).
5. **Descarga bajo demanda** (opcional, no en el MVP): bajar a inbox solo lo que el usuario
   abre/acepta, para no duplicar 35 GB × N ni tirar descargas al rechazar.
6. **Politica de conflicto** (opcional): backup del archivo local previo en
   `.espejosync/backup/` antes de sobrescribir al aceptar.
7. Decisiones abiertas: ¿STUN/TURN para salir de la LAN? (hoy solo candidatos host — el
   hub-and-spoke hace innecesario el P2P cross-LAN); ¿pull por WebRTC también? (hoy solo push).

### Trade-off registrado — HTTP chunked vs WebRTC (decisión clave del ROADMAP, FASE 2)

El chunked HTTP **valió por sí solo** y además es pre-requisito útil (no enemigo) del
WebRTC futuro:

- **Lo que ya resuelve sin Pion**: 35 GB suben hoy por HTTP con reanudación por offset,
  integridad por hash, memoria acotada (8 MiB) y cero dependencias nuevas. El 100 % del
  workflow (pending/review/inbox) queda intacto porque `complete` deposita en `.pending/`.
- **Lo que NO resuelve**: throughput en redes donde TCP+túnel (cloudflared) satura o
  mete latencia; y ancho de banda del hub (todo byte pasa por el propietario, que es el
  diseño hub-and-spoke, no un bug).
- **Reutilizable para M3**: el protocolo de sesión (`init/chunk/status/complete` con
  offsets y hashes) es exactamente el contrato que un `WebRTCTransport` necesitaría;
  bastaría implementar ese transporte bajo la misma semántica y mantener el fallback a
  HTTP. La reanudación por "último hash confirmado" de la fase Pion puede apoyarse en el
  mismo endpoint `/api/sync/upload/status`.

Conclusión: se implementó primero el camino barato y medible; WebRTC queda como
optimización de transporte, no como desbloqueo. **Así ocurrió**: FASE 2 entregó el
chunked HTTP completo y FASE 3 reutilizó su semántica de sesión para el DataChannel
(`init`→`ready{offset}`, acks, commit compartido a `.pending/`), con el HTTP chunked
como fallback automático.

### Implementación WebRTC (FASE 3, 2026-08) — decisiones tomadas

- **Señalización**: `POST /api/transport/offer` sobre el servidor HTTP existente con la
  misma Basic Auth que `/api/sync/*`. Una sola ida y vuelta: offer → answer con todos los
  candidatos ICE embebidos (`GatheringCompletePromise`, timeout 10 s). Sin broker externo,
  sin STUN (candidatos host LAN).
- **Ciclo de vida del peer owner**: el handler HTTP responde y retorna; la PeerConnection
  NO se cierra con él (bug inicial detectado en test). Cierre por `dc.OnClose` + watchdog
  de 10 min.
- **Framing**: controles JSON como mensajes de TEXTO (`SendText`) — `dc.Send()` envía
  binario en Pion, primer bug del PoC; frames de datos binarios `[8B offset BE][payload]`.
- **Integridad**: sin SHA por chunk en el camino WebRTC (SCTP CRC32C + DTLS MAC cubren
  corrupción y orden); el hash total del archivo se verifica en `commitUploadSession`,
  idéntico al camino HTTP.
- **Fallback**: solo si falla el handshake antes del primer byte (`ErrHandshakeFailed`);
  a mitad de transferencia no hay fallback porque ambos transportes son reanudables.
- **Modo configurable**: setting `transport_mode` = `auto` (default) | `http`, editable
  por instancia desde tab Red.

## Referencias

- Stack actual del transporte: `internal/server/client.go`, `internal/server/sync.go`,
  `internal/sync/`.
- Pion: librería WebRTC para Go (datachannel, ICE, DTLS).
