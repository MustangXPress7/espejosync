# API Reference — EspejoSync

> Referencia completa de endpoints. El **source of truth** es
> `internal/server/routes.go` (`registerRoutes`). Este documento se
> autogenera conceptualmente de ahí y debe actualizarse cuando cambies
> routing.

Convenciones:

- Todos los endpoints `/api/...` (salvo los marcados `Auth: ninguno` o
  `Auth: token`) requieren el **gate cookie** (`espejosync_gate`).
- Los endpoints `/api/sync/*` y `/webdav/*` requieren **HTTP Basic Auth**
  contra `users.password_hash`.
- Respuestas JSON. Errores: `{"error":"mensaje en español"}`.
- Límite de body en upload (files handler): 100 MB.
- Límite de body en push (sync handler): 512 MB.

## Resumen por categoría

| Categoría       | Paths                              |
|-----------------|------------------------------------|
| Gate / auth UI  | `/api/gate/*`, `/api/user/*`       |
| Perfil operador | `/api/user/profile`, `/api/user/profile/update` |
| Proyectos       | `/api/projects*`                   |
| Miembros        | `/api/projects/members`, `/api/projects/known-members` |
| Invitaciones    | `/api/projects/invites`, `/api/invites/*` |
| Unirse (LAN/Internet) | `/api/project/join*`        |
| Archivos        | `/api/files`, `/api/files/`       |
| Pendientes      | `/api/projects/pending`            |
| Persistentes    | `/api/projects/persistent`         |
| Exclusiones    | `/api/projects/exclusions`, `/api/sync/exclusions` |
| Ping status    | `/api/projects/ping-status`, `/api/sync/ping-status` |
| Papelera       | `/api/trash`, `/api/trash/restore`, `/api/trash/purge` |
| Actividad       | `/api/activity`                    |
| Usuarios        | `/api/users/*`                     |
| Contactos       | `/api/contacts`                    |
| Red             | `/api/network/*`, `/api/network/peers`, `/api/network/discovery` |
| Shares LAN      | `/api/network/share*`              |
| Sync            | `/api/sync/*`                      |
| WebDAV          | `/webdav/*`                        |
| Ubicación física | `/api/projects/location`          |
| HTML estático   | `/`, `/gate`, `/dashboard`, `/join`, `/static/*` |

---

## Gate / auth

### GET `/api/gate/status`
Auth: ninguno.

```json
{ "configured": true, "unlocked": true }
```

### POST `/api/gate/setup`
Auth: ninguno. Solo funciona si no hay master password.

```json
{ "password": "min4chars", "display_name": "Juan", "network_mode": "lan|internet" }
```

Crea el master hash, crea el usuario operador con ese display_name, genera
gate_secret y join_secret, persiste en BD, devuelve 200 + set cookie.

### POST `/api/gate/validate`
Auth: ninguno.

```json
{ "password": "..." }
```

Verifica contra `master_password_hash`. Si OK, set cookie.

### POST `/api/gate/lock`
Auth: ninguno (pero suele llamarse con cookie). Limpia la cookie.

### GET `/api/user/profile`
Auth: gate.

```json
{ "id": 1, "username": "Juan" }
```

### PUT `/api/user/profile/update`
Auth: gate.

```json
{ "display_name": "Juan Ramírez" }
```

---

## Proyectos

### GET `/api/projects`
Auth: gate.

Query params opcionales:
- `id=<int64>` → devuelve un solo proyecto.

Sin `id`: lista de proyectos donde el usuario es owner o miembro.

### POST `/api/projects`
Auth: gate.

```json
{ "name": "...", "description": "...", "storage_path": "C:\\Proyectos\\MiProj" }
```

Crea proyecto + añade al operador como miembro rw de `/`.

### DELETE `/api/projects?id=X`
Auth: gate. Solo el owner.

### PUT `/api/projects/location`
Auth: gate. Solo el owner.

```json
{ "project_id": 1, "location": "D:\\NuevoPath" }
```

Cambia `storage_path`. Crea el directorio si no existe.

### POST `/api/projects/snapshot`
Auth: gate. Solo el owner (o admin).
```json
{ "project_id": 1, "name": "backup-2026-08-23" }
```
`name` opcional; si falta se usa timestamp UTC `YYYYMMDD-HHMMSS`. Crea snapshot completo del árbol canónico (excluye `.espejosync/` y `.pending/`) bajo `.espejosync/snapshots/<name>/`. Respuesta: `{ "name": "...", "files": N, "bytes": M, "message": "..." }`.

### GET `/api/projects/snapshots?id=1`
Auth: gate. Solo el owner (o admin).
Lista snapshots: `[{"name": "...", "files": N, "bytes": M, "created": "2026-08-23T12:34:56Z"}]`.

### POST `/api/projects/snapshot/restore`
Auth: gate. Solo el owner (o admin).
```json
{ "project_id": 1, "name": "backup-2026-08-23" }
```
Restaura el árbol canónico desde el snapshot. Primero crea un **snapshot de seguridad** `pre-restore-<ts>` con el estado actual; luego reemplaza el árbol (borra archivos no en el snapshot, sobrescribe/crea los del snapshot). Invalida `project_manifest_cache`. Respuesta incluye `safety_snapshot`.

### POST `/api/projects/snapshot/delete`
Auth: gate. Solo el owner (o admin).
```json
{ "project_id": 1, "name": "backup-2026-08-23" }
```
Elimina el directorio del snapshot.

---

## Miembros

### GET `/api/projects/members?project_id=X`
Auth: gate. Requiere ser miembro o owner del proyecto.

Devuelve `[{id, project_id, user_id, username, display_name, folder_path, access}]`.
Incluye al owner como "owner /" si no está en `project_members`. El owner row lleva su `user_id` real.

### POST `/api/projects/members`
Auth: gate. Solo el owner.

```json
{ "project_id": 1, "user_id": 2, "folder_path": "/footage", "access": "rw" }
```

### DELETE `/api/projects/members?project_id=X&user_id=Y`
Auth: gate. Dos formas permitidas:
1. El owner eliminando a otro miembro (no a sí mismo, ni al owner).
2. Un miembro eliminándose a sí mismo (auto-revoke).
Cualquier otro caso devuelve 403.

