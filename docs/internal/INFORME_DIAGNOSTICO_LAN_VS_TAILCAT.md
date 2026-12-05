# Informe de Diagnóstico: Archivo del owner se aplica en LAN pero se queda en inbox en Tailcat

**Proyecto:** EspejoSync  
**Fecha:** 06/11/2026  
**Alcance:** Lectura de código fuente (sin modificaciones)  
**Archivos analizados:** `internal/server/client_sync.go`, `internal/server/bridge.go`, `internal/server/client_bridge.go`, `internal/server/server_remote.go`, `internal/server/sync.go`, `internal/server/client_mirror.go`, `internal/server/client.go`, `internal/db/sqlite.go`, `internal/server/server_mode.go`

---

## 1. Resumen ejecutivo

Tras el análisis del código fuente, **no se encontró ninguna divergencia de lógica entre LAN y Tailcat** en el flujo que decide si un cambio entrante del owner se aplica automáticamente al árbol local del colaborador o se queda atrapado en el inbox (pendiente de aceptación del usuario).

La función que toma esa decisión (`PullChanges` en `client_sync.go`) es **idéntica** para ambos modos de transporte. La única diferencia entre LAN y Tailcat es el cliente HTTP utilizado para llegar al owner (conexión directa vs. túnel Tailcat), lo cual afecta **cómo viajan los bytes**, pero no **qué se hace con ellos una vez recibidos**.

Por tanto, si se observa el síntoma descrito (aplica en LAN, se queda en inbox en Tailcat), la causa radica en el **contenido de la respuesta del servidor** (específicamente en el campo `auto_sync_paths`) o en una **configuración local del colaborador** (`server_mode`), no en una bifurcación de código por modo de red.

---

## 2. Flujo de ejecución: ¿cómo llegan los cambios del owner al colaborador?

### 2.1. Lado del servidor (owner) — `handlePull` en `sync.go` (línea 568)

Cuando el colaborador solicita cambios, el owner responde con un JSON que contiene:

| Campo | Origen | Qué contiene |
|-------|--------|--------------|
| `manifest` | Árbol actual del owner | Estado completo de archivos del owner |
| `ops` | Delta computado | Operaciones (upload, move, delete) necesarias para ponerse al día |
| `auto_sync_paths` | `ListAutoSyncPaths(project.ID)` | Paths que el owner marcó como auto-sync (tabla `persistent_resources`, columna `auto_sync = 1`) |
| `force_push_paths` | `TakeForcePushPaths(project.ID, userID)` | Paths forzosamente entregados (22-13) |

**Filtros aplicados por el owner antes de enviar `auto_sync_paths`:**
1. Se excluyen paths marcados como `project_file` (tipo `.drp`, `.prproj`, etc.) — nunca van al auto-apply.
2. Se re-verifica el acceso del colaborador (`CheckProjectAccess`) sobre cada path.

### 2.2. Lado del colaborador — `PullChanges` en `client_sync.go` (línea 560)

Una vez recibida la respuesta del servidor, el colaborador ejecuta `PullChanges`, que divide las operaciones en tres cubetas:

```
deleteOps      -> van directo a la papelera (no esperan decisión)
autoOps        -> se aplican AUTOMÁTICAMENTE al árbol local (ApplyDelta)
stagedOps      -> se descargan al inbox (.espejosync/inbox/) y se registran en incoming_changes (pendiente de aceptación del usuario)
```

### 2.3. Condición que controla auto-apply vs. inbox (líneas 742-777 de client_sync.go)

```go
if IsServerMode(c.Database) {
    autoOps = append(autoOps, op)   // TODO se aplica automáticamente (modo servidor 24/7)
    continue
}
normOpPath := strings.ToLower(op.Path)
looksLikeProject := sync.CategorizeExtension(...) == sync.CategoryProyecto
if autoSyncSet[normOpPath] && !looksLikeProject {
    autoOps = append(autoOps, op)   // path marcado como auto-sync por el owner
} else {
    stagedOps = append(stagedOps, op) // VA AL INBOX — espera decisión del usuario
}
```

