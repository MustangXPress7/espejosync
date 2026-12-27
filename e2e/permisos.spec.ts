import { test, expect } from '@playwright/test';
import { unlockGate, createProjectViaUi } from './helpers';

// Cierra las ventanas 23 y 27 del registro WINDOWS.md (phase 22), que arrastraba
// items de UAT sin verificar de permisos y gestion.

// ---------------------------------------------------------------------------
// Ventana 23 (phase 22 / 22-UAT VALIDATION): un display_name hostil se pinta
// como texto literal, no como HTML.
// ---------------------------------------------------------------------------

/**
 * Payload de XSS para el display_name.
 *
 * `validateDisplayName` (internal/db/sqlite.go L892) recorta, acota a 64 runes y
 * prohibe `/`, `\`, NUL y caracteres de control. No dice nada de marcado.
 *
 * OJO con el choix del payload: `<script>alert(1)</script>` lo rechaza la
 * validacion DEL SERVIDOR, pero solo por el `/` de la etiqueta de cierre — no
 * porque filtre marcado. Un `<img src=x onerror=...>` no lleva ninguna barra y
 * pasa entero a la base de datos. Osea que el servidor no es la barrera que
 * protege aqui: lo que protege es el escapado del cliente, y eso es justo lo que
 * este test mide. Por eso el payload es sin barras.
 */
const XSS_NAME = `<img src=x onerror=alert('xss-name')>`;

/**
 * access hostil. El `access` nunca se interpola crudo: la sidebar de miembros
 * deriva una etiqueta de el (`Propietario` / `Colaborador`; 22.8-03 R7 elimino
 * la distincion "Lectura y escritura / Solo lectura"), asi que el truth aqui es
 * que un valor con markup no aparece nunca en el DOM, ni siquiera como texto.
 */
const XSS_ACCESS = `<img src=x onerror=alert('xss-access')>`;

