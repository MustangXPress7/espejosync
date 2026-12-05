import { test, expect } from '@playwright/test';
import { unlockGate, createProjectViaUi, openCreateProjectModal } from './helpers';

/**
 * 22-31-gap #3: el badge de no leidas tiene que estar en el boton Alertas, que es
 * quien posee la entrada a la superficie de alertas, y no en la tab Dashboard.
 *
 * Antes vivia en la tab Dashboard (index.html L69), o sea que el contador se
 * pintaba a un clic de la lista que cuenta.
 *
 * Alcance honesto de este test: verifica DONDE esta el badge y que el toggle de
 * `updateActivityBadge` sigue hablando con el, accionando el boton real de la
 * pestana de alertas. NO siembra una alerta sin leer, porque no hay endpoint para
 * crearla: los eventos que las generan (`sync_push_started` server.go L863,
 * `backup_deleted` L1474) exigen un proyecto remoto con cliente de sync o un
 * backup existente, y las dos cosas son inalcanzables en el harness. El recuento
 * de no leidas en si no lo toco este arreglo —sigue siendo
 * `document.getElementById('activity-badge')` en app.js L6666, una unica linea— y
 * su calculo es logica de backend cubierta por los tests de Go de `activity`.
 *
 * 22.8-01: el panel de alertas ahora es un panel flotante (#alerts-panel), no una
 * pestana. El test verifica que el badge sigue en el boton y que el panel flotante
 * se abre y cierra correctamente.
 */
test('el badge de no leidas esta en el boton Alertas, no en la tab Dashboard', async ({ page }) => {
  await unlockGate(page);

  const badge = page.locator('#activity-badge');
  const alertas = page.locator('#btn-alertas');

  // El badge es un descendiente del boton Alertas: es la asercion del arreglo.
  await expect(alertas.locator('#activity-badge')).toHaveCount(1);
  await expect(alertas).toContainText('Alertas');

  // Y la tab Dashboard ya no monta ningun contador propio.
  await expect(page.locator('[data-tab="dashboard"] .tab-badge')).toHaveCount(0);
  await expect(page.locator('[data-tab="dashboard"]')).toHaveText('Dashboard');

  // El toggle real: click en Alertas abre el panel flotante, no la pestana
  await alertas.click();
  await expect(page.locator('#alerts-panel')).toBeVisible();
  await expect(page.locator('#alerts-panel-list')).toBeVisible();
  await expect(page.locator('#alerts-type-filter')).toBeVisible();
  
  // "Marcar todo como visto" en el panel flotante actualiza el badge
  await page.click('#alerts-panel button:has-text("Marcar todo como visto")');
  await expect(badge).toBeHidden();

  // Cerrar panel con Escape
  await page.keyboard.press('Escape');
  await expect(page.locator('#alerts-panel')).toBeHidden();

  // Sigue siendo el mismo nodo, y sigue dentro del boton Alertas.
  await expect(alertas.locator('#activity-badge')).toHaveCount(1);
});

/**
 * 22-31-gap #2: por debajo de 768px la cuenta se dibujaba DOS veces, porque
 * `.mobile-user-trigger` (fijo, top:12px right:12px) y `.topbar-user` ocupaban la
 * misma esquina. En movil manda el trigger, que es el unico que abre el menu de
 * usuario, asi que `.topbar-user` se retira dentro de la media query.
 *
 * Se comprueba en las DOS anchuras porque el fallo era de una sola: a 1920px el
 * trigger esta oculto y todo iba bien.
 */
test('el chip de cuenta se dibuja una sola vez en cada anchura', async ({ page }) => {
  const trigger = page.locator('#mobile-user-trigger');
  const topbarUser = page.locator('.topbar-user');

  // ---- Movil (375px): solo el trigger fijo ----
  await page.setViewportSize({ width: 375, height: 667 });
  await unlockGate(page);
  await expect(trigger).toBeVisible();
  await expect(topbarUser).toBeHidden();

  // Y no basta con que esten ocultos: si ambos fueran visibles se solaparian en
  // la misma esquina. Se comprueba el solape contando las superficies visibles
  // de la cuenta, que es exactamente lo que la UAT pedia contar.
  const visiblesMovil = await page.evaluate(() => {
    const vis = (el: Element | null) => !!el && getComputedStyle(el).display !== 'none';
    return [
      vis(document.querySelector('#mobile-user-trigger')),
      vis(document.querySelector('.topbar-user')),
    ].filter(Boolean).length;
  });
  expect(visiblesMovil).toBe(1);

  // ---- Escritorio (1920px): solo la top bar, y el trigger se apaga ----
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(topbarUser).toBeVisible();
  await expect(trigger).toBeHidden();
  const visiblesEscritorio = await page.evaluate(() => {
    const vis = (el: Element | null) => !!el && getComputedStyle(el).display !== 'none';
    return [
      vis(document.querySelector('#mobile-user-trigger')),
      vis(document.querySelector('.topbar-user')),
    ].filter(Boolean).length;
  });
  expect(visiblesEscritorio).toBe(1);
});

// La navegación se reescribió en el refactor modular de Phase 22.7: no existe
// sidebar ni `.nav-item[data-page]`. El topbar monta un `.tab-bar` (Dashboard;
// la tab de Sentenciador se retiró en 22.8-03 y la superficie de cambios vive
// desde 22.8-04 en el modal #changes-modal) y unas `.tab-actions` (+ Nuevo /
// Alertas / Configuración), y cada superficie es un `[data-tab-content]` — los
// proyectos se abren como tabs `project-<id>` en lugar de páginas anidadas.
test('navegacion por tabs: dashboard, alertas y configuracion', async ({ page }) => {
  await unlockGate(page);

  // ---- Topbar: barra de tabs + acciones ----
  const topbar = page.locator('.topbar');
  await expect(topbar).toBeVisible();
  await expect(page.locator('.tab-bar .tab[data-tab="dashboard"]')).toHaveCount(1);

  await expect(page.locator('#new-project-dropdown')).toBeVisible();
  await expect(page.locator('#btn-alertas')).toBeVisible();

  // ---- Dashboard integra el grid de proyectos; el widget de alertas ya no
  // vive aqui (22.8-GAPS G1): la superficie de alertas es el panel flotante,
  // anclado abajo en este mismo test (#alerts-panel / #alerts-panel-list).
  const dashboard = page.locator('[data-tab-content="dashboard"]');
  await expect(dashboard).toBeVisible();
  await expect(page.locator('#notification-widget')).toHaveCount(0);
  await expect(page.locator('#dash-projects')).toBeVisible();

  // ---- Alertas abre panel flotante (no tab) ----
  await page.click('#btn-alertas');
  await expect(page.locator('#alerts-panel')).toBeVisible();
  await expect(page.locator('#alerts-panel-list')).toBeVisible();
  await expect(page.locator('#alerts-type-filter')).toBeVisible();
  await expect(dashboard).toBeVisible(); // Dashboard remains visible under panel
  
  // Cerrar panel
  await page.keyboard.press('Escape');
  await expect(page.locator('#alerts-panel')).toBeHidden();

  // ---- Configuración abre el tab conexion con su panel de readiness ----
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

  // El panel de detalle expone las acciones principales del proyecto: la
  // invitacion en el toolbar, los miembros en la sidebar y el acceso a Cambios.
  await expect(page.locator(`#pd-btn-invite-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-members-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-btn-cambios-${tabId}`)).toBeVisible();
});