# Tareas manuales — Pendientes de validación real (tú)

> Todo lo que **se puede automatizar** ya está automatizado (tests Go + E2E
> Playwright). Esto es lo único que requiere **tu** mano y un PC real.
> Tachar con `[x]` cuando esté hecho y anotar el resultado.

---

## 1. TLS — Ver la URL verde en tu navegador (~30 s)

El flujo TLS está validado por `e2e\tls_trust_e2e.py` (7/7). El único paso que
no puede hacer el harness es **confiar el certificado en tu navegador de verdad**:

- [ ] Arranca `espejosync.exe` con TLS activo (config `tls.enabled: true`,
      `auto: true`; ver guía en README) y entra en la pestaña **Red**.
- [ ] Descarga la CA en `https://<IP>:<puerto>/api/cert/ca` (guárdala como
      `espejosync-ca.pem`).
- [ ] Instálala como autoridad raíz de confianza en Windows:
      doble clic al `.pem` → "Instalar certificado" → **Equipo local** →
      "Colocar todos los certificados en el siguiente almacén" →
      **Entidades de certificación raíz de confianza**.
- [ ] Recarga la página → URL **verde** (candado) y sin avisos.
- [ ] Confirma que el badge de la pestaña Red dice **TLS: Activo**.

Resultado: `_______________`

> Opcional: repite la instalación de la CA en el PC colaborador si también vas a
> usar HTTPS entre los dos.

---

## 2. Validación LAN real — 2 PCs + WiFi

Cubre el flujo hub-and-spoke de verdad (la suite E2E lo hace en un solo PC
automatizado; esto valida red/firewall/puertos).

Usa `TEST-LAN-CHECKLIST.md` (checklist completo). Resumen de las fases:

- [ ] **Preparativos (Fase 0)**: los 2 PCs en la misma red WiFi; `espejosync.exe`
      copiado al propietario; puerto elegido (`8080`, `9091`, lo que tengas libre).
- [ ] **Arrancar propietario (F1)** en PC A: `.\espejosync.exe --port 8080`
      → banner + UI con estilos.
- [ ] **Setup inicial (F2)**: contraseña maestra + nombre + modo **LAN**.
- [ ] **Firewall + URL para compartir (F3)**: pestaña Red → IP LAN visible y
      **Agregar Regla Firewall** (si pide admin: ejecutar como administrador).
- [ ] **Colaborador conecta (F4/F5)** desde PC B: abrir la URL compartida y
      entrar como usuario separado (crear `pepelu` en Usuarios).
- [ ] **Proyecto + invitación (F6)**: crear proyecto, token de invitación.
- [ ] **Unirse (F7)** desde PC B (token / link `/join?join_token=...`).
- [ ] **Subir archivo (F8)** desde PC B → en PC A aparece **Pendientes (1)**.
- [ ] **Aprobar (F9)** en PC A → el archivo aparece en el árbol.
- [ ] **Persistencia (F10)**: marcar persistente → PC B no puede borrar (403).
- [ ] **Actividad (F11)** y **Lock/reentrada (F12)**: log filtrado + reinicio sin
      pérdida de estado.
- [ ] Opcional — **archivo grande (>1 GB)**: la subida chunked reanudable ya
      existe; prueba una vez con un vídeo de >1 GB para ver el progreso real.

Resultado global (OK/FALLO + capturas): `_______________`

---

## 3. Bridge store-and-forward — 2 PCs + offline (validación real)

La suite E2E (`TestBridgeStoreForwardE2E`) valida el flujo en un solo proceso.
Esto prueba el despliegue real: **owner** en PC A, **nodo puente** en PC B,
**colaborador** desconectado del owner.

- [ ] En PC A (owner): crea el proyecto y activa el **modo puente** desde la UI
      (pestaña Red → sección **Puente** → **Activar Puente**). `POST /api/bridge/enable`
      requiere `{project_id, bridge_node_id}`; la UI (de momento) registra tu propio
      usuario como nodo puente. Si prefieres una cuenta dedicada, crea antes el
      usuario (ej. `bridgeu`) en la pestaña Usuarios — elegir el nodo puente desde
      la UI es un follow-up pendiente.
