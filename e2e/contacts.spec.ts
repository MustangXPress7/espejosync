import { test, expect } from '@playwright/test';
import { unlockGate, openConexion, createProjectViaUi } from './helpers';

// Contactos (22.8-02 R4) — 22.12-02 D-18: Configuración>Contactos es lista +
// eliminar. Solo quedan aquí los tests de borrado; la unión hub+proyectos,
// el picker de invitar y el 🔔 viven en la columna Conexiones del dashboard
// (describe 22.12-02 más abajo).

// Ayudas para los tests de columna Conexiones: estado determinista con
// rutas fijas (la base e2e acumula contactos de corridas anteriores).
async function stubConnectionColumn(page, opts: { contact: unknown; shared: unknown; conn: unknown[]; shares?: unknown[] }) {
  await page.route('**/api/contacts', (route) => route.fulfill({ json: [opts.contact] }));
  // OJO: `**/api/contacts*` no alcanza el detalle (el `*` final no cruza
  // `/`): el detalle necesita su propia ruta o pide al backend real.
  await page.route('**/api/contacts/*/shared-projects', (route) => route.fulfill({ json: opts.shared }));
  await page.route('**/api/projects/connections', (route) => route.fulfill({ json: opts.conn }));
  await page.route('**/api/network/peers', (route) => route.fulfill({ json: [] }));
  if (opts.shares !== undefined) {
    await page.route('**/api/network/shares', (route) => route.fulfill({ json: opts.shares }));
  }
}

async function unrouteConnectionColumn(page) {
  await page.unroute('**/api/contacts');
  await page.unroute('**/api/contacts/*/shared-projects');
  await page.unroute('**/api/projects/connections');
  await page.unroute('**/api/network/peers');
  await page.unroute('**/api/network/shares');
}

async function openDashboardTab(page) {
  await page.click('.tab-bar .tab[data-tab="dashboard"]');
  await expect(page.locator('#dash-peers')).toBeVisible({ timeout: 15_000 });
}

test.describe('Contactos R4', () => {
  test.beforeEach(async ({ page }) => {
    await unlockGate(page);
    await openConexion(page);
  });

  test('borrar contacto abre modal con advertencia y no borra sin confirmar', async ({ page }) => {
    await expect(page.locator('#contacts-list')).toBeVisible({ timeout: 15_000 });
    
    const contactCards = page.locator('.contact-card');
    const count = await contactCards.count();
    
    if (count === 0) {
      test.info().annotations.push({ type: 'info', description: 'No contacts available to test delete' });
      return;
    }
    
    const firstCard = contactCards.first();
    const contactName = await firstCard.locator('.contact-name-input').inputValue();
    const contactId = await firstCard.getAttribute('data-contact-id');
    
    // Click delete button
    await firstCard.locator('.contact-delete-btn').click();
    
    // First modal should appear
    const modal1 = page.locator('.modal-content', { hasText: 'Eliminar contacto' });
    await expect(modal1).toBeVisible({ timeout: 5_000 });
    await expect(modal1.locator('button', { hasText: 'Continuar' })).toBeVisible();
    await expect(modal1.locator('button', { hasText: 'Cancelar' })).toBeVisible();
    
    // Click Continue to go to step 2
    await modal1.locator('button', { hasText: 'Continuar' }).click();
    
    // Second modal should appear with warning text
    const modal2 = page.locator('.modal-content', { hasText: 'Confirmar eliminación' });
    await expect(modal2).toBeVisible({ timeout: 5_000 });
    
    // Check warning message mentions cutting connection with ALL shared remote projects
    const warningText = await modal2.locator('.modal-body').textContent();
    expect(warningText).toContain('cortará la conexión con TODOS los proyectos remotos');
    
    // Cancel on step 2 - contact should still exist
    await modal2.locator('button', { hasText: 'Cancelar' }).click();
    await expect(modal2).toBeHidden({ timeout: 2_000 });
    
    // Verify contact still exists, anchored by id: la base acumula contactos de
    // corridas anteriores, asi que el recuento global no prueba nada.
    const cardsAfterCancel = page.locator('.contact-card');
    expect(await cardsAfterCancel.count()).toBe(count);
    expect(await page.locator(`.contact-card[data-contact-id="${contactId}"]`).count()).toBe(1);
    expect(contactName).not.toBe('');
  });

  test('confirmar borrado elimina el contacto', async ({ page }) => {
    await expect(page.locator('#contacts-list')).toBeVisible({ timeout: 15_000 });
    
    const contactCards = page.locator('.contact-card');
    const initialCount = await contactCards.count();
    
    if (initialCount === 0) {
      test.info().annotations.push({ type: 'info', description: 'No contacts available to test delete confirmation' });
      return;
    }
    
    const firstCard = contactCards.first();
    const contactName = await firstCard.locator('.contact-name-input').inputValue();
    const contactId = await firstCard.getAttribute('data-contact-id');
    
    // Click delete button
    await firstCard.locator('.contact-delete-btn').click();
    
    // First modal
    const modal1 = page.locator('.modal-content', { hasText: 'Eliminar contacto' });
    await expect(modal1).toBeVisible({ timeout: 5_000 });
    await modal1.locator('button', { hasText: 'Continuar' }).click();
    
    // Second modal
    const modal2 = page.locator('.modal-content', { hasText: 'Confirmar eliminación' });
    await expect(modal2).toBeVisible({ timeout: 5_000 });
    
    // Confirm deletion
    await modal2.locator('button', { hasText: 'Sí, eliminar' }).click();
    await expect(modal2).toBeHidden({ timeout: 5_000 });
    
    // Wait for toast
    const toast = page.locator('#toast-container .toast', { hasText: 'Contacto eliminado' });
    await expect(toast).toBeVisible({ timeout: 10_000 });
    
    // Verify contact is gone, anchored by id: comprobar que un nombre concreto
    // "ya no esta visible" pasaria aunque el contacto siguiera en la lista.
    await expect(page.locator('.contact-card')).toHaveCount(initialCount - 1);
    expect(await page.locator(`.contact-card[data-contact-id="${contactId}"]`).count()).toBe(0);
    expect(contactName).not.toBe('');
  });
});

