import { test, expect, type Page } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { unlockGate, openConexion } from './helpers';

// Cierra las ventanas 5, 6, 7 y 12 del registro WINDOWS.md, que hasta ahora
// estaban abiertas porque no habia harness de navegador. Todas se verifican
// contra el DOM real medido (no contra suposiciones): los selectores de tab,
// el texto del toast y la visibilidad de los botones se comprobaron contra la
// app en marcha antes de escribir estas aserciones.

// ---------------------------------------------------------------------------
// Ventana 5 (phase 15, 15-02): banner de readiness, chips y salto al check.
// ---------------------------------------------------------------------------

test('readiness: banner eliminado del dashboard; el panel de Conexión sigue pintando los 5 checks', async ({ page }) => {
  await unlockGate(page);

  // 22.11-04 (D-03): el banner ya no existe — ni contenedor, ni titulo, ni
  // resumen, ni chips. El estado conectado vive en el menu +Nuevo y el detalle
  // en el panel de la tab Conexion.
  await expect(page.locator('#readiness-banner')).toHaveCount(0);
  await expect(page.locator('#readiness-banner-title')).toHaveCount(0);
  await expect(page.locator('#readiness-banner-summary')).toHaveCount(0);
  await expect(page.locator('#readiness-banner-chips')).toHaveCount(0);

  // HIGH-01 (code review): el panel de Conexion se valida contra los VALORES
  // del payload real de /api/network/readiness (lan_ip y, si el tunel esta
  // activo, tunnel_url) — no contra etiquetas pintadas. El payload se lee una
  // vez y se reutiliza mas abajo para cruzar las filas de la tab Conexion.
  const payload = (await (await page.request.get('/api/network/readiness')).json()) as Record<string, any>;

  // Cada fila del panel marca ok/missing. El pintado lo hace loadReadiness() en
  // su poll de 5s, asi que hay que esperar a que marks las 5 filas: leerlas de
  // golpe tras abrir la tab las pilla en su estado inicial del HTML, sin clases.
  await openConexion(page);
  await expect
    .poll(
      async () => page.locator('#readiness-checks li.ok, #readiness-checks li.missing').count(),
      { timeout: 15_000, message: 'loadReadiness() deberia marcar las 5 filas' },
    )
    .toBe(5);

  const rows = await page.locator('#readiness-checks li[data-check]').evaluateAll((els) =>
    els.map((e) => ({
      key: (e as HTMLElement).dataset.check ?? '',
      ok: (e as HTMLElement).classList.contains('ok'),
      missing: (e as HTMLElement).classList.contains('missing'),
    })),
  );
  expect(rows.length).toBe(5);
  for (const r of rows) {
    // Exactamente uno de los dos: ni filas sin marcar ni doblemente marcadas.
    expect(r.ok !== r.missing, `${r.key} debe llevar ok o missing`).toBe(true);
  }

  // Solo cruzamos los DOS checks cuyo valor frontend es una copia directa del
  // payload (`!!d.lan_ip` y `!!d.invite_url_ok`). Los otros tres NO se comparan
  // contra el valor crudo a proposito: la fila se deriva con una clausula OR
  // (app.js computeReadinessSummary -> `firewall_rules_exist: !!(d.firewall_
  // rules_exist || !d.is_elevated)`, y `ca_installed` con `ca_status==='skipped'`),
  // asi que comparar el crudo obligaria a reimplementar la derivacion en el test.
  for (const key of ['lan_ip', 'invite_url_ok'] as const) {
    const row = rows.find((r) => r.key === key);
    expect(row, `debe existir la fila ${key}`).toBeTruthy();
    expect(row!.ok, `${key} deberia seguir el payload`).toBe(Boolean(payload[key]));
  }

  // 22.11-04 (D-03): los chips murieron con el banner — no hay navegacion
  // chip->check que ejercitar. El panel de Conexion es la superficie viva.
});

// ---------------------------------------------------------------------------
// Ventana 6 (phase 15, 15-03): estado Solo Modo LAN + dialogo educativo.
// ---------------------------------------------------------------------------

