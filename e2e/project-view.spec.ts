import { test, expect } from '@playwright/test';
import { unlockGate, createProjectViaUi } from './helpers';

// 22.8-03 R6: la vista de proyecto es de dos columnas — explorador a 2fr a la
// izquierda y sidebar a 1fr a la derecha con los miembros y el acceso a
// "Cambios". A 375px colapsa a una sola columna. Este spec mide el reparto con
// el estilo computado (no con una clase de nombre), que la barra de acciones de
// fichero vive en la toolbar propia del explorador, y que la columna "Tipo"
// esta entre Nombre y Tamano (Task 3).

test('vista de proyecto: dos columnas 2fr/1fr, miembros en la sidebar y acciones de fichero en la toolbar del explorador', async ({ page }) => {
  await unlockGate(page);
  const { tabId } = await createProjectViaUi(page);

  // ---- 1. El reparto es grid 2fr/1fr medido de verdad ----
  const layout = page.locator(`#tab-content-${tabId} .project-detail-layout`);
  await expect(layout).toBeVisible();

  // La regla de diseno se lee del CSSOM (grid-template-columns: 2fr 1fr). El
  // reparto RUNTIME puede desviarse de 2:1 de forma correcta: un track fr nunca
  // comprime por debajo del min-content de su contenido, y la sidebar (botones
  // Forzar/Revocar) pide mas de su 1fr en anchors estrechos. Lo que se mide es
  // la declaracion del diseno y que en runtime haya dos columnas con la del
  // explorador mas ancha que la de la sidebar.
  const rule = await page.evaluate(() => {
    const findRule = (r: CSSRule): string | null => {
      const style = (r as CSSStyleRule).style;
      if (style && (r as CSSStyleRule).selectorText === '.project-detail-layout') {
        return style.gridTemplateColumns;
      }
      const nested = (r as CSSMediaRule).cssRules;
      if (nested) {
        for (const n of Array.from(nested)) {
          const hit = findRule(n);
          if (hit) return hit;
        }
      }
      return null;
    };
    // La regla base viene antes del `@media (max-width: 768px)` en cssRules,
    // asi que el primer match es la declaracion 2fr/1fr de escritorio.
    for (const sheet of Array.from(document.styleSheets)) {
      try {
        for (const r of Array.from(sheet.cssRules)) {
          const hit = findRule(r);
          if (hit) return hit;
        }
      } catch {
        /* hojas CORS: se saltan */
      }
    }
    return null;
  });
  expect(rule, 'la regla .project-detail-layout deberia declarar las columnas').toBe('2fr 1fr');

  const grid = await layout.evaluate((el) => {
    const cs = getComputedStyle(el);
    const tracks = cs.gridTemplateColumns.split(' ').filter(Boolean);
    return { tracks, count: tracks.length, first: parseFloat(tracks[0] || '0'), second: parseFloat(tracks[1] || '0') };
  });
  expect(grid.count, `el layout deberia tener dos columnas, vino: ${JSON.stringify(grid.tracks)}`).toBe(2);
  expect(grid.first).toBeGreaterThan(0);
  expect(grid.second).toBeGreaterThan(0);
  expect(grid.first, 'la columna del explorador deberia ser mas ancha que la sidebar').toBeGreaterThan(grid.second);

  // ---- 2. Los miembros viven en la sidebar, no en un modal ----
  const sidebar = page.locator(`#tab-content-${tabId} .pd-sidebar`);
  await expect(sidebar).toBeVisible();
  const members = page.locator(`#pd-members-${tabId}`);
  await expect(members).toBeVisible();
  // El modal de miembros ya no existe en el DOM (R6: fuera de index.html).
  await expect(page.locator('#project-members-modal')).toHaveCount(0);
  // Y el contenedor de miembros cuelga de la sidebar, no del fondo del tab.
  expect(await members.evaluate((el) => el.closest('.pd-sidebar') !== null)).toBe(true);

  // ---- 3. El acceso a "Cambios" esta en la sidebar ----
  // (Guard de 22.8-03 Task 4: el boton que la onda 22.8-04 convierte en modal.)
  const btnCambios = page.locator(`#pd-btn-cambios-${tabId}`);
  await expect(btnCambios).toBeVisible();
  expect(await btnCambios.evaluate((el) => el.closest('.pd-sidebar') !== null)).toBe(true);

  // ---- 4. La barra de acciones de fichero subio a la toolbar del explorador ----
  const explorerToolbar = page.locator(`#pd-explorer-toolbar-${tabId}`);
  await expect(explorerToolbar).toBeVisible();
  await expect(explorerToolbar.locator(`#pd-bulk-bar-${tabId}`)).toHaveCount(1);
  // El breadcrumb tambien vive ahi, y las acciones en lote conservan sus ids.
  await expect(explorerToolbar.locator(`#pd-breadcrumb-${tabId}`)).toHaveCount(1);
  // La barra nace oculta (`.hidden`, cero seleccion), asi que getByRole no
  // expone sus botones en el arbol de accesibilidad: se anclan por CSS.
  const bulk = explorerToolbar.locator(`#pd-bulk-bar-${tabId}`);
  await expect(bulk.locator('.bulk-count')).toHaveText('0 seleccionados');
  for (const accion of ['Editar', 'Eliminar', 'Persistente', 'Proyecto']) {
    await expect(bulk.locator(`.bulk-actions button:has-text("${accion}")`)).toHaveCount(1);
  }

  // ---- 5. La columna Tipo esta entre Nombre y Tamano (Task 3) ----
  const headers = page.locator(`#tab-content-${tabId} table thead th`);
  // La primera celda es el checkbox "Seleccionar todos" (marcador aria).
  await expect(headers.nth(0).locator('input[aria-label="Seleccionar todos"]')).toHaveCount(1);
  await expect(headers.nth(1)).toHaveText('Nombre');
  await expect(headers.nth(2)).toHaveText('Tipo');
  await expect(headers.nth(3)).toHaveText('Tamano');
  await expect(headers.nth(4)).toHaveText('Fecha');
  await expect(headers.nth(5)).toHaveText('Acciones');
});

test('vista de proyecto: a 375px colapsa a una sola columna y la sidebar sigue visible', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  await unlockGate(page);
  const { tabId } = await createProjectViaUi(page);

  const layout = page.locator(`#tab-content-${tabId} .project-detail-layout`);
  const tracks = await layout.evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').filter(Boolean).length);
  expect(tracks, `a 375px deberia haber una sola columna, vino ${tracks}`).toBe(1);

  // La sidebar sigue accesible (apilada debajo del explorador).
  await expect(page.locator(`#pd-members-${tabId}`)).toBeVisible();
  await expect(page.locator(`#pd-btn-cambios-${tabId}`)).toBeVisible();
});