### GET `/api/projects/known-members?project_id=X`
Auth: gate. Solo el owner del proyecto (R22-07, hub "Conexiones viables").

Devuelve los usuarios de OTROS proyectos del mismo owner que aún no son
miembros del proyecto consultado — candidatos a invitación rápida. Excluye al
propio owner, al caller, a los miembros actuales del proyecto y a quienes ya
tienen una invitación pendiente activa sobre él (`used=0` y `expires_at` sin
vencer). Un usuario presente en varios proyectos del owner aparece una sola
vez, con su primer proyecto en orden alfabético como origen.

La lista viene ordenada por última actividad del usuario (la fila más reciente
de `activity_log`), de más reciente a más antigua; los usuarios sin actividad
registrada caen al final. `last_activity` es la marca de tiempo de esa fila, o
se omite del JSON si el usuario nunca registró actividad.

```json
[{ "user_id": 3, "username": "collab1", "display_name": "",
   "project_id": 2, "project_name": "Proyecto B",
   "last_activity": "2026-01-05T09:12:00Z" }]
```

### GET `/api/projects/connections`
Auth: gate. Solo lectura (22-20, sección "Mis conexiones" del dashboard).

El mismo hub agregado sobre **todos** los proyectos del owner, así que no
acepta `project_id`. Agrupa por persona y separa, para cada una, los
proyectos donde ya trabaja de aquellos donde todavía se le puede invitar:

- `origin_projects`: proyectos del owner donde ya es miembro.
- `targets`: proyectos del owner donde **no** es miembro y **no** tiene una
  invitación pendiente activa. Es la lista de destinos válidos para un "Invitar".

Ordenado por última actividad, igual que `known-members`.

```json
[{ "user_id": 3, "username": "collab1", "display_name": "Alex",
   "last_activity": "2026-01-05T09:12:00Z",
   "origin_projects": [{ "id": 1, "name": "Proyecto A" }],
   "targets": [{ "id": 2, "name": "Proyecto B" }] }]
```

---

## Invitaciones

### GET `/api/projects/invites?project_id=X`
Auth: gate. Requiere `project_id` y ser el owner del proyecto.

Devuelve las invitaciones del proyecto solo para su owner. No existe fallback a "todas las invitaciones".

Cada invitación lleva, además de los campos de creación, el estado de
auditoría: `"used": true/false`, y — cuando la invitación fue consumida
(aceptada o rechazada) — `used_by` (user_id de quien la usó) y `used_at`
(timestamp), p. ej.:

```json
[{ "id": 1, "project_id": 1, "token": "...", "folder_path": "/footage",
   "access": "rw", "expires_at": "2026-01-08T00:00:00Z", "used": true,
   "server_url": "http://192.168.1.50:8080", "used_by": 2,
   "used_at": "2026-01-01T10:00:00Z" }]
```

### DELETE `/api/projects/invites?project_id=X&invite_id=Y`
Auth: gate. Solo el owner del proyecto.

Cancela una invitación **pendiente** (`used=false`). Una invitación ya usada
(aceptada o rechazada) devuelve **409**: no se puede borrar el rastro de
auditoría. Un par `(project_id, invite_id)` ajeno responde **404** (sin
sondeo de ids). Respuesta: `{"message": "invitación eliminada"}`.

El borrado es duro: la fila desaparece de `project_invites`, así que no queda
rastro de la invitación que existió. Quien conserve el enlace copiado ya no
puede usarlo. Desde la interfaz, el botón "Borrar" solo aparece en las
invitaciones pendientes y pide confirmación antes de llamar a este endpoint.

### POST `/api/projects/invites`
Auth: gate. Solo el owner.

```json
{ "project_id": 1, "target_username": "optional", "target_password": "optional", "folder_path": "/footage", "access": "rw", "expires_days": 7 }
```

`target_username/password` son legacy (admin invites); si se omiten, el
token lo aceptará cualquier instancia externa y se creará un usuario
`collab_*` automático.

Respuesta:
```json
{
  "token": "<base64>.<sig>",
  "project_id": 1,
  "project_name": "MiProj",
  "folder_path": "/footage",
  "access": "rw",
  "expires_at": "2026-01-01T00:00:00Z",
  "server_url": "http://192.168.1.50:8080"
}
```

### GET `/api/project/join?token=X`
Auth: ninguno (token en query).

Verifica token sin efectuar. Devuelve payload.

> El token es la invitación firmada por la autoridad con Ed25519 y se verifica
> por sí mismo: lleva el DID del destinatario, el proyecto y la dirección del
> custodio. El token **es el grant** y la llave de solo lectura de ese único
> proyecto; el custodio solo lo parka y lo sirve, sin emitir credencial nueva
> ni aprobar. La entrega diferida no requiere una delegación Ed25519 paralela
> ni un token HMAC local: no hay segunda credencial de invitación.

### POST `/api/project/join/accept`
Auth: ninguno (token en body).

```json
{ "token": "<token>", "display_name": "optional" }
```

Crea (o reutiliza) un usuario `collab_<proj>_<ts>`, lo añade como miembro
con la `folder_path/access` del token. Si se proporciona `display_name`,
se valida y almacena (máx 64 caracteres, sin separadores de ruta ni controles).
Devuelve:

```json
{
  "project_id": 1,
  "project_name": "MiProj",
  "folder_path": "/footage",
  "username": "collab_1_1234567890",
  "user_id": 2,
  "password": "<random>"
}
```

> Solo se devuelve `password` si el usuario fue recién creado. Si ya
> existía, se devuelve vacío.
>
> Efecto colateral si el token corresponde a una invitación persistida
> (share-link): la fila se marca `used=true` y registra `used_by` (el
> user_id del colaborador) y `used_at` — el registro de auditoría del owner.

### GET `/api/invites/pending`
Auth: gate.

Lista invitaciones recibidas por el operador logueado (no target_collab_).

### POST `/api/invites/accept`
Auth: gate.

```json
{ "invite_id": 1 }
```

Añade al operador como miembro del proyecto referenciado por el invite.

