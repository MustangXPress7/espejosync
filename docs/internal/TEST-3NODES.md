# TEST-3NODES — UAT de 3 instancias (servidor + 2 usuarios)

> Flujo de aceptación de 12 pasos (el “10 pasos” es el nombre de la fase; el
> documento de referencia es `23.5-UAT-FLOW-SERVIDOR.md`).
>
> Build de referencia: `main` @ `3374b56`.
> Fecha de la ronda: __________
> Entorno: [ ] 3 PCs  [ ] 1 PC con 3 puertos

## 0. Puesta a punto

### 0.1 Compilar

```powershell
npm run build
go build -o espejosync.exe .
```

### 0.2 Tres PCs (recomendado)

En cada PC:

1. Copia `espejosync.exe` y ejecuta `iniciar.bat`.
2. La primera vez elige **S** (reset). El reset deja `server_mode=0`.
3. Comprueba que responde `http://IP:9091/api/health`.
4. Permite el puerto en el firewall (red privada) si Windows pregunta.

### 0.3 Un solo PC (tres puertos)

No ejecutes tres `iniciar.bat`: chocan en 9091. Usa datos y puertos separados:

```powershell
# Servidor
.\espejosync.exe --port 9601 --storage .\data-server --db .\server.db

# Usuario 1
.\espejosync.exe --port 9602 --storage .\data-u1 --db .\u1.db

# Usuario 2
.\espejosync.exe --port 9603 --storage .\data-u2 --db .\u2.db
```

En un solo PC la discovery LAN puede ver peers duplicados; para el flujo de
servidor es más fiable usar tres PCs.

### 0.4 Antes de empezar

- [ ] Las tres instancias arrancan y responden `/api/health`.
- [ ] Cada una tiene su propia DB y carpeta de datos.
- [ ] El servidor está en la misma red y es alcanzable por IP.
- [ ] `server_mode` está a `0` en Usuario 1 y Usuario 2.
- [ ] Tengo abiertas las tres UIs y las tres consolas de log.

### 0.5 Huella del certificado (D-24.3-06 / 24.3-07)

Antes de confiar en un custodio por TLS:

1. En el nodo custodio, obtén la huella del certificado que sirve (la misma huella SHA-1 DER que muestra/usa la instalación de CA).
2. Comprueba que la huella que presenta el certificado TLS coincide con la huella firmada en la invitación (`cert_fp`) que emitió la autoridad para ese custodio.
3. Si la huella no coincide o falta cuando la invitación la exige, **no** confíes en la conexión: regenera/reemite la invitación y vuelve a comprobar.
4. Resultado esperado: la invitación solo se acepta cuando la huella presentada coincide con la huella firmada; una huella distinta o una invitación obsoleta tras regenerar el cert se rechaza.

## 1. Los 12 pasos

Marca cada paso: **OK**, **FALLO**, **BLOQ** o **N/A**.

| # | Paso | Esperado | Resultado | Evidencia |
|---|------|----------|-----------|-----------|
| 1 | El servidor se presenta | Usuario 1 obtiene el enlace/datos del servidor | | |
| 2 | Usuario 1 añade el servidor | Servidor registrado; Usuario 1 **no** entra en modo servidor | | |
| 3 | El servidor acepta el contacto | Contacto visible y verificado en ambos lados | | |
| 4 | Usuario 1 crea un proyecto | Proyecto local; UI de cliente | | |
| 5 | Usuario 1 comparte el proyecto al servidor | Entrega real o error honesto (nunca 200 fingido) | | |
| 6 | El servidor acepta y aloja | Proyecto alojado visible en el servidor | | |
| 7 | Usuario 2 manda su DID a Usuario 1 | Solicitud entregada de verdad; si no hay dirección, toast honesto | | |
| 8 | Usuario 2 acepta | Contacto mutuo, sin fantasma “sin verificar” | | |
| 9 | Usuario 1 invita a Usuario 2 al proyecto | Invitación entregada al contacto | | |
| 10 | Usuario 2 acepta y hace pull inicial | `remote_project` creado; pull con progreso | | |
| 11 | Usuario 1 offline; Usuario 2 envía cambios | El servidor los recibe/parka; al volver Usuario 1 los ve y aprueba | | |
| 12 | Usuario 1 offline envía cambios; Usuario 2 vuelve | El servidor los recibe; Usuario 2 los ve como cambios de Usuario 1 | | |

### Paso 11 — detalle

1. Usuario 1 cierra su instancia (o desconecta la red).
2. Usuario 2 modifica un archivo y pulsa **Enviar cambios**.
3. En el servidor:
   - [ ] El cambio aparece en el servidor (parking/pendientes).
   - [ ] No hay un 200 fingido si el servidor no recibió bytes.
4. Usuario 2 se desconecta.
5. Usuario 1 vuelve a conectar.
6. Usuario 1:
   - [ ] Ve el cambio en Parking/Pendientes.
   - [ ] Puede aprobarlo o rechazarlo.
   - [ ] El archivo aparece en su árbol canónico al aprobar.