- [ ] En PC B (nodo puente): únete al proyecto con un remote project (auto-apply)
      usando las credenciales del usuario registrado como nodo puente y crea un
      **proyecto local espejo** sobre la misma carpeta local.
- [ ] Registra el mirror: `POST /api/remote-projects/bridge-register`
      `{"id": <remote_project_id>, "project_id": <proyecto_local_id>}` (cookie gate).
      Responde `{"instance_id": ...}`.
- [ ] Desde un PC C (colaborador) **con el owner apagado**: sube archivos → el
      push va a `/api/bridge/push` de PC B y queda en cola (`bridge_queues`).
- [ ] Enciende PC A: el `BridgeForwardLoop` (60 s) reenvía al owner → aparece
      **Pendientes (1)** y, al aprobar, el archivo llega al árbol canónico.
- [ ] `pullBridgeMirrors` (60 s) refresca el espejo de PC B y el colaborador
      puede hacer pull desde PC B.
- [ ] Comprueba estado con `GET /api/bridge/status?project_id=X`.

Resultado: `_______________`

---

## 4. Internet (opcional) — validación real fuera de la LAN

### 3a. Cloudflare Tunnel rápido
- [ ] Entra en modo **Internet** (pestaña Red) → se lanza el túnel (`trycloudflare.com`).
- [ ] Abre la URL `https://*.trycloudflare.com` desde fuera (móvil en datos).
- [ ] Confirma salud del túnel (badge "Salud" ok).

### 3b. Relay FRP 0.10.2 — validación en VPS Linux/macOS (IP pública estable)
El relay embebido está implementado y testeado a nivel E2E local (loopback);
falta **validarlo en una VPS real con IP pública estable** (topología decidida:
VPS Linux/macOS con scope expansion aprobada — binarios `frps_linux` +
`frps_darwin` embebidos, extracción por GOOS, Dockerfile multi-arch).

**Requisitos previos de scope expansion (solo si la VPS es Linux/macOS):**
- [x] Binarios `frps_linux` (v0.61.1) y `frps_darwin` (v0.61.1) colocados en
      `internal/frps/` (`frps_linux_amd64`, `frps_linux_arm64`,
      `frps_darwin_amd64`, `frps_darwin_arm64`) junto a `frps.exe` (Windows) —
      el build empaqueta el binario adecuado con `//go:embed` + build tags por
      `GOOS`/`GOARCH` (`internal/frps/binary_*.go`); `Extract()` en
      `internal/frps/frps.go` lo escribe a `espejosync-frps(.exe)` según
      `runtime.GOOS` (windows/linux/darwin) y lo reusa por tamaño. Los binarios
      NO se commitean (gitignore) — se descargan de GitHub Releases
      (`fatedier/frp` tag `v0.61.1`) igual que `frps.exe`: p.ej.
      `gh release download v0.61.1 --repo fatedier/frp --pattern "frp_0.61.1_linux_amd64.tar.gz"`.
- [x] `Dockerfile` actualizado a multi-arch (buildx `TARGETOS`/`TARGETARCH` +
      `CGO_ENABLED=0`; el binario frp correcto entra vía `//go:embed`, sin COPY
      externo). Tambien: imagen Go corregida de `golang:1.21-alpine` (obsoleta vs
      `go 1.26.2` en go.mod) a `golang:1.26-alpine`.
- [x] Build verificado: `go build ./internal/frps` para las 5 plataformas
      (windows/amd64, linux/amd64, linux/arm64, darwin/amd64, darwin/arm64),
      build completo para linux/amd64 + `CGO_ENABLED=0`, y `go test ./...`
      (incluido `internal/server`, suite E2E frps/frpc) — OK. Aun pendiente de
      validacion fisica: `docker buildx build --platform
      linux/amd64,linux/arm64,darwin/amd64 -t espejosync .` en la VPS (Docker no
      disponible en la maquina local), confirmando "exec format error" ausente.

**Checklist físico de validación (pasos ejecutables en orden):**

