import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { unlockGate, openConexion } from './helpers';

// Readiness/TLS/dashboard smoke for the live LAN/Tailcat/TLS/firewall surface
// (D-24.18-01/D-24.18-02).

test('readiness: el panel de Conexion pinta los 5 checks y coincide con el payload real', async ({ page }) => {
  await unlockGate(page);

  // El banner de readiness fue retirado; la superficie viva es el panel de Conexion.
  await expect(page.locator('#readiness-banner')).toHaveCount(0);

  // Se compara solo con campos directos del payload (sin reimplementar derivaciones OR).
  const payload = (await (await page.request.get('/api/network/readiness')).json()) as Record<string, any>;

  await openConexion(page);
  await expect
    .poll(
      async () => page.locator('#readiness-checks li.ok, #readiness-checks li.missing').count(),
      { timeout: 15_000, message: 'loadReadiness() deberia marcar las 5 filas' },
    )
    .toBe(5);

  const rows = await page.locator('#readiness-checks li[data-check]').evaluateAll((els) =>
    els.map((e) => ({
      key: (e as HTMLElement).dataset.check ?? '',
      ok: (e as HTMLElement).classList.contains('ok'),
      missing: (e as HTMLElement).classList.contains('missing'),
    })),
  );
  expect(rows.length).toBe(5);
  for (const r of rows) {
    expect(r.ok !== r.missing, `${r.key} debe llevar ok o missing`).toBe(true);
  }

  // Solo campos copiados directo del payload (`!!d.lan_ip` y `!!d.invite_url_ok`).
  for (const key of ['lan_ip', 'invite_url_ok'] as const) {
    const row = rows.find((r) => r.key === key);
    expect(row, `debe existir la fila ${key}`).toBeTruthy();
    expect(row!.ok, `${key} deberia seguir el payload`).toBe(Boolean(payload[key]));
  }
});

test('TLS: el badge y el toggle reflejan el estado real del servidor', async ({ page }) => {
  await unlockGate(page);
  await openConexion(page);

  const readiness = (await (await page.request.get('/api/network/readiness')).json()) as {
    tls_active?: boolean;
  };

  const badge = page.locator('#tls-badge');
  await expect(badge).toBeVisible();
  const badgeText = ((await badge.textContent()) ?? '').trim();
  if (readiness.tls_active) {
    expect(badgeText).toContain('TLS: ✅');
  } else {
    expect(badgeText).toContain('TLS: ❌');
  }

  await expect(page.locator('#tls-toggle-row')).toBeVisible();
  const enable = page.locator('#btn-tls-enable');
  const disable = page.locator('#btn-tls-disable');
  await expect(enable).toBeVisible();
  if (readiness.tls_active) {
    await expect(disable).toBeVisible();
  } else {
    await expect(disable).toBeHidden();
  }
});

test('capturas comparativas del dashboard a 1920px y 375px', async ({ page }, testInfo) => {
  await unlockGate(page);

  const shotDir = path.join(__dirname, 'screenshots');
  fs.mkdirSync(shotDir, { recursive: true });

  for (const [label, width, height] of [
    ['desktop-1920', 1920, 1080],
    ['mobile-375', 375, 667],
  ] as const) {
    await page.setViewportSize({ width, height });
    await page.reload();
    await page.locator('#dash-projects').waitFor({ state: 'visible', timeout: 15_000 });
    await expect(page.locator('.topbar')).toBeVisible();
    await expect(page.locator('.tab-bar')).toBeVisible();
    await expect(page.locator('#dash-greeting')).toBeVisible();
    await expect(page.locator('#readiness-banner')).toHaveCount(0);

    const textLen = (await page.locator('body').innerText()).trim().length;
    expect(textLen, `el dashboard deberia tener texto renderizado en ${label}`).toBeGreaterThan(200);
    await page.waitForTimeout(600);

    const shot = await page.screenshot({ fullPage: true });
    const file = path.join(shotDir, `dashboard-${label}.png`);
    fs.writeFileSync(file, shot);
    await testInfo.attach(`${label} del dashboard`, { body: shot, contentType: 'image/png' });
    expect(fs.statSync(file).size, `${file} deberia tener contenido`).toBeGreaterThan(0);
  }
});
