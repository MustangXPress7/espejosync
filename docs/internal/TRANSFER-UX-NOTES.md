# Notas UX de transferencias (fase 24.5)

Fecha: 2026-12-08
Contexto: pruebas manuales en modo **sin servidor / directo**. Se tenía visual de ambas piezas a la vez: círculo de progreso en el proyecto y pastilla flotante de transferencias.

## Veredicto (prueba manual)

- La interfaz **sabe mostrar bien las bajadas** (descargas).
- La interfaz **no sabe mostrar bien las subidas** (envíos) por el momento.

## Sugerencia de mejora (owner)

- En cada proyecto, mostrar de **color azul las subidas** en el círculo de progreso, **reutilizando el mismo indicador** que ya se usa para las bajadas.
- En la **pastilla flotante de transferencias**, mostrar también las subidas con la misma claridad (todo lo necesario: dirección subida/bajada, estado, progreso/velocidad), reutilizando el patrón que ya funciona para bajadas.

## Pendientes apuntados (sin tocar en esta pasada)

- Se añadió por error la **solicitud por proyecto al servidor** (posible efecto colateral del cambio no commiteado en la invitación de proyectos alojados en `internal/server/projects.go`; reversible). Pendiente de concretar/revertir.
- **Al subir un archivo al servidor se interrumpe la conexión del mismo**. Posible relación con el `POST` de push sin timeout de frontend que queda abierto durante toda la transferencia; pendiente de aislar con log/detalle.

## Cambios de código relacionados (estado local, sin commit)

- `web/static/app.js`: gracia en `transferStore` para no cerrar polling en el primer `active:false` antes de ver progreso real (pull/auto-sync); toggle topbar de transferencias; `timeout:0` en push/pull remoto.
- `web/static/core/api.ts`: `fetchWithTimeout` no aborta con `timeout<=0`.
- `web/static/index.html` + `web/static/dist/*`: botón/badge de transferencias.
- `internal/server/projects.go`: ajuste de resolución de custodio en invitación de proyecto alojado (pendiente de validar; posible origen de la “solicitud por proyecto al servidor” reportada).
- Requiere recompilar exe para probar: `go build -o espejosync.exe .`