1. **DELEGACIÓN NS** (solo si el dominio actual no delega ya en el proveedor DNS
   elegido — p.ej. Cloudflare):
   - En el dashboard del registrador (DigitalPlat para
     `espejoparaversifurulaestohastaloshuevos.dpdns.org`), delegar la zona a los
     nameservers del proveedor DNS externo (Cloudflare: `*.ns.cloudflare.com`).
   - Verificar propagación: `Resolve-DnsName -Name <dominio> -Type NS` desde
     máquina externa → debe devolver los NS del proveedor externo.
   - *Nota:* DigitalPlat **no** tiene editor de registros DNS; la zona vive en el
     DNS externo (Cloudflare/FreeDNS/Hostry).

2. **CREACIÓN DE REGISTROS DNS** (en el proveedor DNS externo, p.ej. Cloudflare):
   - [ ] Registro `A <dominio>` → `<IP pública de la VPS>` (IPv4).
   - [ ] Registro `AAAA <dominio>` → `<IPv6 de la VPS>` (si el proveedor la da).
   - [ ] Registro `A *. <dominio>` → misma `<IP pública de la VPS>` (wildcard).
   - ⚠ **ADVERTENCIA (Pitfall 2):** `frp_server_addr` **NUNCA** detrás de proxy
     Cloudflare (nube naranja). El puerto 7000 no se proxya. Usar **DNS-only**
     (nube gris) para el hostname del relay o IP directa en `frp_server_addr`.

3. **VERIFICACIÓN DNS DESDE EL CLIENTE** (máquina del colaborador / portátil
   propietario — **fuera de la VPS**):
   ```powershell
   # Host base
   Resolve-DnsName -Name <dominio> -Type A
   # Debe devolver la IP pública de la VPS
   
   # Wildcard (sonda probe fija — nombre exacto para grep 19-04)
   Resolve-DnsName -Name usuario-espejosync-probe.<dominio> -Type A
   # Debe devolver la MISMA IP pública de la VPS
   ```
   - Equivalente automatizado: la sonda wildcard de la UI (19-02) rechaza con 400
     si `usuario-espejosync-probe.<dominio>` no resuelve (fail-fast enable gate).

4. **PUERTOS 7000/80 EN LA VPS** (firewall del SO + security group del proveedor):
   - [ ] **Firewall Windows (si VPS Windows):** `netsh advfirewall firewall add
     rule name="EspejoSync FRPS Control" dir=in action=allow protocol=TCP
     localport=7000` + `name="EspejoSync FRPS Vhost" dir=in action=allow
     protocol=TCP localport=80`
   - [ ] **Firewall Linux (ufw/iptables/firewalld):** p.ej. `ufw allow 7000/tcp`
     && `ufw allow 80/tcp`
   - [ ] **Security Group / Firewall del proveedor VPS** (AWS SG, Azure NSG,
     Hetzner Firewall, etc.): reglas de entrada TCP 7000 y 80 desde `0.0.0.0/0`.
   - ⚠ **NOTA (Pitfall 3):** El botón "Agregar Regla Firewall" de la UI **NO**
     abre 7000/80 automáticamente (solo `h.port` + UDP 53318). El relay escucha
     en `0.0.0.0` por defecto (`relayDefaults` en `relayconfig.go:24-28`:
     `BindAddr "" → "0.0.0.0"`) — exposición intencionada para servir LAN/Internet;
     el control real es el firewall del SO + security group del VPS + token
     compartido.

5. **RE-VERIFICACIÓN CADA SESIÓN** (Pitfall 5 — IP dinámica/DNS obsoleto):
   - [ ] **IP pública re-verificada en esta sesión** (casilla obligatoria antes
     de invitar colaboradores).
   - Ejecutar paso 3 (VERIFICACIÓN DNS) → confirmar que `<dominio>` y
     `usuario-espejosync-probe.<dominio>` resuelven a la IP **actual** de la VPS.
   - Si la IP cambió (poco probable en VPS, pero posible en migración),
     actualizar registros A + wildcard en el proveedor DNS y repetir verificación.

6. **ARRANQUE DEL RELAY EN LA VPS** (en-app, pestaña Red → sección Relay FRPS
   embebido):
   - [ ] `relay_subdomain_host` = `<dominio>` (p.ej.
     `espejoparaversifurulaestohastaloshuevos.dpdns.org`).
   - [ ] `relay_bind_port` = `7000` (defecto), `relay_vhost_port` = `80` (defecto).
   - [ ] `relay_token` = token largo aleatorio (copiar/guardar para clientes).
   - [ ] Pulsar **Activar Relay** → la UI valida fail-fast (gate DNS): el host base
     debe resolver; si no, error 400 con hint en español.
   - [ ] Confirmar badge **Relay: Activo** + `resolved_addrs` muestra la IP de la
     VPS (sin aviso ámbar).

