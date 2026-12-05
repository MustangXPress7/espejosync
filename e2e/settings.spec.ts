import { test, expect, type Page } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { unlockGate, createProjectViaUi, openConexion } from './helpers';

/**
 * 22.8-05 — la configuracion deja de ser un muro: ocho secciones con cabecera
 * y tres requisitos resueltos de verdad (R10 Acerca de, R3 filtro de alertas,
 * R8 avisos de "cambiar ubicacion", R11 identidad).
 *
 * Como corre sobre la DB compartida de e2e/data-e2e (workers: 1; playwright
 * config), ninguna aserción depende de un "estado limpio": los proyectos se
 * crean con nombres con timestamp y las rutas viven bajo os.tmpdir()/…/espejosync-e2e.
 */

test.describe('settings: Acerca de (R10)', () => {
  test('la seccion Acerca de muestra version, build y commit del origen real', async ({ page }) => {
    await unlockGate(page);
    await openConexion(page);

    const v = await (await page.request.get('/api/version')).json();
    expect(v, '/api/version debe responder con version/commit/build_date').toBeTruthy();

    const section = page.locator('#settings-acerca');
    await expect(section).toBeVisible();

    // Los valores se comparan contra la API: la seccion NO inventa datos.
    await expect(page.locator('#acerca-version')).toHaveText(v.version);

    const wantBuild = v.build_date && v.build_date !== 'unknown' ? v.build_date : '—';
    const wantCommit =
      v.commit && v.commit !== '' && v.commit !== 'none' && v.commit !== 'unknown'
        ? v.commit
        : '—';
    await expect(page.locator('#acerca-build-date')).toHaveText(wantBuild);
    await expect(page.locator('#acerca-commit')).toHaveText(wantCommit);

    // Nota honesta: los enlaces reales no existen hasta el motor de actualizacion.
    await expect(section).toContainText('motor de actualizacion');
  });
});

test.describe('settings: filtro de alertas (R3)', () => {
  test('el filtro de la config gobierna el panel, y el contador global no cambia', async ({ page }) => {
    await unlockGate(page);

    // Captura el type=… que el panel envia al backend: es quien prueba que el
    // filtro deja de ser un no-op (antes el backend ignoraba &type=).
    const typesSent: string[] = [];
    await page.route('**/api/activity**', async (route) => {
      const type = new URL(route.request().url()).searchParams.get('type');
      if (type !== null) typesSent.push(type);
      await route.continue();
    });

    const badge = page.locator('#btn-alertas #activity-badge');
    const readBadge = async () => {
      if (!(await badge.isVisible())) return null;
      return (await badge.textContent()) as string;
    };
    const badgeBefore = await readBadge();

    await openConexion(page);

    // El select de la seccion Alertas y el del panel flotante comparten estado.
    const settingsSelect = page.locator('#settings-alerts-filter');
    const panelSelect = page.locator('#alerts-type-filter');
    await settingsSelect.selectOption('sync');
    await expect(panelSelect).toHaveValue('sync');

    // Abrir el panel desde la config NO resetea el filtro elegido.
    await page.locator('#settings-alertas button', { hasText: 'Ver panel de alertas' }).click();
    await expect(page.locator('#alerts-panel')).toBeVisible();
    await expect(panelSelect).toHaveValue('sync');
    await expect.poll(() => typesSent).toContain('sync');

    // El contador global de no leidas vive en el boton de la barra y NO lo toca
    // el filtro: nav.spec.ts:21 pende de esa regla y no se toca.
    const badgeAfter = await readBadge();
    expect(badgeAfter, 'el filtro no debe cambiar el contador global').toBe(badgeBefore);

    // Cerrar con Escape y comprobar que el select de la config sigue en sync.
    await page.keyboard.press('Escape');
    await expect(page.locator('#alerts-panel')).toBeHidden();
    await expect(settingsSelect).toHaveValue('sync');

    // Volver a "Todos" deja el estado compartido vacio.
    await settingsSelect.selectOption('');
    await expect(panelSelect).toHaveValue('');
  });
});

// Helpers locales de ubicacion: rutas en tmp y lectura del storage_path por API.
function freshDir(prefix: string): string {
  return path.join(os.tmpdir(), 'espejosync-e2e', `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}`);
}

async function projectStorageById(page: Page, projectId: number): Promise<string> {
  const projects = (await (await page.request.get('/api/projects')).json()) as Array<{
    id: number;
    storage_path?: string;
  }>;
  const p = projects.find((x) => x.id === projectId);
  expect(p, 'el proyecto debe seguir listado en /api/projects').toBeTruthy();
  return p!.storage_path ?? '';
}

