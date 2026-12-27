# PRUNE-INVENTORY — mapa de poda

> Qué se retira de [DELETE.md](DELETE.md), dónde vive y en qué orden. No es un
> plan de producto: es la lista de trabajo para que la poda no rompa el núcleo.
>
> Revisión: 2026-11-03.

## Regla

Cada corte: **un commit, un gate, una superficie retirada**. Si un corte rompe
el núcleo, se revierte y se parte en dos. No se borra código sin saber qué lo
sustituye.

## Corte 0 — Proceso (hecho)

- Roadmap y estado viejos renombrados a `ROADMAP-2026-11.md` /
  `STATE-2026-11.md`.
- Roadmap nuevo de tres fases en `.planning/ROADMAP.md`.
- `STATE.md` de una página.
- `state.json`, `milestone.lock` y el sentinel viejos apartados.
- Este inventario.

## Corte 1 — Superficie de opciones (bajo riesgo)

| Retirar | Dónde vive | Acción | Sustituto |
|---|---|---|---|
| Cuotas | `internal/server/quota.go`, `/api/projects/quota`, UI de proyecto | Ocultar y devolver 410 | Post-beta |
| Modos almacén/alojado/pasarela | `server_mode.go`, settings `storage_mode`, UI Rol | Ocultar; `server_mode` queda como rol custodio | Rol de custodio |
| Pass-through | settings/DB | No crear; no hay código | `retention=forward-only` post-beta |
| Cloudflare / FRP / FRPS / UPnP | `network_tunnel.go`, `network_frp.go`, `network_relay.go`, `network_upnp.go` (backend eliminado 24.18-01), paquetes embebidos cloudflared/frpc/frps (eliminados 24.18-02), UI Red | Eliminado; dejar solo Tailcat | Tailcat |
| Plugins | `PLUGINS.md` | Solo doc; no implementar | Post-beta |
| Settings por feature | `web/index.html`, `feature_flags.go`, `lib/feature-flags.ts` | Reducir a Persona / Nodo / Proyecto | Tres superficies |
| Matriz del sentenciador | `sentenciador.go`, `internal/db/decision_matrix.go`, `features/sync/changes.js`, `sentenciador.css` | Sustituir por capacidades calculadas | `can_*` |

## Corte 2 — Colas y parking (medio)

| Unificar / retirar | Dónde vive | Acción |
|---|---|---|
| `pending_changes`, `incoming_changes`, `bridge_queues`, `pending_inbox` | `sync.go`, `inbox_handler.go`, `inbox_worker.go`, `bridge.go`, `client_*.go`, `db/sqlite.go` | Una sola entidad `change` y una sola cola durable |
| `applied` + auto-revert | `sync.go` (`handleReview`, `handleDecide`), `pending.go`, `snapshots.go`, `RevertExpiredLoop` | El cambio espera `parked`; nada entra al árbol sin decisión |
| Segunda invitación al servidor | `server_invites.go`, `incoming_shares`, `features/users/invitations.js`, `card-invite.js` | Conexión al nodo + grant de la autoridad |
| Aprobación de contenido por servidor | `pending.go`, `sync.go` | El custodio solo rechaza por capacidad/política |

## Corte 3 — Conexión + grant (medio-alto)

| Unificar | Dónde vive | Acción |
|---|---|---|
| Contactos + DID + invitaciones + tokens | `projects.go` (`handleCreateByDID`), `identity.go`, tabla `contacts`, `did_dialog.js`, `invitations.js`, `card-invite.js` | Una `connection` y un `grant` |
| Solicitud de contacto unilateral | `handleCreateByDID`, `incoming_shares` | QR/enlace mutuo; sin estados pendientes |
| Botones muertos | `index.html`, `app.js` | Render por capacidades; si no se puede, no existe |

## Corte 4 — Espacio de trabajo (alto)

| Añadir / recuperar | Dónde vive | Acción |
|---|---|---|
| Espacio de trabajo | `client_sync.go`, `incoming_changes`, UI "Copias"/"Entrantes" | Copia local con versiones y rechazos |
| Rechazo local sin veto | `client_*`, `sync.go`, UI | El colaborador no aplica a su copia; el proyecto no cambia |
| Copias | `local_backups`, `.espejosync/backup`, UI "Copias" | Una vista del workspace, no un sistema aparte |

## Qué no se toca

- Proyectos, custodia del dueño, revisión, parking, workspace.
- Tailcat como camino por defecto.
- Pathguard, rate-limit, cookies, aislamiento por proyecto.
- Binario único, SQLite puro Go, `//go:embed`.
- El gate E2E de tres nodos.

## Cómo verificar un corte

1. `go build ./...`.
2. `npm test` (Vitest + vectores de crypto).
3. Gate E2E de tres nodos: autoridad, custodio y colaborador.
4. Revisar que la superficie retirada ya no se sirve ni se pinta.
5. Si el corte toca un invariante, actualizar `INVARIANTS.md` en el mismo PR.
