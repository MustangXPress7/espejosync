import { test, expect, type Page } from '@playwright/test';
import { unlockGate, openConexion, openAdvanced } from './helpers';

// Cierra las ventanas 13, 14, 16, 20 y 21 del registro WINDOWS.md (phase 18), que
// estaban abiertas como "verificacion manual en navegador" y que si comprueba el
// harness actual.
//
// Regla de este fichero: cada asercion se escribe contra el DOM o el payload
// MEDIDOS, no contra lo que el UAT suponia. Dos de las cinco expectativas
// originales estaban desfasadas respecto a la implementacion y asi se documenta
// en el test correspondiente:
//
//   - ventana 20 (18-UAT test 9): el UAT pedia el literal "%TEMP%\espejosync-
//     cloudflared.exe" y un boton "Asistente de credenciales". Lo que hay es el
//     modal `#cf-wizard-modal` titulado "Asistente de credenciales Cloudflare",
//     que escribe la ruta real resuelta por el backend en `#cf-wizard-bin-path`
//     y ofrece `#cf-wizard-btn-login`. El truth que se verifica es el de fondo:
//     el copy dice que no hay que descargar ni instalar nada.
//   - ventana 21 (18-UAT test 10): el UAT pedia comprobar el copy "tras
//     reiniciar el exe". El copy vive en index.html, asi que arrivesca al DOM sin
//     reiniciar nada; se asserta el texto directamente.

/** Titulo del modal del wizard de Cloudflare (index.html L898). */
const WIZARD_TITLE = 'Asistente de credenciales Cloudflare';

// La DB es compartida entre specs y entre runs, asi que el proveedor que deje un
// test debe volver al que espera el resto del suite. El unico test que cambia de
// proveedor a proposito es el del FRP save gate; sin este reset, el siguiente
// `npx playwright test` arrancaria lan/nav/readiness con provider=frp.
test.afterEach(async ({ page }) => {
  const res = await page.request.post('/api/network?action=update_config', {
    data: { provider: 'cloudflared' },
  });
  expect(res.ok(), `reset del proveedor: ${res.status()}`).toBe(true);
});

/** Vuelve al Dashboard, que es quien pinta el banner de readiness. */
async function openDashboard(page: Page) {
  await page.locator('.tab-bar .tab[data-tab="dashboard"]').click();
  await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();
}

/**
 * Fija el proveedor de tunel persistido y vuelve a derivar el DOM.
 *
 * El harness comparte UNA sola DB entre todos los ficheros y todos los runs, asi
 * que el proveedor que deje un test lo encuentra el siguiente. `#btn-cf-assist`
 * vive dentro de `#tunnel-cloudflared` (index.html L394), una seccion que
 * `applyTunnelProviderUI` muestra solo cuando el proveedor es cloudflared: sin
 * esta llamada el boton existe en el DOM pero no se ve, y el click se queda
 * esperando 60s a un elemento invisible.
 *
 * `update_config` solo guarda lo que viene en el cuerpo (el hostname solo si no
 * viene vacio), asi que mandar unicamente el provider no pisa el resto.
 */
async function setTunnelProvider(page: Page, provider: 'cloudflared' | 'frp') {
  const res = await page.request.post('/api/network?action=update_config', { data: { provider } });
  expect(res.ok(), `update_config(${provider}) deberia persistir: ${res.status()}`).toBe(true);
  // loadNetwork() solo corre al activar la tab o tras una accion de la propia UI,
  // asi que hay que salir de Conexion y volver a entrar para que se repinte la
  // seccion del proveedor.
  await openDashboard(page);
  await openConexion(page);
}

/**
 * Abre el wizard de Cloudflare por su disparador real.
 *
 * `#btn-cf-assist` esta dentro del details plegado, de ahi el openAdvanced(), y
 * dentro de la seccion `#tunnel-cloudflared`, de ahi fijar el proveedor antes.
 */
