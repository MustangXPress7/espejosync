# API Reference

> **Puntero.** La referencia completa y mantenida de endpoints vive en
> [`docs/API.md`](docs/API.md). Sus fuentes de verdad son `internal/server/routes.go`
> (`registerRoutes`) y `internal/server/server.go` (`Start`).
>
> Este archivo se conserva como índice de raíz por conveniencia; no vuelvas a
> duplicar contenido de endpoints aquí (riesgo de divergencia). Si ves algo
> desactualizado, corrige `docs/API.md`.

## Resumen por áreas

| Área                 | Endpoints (detalle en `docs/API.md`)                                   |
|----------------------|------------------------------------------------------------------------|
| Gate (UI, cookie)    | `POST /api/gate/setup|validate`, `GET /api/gate/status`, `POST /api/gate/lock` |
| Proyectos            | CRUD `/api/projects` + miembros + invites + join + persistent + activity + snapshots |
| Archivos             | `GET/POST/DELETE /api/files?...` (explorador por proyecto)              |
| Sync entre instancias| `/api/sync/push|pull|file|manifest|review|decide|upload/*` (Basic Auth) |
| Bridge               | `/api/bridge/push|pull` (Basic), `/api/bridge/status|enable|disable` (gate). El reenvío al owner es interno (`BridgeForwardLoop` → `/api/sync/push` real) |
| Remote projects      | CRUD `/api/remote-projects` + push/pull + incoming + auto-apply         |
| WebDAV               | `/webdav/<user>/` (Basic Auth)                                          |
| Red / túneles        | `/api/network`, `/api/network/transport`, transport/offer, `/api/cert/ca`, TLS regenerate/custom, health/version |

## Configuración (`config.yaml`)

```yaml
server:
  host: "0.0.0.0"
  port: 8080

storage:
  root_path: "./data"

database:
  path: "./espejosync.db"

tls:
  enabled: true
  auto: true          # Genera cert autofirmado (IsCA) si faltan cert_path/key_path
  cert_path: ""
  key_path: ""
```

## Formato de error

```json
{"error": "human readable message"}
```

Códigos HTTP habituales: `400` (request inválido), `401` (auth), `403`
(permisos), `404`, `409` (conflicto/resume), `500`, `503` (DB/indisponible).