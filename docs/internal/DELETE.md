# DELETE — la poda de EspejoSync

> Lista normativa de lo que se retira, se fusiona o se aparca. **Retirar**
> significa dejar de servir y de mantener; no significa necesariamente borrar el
> archivo el primer día. Si algo de esta lista vuelve, necesita una decisión
> explícita y una entrada nueva aquí.
>
> Revisión: 2026-11-03.

## La regla de poda

**Cada superficie nueva debe borrar o fusionar otra.** Sin borrado, no hay
merge. Un PR que solo añade no se acepta.

## Se queda (núcleo)

- Proyectos, custodia del dueño y revisión.
- Parking durable y espacio de trabajo.
- Conexión mutua por QR o enlace y grants.
- Tailcat como camino por defecto.
- Eventos con audiencia y estado.
- Papelera, backups y snapshots manuales (seguridad, no workflow).
- Pathguard, rate-limit, cookies y aislamiento por proyecto.
- El espejo de lectura que sirve el custodio en modo servidor: es el mismo custodio sirviendo el estado aprobado bajo un grant válido, no una réplica ni un custodio adicional (no cae bajo «múltiples custodios o réplicas»).
- Binario único, SQLite puro Go y `//go:embed`.

## Se retira de la beta

| Qué | Por qué | Qué lo sustituye |
|---|---|---|
| Segunda invitación al servidor por proyecto | El servidor es custodio, no portero | Conexión al nodo + grant de la autoridad |
| enlace LAN y dirección Tailcat separados en el modal de invitación | Dos caminos para lo mismo; el token firmado ya lleva la dirección del custodio y evita una credencial paralela | un solo enlace firmado |
| Aprobación de contenido por admin del servidor | El servidor no decide contenido | Solo rechazo por capacidad o política |
| `applied` temporal + auto-revert de review | Rompe "nada entra sin aprobación" | El cambio espera en parking |
| Ruta `/api/sync/review`, `SetPendingChangeApplied` y `RevertExpiredLoop` (24.7-10) | Superficie duplicada con `decide`; el camino temporal de revisión se retiró | `/api/sync/decide` (approve/reject definitivo, sin ventana de auto-revert) |
| Snapshots automáticos del review | Solo existen para el auto-revert | Backup interno, fuera del workflow |
| Matriz del sentenciador | Es una UI para un modelo de permisos confuso | Capacidades calculadas por rol |
| Force-push como feature | Política del cambio | Estados y política del proyecto |
| Lock de archivo (reserva por colaborador) | — | Entra en Phase 24.20 como "estado de cambio reservado" dentro de la política del proyecto (no feature nueva de WebDAV) |
| Cuotas, modos almacén/alojado/pasarela, solicitudes y lista negra | Es hosting completo, no beta | Post-beta |
| Cloudflare quick/named, FRP, FRPS, UPnP y Pangolin | Demasiados caminos y poca validación | Tailcat primero; LAN como proveedor. (Nota factual 24.18: remnants de c?digo/embeds FRPC/cloudflared/frps podados f?sicamente; clasificaci?n retirada intacta.) |
| Plugins | Plataforma antes de producto | Post-beta |
| Settings por feature | El menú refleja subsistemas | Tres superficies |
| Alertas como sistema separado | Se contradice con toasts y actividad | Un bus de eventos |
| Botones "invitar" muertos | La acción no es posible | Capacidades |
| Solicitud de contacto sin cierre | Estados pendientes para siempre y tarjetas duplicadas | Solicitud por DID + respuesta del peer (INV-09) |
| `pending_inbox`, `incoming_changes` y `bridge_queues` como colas separadas | Tres implementaciones de una idea | Una cola de parking |
| Token de invitación de solo lectura (decisión B+C, 2026-12-02) | El invitado necesitaba una segunda invitación para enviar cambios | Un único token firmado: grant de lectura y escritura, siempre con aprobación de la autoridad |
| `project_extension_rules` (tabla, endpoint `?view=rules`, UI de proyecto) | Reglas de extensión duplicaban superficie global; violaban aislamiento por proyecto (INV-16) | Reglas globales en `settings.extension_rules` (única superficie) |
| Atajo `HasActiveRemoteProject` en `handlePull` | Una fila `remote_projects` es una ruta, no un grant | Verificación del token firmado por el middleware |
| Feature flags de rollout | Duplican caminos | Se retiran al cerrar la migración |

## Se fusiona

| Qué | En qué |
|---|---|
| contactos + DID + invitaciones + tokens | Conexión + grant |
| bridge + inbox + bandeja del servidor | Parking |
| `server_mode` + hosting + relay | Rol de custodio |
| "Copias" + `local_backups` + incoming | Espacio de trabajo |
| actividad + alertas + toasts | Bus de eventos |
| persistentes + exclusiones + lock | Política del proyecto y estados del cambio |
| LAN + Tailcat + Cloudflare + FRP | Un solo dialer |
| delegación Ed25519 paralela de la invitación + token HMAC local | token de invitación firmado por la autoridad |

Por qué: la credencial paralela exigió tres parches (vinculación del DID del
dueño, alineación del TTL y corroboración) y aun así falló en producción porque
los fixtures sembraban valores que el camino de producción nunca escribía.

## Se aparca (post-beta)

- Pass-through (`retention=forward-only`).
- Cuotas por proyecto o usuario.
- Múltiples custodios o réplicas.
- Autoridad delegada (si no entra barata en beta).
- Túneles alternativos y plugins.
- Métricas, webhooks y notificaciones push.
- App móvil.

## Cómo saber si una feature pertenece a la app

1. ¿Es una primitiva o una vista de una primitiva?
2. ¿A qué primitiva sirve? Si no sirve a ninguna, no es de la app.
3. ¿Qué borra o fusiona? Si no borra nada, es sospechosa.
4. ¿Cabe en la frase de `PRODUCT.md`? Si necesita un párrafo, no cabe.

## Checklist de PR

- [ ] Nombra la primitiva que toca.
- [ ] Nombra qué borra o fusiona.
- [ ] Nombra el invariante que protege.
- [ ] Pasa el gate E2E de tres nodos.
- [ ] Si cambia el modelo, actualiza `PRODUCT.md`, `INVARIANTS.md` o `DELETE.md`.