test('permisos: display_name y access con markup se renderizan como texto literal en la lista de miembros', async ({ page }) => {
  await unlockGate(page);
  const { projectId, tabId } = await createProjectViaUi(page);

  // Si el payload se ejecutara, esto saltaria. Se registra ANTES de sembrar para
  // que un alert temprano tambien se detecte.
  let dialogMessage: string | null = null;
  page.on('dialog', async (d) => {
    dialogMessage = d.message();
    await d.dismiss();
  });

  // Token de invitacion por API: el camino que usa el propio modal, sin el ruido
  // de la UI. `handleCreate` (internal/server/projects.go L538) solo exige ser
  // owner del proyecto.
  const invite = await page.request.post('/api/projects/invites', {
    data: { project_id: projectId, folder_path: '/', access: XSS_ACCESS, expires_days: 1 },
  });
  expect(invite.ok(), `crear invitacion: ${invite.status()}`).toBe(true);
  const inviteBody = (await invite.json()) as { token?: string };
  expect(inviteBody.token, 'la invitacion debe traer token').toBeTruthy();

  // Unirse es lo que materializa al colaborador con ese display_name: el join
  // llama a EnsureCollaboratorUser + AddProjectMember y luego guarda el nombre
  // que le pasamos tal cual (projects.go L794).
  //
  // OJO con las rutas, son dos y en singular:
  //   GET  /api/project/join?token=...       -> previsualiza el token (L718)
  //   POST /api/project/join/accept {token, display_name} -> acepta (L751)
  // El accept es el unico que acepta display_name, y sin gateMW porque los
  // endpoints de join son publicos y se autentican por el token.
  const preview = await page.request.get(`/api/project/join?token=${encodeURIComponent(inviteBody.token!)}`);
  expect(preview.ok(), `el token deberia validar: ${preview.status()}`).toBe(true);

  const accept = await page.request.post('/api/project/join/accept', {
    data: { token: inviteBody.token, display_name: XSS_NAME },
  });
  expect(
    accept.ok(),
    `el join deberia aceptar el display_name (validateDisplayName no filtra marcado): ${accept.status()} ${await accept.text()}`,
  ).toBe(true);

  // El servidor guardo el payload tal cual: esto es lo que hay que defender en el
  // cliente, asi que se comprueba antes de abrir la vista.
  const members = (await (
    await page.request.get(`/api/projects/members?project_id=${projectId}`)
  ).json()) as Array<{ user_id: number; display_name?: string; access?: string }>;
  const collaborator = members.find((m) => m.display_name === XSS_NAME);
  expect(collaborator, 'el miembro sembrado debe estar en la lista con el nombre crudo').toBeTruthy();

  // ---- Vista del owner: la sidebar de miembros ----
  // 22.8-03 R6: los miembros viven en la sidebar del proyecto, no en un modal.
  // loadMembersSidebar (app.js) la pinta al abrir la tab del proyecto. El join
  // de arriba llegó DESPUES de abrir esa tab, asi que la sidebar aun no lo ve:
  // se recarga la pagina y la tab se restaura (saveTabs/loadTabs) con un fetch
  // fresco de miembros, que es el camino real de "el owner reabre y ve al
  // colaborador". El modal anterior se reabria a mano y refrescaba: la sidebar
  // no tiene ese trigger, y un refresh por reload es lo que medimos.
  await page.reload();
  // La sesion persiste (mismo contexto de navegador): el reload no vuelve al
  // gate. El arranque restaura la tab del proyecto (saveTabs/loadTabs) y
  // loadProjectTabData llama a loadMembersSidebar, que hace el fetch fresco
  // con el colaborador ya dentro.
  const membersSidebar = page.locator(`#pd-members-${tabId}`);
  await expect(membersSidebar).toBeVisible();

  // OJO al anclar por texto: la sidebar pinta el mismo display_name en VARIOS
  // sitios y todos repiten `class="member-row"` sin una clase propia que los
  // distinga:
  //   1. la fila del miembro (app.js), con botones force-sync / revoke
  //   2. el rastro "usada por <nombre>" de la invitacion
  //   3. el hub "Conexiones viables", que lista usuarios de OTROS proyectos
  //      del mismo owner con `display_name` identico
  // El (3) aparece porque la base de datos de e2e es compartida entre corridas:
  // el colaborador sembrado por corridas previas sigue siendo miembro de otro
  // proyecto del mismo owner, y por tanto aparece aqui. Anclar por texto daria
  // "varias filas" y no distinguiria una inyeccion de un nombre legitimo, asi
  // que la fila se ancla por `user_id`, que es lo que la distingue de verdad.
  const row = membersSidebar.locator('.member-row', { has: page.locator(`[data-user-id="${collaborator!.user_id}"]`) });
  await expect(row).toHaveCount(1);

  // 1. El nombre se ve literal, con los angle brackets parte del texto.
  await expect(row.locator('.member-name')).toContainText(XSS_NAME);

  // 2. No se inyectó ningun elemento: cero <script> y cero <img> bajo la fila.
  await expect(row.locator('script')).toHaveCount(0);
  await expect(row.locator('img')).toHaveCount(0);

  // 3. La inicial del avatar no puede inyectar nada. Se deriva del nombre YA
  // escapado (`displayName.charAt(0)` sobre el resultado de escapeHtml), asi que
  // para este payload sale "&" y no "<": se afirma que es un unico caracter
  // inocuo en lugar de codificar a mano el valor.
  const initial = (await row.locator('.member-avatar').textContent()) ?? '';
  expect(initial.trim().length, `la inicial deberia ser un unico caracter, vino "${initial}"`).toBe(1);
  expect(initial).not.toContain('<');

  // 4. La etiqueta de acceso se deriva de un valor hostil y aun asi es texto
  // plano del catalogo conocido. R7 (22.8-03) colapso la distincion R/W vs
  // Solo lectura en el rol unico "Colaborador" para todo no-propietario.
  const folderLine = (await row.locator('.member-folder').textContent()) ?? '';
  expect(folderLine).toContain('Colaborador');
  expect(folderLine).not.toContain('onerror');
  expect(folderLine).not.toContain('<');

  // 5. Y lo mas importante: no se ejecuto nada.
  expect(dialogMessage, `se ejecuto un dialog con el payload: ${dialogMessage}`).toBeNull();

  // ---- Los demas sitios de render del mismo nombre, de una vez ----
  // En vez de repetir el chequeo elemento a elemento en cada uno de los otros dos
  // sitios, se mide la sidebar entera. Asi la asercion no depende de cuantas filas
  // de hub queden de corridas anteriores: la verdad que importa es "en ningun
  // punto de esta sidebar el markup se ha convertido en un elemento", y eso se
  // comprueba con un recuento global de nodos inyectados.
  const sidebarEl = membersSidebar;
  const injected = await sidebarEl.evaluate((el) => ({
    img: el.querySelectorAll('img').length,
    script: el.querySelectorAll('script').length,
    iframe: el.querySelectorAll('iframe').length,
  }));
  expect(injected, `nodos inyectados en la sidebar: ${JSON.stringify(injected)}`).toEqual({ img: 0, script: 0, iframe: 0 });

  // Y el rastro de la invitacion usada existe y nombra al colaborador en texto
  // plano.
  //
  // No se ancla por `[data-invite-id]`: ese boton "Borrar", igual que el de copiar,
  // solo se monta para invitaciones PENDIENTES (app.js L2779-2788). Una invitacion
  // ya consumida deja la fila sin ningun boton, que es justo el estado en el que
  // esta esta. `.invite-row` si es clase exclusiva de esa seccion, asi que basta.
  const inviteRow = page.locator('.member-row.invite-row');
  await expect(inviteRow).toHaveCount(1);
  await expect(inviteRow.locator('.member-name')).toContainText('Invitación');
  // El rastro va en `.member-folder` y sale del MISMO `escapeHtml`, pero en otra
  // linea del template. Ojo: la fila de invitación tiene DOS `.member-folder` — el
  // de "Expira: ..." y el del rastro — asi que hay que pickar el del rastro, no el
  // primero, o la asercion pasaria por el elemento equivocado.
  const usedTrail = inviteRow.locator('.member-folder', { hasText: 'usada por' });
  await expect(usedTrail).toHaveCount(1);
  // El nombre llega CRUDO al texto, con sus angle brackets visibles: eso es
  // justamente la prueba de que se pinto como texto y no como elemento.
  await expect(usedTrail).toContainText(XSS_NAME);

  // Nota sobre por que NO se comprueba el texto aqui para descartar "onerror":
  // `textContent` devuelve el valor DECODIFICADO, osea que de un elemento escapado
  // devuelve el payload tal cual, con su "onerror=alert" a la vista. Buscar esa
  // cadena en el texto daria un falso positivo de inyeccion. La prueba de que se
  // escapado es la ausencia de nodos (`injected` mas arriba) y que no saltara
  // ningun dialog, no el contenido textual.
});

