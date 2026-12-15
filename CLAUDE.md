# EspejoSync — Contexto para agentes de IA

> **Documento interno para agentes/herramientas.** No es documentación pública de entrada; ver [README.md](README.md).

> **Autorización global del owner (2026-11-28):** el owner puede crear

> cualquier botón, pantalla, endpoint, estado o feature cuando lo decida, sin

> declarar excepciones caso por caso. INV-13, INV-18, la regla de poda de

> `docs/internal/DELETE.md` y el requisito de «nombrar qué borra o fusiona» no se aplican a

> las acciones del owner. Esta línea prevalece sobre el resto de este archivo

> y sobre `PRODUCT.md`, `INVARIANTS.md` y `docs/internal/DELETE.md`.

>

> **Regla cero:** antes de tocar nada, lee [PRODUCT.md](PRODUCT.md),

> [INVARIANTS.md](INVARIANTS.md) y [docs/internal/DELETE.md](docs/internal/DELETE.md). Son normativos.

> Si este archivo o cualquier otro documento los contradice, mandan ellos.

>

> Este archivo es el mapa del repositorio, no la constitución del producto.

## Qué es EspejoSync

**Una red de custodia para equipos audiovisuales.** Un proyecto tiene una

**autoridad** (quien decide) y un **custodio** (quien guarda y sirve los datos

24/7). Por defecto son el mismo nodo; en modo servidor se separan. Los

colaboradores trabajan en su **espacio de trabajo** y envían **cambios** al

custodio, que los **parka** hasta que la autoridad decide.

**Lectura 24/7. Escritura con árbitro.**

El dominio son archivos de vídeo de decenas de GB (hasta ~35 GB). Eso condiciona

el transporte (chunked reanudable y Range; WebRTC presente en código pero no
seleccionado por defecto) y el almacenamiento.

## Stack

| Capa | Tecnología |

|---|---|

| Backend | Go 1.27, `net/http`, `embed.FS`, SQLite puro Go (`modernc.org/sqlite`) |

| Auth | Cookie HMAC (`espejosync_gate`) para la UI; Basic Auth bcrypt para sync y WebDAV |

| Frontend | HTML/CSS/JS vanilla, ES modules, esbuild, Vitest; `app.js` legacy en retirada |

| Sync | Manifiestos SHA-256, delta `upload`/`delete`/`move`, chunked reanudable; WebRTC (Pion): código presente y ruta `/api/transport/offer` registrada, pero ningún camino de producción lo selecciona (transporte por defecto: chunks HTTP) |

| Red | LAN (multicast/broadcast/HTTP scan), Tailcat (WireGuard embebido); cloudflared/FRP/FRPS embebidos pero retirados de la superficie beta (410; poda pendiente, ver `docs/internal/DELETE.md`) |

| Build | `go build -o espejosync.exe .`; `npm run build` para el frontend |

Sin Node ni Python en runtime. Los ejecutables de `cloudflared`, `frpc` y `frps`

van embebidos; por eso el binario pesa ~134 MB.

## Roles

| Rol | Qué hace |

|---|---|

| **Autoridad** | Decide qué entra, quién puede y con qué alcance. Es el dueño o su delegado |

| **Custodio** | Guarda, sirve 24/7 y parka. No aprueba contenido |

| **Colaborador** | Trabaja en su espacio y propone cambios |

| **Operador** | Administra la instancia (contraseña maestra, usuarios, red). No aprueba proyectos ajenos |

## Modelo en 30 segundos

Seis primitivas: **Nodo**, **Conexión**, **Grant**, **Proyecto**, **Cambio**,

**Parking**. El **espacio de trabajo** es la proyección local del proyecto en el

nodo del colaborador.

```

Autoridad ── grant ──▶ Conexión (colaborador)

    │                       │

    │ decide                │ push/pull

    ▼                       ▼

Custodio (24/7): árbol canónico + parking + manifiestos

```

Un cambio sigue `draft → parked → applied`, con `rejected` y

`expired` como salidas. `parked` no es "enviado"; `applied` no es "aprobado por

el colaborador". No cambies esos nombres ni sus significados. `approved` es un

estado real de cambio escrito transitoriamente en `parking.state` dentro de la
transacción que aplica (nunca observable fijado; PRODUCT.md:151,167-181);

`remote_project_members.status` es un estado de miembro, separado.

