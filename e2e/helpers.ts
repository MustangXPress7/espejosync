import { expect, type Page } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';

export const PASSWORD = 'test1234';
export const OPERATOR_NAME = 'E2E Operador';

/**
 * Desbloquea el gate: hace setup si es la primera ejecucion (DB sin
 * configurar) o login con la contrasena maestra en caso contrario.
 *
 * La forma de la pagina se decide por el DOM, no por `/api/gate/status`. Con
 * varios tests en paralelo todas las entradas leen `configured:false` a la vez
 * y solo una gana el POST de setup; las demas reciben 409 y se quedan clavadas
 * en el formulario de setup, porque gate.html no cae al formulario de login
 * tras un setup fallido. Mirando que formulario monto cada entrada, la perdedora
 * entra por login sin tocar el backend.
 */
export async function unlockGate(page: Page) {
  await page.goto('/gate');

  const setupPassword = page.locator('#setup-password');
  const loginPassword = page.locator('#login-password');

  // Ambos formularios existen siempre en el DOM; gate.html muestra uno y oculta
  // el otro con `style.display`. Hay que esperar al FORM visible — usar
  // `#setup-password.or(#login-password)` no vale, porque `.first()` elige el
  // primero en orden de DOM, no el visible, y siempre gana el oculto.
  await page.waitForFunction(
    () =>
      ['setup-form', 'login-form'].some((id) => {
        const el = document.getElementById(id);
        return !!el && getComputedStyle(el).display !== 'none';
      }),
    undefined,
    { timeout: 15_000 },
  );

  if (await setupPassword.isVisible()) {
    await setupPassword.fill(PASSWORD);
    await page.fill('#setup-confirm', PASSWORD);
    await page.fill('#setup-name', OPERATOR_NAME);
    await page.click('#setup-form button[type="submit"]');

    // O bien hemos ganado y navega a '/', o bien el gate cae al formulario de
    // login porque otra entrada se llevo el setup.
    await page.waitForFunction(
      () => {
        if (!location.pathname.includes('/gate')) return true;
        const f = document.getElementById('login-form');
        return !!f && getComputedStyle(f).display !== 'none';
      },
      undefined,
      { timeout: 15_000 },
    );
  }

  if (new URL(page.url()).pathname.includes('/gate')) {
    await loginPassword.fill(PASSWORD);
    await page.click('#login-form button[type="submit"]');
  }

  // Tras setup/validate el backend redirige al dashboard.
  await page.waitForURL((u) => !u.pathname.includes('/gate'), { timeout: 15_000 });
  // El dashboard es la tab activa por defecto y monta la columna de proyectos.
  // OJO: la columna se llama `#dash-projects` (index.html), no `#projects-grid` —
  // ese id pertenece a `renderProjects()`/`loadProjects()`, un path legacy sin
  // call site que reventaba con TypeError al hacer `grid.innerHTML`.
  await expect(page.locator('#dash-projects')).toBeVisible();
}

/**
 * Abre el dropdown "+ Nuevo" del topbar y lanza el modal de crear proyecto.
 *
 * Es idempotente a proposito: `createProjectViaUi()` ya la llama por su cuenta,
 * asi que un test que la invoque para asertar el modal antes de crear el
 * proyecto (p.ej. el caso movil de nav.spec.ts) no debe acabar con el overlay
 * del modal bloqueando el boton "+ Nuevo" en el segundo intento.
 *
 * Desde el refactor de navegacion a tabs (Phase 22.7) no existe la entrada
 * `.nav-item[data-page="projects"]`: los proyectos viven en el Dashboard y
 * se abren como tabs (`project-<id>`), no como paginas anidadas.
 */
export async function openCreateProjectModal(page: Page) {
  const modal = page.locator('#create-project-modal');
  if (await modal.isVisible()) return;

  const toggle = page.locator('#new-project-dropdown > button.tab-action-btn.primary');
  await expect(toggle).toBeVisible();
  await toggle.click();

  // `toggleDropdown` quita la clase `hidden`; hay que esperar a ese cambio en vez
  // de clicar el item a ciegas. El menu ademas entra con `animation: fadeIn
  // 0.12s`, asi que el primer bounding box sale desplazado ~1px.
  await page.waitForFunction(
    () => {
      const m = document.getElementById('new-project-menu');
      return !!m && !m.classList.contains('hidden');
    },
    undefined,
    { timeout: 5_000 },
  );

  await page.click('#new-project-menu .dropdown-item:text-is("Crear proyecto")');
  await expect(modal).toBeVisible();
}

