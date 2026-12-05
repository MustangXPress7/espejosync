import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { unlockGate, createProjectViaUi } from './helpers';

// 23.19-07: el preview en la app es una acción de LECTURA con el mismo guard
// que open-external. Este spec cierra el camino completo por HTTP real y por
// la UI real: texto se renderiza, vídeo cae al backstop «Abrir» (415) y el
// cambio sigue `pending` después de mirarlo (INV-04/12).

type ChangeRow = { change_id: number; path: string; status: string };

async function seedChange(
  page: import('@playwright/test').Page,
  projectId: number,
  fileInputId: string,
  name: string,
  content: Buffer,
): Promise<ChangeRow> {
  const fixture = path.join(os.tmpdir(), 'espejosync-e2e', 'preview', name);
  fs.mkdirSync(path.dirname(fixture), { recursive: true });
  fs.writeFileSync(fixture, content);
  await page.setInputFiles(`#${fileInputId}`, fixture);

  let found: ChangeRow | undefined;
  await expect
    .poll(
      async () => {
        const res = await page.request.get(`/api/sync/decision-matrix?project_id=${projectId}&role=owner`);
        const body = (await res.json()) as { changes?: ChangeRow[] };
        found = (body.changes || []).find(c => String(c.path).endsWith(name));
        return found ? found.change_id : 0;
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
  return found!;
}

test('preview: texto se ve en la app, vídeo cae a «Abrir» y nada se decide', async ({ page }) => {
  await unlockGate(page);
  const { projectId, tabId, fileInputId } = await createProjectViaUi(page);

  const text = await seedChange(page, projectId, fileInputId, 'notas-preview.txt', Buffer.from('contenido para previsualizar\n'));
  const video = await seedChange(page, projectId, fileInputId, 'toma-preview.mov', Buffer.from('video no renderizable'));

  // El endpoint responde bytes canónicos con la cookie real de la sesión.
  const textRes = await page.request.get(`/api/sync/preview?change_id=${text.change_id}`);
  expect(textRes.status()).toBe(200);
  expect(textRes.headers()['content-type']).toContain('text/plain');
  expect(await textRes.text()).toContain('contenido para previsualizar');

  const videoRes = await page.request.get(`/api/sync/preview?change_id=${video.change_id}`);
  expect(videoRes.status()).toBe(415);

  // La UI ofrece «Ver» y muestra el texto en <pre>, sin toast de éxito.
  await page.click(`#pd-btn-cambios-${tabId}`);
  await page.evaluate(async (pid) => {
    await (window as unknown as { initSentenciador: (p: number, r: string) => Promise<void> }).initSentenciador(pid, 'owner');
  }, projectId);
  await page.locator(`#changes-modal [data-preview-change="${text.change_id}"]`).click();
  const modal = page.locator('dialog.modal:visible');
  await expect(modal.locator('pre.change-preview-text')).toContainText('contenido para previsualizar');
  expect(await page.locator('#toast-container').textContent()).not.toContain('Cambio registrado');

  // Para vídeo, el 415 se convierte en el backstop ya existente.
  await page.locator(`#changes-modal [data-preview-change="${video.change_id}"]`).click();
  await expect(page.locator('dialog.modal:visible')).toContainText('Abrir con la aplicación del sistema');

  // INV-04/12: mirar el cambio no lo decide.
  const pendingRes = await page.request.get(`/api/projects/pending?project_id=${projectId}`);
  const pendingBody = (await pendingRes.json()) as { changes?: ChangeRow[] };
  const stillPending = (pendingBody.changes || []).find(c => c.change_id === text.change_id);
  expect(stillPending?.status).toBe('pending');
});