### POST `/api/invites/reject`
Auth: gate.

```json
{ "invite_id": 1 }
```

Marca el invite como `used=1` para que no vuelva a salir.

---

## Archivos (explorador)

### GET `/api/files?project_id=X&path=/folder`
Auth: gate.

Lista archivos/carpetas. `path` es la ruta dentro del proyecto (slash).
Si no existe, devuelve `[]`.

### GET `/api/files?project_id=X&path=/file.ext&action=download`
Auth: gate.

Descarga el archivo.

### POST `/api/files?project_id=X&action=mkdir`
Auth: gate.

```json
{ "path": "/folder", "name": "new_folder" }
```

### POST `/api/files?project_id=X&action=upload`
Auth: gate. multipart/form-data, max 100 MB.

Campos:
- `path`: ruta destino
- `files[]`: uno o más archivos

Sube a `.pending/<userID>/<path>/<filename>` y crea `pending_changes`.

### POST `/api/files?project_id=X&action=move`
Auth: gate.

```json
{ "source": "/old/path.ext", "target": "/new/path.ext" }
```

`os.Rename` directo, sin aprobación.

### POST `/api/files?project_id=X&action=bulk`
Auth: gate. Solo el owner del proyecto.

Acciones en lote sobre varios paths. El resultado es siempre por path: una ruta
inexistente o sin permiso no aborta el resto.

```json
{
  "project_id": 1,
  "action": "delete",
  "paths": ["/a.txt", "/b/c.mp3"]
}
```

Respuesta:

```json
{ "succeeded": ["/a.txt"], "failed": [{ "path": "/b/c.mp3", "reason": "not found" }] }
```

`project_id` y `action` viajan en la query (es donde los lee el router); el
cuerpo JSON lleva `paths` y, para `edit`, `kind`.

#### `action` admitidos

| `action` | `kind` | Efecto |
|---|---|---|
| `delete` | — | Borra cada path. Un path marcado como persistente solo lo borra el owner. |
| `persistent` | — | Marca cada path como `persistent` (protección frente a borrado). |
| `project_file` | — | Marca cada path como `project_file` (etiqueta de archivo de proyecto). |
| `edit` | `persistent` \| `project_file` | Aplica el `kind` indicado a cada path. Sin `kind` equivale a `persistent`. |

`persistent`, `project_file` y `edit` escriben en `persistent_resources` con
`auto_sync=1` (marcar implica sincronizar, R22-04); `edit` reescribe el `kind`
de un path ya marcado. Un `kind` desconocido se rechaza con 400 sin marcar
ningún path. Motivos de fallo posibles: `not found`, `access denied`,
`failed to mark`, `failed to delete`, `internal error`.

### DELETE `/api/files?project_id=X&path=/file.ext`
Auth: gate.

Borra. Si está marcado como persistente y el usuario no es owner, 403.

---

## Workflow de aprobación

### GET `/api/projects/pending?project_id=X`
Auth: gate.

Si el usuario es owner: ve todos los cambios del proyecto (status
pending/applied). Si no: solo los suyos.

```json
{
  "changes": [
    {
      "id": 1,
      "project_id": 1,
      "user_id": 2,
      "username": "collab",
      "action": "upload",
      "source_path": "clip.mp4",
      "target_path": "clip.mp4",
      "details": "Subir clip.mp4",
      "status": "applied",
      "created_at": "2026-09-27T12:00:00Z",
      "can_exclude": true
    }
  ],
  "is_owner": true
}
```

Cada cambio incluye `can_exclude` (boolean): `true` si el cambio tiene hash de contenido y puede excluirse permanentemente, `false` si el cambio es anterior al seguimiento de hash.

### POST `/api/projects/pending`
Auth: gate. Solo owner.

```json
{ "action": "accept|reject", "change_id": 12, "project_id": 1 }
```

`accept`: mueve el archivo de `.pending/<uid>/<rel>` a su destino final.
`reject`: borra el archivo de `.pending/`.

> Este flujo es para los uploads por la UI de archivos (`/api/files?action=upload`).
> Para los pushes entre instancias se usa `/api/sync/review` y `/api/sync/decide`.

---

## Recursos persistentes

### GET `/api/projects/persistent?project_id=X`
Auth: gate.

Lista `persistent_resources` del proyecto.

### POST `/api/projects/persistent`
Auth: gate. Solo owner.

```json
{ "project_id": 1, "resource_path": "/footage/original.mov", "kind": "persistent" }
```

`kind` es opcional: un `kind` ausente marca el recurso como persistente
ordinario y una petición que no lo lleva se comporta exactamente como antes
de esta fase. Un `kind` desconocido se rechaza sin almacenar nada. Desde
22-14 la auto-sincronización está **siempre activada** para todo recurso
persistente: el campo `auto_sync` ya no se acepta — cada marcado llega al
colaborador automáticamente, sin revisión archivo a archivo. Un no-owner es
rechazado, como ya establece la línea `Auth: gate. Solo owner.` de esta
sección.

### DELETE `/api/projects/persistent?project_id=X&resource_path=Y`
Auth: gate. Solo owner.

---

## Exclusiones (rechazo definitivo)

> Un solo handler (`ExclusionsHandler`) montado con dos middlewares: bajo el
> **gate cookie** en `/api/projects/exclusions` para el navegador, y bajo
> **HTTP Basic Auth** en `/api/sync/exclusions` para llamadas
> instancia-a-instancia. Las credenciales solo identifican al llamador; el
> scope real lo aplica el handler en ambos montajes: **cualquier miembro del
> proyecto lee, solo el owner escribe**. La UI del propietario usa el montaje
> gate para listar y revertir.
>
> **La tabla nace vacía** (D-20): ningún rechazo histórico se convierte en
> exclusión. Las exclusiones aplican a rechazos desde hoy en adelante.

### GET `/api/projects/exclusions?project_id=X`
Auth: gate. Cualquier miembro del proyecto puede leer.

```json
[
  {
    "id": 1,
    "project_id": 3,
    "resource_path": "clip/viejo.mp4",
    "reason": "no vuelve a entrar",
    "created_by": 1,
    "username": "owner",
    "created_at": "2026-09-26T20:00:00Z"
  }
]
```