7. **PRUEBA REAL DE SYNC** (cierre de la validación — D-19-04):
   - Con **2 clientes frpc** en máquinas distintas (o la VPS + 1 colaborador con
     `local_path` distinto), push de un archivo de prueba → aprobación en la UI
     del propietario → pull.
   - El subdominio derivado `usuario-espejosync-<id>.<dominio>` debe responder
     (HTTP 200 en vhost puerto 80).
   - Equivalente automatizado (loopback local): ejecutar
     ```powershell
     go test ./internal/server/ -run 'TestTwoFRPClientsEndToEnd|TestAutoResumeServesTwoClientsAfterReboot' -count=1
     ```
     (tests de 19-01 que validan 2 frpc simultáneos + auto-resume tras reboot).

8. **DOCUMENTACIÓN DE LA RUTA A RETOMAR** (si en el futuro se usa PC fijo en casa
   o DDNS — ruta no elegida ahora pero documentada):
   - PC fijo + IP fija: igual que arriba pero con port-forwarding 7000/80 en
     router doméstico + IP fija contratada al ISP.
   - PC fijo + DDNS: igual + cliente DDNS en router/VPS actualizando A + wildcard
     + casilla "IP pública re-verificada en esta sesión" obligatoria cada vez.
   - Cloudflare named tunnel (ruta paralela fase 18): túnel nombrado como camino
     principal mientras no haya torre estable; relay FRPS queda documentado para
     retomar (sin build tasks — add-alongside).

Resultado: `_______________`

### 3c. Ruta Sin-VPS: túnel nombrado Cloudflare con dominio de open-domains.com (planeado)
Alternativa a 3b que **no requiere Linux/Mac/VPS ni abrir puertos**: todo corre en
el Windows del propietario (cloudflared hace conexión saliente → funciona tras
CGNAT). El relay FRPS no se usa en esta ruta; la conectividad por Internet va por
el túnel nombrado (fase 18, `launchNamedTunnel` en `network.go:692`).

- ⚠ **Asignación por solicitud**: open-domains.com da subdominios gratis
  (`.is-not-a.dev`, `.is-cool.dev`, `.is-local.org`, `.is-a-fullstack.dev`,
  `localplayer.dev`, ...), pero la solicitud pasa por revisión manual de su
  proyecto GitHub (PR al repo `register`) y **pueden declinar la oferta**. Los
  **registros NS solo se habilitan a donadores** → sin donación no hay delegación
  a Cloudflare y la ruta muere ahí. Plan B si declinan: volver a 3b (VPS) o
  buscar otro proveedor de subdominio con NS por donación (p.ej. `eu.org`,
  `freedns.afraid.org` con dominio propio).
- Recomendación: usar un subdominio **PSL-listed** (`is-not-a.dev`,
  `is-cool.dev`, ...) — NO `open-comm.org` (no está en Public Suffix List;
  Cloudflare/edge pueden rechazar la zona o el wildcard).

**Pasos (todo desde Windows):**
1. **Solicitar subdominio** en open-domains.com: crear PR en su repo `register`
   con el JSON del subdominio (igual formato que los ejemplos: record A/CNAME +
   `owner.repo`/`owner.email`). Donar (Stripe) para desbloquear registros NS.
2. **Crear la zona en Cloudflare**: "Add a site" con el subdominio completo (p.ej.
   `espejosync.is-not-a.dev`). Cloudflare asigna 2 nameservers
   (`xxx.ns.cloudflare.com` / `yyy.ns.cloudflare.com`). Anotarlos — el dashboard
   queda "Pending Nameserver Update".
3. **Delegar NS en open-domains**: tras aceptar el PR, pedir/setear los registros
   NS del subdominio → los 2 nameservers de Cloudflare (gestión de open-domains
   para donadores). Esperar propagación
   (`Resolve-DnsName espejosync.is-not-a.dev -Type NS`).