test('solo modo LAN: aviso con su badge y dialogo educativo con las tres pasarelas', async ({ page }) => {
  await unlockGate(page);
  await openConexion(page);

  // El aviso solo aparece cuando no hay tunel activo ni relay sirviendo
  // (D-11/D12, derivado de /api/network). Sin tunel en una instancia nueva,
  // ese es el estado real.
  const net = (await (await page.request.get('/api/network')).json()) as {
    tunnel_active?: boolean;
    relay?: { running?: boolean } | null;
  };
  const lanOnly = !net.tunnel_active && !(net.relay && net.relay.running);
  const notice = page.locator('#lan-mode-notice');
  await expect(notice).toBeVisible({ state: lanOnly ? 'visible' : 'hidden' });
  await expect(page.locator('#lan-mode-notice .lan-mode-badge span')).toHaveText('Solo Modo LAN');

  // El boton de ayuda abre el dialogo educativo.
  await page.click('#btn-lan-mode-help');
  const modal = page.locator('#lan-mode-modal');
  await expect(modal).toBeVisible();
  await expect(page.locator('#lan-mode-modal-title')).toHaveText('Solo Modo LAN');

  // Tres pasarelas. Ojo con el selector: `.modal-gateway-btn strong` tambien
  // pilla el <strong> anidado de "dominio propio" dentro de la primera, asi que
  // hay que bajar a `.gateway-info > strong` para contar exactamente tres.
  const gateways = page.locator('#lan-mode-modal .modal-gateway-btn .gateway-info > strong');
  await expect(gateways).toHaveText(['Cloudflare Tunnel', 'FRP con VPS', 'Relay FRPS (modo servidor)']);
  await expect(page.locator('#btn-gateway-cloudflared')).toBeVisible();
  await expect(page.locator('#btn-gateway-frp')).toBeVisible();
  await expect(page.locator('#btn-gateway-relay')).toBeVisible();

  // El dialogo se cierra con su boton "Cerrar" (sin id) y no deja capa encima.
  await modal.locator('button', { hasText: 'Cerrar' }).last().click();
  await expect(modal).toBeHidden();
});

/**
 * D-14: cada boton de pasarela del dialogo aterriza en SU configurador existente,
 * sin logica de tunel nueva.
 *
 * OJO: los tres botones NO hacen lo mismo, y por eso no se puede assertar un
 * unico patron. Leyendo app.js L6382-6384:
 *   - cloudflared -> `openCloudflareWizard()`: su "configurador" es el modal del
 *     wizard, no la tab Conexion.
 *   - frp, relay  -> `gotoGatewayConfigurator()`: cambia a Conexion, abre el
 *     `<details class="dash-activity-toggle">` y hace scroll al bloque. Para
 *     cloudflared/frp pone ademas `select.value` y llama a
 *     `applyTunnelProviderUI` (cambiar `.value` por programa NO dispara el
 *     onchange nativo); relay solo hace scroll, sin tocar el select.
 */