El payload **no lleva hash de contenido**: su ausencia es parte deliberada del
contrato. El hash es la clave interna del skip en el push, no dato de
visualización, y no se expone a quien puede no tener derecho a saber que ese
archivo existe.

`GET .../exclusions?project_id=X&view=rules` devuelve las reglas por extensión
vigentes en el proyecto, con las reglas generales del Nodo fusionadas. Cada
fila incluye `source: "project" | "global"` para que la UI sepa qué reglas puede
quitar y cuáles vienen de la configuración general.

`DELETE .../exclusions?project_id=X&ext=.mov` quita una regla propia;
`DELETE .../exclusions?project_id=X&reset=1` borra **solo** las reglas propias
del proyecto y deja vigentes las generales (botón «Restablecer reglas»).

### GET `/api/sync/exclusions?project_id=X`
Auth: HTTP Basic Auth (sync). Cualquier miembro autenticado del proyecto
puede leer. Respuesta idéntica al montaje gate.

### POST `/api/sync/exclusions`
Auth: HTTP Basic Auth (sync). Escritura: **solo el owner**.

```json
{ "project_id": 3, "content_hash": "<sha-256, 64 hex>", "resource_path": "clip/viejo.mp4", "reason": "opcional" }
```

`content_hash` se valida como SHA-256 hexadecimal de 64 caracteres;
`resource_path`, si viene, pasa el guard de ruta relativa. Escribe una fila
`exclusion_created` en el log de actividad.

### DELETE `/api/sync/exclusions?project_id=X&id=Y`
Auth: HTTP Basic Auth (sync). Escritura: **solo el owner**.

Marca la exclusión como revertida (la fila queda con `reverted_at`, no se
borra) y el contenido vuelve a ser revisable en el próximo push. El id y el
project_id viajan en la misma sentencia: un id de otro proyecto no coincide
con ninguna fila y responde 404. Escribe una fila `exclusion_reverted` en el
log de actividad.

---

## Ping status (22-23)

> Dual-mount como exclusiones: **Basic Auth** en `/api/sync/ping-status` para
> polling instancia-a-instancia, y **gate cookie** en `/api/projects/ping-status`
> para la UI del colaborador. Ambos devuelven la misma respuesta.

### GET `/api/projects/ping-status?project_id=X`
Auth: gate. Cualquier miembro del proyecto puede consultar.

Devuelve el timestamp del último ping del propietario (`last_ping_at`) y el
número de cambios entrantes pendientes para el usuario que llama
(`notified_count`). El cliente usa este endpoint para detectar si hay cambios
nuevos del owner y notificar al usuario.

```json
{ "last_ping_at": "2026-09-30T12:00:00Z", "notified_count": 3 }
```

- `last_ping_at`: `null` si el owner nunca ha hecho ping (no hay cambios
  registrados desde el inicio). Se actualiza cuando el owner aplica cambios
  (`/api/sync/review`), decide cambios (`/api/sync/decide`) o fuerza
  sincronización (`/api/sync/force-push`).
- `notified_count`: cuenta de `incoming_changes` con status `pending` o
  `pending_download` para los remote_projects del usuario que mapean a este
  project_id. Es el número que el toast muestra como "archivos pendientes".

### GET `/api/sync/ping-status?project_id=X`
Auth: HTTP Basic Auth (sync). Cualquier miembro autenticado del proyecto
puede consultar. Respuesta idéntica al montaje gate.

Diseñado para que la instancia del colaborador haga polling contra el owner
cada 30 s (reutilizando el timer de actividad existente). Cuando `notified_count > 0`,
la UI del colaborador muestra un toast con botón "Actualizar" que llama a
`refreshProject()` (pull + apply).

---

## Papelera

> **R22-08.** Un borrado del propietario ya no destruye el archivo: lo mueve a
> la papelera del colaborador (`.espejosync/trash` dentro de su carpeta) y
> registra una fila en `trash_items`. El colaborador puede restaurarlo o
> eliminarlo definitivamente durante 7 días; pasado el plazo, un job diario lo
> purga solo. El handler (`TrashHandler`) está montado **solo bajo gate** y el
> scope es **estrictamente por usuario**: cada operación filtra por
> `user_id` del llamante en la propia sentencia. Un id de otro usuario no
> coincide con ninguna fila y responde exactamente igual que un id inexistente
> (404), así la API no permite sondear qué ids existen.

### GET `/api/trash?project_id=X` | `?remote_project_id=Y` | (sin filtros)
Auth: gate. Lista la papelera del usuario llamante, solo entradas vivas
(ni restauradas ni purgadas), más recientes primero. Sin filtros devuelve toda
la papelera del usuario; `project_id` (proyecto del propietario) y
`remote_project_id` (config de sincronización local) son filtros de
presentación independientes — el scope por usuario ya está aplicado en SQL.

```json
{
  "items": [
    {
      "id": 4,
      "project_id": 3,
      "user_id": 2,
      "remote_project_id": 1,
      "original_path": "clip/viejo.mp4",
      "original_hash": "<sha-256, 64 hex>",
      "size": 1048576,
      "trashed_at": "2026-09-29T10:00:00Z"
    }
  ],
  "retention_days": 7
}
```

`trash_path` absoluto queda fuera del payload (`json:"-"`): es una ruta del
sistema de archivos del colaborador, no un dato para mostrar.

### POST `/api/trash/restore`
Auth: gate. Restaura el archivo a su ubicación original.

```json
{ "id": 4 }
```

```json
{ "message": "archivo restaurado", "id": 4, "restored_path": "clip/viejo.mp4" }
```

`restored_path` es la ruta **real** donde aterrizó: si algo ocupa ya la
original, el archivo se restaura al lado (sufijo numérico) en vez de
sobrescribirlo — la UI debe mostrar `restored_path`, no asumir la original.
La ruta absoluta almacenada se re-deriva contra el `LocalPath` del proyecto y
vuelve a pasar `ResolvePath` (guard de traversals) en cada salto; una ruta que
no viva dentro de un trash es rechazada (400). Escribe una fila
`trash_restored` en el log de actividad.

