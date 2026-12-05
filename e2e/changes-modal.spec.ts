import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { unlockGate, createProjectViaUi } from './helpers';

// 22.8-04 (R9): el Sentenciador vive ahora en el modal definitivo #changes-modal
// (index.html), con panel UNICO desde 22.12-04 (D-20, owner: la columna muerta
// es la derecha "Tus cambios"; la izquierda es la funcional): la tabla muestra
// toda la cola con botones de decision y columna Estado. La cabecera pinta el
// rol del solicitante y el boton Cerrar es el accesso de salida. Cerrar
// (Cerrar, Escape o clic en el fondo) destruye el Sentenciador: destroy() del
// modulo resetea la matriz y las suscripciones para que abrir otro proyecto no
// arrastre filas del anterior.
//
// El rol se deriva del proyecto activo en la sidebar (owner por owner_id) o se
// pasa explicito desde la tarjeta del dashboard (own -> 'owner').

// La subida via UI es asincrona: el POST del widget de ficheros la lanza y
// vuelve, y la fila de pending_changes se materializa despues. Esperar por la
// API (como en sentenciador.spec.ts) y no por el DOM evita acoplar el test al
// timing de cuando se repinta el dashboard o se abre el modal.
async function esperarCambioPendiente(page: import('@playwright/test').Page, projectId: number) {
  await expect
    .poll(
      async () => {
        const res = await page.request.get(`/api/sync/decision-matrix?project_id=${projectId}&role=owner`);
        const body = (await res.json()) as { changes?: unknown[] };
        return Array.isArray(body.changes) ? body.changes.length : 0;
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
}

test.describe('cambios modal: abre y cierra', () => {
  test('el boton Cerrar cierra el modal y devuelve el foco al boton de la sidebar', async ({ page }) => {
    await unlockGate(page);
    const { projectId, tabId } = await createProjectViaUi(page);

    await page.click(`#pd-btn-cambios-${tabId}`);
    const modal = page.locator('#changes-modal');
    await expect(modal).toBeVisible();

    // Sin proyecto abierto la sidebar no puede derivar el rol (no hay
    // currentProject); aqui si hay una tab activa del proyecto propio.
    const pill = page.locator('#changes-modal-role');
    await expect(pill).toHaveText('Propietario');
    await expect(pill).toHaveAttribute('data-role', 'owner');

    await expect(page.locator('#changes-incoming-title')).toHaveText('Cambios entrantes');
    // 22.12-04 (D-20): el panel derecho "Tus cambios" ya no existe — ni el
    // titulo ni la lista se pintan en el arbol.
    await expect(page.locator('#changes-mine-title')).toHaveCount(0);
    await expect(page.locator('#changes-mine-list')).toHaveCount(0);

    await page.click('#changes-modal-close');
    await expect(modal).not.toBeVisible();
    // closeModalFromElement restaura el foco al elemento que abrio el modal
    // (dataset.triggerId), que aqui es el boton de la sidebar.
    await expect(page.locator(`#pd-btn-cambios-${tabId}`)).toBeFocused();
  });

  test('Escape cierra el modal, destruye el panel y devuelve el foco', async ({ page }) => {
    await unlockGate(page);
    const { tabId } = await createProjectViaUi(page);

    await page.click(`#pd-btn-cambios-${tabId}`);
    const modal = page.locator('#changes-modal');
    await expect(modal).toBeVisible();

    // Se mueve el foco DENTRO del modal para que la restauracion del foco sea
    // real: si el foco nunca hubiera salido del boton de la sidebar, el
    // toBeFocused final no probaria nada.
    await page.locator('#changes-modal-close').focus();
    await page.keyboard.press('Escape');
    await expect(modal).not.toBeVisible();
    await expect(page.locator(`#pd-btn-cambios-${tabId}`)).toBeFocused();
  });

  test('clic en el fondo (backdrop) cierra el modal', async ({ page }) => {
    await unlockGate(page);
    const { tabId } = await createProjectViaUi(page);

    await page.click(`#pd-btn-cambios-${tabId}`);
    const modal = page.locator('#changes-modal');
    await expect(modal).toBeVisible();

    // El backdrop ES el propio #changes-modal (position:fixed inset:0). Con el
    // contenido centrado a 1200px, el borde superior-izquierdo de la ventana
    // cae sobre el fondo, no sobre el panel.
    await page.mouse.click(2, 2);
    await expect(modal).not.toBeVisible();
  });

  test('cerrar destruye el Sentenciador: abrir otro proyecto no arrastra filas del anterior', async ({ page }) => {
    await unlockGate(page);

    // Proyecto A con un cambio pendiente sembrado.
    const a = await createProjectViaUi(page, `e2e-cambios-a-${Date.now()}`);
    const fixtureA = path.join(os.tmpdir(), 'espejosync-e2e', 'cambios-a.txt');
    fs.mkdirSync(path.dirname(fixtureA), { recursive: true });
    fs.writeFileSync(fixtureA, 'contenido del proyecto A\n');
    await page.setInputFiles(`#${a.fileInputId}`, fixtureA);
    await esperarCambioPendiente(page, a.projectId);

    await page.click(`#pd-btn-cambios-${a.tabId}`);
    const modal = page.locator('#changes-modal');
    await expect(modal).toBeVisible();
    const container = page.locator('#changes-modal #changes-container');
    await expect(
      container.locator('table.sentenciador-table tr.sentenciador-row', { hasText: 'cambios-a.txt' }),
    ).toHaveCount(1);
    // 22.12-04 (D-20): sin panel derecho — la fila vive solo en la tabla unica.
    await expect(page.locator('#changes-mine-list')).toHaveCount(0);

    await page.click('#changes-modal-close');
    await expect(modal).not.toBeVisible();

    // createProjectViaUi crea desde el dashboard (busca el card en #dash-projects):
    // hay que volver a la tab dashboard antes de crear B.
    await page.click('.tab-bar .tab[data-tab="dashboard"]');
    await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();

    // Proyecto B, nuevo y sin cambios. createProjectViaUi deja su tab activa.
    const b = await createProjectViaUi(page, `e2e-cambios-b-${Date.now()}`);
    await page.click(`#pd-btn-cambios-${b.tabId}`);
    await expect(modal).toBeVisible();

    // La matriz de B no tiene nada: si destroy() no hubiera reseteado el
    // estado tras cerrar A, aqui apareceria la fila de A.
    await expect(container.locator('table.sentenciador-table')).toBeVisible();
    await expect(container.locator('.sentenciador-empty')).toBeVisible();
    await expect(container).not.toContainText('cambios-a.txt');
    await expect(page.locator('#changes-mine-list')).toHaveCount(0);

    // Y el ciclo se reabre limpio: volver a A y dejar de abrir B recupera la
    // fila de A (la matriz se vuelve a pedir por proyecto al abrir el modal).
    await page.click('#changes-modal-close');
    await page.click(`.tab-bar .tab[data-tab="${a.tabId}"]`);
    await page.click(`#pd-btn-cambios-${a.tabId}`);
    await expect(modal).toBeVisible();
    await expect(
      page.locator('#changes-modal #changes-container table.sentenciador-table tr.sentenciador-row', {
        hasText: 'cambios-a.txt',
      }),
    ).toHaveCount(1);
  });
});

test.describe('cambios modal: panel unico', () => {
  test('subida propia del owner: tabla unica con Aceptar/Rechazar y Estado, rol en cabecera y acceso desde el dashboard', async ({ page }) => {
    await unlockGate(page);
    const { projectId, tabId, fileInputId } = await createProjectViaUi(page);

    // ---- Sembrar un cambio pendiente del owner (una subida) ----
    const fixture = path.join(os.tmpdir(), 'espejosync-e2e', 'cambios-panel.txt');
    fs.mkdirSync(path.dirname(fixture), { recursive: true });
    fs.writeFileSync(fixture, 'contenido para el panel de cambios\n');
    await page.setInputFiles(`#${fileInputId}`, fixture);
    await esperarCambioPendiente(page, projectId);

    // ---- Acceso desde el dashboard: la tarjeta del proyecto es un boton ----
    // 22.8-04 Task 4: el badge de pendientes deja de ser texto muerto y pasa a
    // ser el boton de acceso "Cambios", con el conteo como notificacion. Al
    // volver al dashboard se re-carga pending_count, que refleja la subida.
    await page.click('.tab-bar .tab[data-tab="dashboard"]');
    await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();

    const badge = page.locator(`#dash-projects .dash-cambios-btn[data-cambios-btn="${projectId}"]`);
    await expect(badge).toHaveCount(1);
    await expect(badge).toHaveAttribute('data-cambios-role', 'owner');
    await expect(badge.locator('.dash-cambios-count')).toHaveText('1');

    // El clic en el boton no abre la tab del proyecto (stopPropagation): solo
    // el modal.
    await badge.click();
    const modal = page.locator('#changes-modal');
    await expect(modal).toBeVisible();
    await expect(page.locator('[data-tab-content="dashboard"]')).toBeVisible();

    // Rol en la cabecera: pasado de forma explicita por la tarjeta (owner).
    const pill = page.locator('#changes-modal-role');
    await expect(pill).toHaveText('Propietario');
    await expect(pill).toHaveAttribute('data-role', 'owner');

    // ---- Panel unico (22.12-04 D-20): la subida del owner entra en la tabla
    // con su decision (Aceptar / Rechazar) y su Estado. Para el owner la tabla
    // es toda la cola de revision, incluidas sus propias subidas.
    const container = page.locator('#changes-modal #changes-container');
    await expect(container.locator('table.sentenciador-table')).toBeVisible();
    const row = container.locator('table.sentenciador-table tr.sentenciador-row', {
      hasText: 'cambios-panel.txt',
    });
    await expect(row).toHaveCount(1);
    await expect(row.locator('[data-action]').first()).toBeVisible();
    await expect(row.locator('.owner-action')).toContainText('pending');

    // ---- Sin panel derecho: ni la lista ni sus filas existen en el arbol, y
    // la columna Estado de la tabla conserva el estado que antes duplicaba.
    await expect(page.locator('#changes-mine-list')).toHaveCount(0);
    await expect(page.locator('#changes-mine-title')).toHaveCount(0);
    await expect(container.locator('thead th', { hasText: 'Estado' })).toHaveCount(1);
  });
});