test('dialogo Solo Modo LAN: cada pasarela aterriza en su configurador (D-14)', async ({ page }) => {
  await unlockGate(page);
  await openConexion(page);

  const modal = page.locator('#lan-mode-modal');
  const provider = page.locator('#tunnel-provider');
  const alto = page.viewportSize()!.height;

  /**
   * "Aterriza" significa que el scroll LLEGO, no solo que el destino existe.
   *
   * Y hay que esperarlo: `gotoGatewayConfigurator` hace
   * `scrollIntoView({ behavior: 'smooth' })` (app.js L6377), que es ASINCRONO. Una
   * asercion suelta nada mas hacer el click mide a mitad de la animacion — que es
   * exactamente como este test fallo la primera vez, con el ancla todavia en y=5573
   * dentro de un viewport de 720. Por eso `expect.poll` y no una lectura.
   */
  const scrollA = async (selector: string) => {
    await expect
      .poll(
        async () => {
          const c = await page.locator(selector).boundingBox();
          return c ? Math.round(c.y) : null;
        },
        { timeout: 15_000, message: `${selector} deberia haber quedado a la vista` },
      )
      .toBeLessThan(alto);
  };

  // --- FRP: cambia a Conexion, marca el proveedor y aterriza en su bloque ---
  await page.click('#btn-lan-mode-help');
  await expect(modal).toBeVisible();
  await page.click('#btn-gateway-frp');
  await expect(modal).toBeHidden();
  await expect(provider).toHaveValue('frp');
  // El bloque de FRP vive dentro del <details>, que gotoGatewayConfigurator abre.
  await expect(page.locator('#tunnel-frp')).toBeVisible();
  await scrollA('#tunnel-frp');

  // --- Cloudflare: su configurador es el wizard, no la tab ---
  // OJO: el boton de cierre del wizard NO tiene texto "Cerrar", es un aspa con
  // `aria-label="Cerrar"` (index.html:894), asi que hay que buscarlo por etiqueta.
  await page.click('#btn-lan-mode-help');
  await expect(modal).toBeVisible();
  await page.click('#btn-gateway-cloudflared');
  await expect(modal).toBeHidden();
  await expect(page.locator('#cf-wizard-modal')).toBeVisible();
  await page.locator('#cf-wizard-modal button[aria-label="Cerrar"]').click();
  await expect(page.locator('#cf-wizard-modal')).toBeHidden();

  // --- Relay: solo scroll. NO debe tocar el select (esta es la parte de D-14
  // que mas se confunde: relay no es un proveedor del select) ---
  // OJO: `#relay-status` es un div VACIO usado como ancla de scroll. Un elemento sin
  // contenido tiene altura cero, asi que `toBeVisible()` NUNCA pasaria contra el: lo
  // que hay que afirmar es que el scroll ha aterrizado ahi.
  const antes = await provider.inputValue();
  await page.click('#btn-lan-mode-help');
  await expect(modal).toBeVisible();
  await page.click('#btn-gateway-relay');
  await expect(modal).toBeHidden();
  await expect(provider).toHaveValue(antes);
  await expect(page.locator('#relay-status')).toBeAttached();
  await scrollA('#relay-status');

  /**
   * Y hay que comprobarlo DESPUES de que caiga un refresco de estado de red, no antes.
   *
   * Aqui estaba el defecto real: `gotoGatewayConfigurator('relay')` guardaba
   * `gatewayNavProvider = 'relay'` (app.js L6361), el refresco de red lo consumia
   * (L3972-3974) y lo escribia en `#tunnel-provider`. 'relay' no es ninguna de las opciones
   * de ese select (`cloudflared`, `frp`, `pangolin`), y asignarle a un `<select>` un valor sin
   * opcion deja `selectedIndex = -1`: el select se queda SIN NINGUNA seleccion.
   *
   * El refresco corre cada 10 s (app.js L6707-6711), el mismo intervalo que el timeout de la
   * asercion, asi que si el tick caia dentro de la ventana la asercion falla y si no, pasa.
   * Medido: 2 de 3 ejecuciones en verde y 1 en rojo, sin que hubiera cambiado nada en el
   * codigo. Mirar el valor antes del tick hacia que la comprobacion no significara nada.
   *
   * 11 s > 10 s del intervalo, para garantizar que ha pasado al menos uno.
   */
  await page.waitForTimeout(11_000);
  await expect(provider).toHaveValue(antes);
});

/**
 * D-13: el dialogo se cierra con los mecanismos modales que SI funcionan hoy, y el
 * foco vuelve al disparador.
 *
 * Las TRES vias de cierre que pedia la UAT eran Cerrar, Escape y clic en el fondo.
 * Aqui solo se comprueban DOS, y la tercera tiene su propio test marcado como
 * `fixme` mas abajo porque se MIDIO rota: `trapFocus` (app.js L653-670) registra
 * el handler de Escape en el propio modal y no es capturante, asi que solo lo ve
 * si el foco esta dentro — y al abrir el foco se queda en `#btn-lan-mode-help`,
 * fuera. Consecuencia: **Escape no cierra este dialogo**. No es un detalle del
 * Solo Modo LAN; los 22 puntos de llamada a `trapFocus` en app.js comparten el
 * mismo camino. Es la ventana 38, en `15-04-gap-PLAN.md`.
 *
 * Este test fija la mitad que funciona, para que arreglar la otra no la rompa.
 */