### POST `/api/trash/purge`
Auth: gate. Elimina el archivo definitivamente, antes del plazo de retención.

```json
{ "id": 4 }
```

```json
{ "message": "archivo eliminado definitivamente", "id": 4 }
```

`PurgeFromTrash` se niega a borrar rutas fuera de un trash; una entrada con
guard roto se cierra igualmente (la alternativa es una fila que ni el usuario
ni el job podrían eliminar). Escribe una fila `trash_purged` en el log de
actividad. El job de purga automática (`TrashPurgeLoop`) cubre las entradas
que caducan solas; este endpoint existe para que el usuario no tenga que
esperar.

---

## Actividad

### GET `/api/activity?limit=50&offset=0`
Auth: gate.

```json
{ "activities": [...], "unread": 3 }
```

El campo `unread` es el número de alertas no vistas **por el usuario que hace
la llamada** — la misma cifra que alimentaría su insignia —, no el contador de
otro usuario. No existe una ruta dedicada al contador: esta respuesta es la
única fuente del número.

El valor de `unread` equivale al **total de entradas que la lista de actividad
devuelve para el usuario llamante a través de todas sus páginas**, no a la
longitud de una sola página. Las filas escritas por tareas en segundo plano sin
usuario detrás (p.ej. `backup_restored`, `backup_deleted`,
`tunnel_hostname_expired`) no aparecen ni en la lista ni en el contador, de
forma consistente.

### POST `/api/activity`
Auth: gate.

```json
{ "all": true }  // o
{ "activity_ids": [1, 2, 3] }
```

---

## Usuarios (admin)

### GET `/api/users`
Auth: gate.

Lista usuarios (sin password_hash).

### POST `/api/users/create`
Auth: gate.

```json
{ "username": "pepelu", "password": "...", "quota_gb": 100 }
```

### POST `/api/users/update?id=X`
Auth: gate.

```json
{ "password": "new", "quota_gb": 200 }
```

### DELETE `/api/users/delete?id=X`
Auth: gate.

Limpia project_members, project_invites.target_user_id, pone
projects.owner_id=NULL.

---

## Contactos

### GET `/api/contacts`
Auth: gate.

Lista la agenda del usuario (`contacts`), incluyendo `did`, `display_name`,
`server_url`, `tailcat_addr` y `verified_at`. `verified_at` vacío = contacto
sin verificar.

### POST `/api/contacts`
Auth: gate.

```json
{ "did": "did:ed25519:...", "server_url": "http://host:9091", "tailcat_addr": "...", "kind": "server" }
```

Crea el contacto local (pendiente) y una solicitud saliente en
`incoming_shares` con `direction=out`, `to_did` y el token de la capability.
Entrega la solicitud al peer por LAN, URL o Tailcat; sin dirección alcanzable
queda pendiente y se reintenta cuando el DID aparece en la red. Reintentar el
mismo DID reutiliza la solicitud pendiente (sin duplicados) y, si la anterior ya
se resolvió, abre un handshake nuevo.

`kind="server"` marca el contacto como nodo custodio (el enlace de servidor lo
envía así): la UI lo pinta con su tipología y no le ofrece "Invitar".

### POST `/api/contacts/requests/answer`
Auth: ninguna (público entre nodos). La capability es el `token` que el
solicitante envió; el `did` debe coincidir con el `to_did` de esa fila.

```json
{
  "token": "...",
  "accepted": true,
  "did": "did:ed25519:...",
  "display_name": "...",
  "server_url": "http://host:9091",
  "tailcat_addr": "...",
  "tailcat_port": 9091,
  "is_server": true
}
```

Cierra la solicitud saliente: `accepted=true` crea/verifica el contacto con el
DID y las direcciones del peer; `accepted=false` marca la solicitud como
rechazada. `is_server=true` tipa el contacto como nodo custodio (sin "Invitar").
Idempotente por estado (segunda llamada → 409).

---

## Red

### GET `/api/network`
Auth: gate.

```json
{
  "mode": "lan|internet",
  "lan_ip": "192.168.1.50",
  "external_url": "http://192.168.1.50:8080",
  "tls": false,
  "tunnel_pid": 0,
  "tunnel_url": ""
}
```

### POST `/api/network?action=lan`
Auth: gate.

Cambia a modo LAN, recalcula `external_url` con la IP actual.

### POST `/api/network?action=internet`
Auth: gate.

Lanza `cloudflared tunnel --url http://localhost:<port>`. Devuelve 200 con
el estado actual (URL aún en "Waiting...").

### POST `/api/network?action=stop`
Auth: gate.

Mata el tunnel si está corriendo.

### POST `/api/network?action=firewall`
Auth: gate.

Añade reglas `netsh advfirewall` para TCP :puerto y UDP 53318. Requiere
ejecutar como admin.

### GET `/api/network/firewall-status`
Auth: gate.

```json
{ "rules_exist": false, "is_elevated": false, "can_manage_rules": false, "network_profile": "private|public|domain|unknown", "message": "..." }
```

### GET `/api/network/peers`
Auth: gate.

Lista `DiscoveredPeer[]` del último minuto (TTL=60s).

### GET `/api/network/discovery`
Auth: gate.

Estado del discovery: puerto, hostname, IP local, nº de peers.

### POST `/api/network/share` (alias de `/api/network/share-request`)
Auth: gate.

```json
{
  "peer_ip": "192.168.1.100",
  "peer_port": 8080,
  "project_id": 1,
  "folder_path": "/",
  "access": "rw",
  "peer_server_url": "https://host:8443",
  "peer_tailcat_addr": "tcp...ts.net"
}
```

Push la invitación al peer. Basta una dirección alcanzable: LAN
(`peer_ip`/`peer_port`), URL pública (`peer_server_url`) o túnel
(`peer_tailcat_addr`); se prueban en ese orden. `project_id=0` +
`project_name="Contacto"` es el handshake de contacto.

### POST `/api/network/share-incoming`
Auth: ninguno (es la otra punta del handshake).

