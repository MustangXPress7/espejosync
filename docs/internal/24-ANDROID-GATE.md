# 24-ANDROID-GATE.md — Research gate de Android (gomobile) para la beta

> Estado: **diferido con razón escrita**. Android no entra en la beta; la decisión es
> retomable en post-beta sin redescubrir la arquitectura. Este documento es un
> artefacto local de fase, no un documento de producto paralelo: no modifica
> `PRODUCT.md`, `INVARIANTS.md` ni `DELETE.md`.

## Contexto

EspejoSync es, por diseño, un **binario portable único** de Go con todo embebido
(`//go:embed web`, SQLite puro Go, transporte) que se instala con doble clic y
vive en la bandeja del sistema (Windows) o como servidor HTTP headless (Linux,
macOS, Docker) (D-24-12, `PRODUCT.md` sección "Qué es").

El owner planteó, el 2026-11-30, una matrix multiplataforma que incluyera Android
**"si es viable"** (condición explícita). La beta ya entrega Windows (tray
completo), Linux, macOS y Docker (headless) desde el mismo binario y el mismo
número `beta 0.1.0` (D-24-08/D-24-12). Android queda condicionado a este research
gate: si `gomobile` no encaja con el modelo "servidor embebido + UI HTTP", se
difiere con la razón escrita, sin forzar una app nativa.

## Pregunta

¿Puede `gomobile` empaquetar EspejoSync como un nodo Android (servidor embebido +
UI HTTP) sin introducir cgo, una segunda pila de sincronización ni un segundo
canal de distribución, y sin contradecir `PRODUCT.md:45` ("No es una app móvil
nativa") ni `DELETE.md:72` ("App móvil — post-beta")?

## Decisiones consideradas

### Opción A — `gomobile build` de la app completa (binario Android)

- `gomobile build` produce un APK a partir de un `main` package. El binario Go
  con `//go:embed`, SQLite puro Go y sin cgo **compila** para `android/arm64`
  sin cgo (Go soporta `GOOS=android`).
- Pero un proceso Go en Android no puede vivir como app de usuario sin una
  Activity/Service nativa: Android mata procesos en background y exige un
  foreground service con notificación persistente para servir 24/7. Eso obliga a
  un wrapper en Java/Kotlin y a un proyecto Gradle, es decir, a una **segunda
  pila de build y distribución** (Play Store / sideload), contradictoria con el
  binario único y la entrega por GitHub Releases (D-24-11).
- La UI HTTP embebida sería accesible desde el navegador del dispositivo o un
  WebView, pero requiere el wrapper nativo para abrirlo y para gestionar el ciclo
  de vida; no es "doble clic y listo".

### Opción B — `gomobile bind` (biblioteca AAR) consumida por una app nativa

- `gomobile bind` genera un AAR que expone funciones Go exportadas a Java. No
  fuerza cgo para código puro Go, pero **obliga a escribir y mantener una app
  Android nativa** (Activities, permisos de almacenamiento, red, foreground
  service) que replique lo que el binario ya hace por sí solo en escritorio.
- Introduce una segunda pila de sincronización/distribución y un segundo canal de
  release, exactamente lo que D-24-12 y D-24-11 evitan ("un único workflow
  publica los artefactos de todos los SO desde el mismo binario").
- No encaja con el modelo "servidor embebido + UI HTTP" sin reescribir la SPA
  en una capa nativa o embeber un WebView, que es precisamente una app móvil
  nativa disfrazada.

### Opción C — Diferir Android a post-beta (elegida)

- Coherente con `PRODUCT.md:45` ("No es una app móvil nativa") y `DELETE.md:72`
  ("App móvil — post-beta").
- No introduce superficie nueva sin borrado (INV-18): la matrix de la beta se
  cierra con Windows, Linux, macOS y Docker; Android no se fuerza ni se simula.
- La hipótesis queda documentada y retomable: cuando post-beta lo justifique, se
  evaluará un wrapper nativo (foreground service + WebView o navegador del
  dispositivo) sobre el mismo binario/servidor embebido, reutilizando el
  contrato de GitHub Releases (D-24-11) sin cambiar el formato del manifiesto.

## Decisión registrada — Android: **diferido con razón escrita**

`gomobile` no encaja con el modelo "servidor embebido + UI HTTP" de EspejoSync
sin introducir un wrapper nativo Android (Java/Kotlin + Gradle) y un segundo
canal de distribución, lo cual contradice el principio de binario único y
portable de `PRODUCT.md` y el alcance de la beta (`DELETE.md:72`). Por tanto:

1. **Android no entra en la beta** (D-24-12). No se publica APK ni AAR desde
   `release.yml`.
2. La viabilidad queda **diferida** a post-beta, con la razón anterior escrita.
   Si en el futuro se retoma, la entrada natural es un foreground service
   Android que ejecute el mismo servidor embebido y sirva la SPA al navegador del
   dispositivo o a un WebView, sin tocar el contrato de auto-actualización.
3. No se modifica `PRODUCT.md`, `INVARIANTS.md` ni `DELETE.md`: el estado
   "App móvil — post-beta" de `DELETE.md:72` y "No es una app móvil nativa" de
   `PRODUCT.md:45` siguen vigentes.

## Nota de alcance — macOS

El tray nativo de macOS también queda **fuera de la beta** (Q24-01 es
Windows-only). macOS se entrega como el mismo servidor HTTP headless con apertura
de navegador, sin tray, apoyándose en los stubs `!windows` del código (igual que
Linux y Docker). No hay segunda implementación de tray ni superficie adicional.

## Referencias

- `PRODUCT.md:45` — "No es una app móvil nativa".
- `PRODUCT.md:159-170` — alcance de la beta.
- `DELETE.md:72` — "App móvil — post-beta".
- `P2P-TRANSPORT.md` — forma de nota de decisión retomable (estado, contexto,
  decisiones rechazadas, razón).
- `.planning/phases/24-release-beta-tray-logo/24-CONTEXT.md` — D-24-12, Q24-01.
- `.planning/phases/24-release-beta-tray-logo/24-RESEARCH.md` — Environment
  Availability y notas de plataforma.
- `.github/workflows/release.yml` — matrix de la beta (sin Android).