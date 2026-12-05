import { test, expect, type Page } from '@playwright/test';
import { unlockGate, ensureTunnelProvider } from './helpers';

// Cierra la clase de defecto completa, no solo sus 8 instancias.
//
// index.html engancha mas de 60 manejadores con atributos inline
// (`onclick="saveNamedTunnel()"`, `oninput="handleCfWizardPaste()"`, ...). Con
// scripts `type="module"` las funciones de ambito de modulo NO quedan en `window`,
// asi que un handler inline solo funciona si ademas existe un `window.<fn> = <fn>`
// explicito. Cuando falta ese export, el atributo inline no es un no-op silencioso:
// al hacer clic el navegador lanza `ReferenceError: <fn> is not defined` y el
// boton no hace absolutamente nada.
//
// Ese fallo es invisible para un test que solo mira el resultado final ("el wizard
// no guardo") porque no distingue "el backend respondio mal" de "el boton esta
// muerto". Por eso se comprueba la precondicion directamente: todo handler inline
// del HTML tiene que resolverse a una funcion real en `window`.
//
// Al escribir este test se encontraron 9 rotas reales: 7 declaradas en app.js
// (filesBulkEditKindChanged, handleCfWizardFile, handleCfWizardPaste,
// onCfKindChange, onTunnelProviderChange, saveTransportMode, showProviderGuidance)
// mas onKeepBoth y onOverwrite, que viven en features/sync/conflict-modal.js.
// Su modulo se carga como entry point propio, pero el exports.js que declaraba
// sus window.* no lo carga ningun script tag de index.html.

/**
 * Nombres de funcion referenciados por atributos inline en el HTML servido.
 *
 * Se lee el HTML crudo por request en vez del DOM ya evaluado: los atributos
 * inline siguen en el DOM, pero asking for the source keeps the regex honest
 * about what the browser will try to resolve.
 */
async function inlineHandlerNames(page: Page): Promise<string[]> {
  const html = await (await page.request.get('/')).text();
  const names = new Set<string>();
  const re = /\bon(?:click|change|input|submit|keyup|keydown|focus|blur)\s*=\s*"([A-Za-z_$][A-Za-z0-9_$]*)\s*\(/g;
  for (const m of html.matchAll(re)) names.add(m[1]);
  return [...names].sort();
}

test('inline handlers: todos los onclick/oninput del HTML resuelven a una funcion en window', async ({ page }) => {
  await unlockGate(page);

  const names = await inlineHandlerNames(page);
  // Guardarrail: si el selector del HTML se rompe, el test pasaria en verde
  // comprobando cero nombres. Falla si el HTML deja de tener handlers inline.
  expect(names.length).toBeGreaterThan(50);

  // Se resuelve todo en una sola pasada dentro de la pagina: un evaluate por
  // nombre serian 60 viajes de ida y vuelta por el protocolo de Playwright.
  const missing = await page.evaluate((fnNames) => {
    const unresolved = fnNames.filter((n) => typeof (window as unknown as Record<string, unknown>)[n] !== 'function');
    return unresolved;
  }, names);

  expect(missing, `handlers inline sin export en window (clic = ReferenceError): ${missing.join(', ')}`).toEqual([]);
});

test('inline handlers: el pegado de credentials del wizard de Cloudflare responde de verdad', async ({ page }) => {
  await unlockGate(page);

  // El caso concreto que destapo el cluster, deserve su propio test porque
  // comprueba el efecto y no solo la precondicion: antes del fix, pegar un
  // credentials.json valido no renderizaba preview ni habilitaba Guardar, y el
  // flujo de solo-pegado (WR-05) era inalcanzable en el binario que se reparte.
  await page.route(
    (url) => url.pathname === '/api/network',
    async (route) => {
      if (new URL(route.request().url()).searchParams.get('action') !== 'named_tunnel') {
        return route.continue();
      }
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true }),
      });
    },
  );

  await page.click('.tab-actions button[title="Configuración"]');
  await expect(page.locator('[data-tab-content="conexion"]')).toBeVisible();

  // El boton del asistente vive DENTRO del bloque `#tunnel-cloudflared`, y
  // `applyTunnelProviderUI` esconde los tres bloques y solo muestra el del proveedor
  // elegido. O sea: `#btn-cf-assist` solo es clicable si el proveedor ES cloudflared, y
  // eso es estado del SERVIDOR, no de la pagina.
  //
  // Este test asumia cloudflared sin llegar a comprobarlo, y el harness comparte una sola
  // DB entre specs y entre ejecuciones (playwright.config.ts:16-19). MEDIDO: una corrida
  // de la suite completa fallo aqui con un timeout de 60 s diciendo "element is not
  // visible" para este boton, mientras el mismo test en aislamiento pasaba en 2.1 s. El
  // mensaje no mencionaba el proveedor, que era justo la causa — y por eso el fallo era
  // ilegible. Ver `ensureTunnelProvider` en helpers.ts.
  await ensureTunnelProvider(page, 'cloudflared');

  const details = page.locator('details.dash-activity-toggle');
  if (!(await details.evaluate((d) => (d as HTMLDetailsElement).open))) {
    await details.locator('summary').click();
  }
  await page.click('#btn-cf-assist');
  await expect(page.locator('#cf-wizard-modal')).toHaveClass(/active/);

  // Al paso 4 sin tocar nada mas, el preview esta vacio.
  await page.locator('#cf-wizard-next').click();
  await page.locator('#cf-wizard-next').click();
  await page.locator('#cf-wizard-next').click();
  await expect(page.locator('#cf-wizard-step-4')).toBeVisible();
  await expect(page.locator('#cf-wizard-save')).toBeDisabled();

  // Pegar un credentials.json valido debe renderizar el preview enmascarado...
  await page.locator('#cf-wizard-paste').fill(
    JSON.stringify({
      AccountTag: '0123456789abcdef0123456789abcdef',
      TunnelID: '00000000-0000-4000-8000-000000000000',
      TunnelSecret: Buffer.from('x'.repeat(40), 'utf8').toString('base64'),
    }),
  );
  await expect(page.locator('#cf-wizard-preview')).toContainText('TunnelID: 00000000-0000-4000-8000-000000000000');
  // ...y habilitar Guardar.
  await expect(page.locator('#cf-wizard-save')).toBeEnabled();
});