test.describe('settings: ubicacion (R8 + 22.11-05 D-11)', () => {
  // Ruta canonica esperada: el servidor guarda la forma resuelta
  // (ResolvePath expande nombres 8.3), asi que el padre existente se compara
  // por su forma real y la hoja pendiente se une tal cual.
  function canonicalExpect(missingLeaf: string): string {
    return path.join(fs.realpathSync(path.dirname(missingLeaf)), path.basename(missingLeaf));
  }

  test('reubicacion rustica: pegar ruta inexistente avisa con cierre obligado, guarda sin crear y llama al cierre', async ({ page }) => {
    await unlockGate(page);
    const created = await createProjectViaUi(page);
    const projectId = created.projectId;
    // La carpeta ORIGINAL del proyecto queda poblada (los datos que un cambio
    // de ruta no debe arrastrar).
    const A = created.storagePath;
    const fileInA = path.join(A, 'fichero.txt');
    fs.writeFileSync(fileInA, 'contenido que no debe moverse');
    const B = freshDir('dest-rustica');

    // Botón directo "Cambiar ubicación" del toolbar (F-UAT-07: sin menú Más)
    // abre el modal de reubicación con la ruta actual pre-rellenada.
    await page.click(`#pd-btn-relocate-${created.tabId}`);
    const reloc = page.locator('#relocate-modal');
    await expect(reloc).toBeVisible();
    await expect(reloc.locator('#relocate-current')).toContainText(path.basename(A));

    // Pegar la ruta futura (inexistente): la marca es informativa, no bloquea.
    await reloc.locator('#relocate-path').fill(B);
    await expect(reloc.locator('#relocate-path-mark')).toContainText('Todavía no existe', { timeout: 10_000 });
    await reloc.locator('button:has-text("Continuar")').click();

    // Aviso con el tono de borrado-con-vista-previa + copia de cierre obligado.
    const warn = page.locator('#relocation-warning-modal');
    await expect(warn).toBeVisible();
    await expect(warn).toContainText('No se mueve ningún fichero');
    await expect(warn).toContainText('La app se va a cerrar. Mueve la carpeta a mano a la nueva ruta y vuelve a abrir EspejoSync.');

    // El cierre real mataria al servidor bajo test: se intercepta y se
    // verifica que el flujo lo invoca tras guardar.
    await page.route('**/api/app/close', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ message: 'cerrando' }) }),
    );
    const closeReq = page.waitForRequest('**/api/app/close');
    await warn.locator('button:has-text("Guardar y cerrar la app")').click();
    await closeReq;
    await page.unroute('**/api/app/close');

    // La ruta cambia a B canonica, el fichero sigue en A y B NO se crea: el
    // movimiento manual con la app cerrada es trabajo del usuario.
    await expect.poll(() => projectStorageById(page, projectId)).toBe(canonicalExpect(B));
    expect(fs.existsSync(fileInA), 'el fichero original debe seguir en A').toBe(true);
    expect(fs.existsSync(B), 'la ruta nueva no debe haberse creado sola').toBe(false);
  });

  test('reubicacion: carpeta existente marca existe y cancelar no guarda', async ({ page }) => {
    await unlockGate(page);
    const created = await createProjectViaUi(page);
    const { projectId, tabId } = created;
    const A = created.storagePath;
    fs.writeFileSync(path.join(A, 'ya-habia.txt'), 'x');

    const poblada = freshDir('dest-poblada');
    fs.mkdirSync(poblada, { recursive: true });
    fs.writeFileSync(path.join(poblada, 'a.txt'), '1');

    // F-UAT-07: botón directo del toolbar — sin menú Más.
    await page.click(`#pd-btn-relocate-${tabId}`);
    const reloc = page.locator('#relocate-modal');
    await expect(reloc).toBeVisible();
    await reloc.locator('#relocate-path').fill(poblada);
    await expect(reloc.locator('#relocate-path-mark')).toContainText('✓ existe', { timeout: 10_000 });
    await reloc.locator('button:has-text("Continuar")').click();

    const warn = page.locator('#relocation-warning-modal');
    await expect(warn).toBeVisible();
    await expect(warn).toContainText(path.basename(poblada));
    await expect(warn).toContainText('No se mueve ningún fichero');
    await expect(warn).toContainText('La app se va a cerrar.');

    // Cancelar: no PUT, la ruta sigue siendo A.
    await warn.locator('button:has-text("Cancelar")').click();
    await expect(warn).toBeHidden();
    await expect.poll(() => projectStorageById(page, projectId)).toBe(path.resolve(A));
  });

  test('apuntar a B sin relocate se rechaza (fail-closed); con relocate guarda sin crear', async ({ page }) => {
    await unlockGate(page);

    // Proyecto limpio creado por API para que el storage_path sea conocido
    // sin pasar por el modal (esta prueba es del CONTRATO del backend).
    const projectName = `nomove-${Date.now()}`;
    const A = freshDir('orig-api');
    const B = freshDir('dest-api');
    fs.mkdirSync(A, { recursive: true });
    const fileInA = path.join(A, 'importante.txt');
    fs.writeFileSync(fileInA, 'no se mueve');
    const create = await (
      await page.request.post('/api/projects', {
        data: { name: projectName, storage_path: A },
      })
    ).json();

    const projectId = (create as { id: number }).id as number;
    expect(projectId, 'el POST /api/projects debe devolver el id').toBeGreaterThan(0);

    // Sin relocate, una hoja inexistente se rechaza con la copia UI-SPEC y la
    // ruta no cambia ni se crea nada.
    const putPlain = await page.request.put('/api/projects/location', {
      data: { project_id: projectId, location: B },
    });
    expect(putPlain.ok(), 'el PUT sin relocate debe rechazarse').toBe(false);
    expect(putPlain.status()).toBe(400);
    expect(await projectStorageById(page, projectId)).toBe(path.resolve(A));
    expect(fs.existsSync(B), 'B no debe haberse creado').toBe(false);

    // Con relocate, la misma hoja se guarda (el usuario la crea a mano con
    // la app cerrada) y el fichero de A no se mueve.
    const putReloc = await page.request.put('/api/projects/location', {
      data: { project_id: projectId, location: B, relocate: true },
    });
    expect(putReloc.ok(), 'el PUT con relocate debe aceptarse: ' + (await putReloc.text())).toBe(true);
    await expect.poll(() => projectStorageById(page, projectId)).toBe(canonicalExpect(B));
    expect(fs.existsSync(fileInA), 'importante.txt sigue en A').toBe(true);
    expect(fs.existsSync(B), 'B sigue sin crearse sola').toBe(false);
  });
});