4. **Wildcard**: añadir en Cloudflare el registro `CNAME *` →
   `<tunnel-uuid>.cfargotunnel.com` (o `A *.espejosync.is-not-a.dev` si el dominio
   base no da wildcard) — el derivado `usuario-espejosync-<id>.<dominio>` debe
   resolver. La sonda de 19-02 (`usuario-espejosync-probe.<dominio>`) sirve de
   fail-fast gate aquí también, pero ahora contra el túnel.
5. **Configurar el túnel nombrado en la app** (pestaña Red → modo Internet):
   - Wizard (fase 18): `cloudflared tunnel login` → `cloudflared tunnel create
     espejosync` → `cloudflared tunnel route dns espejosync <hostname>`.
   - Poner `credentials.json` (~/.cloudflared/<tunnel-id>.json), nombre del túnel y
     el hostname. `launchNamedTunnel` arranca `cloudflared tunnel --config ... run`
     con URL estable `https://<hostname>` (sin parseo de stdout).
6. **Validar sync real**: igual que en 3b paso 7 pero vía la URL del túnel — push
   de un archivo de prueba, aprobación, pull; `https://usuario-espejosync-<id>.<dominio>`
   responde 200 (vhost por el túnel).
7. **Re-verificación por sesión**: la URL del túnel es estable mientras el
   certificado/credencial sea válido; si cloudflared no arranca, el wizard cae a
   fallback quick tunnel (trycloudflare) — verificar que aparezca el badge.

### 3d. Ruta Tailscale (planeada): sin puertos, sin VPS, sin dominio
Alternativa a 3b y 3c que **no requiere abrir puertos en casa, ni VPS, ni dominio
ni NS**. Tailscale crea una **overlay network** (WireGuard) entre los equipos del
usuario y los colaboradores (máquina del dueño + máquina del colaborador entran al
mismo tailnet), con NAT traversal y relay DERP como fallback. Es una **capa 3**:
no es un túnel HTTP como cloudflared ni un relay como frps.

> **Estado**: implementado en la app (ROADMAP 0.10.3, 2026-09-23): la URL de
> invitación en modo LAN ahora resuelve el host efectivo (override → IP del
> tailnet cuando hay interfaz Tailscale → IP LAN) y hay un campo
> **"Host de invitación (opcional, Tailscale)"** en la pestaña Red para fijar un
> hostname MagicDNS a mano y/o corregir la IP si no se quería la automática.
> Pendiente: validación física en tailnet real (pasos abajo).

**Por qué no funcionaba como estaba (resuelto en 0.10.3):**

- La app escucha en `0.0.0.0` por defecto (`main.go:87`) → alcanzable por la
  interfaz Tailscale si NO se arranca con `-host 127.0.0.1` (el `.bat`/TLS actual
  sí lo pasa → con Tailscale hay que arrancar normal, bind `0.0.0.0`).
- La **URL de invitación** (el `server_url` que viaja dentro del token y que el
  colaborador NO puede editar al pegar, `web/static/app.js:520,561`) salía de
  `getLANIP()` (`internal/server/network.go:2635`), que devolvía la primera IPv4
  no excluida sin reconocer la interfaz Tailscale (ni su rango `100.64.0.0/10`)
  → podía incrustar la IP WiFi del dueño, inalcanzable por el tailnet. Ahora
  `getTailscaleIP()`/`getInviteURL` la detectan y priorizan, y el override lo
  fuerza explícitamente.

**Límites y matices (verificados):**

- Plan gratuito Personal: máquinas ilimitadas, **hasta 6 usuarios** (asientos por
  máquina). Suficiente para el modelo hub-and-spoke con pocos colaboradores.
- Cada colaborador entra a tu tailnet como usuario propio (**no hay URL pública
  ni login web**); el colaborador instala Tailscale, acepta tu invitación al
  tailnet y ya "ve" tu máquina.
- **Cifrado**: WireGuard dentro del tailnet → lo natural es **HTTP plano**
  (deshabilitar TLS) entre instancias. El TLS self-signed actual exigiría instalar
  la CA del dueño en la máquina de cada colaborador. `tailscale cert` da HTTPS
válido gratis para `maquina.tailnet.ts.net` pero publica el hostname en logs CT
   y obliga a que el `server_url` use ese hostname (campo de override de la app).