Recibe la invitación push y la guarda como `incoming_share` pendiente. Las
solicitudes de contacto repetidas del mismo `from_did` se colapsan en una sola
fila pendiente. En modo servidor, una invitación de proyecto cuyo `from_did` es
una conexión ya aceptada (contacto verificado) se aloja automáticamente en la
carpeta de datos: el operador no acepta nada por proyecto. Un remitente
desconocido sigue llegando como solicitud pendiente.

### GET `/api/network/shares`
Auth: gate.

Lista todas las filas de `incoming_shares` con `direction` (`in`/`out`),
`status`, `from_did` y `to_did`. La UI deja fuera las salientes de la lista
accionable: solo el peer puede aceptar una solicitud que este nodo envió. La
llamada también reintenta (con throttle de un minuto) las solicitudes salientes
cuyo DID ya aparece en la LAN.

### POST `/api/network/shares/accept`
Auth: gate.

```json
{ "share_id": 1, "local_path": "C:\\MiCopia" }
```

Proyecto: crea el remote project + pull inicial. Solicitud de contacto
(`project_id=0`): crea el contacto local y responde al solicitante por
`/api/contacts/requests/answer`; si la respuesta no llega, queda parkada para
reintento.

### POST `/api/network/shares/reject`
Auth: gate.

```json
{ "share_id": 1 }
```

Una solicitud de contacto rechazada avisa al solicitante (o parka el aviso) y
desaparece de la lista.

### POST `/api/network/pair`
**DEPRECATED**. Devuelve 410 con hint de usar `share-request`.

---

## Sync (colaborador ↔ propietario)

### POST `/api/sync/push`
Auth: Basic Auth (usuario-proyecto).

multipart/form-data, max 512 MB. Solo archivos **< 64 MiB**; los grandes van
por `/api/sync/upload/*` (ver abajo) y no aparecen en el body.

Campos:
- `project_id`: int64
- `manifest`: JSON string del manifest local
- `ops`: JSON array de `Op`
- `instance_id` (opcional)
- `instance_name` (opcional)

Files: una parte por cada op de tipo `upload` o `move`, con `name` igual
a `op.Path`.

Server: stage a `.pending/<uid>/<rel>` + `PendingChange`.

### POST `/api/sync/pull`
Auth: Basic Auth.

```json
{ "project_id": 1, "since": "<manifest JSON>" }
```

Respuesta:
```json
{
  "manifest": "<manifest JSON actual>",
  "ops": [{ "type": "upload|delete|move", "path": "...", "target_path": "...", "size": 0 }],
  "auto_sync_paths": ["/footage/original.mov"],
  "force_push_paths": ["/notes.txt"],
  "project_file_paths": ["cut.prproj"],
  "extension_rules": { ".mov": "persistent", ".prproj": "include" },
  "write_username": "hosted_2",
  "write_password": "<par emitido por el custodio al alojar>"
}
```

`write_username`/`write_password` solo se devuelven al llamador autenticado con
el token firmado de ese proyecto (23.19-fix). Son el par que el custodio ya
emitió al alojar, no una credencial nueva: permiten que un colaborador dado de
alta con el propietario dormido pueda **enviar** cambios al custodio (el token
es credencial de lectura, INV-16). El cliente lo guarda en su fila remota y el
siguiente push ya no devuelve 401.

`extension_rules` es la política vigente de la autoridad (23.19-fix). El
custodio y el colaborador la reflejan en su propia instancia del proyecto, así
que «Reglas efectivas» deja de estar vacía y una futura subida se clasifica
igual aunque la autoridad esté dormida. No aprueba nada: es la misma decisión
firmada por el propietario, transportada con el árbol.

> La lectura con el token de invitación firmado se limita al proyecto único
> nombrado en el token: nunca escribe ni aprueba, y pathguard y el aislamiento
> por proyecto siguen aplicando. No hace falta una credencial de delegación
> paralela: el propio token es el grant de lectura.

`auto_sync_paths` la genera el servidor a partir del marcado del owner: la
lista contiene solo las rutas que el owner marcó para auto-sincronización y
que están dentro de las secciones propias del colaborador que llama. Una ruta
marcada fuera de las secciones del llamador no se entrega — el permiso del
llamador es el filtro, no un error. Desde 22-14 todo recurso persistente está
marcado para auto-sincronización, así que esta lista coincide con el conjunto
persistente del proyecto (filtrado por secciones).

`force_push_paths` es la entrega de una sincronización forzada del owner
(22-13): las rutas forzadas se drenan de `force_push_intents` en este pull y
llegan como ops `upload` normales (plus este campo). El cliente debe
registrarlas como cambios entrantes pendientes de revisión en los DOS modos —
nunca auto-aplicarlas — porque el owner no puede escribir la DB del
colaborador; la intención se borra al entregarla (un segundo pull ya no la
incluye). Un intent pendiente también desactiva el fast-path ETag de
`/api/sync/manifest`, para que el pull no se salte la entrega.

### POST `/api/sync/force-push`
Auth: gate. Solo el propietario del proyecto.

```json
{
  "project_id": 1,
  "target_user_ids": [2, 3],
  "paths": ["/notes.txt", "/presupuesto.xlsx"]
}
```

El owner encola una entrega forzada de archivos **no persistentes** a
colaboradores seleccionados. La entrega real ocurre en el siguiente
`/api/sync/pull` del target (el owner no puede escribir la DB del
colaborador); nunca auto-aplica nada: el contenido llega como cambio entrante
sujeto a revisión, igual que un push normal.

- `target_user_ids` (obligatorio): miembros activos del proyecto. Un id que
  no es miembro → `failed` con razón `no es miembro`; el propietario como
  target → `failed` con razón `es el propietario`.
- `paths` (opcional): si se omite o va vacío, el conjunto forzado es **todos
  los paths no persistentes** del proyecto (todo el manifest sin fila exacta
  en `persistent_resources`; sin expansión de prefijos). Con lista explícita
  se intersecta contra el manifest y el conjunto persistente: un path que no
  existe en el árbol o es persistente se descarta silenciosamente.
- Por cada target, los paths fuera de sus secciones (membresía del servidor,
  no claims del cliente) se descartan silenciosamente. Re-encolar al mismo
  miembro reemplaza la intención previa: gana la fuerza más reciente.