**Dos condiciones llevan a auto-apply:**
1. `IsServerMode(c.Database) == true` — el colaborador está configurado como servidor 24/7 (setting `server_mode = "1"` en su BD local).
2. El path está en `autoSyncSet` (vino en `auto_sync_paths` del servidor) **y no** es un archivo de proyecto.

**Todo lo demás va al inbox** (`stagedOps`), donde se registra mediante `CreateIncomingChange` en `sqlite.go` (línea 2944) con status `pending`.

---

## 3. Transporte: LAN vs. Tailcat — ¿dónde difieren?

### 3.1. `clientFor` en `client.go` (líneas 160-203)

Esta función elige el cliente HTTP según `rp.TailcatAddr` y el host de `rp.ServerURL`:

| Escenario | `TailcatAddr` | `ServerURL` host | Transporte usado |
|-----------|--------------|------------------|------------------|
| LAN pura | vacío | IP literal | HTTP directo (`httpClient`/`streamClient`) |
| LAN con fallback Tailcat | no vacío | IP literal | Directo primero; si falla, túnel Tailcat (`hybridClient`) |
| Tailcat / Internet | no vacío | nombre público | Túnel Tailcat siempre (`hybridClient` con `DialTCPPort`) |

**Conclusión:** El transporte es diferente, pero **una vez que la respuesta HTTP llega, el código de `PullChanges` es exactamente el mismo**. No hay ninguna rama `if TailcatAddr` dentro de `PullChanges` que cambie la decisión auto-apply vs. inbox.

### 3.2. Diferencias reales encontradas (que NO explican el síntoma)

| Aspecto | LAN | Tailcat | ¿Afecta auto-apply vs inbox? |
|---------|-----|---------|------------------------------|
| Cliente HTTP | `httpClient` / `streamClient` | `hybridClient` (túnel) | **No** — solo transporte |
| Backoff de reintento tras fallo | 1 min → exponencial hasta 30 min | 5 segundos fijos | **No** — solo velocidad de reintento |
| Fallback ante fallo de conexión | No aplica (no hay TailcatAddr) | Reintenta por túnel | **No** — solo conectividad |

Estas diferencias están en `client.go` (`clientFor`, líneas 160-203) y `client_mirror.go` (`advanceAutoSyncBackoff`, líneas 242-250). Ninguna altera la decisión de auto-apply.

---

## 4. Registro de `incoming_changes` — ¿diferencia entre LAN y Tailcat?

### 4.1. `CreateIncomingChange` en `sqlite.go` (línea 2944)

Esta función inserta una fila en la tabla `parking` (origen `incoming_changes`) con status `pending`. Es llamada desde `PullChanges` en dos lugares:

- Línea 832: para paths de `force_push_paths` (siempre van al inbox, en ambos modos).
- Línea 944: para `stagedOps` (paths que no son auto-sync).

**No hay ningún parámetro ni rama condicional basada en LAN o Tailcat.** La función es idéntica independientemente del modo de transporte.

### 4.2. `SettleIncomingChangeForPath` en `sqlite.go` (línea 2986)

Cuando un path se marca como auto-sync por el owner después de haber sido staged, `PullChanges` (línea 989) marca la fila del inbox como `superseded` y borra la copia del inbox. También es idéntica para ambos modos.

---

## 5. `server_remote.go` — manejo de cambios entrantes del owner

### 5.1. `handleRemoteProjectPush` (línea 20)

Cuando el collaborator empuja cambios al owner. Si el push falla y el owner tiene `TailcatAddr`, reintenta por túnel (`PushChangesWithTunnel`). Si sigue fallando, encola en el inbox del owner para reintento persistente. Esto es sobre **push del colaborador**, no sobre pull del owner.

### 5.2. `handleRemoteProjectPull` (línea 144)