test('dialogo Solo Modo LAN: Cerrar y clic en el fondo cierran, y el foco vuelve (D-13)', async ({
  page,
}) => {
  await unlockGate(page);
  await openConexion(page);

  const modal = page.locator('#lan-mode-modal');
  const disparador = page.locator('#btn-lan-mode-help');

  // 1) Clic en el fondo. El listener esta en el propio modal y comprueba
  //    `e.target === modal`, asi que hay que pulsar el contenedor, no el contenido.
  await disparador.click();
  await expect(modal).toBeVisible();
  await modal.click({ position: { x: 5, y: 5 } });
  await expect(modal).toBeHidden();
  await expect(disparador).toBeFocused();

  // 2) Boton Cerrar, y el foco vuelve al disparador
  await disparador.click();
  await expect(modal).toBeVisible();
  await modal.locator('button', { hasText: 'Cerrar' }).last().click();
  await expect(modal).toBeHidden();
  await expect(disparador).toBeFocused();
});

/**
 * CANARIO, deliberadamente sin ejecutar: la tercera via de cierre que pedia la
 * UAT de la 15 —Escape— esta rota, y se midio rota antes de escribir esto.
 *
 * Se deja escrito y en `fixme` en vez de outright borrado para que (a) el fallo
 * no se pierda y (b) quien arregle `trapFocus` lo encuentre con un test que ya
 * dice lo que deberia pasar. Al arreglarlo: quitar el `test.fixme`, passar a
 * `test`, y anadir la asercion de foco DENTRO del modal, que es la otra mitad
 * del mismo defecto (no solo hay que cerrar: hay que poder entrar).
 */
test.fixme('dialogo Solo Modo LAN: Escape deberia cerrar el dialogo (D-13)', async ({ page }) => {
  await unlockGate(page);
  await openConexion(page);

  const modal = page.locator('#lan-mode-modal');
  const disparador = page.locator('#btn-lan-mode-help');

  await disparador.click();
  await expect(modal).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(modal).toBeHidden();
  await expect(disparador).toBeFocused();

  // Y la otra mitad del mismo defecto: al abrir, el foco debe ENTRAR.
  await disparador.click();
  await expect(modal).toBeVisible();
  await expect(modal.locator(':focus')).toBeAttached();
});

/**
 * Fuerza un re-render de la tab Conexion.
 *
 * `loadNetwork()` NO tiene poll propio (el comentario de app.js L6305-6308
 * explica que un poll reentrante con `applyTunnelProviderUI` montaria un bucle
 * infinito): solo se invoca al activar la tab o tras una accion de la propia UI.
 * Por eso, tras sembrar el hostname por API no basta con esperar — hay que
 * salir de Conexion y volver a entrar para que `loadTabData('conexion')`
 * vuelva a derivar la visibilidad de los botones.
 */
async function refreshConexion(page: Page) {
  await page.locator('.tab-bar .tab[data-tab="dashboard"]').click();
  await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();
  await openConexion(page);
}

// ---------------------------------------------------------------------------
// Ventanas 3 y 4 (phase 14 / 15): checklist de readiness y toggle de TLS/HTTPS.
// ---------------------------------------------------------------------------

