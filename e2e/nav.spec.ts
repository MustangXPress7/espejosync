import { test, expect } from '@playwright/test';
import { unlockGate, createProjectViaUi, openCreateProjectModal } from './helpers';

/**
 * 25.7 D-25.7-12: nav E2E aligned to the real post-25.6 shell.
 *
 * Scope: badge lives on the Alerts button, alerts open as the native
 * #alerts-panel-modal dialog, and the account trigger is #mobile-user-trigger
 * at every width. No product behavior added.
 */
test('el badge de no leidas esta en el boton Alertas y abre el modal real', async ({ page }) => {
  await unlockGate(page);

  const badge = page.locator('#activity-badge');
  const alertas = page.locator('#btn-alertas');
  const alertsModal = page.locator('#alerts-panel-modal');

  // El badge es descendiente del boton Alertas.
  await expect(alertas.locator('#activity-badge')).toHaveCount(1);
  await expect(alertas).toContainText('Alertas');

  // La tab Dashboard no monta un contador propio.
  await expect(page.locator('[data-tab="dashboard"] .tab-badge')).toHaveCount(0);
  await expect(page.locator('[data-tab="dashboard"]')).toHaveText('Dashboard');

  // Click en Alertas abre el modal/dialog real.
  await alertas.click();
  await expect(alertsModal).toBeVisible();
  await expect(page.locator('#alerts-panel-list')).toBeVisible();
  await expect(page.locator('#alerts-type-filter')).toBeVisible();

  // Escape cierra el dialog.
  await page.keyboard.press('Escape');
  await expect(alertsModal).toBeHidden();

  // El badge sigue dentro del boton Alertas.
  await expect(alertas.locator('#activity-badge')).toHaveCount(1);
  await expect(badge).toBeHidden();
});

/**
 * 25.6 contract (realigned 25.7 D-25.7-12): a single account trigger
 * (#mobile-user-trigger) is visible at all widths.
 */
test('el trigger de cuenta unico es visible en movil y escritorio', async ({ page }) => {
  const trigger = page.locator('#mobile-user-trigger');

  // ---- Movil (375px) ----
  await page.setViewportSize({ width: 375, height: 667 });
  await unlockGate(page);
  await expect(trigger).toBeVisible();

  const visibleMobile = await page.evaluate(() => {
    const vis = (el: Element | null) => !!el && getComputedStyle(el).display !== 'none';
    return [vis(document.querySelector('#mobile-user-trigger'))].filter(Boolean).length;
  });
  expect(visibleMobile).toBe(1);

  // ---- Escritorio (1920px) ----
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(trigger).toBeVisible();
  const visibleDesktop = await page.evaluate(() => {
    const vis = (el: Element | null) => !!el && getComputedStyle(el).display !== 'none';
    return [vis(document.querySelector('#mobile-user-trigger'))].filter(Boolean).length;
  });
  expect(visibleDesktop).toBe(1);
});

// La navegacion usa tab-bar + tab-actions; los proyectos se abren como tabs
// project-<id>. Alerts es un modal (#alerts-panel-modal), no una pestana.
test('navegacion por tabs: dashboard, alertas y configuracion', async ({ page }) => {
  await unlockGate(page);

  // ---- Topbar: barra de tabs + acciones ----
  const topbar = page.locator('.topbar');
  await expect(topbar).toBeVisible();
  await expect(page.locator('.tab-bar .tab[data-tab="dashboard"]')).toHaveCount(1);

  await expect(page.locator('#new-project-dropdown')).toBeVisible();
  await expect(page.locator('#btn-alertas')).toBeVisible();

  // ---- Dashboard integra el grid de proyectos.
  const dashboard = page.locator('[data-tab-content="dashboard"]');
  await expect(dashboard).toBeVisible();
  await expect(page.locator('#notification-widget')).toHaveCount(0);
  await expect(page.locator('#dash-projects')).toBeVisible();

  // ---- Alertas abre modal flotante (no tab) ----
  await page.click('#btn-alertas');
  await expect(page.locator('#alerts-panel-modal')).toBeVisible();
  await expect(page.locator('#alerts-panel-list')).toBeVisible();
  await expect(page.locator('#alerts-type-filter')).toBeVisible();
  await expect(dashboard).toBeVisible(); // Dashboard remains visible under modal

  // Cerrar modal
  await page.keyboard.press('Escape');
  await expect(page.locator('#alerts-panel-modal')).toBeHidden();

  // ---- Configuracion abre el tab conexion con su panel de readiness ----
  await page.click('.tab-actions button[title="Configuración"]');
  const conexion = page.locator('[data-tab-content="conexion"]');
  await expect(conexion).toBeVisible();
  await expect(page.locator('#readiness-panel')).toBeVisible();
  await expect(page.locator('#readiness-checks')).toBeVisible();

  // ---- Volver al dashboard restaura la tab activa ----
  await page.click('.tab-bar .tab[data-tab="dashboard"]');
  await expect(dashboard).toBeVisible();

  // Las paginas de la sidebar antigua ya no existen en el DOM.
  for (const old of ['page-dashboard', 'page-users', 'page-invites', 'page-network', 'page-project-detail']) {
    await expect(page.locator(`#${old}`)).toHaveCount(0);
  }
  await expect(page.locator('.sidebar-nav')).toHaveCount(0);
});

test('topbar movil con tab-bar scrolleable y detalle de proyecto como tab', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  await unlockGate(page);

  // Sin hamburger: el topbar envuelve y la tab-bar pasa a una fila completa
  // con scroll horizontal (style.css, @media max-width 768px).
  const topbar = page.locator('.topbar');
  await expect(topbar).toBeVisible();
  await expect(page.locator('.tab-bar')).toBeVisible();
  await expect(page.locator('#new-project-dropdown')).toBeVisible();

  // Crear proyecto sigue siendo alcanzable y abre su tab de detalle.
  await openCreateProjectModal(page);
  const { projectName, tabId } = await createProjectViaUi(page);
  await expect(page.locator(`#tab-content-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-name-${tabId}`)).toHaveText(projectName);

  // El panel de detalle expone las acciones principales del proyecto.
  await expect(page.locator(`#pd-btn-invite-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-members-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-btn-cambios-${tabId}`)).toBeVisible();
});