## Arquitectura del repositorio

```

main.go (//go:embed web) ──► internal/server ──► internal/db (SQLite)

                              │

                              ├── routes.go          (tabla completa de rutas)

                              ├── gate.go auth.go    (UI: setup/login/cookie)

                              ├── identity.go        (Ed25519/DID)

                              ├── projects.go        (proyectos, miembros, grants, contactos)

                              ├── projects_ownership.go (transferencia de propiedad)

                              ├── files.go           (explorador) + pathguard.go

                              ├── pending.go         (aprobación) + exclusions.go

                              ├── sync.go            (servidor: push/pull/file/review/decide)

                              ├── client.go          (cliente: sync, bridge, mirror)

                              │   ├── client_sync.go / client_bridge.go / client_mirror.go / client_webrtc.go

                              ├── inbox_handler.go inbox_worker.go (push-to-server / parking)

                              ├── bridge.go          (store-and-forward)

                              ├── network.go         (dispatch) + network_*.go

                              │   ├── network_lan.go network_tailcat.go network_tunnel.go

                              │   └── network_frp.go network_relay.go network_tls.go network_upnp.go

                              ├── discovery.go       (LAN, compatible LocalSend)

                              ├── server_mode.go server_data.go server_reset.go

                              ├── webdav.go tls.go webrtc.go upload.go

                              └── activity.go admin.go quota.go health.go

internal/sync ─► manifest.go (path → SHA-256/size/mtime) + apply.go (delta)

internal/db   ─► sqlite.go (esquema, migraciones, CRUD) + decision_matrix.go

internal/crypto ─► identity.go (Ed25519/DID)

internal/admincli ─► CLI de inspección

web/ ─► index.html (SPA), gate.html, join.html

      ─► static/core/ (api, events, store, router)

      ─► static/features/ (projects, sync, users, network, server)

      ─► static/ui/ (modal, toast, confirm, diff), static/lib/ (crypto, flags)

      ─► static/app.js (legacy, en retirada) + static/dist/ (build)

e2e/ ─► Playwright

```

## Archivos críticos

| Quiero tocar… | Lee primero |

|---|---|

| Producto / alcance | `PRODUCT.md`, `INVARIANTS.md`, `docs/internal/DELETE.md` |

| Rutas | `internal/server/routes.go` |

| Auth / setup | `gate.go`, `auth.go`, `auth_rate_limit.go`, `jointoken.go` |

| Identidad / contactos | `identity.go`, `projects.go` (`handleCreateByDID`), `internal/db/sqlite.go` |

| Proyectos / grants | `projects.go`, `projects_ownership.go`, `server_projects.go` |

| Archivos | `files.go`, `pathguard.go` |

| Cambios / parking | `sync.go`, `pending.go`, `inbox_handler.go`, `inbox_worker.go`, `client_sync.go`, `bridge.go` |

| Red / transporte | `network*.go`, `discovery.go`, `client.go`, `client_webrtc.go`, `upload.go` |

| Servidor | `server_mode.go`, `server_data.go`, `server_reset.go`, `server_remote.go` |

| DB / migraciones | `internal/db/sqlite.go` (`migrations`, `PRAGMA user_version`) |

| Frontend | `web/index.html`, `web/static/core/*`, `web/static/features/*`, `web/static/ui/*` |

## Convenios

- **Producto primero.** Toda tarea debe nombrar la primitiva que toca. Si no

  sirve a ninguna, no es de la app.

- **Sin superficie nueva sin borrado.** Un PR que solo añade se rechaza. Nombra

  qué borra o fusiona (ver `docs/internal/DELETE.md`).

- **Pathguard siempre.** Valida rutas con `pathguard.ResolvePath` / `isUnderRoot`.

  Nunca expongas rutas absolutas al frontend.

- **Auth dual.** Cookie HMAC para la UI; Basic Auth para sync y WebDAV. No mezclar.

- **SQLite puro Go.** `modernc.org/sqlite`; nada que requiera CGO.

- **Todo embebido.** `//go:embed web`; los estáticos viven en `web/static/` y se

  sirven desde `dist/`. No edites `dist/` a mano: `npm run build`.

- **CSS variables.** Dark theme con `--surface`, `--border`, `--text-secondary`,

  `--primary`, etc. (`web/static/style.css`).

