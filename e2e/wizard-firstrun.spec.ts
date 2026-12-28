import { test, expect, type Page } from '@playwright/test';
import { unlockGate } from './helpers';

const WIZARD_MARKER = 'espejosync_wizard_seen_v1';

async function setupGateAndLandOnApp(page: Page): Promise<void> {
  await page.request.post('/api/gate/setup', {
    data: { password: 'test1234', display_name: 'E2E Operador', enable_https: true },
  });
  // Simulate the gate page's post-setup redirect path: marker is set by gate.html
  // before redirect. We set it here to model the same-session post-setup handoff.
  await page.addInitScript((marker) => {
    try { sessionStorage.setItem(marker, '1'); } catch { /* ignore */ }
  }, WIZARD_MARKER);
  await page.goto('/');
  await unlockGate(page);
}

test.describe('wizard first-run (D-25.5-17/18)', () => {
  test('post-setup marker shows wizard step 1; owner branch opens existing create-project modal; collaborator opens join modal', async ({ page }) => {
    await setupGateAndLandOnApp(page);

    const wizard = page.locator('#first-run-wizard');
    await expect(wizard).toBeVisible();
    await expect(page.locator('#first-run-wizard-step-1')).toBeVisible();

    // Owner branch
    await page.locator('#wizard-role-owner').click();
    await expect(page.locator('#first-run-wizard-step-2-owner')).toBeVisible();
    await page.locator('#wizard-owner-create-project').click();
    await expect(page.locator('#create-project-modal')).toBeVisible();

    // Re-open wizard flow for collaborator branch via marker
    await page.evaluate((marker) => sessionStorage.setItem(marker, '1'), WIZARD_MARKER);
    await page.reload();
    await expect(page.locator('#dash-projects')).toBeVisible();
    await expect(wizard).toBeVisible();
    await page.locator('#wizard-role-collaborator').click();
    await expect(page.locator('#first-run-wizard-step-2-collaborator')).toBeVisible();
    await page.locator('#wizard-collaborator-join').click();
    await expect(page.locator('#join-project-modal')).toBeVisible();
  });

  test('server_mode=1 shows server-node message and no project creation path', async ({ page }) => {
    await page.addInitScript((marker) => {
      try { sessionStorage.setItem(marker, '1'); } catch { /* ignore */ }
    }, WIZARD_MARKER);
    await unlockGate(page);
    await page.evaluate(() => { document.body.dataset.serverMode = 'true'; });
    // Open wizard explicitly through its boot hook by reloading with marker.
    await page.evaluate((marker) => sessionStorage.setItem(marker, '1'), WIZARD_MARKER);
    await page.reload();
    await expect(page.locator('#dash-projects')).toBeVisible();

    const wizard = page.locator('#first-run-wizard');
    await expect(wizard).toBeVisible();
    await expect(page.locator('#wizard-server-mode-message')).toBeVisible();
    await expect(page.locator('#wizard-role-owner')).toHaveCount(0);
    await expect(page.locator('#wizard-owner-create-project')).toHaveCount(0);
  });

  test('step 3 shows readiness fields and copy-link action', async ({ page }) => {
    await setupGateAndLandOnApp(page);
    const wizard = page.locator('#first-run-wizard');
    await expect(wizard).toBeVisible();

    await page.locator('#wizard-role-owner').click();
    await page.locator('#wizard-owner-skip').click();

    await expect(page.locator('#first-run-wizard-step-3')).toBeVisible();
    await expect(page.locator('#wizard-readiness-ready')).toBeVisible();
    await expect(page.locator('#wizard-readiness-tls')).toBeVisible();
    await expect(page.locator('#wizard-readiness-invite-url')).toBeVisible();
    await expect(page.locator('#wizard-copy-link')).toBeVisible();
  });

  test('exit closes wizard; reload does not show again; no marker means no wizard', async ({ page }) => {
    await setupGateAndLandOnApp(page);
    const wizard = page.locator('#first-run-wizard');
    await expect(wizard).toBeVisible();

    await page.locator('#first-run-wizard-close').click();
    await expect(wizard).toBeHidden();

    // Marker consumed: reload must not show wizard.
    await page.reload();
    await expect(page.locator('#dash-projects')).toBeVisible();
    await expect(wizard).toBeHidden();

    // Fresh context without setup marker: no wizard.
    const context2 = page.context();
    const page2 = await context2.newPage();
    await unlockGate(page2);
    await expect(page2.locator('#dash-projects')).toBeVisible();
    await expect(page2.locator('#first-run-wizard')).toBeHidden();
    await expect(page2.evaluate(() => sessionStorage.getItem('espejosync_wizard_seen_v1'))).resolves.toBeNull();
    await expect(page2.evaluate(() => localStorage.getItem('wizard_completed'))).resolves.toBeNull();
  });

  test('no transport selector and no wizard_completed persistence', async ({ page }) => {
    await setupGateAndLandOnApp(page);
    await expect(page.locator('#first-run-wizard')).toBeVisible();
    await expect(page.locator('#first-run-wizard select[name*="transport"], #first-run-wizard [data-transport-selector]')).toHaveCount(0);
    await page.locator('#first-run-wizard-close').click();
    await expect(page.evaluate(() => localStorage.getItem('wizard_completed'))).resolves.toBeNull();
  });
});