- **Archivos grandes (35 GB)**: el tráfico directo WireGuard suele negociar NAT
  traversal en residencial PPPoE; si falla, Todo cae por el relay DERP de Tailscale
  (~10-15 Mbps) → insuficiente para vídeo grande. Sin relay propio en el plan free.

**Pasos (0.10.3 implementado, todo desde Windows):**
1. Instalar Tailscale en el PC del propietario y en el del colaborador;
   iniciar sesión con la cuenta del dueño (mismo tailnet para ambos).
2. En EspejoSync: **arranque normal** (bind `0.0.0.0`, sin `-host 127.0.0.1`) y
   **TLS deshabilitado** (pestaña Red → desactivar TLS) — el tailnet ya cifra.
3. Verificar el `server_url` que genera la app en la pestaña Red (URL): debe ser
   `http://<IP-tailnet-o-hostname>:<puerto>`. Si la detección automática no te
   convence (p.ej. porque quieres MagicDNS o una IP concreta), escribe el host en
   **"Host de invitación (opcional, Tailscale)"** → Guardar; el campo muestra el
   host efectivo que se usa para las invitaciones.
4. Crear la invitación como siempre; el colaborador pega el token en su instancia,
   indica su carpeta local y pulsa Unirse → aceptar → `remote_project` creado.
5. **Validar sync real**: push de un archivo de prueba, aprobación, pull; luego
   repetir con un vídeo grande y comprobar que va por flujo directo (no DERP).
6. **Re-verificación por sesión**: `tailscale status` en ambos equipos (máquina
   visible y directo); si ambos tan detrás de CGNAT y no negocia directo, revisar
   en las puertas de enlace `tailscale ping <maquina>` (via DERP = lento).

### 3e. Tailcat embebido (0.10.3): sin instalar nada, sin cuenta

> **Estado del código: implementado, falta validación física tras NAT real.**
> tailcat v0.7.0 va embebido como librería Go dentro de `espejosync.exe`
> (sin instalación, sin cuenta, sin control plane). El propietario pulsa
> **Iniciar** en "Tunel por Tailcat (embebido)" (pestaña Red) y la app expone su
> puerto HTTP por un túnel WireGuard con dominio público (relay DERP gratis). La
> **dirección `tc...`** viaja dentro de la invitación; el colaborador la usa
> marcando **"Conectar vía Tailcat"** al unirse. Lo único que hay que probar en
> físico es que **dos PCs en redes distintas** (ambos tras NAT, sin apertura de
> puertos) sincronizan por esta vía.

> ⚠️ **Navegadores no entienden `tc...`**: el colaborador NO abre un enlace; pega
> el token en su propia instancia de EspejoSync y marca la opción Tailcat. El
> handshake de join y el sync viajan por el túnel del colaborador (no del
> navegador).

**Requisito**: dos PCs en **redes distintas** (p.ej. tu casa e Internet de un
amigo) con una copia de `espejosync.exe` cada uno. El relay DERP gratis es
rate-limited (~10-15 Mbps), suficiente para validar el flujo; el vídeo grande
debe terminar yendo por camino directo.

**Pasos:**
1. **Propietario**: pestaña **Red** → bloque "Tunel por Tailcat (embebido)" →
   **Iniciar**. Espera a que muestre la dirección `tc...` (la primera vez tarda
   unos segundos: descarga el mapa DERP y elige región; luego es estable incluso
   detenida y entre reinicios).
2. **Propietario**: crea la invitación en el proyecto como siempre. El panel de
   invitación ahora muestra además un campo "Dirección tailcat" cuando el túnel
   está iniciado.
3. **Propietario**: envía al colaborador **por un canal externo** (WhatsApp /
   correo / Telegram) el token de invitación **y** la dirección tailcat.
4. **Colaborador**: abre su propia instancia de EspejoSync → **Unirme con
   invitación** → pega el token. Debe salir el checkbox **"Conectar vía
   Tailcat"** (solo aparece si el token incluye dirección tailcat) → marca la
   carpeta local → **Unirse**.
5. Se guarda el proyecto remoto con `tailcat_addr`; el app hace el alta
   (`preview-join`) y el primer pull **a través del túnel**.
