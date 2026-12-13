import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { unlockGate, createProjectViaUi } from './helpers';

// Cierra la ventana 28 del registro WINDOWS.md (phase 22.7), que arrastraba el
// test 1 de la verificacion de la fase sin verificar en navegador.
//
// La nota de la UAT decia "requiere un segundo usuario". No es cierto para el
// lado del owner: GetDecisionMatrix (internal/db/sqlite.go L2763) lee
// `pending_changes WHERE project_id = ? AND status = 'pending'`, y una SUBIDA del
// owner tambien crea una fila ahi — es el mismo estado que ve /api/projects/pending
// y que ya usaba lan.spec.ts. Osea que el owner con un fichero subido tiene
// exactamente la vista "cambios pendientes" que pedia la UAT, sin sembrar
// colaborador. El lado del colaborador (ventana 29) si necesita otra sesion.

test('sentenciador: el owner ve la matriz de decision con filtros, acciones masivas y checkboxes de fila', async ({ page }) => {
  // Todo lo que el panel escupe a consola se acumula para poder incluirlo en el
  // fallo. El sentenciador degrade en silencio (console.error + catch vacio) en
  // varios sitios, asi que sin esto un "el panel no pinto nada" no dice nada.
  const consoleLog: string[] = [];
  page.on('console', (m) => {
    if (m.type() === 'error' || m.type() === 'warning') consoleLog.push(`[${m.type()}] ${m.text()}`);
  });
  page.on('pageerror', (e) => consoleLog.push(`[pageerror] ${e.message}`));

  await unlockGate(page);
  const { projectId, tabId, fileInputId } = await createProjectViaUi(page);

  // ---- Sembrar un cambio pendiente del owner ----
  const fixture = path.join(os.tmpdir(), 'espejosync-e2e', 'sentenciador.txt');
  fs.mkdirSync(path.dirname(fixture), { recursive: true });
  fs.writeFileSync(fixture, 'contenido para el sentenciador\n');
  await page.setInputFiles(`#${fileInputId}`, fixture);

  // La subida deja una fila en pending_changes. Se espera por la API y no por el
  // DOM para no acoplar el test a cuando se repinta la tabla.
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

  // ---- Abrir "Cambios" desde la sidebar del proyecto ----
  // El boton vive en la sidebar: `#pd-btn-cambios-<tabId>`. 22.8-03 Task 4
  // retiro la pestana del Sentenciador; 22.8-04 lo aloja en el modal
  // definitivo #changes-modal (dos paneles: entrantes / tus cambios).
  await page.click(`#pd-btn-cambios-${tabId}`);

  // El modal activo es el que esta visible. Anclar por el contenedor `#changes-modal`
  // y no por el id suelto de `#changes-container`: desde la 22.8-06
  // `panelContainer()` devuelve directamente `getElementById('changes-container')`
  // (la rama de pestana activa quedo muerta en la 22.8-03 y se retiro con medicion),
  // y aqui el unico contenedor del documento es el del modal.
  const panel = page.locator('#changes-modal');
  await expect(panel).toBeVisible();
  const container = panel.locator('#changes-container');
  // Apertura por el puente DOM espejo:open-changes (24.14-06 Task 2: ya no hay
  // global de init en window). El receptor inicializa fire-and-forget con
  // .catch -> toast "no disponible", asi que se espera un instante a que la
  // matriz pinte antes de leer el contenedor; si el bundle de cambios no
  // escuchara el evento, el contenedor quedaria vacio y lo veriamos aqui.
  const probeInit = await page.evaluate(async (pid) => {
    try {
      document.dispatchEvent(new CustomEvent('espejo:open-changes', { detail: { projectId: pid, role: 'owner' } }));
      await new Promise((r) => setTimeout(r, 1500));
      const c = document.querySelector('#changes-modal #changes-container') as HTMLElement | null;
      return { ok: true, longitudHtml: c?.innerHTML.length ?? -1, inicio: (c?.innerHTML ?? '(sin contenedor)').slice(0, 200) };
    } catch (e) {
      return { ok: false, error: e instanceof Error ? `${e.message}\n${e.stack ?? ''}` : String(e) };
    }
  }, projectId);
  const dump = { probeInit };
  await expect(
    container,
    `el panel no llego a pintar nada.\nvolcado: ${JSON.stringify(dump, null, 2)}\nconsola:\n${consoleLog.join('\n') || '(vacia)'}`,
  ).toBeVisible();

  // Y el panel tiene que haberse inicializado de verdad, no quedarse en el "Error:
  // Panel de Cambios no disponible" de respaldo del receptor si el bundle de
  // cambios no escucha espejo:open-changes. El probe de arriba ya despacho el
  // evento de puente: el puerto pintado y la ausencia del toast lo prueban.
  expect(probeInit.ok, 'el puente espejo:open-changes deberia inicializar el panel').toBe(true);
  expect(probeInit.longitudHtml, 'el contenedor deberia quedar pintado tras el evento').toBeGreaterThan(0);
  await expect(page.locator('.toast:has-text("no disponible")')).toHaveCount(0);

  // Diagnostico: el mismo endpoint que pide la app, desde la pagina. La UI no puede
  // decir por que fallo porque http.Error de Go responde text/plain y api.js solo
  // saca `data.error` de un JSON, asi que el panel siempre cae en el mensaje
  // generico. Aqui si se ve el status y el cuerpo crudos.
  const probe = await page.evaluate(async (pid) => {
    const res = await fetch(`/api/sync/decision-matrix?project_id=${pid}&role=owner`, {
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
    });
    return { status: res.status, contentType: res.headers.get('content-type'), body: (await res.text()).slice(0, 400) };
  }, projectId);

  const table = container.locator('table.sentenciador-table');
  // El mensaje incluye el HTML real del contenedor y la respuesta cruda del
  // endpoint: si el panel fallo al inicializarse, el diagnostico dice por que.
  await expect(
    table,
    `no se encontro la tabla.\ncontenedor: ${(await container.innerHTML()).slice(0, 700)}\nendpoint: ${JSON.stringify(probe)}`,
  ).toBeVisible();

  // ---- 1. La matriz de decision con sus dos columnas de referencia ----
  // "Propietario" y "Tu" son las dos mitades de la matriz: quien decide y quien
  // propone. Para el owner es donde se lee si algo cambio de lado.
  await expect(table.locator('th.col-owner')).toHaveText('Propietario');
  await expect(table.locator('th.col-you')).toHaveText('Tú');
  await expect(table.locator('thead th', { hasText: 'Estado' })).toHaveCount(1);
  await expect(table.locator('thead th', { hasText: 'Acciones' })).toHaveCount(1);

  // ---- 2. Los filtros ----
  // Los cinco filtros del truth: todos, conflictos, pendientes, historial y
  // corona. Se comprueba que estan los cinco, que el que se abre por defecto es
  // "Todos" (activeFilter arranca en 'all') y que el conteo de pendientes
  // refleja la fila sembrada: un "Pendientes 0" con un cambio pendiente seria un
  // filtro que no cuenta bien.
  for (const label of ['Todos', 'Conflictos', 'Pendientes', 'Historial', 'Corona']) {
    await expect(container.locator('.filter-btn', { hasText: label })).toHaveCount(1);
  }
  await expect(container.locator('.filter-btn', { hasText: 'Todos' })).toHaveClass(/active/);

  const pendientes = container.locator('.filter-btn', { hasText: 'Pendientes' });
  await expect(pendientes).toContainText('1');

  // Y el filtro tiene que FILTRAR de verdad, no solo pintarse: se pulsa y se
  // comprueba que la fila sembrada (pending, sin conflicto) sobrevive.
  await pendientes.click();
  await expect(pendientes).toHaveClass(/active/);

  // La fila de corona NO es un cambio: desde 22.11-05 (D-05) solo se monta bajo
  // demanda (boton 👑 Corona de la pestana -> requestCrownTransfer), nunca por
  // defecto aunque haya colaboradores rw. Se cuenta aparte para que un
  // "cambios pendientes" de 1 no se lea como 2 filas.
  const filasCambio = table.locator('tr.sentenciador-row:not(.crown-row)');
  await expect(filasCambio).toHaveCount(1);

  // La fila de corona solo tiene sentido si de verdad hay a quien entregarle el
  // proyecto. Este proyecto es nuevo, asi que deberia ausentarse; si aparece,
  // significa que `rwCollaborators` se ha llenado con algo que no son
  // colaboradores. Se mide contra la API en vez de suponer nada. Y desde
  // 22.11-05 el valor esperado sin pulsar el boton de corona es siempre 0
  // (la puerta por defecto se elimino): el boton bajo demanda se cubre en el
  // punto 8 de este mismo test.
  const miembros = (await (
    await page.request.get(`/api/projects/members?project_id=${projectId}`)
  ).json()) as Array<{ user_id: number; access: string; display_name?: string }>;
  const rwEsperados = miembros.filter((m) => m.access === 'rw' && m.user_id !== miembros.find((o) => o.access === 'owner')?.user_id);
  const filaCorona = table.locator('tr.crown-row');
  expect(
    await filaCorona.count(),
    `fila de corona=${await filaCorona.count()} sin haber pulsado el boton (colaboradores rw=${rwEsperados.length}). miembros: ${JSON.stringify(miembros)}`,
  ).toBe(0);

  // "Conflictos" debe excluirla: el cambio sembrado no es un conflicto.
  await container.locator('.filter-btn', { hasText: 'Conflictos' }).click();
  await expect(container.locator('.sentenciador-empty')).toBeVisible();

  // Se vuelve a Todos para el resto de comprobaciones.
  await container.locator('.filter-btn', { hasText: 'Todos' }).click();
  await expect(container.locator('.filter-btn', { hasText: 'Todos' })).toHaveClass(/active/);

  // ---- 3. Acciones masivas ----
  // Los tres valores reales de `data-bulk-action` (sentenciador.js L267-269).
  for (const accion of ['select-all', 'apply-default', 'clear']) {
    await expect(container.locator(`[data-bulk-action="${accion}"]`)).toHaveCount(1);
  }

  // ---- 4. Checkboxes: el de seleccionar todo y uno por fila ----
  const selectAll = table.locator('#select-all-changes');
  await expect(selectAll).toHaveCount(1);
  const rowCheckboxes = table.locator('tbody .change-checkbox');
  expect(await rowCheckboxes.count(), 'deberia haber al menos un checkbox de fila').toBeGreaterThan(0);

  // La fila sembrada aparece con su ruta, y trae sus acciones segun lo que el
  // backend dijo que se permite (allowed_actions: accept / reject).
  const row = filasCambio.first();
  await expect(row).toContainText('sentenciador.txt');
  await expect(row.locator('[data-action]').first()).toBeVisible();

  // ---- 5. Seleccionar una fila funciona de verdad ----
  // El contrato del panel: las acciones masivas operan sobre la seleccion, asi que
  // el checkbox tiene que registrar la fila. Esto solo es posible si `computed` y
  // los signals reactivan de verdad: antes `computed()` lanzaba ReferenceError y el
  // panel no llegaba ni a pintarse.
  await rowCheckboxes.first().check();
  await expect(rowCheckboxes.first()).toBeChecked();
  expect(await container.locator('.change-checkbox:checked').count(), 'la fila deberia quedar seleccionada').toBeGreaterThan(0);

  // "Seleccionar todo" marca todas las filas de cambio, y "Limpiar" las suelta.
  await container.locator('[data-bulk-action="select-all"]').click();
  await expect(rowCheckboxes.first()).toBeChecked();
  await container.locator('[data-bulk-action="clear"]').click();
  await expect(rowCheckboxes.first()).not.toBeChecked();

  // ---- 6. La corona solo se ofrece si hay a quien entregarle el proyecto ----
  // La fila de corona solo se monta con colaboradores rw Y tras pulsar el
  // boton 👑 Corona de la pestana (22.11-05 D-05, bajo demanda). Su presencia
  // por defecto ya se ha contrastado en 0 mas arriba; aqui se comprueba que,
  // si esta, sus controles son los de verdad y "Entregar corona" arranca
  // bloqueado hasta que se elige destino. Un boton de transferencia activo sin
  // destino habria permitido entregar la corona a nadie.
  const hayCorona = (await filaCorona.count()) > 0;
  await expect(container.locator('.crown-target-select')).toHaveCount(hayCorona ? 1 : 0);
  const btnCorona = container.locator('.crown-transfer-btn');
  await expect(btnCorona).toHaveCount(hayCorona ? 1 : 0);
  if (hayCorona) {
    await expect(btnCorona).toBeDisabled();
    // Y hay al menos un destino real en el desplegable.
    expect(await container.locator('.crown-target-select option').count()).toBeGreaterThan(0);
  }

  // ---- 7. El filtro de historial deja la tabla vacia pero operativa ----
  await container.locator('.filter-btn', { hasText: 'Historial' }).click();
  await expect(container.locator('.filter-btn', { hasText: 'Historial' })).toHaveClass(/active/);
  // Sin cambios ya resueltos debe aparecer el estado vacio, no una tabla rota.
  await expect(container.locator('.sentenciador-empty')).toBeVisible();
  // Y el checkbox de seleccionar todo sigue ahi: cambiar de filtro no rompe el
  // panel.
  await expect(table.locator('#select-all-changes')).toHaveCount(1);

  // ---- 8. La corona es bajo demanda (22.11-05 D-05) ----
  // El boton 👑 Corona vive en la pestana del proyecto (solo owner) y abre el
  // sentenciador con el filtro Corona. Este proyecto es nuevo y sin
  // colaboradores rw: no hay fila de corona, pero el filtro queda activo y el
  // panel operativo.
  // 22.12-03: el modal sigue abierto desde el paso "Abrir Cambios" — el boton
  // de la pestana queda detras del overlay, asi que se cierra primero con
  // Escape (precondicion honesta: el paso 8 prueba abrir desde la pestana).
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
  const btnCoronaTab = page.locator(`#pd-btn-corona-${tabId}`);
  await expect(btnCoronaTab).toBeVisible();
  await btnCoronaTab.click();
  await expect(panel).toBeVisible();
  await expect(container.locator('.filter-btn', { hasText: 'Corona' })).toHaveClass(/active/);
  await expect(container.locator('tr.crown-row')).toHaveCount(0);
  await expect(container.locator('.sentenciador-empty')).toBeVisible();
  // 22.12-03: Escape solo llega al modal si el foco esta dentro (el handler
  // cuelga del keydown del dialogo). Tras pulsar el boton de la pestana el
  // foco queda fuera, asi que se lleva a un filtro antes de cerrar.
  await container.locator('.filter-btn', { hasText: 'Corona' }).focus();
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
});