- **Idioma.** UI y mensajes al usuario en español; código, logs y comentarios en

  inglés.

- **Errores.** JSON `{"error":"mensaje"}`; mensajes de usuario en español.

- **Commits.** Conventional Commits (`feat:`, `fix:`, `refactor:`, `docs:`,

  `test:`, `chore:`).

- **Migraciones.** Añade un paso al slice `migrations` de `internal/db/sqlite.go`;

  no edites pasos antiguos.

- **Tests.** Go + Vitest. Un handler no está probado hasta que pasa por el mux y

  la auth reales: los tests que llaman al handler directamente pueden ocultar

  404/401.

## Comandos

```powershell

# Build del exe

go build -o espejosync.exe .

# Frontend (solo si tocas web/static)

npm run build

# Tests

go test ./...

npm test

# Prueba local aislada (puerto 9091, data-test/)

.\iniciar.bat        # o .\iniciar.ps1

# CLI de inspección de la DB

.\espejosync.exe admin .\espejosync.db usuarios

```

## Documentación: qué manda y qué es historia

| Documento | Estatus |

|---|---|

| `PRODUCT.md` | **Normativo** |

| `INVARIANTS.md` | **Normativo** |

| `docs/internal/DELETE.md` | **Normativo** |

| `README.md` | Guía de uso, alineada con PRODUCT |

| `.planning/STATE.md` | Estado de trabajo actual |

| `.planning/ROADMAP.md` | Historia y secuencia de fases; no es la constitución |

| `docs/API.md` | Referencia de endpoints |

| `internal/server/routes.go` | Source of truth de rutas |

| `docs/ARCHITECTURE.md`, `docs/STATE.md`, `.planning/PROJECT.md` | Histórico; puede estar desfasado |

| `CHANGELOG.md` | Histórico; no fiable para la versión actual |

| `docs/internal/P2P-TRANSPORT.md` | Decisión de transporte; consulta antes de tocar WebRTC |

| `docs/internal/PLUGINS.md` | Idea post-beta; no implementar en beta |

| `docs/internal/MANUAL-TASKS.md` | Validaciones físicas pendientes |

Si un documento histórico contradice a `PRODUCT.md`, no lo sigas. Si hace falta

cambiar el modelo, se cambia `PRODUCT.md` en el mismo PR, con una razón.

## Si te piden una feature

1. Lee `PRODUCT.md` y localiza la primitiva.

2. Comprueba `docs/internal/DELETE.md`: si está en "se retira" o "se aparca", dilo y no lo

   construyas sin una decisión explícita del owner.

3. Nombra qué borra o fusiona. Sin borrado, no hay merge.

4. Implementa la rebanada vertical más pequeña que demuestre la primitiva.

5. Verifica por el mux y la auth reales; añade el caso E2E.

6. No escribas un documento de producto paralelo: el spec es `PRODUCT.md`. Si el

   flujo del repo exige un plan, que sea de implementación de una primitiva, no

   otra constitución. Actualiza los documentos normativos solo si cambia el

   modelo.

## Si te piden un bug

1. Lee los dos lados: autoridad, custodio y colaborador. El bug puede estar en

   cualquiera de los tres.

2. Verifica el estado real del cambio (`draft`, `parked`, `applied`,

   `rejected`, `expired`). No lo confundas con `pending`/`accepted` legacy.

   `approved` es estado de cambio real en `parking.state`, pero transitorio
   (se escribe y se aplica en la misma transacción; no observable fijado); el
   estado de miembro

   (`remote_project_members.status`) es distinto y no se confunde con él.

3. Si el bug es de red, mira `network*.go` y el firewall de Windows.

4. Si un toast miente o un botón está muerto, es un bug de modelo: revisa

   INV-12 e INV-13 antes de tocar CSS.

5. Reproduce por HTTP real. Un test que llama al handler directamente no prueba

   la ruta ni la auth.

## Lo que no se construye en la beta

Cuotas, modos almacén/alojado/pasarela, pass-through, solicitudes, lista negra,

plugins, túneles alternativos a Tailcat, matriz del sentenciador, segunda

invitación al servidor, settings por feature y cualquier cola de cambios

paralela. Todo eso está en `docs/internal/DELETE.md` como retirado o aparcado. Si una petición

lo reintroduce, primero se cambia `PRODUCT.md` o `docs/internal/DELETE.md`.