### Paso 12 — detalle

1. Usuario 1 modifica un archivo con Usuario 2 desconectado.
2. Usuario 1 envía cambios; el servidor debe recibirlos.
3. Usuario 1 se desconecta.
4. Usuario 2 reconecta:
   - [ ] El cambio aparece como **Entrantes** (parking).
   - [ ] Se atribuye a Usuario 1 (`from_name` coherente).
   - [ ] No hay duplicados ni eventos fantasma.

## 2. Evidencia que hay que guardar si algo falla

### APIs

En la instancia que falle:

```text
GET /api/health
GET /api/network/status
GET /api/parking
GET /api/sync/inbox?all=1
GET /api/remote-projects
```

### Logs

- Servidor: `data-server/logs/espejosync.log` (o `data-test/logs/...` en `iniciar.bat`).
- Usuario 1: `data-u1/logs/espejosync.log`.
- Usuario 2: `data-u2/logs/espejosync.log`.
- Consola del navegador (F12) de la instancia que falla.

### DB (solo lectura)

```powershell
.\espejosync.exe admin .\server.db settings
.\espejosync.exe admin .\server.db usuarios
.\espejosync.exe admin .\server.db remotos
.\espejosync.exe admin .\server.db integridad
```

## 3. Registro de incidencias

| ID | Paso | Síntoma | Esperado | Evidencia | Estado |
|----|------|---------|----------|-----------|--------|
| F-01 | | | | | |
| F-02 | | | | | |
| F-03 | | | | | |

Plantilla:

```text
### F-0N — Paso N
- Esperado:
- Observado:
- Logs:
- APIs:
- DB:
- Hipótesis:
```

## 4. Riesgos conocidos de esta ronda

- **D-23.5-5'**: el contacto del servidor puede no aparecer hasta compartir y
  aceptar un proyecto.
- **D-23.5-6'**: Usuario 1 puede ver opciones de servidor en su propio dashboard
  tras sincronizar.
- **D-23.5-7'**: la solicitud de contacto puede quedar unilateral.
- **Pasos 11–12**: el servidor debe reenviar los bytes que el colaborador dejó
  en `.pending`; es el punto menos validado. Si el parking dice “parked” pero el
  owner no recibe el archivo, mira el log del servidor (`inbox worker`,
  `drain`, `push pipeline`).
- **`push-to-server` legacy**: si ves un 401, es la ruta antigua con Basic Auth.
  El botón actual “Enviar cambios” ya no la usa.
- **Un solo PC**: discovery y peers pueden duplicarse; no lo confundas con un
  bug de sync.

## 5. Escenario grande 24.3 (D-24.3-08, complementario)

Escenario automatizado (Playwright, `e2e/integrity-3nodes.spec.ts`) **gated**:
solo se ejecuta cuando se fija la variable de entorno. No se afirma ejecución ni resultado sin evidencia real (exit code + registro por hito).

```powershell
$env:ESPEJOSYNC_E2E_LARGE_MB="11000"   # >= 10240 MB (archivo >= 10 GB, sparse)
npm --prefix e2e test
```

Guion (tres nodos, autoridad desconectada):

1. Crear archivo >= 10 GB (sparse) y calcular huella SHA-256 (streaming).
2. Arrancar custodio (modo servidor), autoridad y colaborador como procesos separados con DB/storage aislados. Sembrar `large.bin` en el árbol canónico del custodio (proyecto del custodio).
3. Crear en el **workspace real del colaborador** (antes del push) la copia `workspaceCopyPath` y registrar su `baselineWorkspaceHash` (SHA-256 streaming) y tamaño basal. Ese mismo archivo es el origen del push.
4. Desconectar la autoridad (detener proceso).
5. **Pull 200 (lectura real del custodio)**: con la autoridad detenida, hacer una lectura de datos del proyecto contra `custodian.baseURL` (p. ej. `/api/files?project_id=...`) y exigir HTTP 200 y cuerpo que exponga el árbol canónico con `large.bin`. `/api/health` solo vale como señal de arranque, no como prueba de lectura 24/7.
6. **Push parked**: enviar el cambio del colaborador al custodio y comprobar que queda en estado `parked`.
7. Volver la autoridad y **decidir** el cambio (accept).
8. **Decisión aplicada**: comprobar estado `applied` (o ausencia de pendiente) en el custodio.
9. **Copia del colaborador conservada**: comprobar que `workspaceCopyPath` (el mismo archivo real, no una copia creada dentro de la aserción) sigue existiendo con el tamaño basal y que su SHA-256 coincide con `baselineWorkspaceHash`.

Este escenario complementa (no sustituye) los 12 pasos manuales anteriores. Si no se ejecuta, el resultado se registra como `not_run` con motivo (nunca `pass`).

## 6. Notas de la ronda

```text
(espacio para observaciones, capturas y decisiones)
```