Cuando el collaborator pide cambios al owner. Simplemente llama a `s.syncClient.PullChanges(rp, userID)` — la misma función analizada en §2.2.

### 5.3. `handleRemoteProjectIncoming` (línea 222) y `handleRemoteProjectIncomingDecide` (línea 277)

Endpoints del servidor para listar y decidir sobre cambios entrantes pendientes (inbox). Son la interfaz de usuario para aceptar/rechazar cambios que quedaron en el inbox. No contienen lógica de auto-apply basada en el modo de red.

---

## 6. Auto-sync loop (`AutoSyncLoop`) — ¿se dispara diferente en LAN vs. Tailcat?

### 6.1. `client_mirror.go` (líneas 88-219)

El `AutoSyncLoop` ejecuta `PullChanges` periódicamente para cada remote project elegible. La elegibilidad (`autoSyncEligible`, línea 201) verifica:
- No revocado
- `ServerURL`, `ProjectID`, `LocalPath` no vacíos
- No es bridge
- Tiene credenciales (`Username`, `Password`)

**No verifica `TailcatAddr` ni el modo de red.** El loop es igual para LAN y Tailcat.

La única diferencia relacionada con Tailcat está en `advanceAutoSyncBackoff` (líneas 242-250): cuando el proyecto tiene `TailcatAddr != ""`, el retraso tras un fallo es de 5 segundos fijos en lugar de 1 minuto exponencial. Esto afecta **qué tan rápido se reintenta**, no **si se aplica automáticamente**.

---

## 7. Puente (bridge) — `bridge.go` y `client_bridge.go`

El bridge es un caso intermedio (colaborador empuja a un nodo puente cuando el owner está offline). `handleBridgePull` (bridge.go línea 173) sirve el manifest cacheado del owner con `ops: []` (vacío) y `bridge: true`. Los colaboradores que pull desde un puente reciben ops vacíos y no hay auto-sync desde el puente directamente. Esto es un escenario diferente al descrito por el usuario (LAN vs. Tailcat directo).

---

## 8. Hallazgo principal: dónde divergen los flujos

**No hay divergencia de código entre LAN y Tailcat en el flujo de PullChanges.**

La función `PullChanges` (líneas 560-1039 de `client_sync.go`) procesa la respuesta del servidor de forma idéntica sin importar si la conexión fue directa (LAN) o por túnel (Tailcat). La decisión de auto-apply vs. inbox depende exclusivamente de:

1. `IsServerMode(c.Database)` — configuración local del colaborador (setting `server_mode`)
2. `autoSyncSet` — proviene de `auto_sync_paths` en la respuesta del servidor (owner)
3. `looksLikeProject` — si el path es un archivo de proyecto (`.drp`, etc.)

**Ninguna de estas tres condiciones depende del modo de transporte (LAN vs. Tailcat).**

---

## 9. Posibles explicaciones del síntoma observado

Dado que el código no diferencia LAN de Tailcat en esta decisión, si se observa que un archivo se aplica en LAN pero se queda en inbox en Tailcat, las causas más probables (fuera de una bifurcación de código inexistente) son:

| Hipótesis | Qué significaría | Cómo verificar |
|-----------|-----------------|----------------|
| **A. `server_mode` diferente** | El colaborador tiene `server_mode = "1"` en un escenario (todo se aplica automáticamente) y `"0"` en el otro (solo `auto_sync_paths` se aplican) | Verificar `SELECT value FROM settings WHERE key = 'server_mode'` en la BD del colaborador en ambos escenarios |
| **B. Archivo no en `auto_sync_paths`** | El owner no marcó el archivo como auto-sync, por lo que va al inbox. En LAN podría parecer que "se aplica" si `server_mode` está activo, o si el usuario aceptó el cambio sin darse cuenta | Verificar `SELECT * FROM persistent_resources WHERE auto_sync = 1` en la BD del owner |
| **C. Archivo es `project_file`** | Si el archivo es tipo proyecto (`.drp`, `.prproj`), nunca va al auto-apply aunque tenga `auto_sync = 1` | Verificar `kind` en `persistent_resources` para ese path |
| **D. Pérdida de `auto_sync_paths` en el transporte** | Los `auto_sync_paths` no llegan en la respuesta por túnel Tailcat | No hay evidencia de esto en el código; requeriría capturar el tráfico HTTP |