test('TLS: el toggle HTTPS solo ofrece la accion que toca segun el estado', async ({ page }) => {
  await unlockGate(page);
  await openConexion(page);

  // 22.8-GAPS G6: el bloque TLS/HTTPS vive ahora en la seccion Seguridad
  // (#settings-seguridad), fuera del <details> "Configuracion avanzada", asi
  // que sus hijos son visibles sin abrir nada. openAdvanced() ya no hace falta
  // aqui (lo siguen usando los tests de pasarelas y del asistente CF).
  const readiness = (await (await page.request.get('/api/network/readiness')).json()) as {
    tls_active?: boolean;
    lan_ip?: string;
  };

  // El badge refleja el estado real del servidor.
  const badge = page.locator('#tls-badge');
  await expect(badge).toBeVisible();
  expect((await badge.textContent())?.trim()).toContain(readiness.tls_active ? '✅' : '❌');

  // El toggle se ofrece segun el estado: con TLS apagado solo "Activar HTTPS".
  // Asertar el estado concreto (y no "que existe el toggle") es lo que fija el
  // contrato: un toggle que mostrase las dos acciones a la vez seria un bug.
  await expect(page.locator('#tls-toggle-row')).toBeVisible();
  const enable = page.locator('#btn-tls-enable');
  const disable = page.locator('#btn-tls-disable');
  await expect(enable).toBeVisible();
  if (readiness.tls_active) {
    await expect(disable).toBeVisible();
  } else {
    await expect(disable).toBeHidden();
  }

  // LAN: el arranque debe haber detectado la IP local y el aviso Solo Modo LAN
  // tiene que estar presente sin que nadie pulse nada.
  expect(readiness.lan_ip, 'la LAN deberia detectarse sola al arrancar').toBeTruthy();
  await expect(page.locator('#lan-mode-notice')).toBeVisible();
  await expect(page.locator('#lan-mode-notice .lan-mode-badge span')).toHaveText('Solo Modo LAN');
});

// ---------------------------------------------------------------------------
// Ventana 7 (phase 16, 16-04 OQ-12): boton "Liberar hostname".
//
// Esta ventana no era solo una verificacion pendiente: al medirla aparecio un
// defecto real. `style.css` fijaba `.btn { display: inline-flex }`, que como
// regla de autor gana a la hoja del navegador, de modo que el atributo
// `hidden` de app.js no ocultaba nada y "Liberar hostname" se pintaba siempre.
// Se corrigio con una regla global `[hidden] { display: none !important }`.
// Este test es el que fija el contrato para que no vuelva.
// ---------------------------------------------------------------------------

const SEED_HOSTNAME = 'e2e-release.dpdns.org';

/**
 * Siembra un hostname persistido via la misma ruta que usa la UI (16-04).
 *
 * El proveedor importa: sembrar con `frp` haria que `domain_configured`
 * saliera false aunque el hostname este, porque 18-01 fuerza ese check a false
 * cuando el chequeo de puerto FRP es obligatorio y falla (`frp_port_accessible`
 * es false en una instancia sin FRP). Con `cloudflared` el chip informational
 * si se apaga al sembrar, que es justo lo que verifica este test.
 */