async function openCfWizard(page: Page) {
  await setTunnelProvider(page, 'cloudflared');
  await openConexion(page);
  await openAdvanced(page);
  await page.click('#btn-cf-assist');
  const modal = page.locator('#cf-wizard-modal');
  await expect(modal).toHaveClass(/active/);
  await expect(page.locator('#cf-wizard-title')).toHaveText(WIZARD_TITLE);
  return modal;
}

// ---------------------------------------------------------------------------
// Ventana 14 (phase 18 / 18-UAT test 2, D-18-16) tras 22.11-04 (D-03): el
// banner murio con sus chips. Lo que queda del truth es que el PANEL de
// Conexion sigue marcando sus filas desde el mismo payload (aqui
// invite_url_ok=false -> missing), sin depender del banner.
// ---------------------------------------------------------------------------

/**
 * Payload de readiness completo con TODOS los campos que lee
 * computeReadinessSummary / renderReadinessBanner. Se rellena entero a proposito:
 * un payload parcial haria que el test pasara por accident (p.ej. con
 * `is_elevated` ausente, la clausula OR de firewall_rules_exist deja pasar el
 * check) sin que el banner entre en el estado que queremos medir.
 */
function readinessPayload(over: Record<string, unknown>) {
  return {
    ready: false,
    tls_active: false,
    ca_installed: false,
    ca_status: 'pending',
    is_elevated: true,
    firewall_rules_exist: true,
    invite_url_ok: false,
    lan_ip: '192.168.1.50',
    tunnel_provider: 'frp',
    tunnel_hostname: 'sync.miempresa.com',
    tunnel_hostname_expiring: false,
    tunnel_hostname_expired: false,
    tunnel_active: false,
    tunnel_url: '',
    cf_credentials_valid: false,
    frp_port_accessible: false,
    frp_port_checked_at: '2026-10-04T10:00:00Z',
    // El override por defecto; cada escenario lo cambia.
    require_frp_port_check: false,
    ...over,
  };
}

test('wizard: D-18-16 — sin banner, el panel de Conexión sigue marcando los checks del payload', async ({ page }) => {
  await unlockGate(page);

  // `payload` trae invite_url_ok=false para que el panel tenga un missing
  // determinista que afirmar.
  const payload = readinessPayload({ require_frp_port_check: false });

  await page.route('**/api/network/readiness*', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(payload),
    });
  });

  // 22.11-04 (D-03): ni contenedor de banner ni chips, aunque el payload
  // traiga checks bloqueantes.
  await openDashboard(page);
  await expect(page.locator('#readiness-banner')).toHaveCount(0);
  await expect(page.locator('#readiness-banner-chips .chip')).toHaveCount(0);

  // El panel de Conexión sigue siendo la superficie viva: loadReadiness()
  // marca sus filas desde el mismo payload (invite_url_ok=false -> missing).
  await openConexion(page);
  await expect
    .poll(
      async () => page.locator('#readiness-checks li.ok, #readiness-checks li.missing').count(),
      { timeout: 15_000, message: 'loadReadiness() deberia marcar las filas' },
    )
    .toBeGreaterThan(0);
  await expect(page.locator('#readiness-checks li[data-check="invite_url_ok"]')).toHaveClass(/missing/);
});

// ---------------------------------------------------------------------------
// Ventana 13 (phase 18 / 18-UAT test 1): FRP save gate con el puerto 7000 caido.
// ---------------------------------------------------------------------------

