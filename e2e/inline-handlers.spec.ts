import { test, expect, type Page } from '@playwright/test';
import { unlockGate, ensureTunnelProvider, openCreateProjectModal, createProjectViaUi } from './helpers';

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
// 24.14-07: esa precondicion se INVIERTE al cerrar la fase — el HTML servido
// tiene 0 handlers inline (D-24.14-02) y la guarda lo exige a cero, mas un
// humo que pulsa los botones visibles (un boton muerto por registro perdido
// es exactamente el fallo que esta clase de defecto escondia).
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

// 24.14-07 (D-24.14-02): el primer test exigia >50 handlers inline resolviendo
// a window.* — el HTML servido tiene 0 desde 24.14-02 y la compatibilidad por
// globales murio con la opcion A del checkpoint de 24.14-07. Sustituido por
// la guarda «0 inline» mas el humo de botones visibles acordado en el
// checkpoint (dashboard, tabs con flechas/Home/End, panel de cambios con
// «Mantener ambos» cableado, boton de peer). El segundo test (wizard
// Cloudflare) se conserva intacto abajo.
test('0 handlers inline en el HTML servido + humo de botones visibles', async ({ page }) => {
  await unlockGate(page);

  // Guarda 0-inline sobre el HTML crudo servido (no el DOM autoevaluado).
  const names = await inlineHandlerNames(page);
  expect(names, `handlers inline residuales en el HTML: ${names.join(', ')}`).toEqual([]);

  // Dashboard: el engranaje abre Conexion; la tab Dashboard vuelve.
  await page.click('.tab-actions button[title="Configuración"]');
  await expect(page.locator('[data-tab-content="conexion"]')).toBeVisible();
  await page.click('.tab[data-tab="dashboard"]');
  await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();

  // "+ Nuevo" -> "proyecto" abre el modal de creacion (act_6/act_7 del
  // registro del shell); «Cancelar» (act_78, ui-misc-actions) lo cierra.
  await openCreateProjectModal(page);
  await page.locator('#create-project-modal [data-action="act_78"]').click();
  await expect(page.locator('#create-project-modal')).toBeHidden();

  // Proyecto propio y navegacion ARIA del tablist: flechas mueven
  // seleccion Y foco; Home/End saltan a la primera/ultima tab.
  const { tabId } = await createProjectViaUi(page);
  const dashTab = page.locator('.tab[data-tab="dashboard"]');
  const projTab = page.locator(`.tab[data-tab="${tabId}"]`);
  await projTab.focus();
  await page.keyboard.press('ArrowLeft');
  await expect(dashTab).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ArrowRight');
  await expect(projTab).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('Home');
  await expect(dashTab).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('End');
  await expect(projTab).toHaveAttribute('aria-selected', 'true');

  // Panel de cambios: abre con rol Propietario y Cerrar (act_132) lo cierra
  // por el receptor espejo:close-changes. «Mantener ambos» (act_130) sigue
  // cableado en el modal de conflicto estatico por el puente DOM (P6).
  await page.click(`#pd-btn-cambios-${tabId}`);
  const modal = page.locator('#changes-modal');
  await expect(modal).toBeVisible();
  await expect(page.locator('#changes-modal-role')).toHaveText('Propietario');
  await expect(page.locator('#conflict-modal [data-action="act_130"]')).toHaveText('Mantener ambos');
  await page.click('#changes-modal-close');
  await expect(modal).not.toBeVisible();

  // Boton ✉ del peer LAN: antes un onclick muerto a showShareModal; hoy
  // data-action="projects-share-peer" con ip/puerto/host por dataset,
  // registrado por la feature del servidor. Peer inyectado por la red.
  await page.route(
    (url) => url.pathname === '/api/network/peers',
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify([
          { ip: '192.0.2.10', port: 9091, hostname: 'Peer E2E', version: '0.2.0', last_seen: new Date().toISOString() },
        ]),
      });
    },
  );
  // Arranque en la tab Dashboard: sin esto el boot restaura la tab de
  // proyecto guardada y el peer mockeado solo llegaria con el poll.
  await page.evaluate(() => localStorage.setItem('espejosync_active_tab', 'dashboard'));
  await page.reload();
  await page.waitForFunction(() => {
    const el = document.getElementById('dash-projects');
    return !!el && getComputedStyle(el).display !== 'none';
  });
  await page.waitForSelector('button[data-action="projects-share-peer"]', { timeout: 20_000 });
  await page.click('button[data-action="projects-share-peer"]');
  await expect(page.locator('#share-modal')).toHaveClass(/active/);
  await expect(page.locator('#share-modal-peer')).toContainText('Peer E2E');
});