export interface CreatedProject {
  projectName: string;
  storagePath: string;
  projectId: number;
  /** `project-<id>` — prefijo de todos los ids del panel de detalle. */
  tabId: string;
  /** `pd-file-input-<tabId>` — input de subida de ficheros del panel. */
  fileInputId: string;
}

/**
 * Crea un proyecto por la UI y abre su tab de detalle.
 *
 * El panel de detalle ya no es `#page-project-detail`: es un tab-content
 *generated en runtime con id `tab-content-project-<id>`, y sus controles
 * llevan el prefijo `pd-` parametrizado por tabId (`#pd-name-<tabId>`,
 * `#pd-btn-invite-<tabId>`, ...).
 */
export async function createProjectViaUi(page: Page, name?: string): Promise<CreatedProject> {
  const projectName = name ?? `e2e-proj-${Date.now()}`;
  const storagePath = path.join(os.tmpdir(), 'espejosync-e2e', projectName);
  // 22.11-01 (D-10): the create save path rejects nonexistent locations
  // server-side (no auto-create). Pre-create so the UI flow keeps working.
  fs.mkdirSync(storagePath, { recursive: true });

  await openCreateProjectModal(page);
  await page.fill('#project-name', projectName);
  await page.fill('#project-storage', storagePath);
  await page.click('[data-testid="create-project-btn"]');

  // El card vive en la columna de proyectos del dashboard como `.dash-card`
  // (no `.project-card`, que solo existe en la vista expandida "Ver todos")
  // y su onclick es `openProjectTab(id, name)`.
  const card = page.locator('#dash-projects .dash-card', { hasText: projectName }).first();
  await expect(card).toBeVisible();
  // Con la DB compartida y muchas ejecuciones, la lista de proyectos propios es
  // larga: la tarjeta nueva cuelga al final del scroll interno (.dash-column-body)
  // y su centro puede quedar bajo la topbar sticky cuando Playwright hace scroll
  // minimo. Centrarla (block:'center') deja el centro de la tarjeta libre y el
  // click no intercepta nada.
  await card.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await card.click();

  // El id real solo se conoce por API (el card no lo expone en el DOM).
  const projects = await (await page.request.get('/api/projects')).json();
  const created = (projects as Array<{ name: string; id: number }>).find(
    (p) => p.name === projectName,
  );
  expect(created, 'el proyecto creado debe listarse en /api/projects').toBeTruthy();

  const tabId = `project-${created!.id}`;
  await expect(page.locator(`#pd-name-${tabId}`)).toHaveText(projectName);

  return {
    projectName,
    storagePath,
    projectId: created!.id,
    tabId,
    /** Input de subida del panel: `#pd-file-input-<tabId>` (getTabEl lo resuelve asi). */
    fileInputId: `pd-file-input-${tabId}`,
  };
}

/**
 * Abre la tab Conexion y espera a que su DOM este pintado.
 *
 * El boton de Conexion esta en `.tab-actions` (no en `.tab-bar`). `loadNetwork()`
 * solo se invoca al activar la tab (`loadTabData`), asi que abrir la tab es
 * obligatorio antes de afirmar sobre su contenido.
 */
export async function openConexion(page: Page) {
  await page.click('.tab-actions button[title="Configuración"]');
  const conexion = page.locator('[data-tab-content="conexion"]');
  await expect(conexion).toBeVisible();
  // loadNetwork() es async y pinta el aviso tras su fetch; sin esta espera el
  // notice puede seguir en `hidden` y el test seria flaky.
  await expect(page.locator('#readiness-checks')).toBeVisible();
  return conexion;
}

/**
 * Abre el `<details>` "Configuracion avanzada" de la tab Conexion.
 *
 * Un `<details>` cerrado oculta sus hijos sin sacarlos del DOM, asi que abrirlo
 * es obligatorio antes de interactuar con controles internos.
 *
 * La guarda de `.open` lo hace idempotente: evita alternar el desplegable si ya
 * estaba abierto.
 */
export async function openAdvanced(page: Page) {
  const details = page.locator('details.dash-activity-toggle');
  await expect(details).toHaveCount(1);
  if (!(await details.evaluate((d) => (d as HTMLDetailsElement).open))) {
    await details.locator('summary').click();
  }
  await expect(details).toHaveJSProperty('open', true);
}