test.describe('22.12-02 D-08: invitar general con proyecto elegido después', () => {
  test('la tarjeta ofrece una sola invitación general; el picker no preselecciona y el flujo abre el modal del proyecto elegido', async ({ page }) => {
    // Fuera del describe de R4: monta su propio estado deterministico y no
    // hereda el beforeEach. D-08 sustituye los botones por-proyecto
    // ("Invitar a X", que apuntaban al proyecto no compartido, F-UAT-23)
    // por UNA invitación general a la persona con el proyecto elegido
    // después en un picker sin selección por defecto.
    await unlockGate(page);
    const created = await createProjectViaUi(page);

    // Estado determinista: dos contactos fijos; conexiones y peers reales
    // no aportan nada a este flujo y se fijan vacíos.
    await page.route('**/api/contacts', (route) =>
      route.fulfill({
        json: [
          { id: 9001, remote_user_id: 42, did: 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', display_name: 'Ana Invitable', username: '', tailcat_addr: '', last_seen: null },
          { id: 9002, remote_user_id: 43, did: '', display_name: 'Bob Sin Proyecto', username: '', tailcat_addr: '', last_seen: null },
        ],
      }),
    );
    await page.route('**/api/projects/connections', (route) => route.fulfill({ json: [] }));
    await page.route('**/api/network/peers', (route) => route.fulfill({ json: [] }));

    // La SPA ya monto el dashboard con datos reales; la recargamos con los
    // stubs activos. La recarga puede restaurar la tab del proyecto creado:
    // se vuelve al dashboard de forma explícita.
    await page.reload();
    await page.click('.tab-bar .tab[data-tab="dashboard"]');
    await expect(page.locator('#dash-peers')).toBeVisible({ timeout: 15_000 });

    const anaCard = page.locator('#dash-peers .connection-card[data-contact-id="9001"]');
    const bobCard = page.locator('#dash-peers .connection-card[data-contact-id="9002"]');
    await expect(anaCard).toBeVisible();
    await expect(bobCard).toBeVisible();

    // Una sola invitación general por tarjeta, sin rastro del apunte
    // por-proyecto: ni data-project-id ni textos "Invitar a X".
    const anaInvite = anaCard.locator('[data-action="invite-general"]');
    await expect(anaInvite).toHaveCount(1);
    await expect(anaInvite).toHaveText('Invitar');
    await expect(anaInvite).toHaveAttribute('data-contact-id', '9001');
    await expect(anaCard.locator('[data-action="invite-contact"]')).toHaveCount(0);
    await expect(anaCard.locator('[data-action="invite-connection"]')).toHaveCount(0);
    await expect(bobCard.locator('[data-action="invite-general"]')).toHaveCount(1);

    // El clic abre el picker: persona nombrada, sin proyecto preseleccionado.
    await anaInvite.click();
    const picker = page.locator('#invite-pick-project-modal');
    await expect(picker).toHaveClass(/active/);
    await expect(picker.locator('#invite-pick-person')).toHaveText('Ana Invitable');
    const select = picker.locator('#invite-pick-project');
    await expect(select).toHaveValue('');
    await expect(select.locator('option[value=""]')).toHaveText('Elige un proyecto…');
    // El proyecto real creado arriba está entre las opciones.
    await expect(select.locator(`option[value="${created.projectId}"]`)).toHaveCount(1);

    // Sin elegir proyecto, Continuar avisa y no avanza.
    await picker.locator('button', { hasText: 'Continuar' }).click();
    await expect(page.locator('#toast-container .toast', { hasText: 'Elige un proyecto' })).toBeVisible({ timeout: 5_000 });
    await expect(picker).toHaveClass(/active/);

    // Elegido el proyecto, el flujo reutiliza el modal de invitación
    // existente sobre la tab de ese proyecto, con la persona conocida.
    await select.selectOption(String(created.projectId));
    await picker.locator('button', { hasText: 'Continuar' }).click();
    const inviteModal = page.locator('#invite-project-modal');
    await expect(inviteModal).toHaveClass(/active/, { timeout: 15_000 });
    await expect(page.locator('#invite-project-title')).toHaveText('Invitar a Ana Invitable');
    await expect(page.locator('#invite-known-user')).toHaveValue('42');

    await page.unroute('**/api/contacts');
    await page.unroute('**/api/projects/connections');
    await page.unroute('**/api/network/peers');
  });
});

test.describe('22.12-02 D-05/D-18: tarjeta única en Conexiones', () => {
  const HUB_DID = 'did:ed25519:ABCDEF1234567890abcdef1234567890abcd';
  const HUB_CONTACT = {
    id: 9401,
    remote_user_id: 44,
    did: HUB_DID,
    display_name: 'Elena Hub',
    username: 'elena',
    tailcat_addr: 'tc://elena:9091',
    server_url: 'https://elena.tailcat',
    verified_at: '',
    last_seen: new Date().toISOString(),
  };
  const HUB_SHARED = {
    their_projects_where_i_collaborate: [{ id: 2001, name: 'Origen', last_ping_at: new Date().toISOString() }],
    my_projects_where_they_collaborate: [{ id: 1001, name: 'Base', last_ping_at: null }],
  };
  const HUB_CONN = [
    {
      user_id: 44,
      display_name: 'Elena Hub',
      username: 'elena',
      origin_projects: [{ id: 2001, name: 'Origen' }],
      targets: [{ id: 1001, name: 'Base' }],
      last_activity: new Date().toISOString(),
    },
  ];
  const HUB_SHARES = [
    { id: 501, project_name: 'Docu', from_name: 'Elena Hub', folder_path: '/', status: 'pending' },
  ];

  test('la tarjeta muestra hub union (DID, tunel, presencia, estado) mas compartidos de ambos lados', async ({ page }) => {
    await unlockGate(page);
    await stubConnectionColumn(page, { contact: HUB_CONTACT, shared: HUB_SHARED, conn: HUB_CONN });
    await page.reload();
    await openDashboardTab(page);

    const card = page.locator('#dash-peers .connection-card[data-contact-id="9401"]');
    await expect(card).toBeVisible();

    // Hub unión: DID acortada con el valor completo en el título, túnel en
    // ambas formas, orígenes/destinos del hub y estado sin verificar.
    const hub = card.locator('.contact-hub');
    await expect(hub).toBeVisible({ timeout: 10_000 });
    await expect(hub.locator('code').first()).toContainText('…');
    await expect(hub.locator('code').first()).toHaveAttribute('title', HUB_DID);
    await expect(hub).toContainText('Colabora en: Origen');
    await expect(hub).toContainText('Invitable a: Base');
    await expect(hub).toContainText('https://elena.tailcat');
    await expect(hub).toContainText('tc://elena:9091');
    await expect(hub).toContainText('sin verificar');

    // Proyectos compartidos de ambos lados, pintados inline (sin desplegable).
    const shared = card.locator('.contact-shared-projects');
    await expect(shared).toBeVisible();
    await expect(shared.locator('.shared-projects-section-title', { hasText: 'Sus proyectos donde colaboro' })).toBeVisible();
    await expect(shared.locator('.shared-projects-section-title', { hasText: 'Mis proyectos donde colabora' })).toBeVisible();
    await expect(shared).toContainText('Origen');
    await expect(shared).toContainText('Base');

    await unrouteConnectionColumn(page);
  });

  test('estado activo/última conexión deriva de LastPingAt con umbral nombrado', async ({ page }) => {
    await unlockGate(page);
    await stubConnectionColumn(page, { contact: HUB_CONTACT, shared: HUB_SHARED, conn: HUB_CONN });
    await page.reload();
    await openDashboardTab(page);

    const card = page.locator('#dash-peers .connection-card[data-contact-id="9401"]');
    await expect(card).toBeVisible();

    const statusElements = card.locator('.shared-project-status');
    const statusCount = await statusElements.count();
    expect(statusCount).toBeGreaterThan(0);
    for (let i = 0; i < statusCount; i++) {
      const status = statusElements.nth(i);
      const text = await status.textContent();
      // Status should be one of: "activo ahora", "hace X min", "hace X h", "hace X d", "Sin datos"
      expect(text?.trim()).toMatch(/^(activo ahora|hace \d+ (min|h|d)|Sin datos)$/);

      // If active, should have active class
      if (text?.includes('activo ahora')) {
        await expect(status).toHaveClass(/active/);
      }
    }

    await unrouteConnectionColumn(page);
  });

  test('contacto verificado muestra verificado y no sin verificar', async ({ page }) => {
    await unlockGate(page);
    await stubConnectionColumn(page, {
      contact: { ...HUB_CONTACT, verified_at: '2026-10-12T10:00:00Z' },
      shared: { their_projects_where_i_collaborate: [], my_projects_where_they_collaborate: [] },
      conn: [],
    });
    await page.reload();
    await openDashboardTab(page);

    const card = page.locator('#dash-peers .connection-card[data-contact-id="9401"]');
    await expect(card).toBeVisible();
    await expect(card.locator('.contact-hub')).toContainText('verificado');
    await expect(card.locator('.contact-hub')).not.toContainText('sin verificar');

    await unrouteConnectionColumn(page);
  });

  test('invitaciones pendientes de la columna ofrecen Aceptar/Rechazar', async ({ page }) => {
    await unlockGate(page);
    await stubConnectionColumn(page, { contact: HUB_CONTACT, shared: HUB_SHARED, conn: HUB_CONN, shares: HUB_SHARES });
    await page.reload();
    await openDashboardTab(page);

    const card = page.locator('#dash-peers .connection-card[data-contact-id="9401"]');
    await expect(card).toBeVisible();

    // 22.12-02 D-18: el aceptar/rechazar vive en la columna Conexiones como
    // entrada global (el desplegable por-contacto se retiró con el recorte).
    const pending = page.locator('#dash-peers .conexiones-pending-entry');
    await expect(pending).toContainText('Invitaciones pendientes (1)');
    await expect(pending.locator('[data-testid="accept-share-btn"]')).toHaveCount(1);
    await expect(pending.locator('[data-testid="reject-share-btn"]')).toHaveCount(1);

    await unrouteConnectionColumn(page);
  });
});

test.describe('22.11-05 D-16: peer LAN ofrece anadir como contacto', () => {
  const PEER_KNOWN_DID = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
  const PEER_NEW_DID = 'did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB';

  test('DID conocido cruza solo (En contactos); DID nuevo ofrece anadir y un DID roto se rechaza sin guardar', async ({ page }) => {
    await unlockGate(page);
    const now = new Date().toISOString();
    await page.route('**/api/network/peers', (route) =>
      route.fulfill({
        json: [
          { hostname: 'PC-Conocido', ip: '192.168.1.61', port: 9091, version: 'test', last_seen: now, did: PEER_KNOWN_DID },
          { hostname: 'PC-Nuevo', ip: '192.168.1.62', port: 9091, version: 'test', last_seen: now, did: PEER_NEW_DID },
          { hostname: 'PC-SinDID', ip: '192.168.1.63', port: 9091, version: 'test', last_seen: now },
        ],
      }),
    );
    await page.route('**/api/contacts', (route) =>
      route.fulfill({
        json: [{ id: 9501, remote_user_id: -9501, did: PEER_KNOWN_DID, display_name: 'Conocido', username: '', tailcat_addr: '', last_seen: null }],
      }),
    );
    await page.reload();
    await expect(page.locator('#dash-peers')).toBeVisible({ timeout: 15_000 });

    const peers = page.locator('#dash-peers .dash-card');
    await expect(peers).toHaveCount(3);

    // Auto-cross por DID: el conocido ya es contacto, sin boton de anadir.
    const knownRow = peers.filter({ hasText: 'PC-Conocido' });
    await expect(knownRow).toContainText('En contactos');
    await expect(knownRow.locator('button:has-text("Añadir como contacto")')).toHaveCount(0);

    // DID nuevo: ofrece anadir. El DID es inventado (firma invalida), asi que
    // la confirmacion cripto lo rechaza con error y no se guarda nada.
    const newRow = peers.filter({ hasText: 'PC-Nuevo' });
    const addBtn = newRow.locator('button:has-text("Añadir como contacto")');
    await expect(addBtn).toHaveCount(1);
    await addBtn.click();
    await expect(page.locator('#toast-container .toast.toast-error, #toast-container .toast-error, #toast-container .toast')).toContainText(/inválido|Token de identidad/i, { timeout: 10_000 });

    // Sin DID: ni ofrece ni marca.
    const noDidRow = peers.filter({ hasText: 'PC-SinDID' });
    await expect(noDidRow.locator('button:has-text("Añadir como contacto")')).toHaveCount(0);
    await expect(noDidRow).not.toContainText('En contactos');

    await page.unroute('**/api/network/peers');
    await page.unroute('**/api/contacts');
  });
});
test.describe('22.12-02 D-18: el boton 🔔 vive en la tarjeta de Conexiones', () => {
  test('el boton 🔔 abre el panel de alertas filtrado a ese contacto', async ({ page }) => {
    // Fuera del describe de R4: monta su propio estado deterministico con
    // rutas fijas, como el test de invitar (la base e2e acumula contactos).
    // 22.12-02 D-18: Configuración>Contactos es lista + eliminar — el 🔔
    // vive en la tarjeta de la columna Conexiones del dashboard.
    await unlockGate(page);

    // El log existente ya identifica el actor: activity.user_id es el id en el
    // server del dueno, el mismo campo que contacts.remote_user_id (ver el
    // JOIN de GetActivityCategory). El frontend filtra con ese par, sin ruta
    // nueva de backend ni datos inventados.
    await page.route('**/api/contacts', (route) =>
      route.fulfill({
        json: [
          { id: 9101, remote_user_id: 77, display_name: 'Carla Activa', username: 'carla', tailcat_addr: '', last_seen: null },
          { id: 9102, remote_user_id: 78, display_name: 'Dan Inactivo', username: 'dan', tailcat_addr: '', last_seen: null },
        ],
      }),
    );
    await page.route('**/api/contacts/*/shared-projects', (route) =>
      route.fulfill({ json: { their_projects_where_i_collaborate: [], my_projects_where_they_collaborate: [] } }),
    );
    await page.route('**/api/projects/connections', (route) => route.fulfill({ json: [] }));
    await page.route('**/api/network/peers', (route) => route.fulfill({ json: [] }));
    await page.route('**/api/activity*', (route) =>
      route.fulfill({
        json: {
          activities: [
            { id: 1, user_id: 77, username: 'carla', display_name: 'Carla Activa', action: 'upload', path: 'docs/a.txt', details: '', created_at: '2026-10-06T10:00:00Z', is_new: true },
            { id: 2, user_id: 78, username: 'dan', display_name: 'Dan Inactivo', action: 'mkdir', path: 'carpeta/', details: '', created_at: '2026-10-06T09:00:00Z', is_new: false },
            { id: 3, user_id: 99, username: 'otro', display_name: '', action: 'delete', path: 'otro.txt', details: '', created_at: '2026-10-06T08:00:00Z', is_new: false },
          ],
          unread: 1,
        },
      }),
    );

    await page.reload();
    await openDashboardTab(page);

    const carlaCard = page.locator('#dash-peers .connection-card[data-contact-id="9101"]');
    await expect(carlaCard).toBeVisible();
    const alertsBtn = carlaCard.locator('.contact-alerts-btn');
    await expect(alertsBtn).toHaveCount(1);

    // Clic abre el panel flotante con el titulo scoped a Carla y solo sus
    // entradas (user_id 77); las de Dan (78) y el tercero (99) se filtran.
    await alertsBtn.click();
    const panel = page.locator('#alerts-panel');
    await expect(panel).toBeVisible();
    await expect(panel.locator('#alerts-panel-title')).toHaveText('Actividad de Carla Activa');
    await expect(panel.locator('.activity-item')).toHaveCount(1);
    await expect(panel.locator('.activity-item')).toContainText('Carla Activa');
    await expect(panel.locator('.activity-item', { hasText: 'Dan Inactivo' })).toHaveCount(0);
    await expect(panel.locator('.activity-item', { hasText: 'otro.txt' })).toHaveCount(0);

    // Cerrar restaura el titulo generico para la proxima apertura global.
    await panel.locator('button[onclick="closeAlertsPanel()"]').click();
    await expect(panel).toBeHidden();
    await expect(panel.locator('#alerts-panel-title')).toHaveText('Alertas');

    await page.unroute('**/api/contacts');
    await page.unroute('**/api/contacts/*/shared-projects');
    await page.unroute('**/api/projects/connections');
    await page.unroute('**/api/network/peers');
    await page.unroute('**/api/activity*');
  });
});

test.describe('22.12-02 D-18: Contactos recortado a lista+eliminar', () => {
  test('la tab muestra nombre y papelera por contacto, sin ninguna acción operativa', async ({ page }) => {
    await unlockGate(page);
    await page.route('**/api/contacts', (route) =>
      route.fulfill({
        json: [
          { id: 9201, remote_user_id: 81, did: 'did:ed25519:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC', display_name: 'Eva Lista', username: '', tailcat_addr: 'tc://eva:9091', server_url: 'https://eva.tailcat', verified_at: '', last_seen: null },
          { id: 9202, remote_user_id: 82, did: '', display_name: 'operator', username: 'operator', tailcat_addr: '', server_url: '', verified_at: '', last_seen: null },
        ],
      }),
    );
    await page.reload();
    await openConexion(page);
    await expect(page.locator('#contacts-list')).toBeVisible({ timeout: 15_000 });

    const cards = page.locator('#contacts-list .contact-card');
    await expect(cards).toHaveCount(2);

    for (const id of ['9201', '9202']) {
      const card = page.locator(`#contacts-list .contact-card[data-contact-id="${id}"]`);
      // Lista: el nombre visible. Ni siquiera un nombre-máquina se pinta:
      // sin DID cae a "Usuario N", nunca a "operator".
      await expect(card.locator('.contact-name-input')).toHaveCount(1);
      // Eliminar: la única acción.
      await expect(card.locator('.contact-delete-btn')).toHaveCount(1);
      // Nada operativo: ni invitar, ni hub, ni desplegable, ni renombrar,
      // ni alertas, ni proyectos.
      await expect(card.locator('[data-action="invite-general"]')).toHaveCount(0);
      await expect(card.locator('.contact-invite-row')).toHaveCount(0);
      await expect(card.locator('.contact-alerts-btn')).toHaveCount(0);
      await expect(card.locator('.contact-edit-btn')).toHaveCount(0);
      await expect(card.locator('.contact-save-btns')).toHaveCount(0);
      await expect(card.locator('.contact-shared-projects-wrap')).toHaveCount(0);
      await expect(card.locator('.contact-hub')).toHaveCount(0);
      await expect(card.locator('.contact-identity')).toHaveCount(0);
      await expect(card.locator('.contact-expand-icon')).toHaveCount(0);
      // La cabecera ya no es un botón expandible.
      await expect(card.locator('.contact-header[onclick]')).toHaveCount(0);
      await expect(card.locator('.contact-header[role="button"]')).toHaveCount(0);
    }

    // El nombre-máquina no se pinta ni en la lista recortada.
    await expect(page.locator('#contacts-list .contact-card[data-contact-id="9202"] .contact-name-input')).toHaveValue('Usuario 82');
    await expect(page.locator('#contacts-list')).not.toContainText('operator');

    await page.unroute('**/api/contacts');
  });
});