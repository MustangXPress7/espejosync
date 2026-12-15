# EspejoSync

<img src="logo.png" alt="EspejoSync logo" width="120" align="right" />

**EspejoSync es una red de custodia para equipos que trabajan con archivos grandes.** Un proyecto tiene una **autoridad** (quien decide) y un **custodio** (quien guarda y sirve los datos 24/7). Por defecto son el mismo nodo; en modo servidor se separan. Los colaboradores trabajan en su **espacio de trabajo** y envían **cambios** al custodio, que los **parka** hasta que la autoridad decide.

Pensado para flujos de vídeo y medios (archivos de decenas de GB), pero funciona con cualquier tipo de archivo.

**Lectura 24/7. Escritura con árbitro.**

> Estado: **beta 0.2.0**. La interfaz y los mensajes están en español.

## Modelo en 30 segundos

| Rol | Qué hace |
|---|---|
| **Autoridad** | Dueño del proyecto. Decide qué entra, quién puede y con qué alcance. |
| **Custodio** | Guarda los bytes y los sirve 24/7. Puede ser el PC del dueño o un servidor. **No aprueba contenido.** |
| **Colaborador** | Trabaja en su espacio y propone cambios. Su copia y sus versiones son suyas. |
| **Operador** | Administra la instancia (contraseña maestra, usuarios, red). No aprueba proyectos ajenos. |

- **Proyecto** = cadena de custodia: autoridad → custodio → colaboradores.
- **Parking** = cola durable de cambios. Si el destinatario no está, el cambio espera; no se pierde.
- **Espacio de trabajo** = copia local del colaborador, con sus versiones y cambios rechazados.
- **Conexión** = vínculo mutuo por QR o enlace. **Grant** = permiso de la autoridad sobre esa conexión.

Estados de un cambio: `draft → parked → applied`, con `rejected` y `expired` como salidas. `parked` no es "enviado"; `applied` no es "aprobado por el colaborador".

## Plataformas

| Plataforma | Estado en beta 0.2.0 |
|---|---|
| Windows (amd64) | Soportada (binario con bandeja del sistema) |
| Linux (amd64/arm64) | Build disponible (bandeja) |
| macOS (amd64/arm64) | Build disponible (bandeja) |
| Docker (multi-arch) | Disponible (modo servidor/headless) |

La documentación de arranque rápido de abajo usa ejemplos de Windows; en Linux/macOS cambia el nombre del binario y la ruta.

### Descargas en Linux y macOS

En las releases hay un `.tar.gz` por plataforma (`-linux-amd64`, `-linux-arm64`, `-darwin-amd64`, `-darwin-arm64`). Extrae el contenido en una carpeta de tu usuario y arranca `./espejosync`; el archivo `LEEME.txt` incluido repite estos pasos. Los datos se crean junto al ejecutable, así que conviene no extraerlo en una carpeta de solo lectura.

Los binarios publicados **sin extensión** (`espejosync-...-linux-*`, `espejosync-...-darwin-*`) son el payload del actualizador interno: `manifest.json` apunta a ellos para reemplazar el ejecutable en marcha. No hace falta descargarlos: si actualizas desde la interfaz, el programa ya los usa. En macOS, sin firma/notarizar, puede hacer falta `xattr -d com.apple.quarantine espejosync` la primera vez.

## Requisitos

- **Para ejecutar el binario publicado:** no requiere Go ni Node.
- **Para compilar desde código:** Go `1.27` (ver `go.mod`).
- **Para recompilar el frontend** (solo si tocas `web/static`): Node.js + npm (`npm run build`).
- **Red:** LAN para uso local; para acceso remoto en beta el camino recomendado es Tailcat.

## Inicio rápido (Windows)

### Opción A: ejecutable

1. Descarga/copia `espejosync.exe` en una carpeta.
2. Ejecútalo (doble clic o terminal).
3. Abre la interfaz (por defecto `http://localhost:9595/`, o el puerto que pases con `--port`).
4. Completa el setup inicial: contraseña maestra, nombre y modo de red.

Datos locales por defecto: `./data/` y `./espejosync.db` junto al ejecutable.

### Opción B: compilar desde código

```bash
go build -o espejosync.exe .
.\espejosync.exe --port 8080
```

Frontend (solo si modificas `web/static`):

```bash
npm run build
```

### Opción C: prueba local aislada

```powershell
.\iniciar.bat
# o
.\iniciar.ps1
```

Arranca en `http://localhost:9091/` con datos de prueba (`./data-test/`, `./espejosync-test.db`), sin tocar los datos reales.

## Uso básico

1. **Crear proyecto**: dashboard → `+ Nuevo → proyecto`.
2. **Conectar**: añade un contacto por DID/enlace o comparte un servidor.
3. **Conceder acceso**: la autoridad otorga un grant (sección y rol `ro`/`rw`).
4. **Enviar cambios**: el colaborador trabaja en su espacio y envía.
5. **Decidir**: la autoridad aprueba o rechaza; el cambio queda en parking hasta la decisión.
6. **Recibir**: el colaborador hace pull y conserva su copia local.

## Red y acceso remoto

- **LAN**: soportada en beta. El servidor escucha en `0.0.0.0`; revisa el firewall del sistema.
- **Tailcat**: camino remoto recomendado en beta (WireGuard embebido, sin cuenta ni abrir puertos).
- **Cloudflare Tunnel / FRP / UPnP**: retirados de la superficie beta (sus rutas responden `410`); el código y los binarios siguen embebidos en el ejecutable, pendientes de poda posterior. En beta el camino remoto es Tailcat y el local, LAN.

## Seguridad

- No abras issues públicos para vulnerabilidades: ver [SECURITY.md](SECURITY.md).
- EspejoSync no cifra la base de datos en reposo; protege el dispositivo donde corre.
- Usa contraseña maestra fuerte.
- Habilita TLS si expones el nodo fuera de LAN.
- No dejes túneles activos más tiempo del necesario.

## Documentación

| Documento | Para qué |
|---|---|
| [PRODUCT.md](PRODUCT.md) | Modelo de producto y alcance |
| [INVARIANTS.md](INVARIANTS.md) | Invariantes de ingeniería |
| [docs/API.md](docs/API.md) | Referencia de endpoints (fuente de verdad: `internal/server/routes.go`) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Visión de arquitectura |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Cómo contribuir/reportar |
| [CHANGELOG.md](CHANGELOG.md) | Cambios por versión |

> Nota: el repositorio puede contener documentos internos de trabajo (planificación/diagnóstico). La entrada pública es este README.

## Desarrollo

```bash
go test ./...
npm test
```

Configuración/flags principales: `--host`, `--port`, `--storage`, `--db`, `--config`, `--headless`, `--console`.

## Licencia

[MIT](LICENSE.md)