test.describe('settings: identidad (R11)', () => {
  const RENAMED = `E2E Identidad ${Date.now()}`;

  test('nombre y token se ven en la tarjeta con su explicacion, y el modal repite el mismo token', async ({ page }) => {
    await unlockGate(page);
    await openConexion(page);

    const identity = await (await page.request.get('/api/identity')).json();
    expect(identity.user_id, '/api/identity debe dar did:ed25519:...').toMatch(/^did:ed25519:/);

    const card = page.locator('#identity-card');
    await expect(card).toBeVisible();
    // El nombre visible viene de currentUser (el operador del gate).
    await expect(page.locator('#identity-display-name')).not.toHaveText('---');
    await expect(page.locator('#identity-token')).toHaveValue(identity.user_id);

    // Los DOS textos que R11 pide, no solo el dato.
    await expect(card).toContainText('nombre visible');
    await expect(card).toContainText('NO cambia el token');

    // El modal muestra el MISMO token (readonly) junto al campo de nombre.
    await card.locator('button:has-text("Cambiar nombre")').click();
    const modalToken = page.locator('#profile-identity-token');
    await expect(modalToken).toHaveValue(identity.user_id);
    await expect(modalToken).toHaveAttribute('readonly', '');
    await page.locator('#profile-modal button:has-text("Cancelar")').click();
    await expect(page.locator('#profile-modal')).toBeHidden();
  });

  test('cambiar el nombre visible no cambia el token ni rompe la sesion', async ({ page }) => {
    await unlockGate(page);
    await openConexion(page);

    const tokenBefore = (await (await page.request.get('/api/identity')).json()).user_id;

    // Renombrar por el modal y guardar.
    await page.locator('#identity-card button:has-text("Cambiar nombre")').click();
    await page.fill('#profile-name', RENAMED);
    await page.locator('#profile-modal button:has-text("Guardar")').click();
    await expect(page.locator('#profile-modal')).toBeHidden();
    await expect(page.locator('#identity-display-name')).toHaveText(RENAMED);

    // El token de identidad NO cambia: nombre y DID son ejes distintos.
    const tokenAfter = (await (await page.request.get('/api/identity')).json()).user_id;
    expect(tokenAfter).toBe(tokenBefore);

    // Y la conexion sigue viva: un reload no cae al /gate y la tarjeta conserva
    // el nombre nuevo (la sesion la lleva el JWT por `sub`, no por el nombre).
    await page.reload();
    await expect(page.locator('#dash-projects')).toBeVisible();
    await openConexion(page);
    await expect(page.locator('#identity-display-name')).toHaveText(RENAMED);
  });
});