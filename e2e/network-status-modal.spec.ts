import { test, expect } from '@playwright/test';
import { unlockGate } from './helpers';

/**
 * 25.1 (D-10): hacer clic en el dial de estado de red (act_5 ->
 * showNetworkStatusModal) lanzaba `ReferenceError: trRouteLabel is not
 * defined` porque el commit 8ddc8c7 renombro las llamadas en
 * network-polling.js sin definir ni importar los alias. Este test cubre el
 * camino completo: click real -> modal abierto con la etiqueta pintada por el
 * traductor canonico de status.js, sin pageerror.
 */
test('el dial de estado de red abre #network-status-modal sin pageerror', async ({ page }) => {
  const pageErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));

  await page.setViewportSize({ width: 375, height: 812 });
  await unlockGate(page);

  // Esperar a que el estado unificado este pintado: la clase de modo solo la
  // pinta updateNetworkStatusIndicator, que guarda el snapshot que lee el modal.
  await expect
    .poll(
      () =>
        page.locator('#net-status-indicator').evaluate((el) =>
          ['lan', 'tailcat', 'relay', 'error'].some((c) => el.classList.contains(c)),
        ),
      { timeout: 15_000 },
    )
    .toBe(true);

  await page.locator('#net-status-indicator').click();

  const modal = page.locator('#network-status-modal');
  await expect(modal, 'el modal de estado de red debe abrirse').toHaveClass(/active/);

  const modeText = (await page.locator('#net-modal-mode').innerText()).trim();
  expect(modeText, '#net-modal-mode debe llevar la etiqueta del backend, no vacia').not.toBe('');

  expect(pageErrors, `pageerrors: ${pageErrors.join(' | ')}`).toEqual([]);
});