Respuesta:
```json
{ "enqueued": 1, "failed": [{ "user_id": 3, "reason": "no es miembro" }] }
```

### GET `/api/sync/file?project_id=X&path=Y`
Auth: Basic Auth.

Descarga un solo archivo del árbol. Soporta **Range** (`206 Partial Content`
con `Content-Range`) vía `http.ServeFile`; el colaborador lo usa para
reanudar descargas desde `<dst>.part`.

### GET `/api/sync/manifest?project_id=X`
Auth: Basic Auth.

Devuelve `{manifest, etag}` con header `ETag: "<sha256 corto>"`. Si el
cliente envía `If-None-Match` con el ETag que ya conoce y el árbol no cambió,
responde **304 Not Modified** sin computar delta — el pull completo se salta.
Excepción: si el llamador tiene una intención `force_push` pendiente (22-13),
el endpoint responde 200 aunque el manifest no cambió, para que el pull de
entrega no se salte.

El cuerpo añade `extension_rules`, `auto_sync_paths` y `project_file_paths`, y
el header `X-EspejoSync-Rules` lleva el mismo estado (incluso en un 304). Es el
dato de troubleshooting del custodio: permite ver qué reglas y clasificación
efectivas se están sirviendo sin abrir la BD. No crea un endpoint nuevo.

### POST `/api/sync/upload/init`
Auth: Basic Auth. Inicia una subida chunked reanudable (archivos ≥ 64 MiB).

```json
{ "project_id": 1, "path": "media/video.mp4", "size": 35000000000, "sha256": "<hash total>", "instance_id": "...", "instance_name": "..." }
```

Respuesta: `{ "upload_id": "<hex>", "chunk_size": 8388608 }`. Crea el blob en
`.espejosync/uploads/<upload_id>.blob`.

### PUT `/api/sync/upload/chunk?upload_id=X&offset=N`
Auth: Basic Auth. Body raw del chunk (max ~9 MB), hash del chunk en el header
`X-Chunk-Sha256`. Offsets secuenciales: si `offset ≠ received` responde
**409** con `{error, received}` para resincronizar. Hash incorrecto → 400 y
el offset no avanza.

### GET `/api/sync/upload/status?upload_id=X`
Auth: Basic Auth. `{received, size, path}` — permite al cliente reanudar tras
un corte. Si el servidor se reinició a mitad de subida la sesión desaparece
(404) y el cliente reinicia desde cero.

### POST `/api/sync/upload/complete`
Auth: Basic Auth.

```json
{ "upload_id": "..." }
```

Verifica tamaño y SHA-256 total del blob, lo mueve a `.pending/<uid>/<path>`
y crea el `PendingChange`. Limpia la sesión.

### POST `/api/transport/offer`
Auth: Basic Auth. Señalización WebRTC (FASE 3): el colaborador envía su offer
SDP para transferir un archivo grande por DataChannel y el propietario
responde el answer con todos los candidatos ICE embebidos (no-trickle,
timeout de gathering 10 s). Sin STUN: solo candidatos host LAN.

```json
{ "project_id": 1, "sdp": { "type": "offer", "sdp": "v=0..." } }
```

Respuesta: `{ "sdp": { "type": "answer", "sdp": "v=0..." } }`.
Requiere membresía `rw` en el proyecto. Tras el answer la conexión vive
independiente del HTTP (watchdog de 10 min; se cierra al cerrar el canal).
Protocolo del DataChannel `espejosync`: ver `internal/P2P-TRANSPORT.md`.

### GET `/api/network/transport`
Auth: gate. Modo de transporte para archivos grandes de ESTA instancia:
`{"mode":"auto"}` (default) o `{"mode":"http"}`. En `auto` los pushes grandes
intentan WebRTC primero y caen a chunks HTTP si el handshake falla.

### PUT `/api/network/transport`
Auth: gate. Body `{"mode":"auto"}` o `{"mode":"http"}` (otro valor → 400).

### GET `/api/cert/ca`
Auth: gate. Devuelve el certificado PEM del servidor (`Content-Type:
application/x-pem-file`). Como el certificado se autogenera **IsCA=true**, ES la
CA raíz a instalar en los dispositivos del colaborador para evitar el aviso
de certificado no confiable. `404` si TLS no está habilitado.

### POST `/api/network/tls/regenerate`
Auth: gate. Regenera un cert autofirmado nuevo (RSA 2048, 365 días, SAN
`localhost`/`127.0.0.1`/`::1`). El listener actual sigue sirviendo el cert viejo
hasta reiniciar. Respuesta `{"message": "...", "restart_required": true}`.

