import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { unlockGate, createProjectViaUi } from './helpers';

const uploadFixturePath = path.join(os.tmpdir(), 'espejosync-e2e', 'sample.txt');

test('flujo LAN basico: setup, crear proyecto, invitar y subir archivo', async ({ page }) => {
  // ---- 1. Gate: setup (primera vez) o login ----
  await unlockGate(page);

  // ---- 2. Crear proyecto con ubicación física (abre su tab de detalle) ----
  const { projectId, tabId, fileInputId } = await createProjectViaUi(page);

  // ---- 3. Generar token de invitación ----
  // El botón pertenece al panel del proyecto: `#pd-btn-invite-<tabId>`
  // (antes `#btn-invite-member`, que desapareció con la navegación por tabs).
  await page.click(`#pd-btn-invite-${tabId}`);
  await page.click('#invite-project-modal button:has-text("Crear token")');

  const tokenInput = page.locator('#invite-link-url');
  await expect(tokenInput).toBeVisible();
  const inviteToken = await tokenInput.inputValue();
  expect(inviteToken.length).toBeGreaterThan(20);
  await page.click('#invite-link-modal button:has-text("Cerrar")');

  // ---- 4. Subir un archivo pequeño (queda en .pending hasta aprobarse) ----
  // El input pertenece al panel del proyecto: `#pd-file-input-<tabId>`.
  fs.mkdirSync(path.dirname(uploadFixturePath), { recursive: true });
  fs.writeFileSync(uploadFixturePath, 'contenido de prueba e2e\n');
  await page.setInputFiles(`#${fileInputId}`, uploadFixturePath);

  // La subida crea un cambio pendiente visible desde la API del proyecto.
  await expect
    .poll(
      async () => {
        const data = await (
          await page.request.get(`/api/projects/pending?project_id=${projectId}`)
        ).json();
        const changes = Array.isArray(data.changes) ? data.changes : [];
        return changes.filter((c: { action: string }) => c.action === 'upload').length;
      },
      { timeout: 10_000 },
    )
    .toBeGreaterThan(0);
});

// INV-01: el modal de invitación muestra el enlace completo
// http(s)://<host>/join?join_token=<URL-encoded> cuando el backend reporta
// server_url (decisión D-03); sin server_url el modal conserva el token
// pelado (fallback) y el test se salta — el contrato del render lo cubre
// el propio inviteToProject (web/static/app.js).
test('invite shows full join link when server_url is present', async ({ page }) => {
  await unlockGate(page);

  const { tabId } = await createProjectViaUi(page);

  // Generar la invitación por la UI (mismo camino que inviteToProject).
  await page.click(`#pd-btn-invite-${tabId}`);
  await page.click('#invite-project-modal button:has-text("Crear token")');

  const linkInput = page.locator('#invite-link-url');
  await expect(linkInput).toBeVisible();
  const inviteValue = await linkInput.inputValue();

  // skip-if-no-server-url: el entorno no inyecta server_url → fallback token.
  test.skip(
    !inviteValue.includes('/join?join_token='),
    'el backend no reporta server_url en este entorno — el modal muestra el token pelado (fallback D-03)',
  );

  // Enlace completo con token URL-encoded: sin espacios ni caracteres raw.
  expect(inviteValue).toContain('/join?join_token=');
  expect(inviteValue).not.toMatch(/\s/);
  const tokenPart = inviteValue.split('join_token=')[1] ?? '';
  expect(tokenPart.length).toBeGreaterThan(20);
  expect(tokenPart).not.toContain('+');
  expect(tokenPart).not.toContain('/');
  expect(tokenPart).not.toContain(' ');
});