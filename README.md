# EspejoSync

<img src="logo.png" alt="EspejoSync logo" width="120" align="right" />

**Idioma: Español · [English](README.en.md)**

**Red de custodia para equipos que trabajan con archivos grandes.**

Un proyecto tiene una **autoridad** (quien decide) y un **custodio** (quien guarda y sirve los datos 24/7). Los colaboradores trabajan en su **espacio de trabajo** y envían **cambios** al custodio, que los **parka** hasta que la autoridad decide.

Pensado para vídeo y medios (archivos de decenas de GB), pero funciona con cualquier tipo de archivo. **Lectura 24/7. Escritura con árbitro.**

![Release](https://img.shields.io/github/v/release/MustangXPress7/espejosync?include_prereleases&label=release)
![License](https://img.shields.io/badge/license-MIT-green)
![Plataformas](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue)

![Dashboard de EspejoSync](docs/screenshots/dashboard.png)

## Descargar

**[⬇ Descargar la última versión](https://github.com/MustangXPress7/espejosync/releases/latest)**

| Plataforma | Archivo recomendado | Notas |
|---|---|---|
| Windows (64-bit) | `espejosync-...-windows-amd64.exe` | Doble clic. |
| macOS (Apple Silicon) | `espejosync-...-darwin-arm64.dmg` | Abre el DMG y arrastra `EspejoSync.app` a Aplicaciones. |
| macOS (Intel) | `espejosync-...-darwin-amd64.dmg` | Abre el DMG y arrastra `EspejoSync.app` a Aplicaciones. |
| macOS (Homebrew) | `brew install --cask mustangxpress7/tap/espejosync` | Canal recomendado en macOS. |
| Linux (64-bit) | `espejosync-...-linux-amd64.AppImage` | `chmod +x` y ejecútalo. |
| Linux (ARM64) | `espejosync-...-linux-arm64.AppImage` | `chmod +x` y ejecútalo. |

> Los archivos sin extensión y los `.sha256` de la release son para el actualizador interno/verificación. Para instalar, usa los archivos de la tabla.

**Enlaces rápidos:** [Inicio rápido](#inicio-rápido) · [Uso básico](#uso-básico) · [Red y acceso remoto](#red-y-acceso-remoto) · [Seguridad](#seguridad) · [Documentación](#documentación) · [Desarrollo](#desarrollo) · [Changelog](CHANGELOG.md)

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

## Inicio rápido

### Windows

1. Descarga `espejosync-...-windows-amd64.exe` desde la [última release](https://github.com/MustangXPress7/espejosync/releases/latest).
2. Ejecútalo (doble clic o terminal).
3. Abre la interfaz (por defecto `http://localhost:9595/`, o el puerto que pases con `--port`).
4. Completa el setup inicial: contraseña maestra, nombre y modo de red.

Datos locales por defecto: `./data/` y `./espejosync.db` junto al ejecutable.

### macOS

1. Descarga el `.dmg` de tu arquitectura desde la [última release](https://github.com/MustangXPress7/espejosync/releases/latest), o instala con Homebrew:
   ```bash
   brew install --cask mustangxpress7/tap/espejosync
   ```
2. Abre `EspejoSync.app`.
3. Abre `http://localhost:9595/` y completa el setup inicial.

> Nota macOS: la app no está notarizada (firma ad-hoc). Si Gatekeeper la bloquea, usa clic derecho → Abrir la primera vez.

### Linux (amd64)

1. Descarga `espejosync-...-linux-amd64.AppImage` desde la [última release](https://github.com/MustangXPress7/espejosync/releases/latest).
2. Dale permisos y ejecútalo:
   ```bash
   chmod +x espejosync-*-linux-amd64.AppImage
   ./espejosync-*-linux-amd64.AppImage
   ```
3. Abre `http://localhost:9595/` y completa el setup inicial.

> Notas Linux: el AppImage requiere GTK3/AppIndicator3 en el sistema. Si no hay FUSE/libfuse2, puedes arrancarlo con `--appimage-extract-and-run`. El AppImage amd64 requiere glibc >= 2.39 (Ubuntu 24.04+ o equivalente); el AppImage arm64 se publica para Linux arm64 compatible. Consulta las notas de la release para detalles.

### Prueba local aislada (desde código)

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
- **Túneles alternativos (Cloudflare/FRP/relay/UPnP)**: retirados de la superficie beta. En beta el camino remoto soportado es Tailcat y el local, LAN.

## Seguridad

- No abras issues públicos para vulnerabilidades: ver [SECURITY.md](SECURITY.md).
- EspejoSync no cifra la base de datos en reposo; protege el dispositivo donde corre.
- Usa contraseña maestra fuerte.
- Habilita TLS si expones el nodo fuera de LAN.
- No dejes túneles activos más tiempo del necesario.

## Documentación

| Documento | Para qué |
|---|---|
| [Releases](https://github.com/MustangXPress7/espejosync/releases) | Descargas, notas de versión y checksums |
| [PRODUCT.md](PRODUCT.md) | Modelo de producto y alcance |
| [INVARIANTS.md](INVARIANTS.md) | Invariantes de ingeniería |
| [docs/API.md](docs/API.md) | Referencia de endpoints (fuente de verdad: `internal/server/routes.go`) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Visión de arquitectura |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Cómo contribuir/reportar |
| [SECURITY.md](SECURITY.md) | Cómo reportar vulnerabilidades |
| [CHANGELOG.md](CHANGELOG.md) | Cambios por versión |

> Nota: el repositorio puede contener documentos internos de trabajo (planificación/diagnóstico). La entrada pública es este README.

## Desarrollo

Requisitos para compilar desde código:

- Go `1.27` (ver `go.mod`).
- Node.js + npm solo si modificas `web/static` (`npm run build`).
- No requiere Go ni Node para ejecutar los binarios publicados.

```bash
go build -o espejosync.exe .
```

Frontend (solo si modificas `web/static`):

```bash
npm run build
```

Tests:

```bash
go test ./...
npm test
```

Configuración/flags principales: `--host`, `--port`, `--storage`, `--db`, `--config`, `--headless`, `--console`.

## Licencia

[MIT](LICENSE.md)