---

## 10. Conclusión

**No se encontró una condición o flag que controle la diferencia entre LAN y Tailcat en el auto-apply de cambios entrantes.** El código de `PullChanges` es idéntico para ambos transportes. La condición que decide si un archivo se aplica automáticamente o se queda en el inbox es:

```
auto-apply  si:  IsServerMode(c.Database) == true
              O  (path está en auto_sync_paths Y no es project_file)

inbox       si:  ninguna de las anteriores
```

Esta condición no hace referencia a `TailcatAddr`, `ServerURL`, `ModeLAN` o `ModeTailcat` en ningún punto.

**Recomendación:** Investigar la configuración de `server_mode` en el colaborador y el marcaje de `auto_sync` en el owner, ya que esos son los únicos factores que controlan este comportamiento según el código analizado.

---

## Archivos y líneas de referencia

| Archivo | Líneas | Función / elemento | Relevancia |
|---------|--------|-------------------|------------|
| `internal/server/client_sync.go` | 560-1039 | `PullChanges` | División autoOps / stagedOps |
| `internal/server/client_sync.go` | 742-777 | Lógica de categorización | Condición auto-apply vs inbox |
| `internal/server/client_sync.go` | 872, 929, 977, 1231 | `ApplyDeltaWithTrash`, `ApplyDelta` | Aplicación al árbol local |
| `internal/server/client_sync.go` | 938-949 | `stagedOps` → inbox + `CreateIncomingChange` | Registro en inbox |
| `internal/server/client_sync.go` | 1166-1295 | `AcceptIncomingChanges` | Aplicación manual desde inbox |
| `internal/server/client.go` | 160-203 | `clientFor` | Selección de transporte (LAN vs Tailcat) |
| `internal/server/client_mirror.go` | 88-219 | `AutoSyncLoop` / `autoSyncEligible` | Loop de auto-sync (sin distinción LAN/Tailcat) |
| `internal/server/client_mirror.go` | 242-250 | `advanceAutoSyncBackoff` | Backoff diferente solo en velocidad de reintento |
| `internal/server/sync.go` | 568-696 | `handlePull` | Construcción de `auto_sync_paths` en el owner |
| `internal/server/server_remote.go` | 20-180 | `handleRemoteProjectPush` / `Pull` | Endpoints del servidor remoto |
| `internal/server/server_remote.go` | 222-270 | `handleRemoteProjectIncoming` | Listado de cambios pendientes |
| `internal/server/server_remote.go` | 272-368 | `handleRemoteProjectIncomingDecide` | Aceptar/rechazar cambios del inbox |
| `internal/server/bridge.go` | 48-169 | `handleBridgePush` | Puente store-and-forward |
| `internal/server/bridge.go` | 173-224 | `handleBridgePull` | Pull desde puente |
| `internal/server/client_bridge.go` | 61-173 | `BridgePush` | Push al puente |
| `internal/server/client_bridge.go` | 205+ | `forwardBridgeQueues` | Reenvío de colas del puente |
| `internal/server/client_bridge.go` | 493+ | `pullBridgeManifests` | Sincronización de manifestos del puente |
| `internal/server/server_mode.go` | 24-33 | `IsServerMode` | Lectura del setting `server_mode` |
| `internal/db/sqlite.go` | 2944-2976 | `CreateIncomingChange` | Creación de filas en incoming_changes |
| `internal/db/sqlite.go` | 2986-2996 | `SettleIncomingChangeForPath` | Marcar como superseded |