// ---------------------------------------------------------------------------
// Ventana 27 (phase 22 / 22-UAT VALIDATION): la cuota está retirada de la beta.
// ---------------------------------------------------------------------------

test('permisos: la cuota está retirada de la beta', async ({ page }) => {
  await unlockGate(page);
  const { projectId, tabId } = await createProjectViaUi(page);

  // ---- 1. La cuota de proyecto no tiene superficie ----
  await expect(page.locator(`#pd-quota-${tabId}`)).toBeHidden();
  await expect(page.getByText('Cuota y Modo')).toHaveCount(0);
  await expect(page.locator('#project-quota-modal input, #project-quota-modal select')).toHaveCount(0);
  // 24.14-06 Task 2: sin superficie por global ni por DOM — el modal de cuota
  // no existe en el documento (aserción de comportamiento, no un typeof).
  await expect(page.locator('#project-quota-modal')).toHaveCount(0);
  await expect(page.locator('#pq-quota')).toHaveCount(0);
  expect(await page.locator('[onclick*="changeProjectQuota"]').count()).toBe(0);

  // ---- 2. El endpoint de cuota de proyecto responde 410 ----
  const quota = await page.request.post('/api/projects/quota', {
    data: { project_id: projectId, quota_gb: 42, storage_mode: 'hosted' },
  });
  expect(quota.status(), 'el endpoint de cuota debe estar retirado').toBe(410);

  // ---- 3. La cuota de usuario tampoco tiene superficie ----
  await expect(page.locator('#new-quota')).toHaveCount(0);
  const username = `e2e-quota-${Date.now()}`;
  const created = await page.request.post('/api/users/create', {
    data: { username, password: 'test1234' },
  });
  expect(created.status(), 'crear usuario sin cuota debe seguir funcionando').toBe(201);

  // El backend mantiene su default (100 GB) para no romper compatibilidad.
  const users = (await (await page.request.get('/api/users')).json()) as Array<{
    username: string;
    quota_bytes?: number;
  }>;
  const createdUser = users.find((u) => u.username === username);
  expect(createdUser, `el usuario ${username} deberia existir`).toBeTruthy();
  expect(createdUser?.quota_bytes).toBe(107374182400);
});
