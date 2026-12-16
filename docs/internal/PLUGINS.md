# PLUGINS.md — Nota de decisión: plataforma de plugins

> Estado: **documentado, no implementado**. Este archivo fija la decisión de
> **plataforma** para que terceros puedan construir herramientas "encima" de
> EspejoSync que procesen los datos cuando llegan al servidor (transcripción con
> Whisper, hojas de reporte, etc.). Leer junto a `ROADMAP.md` (backlog) antes de
> implementar.

## Contexto y motivación

EspejoSync es un hub-and-spoke: los bytes aterrizan siempre en la máquina del
propietario (`.pending/` → review → árbol canónico). Hoy, el único "trato" que
recibe un dato es el workflow de aprobación/archivado.

Objetivo de plataforma: permitir que cuando los datos llegan al servidor, una
herramienta externa les dé **tratamiento** y el resultado quede integrado en el
mismo flujo de proyectos (visible en review, descargable, en el log de
actividad).

Casos semilla detectados por el operador:

- **Transcripción automática** (Whisper) al recibir vídeo (~decenas de GB por
  archivo; el procesado es asíncrono y pesado).
- **Hoja de reporte**: resumen del proyecto/actividad generado como artefacto.

## Restricciones del repo que deciden la plataforma

1. **Windows + binario único en puro Go**, cero dependencias C
   (`modernc.org/sqlite`). El runtime no puede cargar código arbitrario.
2. **Go `-buildmode=plugin` NO está soportado en Windows** → plugins in-process
   en Go: imposible.
3. Los trabajos reales (Whisper = C++/Python; PDF/XLSX) no se pueden ejecutar
   bien en ningún runtime embebido; acabarían haciendo shell-out de todos modos.
4. **Precedente existente**: la app ya lanzaba procesos externos bajo demanda
   (cloudflared/frpc/frps; paquetes embebidos eliminados en 24.18-02). No es territorio
   nuevo.

## Opciones evaluadas

| Opción                             | Veredicto        | Motivo                                                                 |
|------------------------------------|------------------|------------------------------------------------------------------------|
| Go `plugin` buildmode              | ❌ no            | No existe en Windows (restricción 2).                                  |
| Runtime embebido (wazero/WASM, goja, gopher-lua) | ❌ no (ahora) | Dependencia nueva; sandbox innecesario (plugins de confianza del operador); los jobs pesados igual hacen shell-out (restricción 3). |
| **Solo** webhooks HTTP             | Complemento, no núcleo | Sirve para avisar/notificar (backlog "Webhooks/notificaciones"). Para Whisper local obligaría a un listener 24/7 + puertos + tokens. |
| **Subprocess + eventos + artefactos** | ✅ elegido     | Ajusta a las restricciones 1-4 y reutiliza patrones existentes.        |

## Decisión: plugins = procesos externos (subprocess) con contrato de eventos + carpeta de artefactos

Misma filosofía que `cloudflared`/`frp`: EspejoSync **lanza un ejecutable** y se
desentiende del resultado intermedio. Contrato (borrador de diseño; detallar en
la fase que lo implemente):

- **Configuración** (tabla/settings): reglas
  `{match: <glob/pattern sobre path>, command, args, timeout, enabled}`, por
  proyecto o globales.
- **Disparador**: cuando el archivo **llega al owner** ya está completo en disco
  en `.pending/` (da igual que pese 35 GB; el chunked reanudable ya lo dejó
  entero). Eventos propuestos: `file.received` (staged) y opcional
  `file.approved` / `file.reviewed`.
- **Runner asíncrono**: cola de jobs persistida en SQLite — mismo patrón que
  `bridge_queues` — con concurrencia limitada, timeout (+ kill) y log por job
  (`logs/jobs/<id>.log`). Un plugin que cuelga o crashea **nunca** tumba el exe.
- **Entrada al plugin**: argv o stdin JSON con
  `{type, project, sha256, path, ext, size, instance_id}` + la ruta absoluta del
  archivo.
- **Salida / artefactos**: el plugin escribe ficheros en
  `<proyecto>/.espejosync/artifacts/<sha256>/`; EspejoSync los indexa y los
  **enlaza al change del workflow de aprobación** (revisables en review,
  descargables, visibles en actividad). El resultado viaja por la
  infraestructura existente: cero mecanismos nuevos de distribución.
- **Resumen**: el plugin puede emitir un JSON por stdout
  (`{"title": "...", "tags": [...]}`) que se guarda como metadatos del
  artefacto.

Cualquier lenguaje sirve para escribir un plugin: solo tiene que ser un
ejecutable que cumpla el contrato (argv/evento → artefactos). No hace falta SDK
ni librerías.

## Casos de uso semilla

- **Whisper**: regla `match "*.mp4|*.mov|*.mkv"` → `whisper.cpp` /
  `faster-whisper` → artefacto `.txt/.srt/.json` enlazado al cambio. El
  propietario ve la transcripción en el review sin salir del flujo.
- **Hoja de reporte**: plugin que genera CSV/PDF desde `activity_log` +
  metadatos del proyecto → artefacto descargable.

## No-goals (fuera de esta decisión)

- Sin sandbox de seguridad: los plugins son de confianza (los instala el
  operador) y corren con sus permisos.
- Sin registry/mercado de plugins por ahora.
- Sin SDK en el sentido de librerías: el contrato es un **protocolo**.
- Sin hooks de UI in-process (el frontend solo muestra artefactos).

## Peligros / diseño a vigilar al implementar

- **Jobs largos**: la cola debe persistir reinicios y no bloquear el sync loop;
  dedupe por `(project, sha256, event)` para no re-transcribir el mismo archivo.
- **Retención de artefactos**: ¿se borran con el archivo fuente? ¿política de
  persistentes?
- **Windows**: escaping de args y rutas con espacios; lanzar con `exec.Command`
  directo (nunca por `cmd.exe`).
- **Anti-bucle**: un artefacto nuevo no debe re-disparar el mismo `match`
  (o sí, deliberadamente: re-transcripción al aprobar).

## Preguntas abiertas (resolver antes de implementar)

1. Trigger exacto: `file.received` (staged) o tras `approve` (camino canónico).
2. Alcance del `match`: global, por proyecto o por sección `rw`.
3. ¿Los artefactos nacen "pending" (requieren approve del owner) o son
   "directos" (aparecen inmediatamente)?

## Referencias

- Patrón de cola persistente: `bridge_queues` (`internal/db/sqlite.go`,
  `internal/server/client.go`).
- Precedente de procesos externos lanzados: cloudflared/frpc (paquetes embebidos eliminados en 24.18-02).
- Backlog: `ROADMAP.md` (item 10).