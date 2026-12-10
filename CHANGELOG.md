# Changelog

## beta 0.2.0 - 2026-12-10

### Transferencias (fase 24.5)
- Pastilla compacta en la topbar con detalle desplegable y estado vacio explicado.
- `Eliminar` quita la fila y limpia su estado (transferencias completadas y fallidas); no borra archivos.
- Causas reales en lugar del mensaje generico.
- Las transferencias inactivas no aparecen como en curso ni fallidas; las fallas antiguas o huerfanas se limpian.
- Estado honesto (INV-12); sin endpoints ni colas nuevas.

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