async function seedHostname(page: Page, hostname: string) {
  const res = await page.request.post('/api/network?action=update_config', {
    data: { provider: 'cloudflared', hostname },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

test('OQ-12: Liberar hostname se oculta sin hostname y aparece con uno, y al liberarlo desaparece el chip', async ({
  page,
}) => {
  await unlockGate(page);

  // --- Sin hostname persistido, el boton NO se pinta -------------------------
  // Precondicion propia: la DB es compartida entre runs (workers:1, un solo
  // servidor) y una corrida previa que falle antes de su limpieza deja el
  // hostname sembrado. `clear_hostname` es idempotente, asi que limpiar
  // primero hace el test reproducible en vez de depender del orden.
  await page.request.post('/api/network?action=clear_hostname');
  const net0 = (await (await page.request.get('/api/network')).json()) as Record<string, string>;
  expect(net0.tunnel_hostname ?? '').toBe('');

  await openConexion(page);
  await expect(page.locator('#btn-release-hostname')).toBeHidden();
  await expect(page.locator('#lan-btn-release-hostname')).toBeHidden();

  // --- Con hostname persistido, ambos botones se ven ------------------------
  await seedHostname(page, SEED_HOSTNAME);
  // `loadNetwork()` vuelve a derivar la visibilidad tras el POST, asi que hay
  // que releer la red (lo hace el poll de 5s de loadNetwork) antes de mirar.
  await expect
    .poll(async () => {
      const n = (await (await page.request.get('/api/network')).json()) as Record<string, string>;
      return n.tunnel_hostname;
    }, { timeout: 15_000 })
    .toBe(SEED_HOSTNAME);

  // El boton principal vive en la tab Conexion. Hay que forzar el re-render
  // porque el siembra fue por API y loadNetwork() no se autopoll.
  await refreshConexion(page);
  await expect(page.locator('#btn-release-hostname')).toBeVisible();

  // Y tambien dentro del dialogo de Solo Modo LAN, que OQ-12 declara como
  // segundo contexto ("in both contexts").
  await page.click('#btn-lan-mode-help');
  await expect(page.locator('#lan-mode-modal')).toBeVisible();
  await expect(page.locator('#lan-btn-release-hostname')).toBeVisible();
  await page.locator('#lan-mode-modal button', { hasText: 'Cerrar' }).last().click();
  await expect(page.locator('#lan-mode-modal')).toBeHidden();

  // 22.11-04 (D-03): el chip domain_configured murio con el banner; al
  // sembrar el hostname se afirma que el banner sigue sin existir.
  await page.locator('.tab-bar .tab[data-tab="dashboard"]').click();
  await page.waitForTimeout(1200);
  await expect(page.locator('#readiness-banner')).toHaveCount(0);

  // --- Liberar: toast + botones que vuelven a ocultarse --------------------
  await openConexion(page);
  await page.click('#btn-release-hostname');

  const toast = page.locator('#toast-container .toast', { hasText: 'Hostname liberado' });
  await expect(toast).toBeVisible({ timeout: 10_000 });
  await expect(toast).toHaveClass(/toast-success/);

  // El release limpia el hostname y los botones se vuelven a esconder solos
  // (no los quita el test: los pone el post-release loadNetwork).
  await expect(page.locator('#btn-release-hostname')).toBeHidden({ timeout: 15_000 });

  // Limpieza: si el test muere a medias, no dejamos un hostname colgado
  // apuntando al resto de la suite (workers:1 y una sola DB compartida).
  await page.request.post('/api/network?action=clear_hostname');
});

// ---------------------------------------------------------------------------
// Ventana 12 (phase 22, 22-22-gap): capturas comparativas a 1920 y 375.
// ---------------------------------------------------------------------------

test('capturas comparativas del dashboard a 1920px y 375px', async ({ page }, testInfo) => {
  await unlockGate(page);

  // Se escriben a disco y no solo como adjunto del reporte: con los reporters
  // `list`/`line` los adjuntos de testInfo no se persisten, asi que la ventana
  // 12 se cerraria sin dejar ni un PNG que mirar. `screenshots/` es la evidencia
  // visual que la ventana pedia (22-22-gap la abrio por no haber harness).
  const shotDir = path.join(__dirname, 'screenshots');
  fs.mkdirSync(shotDir, { recursive: true });

  for (const [label, width, height] of [
    ['desktop-1920', 1920, 1080],
    ['mobile-375', 375, 667],
  ] as const) {
    await page.setViewportSize({ width, height });
    // Recargar evita que el layout se quede a medias al cambiar de viewport.
    await page.reload();
    await page.locator('#dash-projects').waitFor({ state: 'visible', timeout: 15_000 });
    // El topbar debe seguir montado en ambos anchos (en movil pasa a fila
    // completa con scroll horizontal, no desaparece).
    await expect(page.locator('.topbar')).toBeVisible();
    await expect(page.locator('.tab-bar')).toBeVisible();
    // Evidencia objetiva de que el PNG no sale en blanco: una pagina vacia
    // comprime a unos pocos KB y ademas no tendria este texto. El saludo del
    // Dashboard (#dash-greeting) se pinta siempre con la lista de proyectos.
    await expect(page.locator('#dash-greeting')).toBeVisible();
    // 22.11-04 (D-03): el banner ya no existe en ningun ancho.
    await expect(page.locator('#readiness-banner')).toHaveCount(0);
    const textLen = (await page.locator('body').innerText()).trim().length;
    expect(textLen, `el dashboard deberia tener texto renderizado en ${label}`).toBeGreaterThan(200);
    await page.waitForTimeout(600);

    const shot = await page.screenshot({ fullPage: true });
    const file = path.join(shotDir, `dashboard-${label}.png`);
    fs.writeFileSync(file, shot);
    // El adjunto sigue aiding al reporte HTML aunque el reporter no lo escriba.
    await testInfo.attach(`${label} del dashboard`, { body: shot, contentType: 'image/png' });
    expect(fs.statSync(file).size, `${file} deberia tener contenido`).toBeGreaterThan(0);
  }
});