test('wizard: FRP save gate — con el puerto 7000 inalcanzable no se puede aplicar el hostname', async ({ page }) => {
  await unlockGate(page);

  // El probe del backend va contra el `frp_server_addr` PERSISTIDO, no contra el
  // campo de hostname, asi que hay que dejar persistido un control port que no
  // conteste. `127.0.0.1:1` da connection refused al instante y no depende de la
  // red ni de otro proceso.
  const cfg = await page.request.post('/api/network?action=update_config', {
    data: {
      provider: 'frp',
      frp_server_addr: '127.0.0.1:1',
      frp_token: 'e2e-token-inalcanzable',
      require_frp_port_check: true,
    },
  });
  expect(cfg.ok(), `update_config deberia persistir la config: ${cfg.status()}`).toBe(true);

  // El rechazo a connection refused es instantaneo, asi que sin retrasar la
  // respuesta el estado de carga ("Comprobando puerto 7000...") no llega a
  // pintarse y la asercion seria una carrera. El delay solo afecta al test: el
  // request sigue yendo al backend real.
  await page.route('**/api/network/validate_hostname*', async (route) => {
    await new Promise((r) => setTimeout(r, 1200));
    await route.continue();
  });

  await openConexion(page);

  // `#btn-byo-domain` (index.html L264) esta fuera del details: despliega el
  // formulario de dominio propio.
  await page.click('#btn-byo-domain');
  await expect(page.locator('#byo-domain-input')).toBeVisible();

  await page.selectOption('#byo-tunnel-provider', 'frp');
  // Hostname sintacticamente valido (pasa el regex de app.js L4512) pero cuyo
  // dominio no resuelve: el rechazo tiene que venir del puerto, no del formato.
  await page.fill('#byo-hostname', 'inalcanzable.e2e.invalid');

  const validate = page.locator('#btn-validate-dns');
  await validate.click();

  // D-18-01: la etiqueta de carga nombra el puerto que se esta comprobando.
  await expect(validate).toHaveText('Comprobando puerto 7000...');

  // El panel rojo del rechazo, con el detalle accionable del backend.
  const result = page.locator('#byo-validation-result');
  await expect(result).toBeVisible();
  await expect(result).toContainText('puerto 7000 no accesible');
  await expect(result).toContainText('inalcanzable.e2e.invalid');

  // El gate: sin guardar el hostname validado no se ofrece aplicar.
  await expect(page.locator('#btn-apply-hostname')).toBeHidden();
});

// ---------------------------------------------------------------------------
// Ventana 16 (phase 18 / 18-UAT test 4, WR-05): el wizard cierra solo en exito.
// ---------------------------------------------------------------------------

/**
 * credentials.json que pasa el validador del wizard (app.js L6113-6144).
 *
 * `tunnel_secret` tiene que decodificar a 32 bytes o mas: el validador hace
 * `atob()` y rechaza con "debe ser base64 de al menos 32 bytes" lo que sea mas
 * corto, en cuyo caso `#cf-wizard-save` se queda disabled y el test falla antes
 * de llegar al contrato de WR-05.
 */
function validCredentialsJson() {
  return JSON.stringify({
    AccountTag: '0123456789abcdef0123456789abcdef',
    TunnelID: '00000000-0000-4000-8000-000000000000',
    TunnelSecret: Buffer.from('x'.repeat(40), 'utf8').toString('base64'),
  });
}

test('wizard: WR-05 — un guardado fallido deja el modal abierto con el pegado intacto, y un guardado correcto lo cierra', async ({ page }) => {
  await unlockGate(page);

  // El outcome de red se intercepta para poder fijar los DOS lados del truth sin
  // depender de credenciales de Cloudflare reales. Lo que se verifica aqui es el
  // contrato de `cfWizardSave` (app.js L6225-6226: `if (saved) close...`), no el
  // backend de tunnel nombrado, que es la ventana 15 (renunciada).
  let failNext = true;
  await page.route(
    (url) => url.pathname === '/api/network',
    async (route) => {
      if (new URL(route.request().url()).searchParams.get('action') !== 'named_tunnel') {
        return route.continue();
      }
      if (failNext) {
        return route.fulfill({
          status: 500,
          contentType: 'application/json',
          body: JSON.stringify({ error: 'credenciales de tunnel inválidas (e2e)' }),
        });
      }
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true }),
      });
    },
  );

  const modal = await openCfWizard(page);
  const paste = page.locator('#cf-wizard-paste');
  const save = page.locator('#cf-wizard-save');
  const secret = validCredentialsJson();

  // Paso 3: hostname publico. Sin el, cfWizardSave aborta antes de guardar.
  await page.locator('#cf-wizard-next').click();
  await page.locator('#cf-wizard-next').click();
  await expect(page.locator('#cf-wizard-step-3')).toBeVisible();
  await page.fill('#cf-wizard-hostname', 'sync.miempresa.com');

  // Paso 4: el pegado habilita Guardar.
  await page.locator('#cf-wizard-next').click();
  await expect(page.locator('#cf-wizard-step-4')).toBeVisible();
  await paste.fill(secret);
  // El preview enmascarado confirma que el pegado se parseo (T-18-06: el
  // TunnelSecret nunca se pinta en claro). Sin esta comprobacion, un JSON
  // invalido se manifestaria como un Guardar que nunca se habilita.
  await expect(page.locator('#cf-wizard-preview')).toContainText('TunnelID: 00000000-0000-4000-8000-000000000000');
  await expect(page.locator('#cf-wizard-preview')).not.toContainText(secret);
  await expect(save).toBeEnabled();

  // --- Guardado fallido: el modal se queda abierto y el pegado intacto ------
  failNext = true;
  await save.click();
  await expect(modal).toHaveClass(/active/);
  await expect(paste).toHaveValue(secret);

  // --- Guardado correcto: el modal se cierra y el secreto se limpia --------
  failNext = false;
  await save.click();
  await expect(modal).not.toHaveClass(/active/);
  // T-18-06: ningun secreto sobrevive al cierre.
  await expect(paste).toHaveValue('');
});

