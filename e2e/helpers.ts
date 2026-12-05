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

  await page.click('#new-project-menu .dropdown-item:text-is("proyecto")');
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
 * Activa la tab Conexion y espera a que su DOM este pintado.
 *
 * POR QUE VIVE AQUI Y NO EN CADA SPEC
 *
 * Esta precondicion estaba triplicada: identica, byte a byte, en `readiness.spec.ts:24` y
 * `wizard.spec.ts:44`, y ademas reimplementada en linea en otros dos sitios. Copiada a mano,
 * cada copia es una occasion para que una se quede atras. Ya lo estaba: la de `readiness.spec.ts`
 * lleva un comentario que explica por que hace falta el `expect` de `#lan-mode-notice`, y la de
 * `wizard.spec.ts` es la misma cosa sin el comentario. Si alguien arregla una y no la otra, la
 * diferencia no se ve en un review ni aparece hasta que un test se pone rojo por un motivo que
 * nadie encuentra. Ventana #56 de .planning/WINDOWS.md.
 *
 * QUE HACE Y POR QUE CADA PARTE ES OBLIGATORIA
 *
 * El boton NO esta en `.tab-bar`: `.tab-bar` solo monta Dashboard, y el boton de
 * Conexion esta en `.tab-actions`. Y `loadNetwork()` — lo que deriva el estado de Solo Modo LAN,
 * el aviso de hostname y los badges de TLS — solo se invoca al ACTIVAR la tab (`loadTabData`,
 * app.js L305-317). Sin esto, `#lan-mode-notice` sigue en `hidden` y el fallo aparece como si
 * el producto estuviera roto.
 */
export async function openConexion(page: Page) {
  await page.click('.tab-actions button[title="Configuración"]');
  const conexion = page.locator('[data-tab-content="conexion"]');
  await expect(conexion).toBeVisible();
  // loadNetwork() es async y pinta el aviso tras su fetch; sin esta espera el
  // notice puede seguir en `hidden` y el test seria flaky.
  await expect(page.locator('#lan-mode-notice')).toBeVisible();
  return conexion;
}

/**
 * Abre el `<details>` "Configuracion avanzada" de la tab Conexion.
 *
 * `#tunnel-provider`, `#btn-cf-assist` y los bloques FRP/Pangolin viven dentro
 * (index.html L337-522). Un `<details>` cerrado esconde sus hijos sin sacarlos del DOM: un
 * `toBeVisible()` sin abrirlo devuelve false POR EL MOTIVO EQUIVOCADO, y un `isVisible()` da
 * false igual. Por eso esto va antes de tocar nada de dentro.
 *
 * La lectura de `.open` antes de hacer clic es lo que hace el helper idempotente. Sin ella, un
 * `click()` incondicional sobre el `summary` alterna el desplegable: quien venga despues de un
 * `openConexion` que ya lo abrio se lo queda cerrado y falla sin explicacion. Eso ya estaba
 * escrito a mano en `readiness.spec.ts:361` SIN la guarda.
 */
export async function openAdvanced(page: Page) {
  const details = page.locator('details.dash-activity-toggle');
  await expect(details).toHaveCount(1);
  if (!(await details.evaluate((d) => (d as HTMLDetailsElement).open))) {
    await details.locator('summary').click();
  }
  await expect(details).toHaveJSProperty('open', true);
}

/**
 * Deja el proveedor de tunel en un valor concreto y comprueba que su bloque queda visible.
 *
 * POR QUE EXISTE, Y POR QUE NO ES COSMETICO
 *
 * `applyTunnelProviderUI` (app.js) esconde los TRES bloques de proveedor y solo
 * muestra el que corresponde al valor de `#tunnel-provider`. `#btn-cf-assist` vive
 * DENTRO de `#tunnel-cloudflared` (index.html:412, dentro del bloque que abre en
 * :337), de modo que ese boton solo es clicable si el proveedor es `cloudflared`.
 *
 * O sea que la visibilidad de ese control depende del estado del SERVIDOR, no de
 * la pagina. Y el harness comparte una sola DB entre specs y entre ejecuciones
 * (playwright.config.ts:16-19), asi que un test que asuma `cloudflared` sin
 * establecerlo hereda lo que dejo el anterior.
 *
 * MEDIDO: una corrida de la suite completa fallo ahi con un timeout de 60 s
 * diciendo "element is not visible" para ese boton, mientras el mismo test en
 * aislamiento pasaba en 2.1 s. El mensaje no mencionaba el proveedor, que era
 * justo la causa. No se pudo atribuir a ningun cambio concreto — no se reprodujo
 * de forma aislada — asi que lo que se corrige es la dependencia: el test fija
 * su precondicion y, si algo la rompe, el fallo lo dice nombrando al culpable.
 *
 * El cambio se hace por el mismo camino que un usuario: el `change` nativo del
 * select, que dispara `onTunnelProviderChange` y su POST. No se escribe
 * `select.value` a mano porque esa via no dispara el onchange, que es el mismo
 * descuido que hacia que el dialogo de Solo Modo LAN perdiera la eleccion del
 * usuario (app.js, `gotoGatewayConfigurator`).
 */
export async function ensureTunnelProvider(
  page: Page,
  provider: 'cloudflared' | 'frp' | 'pangolin',
) {
  // PRIMERO el desplegable, y esto no es opcional.
  //
  // `#tunnel-provider` esta en index.html:387, FUERA de los tres bloques de proveedor
  // (`#tunnel-cloudflared` :394, `#tunnel-frp` :441, `#tunnel-pangolin` :456) pero DENTRO
  // del `<details class="dash-activity-toggle">` que abre en :337 y arranca CERRADO.
  //
  // Mi primera version de este helper afirmaba `expect(select).toBeVisible()` antes de abrir
  // nada, y fallaba con "Received: hidden" al primer uso — un error mio de orden, no un
  // defecto del producto. Un `<details>` cerrado esconde todo lo que lleva dentro, incluido
  // el select, y `toBeVisible()` mide|display| computado, no existencia.
  await openAdvanced(page);

  const select = page.locator('#tunnel-provider');
  await expect(select).toBeVisible();

  if ((await select.inputValue()) !== provider) {
    await select.selectOption(provider);
  }

  // Se comprueba SOBREVIVIENDO a un refresco de estado de red, no justo despues
  // del select. Ese refresco corre cada 10 s (app.js L6707-6711) y es quien vuelve
  // a pintar los bloques, asi que afirmar en el instante siguiente al cambio mide
  // un estado que todavia no es el que se quedara.
  await expect
    .poll(
      async () => {
        const valor = await select.inputValue();
        const visible = await page
          .locator(`#tunnel-${provider}`)
          .evaluate((el) => getComputedStyle(el).display !== 'none')
          .catch(() => false);
        return valor === provider && visible;
      },
      {
        timeout: 12_000,
        message: `el proveedor deberia quedar en "${provider}" con su bloque visible tras el refresco`,
      },
    )
    .toBe(true);
}
