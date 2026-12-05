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

## 5. Notas de la ronda

```text
(espacio para observaciones, capturas y decisiones)
```