// ---------------------------------------------------------------------------
// Ventanas 20 y 21 (phase 18 / 18-UAT tests 9 y 10): el copy del wizard.
// ---------------------------------------------------------------------------

test('wizard: el copy ofrece el binario integrado y el login desde la app, sin pedir descargar cloudflared', async ({ page }) => {
  await unlockGate(page);
  await openCfWizard(page);

  // Paso 1: el truth de fondo de la ventana 20 es que NO hay que descargar ni
  // instalar nada a mano.
  const step1 = page.locator('#cf-wizard-step-1');
  await expect(step1).toContainText('No necesitas descargar ni instalar nada');

  // Y que la autorizacion se hace desde la app.
  await expect(page.locator('#cf-wizard-btn-login')).toBeVisible();

  // `#cf-wizard-bin-path` lo rellena refreshCloudflaredBinPath() (app.js L5868)
  // con la ruta REAL que devuelve /api/network/cloudflared_bin, extraida si
  // hace falta. Cruzamos las dos caras en vez de hardcodear la ruta: si el
  // endpoint cae, el wizard ofrece la via manual, y ese tambien es un estado
  // legitimo (pero no debe mentir diciendo que esta listo).
  const bin = (await (await page.request.get('/api/network/cloudflared_bin')).json()) as { path?: string };
  const binPath = page.locator('#cf-wizard-bin-path');
  await expect(binPath).not.toBeEmpty();
  if (bin.path) {
    await expect(binPath).toHaveText(`Binario integrado listo en: ${bin.path}`);
  } else {
    await expect(binPath).toContainText('No se pudo resolver el binario integrado');
  }
  // En ninguno de los dos caminos se le pide al usuario que descargue el binario
  // como primer paso (la via manual solo aparece como alternativa, no como
  // instruccion principal).
  await expect(step1).not.toContainText('descarga en https://');
});

test('wizard: el copy de DNS deja claro que un subdominio gratis no sirve para un tunnel nombrado', async ({ page }) => {
  await unlockGate(page);
  await openCfWizard(page);

  // El explicador de DNS esta dentro de un `<details>` propio: hay que abrirlo
  // para poder leerlo, pero el texto esta en el DOM de todas formas.
  const explainer = page.locator('#cf-wizard-step-1 details.dns-explainer');
  await expect(explainer).toHaveCount(1);
  await explainer.locator('summary').click();

  // Truth de la ventana 21: la app ya NO promete un subdominio gratis como via
  // de tunnel nombrado, y explica por que (no se pueden cambiar los NS).
  await expect(explainer).toContainText('no sirve');
  await expect(explainer).toContainText('nameservers');

  // Y en ninguna parte del wizard se ofrece "registrar un subdominio gratis".
  const step1 = page.locator('#cf-wizard-step-1');
  await expect(step1).not.toContainText('Registrar subdominio gratis');
  await expect(step1).not.toContainText('subdominio gratis de DigitalPlat');
});