6. **Validar sync real**: push de un archivo de prueba, aprobación, pull; luego
   un archivo grande y comprobar que usa camino directo (relay solo de
   bootstrap). En el propietario el log debe mostrar `tailcat: started` y en el
   colaborador el push/pull debe completarse sin tocar ninguna URL pública.
7. **Reinicio del propietario**: repetir sin tocar nada — la dirección debe ser
   la misma (clave persistida) y el colaborador debe conectar sin cambios.

**Señales de fallo y remedios:**
- El botón Iniciar muestra un error de "mapa DERP": sin conexión a Internet en
  ese momento; reintenta cuando haya red.
- `tailcat_el túnel no pudo iniciarse` en pestaña Red: puerto en uso o entorno
  con restricciones; lee el log (nivel debug activa los logs de tailcat).
- El colaborador tarda mucho en el primer push: relay DERP (normal la primera
  vez); espera a que negocie el camino directo.

---

## 5. Flujo E2E de 10 pasos con servidor (3 instancias) — VALIDADO EN FÍSICO ✅

> Validado por el owner el **2026-11-24** con 3 PCs/instancias reales (servidor
> en `192.168.1.36`, propietario y colaborador en la misma LAN, colaborador en
> VM). Verificado de extremo a extremo con losdos extremos apagados por turnos;
> build `9af0c93` o posterior. Esto es la prueba física que faltaba: la suite
> Go/E2E cubre la lógica, pero no el despliegue real de 3 nodos. Se corrigieron
> seis fallos de arquitectura que bloqueaban este flujo (credenciales del
> custodio, re-resolución de la dirección en el accept, encolado/reenvío al
> propietario, propiedad de las filas `to_authority`, proyección de Pendientes
> y aplicación del force-push de la autoridad): commits `6479ff0`..`9af0c93`.

- [x] **Paso 11 — colaborador → propietario vía servidor**: propietario apagado,
      colaborador envía cambios; el servidor los recibe y aparecen en
      **Pendientes**; al encender el propietario se sincronizan y quedan como
      cambios pendientes de su decisión. ✅
- [x] **Paso 12 — propietario → colaborador vía servidor**: propietario modifica
      y envía con el colaborador apagado; el servidor aplica el cambio a su copia
      (force-push de la autoridad, sin revisión en el custodio); al encender el
      colaborador y hacer pull recibe el archivo con atribución del propietario. ✅

**Señales de éxito en el log del servidor:**
`hosted_forward_queued` → `bridge_forward_items_fetched` → `bridge: item forwarded to owner` (paso 11); `download completed` + aplicación al árbol canónico (paso 12).

**Limitación beta documentada (no es un fallo):** si el custodio (servidor) cae,
**no hay rehome ni fallback al propietario**. Se borra el proyecto alojado, se
crea uno nuevo como propietario y los colaboradores vuelven a añadir el remoto.
El comportamiento ideal pendiente (tanda de intentos a custodio + propietario y
reconciliación al volver el custodio) está descrito en
`.planning/debug/bridge-credentials-reachability-debug.md`. Requiere cambio de
`PRODUCT.md`/`INVARIANTS.md` antes de implementarse.

**Nota de observabilidad:** el aviso `auto-sync: could not resolve operator user`
no impide la sincronización (solo deja los eventos sin atribuir en Actividad).
Si aparece, revisa `operator_user_id` en settings y la tabla `users`.

---

## Deja estos "restos" a mano si algo falla

| Síntoma | Causa probable | Remedio |
|---------|----------------|---------|
| `ERR_CONNECTION_TIMED_OUT` en PC B | Firewall bloquea el puerto | Fase 3: regla firewall como admin |
| `ERR_CONNECTION_REFUSED` | El exe no corre / otro puerto | Verifica URL y proceso |
| URL marca "no seguro" en HTTPS | CA no instalada en ese navegador/PC | Repite la instalación de la CA |
| Carga sin estilos | URL https en vez de http | Usa `http://` salvo que quieras TLS |

---

## Referencias

- Checklist LAN completo: `TEST-LAN-CHECKLIST.md`
- Checklist Internet / Cloudflare: `TEST-INTERNET-CHECKLIST.md`
- Guía de usuario y setup: `README.md`
- Flujo de roles y persistencia: `README.md` (sección roles)

*Generado 2026-09-17.*