### PUT `/api/network/tls/custom`
Auth: gate. Body `{"cert_pem": "...", "key_pem": "..."}` con un par PEM propio
(ej: Let's Encrypt o un cert de empresa). Valida con `tls.X509KeyPair`; par
inválido → 400. Respuesta `{"message": "...", "restart_required": true}`.

### GET `/api/sync/review`
Auth: gate. Solo owner.

```json
{ "project_id": 1, "change_ids": [1, 2], "hours": 24 }
```

Aplica los cambios con snapshot + auto-revert deadline.

### POST `/api/sync/decide`
Auth: gate. Solo owner.

```json
{ "project_id": 1, "change_id": 5, "decision": "approve|reject", "permanent_refusal": false, "permanent_refusal_reason": "opcional" }
```

`approve`: acepta el cambio (descarta snapshot). Los campos `permanent_refusal` y `permanent_refusal_reason` se ignoran en approve.
`reject`: revierte al snapshot previo. Si `permanent_refusal` es `true`, crea una exclusión permanente anclada al hash de contenido del cambio. Requiere que el cambio tenga `content_hash` (los cambios anteriores a esta versión no lo tienen y devolverán error). `permanent_refusal_reason` es texto libre opcional que se almacena en la exclusión.

La respuesta del listado de pendientes (`GET /api/projects/pending`) ahora incluye por cambio el campo booleano `can_exclude`: `true` si el cambio tiene hash de contenido y puede excluirse permanentemente, `false` si el cambio es anterior al seguimiento de hash.

---

## Remote projects (lado colaborador)

### GET `/api/remote-projects`
Auth: gate.

Lista `remote_projects` guardados en esta instancia.

### POST `/api/remote-projects`
Auth: gate.

```json
{ "server_url": "http://192.168.1.50:8080", "project_id": 1, "project_name": "...", "folder_path": "/", "access": "rw", "username": "collab_1_...", "password": "...", "local_path": "C:\\MiCopia" }
```

### DELETE `/api/remote-projects?id=X`
Auth: gate.

### PUT `/api/remote-projects`
Auth: gate.

```json
{ "id": 1, "local_path": "D:\\OtraCopia" }
```

### POST `/api/remote-projects/push?id=X`
Auth: gate.

Llama a `SyncClient.PushChanges(rp)`.

### POST `/api/remote-projects/pull?id=X`
Auth: gate.

Llama a `SyncClient.PullChanges(rp)`.

### GET `/api/remote-projects/push/status?id=X`
Auth: gate.

Progreso de la transferencia en curso (push o pull) del proyecto remoto `X`.
La UI hace polling (~700 ms) durante push/pull para pintar la barra:

```json
{ "active": true, "phase": "push|pull", "transport": "p2p|http", "bytes": 123456, "total": 35000000000 }
```

`{"active": false}` cuando no hay transferencia viva.

### GET `/api/remote-projects/incoming?id=X`
Auth: gate.

```json
{ "project_name": "...", "auto_apply": false, "changes": [{ id, action, path, target_path, size, status, received_at }] }
```

### POST `/api/remote-projects/incoming/decide`
Auth: gate.

```json
{ "id": 1, "decision": "accept|reject" }
```

### PUT `/api/remote-projects/auto-apply`
Auth: gate.

```json
{ "id": 1, "value": true }
```

### POST `/api/remote-projects/bridge-register`
Auth: gate. Activa a nodo puente en el nodo local: marca el remote project `id`
como mirror (`is_bridge`, auto-apply) hacia su owner, respaldado por el proyecto
local `project_id`. Devuelve `{ "instance_id": "..." }`.

```json
{ "id": 1, "project_id": 2 }
```

---

## Bridge (store-and-forward)

Flujo: colaborador offline → `POST /api/bridge/push` (multipart, mismo formato
que `/api/sync/push`) al nodo puente → se encola en `bridge_queues` → el
`BridgeForwardLoop` del puente re-construye el multipart desde
`.pending/<userID>/` y re-envía al propietario vía el **`/api/sync/push`
real del owner** con las credenciales de la cuenta puente. El nodo puente
mantiene `bridge_state.last_owner_manifest` fresco vía `BridgePullLoop`
(pull del owner con ETag, invalida `project_manifest_cache`, backoff 1m→30m).

La autenticación de `/api/bridge/push` y `/api/bridge/pull` es Basic Auth
(`AuthMiddleware`, mismo mecanismo que el sync entre instancias); la autorización
se verifica internamente por rol/proyecto.

### POST `/api/bridge/push`
Auth: Basic (Basic Auth de cualquier instancia). El proyecto debe tener un nodo
puente configurado (`projects.bridge_node_id`) y el llamante debe ser **miembro
del proyecto con acceso `rw`**. Los bytes se copian a
`<mirrorProjectDir>/.pending/<userID>/<rel>` y el push se encola en
`bridge_queues` para que `BridgeForwardLoop` lo reenvíe al propietario.

Multipart form: `project_id`, `manifest`, `ops`, `instance_id` (opcional),
`instance_name`, y un form-file por cada op `upload`/`move` (mismo formato que
`/api/sync/push`). Los deletes no requieren form-file.

Resultado: `200 {"message":"push enqueued for forwarding","status":"queued","pending":N}`.
`403` si no es miembro `rw`. Archivos > 64 MiB: se rechazan en el cliente
(`BridgePush`) con error claro (el chunked reanudable queda para el push
directo al propietario en LAN).

### GET `/api/bridge/pull?project_id=X&last_manifest=...`
Auth: Basic (Basic Auth de cualquier instancia). Cualquier miembro del proyecto.

Sirve el manifest cacheado del propietario al colaborador offline. Si
`last_manifest` coincide con el cacheado → `304`. Si `state.LastSyncAt > 24h`
→ `{"stale": true}`.

```json
{ "manifest": "{...}", "ops": [], "stale": false, "bridge": true }
```

### GET `/api/bridge/status?project_id=X`
Auth: gate. Solo propietario o nodo puente.

```json
{ "project_id": 1, "bridge_node_id": 5, "bridge_instance_id": "bridge-5-...", "queue_stats": {"queued":3,"forwarded":1}, "last_sync_at": "...", "is_bridge_active": true }
```

### POST `/api/bridge/enable`
Auth: gate. Solo el propietario del proyecto.

Activa modo puente y crea `bridge_state`:

```json
{ "project_id": 1, "bridge_node_id": 5 }
```

Resultado: `200 {"message":"bridge enabled","project_id":1,"bridge_node_id":5,"instance_id":"bridge-5-..."}`

### POST `/api/bridge/disable`
Auth: gate. Solo el propietario del proyecto.

```json
{ "project_id": 1 }
```

Resultado: `200 {"message":"bridge disabled"}`

---

## WebDAV

### `/webdav/<username>/<path>`
Auth: Basic Auth (username/password de un usuario creado).

Métodos soportados: `OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND, LOCK, UNLOCK, PROPPATCH`.

Sirve archivos bajo `<storage_root>/<username>/`.

Compatible con Explorador de Windows (Mapear unidad de red), Cyberduck,
finder de macOS.

---

## HTML estático

| Ruta                       | Sirve                                |
|----------------------------|--------------------------------------|
| `/`                        | `web/index.html` (SPA)               |
| `/gate`                    | `web/gate.html` (setup/login)        |
| `/dashboard`               | `web/index.html` (gate cookie check) |
| `/join`                    | `web/join.html` (landing)            |
| `/static/style.css`        | `web/static/style.css`               |
| `/static/app.js`           | `web/static/app.js`                  |
